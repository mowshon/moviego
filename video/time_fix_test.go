package video_test

import (
	"testing"
	"time"

	"github.com/mowshon/moviego/v2/clip"
	"github.com/mowshon/moviego/v2/video"
)

// accessClip overrides a fakeClip's source-access class so a test can model a
// random-access or infinite inner clip without a real file source.
type accessClip struct {
	*fakeClip
	access video.AccessClass
}

func (c *accessClip) SourceAccess() video.AccessClass { return c.access }

// TestTimeTransformsPreserveRandomAccess checks that every time transform
// raises its own mapping class to the inner clip's: a linear remap over a
// Reverse must still report AccessRandom, never downgrade it.
func TestTimeTransformsPreserveRandomAccess(t *testing.T) {
	rate := clip.Rate{Num: 30, Den: 1}
	rev, err := video.Reverse(&accessClip{
		fakeClip: &fakeClip{rate: rate, dur: 2 * time.Second},
		access:   video.AccessRandom,
	})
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
		{"subclip", video.Subclip(rev, 0, time.Second)},
		{"multiply speed", video.MultiplySpeed(rev, 2)},
		{"freeze", freeze},
		{"freeze start", freezeStart},
		{"freeze end", freezeEnd},
		{"time remap forward", remap},
	}
	for _, tc := range cases {
		if got := tc.c.SourceAccess(); got != video.AccessRandom {
			t.Errorf("%s access = %v, want Random", tc.name, got)
		}
	}

	// The unknown-duration Subclip branch must propagate too.
	inf := &accessClip{
		fakeClip: &fakeClip{rate: rate, dur: clip.Infinite},
		access:   video.AccessRandom,
	}
	if got := video.Subclip(inf, 0, time.Second).SourceAccess(); got != video.AccessRandom {
		t.Errorf("unknown-duration subclip access = %v, want Random", got)
	}

	// A linear inner clip is not raised: the forward classes stay linear.
	linear := &fakeClip{rate: rate, dur: 2 * time.Second}
	if got := video.Subclip(linear, 0, time.Second).SourceAccess(); got != video.AccessLinear {
		t.Errorf("linear subclip access = %v, want Linear", got)
	}
	inRange, err := video.TimeRemap(linear, []video.TimePoint{
		{Out: 0, In: 0},
		{Out: 2 * time.Second, In: time.Second},
	}, nil)
	if err != nil {
		t.Fatalf("in-range remap: %v", err)
	}
	if got := inRange.SourceAccess(); got != video.AccessLinear {
		t.Errorf("forward remap access = %v, want Linear", got)
	}
}

// TestFreezeAtEndClampsToLastFrame checks Freeze at and past the source end
// holds the last playable frame (not one past it, which the decoder reports as
// EOF) while keeping the full srcDur+hold duration.
func TestFreezeAtEndClampsToLastFrame(t *testing.T) {
	rate := clip.Rate{Num: 30, Den: 1}
	src := &fakeClip{rate: rate, dur: 2 * time.Second}
	last := rate.FrameTime(video.FrameCount(rate, 2*time.Second) - 1)
	for _, at := range []clip.Time{2 * time.Second, 5 * time.Second} {
		fr, err := video.Freeze(src, at, 500*time.Millisecond)
		if err != nil {
			t.Fatalf("freeze at %v: %v", at, err)
		}
		if d := fr.Duration(); d != 2500*time.Millisecond {
			t.Errorf("freeze at %v: duration = %v, want 2.5s", at, d)
		}
		if got := mappedTime(t, fr, src, 2100*time.Millisecond); got != last {
			t.Errorf("freeze at %v: hold maps to %v, want last frame time %v", at, got, last)
		}
	}
}

// TestFreezeEndNonFrameAlignedHoldsLastFrame checks that for a rate-known clip
// whose duration is not a multiple of the frame interval, FreezeEnd holds the
// last emitted frame (FrameCount-1) rather than jumping back a frame.
func TestFreezeEndNonFrameAlignedHoldsLastFrame(t *testing.T) {
	rate := clip.Rate{Num: 30, Den: 1}
	dur := 1050 * time.Millisecond // 32 frames (0..31), not frame-aligned
	if n := video.FrameCount(rate, dur); n != 32 {
		t.Fatalf("FrameCount(30fps, 1050ms) = %d, want 32", n)
	}
	last := rate.FrameTime(31)
	src := &fakeClip{rate: rate, dur: dur}
	end, err := video.FreezeEnd(src, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("freeze end: %v", err)
	}
	if got := mappedTime(t, end, src, dur); got != last {
		t.Errorf("hold maps to %v, want last frame time %v", got, last)
	}
	if got := rate.TimeToFrame(last); got != video.FrameCount(rate, dur)-1 {
		t.Errorf("hold frame index = %d, want %d", got, video.FrameCount(rate, dur)-1)
	}
	// The held frame index never decreases across the timeline, including at
	// the boundary where the hold takes over.
	prev := -1
	for at := clip.Time(0); at <= 1600*time.Millisecond; at += time.Millisecond {
		idx := rate.TimeToFrame(mappedTime(t, end, src, at))
		if idx < prev {
			t.Fatalf("frame index decreased at %v: %d -> %d", at, prev, idx)
		}
		prev = idx
	}
}

// TestFreezeAndFreezeEndFrameAlignedUnchanged locks the frame-aligned behaviour:
// mid-clip Freeze and end-aligned FreezeEnd keep the same hold times.
func TestFreezeAndFreezeEndFrameAlignedUnchanged(t *testing.T) {
	rate := clip.Rate{Num: 30, Den: 1}
	src := &fakeClip{rate: rate, dur: 2 * time.Second}
	fr, err := video.Freeze(src, time.Second, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if got := mappedTime(t, fr, src, 1200*time.Millisecond); got != time.Second {
		t.Errorf("mid-clip hold maps to %v, want 1s", got)
	}
	end, err := video.FreezeEnd(src, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("freeze end: %v", err)
	}
	if got := mappedTime(t, end, src, 2500*time.Millisecond); got != rate.FrameTime(59) {
		t.Errorf("frame-aligned hold maps to %v, want %v", got, rate.FrameTime(59))
	}
}

// TestTimeRemapClampsInToLastFrame checks a curve whose In runs past the source
// duration is clamped to the last playable frame, while an all-forward curve
// already inside the duration is unchanged.
func TestTimeRemapClampsInToLastFrame(t *testing.T) {
	rate := clip.Rate{Num: 25, Den: 1}
	src := &fakeClip{rate: rate, dur: time.Second}
	last := rate.FrameTime(24)
	rm, err := video.TimeRemap(src, []video.TimePoint{
		{Out: 0, In: 0},
		{Out: 2 * time.Second, In: 4 * time.Second}, // past the 1s source
	}, nil)
	if err != nil {
		t.Fatalf("time remap: %v", err)
	}
	if d := rm.Duration(); d != 2*time.Second {
		t.Errorf("duration = %v, want 2s", d)
	}
	if got := mappedTime(t, rm, src, 2*time.Second); got != last {
		t.Errorf("map(2s) = %v, want clamped last frame time %v", got, last)
	}

	inRange, err := video.TimeRemap(src, []video.TimePoint{
		{Out: 0, In: 0},
		{Out: 2 * time.Second, In: time.Second},
	}, nil)
	if err != nil {
		t.Fatalf("in-range remap: %v", err)
	}
	if got := mappedTime(t, inRange, src, time.Second); got != 500*time.Millisecond {
		t.Errorf("in-range map(1s) = %v, want 500ms", got)
	}
}

// TestReverseRateLessDurationsBoundary checks the reverse mirror of a rate-less
// Durations image sequence resolves boundary timestamps to the mirrored image
// (not the next forward one), and that a static image still reverses.
func TestReverseRateLessDurationsBoundary(t *testing.T) {
	frames := []*clip.Frame{seqFrame(2, 2, 1), seqFrame(2, 2, 2), seqFrame(2, 2, 3)}
	seq, err := video.NewImageSequenceFrames(frames, video.ImageSequenceOptions{
		Durations: []clip.Time{time.Second, 2 * time.Second, time.Second},
	})
	if err != nil {
		t.Fatalf("sequence: %v", err)
	}
	rev, err := video.Reverse(seq)
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}
	if d := rev.Duration(); d != 4*time.Second {
		t.Errorf("reverse duration = %v, want 4s", d)
	}
	cases := []struct {
		at   clip.Time
		want byte
	}{
		{0, 3},
		{500 * time.Millisecond, 3},
		{time.Second, 2}, // boundary -> mirrored image, not image 3
		{2 * time.Second, 2},
		{3 * time.Second, 1}, // boundary -> mirrored image, not image 2
		{3500 * time.Millisecond, 1},
	}
	for _, c := range cases {
		if got := markerAt(t, rev, c.at); got != c.want {
			t.Errorf("reversed marker at %v = %d, want %d", c.at, got, c.want)
		}
	}

	img := video.NewImage(seqFrame(2, 2, 7), nil).WithDuration(time.Second).(video.VideoClip)
	revImg, err := video.Reverse(img)
	if err != nil {
		t.Fatalf("reverse image: %v", err)
	}
	for _, at := range []clip.Time{0, 500 * time.Millisecond, time.Second} {
		if got := markerAt(t, revImg, at); got != 7 {
			t.Errorf("reversed static marker at %v = %d, want 7", at, got)
		}
	}
}
