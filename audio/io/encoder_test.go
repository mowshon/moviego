package audioio_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	audioio "github.com/mowshon/moviego/v2/audio/io"
	"github.com/mowshon/moviego/v2/clip"
	"github.com/mowshon/moviego/v2/internal/genmedia"
)

// TestEncoderLeadingDashOutput runs the audio encoder in a temp dir with an
// output name beginning with '-': the path must be dash-escaped rather than
// parsed as an FFmpeg option, and the file must be created under that name.
func TestEncoderLeadingDashOutput(t *testing.T) {
	if !genmedia.Available() {
		t.Skip("ffmpeg/ffprobe not available")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	const out = "-out.m4a"
	enc, err := audioio.OpenEncoder(context.Background(), out, audioio.EncoderOptions{
		SampleRate: 44100, Channels: 2, Codec: "aac",
	})
	if err != nil {
		t.Fatalf("open encoder: %v", err)
	}
	if err := enc.WriteFrames(clip.NewAudioBuffer(4410, 2)); err != nil {
		t.Fatalf("write frames: %v", err)
	}
	if err := enc.Close(); err != nil {
		t.Fatalf("close encoder: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, out))
	if err != nil {
		t.Fatalf("output %q not created: %v", out, err)
	}
	if info.Size() == 0 {
		t.Fatalf("output %q is empty", out)
	}
}
