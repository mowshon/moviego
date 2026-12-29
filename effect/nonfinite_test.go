package effect

import (
	"math"
	"testing"

	"github.com/mowshon/moviego/v2/clip"
)

// TestScaleCenteredIntoNonFiniteClears pins the internal guard directly: a
// track can no longer supply NaN/Inf through Eval, but a non-finite factor
// must still clear the frame rather than produce a 1x1 blit.
func TestScaleCenteredIntoNonFiniteClears(t *testing.T) {
	pool := clip.NewFramePool()
	src := clip.NewFrame(4, 4, clip.RGB24)
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	for _, factor := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 0, -1} {
		dst := clip.NewFrame(4, 4, clip.RGB24)
		for i := range dst.Pix {
			dst.Pix[i] = 255
		}
		if err := scaleCenteredInto(dst, src, factor, pool); err != nil {
			t.Fatalf("factor=%v: %v", factor, err)
		}
		for i, v := range dst.Pix {
			if v != 0 {
				t.Fatalf("factor=%v: pix[%d] = %d, want 0", factor, i, v)
			}
		}
	}
}
