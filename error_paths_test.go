package mgo_test

import (
	"testing"

	mgo "github.com/mowshon/moviego/v2"
)

// TestVideoHandleErrorStateAccessors guards the error-carrying Video handles
// (an empty Composite, or CompositeWith/Concat over a failed child), which have
// no inner clip: Duration/Size/Rate/Close must return the documented zero values
// instead of panicking on a nil inner.
func TestVideoHandleErrorStateAccessors(t *testing.T) {
	badChild := mgo.Color(16, 16, [3]byte{0, 0, 0}).Resize(0) // records a build error
	cases := map[string]*mgo.Video{
		"empty composite":             mgo.Composite(),
		"composite with failed child": mgo.CompositeWith(mgo.CompositeOptions{Size: mgo.Size{W: 16, H: 16}}, badChild),
		"concat with failed child":    mgo.Concat(badChild),
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			if v.Err() == nil {
				t.Fatal("Err() = nil, want a build error")
			}
			if d := v.Duration(); d != mgo.Infinite {
				t.Errorf("Duration() = %v, want Infinite", d)
			}
			if s := v.Size(); s != (mgo.Size{}) {
				t.Errorf("Size() = %v, want zero Size", s)
			}
			if r, ok := v.Rate(); ok || r != (mgo.Rate{}) {
				t.Errorf("Rate() = %v, %v, want zero Rate and false", r, ok)
			}
			if err := v.Close(); err != nil {
				t.Errorf("Close() = %v, want nil", err)
			}
		})
	}
}
