package drawings

import (
	"image/color"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

var purple = color.NRGBA{0x9c, 0x27, 0xb0, 0xff}

// rectOf is a Rectangle from a to b in #9c27b0, as the app writes one, with the saved style st (nil for none).
func rectOf(t *testing.T, st *state.Style, a, b Point) Drawing {
	t.Helper()
	d := drawingOf(t, "rect", st, a, b)
	if !d.Edit(func(raw *state.Drawing) { raw.Color = new("#9c27b0") }) {
		t.Fatal("the rectangle doesn't decode")
	}
	return d
}

// corners is the box from a to b in smallSpace, on screen: top left, top right, bottom right, bottom left.
func corners(a, b Point) [4]Pt {
	sp := smallSpace()
	x0, x1 := math.Min(sp.X(a.Time), sp.X(b.Time)), math.Max(sp.X(a.Time), sp.X(b.Time))
	y0, y1 := math.Min(sp.Y(a.Price), sp.Y(b.Price)), math.Max(sp.Y(a.Price), sp.Y(b.Price))
	return [4]Pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

// Four body lines round the box, 2 wide in the line's colour, and one fill inside them at 0.2 of it, a body
// only while the Rectangle is selected (TestABoxsInside); the points' marks on the axes in #2962ff, whatever
// the line's colour, as TradingView's selected Rectangle has them (the comparison of PR 6, item 3).
func TestRectScene(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(250, 80)
	d := rectOf(t, nil, a, b)
	s := sceneOf(d, sp, Look{})
	if len(s.Lines) != 4 || len(s.Fills) != 1 || len(s.Labels)+len(s.Dots) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	c := corners(a, b)
	for i, l := range s.Lines {
		if l.A != c[i] || l.B != c[(i+1)%4] || l.Color != purple || l.Width != 2 || l.Dash != Solid || !l.Body || l.Head != 0 || !l.Joined {
			t.Errorf("line %d is %+v", i, l)
		}
	}
	f := s.Fills[0]
	if !slices.Equal(f.P, c[:]) || f.Color != (color.NRGBA{0x9c, 0x27, 0xb0, 51}) || f.Body {
		t.Errorf("the fill is %+v", f)
	}
	sameMarks(t, s.Marks, []Mark{
		{Price: a.Price, Color: browserBlue}, {Price: b.Price, Color: browserBlue},
		{Time: a.Time, OnTime: true, Color: browserBlue}, {Time: b.Time, OnTime: true, Color: browserBlue},
	})

	// A dashed one's dashes go on round the box, as a stroked rectangle's do.
	dashed := rectOf(t, &state.Style{Dash: new("dashed")}, a, b)
	s = sceneOf(dashed, sp, Look{})
	along := 0.0
	for i, l := range s.Lines {
		if l.Dash != Dashed || l.Phase != along {
			t.Errorf("dashed line %d: %v, phase %v, want %v", i, l.Dash, l.Phase, along)
		}
		along += math.Hypot(l.B.X-l.A.X, l.B.Y-l.A.Y)
	}
}

// TradingView's Rectangle: #9c27b0, 2 px, solid, a fill at 0.2 and its text in the same purple at 14 (25.4).
func TestRectDefaultsArePurple(t *testing.T) {
	if !Built("rect") {
		t.Fatal("Rectangle isn't built")
	}
	s := defaults("rect")
	if s.Line != purple || s.Width != 2 || s.Dash != Solid || s.Fill != (color.NRGBA{0x9c, 0x27, 0xb0, 51}) || s.Text != purple || s.FontSize != 14 {
		t.Errorf("the defaults are %+v", s)
	}
	p := start(t, "rect")
	sp := smallSpace()
	p.Click(sp, Pt{100, 100}, Magnet{}, Mods{})
	p.Click(sp, Pt{200, 200}, Magnet{}, Mods{})
	if raw := finish(t, p, sp, "r"); raw.Color == nil || *raw.Color != "#9c27b0" || raw.Style != nil {
		t.Errorf("a new rectangle writes %s", written(t, raw))
	}
}

// A rectangle the browser made has no colour, and is drawn in its blue (overview, decision 4), with the
// fill following it.
func TestABrowserRectIsBlue(t *testing.T) {
	d := drawingOf(t, "rect", nil, small(100, 200), small(250, 80))
	if !d.Edit(func(raw *state.Drawing) { raw.Color = nil }) {
		t.Fatal("no decode")
	}
	s := sceneOf(d, smallSpace(), Look{})
	if s.Lines[0].Color != browserBlue || s.Fills[0].Color != (color.NRGBA{0x29, 0x62, 0xff, 51}) {
		t.Errorf("a browser rectangle is %v with a fill %v", s.Lines[0].Color, s.Fills[0].Color)
	}
}

// The same box whichever corner was clicked first.
func TestABoxFromAnyCorner(t *testing.T) {
	sp := smallSpace()
	tl, tr, br, bl := small(100, 80), small(250, 80), small(250, 200), small(100, 200)
	want := sceneOf(rectOf(t, nil, tl, br), sp, Look{})
	for _, pair := range [][2]Point{{br, tl}, {tr, bl}, {bl, tr}} {
		got := sceneOf(rectOf(t, nil, pair[0], pair[1]), sp, Look{})
		if !slices.Equal(got.Lines, want.Lines) || !slices.Equal(got.Fills[0].P, want.Fills[0].P) {
			t.Errorf("from %v to %v: %+v, want %+v", pair[0], pair[1], got.Lines, want.Lines)
		}
	}
	// No width or no height: the lines are there, the fill has no area and goes, and nothing is NaN.
	for _, pair := range [][2]Point{{tl, tr}, {tl, bl}, {tl, tl}} {
		s := sceneOf(rectOf(t, nil, pair[0], pair[1]), sp, Look{})
		noNaN(t, &s)
		if len(s.Lines) != 4 || len(s.Fills) != 0 {
			t.Errorf("from %v to %v: %d lines, %d fills", pair[0], pair[1], len(s.Lines), len(s.Fills))
		}
	}
}

// Eight handles: round ones on the four corners, the two clicked ones first, nwse-resize on the top left and
// bottom right and nesw-resize on the others (the comparison of PR 6, item 6), and square ones on the sides'
// middles, top and bottom ns-resize, the sides ew-resize.
func TestRectHandles(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(250, 80) // bottom left, then top right
	d := rectOf(t, nil, a, b)
	hs := HandlesOf(&d, sp, nil)
	want := []Handle{
		{At: Pt{100, 200}, Shape: ShapeNESW}, // bottom left
		{At: Pt{250, 80}, Shape: ShapeNESW},  // top right
		{At: Pt{100, 80}, Shape: ShapeNWSE},  // the first point's time, the second's price: top left
		{At: Pt{250, 200}, Shape: ShapeNWSE}, // bottom right
		{At: Pt{175, 80}, Square: true, Shape: ShapeNS},
		{At: Pt{250, 140}, Square: true, Shape: ShapeEW},
		{At: Pt{175, 200}, Square: true, Shape: ShapeNS},
		{At: Pt{100, 140}, Square: true, Shape: ShapeEW},
	}
	if !slices.Equal(hs, want) {
		t.Errorf("the handles are\n%+v, want\n%+v", hs, want)
	}
}

// A corner that wasn't clicked takes the time of one point and the price of the other; the corner opposite
// it stays where it was.
func TestDragACornerThatWasntClicked(t *testing.T) {
	sp := smallSpace()
	for _, c := range []struct {
		name string
		a, b Point
	}{
		{"clicked bottom left then top right", small(100, 200), small(250, 80)},
		{"clicked top left then bottom right", small(100, 80), small(250, 200)},
	} {
		for h := 2; h <= 3; h++ {
			d := rectOf(t, nil, c.a, c.b)
			hs := HandlesOf(&d, sp, nil)
			opposite := hs[5-h] // 2 and 3 are opposite each other
			to := Pt{hs[h].At.X - 30, hs[h].At.Y + 20}
			DragHandle(&d, sp, h, to, Magnet{}, Mods{})
			after := HandlesOf(&d, sp, nil)
			if after[h].At != to {
				t.Errorf("%s, handle %d: it went to %v, want %v", c.name, h, after[h].At, to)
			}
			if after[5-h].At != opposite.At {
				t.Errorf("%s, handle %d: the opposite corner went from %v to %v", c.name, h, opposite.At, after[5-h].At)
			}
			// Handle 2 is the first point's time and the second's price; 3 the other way round.
			owner, other := 0, 1
			if h == 3 {
				owner, other = 1, 0
			}
			if d.Points[owner].Time != sp.Time(to.X) || d.Points[other].Price != sp.Price(to.Y) ||
				d.Points[owner].Price != []Point{c.a, c.b}[owner].Price || d.Points[other].Time != []Point{c.a, c.b}[other].Time {
				t.Errorf("%s, handle %d: the points are %v", c.name, h, d.Points)
			}
		}
	}
}

// A side's middle changes one point's price, or one point's time.
func TestDragASide(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(250, 80)
	d := rectOf(t, nil, a, b)
	DragHandle(&d, sp, 4, Pt{190, 50}, Magnet{}, Mods{}) // the top side, which is b's price
	if d.Points[0] != a || d.Points[1] != (Point{b.Time, 250}) {
		t.Errorf("after the top side's drag the points are %v", d.Points)
	}
	DragHandle(&d, sp, 7, Pt{60, 170}, Magnet{}, Mods{}) // the left side, which is a's time
	if d.Points[0] != (Point{60.0 / 10 * 3600, a.Price}) || d.Points[1] != (Point{b.Time, 250}) {
		t.Errorf("after the left side's drag the points are %v", d.Points)
	}
	// Dragged past the other side, the box turns over and the handles follow their sides.
	DragHandle(&d, sp, 6, Pt{175, 10}, Magnet{}, Mods{}) // the bottom side, which is a's price
	if d.Points[0].Price != 290 || d.Points[1].Price != 250 {
		t.Errorf("after the bottom side's drag past the top the points are %v", d.Points)
	}
	if hs := HandlesOf(&d, sp, nil); hs[4].At != (Pt{155, 10}) || hs[6].At != (Pt{155, 50}) {
		t.Errorf("the top and bottom middles are %v and %v", hs[4].At, hs[6].At)
	}
}

// Half out of the pane, the fill is the part inside it, the lines are cut, and nothing is NaN.
func TestRectHalfOutOfThePane(t *testing.T) {
	sp := smallSpace()
	d := rectOf(t, nil, small(300, 100), Point{(300.0 + 5000) / 10 * 3600, 300 - 250})
	s := sceneOf(d, sp, Look{})
	noNaN(t, &s)
	if len(s.Fills) != 1 {
		t.Fatalf("%d fills", len(s.Fills))
	}
	for _, p := range s.Fills[0].P {
		if p.X < 300 || p.X > 400 || p.Y < 100 || p.Y > 250 {
			t.Errorf("the fill has %v, outside the pane's part of the box", p)
		}
	}
	for i, l := range s.Lines {
		for _, p := range []Pt{l.A, l.B} {
			if p.X > 400+Bleed {
				t.Errorf("line %d reaches %v", i, p)
			}
		}
	}
	// One whole side is right of the pane and goes.
	if len(s.Lines) != 3 {
		t.Errorf("%d lines", len(s.Lines))
	}
}

// The toolbar and the dialog of 25.2 and 25.4.
func TestRectToolbarAndSettings(t *testing.T) {
	b := behaviourOf("rect")
	wantBar := []Control{
		{LineColor, "Line tool colors", "color"},
		{FillColor, "Line tool backgrounds", "style.fill"},
		{TextColor, "Line tool text colors", "style.textColor"},
		{WidthMenu, "Line tool width", "style.width"},
		{StyleMenu, "Style", "style.dash"},
	}
	if !slices.Equal(b.Toolbar, wantBar) {
		t.Errorf("the toolbar is %+v", b.Toolbar)
	}
	var tabs []string
	for _, tab := range b.Settings {
		tabs = append(tabs, tab.Name)
	}
	if !slices.Equal(tabs, []string{"Style", "Text", "Coordinates"}) {
		t.Fatalf("the tabs are %v", tabs)
	}
	style := b.Settings[0].Rows
	// The border's style is in the Border row's popup, and the Text tab is a line's (PR 5).
	if len(style) != 2 || style[0].Kind != RowLine || style[0].Label != "Border" || style[0].Key != "color" ||
		style[1].Kind != RowCheckColor || style[1].Label != "Background" || style[1].Key != "style.fill" {
		t.Errorf("the Style tab is %+v", style)
	}
	if text := b.Settings[1].Rows; len(text) != 3 || text[0].Kind != RowTextStyle || text[0].Key != "style.textColor" ||
		text[1].Kind != RowText || text[2].Kind != RowAlign {
		t.Errorf("the Text tab is %+v", text)
	}
	if co := b.Settings[2].Rows; len(co) != 2 || co[0].Key != "points.0" || co[1].Key != "points.1" {
		t.Errorf("the Coordinates tab is %+v", co)
	}
}

// Placing a Rectangle at the fixture's points writes the fixture's drawing.
func TestRectFixture(t *testing.T) {
	placedAsTheFixture(t, "v2rct0001")
}

// The three ranges (measurements 25.4).

var (
	rangeFill = color.NRGBA{0x29, 0x62, 0xff, 38} // 0.15
	labelDark = color.NRGBA{0x22, 0x22, 0x22, 0xff}
	white     = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	black     = color.NRGBA{0, 0, 0, 0xff}
)

// rangeScene's checks shared by the three: one fill of the box in the drawing's colour at 0.15, not a body, the
// label with its lines centred over the box's middle, 10 dp above it, in the dark theme's colours.
func checkRange(t *testing.T, typ string, s Scene, box [4]Pt, lines []string) Label {
	t.Helper()
	if len(s.Fills) != 1 || !slices.Equal(s.Fills[0].P, box[:]) || s.Fills[0].Color != rangeFill || s.Fills[0].Body {
		t.Errorf("%s: the fills are %+v", typ, s.Fills)
	}
	if len(s.Labels) != 1 {
		t.Fatalf("%s: %d labels", typ, len(s.Labels))
	}
	l := s.Labels[0]
	want := Label{
		At: Pt{(box[0].X + box[1].X) / 2, box[0].Y - 10}, Lines: lines, H: AlignMiddle, V: AlignEnd, Align: AlignMiddle,
		Color: white, Size: 12, Box: true, BoxFill: labelDark, Radius: 4, PadX: 9, PadY: 6.5, LineGap: 20, Body: true,
	}
	if !slices.Equal(l.Lines, want.Lines) {
		t.Errorf("%s: the label's lines are %q, want %q", typ, l.Lines, want.Lines)
	}
	got := l
	got.Lines, want.Lines = nil, nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: the label is\n%+v, want\n%+v", typ, got, want)
	}
	sameMarks(t, s.Marks, []Mark{
		{Price: s.Marks[0].Price, Color: browserBlue}, {Price: s.Marks[1].Price, Color: browserBlue},
		{Time: s.Marks[2].Time, OnTime: true, Color: browserBlue}, {Time: s.Marks[3].Time, OnTime: true, Color: browserBlue},
	})
	return l
}

// The fill, a line on each price the box's width, an arrow up the middle from the first price to the second
// with a head of two 14 dp strokes, and a label of one line 10 dp above the box.
func TestPriceRangeScene(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(250, 80)
	d := drawingOf(t, "pricerange", nil, a, b)
	s := sceneOf(d, sp, Look{Dark: true})
	checkRange(t, "pricerange", s, corners(a, b), []string{StatsOf(sp, a, b).PriceLine(sp)})
	want := []Line{
		{A: Pt{100, 200}, B: Pt{250, 200}, Color: browserBlue, Width: 2, Body: true},
		{A: Pt{100, 80}, B: Pt{250, 80}, Color: browserBlue, Width: 2, Body: true},
		{A: Pt{175, 200}, B: Pt{175, 80}, Color: browserBlue, Width: 2, Head: 14, Body: true},
	}
	if !slices.Equal(s.Lines, want) {
		t.Errorf("the lines are\n%+v, want\n%+v", s.Lines, want)
	}
}

// The fill, a line down each side, an arrow across the middle from the first bar to the second, and a label
// of two lines: the time line and the volume line.
func TestDateRangeScene(t *testing.T) {
	sp := smallSpace()
	a, b := small(250, 200), small(100, 80) // leftward
	d := drawingOf(t, "daterange", nil, a, b)
	s := sceneOf(d, sp, Look{Dark: true})
	st := StatsOf(sp, a, b)
	checkRange(t, "daterange", s, corners(a, b), []string{st.TimeLine(), st.VolumeLine(sp)})
	if got := st.TimeLine(); got != "-15 bars, -15h" {
		t.Errorf("the time line is %q", got)
	}
	want := []Line{
		{A: Pt{250, 80}, B: Pt{250, 200}, Color: browserBlue, Width: 2, Body: true},
		{A: Pt{100, 80}, B: Pt{100, 200}, Color: browserBlue, Width: 2, Body: true},
		{A: Pt{250, 140}, B: Pt{100, 140}, Color: browserBlue, Width: 2, Head: 14, Body: true},
	}
	if !slices.Equal(s.Lines, want) {
		t.Errorf("the lines are\n%+v, want\n%+v", s.Lines, want)
	}
}

// Both arrows, no lines on the edges, and three lines in the label, 20 dp apart.
func TestMeasureScene(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(250, 80)
	d := drawingOf(t, "measure", nil, a, b)
	s := sceneOf(d, sp, Look{Dark: true})
	st := StatsOf(sp, a, b)
	l := checkRange(t, "measure", s, corners(a, b), []string{st.PriceLine(sp), st.TimeLine(), st.VolumeLine(sp)})
	if l.LineGap != 20 {
		t.Errorf("the lines are %v apart", l.LineGap)
	}
	want := []Line{
		{A: Pt{100, 140}, B: Pt{250, 140}, Color: browserBlue, Width: 2, Head: 14, Body: true},
		{A: Pt{175, 200}, B: Pt{175, 80}, Color: browserBlue, Width: 2, Head: 14, Body: true},
	}
	if !slices.Equal(s.Lines, want) {
		t.Errorf("the lines are\n%+v, want\n%+v", s.Lines, want)
	}
}

// Drawn downward, the label is 10 dp under the box, the colours are the drawing's own and the arrow points
// down (measurements 30.4).
func TestADownwardRangesLabelIsUnderTheBox(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 80), small(250, 200)
	for _, typ := range []string{"pricerange", "measure"} {
		s := sceneOf(drawingOf(t, typ, nil, a, b), sp, Look{Dark: true})
		l := s.Labels[0]
		if l.At != (Pt{175, 210}) || l.V != AlignStart || l.BoxFill != labelDark || l.Color != white || s.Fills[0].Color != rangeFill {
			t.Errorf("%s: the label is %+v", typ, l)
		}
		arrow := s.Lines[len(s.Lines)-1]
		if arrow.A != (Pt{175, 80}) || arrow.B != (Pt{175, 200}) || arrow.Color != browserBlue {
			t.Errorf("%s: the arrow is %+v", typ, arrow)
		}
		if l.Lines[0][:len("−")] != "−" {
			t.Errorf("%s: the price line is %q", typ, l.Lines[0])
		}
	}
}

// The label is #222222 with white text in the dark theme, white with black text in the light one.
func TestRangeLabelFollowsTheTheme(t *testing.T) {
	sp := smallSpace()
	d := drawingOf(t, "pricerange", nil, small(100, 200), small(250, 80))
	if l := sceneOf(d, sp, Look{Dark: true}).Labels[0]; l.BoxFill != labelDark || l.Color != white {
		t.Errorf("dark: %v on %v", l.Color, l.BoxFill)
	}
	if l := sceneOf(d, sp, Look{}).Labels[0]; l.BoxFill != white || l.Color != black {
		t.Errorf("light: %v on %v", l.Color, l.BoxFill)
	}
}

// The browser's saved measure, which has no colour and goes down, decodes and is a Date and price range in
// TradingView's blue.
func TestABrowserMeasureIsADateAndPriceRange(t *testing.T) {
	b, err := os.ReadFile("../../state/testdata/browser-full.json")
	if err != nil {
		t.Fatal(err)
	}
	st, err := state.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	ds, _ := st.Drawings.Get(fixtureSymbol)
	raw := byID(t, ds, "imxdbxvcv9")
	d, ok := Decode(raw)
	if !ok || d.Info.Name != "Date and price range" {
		t.Fatalf("the browser's measure decodes as %v, %v", d.Info, ok)
	}
	var bars []series.Candle
	for tm := int64(1795521600) - 10*3600; tm <= 1795780800+10*3600; tm += 3600 {
		bars = append(bars, series.Candle{Time: tm, Close: 40000, Volume: 2})
	}
	sp := Linear{Bars: bars, StepS: 3600, Spacing: 6, Right: 6 * float64(len(bars)-1), Top: 50000, PerDp: 20, W: 800, H: 600, Min: 0.01}
	s := sceneOf(d, sp, Look{Dark: true})
	if len(s.Fills) != 1 || s.Fills[0].Color != rangeFill || len(s.Lines) != 2 || len(s.Labels) != 1 || len(s.Labels[0].Lines) != 3 {
		t.Fatalf("its scene is %+v", s)
	}
	if l := s.Labels[0]; l.V != AlignStart || l.Lines[1] != "72 bars, 3d" {
		t.Errorf("its label is %+v", l)
	}
}

// Two round handles on the clicked corners; each is its point.
func TestRangeHandles(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(250, 80)
	for _, typ := range []string{"pricerange", "daterange", "measure"} {
		d := drawingOf(t, typ, nil, a, b)
		hs := HandlesOf(&d, sp, nil)
		if !slices.Equal(hs, []Handle{{At: Pt{100, 200}, Shape: ShapeDefault}, {At: Pt{250, 80}, Shape: ShapeDefault}}) {
			t.Errorf("%s: the handles are %+v", typ, hs)
		}
		DragHandle(&d, sp, 1, Pt{300, 50}, Magnet{}, Mods{})
		if d.Points[0] != a || d.Points[1] != small(300, 50) {
			t.Errorf("%s: after a drag of the second handle the points are %v", typ, d.Points)
		}
	}
}

// The ranges' toolbar and dialog (25.2, 25.4), and their defaults: #2962ff, 2 dp, the fill at 0.15.
func TestRangeToolbarAndSettings(t *testing.T) {
	for _, typ := range []string{"pricerange", "daterange", "measure"} {
		b := behaviourOf(typ)
		if b == nil {
			t.Fatalf("%s isn't built", typ)
		}
		want := []Control{
			{LineColor, "Color", "color"},
			{FillColor, "Background color", "style.fill"},
			{TextColor, "Line tool text colors", "style.textColor"},
			{WidthMenu, "Line tool width", "style.width"},
		}
		if !slices.Equal(b.Toolbar, want) {
			t.Errorf("%s: the toolbar is %+v", typ, b.Toolbar)
		}
		if len(b.Settings) != 3 || len(b.Settings[0].Rows) != 2 || b.Settings[0].Rows[0].Kind != RowLine ||
			b.Settings[0].Rows[1].Kind != RowCheckColor || b.Settings[0].Rows[1].Key != "style.fill" ||
			b.Settings[1].Name != "Text" || b.Settings[2].Name != "Coordinates" {
			t.Errorf("%s: the dialog is %+v", typ, b.Settings)
		}
		if s := defaults(typ); s.Line != browserBlue || s.Width != 2 || s.Fill != rangeFill {
			t.Errorf("%s: the defaults are %+v", typ, s)
		}
	}
}

// Placing each range at the fixture's points writes the fixture's drawing.
func TestRangeFixtures(t *testing.T) {
	placedAsTheFixture(t, "v2prr0001")
	placedAsTheFixture(t, "v2drr0001")
	placedAsTheFixture(t, "v2msr0001")
}

// On an inverted scale the label is still where the price arrow points: under the box for a rise, which
// goes down the screen, and above it for a fall; the colours stay by price (P: not tried on TradingView).
func TestARangesLabelOnAnInvertedScale(t *testing.T) {
	sp := smallSpace()
	sp.Inverted = true
	rise := Point{100.0 / 10 * 3600, 100}
	top := Point{250.0 / 10 * 3600, 220}
	for _, c := range []struct {
		name  string
		a, b  Point
		under bool
	}{{"a rise", rise, top, true}, {"a fall", top, rise, false}} {
		s := sceneOf(drawingOf(t, "pricerange", nil, c.a, c.b), sp, Look{Dark: true})
		l, box := s.Labels[0], s.Fills[0].P
		ys := []float64{box[0].Y, box[2].Y}
		y0, y1 := min(ys[0], ys[1]), max(ys[0], ys[1])
		if under := l.V == AlignStart && l.At.Y == y1+10; under != c.under || !under && (l.V != AlignEnd || l.At.Y != y0-10) {
			t.Errorf("%s: the label is at %v, %v; the box from y %v to %v", c.name, l.At, l.V, y0, y1)
		}
		m := measureLook(falls(sp, c.a, c.b))
		if (c.name == "a fall") != (m.LabelFill != browserBlue) {
			t.Errorf("%s: Measure's label is %v", c.name, m.LabelFill)
		}
	}
}

// A Rectangle's inside is a hit only while it is selected; a range's inside never is, but its edge lines,
// its arrows and its label are (the comparison with TradingView of PR 6, item 2).
func TestABoxsInside(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(250, 80)
	inside := Pt{130, 170} // off the arrows' middle lines
	rect := rectOf(t, nil, a, b)
	if s := sceneOf(rect, sp, Look{}); Hit(&s, inside, 3) {
		t.Error("an unselected Rectangle is hit inside")
	}
	if s := sceneOf(rect, sp, Look{Selected: true}); !Hit(&s, inside, 3) {
		t.Error("a selected Rectangle isn't hit inside")
	}
	if s := sceneOf(rect, sp, Look{}); !Hit(&s, Pt{175, 80}, 3) {
		t.Error("an unselected Rectangle isn't hit on its top side")
	}
	for _, typ := range []string{"pricerange", "daterange", "measure"} {
		d := drawingOf(t, typ, nil, a, b)
		for _, look := range []Look{{}, {Selected: true}} {
			if s := sceneOf(d, sp, look); Hit(&s, inside, 3) {
				t.Errorf("%s, selected %v: hit inside", typ, look.Selected)
			}
		}
		s := sceneOf(d, sp, Look{})
		if typ != "daterange" && !Hit(&s, Pt{175, 140}, 3) { // the price arrow
			t.Errorf("%s: its arrow isn't hit", typ)
		}
		if typ == "daterange" && !Hit(&s, Pt{175, 140}, 3) { // the time arrow
			t.Errorf("%s: its arrow isn't hit", typ)
		}
	}
}

// An arrow shorter than its head has no head: a Date range over two bars 10 dp apart has a shaft alone, as
// TradingView's over 6 px (the comparison of PR 6, item 10). One long enough keeps it.
func TestAShortArrowHasNoHead(t *testing.T) {
	sp := smallSpace()
	for _, c := range []struct {
		a, b Point
		head float64
	}{{small(100, 200), small(110, 80), 0}, {small(100, 200), small(250, 80), 14}} {
		s := sceneOf(drawingOf(t, "daterange", nil, c.a, c.b), sp, Look{})
		if arrow := s.Lines[len(s.Lines)-1]; arrow.Head != c.head {
			t.Errorf("from %v to %v: the arrow's head is %v, want %v", c.a, c.b, arrow.Head, c.head)
		}
	}
}
