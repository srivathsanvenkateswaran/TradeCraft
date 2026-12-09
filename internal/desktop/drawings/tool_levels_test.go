package drawings

import (
	"encoding/json"
	"image/color"
	"math"
	"slices"
	"testing"

	"tradecraft/internal/state"
)

// The Parallel channel (measurements 25.4, 30.4).

var blueFill = color.NRGBA{0x29, 0x62, 0xff, 51} // rgba(41, 98, 255, 0.2)

// channelOf is a channel through the points of smallSpace at the screen points a, b and c, in #2962ff.
func channelOf(t *testing.T, a, b, c Pt) Drawing {
	t.Helper()
	return drawingOf(t, "channel", nil, small(a.X, a.Y), small(b.X, b.Y), small(c.X, c.Y))
}

// nearPts fails unless got is want, to a millionth of a dp.
func nearPts(t *testing.T, what string, got, want Pt) {
	t.Helper()
	if math.Abs(got.X-want.X) > 1e-6 || math.Abs(got.Y-want.Y) > 1e-6 {
		t.Errorf("%s is %v, want %v", what, got, want)
	}
}

// Two body lines 2 wide, a dashed middle line 1 wide half way between them, and one body fill of the four
// corners at 0.2; the line's colour for all of them.
func TestChannelScene(t *testing.T) {
	sp := smallSpace()
	d := channelOf(t, Pt{100, 200}, Pt{250, 150}, Pt{100, 250})
	s := sceneOf(d, sp, Look{})
	if len(s.Lines) != 3 || len(s.Fills) != 1 || len(s.Labels)+len(s.Dots) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	want := [][2]Pt{{{100, 200}, {250, 150}}, {{100, 250}, {250, 200}}, {{100, 225}, {250, 175}}}
	for i, l := range s.Lines {
		nearPts(t, "a line's A", l.A, want[i][0])
		nearPts(t, "a line's B", l.B, want[i][1])
		if l.Color != browserBlue || !l.Body || l.Dash != Solid || l.Head != 0 {
			t.Errorf("line %d is %+v", i, l)
		}
	}
	if s.Lines[0].Width != 2 || s.Lines[1].Width != 2 || s.Lines[0].Pattern != ([2]float64{}) || s.Lines[1].Pattern != ([2]float64{}) {
		t.Errorf("the outer lines are %+v and %+v", s.Lines[0], s.Lines[1])
	}
	if m := s.Lines[2]; m.Width != 1 || m.Pattern != [2]float64{5, 6} {
		t.Errorf("the middle line is %+v", m)
	}
	f := s.Fills[0]
	if len(f.P) != 4 || f.Color != blueFill || !f.Body {
		t.Fatalf("the fill is %+v", f)
	}
	for i, p := range []Pt{{100, 200}, {250, 150}, {250, 200}, {100, 250}} {
		nearPts(t, "a corner of the fill", f.P[i], p)
	}
	if !Hit(&s, Pt{175, 200}, BodyReach) {
		t.Error("a press inside the channel doesn't take it")
	}
}

// The second line is the first moved on screen, so the two are parallel on screen in a logarithmic space too.
func TestChannelIsParallelOnScreen(t *testing.T) {
	for _, sp := range []Linear{
		smallSpace(),
		{Bars: hours(50), StepS: 3600, Spacing: 10, Right: 490, Top: 1000, PerDp: 0.004, W: 400, H: 300, Min: 0.01, Log: true},
	} {
		a, b, c := Pt{100, 200}, Pt{250, 120}, Pt{180, 200}
		d := drawingOf(t, "channel", nil, Point{a.X / 10 * 3600, sp.Price(a.Y)}, Point{b.X / 10 * 3600, sp.Price(b.Y)},
			Point{c.X / 10 * 3600, sp.Price(c.Y)})
		s := sceneOf(d, sp, Look{})
		l0, l1 := s.Lines[0], s.Lines[1]
		if l0.A.X != l1.A.X || l0.B.X != l1.B.X || math.Abs((l1.A.Y-l0.A.Y)-(l1.B.Y-l0.B.Y)) > 1e-9 {
			t.Errorf("log %v: the lines are %v–%v and %v–%v", sp.Log, l0.A, l0.B, l1.A, l1.B)
		}
	}
}

// A third point the browser saved on any bar: the offset is measured at its own bar, as drawings.js has it,
// c.y − (a.y + (b.y − a.y)(c.x − a.x)/(b.x − a.x)).
func TestChannelThirdPointAnywhere(t *testing.T) {
	sp := smallSpace()
	a, b := Pt{100, 200}, Pt{300, 100}
	for _, tc := range []struct {
		c   Pt
		off float64
	}{
		{Pt{200, 250}, 100}, // between the two: the line is at 150 there
		{Pt{150, 120}, -55}, // nearer the first, above the line (175 there)
		{Pt{350, 50}, -25},  // past the second: the line is at 75 there
	} {
		s := sceneOf(channelOf(t, a, b, tc.c), sp, Look{})
		nearPts(t, "the second line's A", s.Lines[1].A, Pt{a.X, a.Y + tc.off})
		nearPts(t, "the second line's B", s.Lines[1].B, Pt{b.X, b.Y + tc.off})
	}
}

// Both first points on one bar: the browser divides by 1 instead, so the second line is the first moved by
// the third point's distance from the first, and nothing is NaN.
func TestAChannelOnOneBar(t *testing.T) {
	sp := smallSpace()
	s := sceneOf(channelOf(t, Pt{100, 200}, Pt{100, 100}, Pt{100, 250}), sp, Look{})
	noNaN(t, &s)
	if len(s.Lines) != 3 {
		t.Fatalf("the scene is %+v", s)
	}
	nearPts(t, "the second line's A", s.Lines[1].A, Pt{100, 250})
	nearPts(t, "the second line's B", s.Lines[1].B, Pt{100, 150})
	var hs []Handle
	d := channelOf(t, Pt{100, 200}, Pt{100, 100}, Pt{200, 250})
	s = sceneOf(d, sp, Look{})
	noNaN(t, &s)
	for _, h := range HandlesOf(&d, sp, hs) {
		if !finitePt(h.At) {
			t.Errorf("a handle at %v", h.At)
		}
	}
}

// channelSpace is 400 hourly bars 6 dp apart with the last one's middle at 700, so that bars' middles are at
// 298 and 598, and prices 20 a dp down from 70,000 at the top: TradingView's pane of section 30.4.
func channelSpace() Linear {
	return Linear{Bars: hours(400), StepS: 3600, Spacing: 6, Right: 700, Top: 70000, PerDp: 20, W: 800, H: 600, Min: 0.01}
}

// Clicks at (300, 500), (600, 400) and (600, 300) save (298, 500), (598, 400) and (298, 400): the third
// point on the first point's bar at the second line's price there (measured, section 30.4).
func TestChannelFinishPutsTheThirdPointOnTheFirstsBar(t *testing.T) {
	sp := channelSpace()
	p := start(t, "channel")
	for _, at := range []Pt{{300, 500}, {600, 400}, {600, 300}} {
		p.Click(sp, at, Magnet{}, Mods{})
	}
	raw := finish(t, p, sp, "c")
	d, ok := Decode(raw)
	if !ok {
		t.Fatalf("the channel doesn't decode: %s", written(t, raw))
	}
	for i, want := range []Pt{{298, 500}, {598, 400}, {298, 400}} {
		nearPts(t, "a saved point", Pt{sp.X(d.Points[i].Time), sp.Y(d.Points[i].Price)}, want)
	}
	if raw.Color == nil || *raw.Color != "#2962ff" || raw.Style != nil {
		t.Errorf("a new channel writes %s", written(t, raw))
	}
}

// Six handles: four round ones on the lines' ends and two square ones on the outer lines' middles, which
// the pointer shows as ns-resize.
func TestChannelHandles(t *testing.T) {
	sp := smallSpace()
	d := channelOf(t, Pt{100, 200}, Pt{250, 150}, Pt{100, 250})
	hs := HandlesOf(&d, sp, nil)
	want := []Handle{
		{At: Pt{100, 200}, Shape: ShapeDefault}, {At: Pt{250, 150}, Shape: ShapeDefault},
		{At: Pt{100, 250}, Shape: ShapeDefault}, {At: Pt{250, 200}, Shape: ShapeDefault},
		{At: Pt{175, 175}, Square: true, Shape: ShapeNS}, {At: Pt{175, 225}, Square: true, Shape: ShapeNS},
	}
	if len(hs) != len(want) {
		t.Fatalf("the handles are %+v", hs)
	}
	for i := range want {
		nearPts(t, "a handle", hs[i].At, want[i].At)
		if hs[i].Square != want[i].Square || hs[i].Shape != want[i].Shape || hs[i].Off {
			t.Errorf("handle %d is %+v, want %+v", i, hs[i], want[i])
		}
	}
}

// What each handle changes (measured, section 30.4), on a line rising 1 in 3 with the second line 50 dp
// under it.
func TestChannelHandleDrags(t *testing.T) {
	sp := smallSpace()
	a, b, c := Pt{100, 200}, Pt{250, 150}, Pt{100, 250}
	screen := func(d Drawing) []Pt {
		var out []Pt
		for _, p := range d.Points {
			out = append(out, Pt{sp.X(p.Time), sp.Y(p.Price)})
		}
		return out
	}
	width := func(d Drawing) (atA, atB float64) {
		s := sceneOf(d, sp, Look{})
		return s.Lines[1].A.Y - s.Lines[0].A.Y, s.Lines[1].B.Y - s.Lines[0].B.Y
	}
	for _, tc := range []struct {
		name  string
		h     int
		to    Pt
		want  [3]Pt
		width float64 // the width in dp after it, at both ends
	}{
		// Either line's left end moves the first and third points together, by the same bars and price.
		{"the first line's left end", 0, Pt{120, 210}, [3]Pt{{120, 210}, b, {120, 260}}, 50},
		{"the second line's left end", 2, Pt{120, 260}, [3]Pt{{120, 210}, b, {120, 260}}, 50},
		// Either right end moves the second point alone; the second line's right end follows it.
		{"the first line's right end", 1, Pt{300, 100}, [3]Pt{a, {300, 100}, c}, 50},
		{"the second line's right end", 3, Pt{300, 150}, [3]Pt{a, {300, 100}, c}, 50},
		// The square on the first line: dragged 30 right and 40 up from its middle (175, 175), the line,
		// 10 dp higher there, moves 30 up to pass through the pointer; the second line stays.
		{"the first line's square", 4, Pt{205, 135}, [3]Pt{{100, 170}, {250, 120}, c}, 80},
		// The square on the second line: only the third point's price changes.
		{"the second line's square", 5, Pt{205, 245}, [3]Pt{a, b, {100, 280}}, 80},
	} {
		d := channelOf(t, a, b, c)
		DragHandle(&d, sp, tc.h, tc.to, Magnet{}, Mods{})
		got := screen(d)
		for i := range 3 {
			nearPts(t, tc.name+": a point", got[i], tc.want[i])
		}
		if wa, wb := width(d); math.Abs(wa-tc.width) > 1e-9 || math.Abs(wb-tc.width) > 1e-9 {
			t.Errorf("%s: the width is %v and %v, want %v", tc.name, wa, wb, tc.width)
		}
	}
}

// A drag of a right end on a channel the browser made, whose third point isn't on the first point's bar,
// keeps the width on screen and saves the third point as the app does.
func TestABrowserChannelsHandleDrag(t *testing.T) {
	sp := smallSpace()
	d := channelOf(t, Pt{100, 200}, Pt{300, 100}, Pt{200, 250}) // the second line 100 dp under the first
	DragHandle(&d, sp, 1, Pt{300, 50}, Magnet{}, Mods{})
	s := sceneOf(d, sp, Look{})
	if w := s.Lines[1].A.Y - s.Lines[0].A.Y; math.Abs(w-100) > 1e-9 {
		t.Errorf("the width is %v, want 100", w)
	}
	nearPts(t, "the third point", Pt{sp.X(d.Points[2].Time), sp.Y(d.Points[2].Price)}, Pt{100, 300})
}

// The marks: the first point's price, the second's, and the second line's at the second point's bar; the two
// points' bars.
func TestChannelMarks(t *testing.T) {
	sp := smallSpace()
	d := channelOf(t, Pt{100, 200}, Pt{250, 150}, Pt{100, 250})
	s := sceneOf(d, sp, Look{})
	a, b := d.Points[0], d.Points[1]
	sameMarks(t, s.Marks, []Mark{
		{Price: a.Price, Color: browserBlue}, {Price: b.Price, Color: browserBlue}, {Price: sp.Price(200), Color: browserBlue},
		{Time: a.Time, OnTime: true, Color: browserBlue}, {Time: b.Time, OnTime: true, Color: browserBlue},
	})
}

// After two clicks the preview's second line goes through the pointer at the second point's bar, and follows
// it; after one click the preview is the first line.
func TestChannelPreview(t *testing.T) {
	sp := smallSpace()
	p := start(t, "channel")
	p.Click(sp, Pt{100, 200}, Magnet{}, Mods{})
	one, ok := p.Preview(sp, Pt{250, 150}, Magnet{}, Mods{})
	if !ok {
		t.Fatal("no preview after one click")
	}
	s := sceneOf(one, sp, Look{})
	noNaN(t, &s)
	if len(s.Lines) != 1 || len(s.Fills) != 0 {
		t.Errorf("after one click the preview is %+v", s)
	}
	if hs := HandlesOf(&one, sp, nil); len(hs) != 2 {
		t.Errorf("after one click the preview has %d handles", len(hs))
	}
	p.Click(sp, Pt{250, 150}, Magnet{}, Mods{})
	for _, y := range []float64{260, 90} {
		d, ok := p.Preview(sp, Pt{250, y}, Magnet{}, Mods{})
		if !ok {
			t.Fatal("no preview after two clicks")
		}
		s := sceneOf(d, sp, Look{})
		nearPts(t, "the second line's right end", s.Lines[1].B, Pt{250, y})
	}
}

// The third click sets the second line through the pointer's price at the second point's bar (25.4),
// whichever bar the pointer is on: on a line rising 1 in 3 from (100, 200) to (250, 150), a third click at
// (100, 230), on the first point's bar, puts the second line 80 dp under the first, through (250, 230). The
// preview shows it there before the click.
func TestTheThirdClickIsAPriceAtTheSecondPointsBar(t *testing.T) {
	sp := smallSpace()
	for _, third := range []Pt{{100, 230}, {180, 230}, {300, 230}} {
		p := start(t, "channel")
		p.Click(sp, Pt{100, 200}, Magnet{}, Mods{})
		p.Click(sp, Pt{250, 150}, Magnet{}, Mods{})
		pre, ok := p.Preview(sp, third, Magnet{}, Mods{})
		if !ok {
			t.Fatal("no preview")
		}
		s := sceneOf(pre, sp, Look{})
		nearPts(t, "the preview's second line's A", s.Lines[1].A, Pt{100, 280})
		nearPts(t, "the preview's second line's B", s.Lines[1].B, Pt{250, 230})
		p.Click(sp, third, Magnet{}, Mods{})
		d, _ := Decode(finish(t, p, sp, "c"))
		nearPts(t, "the saved third point", Pt{sp.X(d.Points[2].Time), sp.Y(d.Points[2].Price)}, Pt{100, 280})
	}
}

// Placing a channel with its third click on the second point's bar at the second line's price there writes
// the fixture's channel, whose third point is on the first's bar.
func TestChannelFixture(t *testing.T) {
	want := byID(t, fixture(t), "v2chn0001")
	sp := fixtureSpace(t)
	a, b, c := want.Points[0], want.Points[1], want.Points[2]
	p := start(t, "channel")
	for _, pt := range []Point{{*a.Time, *a.Price}, {*b.Time, *b.Price}, {*b.Time, *b.Price + *c.Price - *a.Price}} {
		p.Click(sp, Pt{sp.X(pt.Time), sp.Y(pt.Price)}, Magnet{}, Mods{})
	}
	sameJSON(t, written(t, finish(t, p, sp, *want.ID)), written(t, want))
}

// The toolbar (25.2) and the dialog (25.4): the width button in its narrow form, and the price offset among
// the coordinates.
func TestChannelToolbarAndSettings(t *testing.T) {
	b := behaviourOf("channel")
	if b == nil {
		t.Fatal("Parallel channel isn't built")
	}
	want := []Control{
		{LineColor, "Line tool colors", "color"},
		{FillColor, "Line tool backgrounds", "style.fill"},
		{TextColor, "Line tool text colors", "style.textColor"},
		{WidthMenuNarrow, "Line tool width", "style.width"},
	}
	if !slices.Equal(b.Toolbar, want) {
		t.Errorf("the toolbar is %+v", b.Toolbar)
	}
	var names []string
	for _, tab := range b.Settings {
		names = append(names, tab.Name)
	}
	if !slices.Equal(names, []string{"Style", "Text", "Coordinates"}) {
		t.Fatalf("the tabs are %v", names)
	}
	style := b.Settings[0].Rows
	if len(style) != 2 || style[0].Kind != RowLine || style[0].Key != "color" || style[1].Kind != RowCheckColor || style[1].Key != "style.fill" {
		t.Errorf("Style is %+v", style)
	}
	coords := b.Settings[2].Rows
	if len(coords) != 3 || coords[0].Key != "points.0" || coords[1].Key != "points.1" ||
		coords[2].Kind != RowNumber || coords[2].Label != "Price offset" || coords[2].Key != "offset" {
		t.Errorf("Coordinates is %+v", coords)
	}
}

// The price offset is the second line's price less the first's at the second point's bar: on a linear
// scale, the third point's price less the first's when it is on the first's bar. Setting it moves the third
// point there.
func TestChannelOffset(t *testing.T) {
	sp := channelSpace()
	p := start(t, "channel")
	for _, at := range []Pt{{300, 500}, {600, 400}, {600, 300}} {
		p.Click(sp, at, Magnet{}, Mods{})
	}
	d, _ := Decode(finish(t, p, sp, "c"))
	if v, ok := KeyValue(&d, "offset"); !ok || v != 2000.0 {
		t.Errorf("the offset is %v, %v; want 2000", v, ok)
	}
	raw := d.Raw
	if !SetKey(&raw, "offset", -1500.0) {
		t.Fatal("SetKey of the offset isn't ok")
	}
	if *raw.Points[2].Price != *raw.Points[0].Price-1500 || *raw.Points[2].Time != *raw.Points[0].Time {
		t.Errorf("the third point is %v, %v", *raw.Points[2].Time, *raw.Points[2].Price)
	}
	// A browser's third point between the first two in time: the offset at its own time.
	b := drawingOf(t, "channel", nil, Point{0, 100}, Point{100, 200}, Point{50, 120})
	if v, _ := KeyValue(&b, "offset"); v != -30.0 {
		t.Errorf("a browser channel's offset is %v, want -30", v)
	}
	// A browser channel whose first two points are on one bar: the third point's price less the first's.
	one := drawingOf(t, "channel", nil, Point{0, 100}, Point{0, 200}, Point{50, 120})
	if v, _ := KeyValue(&one, "offset"); v != 20.0 {
		t.Errorf("a one-bar channel's offset is %v, want 20", v)
	}
}

// The Fib retracement (measurements 25.4, 30.4).

var grey = color.NRGBA{0x80, 0x80, 0x80, 0xff}

// hex is the colour #rrggbb, which must parse.
func hex(t *testing.T, s string) color.NRGBA {
	t.Helper()
	c, ok := ParseColor(s)
	if !ok {
		t.Fatalf("%q isn't a colour", s)
	}
	return c
}

// The 24 levels of the dialog in its order, each with its measured colour: the eleven that are on (25.4),
// then the thirteen that are off (30.4).
func TestDefaultFibLevels(t *testing.T) {
	want := []struct {
		v   float64
		col string
		on  bool
	}{
		{0, "#808080", true}, {0.236, "#f23645", true}, {0.382, "#ff9800", true}, {0.5, "#4caf50", true},
		{0.618, "#089981", true}, {0.786, "#00bcd4", true}, {1, "#808080", true}, {1.618, "#2962ff", true},
		{2.618, "#f23645", true}, {3.618, "#9c27b0", true}, {4.236, "#e91e63", true},
		{1.272, "#ff9800", false}, {1.414, "#f23645", false}, {2.272, "#ff9800", false}, {2.414, "#4caf50", false},
		{2, "#089981", false}, {3, "#00bcd4", false}, {3.272, "#808080", false}, {3.414, "#2962ff", false},
		{4, "#f23645", false}, {4.272, "#9c27b0", false}, {4.414, "#e91e63", false}, {4.618, "#ff9800", false},
		{4.764, "#089981", false},
	}
	got := DefaultFibLevels()
	if len(got) != len(want) {
		t.Fatalf("%d levels", len(got))
	}
	for i, w := range want {
		if got[i] != (Level{w.v, hex(t, w.col), w.on}) {
			t.Errorf("level %d is %+v, want %v %s %v", i, got[i], w.v, w.col, w.on)
		}
	}
	got[0].Value = 9
	if DefaultFibLevels()[0].Value != 0 {
		t.Error("DefaultFibLevels shares its list")
	}
}

func TestLevelText(t *testing.T) {
	for v, want := range map[float64]string{0: "0", 0.236: "0.236", 1: "1", 1.618: "1.618", 0.5: "0.5", 4.764: "4.764", -0.25: "-0.25"} {
		if got := LevelText(v); got != want {
			t.Errorf("LevelText(%v) is %q, want %q", v, got, want)
		}
	}
}

// fibSpace is a 400 × 600 pane of 50 hourly bars 10 dp apart, bar i's middle at x 10i, and prices 100 a dp
// down from 110,000 at the top: price p is at y (110,000 − p)/100.
func fibSpace() Linear {
	return Linear{Bars: hours(50), StepS: 3600, Spacing: 10, Right: 490, Top: 110000, PerDp: 100, W: 400, H: 600, Min: 0.01}
}

// fibOf is a Fib retracement from a to b, as the app writes one, with the saved style st (nil for none).
func fibOf(t *testing.T, st *state.Style, a, b Point) Drawing {
	t.Helper()
	d := drawingOf(t, "fib", st, a, b)
	if !d.Edit(func(raw *state.Drawing) { raw.Color = new("#808080") }) {
		t.Fatal("the fib doesn't decode")
	}
	return d
}

// visibleDefaults is the eleven levels that are on.
func visibleDefaults() []Level {
	var out []Level
	for _, l := range DefaultFibLevels() {
		if l.Visible {
			out = append(out, l)
		}
	}
	return out
}

// Points at 70,000 and 60,000 on bars 100 dp apart: eleven level lines 2 wide between the two bars at
// 60,000 + 10,000 · value, in their colours; ten bands between them in the colour of the level farther from
// 0 at 0.2; the diagonal dashed in #808080; a label per level 8 dp left of the lines, ending there.
func TestFibScene(t *testing.T) {
	sp := fibSpace()
	d := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	s := sceneOf(d, sp, Look{})
	levels := visibleDefaults()
	if len(s.Lines) != 12 || len(s.Fills) != 10 || len(s.Labels) != 11 || len(s.Dots) != 0 {
		t.Fatalf("%d lines, %d fills, %d labels", len(s.Lines), len(s.Fills), len(s.Labels))
	}
	yOf := func(v float64) float64 { return sp.Y(60000 + 10000*v) }
	for i, lv := range levels {
		l := s.Lines[i]
		y := yOf(lv.Value)
		if l.A != (Pt{100, y}) || l.B != (Pt{200, y}) || l.Width != 2 || l.Color != lv.Color || !l.Body || l.Dash != Solid {
			t.Errorf("level %v's line is %+v", lv.Value, l)
		}
		lb := s.Labels[i]
		text := LevelText(lv.Value) + " (" + sp.PriceText(60000+10000*lv.Value) + ")"
		if lb.At != (Pt{92, y}) || lb.H != AlignEnd || lb.V != AlignMiddle || lb.Size != 12 || lb.Color != lv.Color ||
			len(lb.Lines) != 1 || lb.Lines[0] != text || lb.Box {
			t.Errorf("level %v's label is %+v, want %q", lv.Value, lb, text)
		}
	}
	if got := s.Labels[4].Lines[0]; got != "0.618 (66,180.00)" {
		t.Errorf("0.618's label reads %q", got)
	}
	// The bands, by value: each between two neighbours in the farther one's colour.
	for i := range 10 {
		lo, hi := levels[i], levels[i+1]
		f := s.Fills[i]
		want := hi.Color
		want.A = 51
		box := []Pt{{100, yOf(lo.Value)}, {200, yOf(lo.Value)}, {200, yOf(hi.Value)}, {100, yOf(hi.Value)}}
		if !slices.Equal(f.P, box) || f.Color != want || !f.Body {
			t.Errorf("the band from %v to %v is %+v", lo.Value, hi.Value, f)
		}
	}
	diag := s.Lines[11]
	if diag.A != (Pt{100, 400}) || diag.B != (Pt{200, 500}) || diag.Color != grey || diag.Width != 2 || diag.Dash != Dashed || !diag.Body {
		t.Errorf("the diagonal is %+v", diag)
	}
}

// Drawn downward the first click is still level 1 and the second level 0: 1.618 is past level 1, below it.
func TestAFibEitherWay(t *testing.T) {
	sp := fibSpace()
	d := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 80000})
	s := sceneOf(d, sp, Look{})
	levels := visibleDefaults()
	at := func(v float64) float64 {
		i := slices.IndexFunc(levels, func(l Level) bool { return l.Value == v })
		return s.Lines[i].A.Y
	}
	if at(1) != sp.Y(70000) || at(0) != sp.Y(80000) || !(at(1.618) > at(1)) {
		t.Errorf("level 1 at %v, 0 at %v, 1.618 at %v", at(1), at(0), at(1.618))
	}
	// Bands are by value whichever way the fib goes: the first is from 0 to 0.236, in 0.236's red.
	if len(s.Fills) == 0 || s.Fills[0].Color != (color.NRGBA{0xf2, 0x36, 0x45, 51}) || s.Fills[0].P[0].Y != sp.Y(80000) {
		t.Errorf("the bands are %+v", s.Fills)
	}
}

// Both points at one price: every level is on it, the bands have no height and go, and nothing is NaN.
func TestAFlatFib(t *testing.T) {
	sp := fibSpace()
	d := fibOf(t, nil, Point{10 * 3600, 65000}, Point{20 * 3600, 65000})
	s := sceneOf(d, sp, Look{})
	noNaN(t, &s)
	if len(s.Lines) != 12 || len(s.Fills) != 0 || len(s.Labels) != 11 {
		t.Fatalf("%d lines, %d fills, %d labels", len(s.Lines), len(s.Fills), len(s.Labels))
	}
	for _, l := range s.Lines[:11] {
		if l.A.Y != sp.Y(65000) {
			t.Errorf("a level at %v", l.A.Y)
		}
	}
	if s.Labels[10].Lines[0] != "4.236 (65,000.00)" {
		t.Errorf("4.236 reads %q", s.Labels[10].Lines[0])
	}
}

// A fib whose 4.236 level is 5,000 dp under the pane: no line or band has a point outside the pane, and the
// labels of the levels off it aren't in the scene.
func TestFibFarLevelsAreClipped(t *testing.T) {
	sp := Linear{Bars: hours(50), StepS: 3600, Spacing: 10, Right: 490, Top: 70000, PerDp: 10, W: 400, H: 600, Min: 0.01}
	// Level 0 at y 200, level 1 at y 1,475: 4.236 at 5,601.
	d := fibOf(t, nil, Point{10 * 3600, sp.Price(1475)}, Point{20 * 3600, sp.Price(200)})
	s := sceneOf(d, sp, Look{})
	noNaN(t, &s)
	for _, l := range s.Lines {
		for _, p := range []Pt{l.A, l.B} {
			if p.Y < -Bleed || p.Y > 600+Bleed {
				t.Errorf("a line reaches %v", p)
			}
		}
	}
	for _, f := range s.Fills {
		for _, p := range f.P {
			if p.Y < 0 || p.Y > 600 {
				t.Errorf("a band reaches %v", p)
			}
		}
	}
	for _, l := range s.Labels {
		if l.At.Y > 600+12 {
			t.Errorf("the label %q is at %v", l.Lines[0], l.At)
		}
	}
	if len(s.Labels) != 2 { // 0 at 200 and 0.236 at 501; 0.382 is at 687
		var texts []string
		for _, l := range s.Labels {
			texts = append(texts, l.Lines[0])
		}
		t.Errorf("the labels are %q", texts)
	}
}

// A saved list of levels replaces the default one: two levels, one of them off, draw one line and no band.
func TestFibReadsSavedLevels(t *testing.T) {
	sp := fibSpace()
	st := &state.Style{Levels: []state.FibLevel{
		{Value: new(0.5), Color: new("#ff0000"), Visible: new(true)},
		{Value: new(0.618), Visible: new(false)},
	}}
	s := sceneOf(fibOf(t, st, Point{10 * 3600, 70000}, Point{20 * 3600, 60000}), sp, Look{})
	if len(s.Lines) != 2 || len(s.Fills) != 0 || len(s.Labels) != 1 {
		t.Fatalf("%d lines, %d fills, %d labels", len(s.Lines), len(s.Fills), len(s.Labels))
	}
	if l := s.Lines[0]; l.A.Y != sp.Y(65000) || l.Color != (color.NRGBA{0xff, 0, 0, 0xff}) {
		t.Errorf("the level is %+v", l)
	}
}

// Levels edited by hand: one without a value and one whose value is text aren't drawn and are written back
// as they were; a colour that isn't one reads as the default level's of that value, or else the fib's
// #808080; 200 levels draw.
func TestOddLevels(t *testing.T) {
	sp := fibSpace()
	ds := parse(t, `[{"id": "f", "type": "fib", "color": "#808080",
		"points": [{"time": 36000, "price": 70000}, {"time": 72000, "price": 60000}],
		"style": {"levels": [
			{"color": "#ffffff", "visible": true},
			{"value": "half", "visible": true},
			{"value": 0.3, "color": "nope", "visible": true},
			{"value": 0.5, "color": "nope"}
		]}}]`)
	d, ok := Decode(ds[0])
	if !ok {
		t.Fatal("the fib doesn't decode")
	}
	s := sceneOf(d, sp, Look{})
	if len(s.Lines) != 3 || s.Lines[0].Color != grey || s.Lines[1].Color != hex(t, "#4caf50") {
		t.Errorf("the lines are %+v", s.Lines)
	}
	sameJSON(t, written(t, d.Raw), written(t, ds[0]))

	var many []state.FibLevel
	for i := range 200 {
		many = append(many, state.FibLevel{Value: new(float64(i) / 100), Visible: new(true)})
	}
	s = sceneOf(fibOf(t, &state.Style{Levels: many}, Point{10 * 3600, 70000}, Point{20 * 3600, 60000}), sp, Look{})
	if len(s.Lines) != 201 || len(s.Fills) != 199 {
		t.Errorf("200 levels: %d lines, %d bands", len(s.Lines), len(s.Fills))
	}
}

// The width is every level's line's and the diagonal's.
func TestFibWidth(t *testing.T) {
	s := sceneOf(fibOf(t, &state.Style{Width: new(4.0)}, Point{10 * 3600, 70000}, Point{20 * 3600, 60000}), fibSpace(), Look{})
	for _, l := range s.Lines {
		if l.Width != 4 {
			t.Errorf("a line %v wide", l.Width)
		}
	}
}

// Two round handles on the points; the points' prices and bars marked.
func TestFibHandlesAndMarks(t *testing.T) {
	sp := fibSpace()
	d := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	hs := HandlesOf(&d, sp, nil)
	if len(hs) != 2 || hs[0] != (Handle{At: Pt{100, 400}, Shape: ShapeDefault}) || hs[1] != (Handle{At: Pt{200, 500}, Shape: ShapeDefault}) {
		t.Errorf("the handles are %+v", hs)
	}
	sameMarks(t, sceneOf(d, sp, Look{}).Marks, []Mark{
		{Price: 70000, Color: grey}, {Price: 60000, Color: grey},
		{Time: 10 * 3600, OnTime: true, Color: grey}, {Time: 20 * 3600, OnTime: true, Color: grey},
	})
}

// The toolbar's colour button sets every level's colour, those that are off too, and the diagonal's, and
// writes the 24 levels with their values and visibility (30.4).
func TestFibColourControlSetsEveryLevel(t *testing.T) {
	b := behaviourOf("fib")
	if b == nil {
		t.Fatal("Fib retracement isn't built")
	}
	if !slices.Equal(b.Toolbar, []Control{{LineColor, "Line tool colors", "style.levels.*.color"}, {WidthMenu, "Line tool width", "style.width"}}) {
		t.Fatalf("the toolbar is %+v", b.Toolbar)
	}
	d := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	if v, ok := KeyValue(&d, b.Toolbar[0].Key); !ok || !slices.Equal(v.([]color.NRGBA), func() []color.NRGBA {
		var out []color.NRGBA
		for _, l := range visibleDefaults() {
			out = append(out, l.Color)
		}
		return out
	}()) {
		t.Errorf("the button's colours are %v, %v", v, ok)
	}
	red := color.NRGBA{0xff, 0, 0, 0xff}
	raw := d.Raw
	if !SetKey(&raw, b.Toolbar[0].Key, red) {
		t.Fatal("SetKey isn't ok")
	}
	if d.Raw.Style != nil {
		t.Error("the drawing SetKey was given a copy of changed too")
	}
	if raw.Color == nil || *raw.Color != "#ff0000" || raw.Style == nil || len(raw.Style.Levels) != 24 {
		t.Fatalf("SetKey wrote %s", written(t, raw))
	}
	for i, l := range DefaultFibLevels() {
		got := raw.Style.Levels[i]
		if got.Value == nil || *got.Value != l.Value || got.Visible == nil || *got.Visible != l.Visible || got.Color == nil || *got.Color != "#ff0000" {
			t.Errorf("level %d is %s", i, written(t, state.Drawing{Style: &state.Style{Levels: []state.FibLevel{got}}}))
		}
	}
	after, _ := Decode(raw)
	s := sceneOf(after, fibSpace(), Look{})
	for _, f := range s.Fills {
		if f.Color != (color.NRGBA{0xff, 0, 0, 51}) {
			t.Errorf("a band is %v", f.Color)
		}
	}

	// A saved list keeps its length and each level's other keys.
	st := &state.Style{Levels: []state.FibLevel{{Value: new(0.5), Extra: map[string]json.RawMessage{"zzz": json.RawMessage(`1`)}}}}
	two := fibOf(t, st, Point{10 * 3600, 70000}, Point{20 * 3600, 60000}).Raw
	SetKey(&two, "style.levels.*.color", red)
	if len(two.Style.Levels) != 1 || string(two.Style.Levels[0].Extra["zzz"]) != "1" || *two.Style.Levels[0].Color != "#ff0000" {
		t.Errorf("a saved list became %s", written(t, two))
	}
}

// A fib the browser made has no colour and no style: TradingView's levels, and the diagonal in #808080.
func TestABrowserFibGetsTradingViewsLevels(t *testing.T) {
	d := drawingOf(t, "fib", nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	if !d.Edit(func(raw *state.Drawing) { raw.Color = nil }) {
		t.Fatal("no decode")
	}
	s := sceneOf(d, fibSpace(), Look{})
	if len(s.Lines) != 12 || s.Lines[11].Color != grey || s.Lines[1].Color != hex(t, "#f23645") {
		t.Errorf("a browser fib is %+v", s.Lines)
	}
}

// Placing a fib at the fixture's points writes the fixture's fib: two points and #808080, no style.
func TestFibFixture(t *testing.T) {
	placedAsTheFixture(t, "v2fib0001")
}

// The Fib retracement's dialog (25.4, 25.5): Style has the Trend line's check and colour, the levels' width
// and the 24 level rows; Coordinates has the two points. No Text tab.
func TestFibSettings(t *testing.T) {
	b := behaviourOf("fib")
	if b == nil {
		t.Fatal("Fib retracement isn't built")
	}
	if len(b.Settings) != 2 || b.Settings[0].Name != "Style" || b.Settings[1].Name != "Coordinates" {
		t.Fatalf("the tabs are %+v", b.Settings)
	}
	style := b.Settings[0].Rows
	want := []Row{
		{Kind: RowCheckColor, Label: "Trend line", Key: "color"},
		{Kind: RowWidth, Label: "Levels line", Key: "style.width"},
		{Kind: RowLevels, Label: "Levels", Key: "style.levels"},
	}
	if len(style) != len(want) {
		t.Fatalf("Style is %+v", style)
	}
	for i := range want {
		if style[i].Kind != want[i].Kind || style[i].Label != want[i].Label || style[i].Key != want[i].Key {
			t.Errorf("Style's row %d is %+v, want %+v", i, style[i], want[i])
		}
	}
	coords := b.Settings[1].Rows
	if len(coords) != 2 || coords[0].Kind != RowPoint || coords[0].Key != "points.0" || coords[1].Kind != RowPoint || coords[1].Key != "points.1" {
		t.Errorf("Coordinates is %+v", coords)
	}
}

// The level rows' keys: style.levels is how many rows there are, and style.levels.N.visible, .value and
// .color are row N's, read from the saved list or the default one. Reading writes nothing.
func TestReadingTheLevelKeys(t *testing.T) {
	d := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	for key, want := range map[string]any{
		"style.levels":            24,
		"style.levels.0.value":    0.0,
		"style.levels.3.value":    0.5,
		"style.levels.3.color":    hex(t, "#4caf50"),
		"style.levels.3.visible":  true,
		"style.levels.11.value":   1.272,
		"style.levels.11.visible": false,
		"style.levels.23.color":   hex(t, "#089981"),
		"colorVisible":            true,
	} {
		if got, ok := KeyValue(&d, key); !ok || got != want {
			t.Errorf("%s reads %v, %v; want %v", key, got, ok, want)
		}
	}
	for _, key := range []string{"style.levels.24.value", "style.levels.-1.value", "style.levels.x.value", "style.levels.0.size"} {
		if v, ok := KeyValue(&d, key); ok {
			t.Errorf("%s reads %v", key, v)
		}
	}
	if d.Raw.Style != nil {
		t.Error("reading wrote a style")
	}

	// A saved list: its rows, a level without a value reads as none.
	st := &state.Style{Levels: []state.FibLevel{{Color: new("#ff0000")}, {Value: new(0.5), Visible: new(false)}}}
	saved := fibOf(t, st, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	for key, want := range map[string]any{
		"style.levels": 2, "style.levels.0.value": nil, "style.levels.0.color": color.NRGBA{0xff, 0, 0, 0xff},
		"style.levels.0.visible": true, "style.levels.1.visible": false, "style.levels.1.color": hex(t, "#4caf50"),
	} {
		if got, ok := KeyValue(&saved, key); !ok || got != want {
			t.Errorf("saved: %s reads %v, %v; want %v", key, got, ok, want)
		}
	}
}

// The first write of a level's key on a fib without levels writes the 24 of the default list, then the
// change; the others keep their values, colours and visibility, and their unknown keys.
func TestWritingTheLevelKeys(t *testing.T) {
	raw := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000}).Raw
	if !SetKey(&raw, "style.levels.11.visible", true) {
		t.Fatal("SetKey of a level's visibility isn't ok")
	}
	if raw.Style == nil || len(raw.Style.Levels) != 24 || !*raw.Style.Levels[11].Visible || *raw.Style.Levels[11].Value != 1.272 {
		t.Fatalf("wrote %s", written(t, raw))
	}
	d, _ := Decode(raw)
	if s := sceneOf(d, fibSpace(), Look{}); len(s.Lines) != 13 {
		t.Errorf("with 1.272 on: %d lines", len(s.Lines))
	}
	if !SetKey(&raw, "style.levels.3.value", 0.55) || !SetKey(&raw, "style.levels.3.color", hex(t, "#ffeb3b")) {
		t.Fatal("SetKey of a level's value or colour isn't ok")
	}
	if l := raw.Style.Levels[3]; *l.Value != 0.55 || *l.Color != "#ffeb3b" || !*l.Visible {
		t.Errorf("level 3 is %s", written(t, state.Drawing{Style: &state.Style{Levels: []state.FibLevel{l}}}))
	}
	if raw.Color == nil || *raw.Color != "#808080" {
		t.Error("a level's colour changed the diagonal's")
	}
	for _, bad := range []struct {
		key string
		v   any
	}{
		{"style.levels.24.value", 1.0}, {"style.levels.3.value", math.NaN()}, {"style.levels.3.value", "1"},
		{"style.levels.3.color", "#ff0000"}, {"style.levels.3.visible", 1.0}, {"style.levels.3.size", 1.0},
	} {
		before := written(t, raw)
		if SetKey(&raw, bad.key, bad.v) {
			t.Errorf("SetKey(%s, %v) is ok", bad.key, bad.v)
		}
		sameJSON(t, written(t, raw), before)
	}

	// A saved level's unknown keys stay through an edit of another level.
	st := &state.Style{Levels: []state.FibLevel{
		{Value: new(0.5), Extra: map[string]json.RawMessage{"zzz": json.RawMessage(`"keep"`)}},
		{Value: new(0.618)},
	}}
	kept := fibOf(t, st, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	raw = kept.Raw
	SetKey(&raw, "style.levels.1.color", hex(t, "#ffeb3b"))
	if string(raw.Style.Levels[0].Extra["zzz"]) != `"keep"` || len(raw.Style.Levels) != 2 {
		t.Errorf("wrote %s", written(t, raw))
	}
	if kept.Raw.Style.Levels[1].Color != nil {
		t.Error("the drawing SetKey was given a copy of changed too")
	}
}

// The Trend line's check is the style's trendLine: unticked, the diagonal isn't drawn and `color` stays as
// it was, so the levels, the marks and the browser's own levels keep their colour; ticked again, the colour
// is exactly what it was, opacity too. A colour pick leaves the check as it is.
func TestTheTrendLinesCheck(t *testing.T) {
	sp := fibSpace()
	d := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	if !d.Edit(func(raw *state.Drawing) { raw.Color = new("rgba(255, 0, 0, 0.5)") }) {
		t.Fatal("no decode")
	}
	raw := d.Raw
	if !SetKey(&raw, "colorVisible", false) || *raw.Color != "rgba(255, 0, 0, 0.5)" || raw.Style == nil ||
		raw.Style.TrendLine == nil || *raw.Style.TrendLine {
		t.Fatalf("unticked: %s", written(t, raw))
	}
	if d.Raw.Style != nil {
		t.Error("the drawing SetKey was given a copy of changed too")
	}
	off, _ := Decode(raw)
	if v, _ := KeyValue(&off, "colorVisible"); v != false {
		t.Error("it reads as ticked")
	}
	s := sceneOf(off, sp, Look{})
	if len(s.Lines) != 11 {
		t.Errorf("unticked: %d lines, want the 11 levels alone", len(s.Lines))
	}
	half := color.NRGBA{0xff, 0, 0, 128}
	for _, m := range s.Marks {
		if m.Color != half {
			t.Errorf("a mark is %v", m.Color)
		}
	}
	picked := raw
	SetKey(&picked, "style.levels.*.color", hex(t, "#2962ff"))
	if picked.Style.TrendLine == nil || *picked.Style.TrendLine {
		t.Error("a colour pick ticked the Trend line")
	}
	if !SetKey(&raw, "colorVisible", true) || *raw.Color != "rgba(255, 0, 0, 0.5)" || !*raw.Style.TrendLine {
		t.Errorf("ticked: %s", written(t, raw))
	}
	on, _ := Decode(raw)
	if s := sceneOf(on, sp, Look{}); len(s.Lines) != 12 || s.Lines[11].Color != half {
		t.Errorf("ticked: %d lines", len(s.Lines))
	}
	if !SetKey(&raw, "colorVisible", false) || SetKey(&raw, "colorVisible", 1.0) {
		t.Error("a check of the wrong kind was written")
	}
	ch := drawingOf(t, "channel", nil, small(100, 200), small(200, 150), small(100, 250))
	for _, key := range []string{"colorVisible", "style.levels", "style.levels.0.value", "style.levels.*.color"} {
		if _, ok := KeyValue(&ch, key); ok {
			t.Errorf("a channel has the Fib's %s", key)
		}
		if raw := ch.Raw; SetKey(&raw, key, true) || SetKey(&raw, key, 1.0) {
			t.Errorf("a channel's %s was written", key)
		}
	}
	f := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	if _, ok := KeyValue(&f, "offset"); ok {
		t.Error("a fib has the channel's offset")
	}
}

// A build of a Fib that hasn't changed allocates no more than a Trendline's build (the test's Linear space
// allocates in X): the labels' lines are kept on the drawing from the build before, and the bands' corners in
// the scene's memory. A moved point writes the new prices, and a copy built since doesn't change
// the lines an earlier scene has.
func TestAFibsLabelsAreWrittenOnce(t *testing.T) {
	sp := fibSpace()
	allocs := func(d Drawing) float64 {
		var s Scene
		Build(&d, sp, Look{}, &s)
		return testing.AllocsPerRun(20, func() { s.Reset(); Build(&d, sp, Look{}, &s) })
	}
	trend := allocs(drawingOf(t, "trend", nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000}))
	d := fibOf(t, nil, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	if fib := allocs(d); fib > trend {
		t.Errorf("a build of an unchanged Fib makes %v allocations, a Trendline's %v", fib, trend)
	}
	var s Scene
	Build(&d, sp, Look{}, &s)
	before := s.Labels[4].Lines
	if before[0] != "0.618 (66,180.00)" {
		t.Fatalf("0.618 reads %q", before[0])
	}
	moved := d
	moved.SetPoints([]Point{{10 * 3600, 80000}, {20 * 3600, 60000}})
	var s2 Scene
	Build(&moved, sp, Look{}, &s2)
	if got := s2.Labels[4].Lines[0]; got != "0.618 (72,360.00)" {
		t.Errorf("after the move 0.618 reads %q", got)
	}
	if before[0] != "0.618 (66,180.00)" {
		t.Errorf("the earlier scene's label became %q", before[0])
	}
	// Another price step writes the prices again.
	sp.Min = 1
	s2.Reset()
	Build(&moved, sp, Look{}, &s2)
	if got := s2.Labels[4].Lines[0]; got != "0.618 (72,360)" {
		t.Errorf("with a step of 1, 0.618 reads %q", got)
	}
}

// The scene's room for corners grows without moving the corners it gave out in the same frame, and is
// reused after Reset.
func TestScenePointsKeepEarlierCorners(t *testing.T) {
	var s Scene
	first := s.points(4)
	first[0] = Pt{1, 2}
	for range 100 {
		s.points(4)[0] = Pt{9, 9}
	}
	if first[0] != (Pt{1, 2}) || len(first) != 4 || cap(first) != 4 {
		t.Errorf("the first corners became %v (cap %d)", first, cap(first))
	}
	s.Reset()
	if allocs := testing.AllocsPerRun(10, func() { s.Reset(); s.points(4) }); allocs != 0 {
		t.Errorf("points after Reset allocates %v times", allocs)
	}
}

// On a channel whose first two points are on one bar, a square handle moves its line by the pointer's
// height from the line's middle, not by the line's height times the pointer's distance from the bar.
func TestAOneBarChannelsSquares(t *testing.T) {
	sp := smallSpace()
	screen := func(d Drawing) []Pt {
		var out []Pt
		for _, p := range d.Points {
			out = append(out, Pt{sp.X(p.Time), sp.Y(p.Price)})
		}
		return out
	}
	d := channelOf(t, Pt{100, 200}, Pt{100, 100}, Pt{100, 250}) // the middles at (100, 150) and (100, 200)
	DragHandle(&d, sp, 4, Pt{103, 152}, Magnet{}, Mods{})
	for i, want := range []Pt{{100, 202}, {100, 102}, {100, 250}} {
		nearPts(t, "the first square: a point", screen(d)[i], want)
	}
	d = channelOf(t, Pt{100, 200}, Pt{100, 100}, Pt{100, 250})
	DragHandle(&d, sp, 5, Pt{103, 205}, Magnet{}, Mods{})
	for i, want := range []Pt{{100, 200}, {100, 100}, {100, 255}} {
		nearPts(t, "the second square: a point", screen(d)[i], want)
	}
}

// A level whose colour doesn't parse takes the default level's colour for its value, or else the Fib's
// default #808080: not the saved colour, which a colour pick changes.
func TestABadLevelColourIsGrey(t *testing.T) {
	st := &state.Style{Levels: []state.FibLevel{
		{Value: new(0.3), Color: new("nope"), Visible: new(true)},
		{Value: new(0.5), Color: new("nope"), Visible: new(true)},
	}}
	d := fibOf(t, st, Point{10 * 3600, 70000}, Point{20 * 3600, 60000})
	if !d.Edit(func(raw *state.Drawing) { raw.Color = new("#ff0000") }) {
		t.Fatal("no decode")
	}
	if lv := d.Style().Levels; len(lv) != 2 || lv[0].Color != grey || lv[1].Color != hex(t, "#4caf50") {
		t.Errorf("the levels are %+v", lv)
	}
	if c, _ := KeyValue(&d, "style.levels.0.color"); c != grey {
		t.Errorf("row 0's colour reads %v", c)
	}
}
