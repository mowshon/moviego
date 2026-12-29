package render

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mowshon/moviego/v2/clip"
	"github.com/mowshon/moviego/v2/ffmpeg"
	"github.com/mowshon/moviego/v2/internal/genmedia"
	"github.com/mowshon/moviego/v2/video"
)

// TestTimeTransformsOverReverseRouteSequential checks that a time transform
// wrapping a random-access clip (Reverse) reports AccessRandom and the planner
// picks the sequential engine, rather than the parallel pipeline.
func TestTimeTransformsOverReverseRouteSequential(t *testing.T) {
	base := video.NewColor(clip.Size{W: 16, H: 16}, [3]byte{}).WithDuration(time.Second).(video.VideoClip)
	rev, err := video.Reverse(base)
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}
	freeze, err := video.Freeze(rev, 500*time.Millisecond, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("freeze: %v", err)
	}
	freezeStart, err := video.FreezeStart(rev, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("freeze start: %v", err)
	}
	freezeEnd, err := video.FreezeEnd(rev, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("freeze end: %v", err)
	}
	remap, err := video.TimeRemap(rev, []video.TimePoint{
		{Out: 0, In: 0},
		{Out: time.Second, In: 500 * time.Millisecond}, // all-forward curve
	}, nil)
	if err != nil {
		t.Fatalf("time remap: %v", err)
	}
	cases := []struct {
		name string
		c    video.VideoClip
	}{
		{"subclip", video.Subclip(rev, 0, 500*time.Millisecond)},
		{"multiply speed", video.MultiplySpeed(rev, 2)},
		{"freeze", freeze},
		{"freeze start", freezeStart},
		{"freeze end", freezeEnd},
		{"time remap forward", remap},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.c.SourceAccess(); got != video.AccessRandom {
				t.Errorf("access = %v, want Random", got)
			}
			rep, err := Describe(tc.c, ExportOptions{
				Rate:    clip.Rate{Num: 24, Den: 1},
				Workers: 4,
			})
			if err != nil {
				t.Fatalf("describe: %v", err)
			}
			if rep.Class != ClassRandom {
				t.Errorf("class = %s, want random-access", rep.Class)
			}
			if rep.Engine != EngineSequential {
				t.Errorf("engine = %s, want sequential", rep.Engine)
			}
			if rep.Workers != 1 {
				t.Errorf("workers = %d, want 1 on sequential", rep.Workers)
			}
		})
	}
}

// exportDuration writes v to a temp MP4 and returns the probed duration.
func exportDuration(t *testing.T, v video.VideoClip, name string) time.Duration {
	t.Helper()
	out := filepath.Join(t.TempDir(), name+".mp4")
	if err := WriteVideo(context.Background(), v, out, ExportOptions{}); err != nil {
		t.Fatalf("write: %v", err)
	}
	info, err := ffmpeg.Probe(context.Background(), out, ffmpeg.ProbeOptions{})
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	return info.Duration
}

// TestFreezeAtEndKeepsHold exports a clip frozen at (and past) its end and
// asserts the output includes the hold instead of stopping at EOF early.
func TestFreezeAtEndKeepsHold(t *testing.T) {
	src := openPattern(t) // 2s @ 25fps
	defer src.Close()
	const hold = 500 * time.Millisecond
	cases := []struct {
		name string
		at   clip.Time
	}{
		{"at duration", src.Duration()},
		{"past duration", src.Duration() + time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fr, err := video.Freeze(src, tc.at, hold)
			if err != nil {
				t.Fatalf("freeze: %v", err)
			}
			if d := fr.Duration(); d != src.Duration()+hold {
				t.Errorf("duration = %v, want %v", d, src.Duration()+hold)
			}
			want := src.Duration() + hold
			if got := exportDuration(t, fr, "freeze"); got < want-150*time.Millisecond || got > want+150*time.Millisecond {
				t.Errorf("exported duration = %v, want ~%v (hold lost)", got, want)
			}
		})
	}
}

// TestTimeRemapClampsPastEndExport exports a remap whose In curve runs well past
// the 1s source and asserts the output lasts the full 2s instead of truncating
// at the mapped EOF.
func TestTimeRemapClampsPastEndExport(t *testing.T) {
	if !genmedia.Available() {
		t.Skip("ffmpeg/ffprobe not available")
	}
	path, err := genmedia.TestPatternVideo(t.TempDir(), "one.mp4", 64, 48, 1, "25")
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	src, err := video.OpenFile(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer src.Close()

	rm, err := video.TimeRemap(src, []video.TimePoint{
		{Out: 0, In: 0},
		{Out: 2 * time.Second, In: 4 * time.Second}, // 4s In on a 1s source
	}, nil)
	if err != nil {
		t.Fatalf("remap: %v", err)
	}
	if d := rm.Duration(); d != 2*time.Second {
		t.Errorf("duration = %v, want 2s", d)
	}
	if got := exportDuration(t, rm, "remap"); got < 2*time.Second-150*time.Millisecond || got > 2*time.Second+150*time.Millisecond {
		t.Errorf("exported duration = %v, want ~2s (export truncated at EOF)", got)
	}
}
