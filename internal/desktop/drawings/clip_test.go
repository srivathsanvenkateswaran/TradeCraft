package drawings

import (
	"math"
	"testing"
)

var pane = Pt{100, 100}

func nearPt(a, b Pt) bool { return math.Abs(a.X-b.X) <= 1e-9 && math.Abs(a.Y-b.Y) <= 1e-9 }

// inPane is whether p is in the pane, or in the Bleed around it that a line may reach.
func inPane(p Pt, size Pt) bool {
	return p.X >= -Bleed && p.X <= size.X+Bleed && p.Y >= -Bleed && p.Y <= size.Y+Bleed
}

func TestClipSegment(t *testing.T) {
	for _, c := range []struct {
		why        string
		a, b       Pt
		ok         bool
		wantA, wtB Pt
	}{
		{"inside", Pt{10, 20}, Pt{80, 90}, true, Pt{10, 20}, Pt{80, 90}},
		// A line reaches Bleed past the pane, where half the widest stroke still shows.
		{"crossing the right edge", Pt{50, 50}, Pt{150, 50}, true, Pt{50, 50}, Pt{102, 50}},
		{"crossing the top edge", Pt{50, 50}, Pt{50, -50}, true, Pt{50, 50}, Pt{50, -2}},
		{"crossing two edges", Pt{-50, 50}, Pt{150, 50}, true, Pt{-2, 50}, Pt{102, 50}},
		{"crossing a corner's two edges", Pt{-10, 90}, Pt{90, -10}, true, Pt{-2, 82}, Pt{82, -2}},
		{"outside", Pt{-10, -10}, Pt{-5, 200}, false, Pt{}, Pt{}},
		{"outside, past a corner", Pt{90, -20}, Pt{120, 10}, false, Pt{}, Pt{}},
		{"along the left edge", Pt{0, 10}, Pt{0, 90}, true, Pt{0, 10}, Pt{0, 90}},
		{"along the bottom edge, past both ends", Pt{-20, 100}, Pt{120, 100}, true, Pt{-2, 100}, Pt{102, 100}},
		{"just under the bottom edge", Pt{-20, 101}, Pt{120, 101}, true, Pt{-2, 101}, Pt{102, 101}},
		{"under the bottom edge by more than Bleed", Pt{-20, 102.5}, Pt{120, 102.5}, false, Pt{}, Pt{}},
		{"a point", Pt{30, 30}, Pt{30, 30}, true, Pt{30, 30}, Pt{30, 30}},
		{"a point outside", Pt{130, 30}, Pt{130, 30}, false, Pt{}, Pt{}},
	} {
		a, b, ok := ClipSegment(c.a, c.b, pane)
		if ok != c.ok || ok && (!nearPt(a, c.wantA) || !nearPt(b, c.wtB)) {
			t.Errorf("%s: %v %v %v, want %v %v %v", c.why, a, b, ok, c.wantA, c.wtB, c.ok)
		}
	}
}

func TestExtend(t *testing.T) {
	// A 45° line in a 100 × 100 pane, both ways: corner to corner.
	a, b, ok := Extend(Pt{40, 40}, Pt{60, 60}, pane, true, true)
	if !ok || !nearPt(a, Pt{-2, -2}) || !nearPt(b, Pt{102, 102}) {
		t.Errorf("both ways: %v %v %v", a, b, ok)
	}
	// Forth only starts at a.
	a, b, ok = Extend(Pt{40, 40}, Pt{60, 60}, pane, false, true)
	if !ok || !nearPt(a, Pt{40, 40}) || !nearPt(b, Pt{102, 102}) {
		t.Errorf("forth: %v %v %v", a, b, ok)
	}
	// Back only ends at b.
	a, b, ok = Extend(Pt{40, 40}, Pt{60, 60}, pane, true, false)
	if !ok || !nearPt(a, Pt{-2, -2}) || !nearPt(b, Pt{60, 60}) {
		t.Errorf("back: %v %v %v", a, b, ok)
	}
	// A vertical line reaches the top and the bottom.
	a, b, ok = Extend(Pt{30, 40}, Pt{30, 45}, pane, true, true)
	if !ok || !nearPt(a, Pt{30, -2}) || !nearPt(b, Pt{30, 102}) {
		t.Errorf("vertical: %v %v %v", a, b, ok)
	}
	// Upwards: a is still the start.
	a, b, ok = Extend(Pt{30, 45}, Pt{30, 40}, pane, false, true)
	if !ok || !nearPt(a, Pt{30, 45}) || !nearPt(b, Pt{30, -2}) {
		t.Errorf("vertical, upwards: %v %v %v", a, b, ok)
	}
	// Neither way is ClipSegment.
	a, b, ok = Extend(Pt{-50, 50}, Pt{150, 50}, pane, false, false)
	if !ok || !nearPt(a, Pt{-2, 50}) || !nearPt(b, Pt{102, 50}) {
		t.Errorf("neither: %v %v %v", a, b, ok)
	}
	// A ray pointing away from the pane, from outside it.
	if a, b, ok := Extend(Pt{150, 50}, Pt{160, 50}, pane, false, true); ok {
		t.Errorf("a ray away from the pane: %v %v", a, b)
	}
	// A line that misses the pane.
	if a, b, ok := Extend(Pt{150, 0}, Pt{160, 10}, pane, true, true); ok {
		t.Errorf("a line past the corner: %v %v", a, b)
	}
}

func TestAFarLineIsShort(t *testing.T) {
	size := Pt{800, 600}
	for _, c := range [][2]Pt{
		{{400, 300}, {400 + 1e7, 300 - 1e7}},
		{{-1e7, -3e6}, {1e7, 3e6}},
		{{400, 300}, {400.000001, 300.0000003}},
		{{-1e300, -1e300}, {1e300, 1e300}},
		{{-math.MaxFloat64, 300}, {math.MaxFloat64, 300}},
	} {
		a, b, ok := Extend(c[0], c[1], size, true, true)
		if !ok || !inPane(a, size) || !inPane(b, size) {
			t.Errorf("%v: %v %v %v", c, a, b, ok)
		}
		a, b, ok = ClipSegment(c[0], c[1], size)
		if ok && (!inPane(a, size) || !inPane(b, size)) {
			t.Errorf("ClipSegment %v: %v %v", c, a, b)
		}
	}
}

func TestClipPoly(t *testing.T) {
	// A box half out of the pane: its inner half.
	got := ClipPoly(nil, []Pt{{50, 20}, {150, 20}, {150, 80}, {50, 80}}, pane)
	want := []Pt{{50, 20}, {100, 20}, {100, 80}, {50, 80}}
	if !samePoly(got, want) {
		t.Errorf("box: %v, want %v", got, want)
	}
	// A diamond about (90, 90) cut by the bottom right corner: five points.
	got = ClipPoly(nil, []Pt{{60, 90}, {90, 60}, {120, 90}, {90, 120}}, pane)
	want = []Pt{{60, 90}, {90, 60}, {100, 70}, {100, 100}, {70, 100}}
	if !samePoly(got, want) {
		t.Errorf("diamond: %v, want %v", got, want)
	}
	// All outside.
	if got := ClipPoly(nil, []Pt{{120, 10}, {150, 10}, {150, 40}}, pane); len(got) != 0 {
		t.Errorf("outside: %v", got)
	}
	// Around the whole pane: the pane.
	got = ClipPoly(nil, []Pt{{-10, -10}, {110, -10}, {110, 110}, {-10, 110}}, pane)
	if !samePoly(got, []Pt{{0, 0}, {100, 0}, {100, 100}, {0, 100}}) {
		t.Errorf("around the pane: %v", got)
	}
	// Inside: the same, written into dst.
	dst := make([]Pt, 0, 8)
	in := []Pt{{10, 10}, {20, 10}, {20, 20}}
	got = ClipPoly(dst, in, pane)
	if !samePoly(got, in) || &got[0] != &dst[:1][0] {
		t.Errorf("inside: %v, in dst %v", got, &got[0] == &dst[:1][0])
	}
}

// samePoly is whether a and b have the same corners in the same order, starting anywhere.
func samePoly(a, b []Pt) bool {
	if len(a) != len(b) {
		return false
	}
	for s := range a {
		same := true
		for i := range b {
			if !nearPt(a[(s+i)%len(a)], b[i]) {
				same = false
				break
			}
		}
		if same {
			return true
		}
	}
	return len(a) == 0
}

func TestNotANumberIsClippedAway(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	for _, c := range [][2]Pt{{{nan, 1}, {2, 3}}, {{1, 2}, {3, inf}}} {
		if a, b, ok := ClipSegment(c[0], c[1], pane); ok {
			t.Errorf("ClipSegment %v: %v %v", c, a, b)
		}
		if a, b, ok := Extend(c[0], c[1], pane, true, true); ok {
			t.Errorf("Extend %v: %v %v", c, a, b)
		}
	}
	if got := ClipPoly(nil, []Pt{{10, 10}, {nan, 10}, {20, 20}}, pane); len(got) != 0 {
		t.Errorf("ClipPoly with NaN: %v", got)
	}
	for _, size := range []Pt{{0, 100}, {100, -1}, {nan, 100}, {inf, 100}} {
		if a, b, ok := ClipSegment(Pt{1, 1}, Pt{2, 2}, size); ok {
			t.Errorf("a pane of %v: %v %v", size, a, b)
		}
	}
}
