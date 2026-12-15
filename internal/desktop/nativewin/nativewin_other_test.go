//go:build !darwin && !windows

package nativewin

import "testing"

func TestOtherOSesDoNothing(t *testing.T) {
	if in := Install(nil); !in.SystemBar || in.Left != 0 || in.Right != 0 || in.Captions {
		t.Errorf("Install gives %+v, want the system's title bar kept", in)
	}
	if _, ok := Frame(nil); ok {
		t.Error("Frame answers true")
	}
	if SetFrame(nil, Rect{0, 0, 800, 600}) {
		t.Error("SetFrame answers true")
	}
	if d := Displays(); len(d) != 0 {
		t.Errorf("Displays is %v", d)
	}
	if len(Options()) != 0 {
		t.Error("the window loses the system's decorations")
	}
}
