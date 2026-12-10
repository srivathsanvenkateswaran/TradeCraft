package dash

import (
	"math"
	"testing"
)

const eps = 1e-9

func near(a, b float64) bool { return math.Abs(a-b) < eps }

func segLen(s Seg) float64 { return math.Hypot(s.B.X-s.A.X, s.B.Y-s.A.Y) }

func TestSplitHorizontal(t *testing.T) {
	got, ph := Split(nil, Pt{0, 0}, Pt{20, 0}, Pattern{6, 6}, 0)
	want := []Seg{{Pt{0, 0}, Pt{6, 0}}, {Pt{12, 0}, Pt{18, 0}}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("seg %d: got %v, want %v", i, got[i], want[i])
		}
	}
	if !near(ph, 8) {
		t.Errorf("phase out = %v, want 8", ph)
	}
}

func TestSplitDiagonal(t *testing.T) {
	got, _ := Split(nil, Pt{0, 0}, Pt{30, 40}, Pattern{10, 10}, 0)
	if len(got) != 3 {
		t.Fatalf("got %d segments, want 3: %v", len(got), got)
	}
	for i, s := range got {
		if !near(segLen(s), 10) {
			t.Errorf("seg %d length %v, want 10", i, segLen(s))
		}
		// On the line y = 4/3 x.
		for _, p := range []Pt{s.A, s.B} {
			if !near(p.Y*3, p.X*4) {
				t.Errorf("seg %d point %v is off the line", i, p)
			}
		}
	}
}

func TestSplitCarriesPhase(t *testing.T) {
	p := Pattern{6, 4, 2, 3}
	whole, wph := Split(nil, Pt{0, 0}, Pt{100, 0}, p, 0)
	var parts []Seg
	ph := 0.0
	cuts := []float64{0, 7, 23, 24.5, 61, 100}
	for i := 1; i < len(cuts); i++ {
		parts, ph = Split(parts, Pt{cuts[i-1], 0}, Pt{cuts[i], 0}, p, ph)
	}
	if !near(ph, wph) {
		t.Errorf("phase %v vs %v", ph, wph)
	}
	// Pieces that touch at a cut merge back into the whole's segments.
	var merged []Seg
	for _, s := range parts {
		if n := len(merged); n > 0 && near(merged[n-1].B.X, s.A.X) {
			merged[n-1].B = s.B
			continue
		}
		merged = append(merged, s)
	}
	if len(merged) != len(whole) {
		t.Fatalf("merged %v, whole %v", merged, whole)
	}
	for i := range whole {
		if !near(merged[i].A.X, whole[i].A.X) || !near(merged[i].B.X, whole[i].B.X) {
			t.Errorf("seg %d: %v vs %v", i, merged[i], whole[i])
		}
	}
}

func TestSplitDegenerate(t *testing.T) {
	got, ph := Split(nil, Pt{3, 3}, Pt{3, 3}, Pattern{6, 6}, 5)
	if len(got) != 0 || ph != 5 {
		t.Errorf("zero length: got %v phase %v", got, ph)
	}
	got, ph = Split(nil, Pt{0, 0}, Pt{10, 5}, nil, 2)
	if len(got) != 1 || got[0] != (Seg{Pt{0, 0}, Pt{10, 5}}) || ph != 2 {
		t.Errorf("nil pattern: got %v phase %v", got, ph)
	}
}

func TestSplitHostilePatterns(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	a, b := Pt{0, 0}, Pt{50, 0}
	solid := []Pattern{
		{},
		{0, 0},
		{0, 0, 0},
		{-3, 3},
		{5, -1},
		{nan, 5},
		{5, nan},
		{inf, 5},
		{5, 5, math.Inf(-1)},
		{1e-300, 1e-300}, // too fine to expand
	}
	for _, p := range solid {
		got, _ := Split(nil, a, b, p, 0)
		if len(got) != 1 || got[0] != (Seg{a, b}) {
			t.Errorf("pattern %v: got %v, want one solid segment", p, got)
		}
	}
	// Odd length and zero-length entries still terminate and stay on the line.
	for _, p := range []Pattern{{4}, {0, 5}, {5, 0}, {3, 0, 2, 0}} {
		got, _ := Split(nil, a, b, p, 0)
		for _, s := range got {
			if s.A.X < 0 || s.B.X > 50 || s.B.X < s.A.X {
				t.Errorf("pattern %v: bad segment %v", p, s)
			}
		}
	}
	// Bad phases.
	for _, ph := range []float64{nan, inf, math.Inf(-1), -7, 1e300} {
		got, out := Split(nil, a, b, Pattern{6, 6}, ph)
		if len(got) == 0 || out < 0 || out >= 12 || math.IsNaN(out) {
			t.Errorf("phase %v: got %v out %v", ph, got, out)
		}
	}
}

func TestSplitNonFiniteEndpoints(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	cases := [][2]Pt{
		{{nan, 0}, {10, 0}},
		{{0, 0}, {inf, 0}},
		{{0, math.Inf(-1)}, {10, 0}},
		{{0, 0}, {10, nan}},
		{{-math.MaxFloat64, 0}, {math.MaxFloat64, 0}}, // length overflows
	}
	for _, c := range cases {
		for _, p := range []Pattern{nil, {6, 6}} {
			dst := []Seg{{}}
			got, ph := Split(dst, c[0], c[1], p, 3)
			if len(got) != 1 || ph != 3 {
				t.Errorf("%v pattern %v: got %v phase %v", c, p, got, ph)
			}
		}
	}
}

func TestSplitAppends(t *testing.T) {
	pre := []Seg{{Pt{9, 9}, Pt{9, 9}}}
	got, _ := Split(pre, Pt{0, 0}, Pt{20, 0}, Pattern{6, 6}, 0)
	if len(got) != 3 || got[0] != pre[0] {
		t.Errorf("got %v", got)
	}
}

func TestSplitNoAllocWithCapacity(t *testing.T) {
	dst := make([]Seg, 0, 6000)
	p := Pattern{1, 1}
	n := testing.AllocsPerRun(20, func() {
		Split(dst[:0], Pt{0, 0}, Pt{3000, 4000}, p, 0)
	})
	if n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

func TestQuad(t *testing.T) {
	got := Quad(Seg{Pt{0, 0}, Pt{10, 0}}, 2)
	want := [4]Pt{{0, -1}, {10, -1}, {10, 1}, {0, 1}}
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	// Zero length does not produce NaN.
	z := Quad(Seg{Pt{1, 1}, Pt{1, 1}}, 2)
	for _, p := range z {
		if math.IsNaN(p.X) || math.IsNaN(p.Y) {
			t.Errorf("NaN in %v", z)
		}
	}
}

func TestDashesNeverOverlap(t *testing.T) {
	for _, w := range []float64{1, 2} {
		presets := map[string]Pattern{
			"price line": PriceLine(w), "baseline middle": BaselineMiddle(w), "crosshair": Crosshair(w),
			"dashed": Dashed(w), "dotted": Dotted(w),
		}
		for name, p := range presets {
			minOff := math.Inf(1)
			for i := 1; i < len(p); i += 2 {
				minOff = math.Min(minOff, p[i])
			}
			got, _ := Split(nil, Pt{0, 0}, Pt{600, 800}, p, 0)
			if len(got) < 2 {
				t.Fatalf("%s w=%v: %d segments", name, w, len(got))
			}
			for i := 1; i < len(got); i++ {
				gap := math.Hypot(got[i].A.X-got[i-1].B.X, got[i].A.Y-got[i-1].B.Y)
				if gap < minOff-1e-6 {
					t.Errorf("%s w=%v: gap %v < off %v at %d", name, w, gap, minOff, i)
				}
			}
		}
	}
}

func finite(p Pt) bool {
	return !math.IsNaN(p.X) && !math.IsInf(p.X, 0) && !math.IsNaN(p.Y) && !math.IsInf(p.Y, 0)
}

func TestSplitLargeCoordinatesStayFinite(t *testing.T) {
	got, ph := Split(nil, Pt{0, 0}, Pt{1e200, 1e200}, Pattern{4e199, 4e199}, 0)
	if len(got) == 0 {
		t.Fatal("no segments")
	}
	for i, s := range got {
		if !finite(s.A) || !finite(s.B) {
			t.Errorf("seg %d not finite: %v", i, s)
		}
	}
	if math.IsNaN(ph) || ph < 0 || ph >= 8e199 {
		t.Errorf("phase %v", ph)
	}
}

func TestSplitPhaseOutSurvivesOverflow(t *testing.T) {
	p := Pattern{5e307, 5e307}
	got, ph := Split(nil, Pt{-8e307, 0}, Pt{8e307, 0}, p, 9e307)
	if math.IsNaN(ph) || ph < 0 || ph >= 1e308 {
		t.Errorf("phase out = %v, want in [0, 1e308)", ph)
	}
	for i, s := range got {
		if !finite(s.A) || !finite(s.B) {
			t.Errorf("seg %d not finite: %v", i, s)
		}
	}
}

func TestSplitOddPattern(t *testing.T) {
	got, ph := Split(nil, Pt{0, 0}, Pt{20, 0}, Pattern{4}, -7)
	want := []Seg{{Pt{0, 0}, Pt{3, 0}}, {Pt{7, 0}, Pt{11, 0}}, {Pt{15, 0}, Pt{19, 0}}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("seg %d: got %v, want %v", i, got[i], want[i])
		}
	}
	if !near(ph, 5) {
		t.Errorf("phase out = %v, want 5", ph)
	}
}

func TestQuadVertical(t *testing.T) {
	got := Quad(Seg{Pt{0, 0}, Pt{0, 10}}, 2)
	want := [4]Pt{{1, 0}, {1, 10}, {-1, 10}, {-1, 0}}
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}
