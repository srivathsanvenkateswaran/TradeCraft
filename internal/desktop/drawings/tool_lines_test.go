package drawings

import (
	"image/color"
	"math"
	"slices"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// lineSpace is 50 hourly bars, 6 dp apart with the last one's middle at 700, and prices 20 a dp down from
// 70,000 at the top.
func lineSpace() Linear {
	return Linear{Bars: hours(50), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
}

// trendOf is a Trendline from a to b, with the saved style st (nil for none).
func trendOf(t *testing.T, a, b Point, st *state.Style) Drawing {
	t.Helper()
	d, ok := Decode(state.Drawing{
		ID: new("t"), Type: new("trend"), Color: new("#2962ff"), Style: st,
		Points: []state.Point{{Time: new(a.Time), Price: new(a.Price)}, {Time: new(b.Time), Price: new(b.Price)}},
	})
	if !ok {
		t.Fatal("the trend doesn't decode")
	}
	return d
}

// TradingView's Trendline: #2962ff, 2 px, solid, with text in the line's blue at 14.
func TestTrendDefaults(t *testing.T) {
	if !Built("trend") {
		t.Fatal("Trendline isn't built")
	}
	s := behaviourOf("trend").Defaults()
	blue := color.NRGBA{0x29, 0x62, 0xff, 0xff}
	if s.Line != blue || s.Width != 2 || s.Dash != Solid || s.Text != blue || s.FontSize != 14 {
		t.Errorf("the defaults are %+v", s)
	}
}

// One body line from the first point's place to the second's, in the drawing's style.
func TestTrendScene(t *testing.T) {
	sp := lineSpace()
	a, b := Point{10 * 3600, 68000}, Point{40 * 3600, 66000}
	d := trendOf(t, a, b, nil)
	var s Scene
	Build(&d, sp, Look{}, &s)
	if len(s.Lines) != 1 || len(s.Fills)+len(s.Labels)+len(s.Dots) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	l := s.Lines[0]
	want := Line{A: Pt{sp.X(a.Time), sp.Y(a.Price)}, B: Pt{sp.X(b.Time), sp.Y(b.Price)}, Color: d.Style().Line, Width: 2, Dash: Solid, Body: true}
	if l != want {
		t.Errorf("the line is %+v, want %+v", l, want)
	}

	dashed := trendOf(t, a, b, &state.Style{Dash: new("dashed"), Width: new(3.0)})
	s.Reset()
	Build(&dashed, sp, Look{}, &s)
	if l := s.Lines[0]; l.Dash != Dashed || l.Width != 3 {
		t.Errorf("a dashed line 3 wide is %+v", l)
	}
}

// Two round handles, one on each point.
func TestTrendHandles(t *testing.T) {
	sp := lineSpace()
	a, b := Point{10 * 3600, 68000}, Point{40 * 3600, 66000}
	d := trendOf(t, a, b, nil)
	hs := HandlesOf(&d, sp, nil)
	if len(hs) != 2 {
		t.Fatalf("%d handles", len(hs))
	}
	for i, p := range []Point{a, b} {
		if h := hs[i]; h.At != (Pt{sp.X(p.Time), sp.Y(p.Price)}) || h.Square || h.Shape != ShapeDefault || h.Off {
			t.Errorf("handle %d is %+v", i, h)
		}
	}
}

// A mark on each point's price and on each point's bar, none of which stays.
func TestTrendMarks(t *testing.T) {
	a, b := Point{10 * 3600, 68000}, Point{40 * 3600, 66000}
	d := trendOf(t, a, b, nil)
	var s Scene
	Build(&d, lineSpace(), Look{Selected: true}, &s)
	want := []Mark{
		{Price: a.Price, Color: browserBlue}, {Price: b.Price, Color: browserBlue},
		{Time: a.Time, OnTime: true, Color: browserBlue}, {Time: b.Time, OnTime: true, Color: browserBlue},
	}
	if len(s.Marks) != len(want) {
		t.Fatalf("the marks are %+v", s.Marks)
	}
	for i := range want {
		if s.Marks[i] != want[i] {
			t.Errorf("mark %d is %+v, want %+v", i, s.Marks[i], want[i])
		}
	}
}

// A line from far left of the pane is cut at its edge, with its dashes where they were.
func TestTrendOffTheLeftEdgeIsClipped(t *testing.T) {
	sp := lineSpace()
	a, b := Point{-100000 * 3600, 68000}, Point{40 * 3600, 68000}
	d := trendOf(t, a, b, &state.Style{Dash: new("dotted")})
	var s Scene
	Build(&d, sp, Look{}, &s)
	if len(s.Lines) != 1 {
		t.Fatalf("%d lines", len(s.Lines))
	}
	l := s.Lines[0]
	if l.A.X != -Bleed || l.B != (Pt{sp.X(b.Time), sp.Y(b.Price)}) {
		t.Errorf("the line is from %v to %v", l.A, l.B)
	}
	if want := l.A.X - sp.X(a.Time); math.Abs(l.Phase-want) > 1e-6*want {
		t.Errorf("the phase is %v, want how far the line was cut, %v", l.Phase, want)
	}
}

// The selected Trendline's toolbar and its settings, with TradingView's names.
func TestTrendToolbarAndSettings(t *testing.T) {
	b := behaviourOf("trend")
	want := []Control{
		{LineColor, "Line tool colors", "color"},
		{TextColor, "Line tool text colors", "style.textColor"},
		{WidthMenu, "Line tool width", "style.width"},
		{StyleMenu, "Style", "style.dash"},
	}
	if len(b.Toolbar) != len(want) {
		t.Fatalf("the toolbar is %+v", b.Toolbar)
	}
	for i := range want {
		if b.Toolbar[i] != want[i] {
			t.Errorf("control %d is %+v, want %+v", i, b.Toolbar[i], want[i])
		}
	}
	type row struct {
		kind RowKind
		key  string
	}
	tabs := []struct {
		name string
		rows []row
	}{
		{"Style", []row{{RowLine, "color"}}}, // the line's style is in the colour and width popup (30.11)
		{"Text", []row{{RowTextStyle, "style.textColor"}, {RowText, "text"}, {RowAlign, "style.textAlign"}}},
		{"Coordinates", []row{{RowPoint, "points.0"}, {RowPoint, "points.1"}}},
	}
	if len(b.Settings) != len(tabs) {
		t.Fatalf("the settings are %+v", b.Settings)
	}
	for i, tab := range tabs {
		got := b.Settings[i]
		if got.Name != tab.name || len(got.Rows) != len(tab.rows) {
			t.Errorf("tab %d is %+v", i, got)
			continue
		}
		for k, r := range tab.rows {
			if got.Rows[k].Kind != r.kind || got.Rows[k].Key != r.key {
				t.Errorf("%s row %d is %+v, want %+v", tab.name, k, got.Rows[k], r)
			}
		}
	}
	if sizes := b.Settings[1].Rows[0].Options; len(sizes) == 0 || sizes[4] != "14" {
		t.Errorf("the size select has %q", sizes)
	}
	if b.Settings[2].Rows[0].Label != "#1" || b.Settings[2].Rows[1].Label != "#2" {
		t.Error("the points aren't #1 and #2")
	}
	// The alignment's defaults by tool (25.4): Top and Center, Middle for a Horizontal line, Bottom for a
	// Horizontal ray.
	for id, v := range map[string]string{"trend": "Top", "hline": "Middle", "hray": "Bottom"} {
		tabs := behaviourOf(id).Settings
		align := tabs[1].Rows[2]
		if align.Kind != RowAlign || len(align.Options) != 2 || align.Options[0] != v || align.Options[1] != "Center" {
			t.Errorf("%s's alignment row is %+v", id, align)
		}
	}
}

// Placing a Trendline at the fixture's points writes the fixture's drawing.
func TestTrendFixtureIsWhatTheAppWrites(t *testing.T) {
	want := byID(t, fixture(t), "v2trd0001")
	a, b := Point{*want.Points[0].Time, *want.Points[0].Price}, Point{*want.Points[1].Time, *want.Points[1].Price}
	// Daily bars through both points' days, prices 0.5 a dp from 72,000 at the top.
	var bars []series.Candle
	for t := a.Time - 5*86400; t <= b.Time+5*86400; t += 86400 {
		bars = append(bars, series.Candle{Time: int64(t), Open: 68000, High: 69000, Low: 67000, Close: 68500})
	}
	sp := Linear{Bars: bars, StepS: 86400, Spacing: 10, Right: 700, Top: 72000, PerDp: 0.5, W: 800, H: 20000, Min: 0.01}
	p := start(t, "trend")
	for _, pt := range []Point{a, b} {
		p.Click(sp, Pt{sp.X(pt.Time), sp.Y(pt.Price)}, Magnet{}, Mods{})
	}
	got := finish(t, p, sp, *want.ID)
	sameJSON(t, written(t, got), written(t, want))
}

// The line behaviour PR 4's Ray and Extended line take: drawn on to the pane's edges past the points, with
// the dashes in their place from the first point.
func TestLineBehaviourExtends(t *testing.T) {
	sp := lineSpace()
	a, b := Point{10 * 3600, 68000}, Point{40 * 3600, 66000}
	pa, pb := Pt{sp.X(a.Time), sp.Y(a.Price)}, Pt{sp.X(b.Time), sp.Y(b.Price)}
	for _, tc := range []struct {
		back, forth bool
	}{{false, true}, {true, true}} {
		override(t, "ray", lineBehaviour(tc.back, tc.forth))
		d := trendOf(t, a, b, &state.Style{Dash: new("dashed")})
		d.Raw.Type = new("ray")
		d, _ = Decode(d.Raw)
		var s Scene
		Build(&d, sp, Look{}, &s)
		if len(s.Lines) != 1 {
			t.Fatalf("%+v: %d lines", tc, len(s.Lines))
		}
		l := s.Lines[0]
		from, to, _ := Extend(pa, pb, sp.Size(), tc.back, tc.forth)
		if l.A != from || l.B != to || to == pb {
			t.Errorf("%+v: the line is from %v to %v, want %v to %v", tc, l.A, l.B, from, to)
		}
		if back := math.Hypot(pa.X-from.X, pa.Y-from.Y); math.Abs(l.Phase+back) > 1e-9 {
			t.Errorf("%+v: the phase is %v, want %v", tc, l.Phase, -back)
		}
	}
}

// smallSpace is a 400 × 300 pane of 50 hourly bars 10 dp apart, bar i's middle at x 10i, and prices one a
// dp up from 0 at the bottom: price p is at y 300 − p.
func smallSpace() Linear {
	return Linear{Bars: hours(50), StepS: 3600, Spacing: 10, Right: 490, Top: 300, PerDp: 1, W: 400, H: 300, Min: 0.01}
}

// small is the point of smallSpace at x, y, which must be on a bar.
func small(x, y float64) Point { return Point{x / 10 * 3600, 300 - y} }

// drawingOf is a drawing of the tool typ through the points, in #2962ff with the saved style st (nil for
// none).
func drawingOf(t *testing.T, typ string, st *state.Style, ps ...Point) Drawing {
	t.Helper()
	raw := state.Drawing{ID: new("d"), Type: new(typ), Color: new("#2962ff"), Style: st}
	for _, p := range ps {
		raw.Points = append(raw.Points, state.Point{Time: new(p.Time), Price: new(p.Price)})
	}
	d, ok := Decode(raw)
	if !ok {
		t.Fatalf("the %s doesn't decode", typ)
	}
	return d
}

// sceneOf is d's scene in sp.
func sceneOf(d Drawing, sp Space, look Look) Scene {
	var s Scene
	Build(&d, sp, look, &s)
	return s
}

// onlyLine is the one line of s, and fails unless s has one line and nothing else in the pane.
func onlyLine(t *testing.T, s Scene) Line {
	t.Helper()
	if len(s.Lines) != 1 || len(s.Fills)+len(s.Labels)+len(s.Dots) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	return s.Lines[0]
}

// The segment and on from the second point to the pane's edge: (100, 200) and (200, 150) go on to the
// right edge, which Build puts Bleed past the pane's (the brief's (400, 50) is the pane's edge itself).
func TestRayScene(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "ray", nil, small(100, 200), small(200, 150))
	l := onlyLine(t, sceneOf(d, sp, Look{}))
	if !nearPt(l.A, Pt{100, 200}) || !nearPt(l.B, Pt{400 + Bleed, 50 - Bleed/2}) {
		t.Errorf("the ray is from %v to %v", l.A, l.B)
	}
	if !l.Body || l.Width != 2 || l.Dash != Solid || l.Color != browserBlue || l.Phase != 0 {
		t.Errorf("the ray is %+v", l)
	}
}

// The line through both points from the left edge to the right one.
func TestExtendedScene(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "extended", nil, small(100, 200), small(200, 150))
	l := onlyLine(t, sceneOf(d, sp, Look{}))
	if !nearPt(l.A, Pt{-Bleed, 250 + Bleed/2}) || !nearPt(l.B, Pt{400 + Bleed, 50 - Bleed/2}) {
		t.Errorf("the extended line is from %v to %v", l.A, l.B)
	}
	// The dashes keep their place from the first point.
	if want := -math.Hypot(100+Bleed, 50+Bleed/2); math.Abs(l.Phase-want) > 1e-9 {
		t.Errorf("the phase is %v, want %v", l.Phase, want)
	}
}

// A ray whose second point is left of its first goes on to the left edge, and not to the right.
func TestRayPointingLeftEndsAtTheLeftEdge(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "ray", nil, small(200, 150), small(100, 150))
	l := onlyLine(t, sceneOf(d, sp, Look{}))
	if !nearPt(l.A, Pt{200, 150}) || !nearPt(l.B, Pt{-Bleed, 150}) {
		t.Errorf("the ray is from %v to %v", l.A, l.B)
	}
}

// A ray whose two points are on one bar and one price has no direction: no line, but its two handles, and
// its marks for the axes.
func TestARayWithoutDirection(t *testing.T) {
	sp := smallSpace()
	for _, typ := range []string{"ray", "extended"} {
		d := drawingOf(t, typ, nil, small(100, 200), small(100, 200))
		s := sceneOf(d, sp, Look{Selected: true})
		noNaN(t, &s)
		if len(s.Lines)+len(s.Fills)+len(s.Labels)+len(s.Dots) != 0 {
			t.Errorf("%s: the scene is %+v", typ, s)
		}
		if len(s.Marks) != 4 {
			t.Errorf("%s: %d marks", typ, len(s.Marks))
		}
		hs := HandlesOf(&d, sp, nil)
		if len(hs) != 2 || hs[0].At != (Pt{100, 200}) || hs[1].At != (Pt{100, 200}) || hs[0].Off || hs[1].Off {
			t.Errorf("%s: the handles are %+v", typ, hs)
		}
	}
}

// A flat extended line above the pane draws nothing.
func TestAnExtendedLineOutsideThePane(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "extended", nil, small(100, -50), small(200, -50))
	if s := sceneOf(d, sp, Look{}); len(s.Lines) != 0 {
		t.Errorf("the lines are %+v", s.Lines)
	}
}

// The whole drawn line is the body: a press on the ray past its second point takes it, as one on the
// extended line before its first does, within half the line's width and BodyReach of it (4 dp at width 2,
// 30.2).
func TestRayHitOnItsExtension(t *testing.T) {
	sp := smallSpace()
	ray := drawingOf(t, "ray", nil, small(100, 200), small(200, 150))
	s := sceneOf(ray, sp, Look{})
	// The line falls 1 in 2, so 3 dp straight below it is 2.7 dp from it and 5 dp below is 4.5.
	if !Hit(&s, Pt{300, 100 + 3}, BodyReach) {
		t.Error("a press on the ray's extension doesn't take it")
	}
	if Hit(&s, Pt{300, 100 + 5}, BodyReach) {
		t.Error("a press 4.5 dp from the ray's extension takes it")
	}
	if Hit(&s, Pt{50, 225}, BodyReach) {
		t.Error("a press before the ray's first point takes it")
	}
	ext := drawingOf(t, "extended", nil, small(100, 200), small(200, 150))
	s = sceneOf(ext, sp, Look{})
	if !Hit(&s, Pt{50, 225}, BodyReach) {
		t.Error("a press on the extended line before its first point doesn't take it")
	}
}

// fixtureSpace is daily bars through the days of the fixture's points, prices 0.5 a dp from 72,000 at the
// top.
func fixtureSpace(t *testing.T) Linear {
	t.Helper()
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, d := range fixture(t) {
		for _, p := range d.Points {
			lo, hi = math.Min(lo, *p.Time), math.Max(hi, *p.Time)
		}
	}
	var bars []series.Candle
	for t := lo - 5*86400; t <= hi+5*86400; t += 86400 {
		bars = append(bars, series.Candle{Time: int64(t), Open: 68000, High: 69000, Low: 67000, Close: 68500})
	}
	return Linear{Bars: bars, StepS: 86400, Spacing: 10, Right: 10 * float64(len(bars)), Top: 72000, PerDp: 0.5,
		W: 20000, H: 20000, Min: 0.01}
}

// placedAsTheFixture places the tool of the fixture's drawing id with a click on each of its points, and
// checks that the app writes that drawing.
func placedAsTheFixture(t *testing.T, id string) {
	t.Helper()
	want := byID(t, fixture(t), id)
	sp := fixtureSpace(t)
	p := start(t, *want.Type)
	for _, pt := range want.Points {
		p.Click(sp, Pt{sp.X(*pt.Time), sp.Y(*pt.Price)}, Magnet{}, Mods{})
	}
	got := finish(t, p, sp, *want.ID)
	sameJSON(t, written(t, got), written(t, want))
}

// Placing a Ray and an Extended line at the fixture's points writes the fixture's drawings.
func TestRayAndExtendedFixtures(t *testing.T) {
	placedAsTheFixture(t, "v2ray0001")
	placedAsTheFixture(t, "v2ext0001")
}

// sameMarks fails unless got is want.
func sameMarks(t *testing.T, got, want []Mark) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("the marks are %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("mark %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

var orange = color.NRGBA{0xff, 0x98, 0x00, 0xff}

// orangeOf is a one-point drawing of the tool typ at p in #ff9800.
func orangeOf(t *testing.T, typ string, p Point) Drawing {
	t.Helper()
	d := drawingOf(t, typ, nil, p)
	if !d.Edit(func(raw *state.Drawing) { raw.Color = new("#ff9800") }) {
		t.Fatal("the edit doesn't decode")
	}
	return d
}

// A body line across the pane at the price, in the line's style.
func TestHLineScene(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "hline", &state.Style{Dash: new("dotted"), Width: new(3.0)}, small(100, 120))
	l := onlyLine(t, sceneOf(d, sp, Look{}))
	if l.A != (Pt{0, 120}) || l.B != (Pt{400, 120}) || !l.Body || l.Dash != Dotted || l.Width != 3 || l.Color != browserBlue || l.Phase != 0 {
		t.Errorf("the line is %+v", l)
	}
	// Its time doesn't matter to the line: one saved long before the bars is drawn the same.
	far := drawingOf(t, "hline", nil, Point{-1e9, 180})
	if l := onlyLine(t, sceneOf(far, sp, Look{})); l.A != (Pt{0, 120}) || l.B != (Pt{400, 120}) {
		t.Errorf("the line of a level from long ago is from %v to %v", l.A, l.B)
	}
}

// One square handle at 90% of the pane's width on the line, which drags up and down.
func TestHLineHandle(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "hline", nil, small(100, 120))
	hs := HandlesOf(&d, sp, nil)
	if len(hs) != 1 || hs[0] != (Handle{At: Pt{360, 120}, Square: true, Shape: ShapeNS}) {
		t.Errorf("the handles are %+v", hs)
	}
}

// One price mark that stays, in the line's colour, and no time mark.
func TestHLineMarks(t *testing.T) {
	d := orangeOf(t, "hline", small(100, 120))
	for _, look := range []Look{{}, {Selected: true}} {
		s := sceneOf(d, smallSpace(), look)
		sameMarks(t, s.Marks, []Mark{{Price: 180, Color: orange, Stay: true}})
	}
}

// A drag of a Horizontal line's body changes its price only: its saved time stays what the click gave it. So
// does a drag of its handle.
func TestHLineMovesInPriceOnly(t *testing.T) {
	sp := smallSpace()
	p := small(100, 120)
	d := drawingOf(t, "hline", nil, p)
	Move(&d, sp, Pt{200, 150}, Pt{230, 170}) // 3 bars right and 20 dp down
	if got := d.Points[0]; got != (Point{p.Time, p.Price - 20}) {
		t.Errorf("after the move the point is %+v, want the time %v and the price %v", got, p.Time, p.Price-20)
	}
	DragHandle(&d, sp, 0, Pt{50, 100}, Magnet{}, Mods{})
	if got := d.Points[0]; got != (Point{p.Time, 200}) {
		t.Errorf("after the handle's drag the point is %+v", got)
	}
}

// From the point's bar on to the pane's right edge.
func TestHRayScene(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "hray", nil, small(100, 120))
	l := onlyLine(t, sceneOf(d, sp, Look{}))
	if l.A != (Pt{100, 120}) || l.B != (Pt{400, 120}) || !l.Body {
		t.Errorf("the line is %+v", l)
	}
	hs := HandlesOf(&d, sp, nil)
	if len(hs) != 1 || hs[0] != (Handle{At: Pt{100, 120}, Shape: ShapeDefault}) {
		t.Errorf("the handles are %+v", hs)
	}
}

// A Horizontal ray whose point is left of the pane starts at its left edge, which Build puts Bleed past the
// pane's, with its dashes where they were; its handle is off the pane.
func TestHRayLeftOfThePane(t *testing.T) {
	sp := smallSpace()
	p := Point{-20 * 3600, 180} // 20 bars before the first, at x −200
	d := drawingOf(t, "hray", &state.Style{Dash: new("dashed")}, p)
	l := onlyLine(t, sceneOf(d, sp, Look{}))
	if !nearPt(l.A, Pt{-Bleed, 120}) || l.B != (Pt{400, 120}) || math.Abs(l.Phase-(200-Bleed)) > 1e-9 {
		t.Errorf("the line is %+v", l)
	}
	if hs := HandlesOf(&d, sp, nil); len(hs) != 1 || !hs[0].Off {
		t.Errorf("the handles are %+v", hs)
	}
	// Right of the pane, there is nothing to draw.
	right := drawingOf(t, "hray", nil, Point{60 * 3600, 180})
	if s := sceneOf(right, sp, Look{}); len(s.Lines) != 0 {
		t.Errorf("a ray from right of the pane is %+v", s.Lines)
	}
}

// The price mark stays; the bar's shows while the ray is selected.
func TestHRayMarks(t *testing.T) {
	p := small(100, 120)
	d := orangeOf(t, "hray", p)
	s := sceneOf(d, smallSpace(), Look{})
	sameMarks(t, s.Marks, []Mark{{Price: 180, Color: orange, Stay: true}, {Time: p.Time, OnTime: true, Color: orange}})
}

// A level far above the pane draws no line and has no handle; its mark is there for the chart, which leaves
// the label of a price outside the pane out (Task D15).
func TestALevelOutsideThePaneDrawsNothing(t *testing.T) {
	sp := smallSpace()
	for _, typ := range []string{"hline", "hray"} {
		d := drawingOf(t, typ, nil, Point{10 * 3600, 5000}) // 4,700 dp above the pane
		s := sceneOf(d, sp, Look{Selected: true})
		if len(s.Lines)+len(s.Fills)+len(s.Labels)+len(s.Dots) != 0 {
			t.Errorf("%s: the scene is %+v", typ, s)
		}
		if len(s.Marks) == 0 || s.Marks[0].Price != 5000 {
			t.Errorf("%s: the marks are %+v", typ, s.Marks)
		}
		if hs := HandlesOf(&d, sp, nil); len(hs) != 1 || !hs[0].Off {
			t.Errorf("%s: the handles are %+v", typ, hs)
		}
		if _, _, ok := Bounds(&s); ok {
			t.Errorf("%s has bounds", typ)
		}
	}
}

// The levels' toolbar is Trendline's, and their dialogs have the price, with the bar for a ray, and text of
// size 12 (25.4).
func TestLevelToolbarAndSettings(t *testing.T) {
	for _, tc := range []struct {
		id   string
		part PointPart
	}{{"hline", PointPrice}, {"hray", PointBoth}} {
		b := behaviourOf(tc.id)
		if len(b.Toolbar) != len(lineToolbar) || b.Toolbar[0] != lineToolbar[0] || b.Toolbar[3] != lineToolbar[3] {
			t.Errorf("%s: the toolbar is %+v", tc.id, b.Toolbar)
		}
		if s := b.Defaults(); s.FontSize != 12 || s.Line != browserBlue || s.Width != 2 {
			t.Errorf("%s: the defaults are %+v", tc.id, s)
		}
		if len(b.Settings) != 3 || b.Settings[0].Name != "Style" || b.Settings[1].Name != "Text" || b.Settings[2].Name != "Coordinates" {
			t.Fatalf("%s: the settings are %+v", tc.id, b.Settings)
		}
		coords := b.Settings[2].Rows
		if len(coords) != 1 || coords[0].Kind != RowPoint || coords[0].Key != "points.0" || coords[0].Part != tc.part || coords[0].Options != nil {
			t.Errorf("%s: the coordinates are %+v", tc.id, coords)
		}
	}
}

// Placing a Horizontal line and a Horizontal ray at the fixture's points writes the fixture's drawings.
func TestLevelFixtures(t *testing.T) {
	placedAsTheFixture(t, "v2hln0001")
	placedAsTheFixture(t, "v2hry0001")
}

// A body line down the pane on the bar, which the chart draws on through the indicator panes.
func TestVLineScene(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "vline", &state.Style{Width: new(1.0)}, small(100, 120))
	l := onlyLine(t, sceneOf(d, sp, Look{}))
	if l.A != (Pt{100, 0}) || l.B != (Pt{100, 300}) || !l.Body || !l.Panes || l.Width != 1 || l.Color != browserBlue {
		t.Errorf("the line is %+v", l)
	}
	// Its price doesn't matter to the line: one saved far above the pane is drawn the same.
	far := drawingOf(t, "vline", nil, Point{10 * 3600, 1e6})
	if l := onlyLine(t, sceneOf(far, sp, Look{})); l.A != (Pt{100, 0}) || l.B != (Pt{100, 300}) {
		t.Errorf("the line of a vertical line far above is from %v to %v", l.A, l.B)
	}
}

// One square handle at 90% of the pane's height on the line, which drags sideways.
func TestVLineHandle(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "vline", nil, small(100, 120))
	hs := HandlesOf(&d, sp, nil)
	if len(hs) != 1 || hs[0] != (Handle{At: Pt{100, 270}, Square: true, Shape: ShapeEW}) {
		t.Errorf("the handles are %+v", hs)
	}
}

// One time mark that stays, in the line's colour, and no price mark.
func TestVLineMarks(t *testing.T) {
	p := small(100, 120)
	d := orangeOf(t, "vline", p)
	for _, look := range []Look{{}, {Selected: true}} {
		s := sceneOf(d, smallSpace(), look)
		sameMarks(t, s.Marks, []Mark{{Time: p.Time, OnTime: true, Color: orange, Stay: true}})
	}
}

// A drag of a Vertical line's body or handle changes its bar only: its saved price stays.
func TestVLineMovesInBarsOnly(t *testing.T) {
	sp := smallSpace()
	p := small(100, 120)
	d := drawingOf(t, "vline", nil, p)
	Move(&d, sp, Pt{200, 150}, Pt{230, 170}) // 3 bars right and 20 dp down
	if got := d.Points[0]; got != (Point{p.Time + 3*3600, p.Price}) {
		t.Errorf("after the move the point is %+v", got)
	}
	DragHandle(&d, sp, 0, Pt{52, 10}, Magnet{}, Mods{})
	if got := d.Points[0]; got != (Point{5 * 3600, p.Price}) {
		t.Errorf("after the handle's drag the point is %+v", got)
	}
}

// A Vertical line on a bar that scrolled out draws nothing and has no handle; its mark is there for the
// chart, which leaves the label of a time outside the pane out.
func TestAVerticalLineOutsideThePaneDrawsNothing(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "vline", nil, Point{-30 * 3600, 120}) // at x −300
	s := sceneOf(d, sp, Look{Selected: true})
	if len(s.Lines) != 0 || len(s.Marks) != 1 {
		t.Errorf("the scene is %+v", s)
	}
	if hs := HandlesOf(&d, sp, nil); len(hs) != 1 || !hs[0].Off {
		t.Errorf("the handles are %+v", hs)
	}
}

// Both lines through the point, the vertical one through the indicator panes too.
func TestCrosslineScene(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "crossline", &state.Style{Dash: new("dashed")}, small(100, 120))
	s := sceneOf(d, sp, Look{})
	if len(s.Lines) != 2 || len(s.Fills)+len(s.Labels)+len(s.Dots) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	h, v := s.Lines[0], s.Lines[1]
	if h.A != (Pt{0, 120}) || h.B != (Pt{400, 120}) || h.Panes || !h.Body || h.Dash != Dashed {
		t.Errorf("the horizontal line is %+v", h)
	}
	if v.A != (Pt{100, 0}) || v.B != (Pt{100, 300}) || !v.Panes || !v.Body || v.Dash != Dashed {
		t.Errorf("the vertical line is %+v", v)
	}
	// Above the pane its vertical line is still drawn, and the other isn't.
	above := drawingOf(t, "crossline", nil, Point{10 * 3600, 5000})
	if s := sceneOf(above, sp, Look{}); len(s.Lines) != 1 || !s.Lines[0].Panes {
		t.Errorf("a crossline above the pane draws %+v", s.Lines)
	}
}

// One round handle on the crossing, and both marks, which stay.
func TestCrosslineHandleAndMarks(t *testing.T) {
	sp := smallSpace()
	p := small(100, 120)
	d := orangeOf(t, "crossline", p)
	hs := HandlesOf(&d, sp, nil)
	if len(hs) != 1 || hs[0] != (Handle{At: Pt{100, 120}, Shape: ShapeDefault}) {
		t.Errorf("the handles are %+v", hs)
	}
	sameMarks(t, sceneOf(d, sp, Look{}).Marks, []Mark{
		{Price: p.Price, Color: orange, Stay: true}, {Time: p.Time, OnTime: true, Color: orange, Stay: true}})
	// It moves both ways.
	Move(&d, sp, Pt{200, 150}, Pt{230, 170})
	if got := d.Points[0]; got != (Point{p.Time + 3*3600, p.Price - 20}) {
		t.Errorf("after the move the point is %+v", got)
	}
}

// A Crossline has no text: its toolbar is Line tool colors, Line tool width and Style, and its dialog has
// Style and Coordinates (25.2, 25.4).
func TestCrosslineHasNoTextControl(t *testing.T) {
	b := behaviourOf("crossline")
	want := []Control{
		{LineColor, "Line tool colors", "color"},
		{WidthMenu, "Line tool width", "style.width"},
		{StyleMenu, "Style", "style.dash"},
	}
	if !slices.Equal(b.Toolbar, want) {
		t.Errorf("the toolbar is %+v", b.Toolbar)
	}
	if len(b.Settings) != 2 || b.Settings[0].Name != "Style" || b.Settings[1].Name != "Coordinates" {
		t.Fatalf("the settings are %+v", b.Settings)
	}
	if r := b.Settings[1].Rows; len(r) != 1 || r[0].Kind != RowPoint || r[0].Part != PointBoth || r[0].Options != nil {
		t.Errorf("the coordinates are %+v", r)
	}
}

// A Vertical line's dialog has Trendline's toolbar, text of size 14 and the bar alone in Coordinates.
func TestVLineToolbarAndSettings(t *testing.T) {
	b := behaviourOf("vline")
	if !slices.Equal(b.Toolbar, lineToolbar) {
		t.Errorf("the toolbar is %+v", b.Toolbar)
	}
	if s := b.Defaults(); s.FontSize != 14 {
		t.Errorf("the defaults are %+v", s)
	}
	if len(b.Settings) != 3 || b.Settings[1].Name != "Text" {
		t.Fatalf("the settings are %+v", b.Settings)
	}
	if r := b.Settings[2].Rows; len(r) != 1 || r[0].Kind != RowPoint || r[0].Part != PointBar || r[0].Options != nil {
		t.Errorf("the coordinates are %+v", r)
	}
}

// Placing a Vertical line and a Crossline at the fixture's points writes the fixture's drawings.
func TestVLineAndCrosslineFixtures(t *testing.T) {
	placedAsTheFixture(t, "v2vln0001")
	placedAsTheFixture(t, "v2crs0001")
}

// Every line tool marks the axes in its line's colour: a Trendline, a Ray and an Extended line as the
// levels do (gap 9 of the drawing-tools spec; 25.3 measured the default blue, which this keeps).
func TestLineMarksAreInTheLinesColour(t *testing.T) {
	a, b := small(100, 200), small(200, 150)
	for _, typ := range []string{"trend", "ray", "extended"} {
		d := drawingOf(t, typ, nil, a, b)
		if !d.Edit(func(raw *state.Drawing) { raw.Color = new("#ff9800") }) {
			t.Fatal("the edit doesn't decode")
		}
		s := sceneOf(d, smallSpace(), Look{Selected: true})
		sameMarks(t, s.Marks, []Mark{
			{Price: a.Price, Color: orange}, {Price: b.Price, Color: orange},
			{Time: a.Time, OnTime: true, Color: orange}, {Time: b.Time, OnTime: true, Color: orange},
		})
	}
}

// The four levels' dialogs name their one point alike, "#1" as Trendline's does: TradingView's labels for
// them weren't measured (PR 5 settles them).
func TestTheLevelsNameTheirPointAlike(t *testing.T) {
	for _, id := range []string{"hline", "hray", "vline", "crossline"} {
		tabs := behaviourOf(id).Settings
		coords := tabs[len(tabs)-1]
		if coords.Name != "Coordinates" || len(coords.Rows) != 1 || coords.Rows[0].Label != "#1" {
			t.Errorf("%s: the coordinates are %+v", id, coords)
		}
	}
}
