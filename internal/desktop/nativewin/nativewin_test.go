package nativewin

import "testing"

var (
	mainDisplay = Rect{0, 0, 1440, 900}
	sideDisplay = Rect{1440, -200, 1920, 1080}
)

func TestPlaceKeepsAWindowOnItsDisplay(t *testing.T) {
	for _, r := range []Rect{{100, 80, 1024, 768}, {1600, 0, 1200, 800}, {1400, 300, 800, 600}} {
		got, ok := Place(r, []Rect{mainDisplay, sideDisplay})
		if !ok || got != r {
			t.Errorf("Place(%v) = %v, %v; want it unchanged", r, got, ok)
		}
	}
}

func TestPlaceMovesAWindowFromAGoneDisplayToTheMain(t *testing.T) {
	got, ok := Place(Rect{1600, 0, 1200, 800}, []Rect{mainDisplay})
	if want := (Rect{120, 50, 1200, 800}); !ok || got != want {
		t.Errorf("got %v, %v; want %v on the main display", got, ok, want)
	}
	// Bigger than the main display: clamped to it.
	got, _ = Place(Rect{5000, 5000, 3000, 2000}, []Rect{mainDisplay})
	if got != mainDisplay {
		t.Errorf("got %v, want the main display's frame", got)
	}
	// Its strip above every display: it couldn't be dragged back.
	got, _ = Place(Rect{100, -400, 800, 600}, []Rect{mainDisplay})
	if got.Y < 0 {
		t.Errorf("got %v, with its strip off screen", got)
	}
}

func TestPlaceWithoutDisplaysKeepsTheSizeOnly(t *testing.T) {
	r := Rect{300, 200, 900, 700}
	if got, ok := Place(r, nil); ok || got != r {
		t.Errorf("got %v, %v; want the frame as it was and false", got, ok)
	}
}
