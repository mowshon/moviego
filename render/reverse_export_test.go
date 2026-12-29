package render

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mowshon/moviego/v2/ffmpeg"
	"github.com/mowshon/moviego/v2/internal/genmedia"
	"github.com/mowshon/moviego/v2/video"
)

// overcountFile builds a clip whose container duration comes from a longer audio
// track: the video stream holds 10 real frames (1s @10fps) while the audio runs
// 12s, so probing reports ~120 frames. At 1280x720 the default reverse window is
// 97 frames, smaller than the overcount.
func overcountFile(t *testing.T) string {
	t.Helper()
	if !genmedia.Available() {
		t.Skip("ffmpeg/ffprobe not available")
	}
	dir := t.TempDir()
	vid, err := genmedia.TestPatternVideo(dir, "video.mp4", 1280, 720, 1, "10")
	if err != nil {
		t.Fatalf("gen video: %v", err)
	}
	aud, err := genmedia.SineAudio(dir, "audio.wav", 440, 12, 44100)
	if err != nil {
		t.Fatalf("gen audio: %v", err)
	}
	bin, err := ffmpeg.FFmpegPath()
	if err != nil {
		t.Fatalf("ffmpeg path: %v", err)
	}
	out := filepath.Join(dir, "overcount.mp4")
	cmd := exec.CommandContext(context.Background(), bin,
		"-y", "-nostdin", "-loglevel", "error",
		"-i", vid, "-i", aud, "-c:v", "copy", "-c:a", "aac", out)
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mux overcount fixture: %v: %s", err, combined)
	}
	return out
}

// TestWriteVideoReverseOvercountedDuration exports video.Reverse of a file whose
// probed duration overcounts its real frames by more than the reverse provider's
// decode window (the audio track runs past the video end). The reverse walk must
// serve the last real frame for the past-end indices and write every scheduled
// frame instead of seeing EOF on output frame 0 and emitting a zero-frame file.
func TestWriteVideoReverseOvercountedDuration(t *testing.T) {
	path := overcountFile(t)
	n, err := video.OpenFile(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer n.Close()

	rate, ok := n.Rate()
	if !ok {
		t.Fatal("source has no rate")
	}
	frames := video.FrameCount(rate, n.Duration())
	const real = 10
	window := windowFrames(n.SourceSize())
	if frames-real <= window {
		t.Fatalf("fixture overcount = %d frames, want > default window %d", frames-real, window)
	}

	rev, err := video.Reverse(n)
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}
	out := filepath.Join(t.TempDir(), "rev.mp4")
	if err := WriteVideo(context.Background(), rev, out, ExportOptions{DisableAudio: true}); err != nil {
		t.Fatalf("write: %v", err)
	}

	info, err := ffmpeg.Probe(context.Background(), out, ffmpeg.ProbeOptions{})
	if err != nil {
		t.Fatalf("probe output: %v", err)
	}
	if info.Video == nil {
		t.Fatal("probe output: no video stream")
	}
	if info.Video.NBFrames != int64(frames) {
		t.Errorf("output frames = %d, want %d", info.Video.NBFrames, frames)
	}
}
