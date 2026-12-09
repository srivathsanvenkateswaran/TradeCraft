package chart

import (
	"math"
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
)

// A translucent fill is drawn in the colour that looks, over the pane, as the browser's blend of it does: a
// Rectangle's purple at 0.2 is TradingView's shade, not Gio's lighter linear blend. An opaque one is as it is.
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
	if c.Tool() != "" || !c.Measuring() {
		t.Errorf("after the second press the tool is %q and Measuring is %v", c.Tool(), c.Measuring())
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
	// On a drawing the press is the drawing's, which a handle's drag with ⇧ needs (P: not tried).
	c.DrawingEvents()
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1900), 101, barTime(c, 1990), 101, blue())}, 1)
	m.frame()
	m.pressAt(1990, 90) // the measure goes
	m.shiftPressAt(1940, 101)
	if sel, _ := c.Selected(); c.Measuring() || sel != "a" {
		t.Errorf("⇧ and a press on a line: measuring %v, %q selected", c.Measuring(), sel)
	}
	// Over an indicator's pane or the axes it doesn't start (overview, decision 17).
	c2 := drawMouse(t)
	c2.sendMods(pointer.Press, pointer.ButtonPrimary, float32(c2.c.last.plot.Max.X)+10, 100, key.ModShift)
	if c2.c.Measuring() {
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
	if c.Measuring() {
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
		widest = max(widest, float64(c.label(gtx, new(op.Ops), line, 12, red, font.Normal).Size.X)/c.last.ratio)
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

// Esc while armed disarms; after the first press it removes the box too.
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
	if _, ok := measured(c); ok || c.Measuring() || c.Tool() != "" {
		t.Errorf("Esc after a press: measuring %v, tool %q", c.Measuring(), c.Tool())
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
	if c.Measuring() {
		t.Error("the measure stayed with another symbol")
	}
	c.ArmTool("tool:measure")
	m.pressAt(1900, 100)
	m.pressAt(1950, 106)
	c.DropDrawing() // what the shell does before another type, interval or symbol
	m.frame()
	if _, ok := measured(c); ok || c.Measuring() {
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
	if c.Measuring() {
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
