package render

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writePartial(t *testing.T, dir, name string) string {
	t.Helper()
	out := filepath.Join(dir, name)
	if err := os.WriteFile(out, []byte("encoded"), 0o644); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestFinishFusedRemovesOutputOnProgressError: a progress-reader failure after a
// successful encode removes the output, matching the encode-failure cleanup.
func TestFinishFusedRemovesOutputOnProgressError(t *testing.T) {
	out := writePartial(t, t.TempDir(), "out.mp4")
	progressErr := errors.New("progress read failed")
	err := finishFused(context.Background(), out, nil, progressErr)
	if !errors.Is(err, progressErr) {
		t.Fatalf("err = %v, want %v", err, progressErr)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Errorf("output %q was not removed (stat err = %v)", out, statErr)
	}
}

// TestFinishFusedRemovesOutputOnWaitError covers the existing Wait-failure
// cleanup path.
func TestFinishFusedRemovesOutputOnWaitError(t *testing.T) {
	out := writePartial(t, t.TempDir(), "out.mp4")
	waitErr := errors.New("exit status 1")
	err := finishFused(context.Background(), out, waitErr, nil)
	if !errors.Is(err, waitErr) {
		t.Fatalf("err = %v, want %v", err, waitErr)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Errorf("output %q was not removed (stat err = %v)", out, statErr)
	}
}

// TestFinishFusedPrefersContextError: cancellation surfaces ctx.Err() so callers
// can match it with errors.Is.
func TestFinishFusedPrefersContextError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := writePartial(t, t.TempDir(), "out.mp4")
	err := finishFused(ctx, out, errors.New("signal: killed"), nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Errorf("output %q was not removed (stat err = %v)", out, statErr)
	}
}

// TestFinishFusedKeepsOutputOnSuccess: a clean encode leaves the output in place.
func TestFinishFusedKeepsOutputOnSuccess(t *testing.T) {
	out := writePartial(t, t.TempDir(), "out.mp4")
	if err := finishFused(context.Background(), out, nil, nil); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if _, statErr := os.Stat(out); statErr != nil {
		t.Errorf("output %q missing after success: %v", out, statErr)
	}
}
