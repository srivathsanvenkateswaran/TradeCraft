package scale

import (
	"math"
	"testing"
)

func TestPriceDragCoeff(t *testing.T) {
	if c := PriceDragCoeff(500, 250, 200); math.Abs(c-349.8/399.8) > 1e-12 { // drag up 50 px: narrower range
		t.Fatal(c)
	}
	if c := PriceDragCoeff(500, 250, 2000); math.Abs(c-349.8/99.8) > 1e-12 { // below the axis: x clamps to 0, wider range
		t.Fatal(c)
	}
	if c := PriceDragCoeff(500, 250, -1e5); c != 0.1 { // dragged far up: floored at 0.1
		t.Fatal(c)
	}
	if PriceDragCoeff(500, 250, 250) != 1 {
		t.Fatal("no move, no change")
	}
}

func TestScaleAroundCenter(t *testing.T) {
	if r := (Range{10, 20}).ScaleAroundCenter(0.5); r != (Range{12.5, 17.5}) {
		t.Fatal(r)
	}
	if r := (Range{7, 7}).ScaleAroundCenter(3); r != (Range{7, 7}) {
		t.Fatal(r)
	}
}

func TestScrollKeepsThePriceUnderThePointer(t *testing.T) {
	convs := map[string]Conv{
		"normal":  {},
		"log":     {Mode: Log, Log: LogFormulaFor(90, 130)},
		"percent": {Mode: Percent, Base: 100},
	}
	for name, c := range convs {
		for _, inv := range []bool{false, true} {
			s := NewPriceScaleIn(400, 90, 130, 0.01, c, inv)
			start := s.Range()
			for _, move := range [][2]float64{{120, 200}, {300, 80}, {50, 50}} {
				moved := s
				r := s.ScrollRange(start, move[0], move[1])
				moved.Min, moved.Max = r.Min, r.Max
				want := s.Price(move[0])
				got := moved.Price(move[1])
				if math.Abs(got-want) > 1e-9*math.Max(1, math.Abs(want)) {
					t.Fatalf("%s inverted=%v %v: price %v, want %v", name, inv, move, got, want)
				}
			}
		}
	}
}

func TestStretchAnchorsTheRightEdge(t *testing.T) {
	v := NewView(1000, 5000)
	start := v
	v.Stretch(start, 900, 800)
	if v.Spacing != 12 || v.RightOffset != start.RightOffset {
		t.Fatal(v)
	}
	// v has moved on from start: the drag is measured from the snapshot, and the right edge is
	// restored to where the snapshot had it.
	v.RightOffset = 3
	v.Stretch(start, 900, 700)
	if v.Spacing != 6*300/100 || v.RightOffset != start.RightOffset {
		t.Fatal(v)
	}
	// Dragged onto the right edge: ignored, nothing changes.
	v.RightOffset = 3
	before := v
	v.Stretch(start, 900, 1000)
	if v != before {
		t.Fatal(v, before)
	}
}

func TestRestoreDefault(t *testing.T) {
	v := NewView(1000, 5000)
	v.Pan(300)
	v.Zoom(500, 5)
	v.RestoreDefault()
	if v.Spacing != 6 || v.RightOffset != 10 {
		t.Fatal(v)
	}
}

// What tradingview.com made of 10,003.2 in a pane 691 high with one wheel event over its price axis, 158 from the
// pane's top.
func TestPriceWheelCoeff(t *testing.T) {
	for deltaY, want := range map[float64]float64{-1: 9998.7, -10: 9958.7, -50: 9784.5, -100: 9575.1, -200: 9182.1, -400: 8485.6, 100: 10471.4, 200: 10985.5} {
		if got := 10003.2 * PriceWheelCoeff(691, 158, deltaY); math.Abs(got-want) > 2 {
			t.Errorf("%v: %.1f, want %v", deltaY, got, want)
		}
	}
}
