package chart

import (
	"image/color"
	"math"
	"strconv"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// A translucent fill under the series is drawn in the colour that looks, over the pane, as the browser's
// blend of it does (theme.ForLinearBlend): the candles are drawn over it (measurements 30.11). An opaque one
// is as it is.
func TestAFillIsBlendedAsABrowserDoes(t *testing.T) {
	translucent := withAlpha(red, 51)
	c := sceneChart(t, 1, func(out *drawings.Scene) {
		out.Fills = append(out.Fills,
			drawings.Fill{P: []drawings.Pt{{X: 100, Y: 100}, {X: 200, Y: 100}, {X: 200, Y: 200}}, Color: translucent},
			drawings.Fill{P: []drawings.Pt{{X: 300, Y: 100}, {X: 400, Y: 100}, {X: 400, Y: 200}}, Color: red})
	})
	fills := shapesOf(c, shapeFill)
	if len(fills) != 2 {
		t.Fatalf("%d fills", len(fills))
	}
	if want := theme.ForLinearBlend(translucent, c.Theme.Bg); fills[0].col != want || want == translucent {
		t.Errorf("the translucent fill is %v, want %v", fills[0].col, want)
	}
	if fills[1].col != red {
		t.Errorf("the opaque fill is %v", fills[1].col)
	}
}

// Measure (measurements 24.6).

var (
	measureBlue  = theme.Hex("#2962ff")
	measureArrow = theme.Hex("#1e53e5")
	measureRed   = theme.Hex("#f7525f")
)

// measured is the scene the layer last built for the measure, and false while there is none.
func measured(c *Chart) (drawings.Scene, bool) {
	d := &c.draw
	for i := range min(len(d.shown), len(d.scenes)) {
		if d.shown[i] == &d.trans {
			return d.scenes[i], true
		}
	}
	return drawings.Scene{}, false
}

// shiftPressAt presses and lets go with Shift at bar i and price p.
func (m *mouse) shiftPressAt(i int, p float64) {
	x, y := m.at(i, p)
	m.sendMods(pointer.Press, pointer.ButtonPrimary, x, y, key.ModShift)
	m.sendMods(pointer.Release, 0, x, y, key.ModShift)
}

// From the button: the first press sets a corner and the box follows the pointer; the second freezes it,
// and the tool disarms. The scene has the box, both arrows and a label of three lines in the upward colours.
func TestMeasureFromTheButton(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	if !c.ArmTool("tool:measure") || !c.Measuring() || c.Tool() != "tool:measure" {
		t.Fatalf("Measure didn't arm: %q", c.Tool())
	}
	m.pressAt(1900, 100)
	x, y := m.at(1930, 104)
	m.hover(x, y)
	if s, ok := measured(c); !ok || len(s.Fills) != 1 {
		t.Fatalf("after one press and a move the measure is %+v, %v", s, ok)
	}
	if got := c.drawIn.trans.b; got.Time != barTime(c, 1930) {
		t.Errorf("the box follows the pointer to %v, want bar 1930's time", got)
	}
	m.pressAt(1950, 110)
	if c.Tool() != "" || c.Measuring() || !c.MeasureShown() {
		t.Errorf("after the second press the tool is %q and Measuring is %v, MeasureShown %v", c.Tool(), c.Measuring(), c.MeasureShown())
	}
	if evs := c.DrawingEvents(); !sameActs(acts(evs), []DrawAct{ToolDone}) {
		t.Errorf("the events are %v", acts(evs))
	}
	s, ok := measured(c)
	if !ok {
		t.Fatal("the frozen measure isn't drawn")
	}
	if len(s.Fills) != 1 || s.Fills[0].Color != theme.RGBA(41, 98, 255, 0.2) {
		t.Errorf("the fills are %+v", s.Fills)
	}
	if len(s.Lines) != 2 {
		t.Fatalf("the lines are %+v", s.Lines)
	}
	for _, l := range s.Lines {
		if l.Color != measureArrow || l.Width != 1 || l.Head != 7 {
			t.Errorf("an arrow is %+v", l)
		}
	}
	if len(s.Labels) != 1 || len(s.Labels[0].Lines) != 3 || s.Labels[0].BoxFill != measureBlue ||
		s.Labels[0].Color != theme.Hex("#ffffff") || s.Labels[0].V != drawings.AlignEnd {
		t.Errorf("the labels are %+v", s.Labels)
	}
	// A third move leaves it where it is.
	x, y = m.at(1990, 90)
	m.hover(x, y)
	if got := c.drawIn.trans.b; got.Time != barTime(c, 1950) {
		t.Errorf("the frozen measure moved to %v", got)
	}
}

// Shift and a press with no tool armed is the first corner of a measure.
func TestShiftPressStartsAMeasure(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	m.shiftPressAt(1900, 100)
	if !c.Measuring() || c.Tool() != "tool:measure" || c.drawIn.trans.set != 1 || c.drawIn.trans.a.Time != barTime(c, 1900) {
		t.Fatalf("after ⇧ and a press: measuring %v, tool %q, %+v", c.Measuring(), c.Tool(), c.drawIn.trans)
	}
	m.pressAt(1950, 110)
	if _, ok := measured(c); !ok || c.Tool() != "" {
		t.Errorf("the second press: tool %q", c.Tool())
	}
	// On a drawing too: the drawing isn't taken or moved (the comparison of PR 6 with TradingView, item 5).
	c.DrawingEvents()
	line := trend(t, "a", barTime(c, 1900), 101, barTime(c, 1990), 101, blue())
	c.SetDrawings([]drawings.Drawing{line}, 1)
	m.frame()
	m.pressAt(1990, 104) // the measure goes
	x, y := m.at(1940, 101)
	m.sendMods(pointer.Press, pointer.ButtonPrimary, x, y, key.ModShift)
	m.sendMods(pointer.Move, pointer.ButtonPrimary, x+30, y-20, key.ModShift)
	m.sendMods(pointer.Release, 0, x+30, y-20, key.ModShift)
	if sel, _ := c.Selected(); !c.Measuring() || !c.MeasureShown() || sel != "" {
		t.Errorf("⇧ and a press on a line: measuring %v, %q selected", c.Measuring(), sel)
	}
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawChanged {
			t.Error("the line moved")
		}
	}
	// Over an indicator's pane or the axes it doesn't start (overview, decision 17).
	c2 := drawMouse(t)
	c2.sendMods(pointer.Press, pointer.ButtonPrimary, float32(c2.c.last.plot.Max.X)+10, 100, key.ModShift)
	if c2.c.Measuring() || c2.c.MeasureShown() {
		t.Error("⇧ and a press on the price axis started a measure")
	}
}

// The next press anywhere removes a frozen measure, and does what it does otherwise: on a drawing it
// selects it.
func TestTheNextPressRemovesIt(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1900), 101, barTime(c, 1990), 101, blue())}, 1)
	m.frame()
	c.ArmTool("tool:measure")
	m.pressAt(1920, 104)
	m.pressAt(1960, 108)
	c.DrawingEvents()
	m.pressAt(1940, 101) // on the line
	if c.MeasureShown() {
		t.Error("the measure is still there")
	}
	if _, ok := measured(c); ok {
		t.Error("the measure is still drawn")
	}
	if sel, _ := c.Selected(); sel != "a" {
		t.Errorf("the press selected %q", sel)
	}
	if evs := c.DrawingEvents(); !sameActs(acts(evs), []DrawAct{DrawSelected}) {
		t.Errorf("the events are %v", acts(evs))
	}
}

// Drawn downward: the fill, the arrows and the label's box are red, the label under the box; the axes'
// labels stay blue.
func TestADownwardMeasureIsRed(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	m.pressAt(1900, 108)
	m.pressAt(1950, 102)
	s, ok := measured(c)
	if !ok {
		t.Fatal("no measure")
	}
	if s.Fills[0].Color != theme.RGBA(247, 82, 95, 0.2) || s.Lines[0].Color != measureRed || s.Lines[1].Color != measureRed ||
		s.Labels[0].BoxFill != measureRed || s.Labels[0].V != drawings.AlignStart {
		t.Errorf("the scene is %+v", s)
	}
	if !strings.HasPrefix(s.Labels[0].Lines[0], "−") {
		t.Errorf("the price line is %q", s.Labels[0].Lines[0])
	}
	n := 0
	for _, mk := range c.draw.axisMarks {
		if mk.kind == markPriceLabel || mk.kind == markTimeLabel {
			n++
			if mk.col != measureBlue {
				t.Errorf("an axis label is %v", mk.col)
			}
		}
	}
	if n != 4 {
		t.Errorf("%d axis labels", n)
	}
}

// The label is as wide as the box, or its widest line and 18 dp when that is more.
func TestMeasureLabelWidth(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	bars := int(math.Round(300 / c.view.Spacing))
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1900+bars, 104)
	s, _ := measured(c)
	r := s.Labels[0].Rect
	box := s.Fills[0].P[1].X - s.Fills[0].P[0].X
	if w := r[1].X - r[0].X; math.Abs(w-box) > 1 || math.Abs(box-300) > c.view.Spacing {
		t.Errorf("over a box %v wide the label is %v wide", box, w)
	}
	if h := r[3].Y - r[0].Y; math.Abs(h-70) > 1 {
		t.Errorf("the label is %v high", h)
	}

	c.CancelDrawing()
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1910, 104)
	s, _ = measured(c)
	gtx := c.gtx()
	widest := 0.0
	for _, line := range s.Labels[0].Lines {
		widest = max(widest, float64(c.draw.textCache.get(c, gtx, line, 12, red).dims.Size.X)/c.last.ratio)
	}
	r = s.Labels[0].Rect
	if w := r[1].X - r[0].X; math.Abs(w-(widest+18)) > 1 {
		t.Errorf("over a box 60 dp wide the label is %v wide, want %v", w, widest+18)
	}
}

// The magnet doesn't move a measure's points: y is where the pointer is.
func TestMeasureIgnoresTheMagnet(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawMode(DrawMode{Magnet: drawings.Magnet{On: true, Mode: drawings.MagnetStrong}})
	c.ArmTool("tool:measure")
	bar := c.data.Bars[1900]
	far := bar.High + 3
	x, y := m.at(1900, far)
	m.click(x, y)
	want := c.last.ps.Price(float64(y) / c.last.ratio)
	if got := c.drawIn.trans.a.Price; got != want {
		t.Errorf("the first point's price is %v, want the pointer's %v (the bar's high is %v)", got, want, bar.High)
	}
}

// Its prices and bars are marked on the axes with the bands between them, blue.
func TestMeasureMarksTheAxes(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1950, 106)
	kinds := map[axisMarkKind]int{}
	for _, mk := range c.draw.axisMarks {
		kinds[mk.kind]++
	}
	if kinds[markPriceLabel] != 2 || kinds[markTimeLabel] != 2 || kinds[markPriceBand] != 1 || kinds[markTimeBand] != 1 {
		t.Errorf("the axis marks are %v", kinds)
	}
}

// Esc while armed disarms; after the first press it removes the box too, and it removes a fixed one.
func TestEscWhileMeasuring(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	if !c.CancelDrawing() || c.Tool() != "" || c.Measuring() {
		t.Errorf("Esc while armed: tool %q, measuring %v", c.Tool(), c.Measuring())
	}
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	x, y := m.at(1930, 104)
	m.hover(x, y)
	c.CancelDrawing()
	m.frame()
	if _, ok := measured(c); ok || c.Measuring() || c.MeasureShown() || c.Tool() != "" {
		t.Errorf("Esc after a press: measuring %v, tool %q", c.Measuring(), c.Tool())
	}
	// A fixed one goes too (the comparison of PR 6 with TradingView, item 4).
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1950, 106)
	if !c.CancelDrawing() || c.MeasureShown() {
		t.Error("Esc left the fixed measure")
	}
	m.frame()
	if _, ok := measured(c); ok {
		t.Error("the fixed measure is still drawn")
	}
}

// A measure isn't a drawing: no event but the tool's end, nothing selected, no handles, not hit.
func TestMeasureIsNotAnEvent(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1950, 106)
	for _, e := range c.DrawingEvents() {
		if e.Act != ToolDone {
			t.Errorf("an event %v", e.Act)
		}
	}
	if _, ok := c.Selected(); ok {
		t.Error("something is selected")
	}
	if n := len(shapesOf(c, shapeHandle)); n != 0 {
		t.Errorf("%d handles drawn", n)
	}
	x, y := m.at(1925, 103) // inside the box
	if _, _, ok := c.hitAt(f32.Pt(x, y)); ok {
		t.Error("the box is hit")
	}
}

// Another symbol's bars, or another chart type, take it away.
func TestMeasureGoesWithTheSymbol(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1950, 106)
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Provider: "test", Bars: testBars(2000), Time: scale.TimeFormat{TimeVisible: true}})
	m.frame()
	if c.MeasureShown() {
		t.Error("the measure stayed with another symbol")
	}
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1950, 106)
	c.DropDrawing() // what the shell does before another type, interval or symbol
	m.frame()
	if _, ok := measured(c); ok || c.MeasureShown() {
		t.Error("the measure stayed after DropDrawing")
	}
}

// With fingers: the ruler button and two taps measure, a finger dragged after the first moves the box, the
// next tap takes it away, and a second finger during the first one's press drops its corner for a pinch.
func TestMeasureWithFingers(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.ArmTool("tool:measure")
	s.down(1, 200, 200)
	s.move(1, 260, 180)
	if tr := c.drawIn.trans; tr.set != 1 || tr.a == tr.b {
		t.Fatalf("the box doesn't follow the finger: %+v", tr)
	}
	s.up(1, 260, 180)
	s.down(1, 400, 150)
	s.up(1, 400, 150)
	if _, ok := measured(c); !ok || c.Tool() != "" || c.drawIn.trans.set != 2 {
		t.Fatalf("after two taps: tool %q, %+v", c.Tool(), c.drawIn.trans)
	}
	s.down(1, 300, 300)
	s.up(1, 300, 300)
	if c.MeasureShown() {
		t.Error("the next tap left the measure")
	}
	c.ArmTool("tool:measure")
	s.down(1, 200, 200)
	s.down(2, 300, 300)
	s.up(2, 300, 300)
	s.up(1, 200, 200)
	if _, ok := measured(c); ok {
		t.Error("a pinch left a corner")
	}
}

// Zoom in and Zoom out (measurements 24.7).

// zoomBox is the scene the layer last built for the zoom box, and false while there is none.
func zoomBox(c *Chart) (drawings.Scene, bool) { return measured(c) }

// sameView fails unless a and b show the same bars and prices.
func sameView(t *testing.T, what string, a, b ViewState) {
	t.Helper()
	near := func(x, y float64) bool { return math.Abs(x-y) <= 1e-9*math.Max(1, math.Abs(y)) }
	if !near(a.From, b.From) || !near(a.To, b.To) || a.Auto != b.Auto || a.Mode != b.Mode || a.Inverted != b.Inverted ||
		!near(a.Prices.Min, b.Prices.Min) || !near(a.Prices.Max, b.Prices.Max) {
		t.Errorf("%s: the view is %+v, want %+v", what, a, b)
	}
}

// After one press the box follows the pointer: a fill rgba(41, 98, 255, 0.3) inside a 1 dp outline
// rgba(41, 98, 255, 0.8), its sides on the bars' middles and its top and bottom at the pointer.
func TestZoomBox(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	if !c.ArmTool("tool:zoomin") {
		t.Fatal("Zoom in didn't arm")
	}
	m.pressAt(1900, 100)
	x, y := m.at(1940, 104)
	m.hover(x, y+3) // a little under 104
	s, ok := zoomBox(c)
	if !ok {
		t.Fatal("no zoom box")
	}
	sp, _ := c.space(&c.last)
	x0, x1 := sp.X(barTime(c, 1900)), sp.X(barTime(c, 1940))
	y0, y1 := sp.Y(c.drawIn.trans.b.Price), sp.Y(c.drawIn.trans.a.Price)
	if want := float64(y+3) / c.last.ratio; math.Abs(y0-want) > 1e-9 {
		t.Errorf("the box's top is at %v, want the pointer's %v", y0, want)
	}
	if len(s.Fills) != 5 || len(s.Lines)+len(s.Labels)+len(s.Marks) != 0 {
		t.Fatalf("the scene is %+v", s)
	}
	if f := s.Fills[0]; f.Color != theme.RGBA(41, 98, 255, 0.3) || f.P[0] != (drawings.Pt{X: x0 + 0.5, Y: y0 + 0.5}) ||
		f.P[2] != (drawings.Pt{X: x1 - 0.5, Y: y1 - 0.5}) || f.Body {
		t.Errorf("the fill is %+v", f)
	}
	lo, hi := drawings.Pt{X: math.Inf(1), Y: math.Inf(1)}, drawings.Pt{X: math.Inf(-1), Y: math.Inf(-1)}
	for _, f := range s.Fills[1:] {
		if f.Color != theme.RGBA(41, 98, 255, 0.8) || f.Body {
			t.Errorf("an edge is %+v", f)
		}
		for _, p := range f.P {
			lo.X, lo.Y, hi.X, hi.Y = min(lo.X, p.X), min(lo.Y, p.Y), max(hi.X, p.X), max(hi.Y, p.Y)
		}
	}
	if lo != (drawings.Pt{X: x0 - 0.5, Y: y0 - 0.5}) || hi != (drawings.Pt{X: x1 + 0.5, Y: y1 + 0.5}) {
		t.Errorf("the outline is from %v to %v", lo, hi)
	}
}

// The second press zooms to the box: its bars across, its prices up with auto-scale off. One DrawZoomed
// tells the view before and after, then ToolDone, and the box goes.
func TestZoomToTheBox(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	before := c.View()
	c.ArmTool("tool:zoomin")
	m.pressAt(1950, 100)
	m.pressAt(1900, 106)
	v := c.View()
	if math.Abs(v.From-1900) > 1e-9 || math.Abs(v.To-1950) > 1e-9 || v.Auto {
		t.Errorf("the view is %+v", v)
	}
	if math.Abs(v.Prices.Min-100) > 0.1 || math.Abs(v.Prices.Max-106) > 0.1 {
		t.Errorf("the prices are %+v", v.Prices)
	}
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawZoomed, ToolDone}) {
		t.Fatalf("the events are %v", acts(evs))
	}
	sameView(t, "Before", evs[0].Before, before)
	sameView(t, "After", evs[0].After, v)
	if _, ok := zoomBox(c); ok || c.Tool() != "" {
		t.Errorf("after the zoom the tool is %q", c.Tool())
	}
	m.frame()
	if lo, hi := c.view.Visible(); lo != 1900 || hi != 1950 {
		t.Errorf("the bars in view are %d to %d", lo, hi)
	}
	if got := c.last.ps.Range(); math.Abs(got.Min-v.Prices.Min) > 1e-9 || math.Abs(got.Max-v.Prices.Max) > 1e-9 {
		t.Errorf("the price scale shows %+v", got)
	}
}

// A box one bar wide and of no height zooms as far as the chart goes, and SetView of the view before it
// puts that back exactly.
func TestATinyZoomBox(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	before := c.View()
	c.ArmTool("tool:zoomin")
	m.pressAt(1950, 100)
	m.pressAt(1950, 100)
	m.frame()
	v := c.View()
	if c.view.Spacing > c.view.Width*0.5+1e-9 || !(v.To > v.From) {
		t.Errorf("one bar: the spacing is %v of a %v plot, the view %+v", c.view.Spacing, c.view.Width, v)
	}
	if lo, hi := c.view.Visible(); lo > 1950 || hi < 1950 {
		t.Errorf("bar 1950 isn't in view: %d to %d", lo, hi)
	}
	if r := v.Prices; !(r.Max > r.Min) || r.Max-r.Min > 1e-6*100 {
		t.Errorf("the prices are %+v", r)
	}
	for _, p := range []float64{v.Prices.Min, v.Prices.Max} {
		if math.IsNaN(p) || math.IsInf(p, 0) {
			t.Errorf("a price is %v", p)
		}
	}
	c.SetView(before)
	m.frame()
	if after := c.View(); after != before {
		t.Errorf("the view put back is %+v, want %+v", after, before)
	}
}

// SetView of View changes nothing, with auto-scale on and off, on a log scale and upside down.
func TestViewRoundTrips(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	check := func(what string) {
		t.Helper()
		m.frame()
		v, view := c.View(), c.view
		c.SetView(v)
		m.frame()
		sameView(t, what, c.View(), v)
		if c.view != view {
			t.Errorf("%s: the time scale is %+v, was %+v", what, c.view, view)
		}
	}
	check("auto")
	m.stretchPrice()
	check("manual")
	c.SetMode(scale.Log)
	check("log")
	c.SetAutoScale(true)
	c.SetInverted(true)
	check("inverted")
	v := c.View()
	if !v.Inverted || v.Mode != scale.Log || !v.Auto {
		t.Errorf("the view is %+v", v)
	}
}

// Esc after the first press drops the box and disarms.
func TestEscDropsTheZoomBox(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	before := c.View()
	c.ArmTool("tool:zoomin")
	m.pressAt(1900, 100)
	c.CancelDrawing()
	m.frame()
	if _, ok := zoomBox(c); ok || c.Tool() != "" {
		t.Errorf("after Esc: tool %q", c.Tool())
	}
	if c.View() != before {
		t.Error("the view changed")
	}
}

// Zoom in starts in the price pane only (overview, decision 17, P).
func TestZoomStartsInThePricePaneOnly(t *testing.T) {
	m := panesMouse(t, func(*Chart) []drawings.Drawing { return nil })
	c := m.c
	c.ArmTool("tool:zoomin")
	r := c.last.panes[0].rect
	m.click(float32(r.Min.X+200), float32(r.Min.Y+r.Dy()/2))
	if _, ok := zoomBox(c); ok || c.drawIn.trans.set != 0 {
		t.Error("a press in the RSI pane started a zoom box")
	}
	if c.Tool() != "tool:zoomin" {
		t.Errorf("the tool is %q", c.Tool())
	}
}

// With fingers: two taps zoom.
func TestZoomWithFingers(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.ArmTool("tool:zoomin")
	s.down(1, 200, 200)
	s.up(1, 200, 200)
	s.down(1, 400, 120)
	s.up(1, 400, 120)
	if evs := c.DrawingEvents(); !sameActs(acts(evs), []DrawAct{DrawZoomed, ToolDone}) {
		t.Errorf("the events are %v", acts(evs))
	}
}

// A stroke's round ends from the table of steps are where the sine and cosine of each angle put them.
func TestStadiumFromTheTable(t *testing.T) {
	for _, r := range []float64{0.5, 2, 8, 40} {
		got := stadium(nil, 10, 20, 110, 70, r)
		k := arcSteps(r)
		dx, dy := 100/math.Hypot(100, 50), 50/math.Hypot(100, 50)
		start := math.Atan2(dx, -dy)
		var want []f32.Point
		for _, c := range [][3]float64{{110, 70, start}, {10, 20, start + math.Pi}} {
			for i := 0; i <= k; i++ {
				a := c[2] - math.Pi*float64(i)/float64(k)
				want = append(want, f32.Pt(float32(c[0]+r*math.Cos(a)), float32(c[1]+r*math.Sin(a))))
			}
		}
		if len(got) != len(want) {
			t.Fatalf("r %v: %d points, want %d", r, len(got), len(want))
		}
		for i := range got {
			if d := got[i].Sub(want[i]); math.Abs(float64(d.X)) > 1e-4 || math.Abs(float64(d.Y)) > 1e-4 {
				t.Errorf("r %v: point %d is %v, want %v", r, i, got[i], want[i])
			}
		}
	}
}

// A label's lines are laid out once and kept from one build of the layer to the next; the cache empties
// itself at the start of a build once it is full.
func TestALabelsLinesAreLaidOutOnce(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1950, 106)
	n := len(c.draw.textCache.m) // the three lines, and those the box had while it grew
	if n < 3 {
		t.Fatalf("%d lines cached", n)
	}
	before := c.DrawingBuilds()
	c.draw.seq++ // build again with the same text
	m.frame()
	if c.DrawingBuilds() != before+1 || len(c.draw.textCache.m) != n {
		t.Errorf("a build with the same labels: %d builds, %d lines cached", c.DrawingBuilds()-before, len(c.draw.textCache.m))
	}
	for i := range maxCachedTexts {
		c.draw.textCache.m[textKey{s: strconv.Itoa(i)}] = labelText{}
	}
	c.draw.seq++
	m.frame()
	if got := len(c.draw.textCache.m); got != 3 {
		t.Errorf("after a build with a full cache, %d lines cached", got)
	}
	if s, ok := measured(c); !ok || len(shapesOf(c, shapeText)) != 3 || len(s.Labels[0].Lines) != 3 {
		t.Error("the label isn't drawn")
	}
}

// A Rectangle's corners are square, as a stroked rectangle's are: the flat sides reach over the corners,
// the upright ones fill the rows between, all on whole pixels, and no pixel is painted twice.
func TestARectanglesCornersAreSquare(t *testing.T) {
	for _, ratio := range []float32{1, 2} {
		box := [4]drawings.Pt{{X: 100.4, Y: 100.3}, {X: 300.4, Y: 100.3}, {X: 300.4, Y: 250.3}, {X: 100.4, Y: 250.3}}
		c := sceneChart(t, ratio, func(out *drawings.Scene) {
			for i := range 4 {
				out.Lines = append(out.Lines, drawings.Line{A: box[i], B: box[(i+1)%4], Color: red, Width: 2, Joined: true, Body: true})
			}
		})
		w := int(2 * ratio)
		r := func(v float64) int { return int(math.Floor(v*float64(ratio) + 0.5)) }
		outer := rect{r(100.4) - w/2, r(100.3) - w/2, r(300.4) - w/2 + w, r(250.3) - w/2 + w}

		lo, hi := f32.Pt(math.MaxFloat32, math.MaxFloat32), f32.Pt(-math.MaxFloat32, -math.MaxFloat32)
		for _, s := range shapesOf(c, shapeLine) {
			if s.col == red {
				lo, hi = f32.Pt(min(lo.X, s.min.X), min(lo.Y, s.min.Y)), f32.Pt(max(hi.X, s.max.X), max(hi.Y, s.max.Y))
			}
		}
		if lo != f32.Pt(float32(outer.x0), float32(outer.y0)) || hi != f32.Pt(float32(outer.x1), float32(outer.y1)) {
			t.Errorf("%v×: the outline is from %v to %v, want %+v", ratio, lo, hi, outer)
		}

		// The sides' pixels: each side a rectangle, none overlapping, together the ring.
		var sides []rect
		area := 0
		for i := range 4 {
			a, b := box[i], box[(i+1)%4]
			s := joinedSide(a.X*float64(ratio), a.Y*float64(ratio), b.X*float64(ratio), b.Y*float64(ratio), w, a.Y == b.Y)
			for _, o := range sides {
				if s.x0 < o.x1 && o.x0 < s.x1 && s.y0 < o.y1 && o.y0 < s.y1 {
					t.Errorf("%v×: side %d %+v overlaps %+v", ratio, i, s, o)
				}
			}
			sides = append(sides, s)
			area += (s.x1 - s.x0) * (s.y1 - s.y0)
		}
		if ring := (outer.x1-outer.x0)*(outer.y1-outer.y0) - (outer.x1-outer.x0-2*w)*(outer.y1-outer.y0-2*w); area != ring {
			t.Errorf("%v×: the sides cover %d px², the ring %d", ratio, area, ring)
		}
	}
}

// On every scale the zoom shows the box's prices at the range's ends, once the frames after it have settled:
// on Percent and Indexed the range is measured from the first bar the zoomed view shows, not the one before.
func TestZoomToTheBoxInEveryMode(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Normal, scale.Log, scale.Percent, scale.Indexed} {
		m := drawMouse(t)
		c := m.c
		c.SetMode(mode)
		m.frame()
		c.ArmTool("tool:zoomin")
		m.pressAt(1900, 101)
		a := c.drawIn.trans.a.Price
		m.pressAt(1950, 103)
		m.frame()
		m.frame()
		ps := c.last.ps
		lo, hi := ps.Conv.From(ps.Min), ps.Conv.From(ps.Max)
		if math.Abs(lo-min(a, 103)) > 0.05 || math.Abs(hi-max(a, 103)) > 0.05 {
			t.Errorf("mode %v: the zoomed range shows %.3f to %.3f, want about %.3f to 103", mode, lo, hi, a)
		}
	}
}

// Measuring is the ruler button's Active state: while Measure is armed and its box grows. After the second
// press the Cross cursor is active again (24.6), and MeasureShown alone says the box is there.
func TestMeasuringIsTheArmedRuler(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	if !c.Measuring() || c.MeasureShown() {
		t.Errorf("armed: measuring %v, shown %v", c.Measuring(), c.MeasureShown())
	}
	m.pressAt(1900, 100)
	if !c.Measuring() || !c.MeasureShown() {
		t.Errorf("growing: measuring %v, shown %v", c.Measuring(), c.MeasureShown())
	}
	m.pressAt(1950, 106)
	if c.Measuring() || !c.MeasureShown() {
		t.Errorf("fixed: measuring %v, shown %v", c.Measuring(), c.MeasureShown())
	}
	m.pressAt(1990, 104)
	if c.Measuring() || c.MeasureShown() {
		t.Errorf("gone: measuring %v, shown %v", c.Measuring(), c.MeasureShown())
	}
}

// With more label lines in view than the cache's usual size, 200 Fib retracements over the last bars with
// 11 labels each, a second build of the same layer lays out none of them again: the cache keeps twice what a
// build uses.
func TestManyLabelsStayLaidOut(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	m.frame()
	bars := c.data.Bars
	n := len(bars)
	lo, hi := bars[n-1].Low, bars[n-1].High
	for _, b := range bars[n-40:] {
		lo, hi = min(lo, b.Low), max(hi, b.High)
	}
	var ds []drawings.Drawing
	for i := range 200 {
		p := lo + (hi-lo)*0.3 + float64(i)*0.01
		raw := state.Drawing{ID: new("f" + strconv.Itoa(i)), Type: new("fib"), Points: []state.Point{
			{Time: new(float64(bars[n-30].Time)), Price: new(p)}, {Time: new(float64(bars[n-5].Time)), Price: new(p + (hi-lo)*0.1)},
		}}
		d, ok := drawings.Decode(raw)
		if !ok {
			t.Fatal("a fib doesn't decode")
		}
		ds = append(ds, d)
	}
	c.SetDrawings(ds, 1)
	m.frame()
	if n := len(c.draw.textCache.m); n <= maxCachedTexts {
		t.Fatalf("only %d lines in view", n)
	}
	laid := c.draw.textCache.laidOut
	c.draw.seq++
	m.frame()
	if got := c.draw.textCache.laidOut - laid; got != 0 {
		t.Errorf("the second build laid out %d lines again", got)
	}
}

// Saved drawings are drawn under the volume and the candles, in the body between the grid and the volume;
// the selected one, the one under the pointer, the one being placed and Measure are drawn over everything
// (measurements 30.11).
func TestDrawingsAreUnderTheSeriesButTheSelected(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	rect := func(id string, i0, i1 int) drawings.Drawing {
		d, ok := drawings.Decode(state.Drawing{ID: new(id), Type: new("rect"), Color: new("#9c27b0"),
			Points: []state.Point{{Time: new(barTime(c, i0)), Price: new(100.0)}, {Time: new(barTime(c, i1)), Price: new(104.0)}}})
		if !ok {
			t.Fatal(id)
		}
		return d
	}
	c.SetDrawings([]drawings.Drawing{rect("a", 1900, 1920), rect("b", 1940, 1960)}, 1)
	m.frame()
	over := func() map[color.NRGBA][2]int { // per colour: shapes under, shapes over
		out := map[color.NRGBA][2]int{}
		for _, s := range c.draw.shapes {
			n := out[s.col]
			if s.over {
				n[1]++
			} else {
				n[0]++
			}
			out[s.col] = n
		}
		return out
	}
	purple := theme.Hex("#9c27b0")
	if n := over()[purple]; n[0] == 0 || n[1] != 0 {
		t.Errorf("nothing selected: the outlines have %d shapes under and %d over", n[0], n[1])
	}
	c.Select("a")
	m.frame()
	if n := over()[purple]; n[0] == 0 || n[1] == 0 {
		t.Errorf("a selected: %d shapes under and %d over, want b's under and a's over", n[0], n[1])
	}
	if len(shapesOf(c, shapeHandle)) == 0 || !shapesOf(c, shapeHandle)[0].over {
		t.Error("the handles aren't over")
	}
	c.Select("")
	x, y := m.at(1950, 104) // on b's top side
	m.hover(x, y)
	if n := over()[purple]; n[0] == 0 || n[1] == 0 {
		t.Errorf("b under the pointer: %d shapes under and %d over", n[0], n[1])
	}
	m.hover(5, 5)
	c.ArmTool("tool:measure")
	m.pressAt(1900, 101)
	m.pressAt(1950, 103)
	for _, s := range c.draw.shapes {
		if s.col == measureArrow && !s.over {
			t.Error("Measure's arrows are under")
		}
	}
	if c.draw.underCall == (op.CallOp{}) || c.draw.overCall == (op.CallOp{}) {
		t.Error("the layer has no under or no over recording")
	}
}

// A fill drawn over the series, as Measure's, is exact over the pane and is painted a second time over the
// candles inside it, in theme.ForLinearBlendOn's colour for each candle colour, clipped to them: it tints
// them as the canvas does. A saved box under the series has no second paint.
func TestAFillOverTheSeriesTintsTheCandles(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	m.pressAt(1900, 101)
	m.pressAt(1950, 106)
	fill := theme.RGBA(41, 98, 255, 0.2)
	var got []color.NRGBA
	for _, s := range shapesOf(c, shapeFill) {
		got = append(got, s.col)
	}
	// testBars' candles all rise (each closes over its open), so there is one second paint for the candles,
	// the rising one's, and maybe one for the rising volume's columns (TestAFillOverTheSeriesTintsTheVolume).
	want := []color.NRGBA{theme.ForLinearBlend(fill, c.Theme.Bg), theme.ForLinearBlendOn(fill, c.Theme.Bg, c.Theme.Up)}
	if len(got) < 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Measure's fills are %v, want %v", got, want)
	}
	for _, s := range shapesOf(c, shapeFill)[1:] {
		if !s.over || s.contours == 0 {
			t.Errorf("a second paint is %+v", s)
		}
	}

	c.CancelDrawing()
	m.pressAt(1990, 104) // the measure goes
	d, _ := drawings.Decode(state.Drawing{ID: new("r"), Type: new("pricerange"), Color: new("#2962ff"),
		Points: []state.Point{{Time: new(barTime(c, 1900)), Price: new(101.0)}, {Time: new(barTime(c, 1950)), Price: new(106.0)}}})
	c.SetDrawings([]drawings.Drawing{d}, 2)
	m.frame()
	if fills := shapesOf(c, shapeFill); len(fills) != 1 || fills[0].over {
		t.Errorf("a saved range's fills are %+v", fills)
	}
}

// Over a selected Rectangle's corner handles the cursor is a diagonal resize: nwse on the top left and the
// bottom right, nesw on the others (the comparison of PR 6 with TradingView, item 6).
func TestARectanglesCornerCursors(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	d, _ := drawings.Decode(state.Drawing{ID: new("r"), Type: new("rect"), Color: new("#9c27b0"),
		Points: []state.Point{{Time: new(barTime(c, 1900)), Price: new(101.0)}, {Time: new(barTime(c, 1950)), Price: new(106.0)}}})
	c.SetDrawings([]drawings.Drawing{d}, 1)
	c.Select("r")
	m.frame()
	for _, k := range []struct {
		i    int
		p    float64
		want pointer.Cursor
	}{{1900, 106, pointer.CursorNorthWestSouthEastResize}, {1950, 101, pointer.CursorNorthWestSouthEastResize},
		{1950, 106, pointer.CursorNorthEastSouthWestResize}, {1900, 101, pointer.CursorNorthEastSouthWestResize}} {
		x, y := m.at(k.i, k.p)
		m.hover(x, y)
		if got := c.drawCursor(); got != k.want {
			t.Errorf("at bar %d, %v: the cursor is %v, want %v", k.i, k.p, got, k.want)
		}
	}
}

// A drawing's label writes its digits in equal cells, as TradingView's do (the comparison of PR 6, item 7):
// "111" is as wide as "000", and a number with ones is wider than Inter writes it.
func TestALabelsDigitsAreEqualWidth(t *testing.T) {
	c := testChart()
	gtx := c.gtx()
	get := func(s string) int { return c.draw.textCache.get(c, gtx, s, 12, red).dims.Size.X }
	if ones, zeros := get("111"), get("000"); ones != zeros {
		t.Errorf("111 is %d px wide, 000 %d", ones, zeros)
	}
	s := "11,558.55 (19.99%) 1,155,855"
	if figures, plain := get(s), c.label(gtx, new(op.Ops), s, 12, red, font.Normal).Size.X; figures <= plain {
		t.Errorf("%q is %d px wide in figures, %d as Inter writes it", s, figures, plain)
	}
}

// A label's lines have the middle of their em box half a dp under the middle of their rows, as TradingView's
// text with its middle baseline: Measure's first line 15.5 dp under the label's top and the next ones 20
// apart (measurements 24.6), a range's one line 13 under the top of its 25 dp box (the comparison of PR 6,
// item 11: TradingView's text was a pixel lower than ours).
func TestALabelsLinesMiddles(t *testing.T) {
	measure := drawings.Label{PadY: 9, LineGap: 20}
	for i, want := range []float64{15.5, 35.5, 55.5} {
		if got := lineMiddle(&measure, i, 12); got != want {
			t.Errorf("Measure's line %d: %v dp under the top, want %v", i, got, want)
		}
	}
	if got := lineMiddle(&drawings.Label{PadY: 6.5, LineGap: 20}, 0, 12); got != 13 {
		t.Errorf("a range's line: %v dp under the top, want 13", got)
	}
}

// The frame that places a drawing builds the layer once, after it has found what is under the pointer: the
// review's case, a Trendline whose ⇧-click lands on a Rectangle's top side, so that the Rectangle comes under
// the pointer and goes over the series. A second build in that frame, after the body had added the first
// one's part under the series, left the frame without its drawings and all after them.
func TestAPlacementOnAnotherDrawingBuildsTheLayerOnce(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	a, _ := drawings.Decode(state.Drawing{ID: new("a"), Type: new("rect"), Color: new("#9c27b0"),
		Points: []state.Point{{Time: new(barTime(c, 1900)), Price: new(100.0)}, {Time: new(barTime(c, 1960)), Price: new(110.0)}}})
	c.SetDrawings([]drawings.Drawing{a}, 1)
	m.frame()
	c.ArmTool("trend")
	m.pressAt(1920, 102)
	x, y := m.at(1950, 110) // a's top side
	m.sendMods(pointer.Press, pointer.ButtonPrimary, x, y, key.ModShift)
	builds := c.DrawingBuilds()
	m.sendMods(pointer.Release, 0, x, y, key.ModShift)
	if n := c.DrawingBuilds() - builds; n != 1 {
		t.Errorf("the frame of the release built the layer %d times", n)
	}
	if c.drawIn.hoverID != "a" {
		t.Fatalf("under the pointer is %q, want a", c.drawIn.hoverID)
	}
	if k := (layerKey{c.bodyKey, c.draw.ver, c.draw.seq}); !c.draw.ok || c.draw.key != k {
		t.Error("the frame's layer isn't the one for what it shows")
	}
	over := 0
	for _, s := range shapesOf(c, shapeLine) {
		if s.col == theme.Hex("#9c27b0") && s.over {
			over++
		}
	}
	if over == 0 {
		t.Error("the Rectangle under the pointer isn't drawn over the series")
	}
	// The next frame builds nothing.
	builds = c.DrawingBuilds()
	m.frame()
	if c.DrawingBuilds() != builds {
		t.Error("the next frame built the layer again")
	}
}

// The candles' regions under an over-the-series fill are what each colour finally covers as the body paints
// its groups (rising bodies, falling bodies, the rising parts over falling ones, the borders): no pixel in
// two, so none is tinted twice (the re-review's N2), and together they are what the groups cover.
func TestCandleRegionsDontOverlap(t *testing.T) {
	groups := []rectGroup{
		{rs: []rect{{0, 0, 10, 10}}, col: 1},  // a rising body
		{rs: []rect{{5, 0, 15, 10}}, col: 2},  // a falling one over its right half
		{rs: []rect{{5, 2, 8, 6}}, col: 1},    // the rising part over the falling one
		{rs: []rect{{14, 0, 16, 10}}, col: 1}, // a rising border over the falling body's edge
	}
	regions := finalRegions(groups, rect{0, 0, 100, 100})
	area := func(rs []rect) int {
		n := 0
		for _, r := range rs {
			n += (r.x1 - r.x0) * (r.y1 - r.y0)
		}
		return n
	}
	rising, falling := regions[1], regions[2]
	for _, a := range rising {
		for _, b := range append(append([]rect(nil), falling...), rising...) {
			if a != b && a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1 {
				t.Errorf("%+v overlaps %+v", a, b)
			}
		}
	}
	// Rising: the left half 50, the part over the falling body 12, the border 20; falling: the rest of it.
	if r, f := area(rising), area(falling); r != 50+12+20 || f != 100-12-10 {
		t.Errorf("rising %d px, falling %d px", r, f)
	}
}

// Over the volume's columns too, an over-the-series fill is painted a second time, for each column colour
// as it shows over the pane (the re-review's N3).
func TestAFillOverTheSeriesTintsTheVolume(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("tool:measure")
	x0, _ := m.at(1900, 100)
	x1, _ := m.at(1950, 100)
	bottom := float32(c.last.plot.Max.Y) - 4 // among the columns at the pane's foot
	m.click(x0, bottom)
	m.click(x1, bottom-200) // upward, blue
	fill := theme.RGBA(41, 98, 255, 0.2)
	want := theme.ForLinearBlendOn(fill, c.Theme.Bg, theme.InBrowser(c.Theme.VolumeUp, c.Theme.Bg))
	found := false
	for _, s := range shapesOf(c, shapeFill) {
		found = found || s.col == want && s.over
	}
	if !found {
		t.Errorf("no second paint over the rising volume, %v, in %+v", want, shapesOf(c, shapeFill))
	}
}

// A label's width with its figures is within 2 dp of TradingView's for the lines the comparison of PR 6
// measured (item 7): the label is the line and 18 dp. Before the cell was the 0's width, the price lines
// were 2.5 dp wide of it and "25 bars, 25d" 2.
func TestLabelWidthsAgainstTradingView(t *testing.T) {
	c := testChart()
	gtx := c.gtx()
	r := float64(gtx.Metric.PxPerDp)
	for _, w := range []struct {
		line  string
		label float64
	}{
		{"11,558.55 (19.99%) 1,155,855", 198},
		{"12,348.26 (20.75%) 1,234,826", 200},
		{"−12,348.26 (−17.19%) −1,234,826", 222},
		{"25 bars, 25d", 90},
	} {
		got := float64(c.draw.textCache.get(c, gtx, w.line, 12, red).dims.Size.X)/r + 18
		t.Logf("%q: %.1f dp, TradingView %v", w.line, got, w.label)
		if math.Abs(got-w.label) > 2 {
			t.Errorf("%q: the label is %.1f dp wide, TradingView's %v", w.line, got, w.label)
		}
	}
}
