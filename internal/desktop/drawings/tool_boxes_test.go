package drawings

import (
	"image/color"
	"math"
	"slices"
	"testing"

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

// Four body lines round the box, 2 wide in the line's colour, and one body fill inside them at 0.2 of it.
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
		if l.A != c[i] || l.B != c[(i+1)%4] || l.Color != purple || l.Width != 2 || l.Dash != Solid || !l.Body || l.Head != 0 {
			t.Errorf("line %d is %+v", i, l)
		}
	}
	f := s.Fills[0]
	if !slices.Equal(f.P, c[:]) || f.Color != (color.NRGBA{0x9c, 0x27, 0xb0, 51}) || !f.Body {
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

// Eight handles: round ones on the four corners, the two clicked ones first, and square ones on the sides'
// middles, top and bottom ns-resize, the sides ew-resize.
func TestRectHandles(t *testing.T) {
	sp := smallSpace()
	a, b := small(100, 200), small(250, 80) // bottom left, then top right
	d := rectOf(t, nil, a, b)
	hs := HandlesOf(&d, sp, nil)
	want := []Handle{
		{At: Pt{100, 200}, Shape: ShapeDefault},
		{At: Pt{250, 80}, Shape: ShapeDefault},
		{At: Pt{100, 80}, Shape: ShapeDefault}, // the first point's time, the second's price
		{At: Pt{250, 200}, Shape: ShapeDefault},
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
	if len(style) != 3 || style[0].Kind != RowLine || style[0].Label != "Border" || style[0].Key != "color" ||
		style[1].Kind != RowCheckColor || style[1].Label != "Background" || style[1].Key != "style.fill" || style[2].Key != "style.dash" {
		t.Errorf("the Style tab is %+v", style)
	}
	if text := b.Settings[1].Rows; len(text) != 3 || text[0].Key != "style.textColor" || text[1].Key != "style.fontSize" || text[2].Kind != RowText {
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
