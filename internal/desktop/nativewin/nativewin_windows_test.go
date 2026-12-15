package nativewin

import "testing"

func TestInsetsOnEachOS(t *testing.T) {
	if in := Install(nil); in != (Insets{}) {
		t.Errorf("without a window the insets are %+v", in)
	}
	if len(Options()) != 1 {
		t.Error("the window keeps the system's frame")
	}
}

func TestDisplaysHasTheMain(t *testing.T) {
	d := Displays()
	if len(d) == 0 || d[0].Empty() {
		t.Fatalf("Displays is %v", d)
	}
}
