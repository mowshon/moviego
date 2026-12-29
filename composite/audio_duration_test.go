package composite_test

import (
	"testing"
	"time"

	"github.com/mowshon/moviego/v2/clip"
	"github.com/mowshon/moviego/v2/composite"
	"github.com/mowshon/moviego/v2/video"
)

// markerVideoWithSidecar builds a 4x4 color clip whose video lasts videoDur but
// whose audio sidecar lasts sidecarDur, modelling the README workflow of
// attaching a longer music bed with WithAudio.
func markerVideoWithSidecar(val float32, videoDur, sidecarDur clip.Time) video.VideoClip {
	vc := video.NewColor(clip.Size{W: 4, H: 4}, [3]byte{}).WithDuration(videoDur).(video.VideoClip)
	return video.WithAudio(vc, newMarker(val, sidecarDur, 48000))
}

// TestConcatSidecarBoundedToChildWindow: a child's sidecar longer than its video
// must not bleed across the concat boundary into the next child.
func TestConcatSidecarBoundedToChildWindow(t *testing.T) {
	chain, err := composite.ConcatChain([]video.VideoClip{
		markerVideoWithSidecar(0.5, time.Second, 3*time.Second),
		markerVideo(0.25, time.Second),
	})
	if err != nil {
		t.Fatalf("concat chain: %v", err)
	}
	au := chain.Audio()
	if got := sampleAt(t, au, 500*time.Millisecond); got != 0.5 {
		t.Fatalf("at 0.5s = %v, want first clip (0.5)", got)
	}
	if got := sampleAt(t, au, 1500*time.Millisecond); got != 0.25 {
		t.Fatalf("at 1.5s = %v, want second clip only (0.25; longer sidecar must not bleed)", got)
	}
	if got := sampleAt(t, au, 2500*time.Millisecond); got != 0 {
		t.Fatalf("at 2.5s = %v, want silence", got)
	}
}

// TestConcatShorterSidecarUnchanged: a sidecar shorter than its child video is
// left silent after its own end and the next child still starts on time.
func TestConcatShorterSidecarUnchanged(t *testing.T) {
	chain, err := composite.ConcatChain([]video.VideoClip{
		markerVideoWithSidecar(0.5, 2*time.Second, time.Second),
		markerVideo(0.25, time.Second),
	})
	if err != nil {
		t.Fatalf("concat chain: %v", err)
	}
	au := chain.Audio()
	if got := sampleAt(t, au, 500*time.Millisecond); got != 0.5 {
		t.Fatalf("at 0.5s = %v, want first clip (0.5)", got)
	}
	if got := sampleAt(t, au, 1500*time.Millisecond); got != 0 {
		t.Fatalf("at 1.5s = %v, want silence (first sidecar ended)", got)
	}
	if got := sampleAt(t, au, 2500*time.Millisecond); got != 0.25 {
		t.Fatalf("at 2.5s = %v, want second clip (0.25)", got)
	}
}

// TestCompositeSidecarBoundedToChildWindow: a composite sibling's sidecar
// longer than its video must not sum over a later sibling.
func TestCompositeSidecarBoundedToChildWindow(t *testing.T) {
	n := composite.New([]composite.CompositeChild{
		{Clip: markerVideoWithSidecar(0.5, time.Second, 3*time.Second), Start: 0},
		{Clip: markerVideo(0.25, time.Second), Start: time.Second},
	}, composite.Options{Size: clip.Size{W: 4, H: 4}})
	au := n.Audio()
	if got := sampleAt(t, au, 500*time.Millisecond); got != 0.5 {
		t.Fatalf("at 0.5s = %v, want first child (0.5)", got)
	}
	if got := sampleAt(t, au, 1500*time.Millisecond); got != 0.25 {
		t.Fatalf("at 1.5s = %v, want second child only (0.25; longer sidecar must not bleed)", got)
	}
	if got := sampleAt(t, au, 2500*time.Millisecond); got != 0 {
		t.Fatalf("at 2.5s = %v, want silence", got)
	}
}

// TestCompositeShorterSidecarUnchanged: a sidecar shorter than its child video
// is left silent after its own end and later siblings are unaffected.
func TestCompositeShorterSidecarUnchanged(t *testing.T) {
	n := composite.New([]composite.CompositeChild{
		{Clip: markerVideoWithSidecar(0.5, 2*time.Second, time.Second), Start: 0},
		{Clip: markerVideo(0.25, time.Second), Start: 2 * time.Second},
	}, composite.Options{Size: clip.Size{W: 4, H: 4}})
	au := n.Audio()
	if got := sampleAt(t, au, 500*time.Millisecond); got != 0.5 {
		t.Fatalf("at 0.5s = %v, want first child (0.5)", got)
	}
	if got := sampleAt(t, au, 1500*time.Millisecond); got != 0 {
		t.Fatalf("at 1.5s = %v, want silence (first sidecar ended)", got)
	}
	if got := sampleAt(t, au, 2500*time.Millisecond); got != 0.25 {
		t.Fatalf("at 2.5s = %v, want second child (0.25)", got)
	}
}
