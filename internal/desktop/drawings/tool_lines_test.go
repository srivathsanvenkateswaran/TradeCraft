package drawings

import (
	"image/color"
	"math"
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
		{"Style", []row{{RowLine, "color"}, {RowSelect, "style.dash"}}},
		{"Text", []row{{RowColor, "style.textColor"}, {RowSelect, "style.fontSize"}, {RowText, "text"}}},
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
	style := b.Settings[0].Rows[1].Options
	if len(style) != 3 || style[0] != "Line" || style[1] != "Dashed line" || style[2] != "Dotted line" {
		t.Errorf("the style select has %q", style)
	}
	if sizes := b.Settings[1].Rows[1].Options; len(sizes) == 0 || sizes[4] != "14" {
		t.Errorf("the size select has %q", sizes)
	}
	if b.Settings[2].Rows[0].Label != "#1" || b.Settings[2].Rows[1].Label != "#2" {
		t.Error("the points aren't #1 and #2")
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
