package audio_test

import (
	"context"
	"testing"
	"time"

	"github.com/mowshon/moviego/v2/audio"
	"github.com/mowshon/moviego/v2/clip"
	"github.com/mowshon/moviego/v2/internal/genmedia"
)

// maxAbs returns the largest absolute sample in buf.
func maxAbs(buf *clip.AudioBuffer) float32 {
	var m float32
	for _, s := range buf.Samples {
		if s < 0 {
			s = -s
		}
		if s > m {
			m = s
		}
	}
	return m
}

// TestAudioFileZeroesPastDuration: a file source shortened with WithDuration
// must stop emitting at its declared end when pulled as a root (which is pulled
// to the longer video duration), while staying unchanged inside the window.
func TestAudioFileZeroesPastDuration(t *testing.T) {
	if !genmedia.Available() {
		t.Skip("ffmpeg not available")
	}
	path, err := genmedia.SineAudio(t.TempDir(), "sine.wav", 440, 3, 48000)
	if err != nil {
		t.Fatalf("gen sine: %v", err)
	}
	src, err := audio.OpenFile(context.Background(), path)
	if err != nil {
		t.Fatalf("open audio: %v", err)
	}
	defer src.Close()
	short := src.WithDuration(time.Second).(audio.AudioClip)
	defer short.Close()

	// Inside the declared duration the sine plays as before.
	if got := maxAbs(pull(t, short, 500*time.Millisecond, 1000)); got == 0 {
		t.Fatal("inside 1s window = silence, want the sine tone")
	}
	// A chunk straddling the declared end is non-silent before it and exactly
	// silent from durIdx onward.
	const dur = time.Second
	durIdx := clip.SampleIndex(dur, 48000)
	base := clip.SampleIndex(990*time.Millisecond, 48000)
	buf := pull(t, short, 990*time.Millisecond, 2000)
	if prefix := buf.Samples[:durIdx-base]; maxAbs(&clip.AudioBuffer{Samples: prefix}) == 0 {
		t.Fatal("samples before declared end = silence, want the sine tone")
	}
	for j := durIdx - base; j < buf.Count; j++ {
		if buf.Samples[j] != 0 {
			t.Fatalf("sample %d past declared end = %f, want silence", j, buf.Samples[j])
		}
	}
	// Entirely past the declared end is silence.
	if got := maxAbs(pull(t, short, 2*time.Second, 1000)); got != 0 {
		t.Fatalf("2s pull = max amplitude %f, want silence past declared end", got)
	}
	// The unshortened source still plays at 2s (regression: gating is by n.dur).
	if got := maxAbs(pull(t, src, 2*time.Second, 1000)); got == 0 {
		t.Fatal("unshortened 3s source at 2s = silence, want the sine tone")
	}
}

// TestMixZeroesPastDuration: a mixer shortened with WithDuration must stop
// emitting at its declared end when pulled as a root, while unchanged within it.
func TestMixZeroesPastDuration(t *testing.T) {
	m := audio.Mix(newFake(sr, 1, 5*time.Second, func(int) float32 { return 1 }))
	short := m.WithDuration(time.Second).(audio.AudioClip)

	inside := pull(t, short, 0, 100)
	for j, s := range inside.Samples {
		if s != 1 {
			t.Fatalf("inside sample %d = %f, want 1", j, s)
		}
	}
	// Straddle the declared end: ones before durIdx, silence at/after.
	durIdx := clip.SampleIndex(time.Second, sr)
	base := clip.SampleIndex(990*time.Millisecond, sr)
	buf := pull(t, short, 990*time.Millisecond, 2000)
	for j := 0; j < buf.Count; j++ {
		idx := base + j
		got := buf.Samples[j]
		switch {
		case idx < durIdx && got != 1:
			t.Fatalf("in-window sample %d (idx %d) = %f, want 1", j, idx, got)
		case idx >= durIdx && got != 0:
			t.Fatalf("sample %d (idx %d) = %f past declared end, want silence", j, idx, got)
		}
	}
	if got := pull(t, short, 2*time.Second, 100); maxAbs(got) != 0 {
		t.Fatalf("2s pull = max amplitude %f, want silence past declared end", maxAbs(got))
	}
	// Unshortened mix still plays at 2s.
	if got := pull(t, m, 2*time.Second, 100); got.Samples[0] != 1 {
		t.Fatalf("unshortened mix at 2s = %f, want 1", got.Samples[0])
	}
}

// TestSpeedZeroesPastDuration: a speed node shortened with WithDuration must
// stop emitting at its declared end when pulled as a root, while its in-window
// mapping is unchanged.
func TestSpeedZeroesPastDuration(t *testing.T) {
	sp := audio.Speed(ramp(4*time.Second), 2)
	short := sp.WithDuration(time.Second).(audio.AudioClip)

	// Inside the window the output frame at offset off maps to source 2*(off+j).
	const off = 24000 // 500ms at 48kHz
	inside := pull(t, short, clip.SampleTime(off, sr), 10)
	for j := 0; j < inside.Count; j++ {
		if want := float32(2 * (off + j)); inside.Samples[j] != want {
			t.Fatalf("inside sample %d = %f, want %f", j, inside.Samples[j], want)
		}
	}
	// Straddle the declared end.
	durIdx := clip.SampleIndex(time.Second, sr)
	base := clip.SampleIndex(990*time.Millisecond, sr)
	buf := pull(t, short, 990*time.Millisecond, 2000)
	for j := 0; j < buf.Count; j++ {
		idx := base + j
		got := buf.Samples[j]
		switch {
		case idx < durIdx && got != float32(2*idx):
			t.Fatalf("in-window sample %d (idx %d) = %f, want %f", j, idx, got, float32(2*idx))
		case idx >= durIdx && got != 0:
			t.Fatalf("sample %d (idx %d) = %f past declared end, want silence", j, idx, got)
		}
	}
	if got := pull(t, short, 1500*time.Millisecond, 100); maxAbs(got) != 0 {
		t.Fatalf("1.5s pull = max amplitude %f, want silence past declared end", maxAbs(got))
	}
	// Negative-start lead stays silent and the first in-window frame maps to
	// source frame 0.
	const lead = 48
	const ones = float32(1)
	flat := audio.Speed(newFake(sr, 1, 4*time.Second, func(int) float32 { return ones }), 2)
	leadBuf := pull(t, flat.WithDuration(time.Second).(audio.AudioClip), -clip.SampleTime(lead, sr), lead+4)
	for j := 0; j < lead; j++ {
		if leadBuf.Samples[j] != 0 {
			t.Fatalf("negative-start lead sample %d = %f, want 0", j, leadBuf.Samples[j])
		}
	}
	for j := lead; j < leadBuf.Count; j++ {
		if leadBuf.Samples[j] != 1 {
			t.Fatalf("first in-window sample %d = %f, want 1", j, leadBuf.Samples[j])
		}
	}
}
