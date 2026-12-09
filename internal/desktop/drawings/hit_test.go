package drawings

import (
	"image/color"
	"math"
	"os"
	"testing"
)

func TestHitALine(t *testing.T) {
	s := &Scene{Lines: []Line{{A: Pt{0, 50}, B: Pt{100, 50}, Width: 2, Body: true}}}
	// Half the width, 1, and the reach.
	if !Hit(s, Pt{50, 57}, 6) {
		t.Error("7 dp from the middle isn't a hit at a reach of 6")
	}
	if Hit(s, Pt{50, 57}, 5.9) {
		t.Error("7 dp from the middle is a hit at a reach of 5.9")
	}
	// Past the end by the distance to the end.
	if !Hit(s, Pt{107, 50}, 6) {
		t.Error("7 past the end isn't a hit")
	}
	if Hit(s, Pt{105, 55}, 6) {
		t.Error("7.07 from the end is a hit")
	}
	// Only a body line.
	s.Lines[0].Body = false
	if Hit(s, Pt{50, 50}, 6) {
		t.Error("a line that isn't the body is hit")
	}
}

// A body line is hit within half its width and BodyReach: 3.5 dp at width 1, 4 at 2, 5 at 4 (measurements 30.2).
func TestBodyReachFollowsTheWidth(t *testing.T) {
	for _, c := range []struct{ w, hit, miss float64 }{{1, 3, 4}, {2, 4, 5}, {4, 5, 6}} {
		s := &Scene{Lines: []Line{{A: Pt{0, 50}, B: Pt{100, 50}, Width: c.w, Body: true}}}
		if !Hit(s, Pt{50, 50 + c.hit}, BodyReach) || !Hit(s, Pt{50, 50 - c.hit}, BodyReach) {
			t.Errorf("width %v: %v dp away isn't a hit", c.w, c.hit)
		}
		if Hit(s, Pt{50, 50 + c.miss}, BodyReach) {
			t.Errorf("width %v: %v dp away is a hit", c.w, c.miss)
		}
	}
}

// A handle is hit within HandleReach of its centre, 8 dp, along, across and at 45°; at 9 it isn't (30.2).
func TestHandleReach(t *testing.T) {
	hs := []Handle{{At: Pt{100, 100}}}
	for _, d := range []Pt{{8, 0}, {0, 8}, {-8, 0}, {7.9999 / math.Sqrt2, 7.9999 / math.Sqrt2}} {
		if HitHandle(hs, Pt{100 + d.X, 100 + d.Y}, HandleReach) != 0 {
			t.Errorf("8 dp away at %v isn't a hit", d)
		}
	}
	for _, d := range []Pt{{9, 0}, {0, -9}, {9 / math.Sqrt2, 9 / math.Sqrt2}} {
		if HitHandle(hs, Pt{100 + d.X, 100 + d.Y}, HandleReach) != -1 {
			t.Errorf("9 dp away at %v is a hit", d)
		}
	}
}

// Past a line's end, beyond its handle's reach, there is no body to hit (30.2).
func TestNoBodyPastTheEnd(t *testing.T) {
	s := &Scene{Lines: []Line{{A: Pt{0, 50}, B: Pt{100, 50}, Width: 2, Body: true}}}
	if Hit(s, Pt{109, 50}, BodyReach) {
		t.Error("9 dp past the end is a hit")
	}
}

func TestHitAFillOnlyWhenBody(t *testing.T) {
	box := []Pt{{10, 10}, {60, 10}, {60, 40}, {10, 40}}
	s := &Scene{Fills: []Fill{{P: box}}}
	if Hit(s, Pt{30, 30}, 7) {
		t.Error("a fill that isn't the body is hit")
	}
	s.Fills[0].Body = true
	if !Hit(s, Pt{30, 30}, 7) {
		t.Error("inside a body fill isn't a hit")
	}
	if !Hit(s, Pt{60, 25}, 0) {
		t.Error("on a body fill's edge isn't a hit")
	}
	if Hit(s, Pt{65, 25}, 7) {
		t.Error("outside a body fill is a hit: a fill has no tolerance")
	}
	// Either way round.
	s.Fills[0].P = []Pt{{10, 40}, {60, 40}, {60, 10}, {10, 10}}
	if !Hit(s, Pt{30, 30}, 7) {
		t.Error("inside a fill drawn the other way round isn't a hit")
	}
	// A fill of no area is never hit.
	s.Fills[0].P = []Pt{{10, 10}, {60, 10}, {60, 10}, {10, 10}}
	if Hit(s, Pt{30, 10}, 7) {
		t.Error("a flat fill is hit")
	}
}

func TestHitALabelRect(t *testing.T) {
	// Turned 45° about its first corner.
	r := [4]Pt{{50, 50}, {50 + 20*math.Sqrt2, 50 + 20*math.Sqrt2}, {50 + 10*math.Sqrt2, 50 + 30*math.Sqrt2}, {50 - 10*math.Sqrt2, 50 + 10*math.Sqrt2}}
	s := &Scene{Labels: []Label{{At: Pt{50, 50}, Lines: []string{"hi"}, Body: true, Rect: r}}}
	if !Hit(s, Pt{55, 70}, 0) {
		t.Error("inside the turned rect isn't a hit")
	}
	if Hit(s, Pt{70, 55}, 7) {
		t.Error("outside the turned rect is a hit")
	}
	s.Labels[0].Body = false
	if Hit(s, Pt{55, 70}, 0) {
		t.Error("a label that isn't the body is hit")
	}
	// Before the chart has placed it, a label isn't hit.
	s.Labels[0].Body, s.Labels[0].Rect = true, [4]Pt{}
	if Hit(s, Pt{0, 0}, 7) {
		t.Error("a label without its rect is hit")
	}
}

func TestHitHandleTakesTheNearest(t *testing.T) {
	hs := []Handle{{At: Pt{10, 10}}, {At: Pt{14, 10}, Square: true}, {At: Pt{40, 40}}}
	for _, c := range []struct {
		at   Pt
		want int
	}{
		{Pt{13, 10}, 1},
		{Pt{11, 10}, 0},
		{Pt{12, 10}, 0}, // equally near: the first
		{Pt{40, 47}, 2},
		{Pt{40, 47.1}, -1},
		{Pt{100, 100}, -1},
	} {
		if got := HitHandle(hs, c.at, 7); got != c.want {
			t.Errorf("HitHandle at %v = %d, want %d", c.at, got, c.want)
		}
	}
	if got := HitHandle(nil, Pt{}, HandleReach); got != -1 {
		t.Errorf("no handles: %d", got)
	}
}

func TestBounds(t *testing.T) {
	if _, _, ok := Bounds(&Scene{}); ok {
		t.Error("an empty scene has bounds")
	}
	s := &Scene{
		Lines:  []Line{{A: Pt{10, 20}, B: Pt{30, 5}}},
		Fills:  []Fill{{P: []Pt{{40, 50}, {45, 50}, {45, 60}}}},
		Dots:   []Dot{{At: Pt{8, 30}, R: 2}},
		Labels: []Label{{At: Pt{20, 70}, Rect: [4]Pt{{20, 70}, {70, 70}, {70, 90}, {20, 90}}}},
		Marks:  []Mark{{Price: 1e9}},
	}
	lo, hi, ok := Bounds(s)
	if !ok || lo != (Pt{6, 5}) || hi != (Pt{70, 90}) {
		t.Errorf("Bounds = %v %v %v", lo, hi, ok)
	}
	// A label not placed yet counts by its point.
	s = &Scene{Labels: []Label{{At: Pt{20, 70}}}}
	if lo, hi, ok := Bounds(s); !ok || lo != (Pt{20, 70}) || hi != (Pt{20, 70}) {
		t.Errorf("a label's point: %v %v %v", lo, hi, ok)
	}
}

// zeroes makes trend, for the rest of the test, a tool that builds the shapes of two points on one spot: a
// segment and a box of no size, a dot, a label at the point, a line along the pane's edge, a fill of zero width,
// and a ray from the point.
func zeroes(t *testing.T) string {
	id := "trend"
	override(t, id, Behaviour{Build: func(d *Drawing, sp Space, st Look, out *Scene) {
		a, b := Pt{sp.X(d.Points[0].Time), sp.Y(d.Points[0].Price)}, Pt{sp.X(d.Points[1].Time), sp.Y(d.Points[1].Price)}
		if p, q, ok := ClipSegment(a, b, sp.Size()); ok {
			out.Lines = append(out.Lines, Line{A: p, B: q, Width: 0, Body: true})
		}
		if p, q, ok := Extend(a, b, sp.Size(), false, true); ok {
			out.Lines = append(out.Lines, Line{A: p, B: q, Width: 2, Body: true})
		}
		size := sp.Size()
		if p, q, ok := ClipSegment(Pt{0, 0}, Pt{0, size.Y}, size); ok {
			out.Lines = append(out.Lines, Line{A: p, B: q, Width: 1})
		}
		if p := ClipPoly(nil, []Pt{a, {b.X, a.Y}, b, {a.X, b.Y}}, size); len(p) > 0 {
			out.Fills = append(out.Fills, Fill{P: p, Body: true})
		}
		if p := ClipPoly(nil, []Pt{{a.X, 0}, {a.X, size.Y}, {a.X, size.Y}, {a.X, 0}}, size); len(p) > 0 {
			out.Fills = append(out.Fills, Fill{P: p, Body: true})
		}
		out.Dots = append(out.Dots, Dot{At: a, R: 2})
		out.Labels = append(out.Labels, Label{At: a, Lines: []string{"x"}, Body: true})
	}})
	return id
}

func TestZeroLengthShapes(t *testing.T) {
	a := Pt{30, 40}
	if p, q, ok := Extend(a, a, pane, true, true); ok {
		t.Errorf("Extend of a point: %v %v", p, q)
	}
	if p, q, ok := ClipSegment(a, a, pane); !ok || p != a || q != a {
		t.Errorf("ClipSegment of a point: %v %v %v", p, q, ok)
	}
	s := &Scene{Lines: []Line{{A: a, B: a, Body: true}}}
	if !Hit(s, Pt{30, 47}, 7) || Hit(s, Pt{30, 47.5}, 7) { // a width of 0: the reach alone
		t.Error("a body line of no length isn't hit by its distance to its point")
	}

	info, _ := InfoOf(zeroes(t))
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	p := Point{40 * 3600, 65000}
	d := Drawing{Info: info, Points: []Point{p, p, p}}
	var out Scene
	Build(&d, sp, Look{}, &out)
	if len(out.Lines) != 2 || len(out.Fills) != 0 || len(out.Dots) != 1 || len(out.Labels) != 1 {
		t.Errorf("the scene of a drawing on one spot: %d lines, %d fills, %d dots, %d labels",
			len(out.Lines), len(out.Fills), len(out.Dots), len(out.Labels))
	}
	noNaN(t, &out)
	at := Pt{sp.X(p.Time), sp.Y(p.Price)}
	if !Hit(&out, Pt{at.X + 3, at.Y}, BodyReach) {
		t.Error("the drawing on one spot isn't hit 7 dp from it")
	}
}

// noNaN fails for a number in s that isn't finite.
func noNaN(t *testing.T, s *Scene) {
	t.Helper()
	bad := func(what string, vs ...float64) {
		for _, v := range vs {
			if !finite(v) {
				t.Errorf("%s has %v", what, v)
				return
			}
		}
	}
	for _, l := range s.Lines {
		bad("a line", l.A.X, l.A.Y, l.B.X, l.B.Y, l.Width, l.Head, l.Pattern[0], l.Pattern[1], l.Phase)
	}
	for _, f := range s.Fills {
		for _, p := range f.P {
			bad("a fill", p.X, p.Y)
		}
	}
	for _, l := range s.Labels {
		bad("a label", l.At.X, l.At.Y, l.Size, l.Angle, l.MinWidth, l.PadX, l.PadY, l.Radius, l.LineGap)
	}
	for _, d := range s.Dots {
		bad("a dot", d.At.X, d.At.Y, d.R)
	}
	for _, m := range s.Marks {
		if m.OnTime {
			bad("a mark", m.Time)
		} else {
			bad("a mark", m.Price)
		}
	}
}

// odd makes trend, for the rest of the test, a tool whose Build puts in what a tool mustn't: a line far
// out of the pane, a fill half out of it, and a NaN in each kind of thing, as a log scale gives for a price
// at or below zero.
func odd(t *testing.T) string {
	id := "trend"
	nan := math.NaN()
	override(t, id, Behaviour{Build: func(d *Drawing, sp Space, st Look, out *Scene) {
		out.Lines = append(out.Lines,
			Line{A: Pt{-1e7, 300}, B: Pt{1e7, 300}, Width: 2, Body: true},
			Line{A: Pt{nan, 300}, B: Pt{10, 300}, Width: 2},
			Line{A: Pt{10, 10}, B: Pt{20, 20}, Width: math.Inf(1)},
			Line{A: Pt{900, 10}, B: Pt{950, 20}, Width: 1},
		)
		out.Fills = append(out.Fills,
			Fill{P: []Pt{{700, 100}, {900, 100}, {900, 200}, {700, 200}}},
			Fill{P: []Pt{{1, 1}, {nan, 1}, {2, 2}}},
		)
		out.Dots = append(out.Dots, Dot{At: Pt{nan, 1}, R: 2}, Dot{At: Pt{5, 5}, R: 2})
		out.Labels = append(out.Labels, Label{At: Pt{1, math.Inf(-1)}}, Label{At: Pt{1, 1}, Size: nan}, Label{At: Pt{1, 1}, Size: 12})
		out.Marks = append(out.Marks, Mark{Price: nan}, Mark{Time: nan, OnTime: true}, Mark{Price: 5})
	}})
	return id
}

func TestBuildKeepsItsSceneInThePane(t *testing.T) {
	id := odd(t)
	info, _ := InfoOf(id)
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	d := Drawing{Info: info, Points: []Point{{0, 1}, {0, 1}, {0, 1}}}
	out := Scene{Lines: []Line{{A: Pt{1, 1}, B: Pt{2, 2}}}} // what an earlier drawing built stays
	Build(&d, sp, Look{}, &out)
	noNaN(t, &out)
	if len(out.Lines) != 2 || !nearPt(out.Lines[1].A, Pt{-2, 300}) || math.Abs(out.Lines[1].B.X-802) > 1e-6 || out.Lines[1].B.Y != 300 {
		t.Errorf("lines: %v", out.Lines)
	}
	if len(out.Fills) != 1 || !samePoly(out.Fills[0].P, []Pt{{700, 100}, {800, 100}, {800, 200}, {700, 200}}) {
		t.Errorf("fills: %v", out.Fills)
	}
	if len(out.Dots) != 1 || len(out.Labels) != 1 || len(out.Marks) != 1 {
		t.Errorf("%d dots, %d labels, %d marks; want one of each", len(out.Dots), len(out.Labels), len(out.Marks))
	}
}

func TestBuildDrawsOnlyWhatIsBuilt(t *testing.T) {
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	var out Scene
	// A tool that isn't registered, and a drawing that didn't decode.
	free(t, "trend")
	info, _ := InfoOf("trend")
	Build(&Drawing{Info: info, Points: []Point{{0, 1}, {0, 1}, {0, 1}}}, sp, Look{}, &out)
	Build(&Drawing{}, sp, Look{}, &out)
	if hs := HandlesOf(&Drawing{Info: info, Points: []Point{{0, 1}}}, sp, nil); len(hs) != 0 {
		t.Errorf("handles of a tool that isn't built: %v", hs)
	}
	// A hidden drawing.
	info, _ = InfoOf(zeroes(t))
	d := Drawing{Info: info, Points: []Point{{0, 1}, {0, 1}, {0, 1}}}
	d.Raw.Hidden = new(true)
	Build(&d, sp, Look{}, &out)
	if len(out.Lines)+len(out.Fills)+len(out.Labels)+len(out.Dots)+len(out.Marks) != 0 {
		t.Errorf("a scene: %+v", out)
	}
}

func TestHandlesOf(t *testing.T) {
	id := zeroes(t)
	info, _ := InfoOf(id)
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	d := Drawing{Info: info, Points: []Point{{49 * 3600, 70000}, {48 * 3600, 69000}}}
	// Without a Handles of its own, a round one on each point.
	hs := HandlesOf(&d, sp, nil)
	if len(hs) != 2 || hs[0] != (Handle{At: Pt{700, 0}, Shape: ShapeDefault}) || hs[1] != (Handle{At: Pt{694, 50}, Shape: ShapeDefault}) {
		t.Errorf("handles: %v", hs)
	}
	// None while it is locked.
	d.Raw.Locked = new(true)
	if hs := HandlesOf(&d, sp, hs[:0]); len(hs) != 0 {
		t.Errorf("a locked drawing's handles: %v", hs)
	}
	// One at a point the space can't place is off, and has no NaN.
	d.Raw.Locked = nil
	hs = HandlesOf(&d, Linear{StepS: 3600, Spacing: 6, PerDp: 1, W: 800, H: 600}, nil)
	if len(hs) != 2 || !hs[0].Off || !hs[1].Off || hs[0].At != (Pt{}) {
		t.Errorf("handles without bars: %v", hs)
	}
}

func TestSceneReset(t *testing.T) {
	s := Scene{Lines: make([]Line, 3), Fills: make([]Fill, 2), Labels: make([]Label, 1), Dots: make([]Dot, 1), Marks: make([]Mark, 4)}
	s.Reset()
	if len(s.Lines)+len(s.Fills)+len(s.Labels)+len(s.Dots)+len(s.Marks) != 0 || cap(s.Lines) != 3 || cap(s.Marks) != 4 {
		t.Errorf("after Reset: %+v", s)
	}
}

// sweep is 1,000 scenes of one body line each, none near the pointer.
func sweep() ([]Scene, Pt) {
	scenes := make([]Scene, 1000)
	for i := range scenes {
		y := float64(i%500) + 0.5
		scenes[i].Lines = []Line{{A: Pt{0, y}, B: Pt{600, y + 50}, Color: color.NRGBA{A: 255}, Width: 2, Body: true}}
	}
	return scenes, Pt{790, 590}
}

func BenchmarkHit1000(b *testing.B) {
	scenes, at := sweep()
	b.ReportAllocs()
	for b.Loop() {
		for i := range scenes {
			if Hit(&scenes[i], at, BodyReach) {
				b.Fatal("a hit")
			}
		}
	}
}

// TestHitAllocatesNothing: a sweep of the pointer over 1,000 scenes allocates nothing.
func TestHitAllocatesNothing(t *testing.T) {
	scenes, at := sweep()
	allocs := testing.AllocsPerRun(10, func() {
		for i := range scenes {
			Hit(&scenes[i], at, BodyReach)
		}
	})
	if allocs != 0 {
		t.Errorf("a sweep allocates %v times", allocs)
	}
}

// TestHit1000IsFast holds the overview's budget, 100 µs a sweep of 1,000 scenes on the reference Mac, and
// twice that on CI's runner. Timing depends on the machine, so it runs only when TRADECRAFT_PERF_BUDGET says
// which one it is, as the chart's and the shell's budgets do (CI's perf job).
func TestHit1000IsFast(t *testing.T) {
	bound := map[string]int64{"mac": 100_000, "ci": 200_000}[os.Getenv("TRADECRAFT_PERF_BUDGET")]
	if bound == 0 {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	r := testing.Benchmark(BenchmarkHit1000)
	t.Logf("%d ns a sweep", r.NsPerOp())
	if ns := r.NsPerOp(); ns > bound {
		t.Errorf("a sweep of 1,000 scenes takes %d ns, over %d", ns, bound)
	}
}

// A handle the space can't place keeps its slot, so that the index HitHandle gives is the tool's handle
// number: a position's stop on a log scale at a price at or below zero mustn't make its width handle the stop.
func TestAHandleOffScreenKeepsItsPlace(t *testing.T) {
	override(t, "trend", Behaviour{Handles: func(d *Drawing, sp Space, dst []Handle) []Handle {
		return append(dst, Handle{At: Pt{10, 10}}, Handle{At: Pt{math.NaN(), 20}}, Handle{At: Pt{30, 30}, Square: true})
	}})
	info, _ := InfoOf("trend")
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	hs := HandlesOf(&Drawing{Info: info, Points: []Point{{0, 1}, {0, 1}}}, sp, nil)
	if len(hs) != 3 || hs[0].Off || !hs[1].Off || hs[2].Off || !finitePt(hs[1].At) {
		t.Fatalf("handles: %+v", hs)
	}
	if got := HitHandle(hs, Pt{30, 31}, HandleReach); got != 2 {
		t.Errorf("a press on the third handle takes %d", got)
	}
	if got := HitHandle(hs, Pt{0, 0}, HandleReach); got != -1 {
		t.Errorf("a press where the off handle's zero place is takes %d", got)
	}
}

// A line Build clips keeps its dashes where the tool put them, and loses an arrow head whose end it cut off.
func TestAClippedLineKeepsItsPatternAndLosesItsHead(t *testing.T) {
	override(t, "trend", Behaviour{Build: func(d *Drawing, sp Space, st Look, out *Scene) {
		out.Lines = append(out.Lines,
			Line{A: Pt{-100, 50}, B: Pt{100, 50}, Width: 1, Dash: Dashed},                                  // A cut 98 dp on
			Line{A: Pt{100, 300}, B: Pt{100, -500}, Width: 1, Head: 14},                                    // B cut: no head
			Line{A: Pt{-30, -40}, B: Pt{300, 400}, Width: 1, Head: 7, Pattern: [2]float64{5, 6}, Phase: 2}, // A cut 47.5 dp on
			Line{A: Pt{10, 20}, B: Pt{40, 60}, Width: 1, Head: 7},                                          // inside: as it was
			Line{A: Pt{-1e7 - 2, 50}, B: Pt{100, 50}, Width: 1, Pattern: [2]float64{5, 6}},                 // A cut 1e7 dp on
		)
	}})
	info, _ := InfoOf("trend")
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	var out Scene
	Build(&Drawing{Info: info, Points: []Point{{0, 1}, {0, 1}}}, sp, Look{}, &out)
	if len(out.Lines) != 5 {
		t.Fatalf("lines: %+v", out.Lines)
	}
	// A pattern's phase is within one period: 49.5 is 5.5 into the third line's 11, and 1e7 is 10 into the
	// last's, so that it keeps its digits when the chart hands it to Gio as a float32. A Dash's pattern is the
	// chart's, which reduces its phase.
	for i, want := range []struct{ phase, head float64 }{{98, 0}, {0, 0}, {5.5, 7}, {0, 7}, {10, 0}} {
		if l := out.Lines[i]; math.Abs(l.Phase-want.phase) > 1e-9 || l.Head != want.head {
			t.Errorf("line %d: phase %v, head %v; want %v, %v", i, l.Phase, l.Head, want.phase, want.head)
		}
	}
}

// A dot, a label or a handle far outside the pane is left out (a handle is Off): Gio's float32 would make an
// infinity of 1e300, and Bounds would reach it.
func TestWhatIsFarOutsideIsLeftOut(t *testing.T) {
	override(t, "trend", Behaviour{
		Build: func(d *Drawing, sp Space, st Look, out *Scene) {
			out.Dots = append(out.Dots, Dot{At: Pt{1e300, 10}, R: 2}, Dot{At: Pt{-50, 10}, R: 2})
			out.Labels = append(out.Labels, Label{At: Pt{-2e5, 10}, Size: 12}, Label{At: Pt{900, 10}, Size: 12})
		},
		Handles: func(d *Drawing, sp Space, dst []Handle) []Handle {
			return append(dst, Handle{At: Pt{10, 1e300}}, Handle{At: Pt{10, 650}})
		},
	})
	info, _ := InfoOf("trend")
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	d := Drawing{Info: info, Points: []Point{{0, 1}, {0, 1}}}
	var out Scene
	Build(&d, sp, Look{}, &out)
	if len(out.Dots) != 1 || out.Dots[0].At.X != -50 || len(out.Labels) != 1 || out.Labels[0].At.X != 900 {
		t.Errorf("dots %v, labels %v", out.Dots, out.Labels)
	}
	if lo, hi, _ := Bounds(&out); lo.X < -100 || hi.X > 1000 {
		t.Errorf("Bounds %v %v", lo, hi)
	}
	hs := HandlesOf(&d, sp, nil)
	if len(hs) != 2 || !hs[0].Off || hs[1].Off {
		t.Errorf("handles %+v", hs)
	}
}
