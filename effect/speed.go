package effect

import (
	"errors"
	"math"

	"github.com/mowshon/moviego/v2/video"
)

// ErrInvalidFactor reports a speed factor that is not a positive finite number
// (zero, negative, NaN, or ±Inf). Only forward (positive) speed is supported;
// reverse/zero would yield a non-monotonic or undefined source-time map and
// break the planner's scheduling assumptions, while NaN/Inf would silently
// collapse the clip to a zero duration.
var ErrInvalidFactor = errors.New("multiply speed: factor must be positive and finite")

// MultiplySpeed plays the clip faster (Factor > 1) or slower (Factor < 1). It
// is a time transform, so it applies uniformly to the RGB, mask, and audio: the
// same output→source time map drives all three through the inner clip. Only
// positive factors are supported.
type MultiplySpeed struct {
	Factor float64
}

func (m MultiplySpeed) Targets() EffectTargets {
	return EffectTargets{Video: true, Mask: true, Audio: true}
}

func (m MultiplySpeed) ApplyVideo(c video.VideoClip) (video.VideoClip, error) {
	if f := m.Factor; math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return nil, ErrInvalidFactor
	}
	return video.MultiplySpeed(c, m.Factor), nil
}
