//go:build unix

package ffmpeg_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/mowshon/moviego/v2/ffmpeg"
	"github.com/mowshon/moviego/v2/internal/genmedia"
)

// blockInput creates a named pipe at dir/name: opening it for reading blocks
// until a writer appears, which holds FFmpeg mid-run so cancellation can be
// tested deterministically.
func blockInput(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	return path
}

// cancelCases returns contexts that fire shortly after the call starts, while
// FFmpeg is blocked on the named-pipe input.
func cancelCases() []struct {
	name string
	want error
	make func() (context.Context, context.CancelFunc)
} {
	return []struct {
		name string
		want error
		make func() (context.Context, context.CancelFunc)
	}{
		{"canceled", context.Canceled, func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(150*time.Millisecond, cancel)
			return ctx, cancel
		}},
		{"deadline", context.DeadlineExceeded, func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 150*time.Millisecond)
		}},
	}
}

// TestStreamCopyTrimCancelSurfacesContextError: a canceled stream-copy surfaces
// the context error (matchable with errors.Is, not a bare *ExitError) and removes
// the partial output.
func TestStreamCopyTrimCancelSurfacesContextError(t *testing.T) {
	if !genmedia.Available() {
		t.Skip("ffmpeg/ffprobe not available")
	}
	dir := t.TempDir()
	in := blockInput(t, dir, "blocked.mp4")
	for _, tc := range cancelCases() {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, "cut-"+tc.name+".mp4")
			// Pre-create a file so the cleanup is observable: FFmpeg never opens
			// the output while blocked on the input pipe.
			if err := os.WriteFile(out, []byte("partial"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := tc.make()
			defer cancel()
			err := ffmpeg.StreamCopyTrim(ctx, in, out, 0, time.Second)
			if err == nil {
				t.Fatal("StreamCopyTrim succeeded with a canceled context")
			}
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want errors.Is(_, %v)", err, tc.want)
			}
			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Errorf("partial output %q was not removed (stat err = %v)", out, statErr)
			}
		})
	}
}

// TestConcatDemuxCancelSurfacesContextError: a canceled concat demux surfaces
// the context error and removes the partial output.
func TestConcatDemuxCancelSurfacesContextError(t *testing.T) {
	if !genmedia.Available() {
		t.Skip("ffmpeg/ffprobe not available")
	}
	dir := t.TempDir()
	in := blockInput(t, dir, "blocked.mp4")
	for _, tc := range cancelCases() {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, "joined-"+tc.name+".mp4")
			if err := os.WriteFile(out, []byte("partial"), 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := tc.make()
			defer cancel()
			err := ffmpeg.ConcatDemux(ctx, []string{in}, out)
			if err == nil {
				t.Fatal("ConcatDemux succeeded with a canceled context")
			}
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want errors.Is(_, %v)", err, tc.want)
			}
			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Errorf("partial output %q was not removed (stat err = %v)", out, statErr)
			}
		})
	}
}
