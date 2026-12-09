package drawings

import (
	"image/color"
	"math"
	"slices"
	"testing"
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
	if !Hit(&s, Pt{175, 200}, Tolerance) {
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

// Placing a channel at the fixture's points writes the fixture's channel, whose third point is on the
// first's bar.
func TestChannelFixture(t *testing.T) {
	placedAsTheFixture(t, "v2chn0001")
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
}
