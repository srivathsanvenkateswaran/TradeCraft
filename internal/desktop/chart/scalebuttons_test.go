package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
)

// scaleButtons is where pane's A and L are drawn now.
func scaleButtons(t *testing.T, c *Chart, pane int) (a, l image.Rectangle) {
	t.Helper()
	a, okA := c.ScaleButton(pane, ScaleAuto)
	l, okL := c.ScaleButton(pane, ScaleLog)
	if !okA || !okL {
		t.Fatalf("pane %d has no A and L: %v %v", pane, okA, okL)
	}
	return a, l
}

// clickScale puts the pointer on pane's part of the price axis and clicks its button act, where it is
// drawn then. pane is 0 for the price pane and k+1 for indicator pane k.
func clickScale(t *testing.T, m *mouse, pane int, act ScaleAct) {
	t.Helper()
	axis := m.c.last.priceAxis()
	if pane > 0 {
		axis = m.c.last.paneAxis(pane - 1)
	}
	x, y := middle(axis)
	m.hover(x, y)
	r, ok := m.c.ScaleButton(pane, act)
	if !ok {
		t.Fatalf("pane %d has no button %d", pane, act)
	}
	x, y = middle(r)
	m.click(x, y)
	m.now += time.Second
}

// The buttons are tradingview.com's (measurements file, section 9.3): hidden until the pointer is on the
// pane's part of the price axis, then at its foot, 20 × 22 dp, 4 apart about the axis' middle and 4 over
// the pane's lower edge.
func TestScaleButtonsShowOverTheAxis(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	if _, ok := c.ScaleButton(0, ScaleAuto); ok {
		t.Fatal("the buttons show before the pointer is on the chart")
	}
	m.hover(400, 400)
	if _, ok := c.ScaleButton(0, ScaleAuto); ok {
		t.Fatal("the buttons show with the pointer on the plot")
	}
	m.hover(axisX, 400)
	a, l := scaleButtons(t, c, 0)
	f := &c.last
	axis := f.priceAxis()
	mid := (axis.Min.X + axis.Max.X) / 2
	wantA := image.Rect(mid-2*2-20*2, axis.Max.Y-4*2-22*2, mid-2*2, axis.Max.Y-4*2)
	wantL := image.Rect(mid+2*2, axis.Max.Y-4*2-22*2, mid+2*2+20*2, axis.Max.Y-4*2)
	if a != wantA || l != wantL {
		t.Fatalf("A at %v and L at %v, want %v and %v in the axis %v", a, l, wantA, wantL, axis)
	}
	if !c.ScaleOn(0, ScaleAuto) || c.ScaleOn(0, ScaleLog) {
		t.Fatalf("a new chart draws A on %v and L on %v, want A alone", c.ScaleOn(0, ScaleAuto), c.ScaleOn(0, ScaleLog))
	}
	// On a button the pointer is still on the axis.
	x, y := middle(l)
	m.hover(x, y)
	if _, ok := c.ScaleButton(0, ScaleLog); !ok {
		t.Fatal("the buttons went with the pointer on L")
	}
	if act, pane, r, ok := c.ScaleHover(); !ok || act != ScaleLog || pane != 0 || r != l {
		t.Fatalf("the pointer on L is on %v of pane %d at %v (%v)", act, pane, r, ok)
	}
	if tip := c.ScaleTip(); tip != "Logarithmic" {
		t.Fatalf("L's tooltip is %q", tip)
	}
	x, y = middle(a)
	m.hover(x, y)
	if tip := c.ScaleTip(); tip != "Auto (fits data to screen)" {
		t.Fatalf("A's tooltip is %q", tip)
	}
	// The time axis and the corner under the price axis have none.
	for _, at := range [][2]float32{{400, axisY}, {axisX, axisY}} {
		m.hover(at[0], at[1])
		if _, ok := c.ScaleButton(0, ScaleAuto); ok {
			t.Fatalf("the buttons show with the pointer at %v", at)
		}
		if _, _, _, ok := c.ScaleHover(); ok {
			t.Fatalf("a button has the pointer at %v", at)
		}
	}
	// And they go when the pointer leaves the chart.
	m.hover(axisX, 400)
	m.cancel()
	if _, ok := c.ScaleButton(0, ScaleAuto); ok {
		t.Fatal("the buttons stay after the pointer left")
	}
}

// A click on A turns auto scale off and on, a click on L the log scale, which leaves auto as it is, as on
// tradingview.com. Neither reaches the axis under it.
func TestScaleButtonClicks(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	fitted := c.last.ps.Range()
	clickScale(t, m, 0, ScaleAuto)
	if c.AutoScale() || c.ScaleOn(0, ScaleAuto) {
		t.Fatal("a click on A left auto scale on")
	}
	if got := c.last.ps.Range(); got != fitted {
		t.Fatalf("auto off shows %v, want the range that was on screen, %v", got, fitted)
	}
	clickScale(t, m, 0, ScaleLog)
	if c.Mode() != scale.Log || c.AutoScale() || !c.ScaleOn(0, ScaleLog) {
		t.Fatalf("a click on L: mode %d, auto %v", c.Mode(), c.AutoScale())
	}
	// The range is the one that was on screen, in the log scale's units.
	want := scale.Range{Min: scale.ToLog(fitted.Min, c.last.ps.Conv.Log), Max: scale.ToLog(fitted.Max, c.last.ps.Conv.Log)}
	if got := c.last.ps.Range(); !nearRange(got, want) {
		t.Fatalf("log with auto off shows %v, want %v", got, want)
	}
	clickScale(t, m, 0, ScaleLog)
	if c.Mode() != scale.Normal || c.AutoScale() {
		t.Fatalf("a second click on L: mode %d, auto %v", c.Mode(), c.AutoScale())
	}
	if got := c.last.ps.Range(); !nearRange(got, fitted) {
		t.Fatalf("back from log the chart shows %v, want %v", got, fitted)
	}
	clickScale(t, m, 0, ScaleAuto)
	if !c.AutoScale() {
		t.Fatal("a click on A didn't turn auto scale on again")
	}

	// A press on a button is not a press on the axis: dragging from it stretches nothing, and two clicks
	// in a row aren't the axis' double click.
	m.hover(axisX, 400)
	a, l := scaleButtons(t, c, 0)
	lx, ly := middle(l)
	m.press(lx, ly)
	m.drag(lx, ly-200)
	m.release(lx, ly-200)
	if !c.AutoScale() || c.Mode() != scale.Normal {
		t.Fatalf("a drag from L: auto %v, mode %d", c.AutoScale(), c.Mode())
	}
	m.now += time.Second
	ax, ay := middle(a)
	m.click(ax, ay) // off
	m.click(ax, ay) // on
	m.click(ax, ay) // off
	if c.AutoScale() {
		t.Fatal("three quick clicks on A left auto scale on")
	}

	// In percent the scale always fits. A turns that off; turned on again, the chart shows prices
	// (measured: tradingview.com leaves percent there).
	c.SetAutoScale(true)
	c.SetMode(scale.Percent)
	m.frame()
	clickScale(t, m, 0, ScaleAuto)
	if c.Mode() != scale.Percent || c.AutoScale() {
		t.Fatalf("A in percent: mode %d, auto %v", c.Mode(), c.AutoScale())
	}
	clickScale(t, m, 0, ScaleAuto)
	if c.Mode() != scale.Normal || !c.AutoScale() {
		t.Fatalf("A again in percent: mode %d, auto %v, want prices with auto on", c.Mode(), c.AutoScale())
	}
}

// With Shortcuts off the app does what a click asks for, as with the keys: the chart only reports it.
func TestScaleButtonsReportToTheApp(t *testing.T) {
	c := testChart()
	c.Shortcuts = false
	m := newMouse(c)
	m.hover(axisX, 400)
	a, l := scaleButtons(t, c, 0)
	x, y := middle(l)
	m.click(x, y)
	x, y = middle(a)
	m.click(x, y)
	if c.Mode() != scale.Normal || !c.AutoScale() {
		t.Fatalf("the chart changed by itself: mode %d, auto %v", c.Mode(), c.AutoScale())
	}
	ev := c.ScaleEvents()
	if len(ev) != 2 || ev[0] != ScaleLog || ev[1] != ScaleAuto {
		t.Fatalf("the clicks were reported as %v, want L then A", ev)
	}
	if ev := c.ScaleEvents(); len(ev) != 0 {
		t.Fatalf("the clicks are reported twice: %v", ev)
	}
	// A press that is let go beside the button is no click.
	x, y = middle(l)
	m.press(x, y)
	m.release(axisX, 100)
	if ev := c.ScaleEvents(); len(ev) != 0 {
		t.Fatalf("a press let go elsewhere was reported: %v", ev)
	}
}

// Each indicator pane has its own A and L at the foot of its part of the axis, for its own scale: the
// price pane's keys and buttons leave it alone, as on tradingview.com.
func TestScaleButtonsOfAnIndicatorPane(t *testing.T) {
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	m := newMouse(c)
	f := &c.last
	if len(f.panes) != 1 {
		t.Fatalf("%d indicator panes", len(f.panes))
	}
	paneAxis := f.paneAxis(0)
	px, py := middle(paneAxis)
	m.hover(px, py)
	if _, ok := c.ScaleButton(0, ScaleAuto); ok {
		t.Fatal("the price pane's buttons show with the pointer on the indicator pane's axis")
	}
	a, l := scaleButtons(t, c, 1)
	if a.Max.Y != paneAxis.Max.Y-8 || l.Max.Y != a.Max.Y || a.Dy() != 44 {
		t.Fatalf("the pane's A is at %v and L at %v in the axis %v", a, l, paneAxis)
	}
	m.hover(axisX, 200)
	if _, ok := c.ScaleButton(1, ScaleAuto); ok {
		t.Fatal("the indicator pane's buttons show with the pointer on the price pane's axis")
	}

	// L: the pane's scale is logarithmic, the price pane's isn't.
	fitted := c.last.panes[0].ps
	clickScale(t, m, 1, ScaleLog)
	if got := c.last.panes[0].ps.Conv.Mode; got != scale.Log || !c.ScaleOn(1, ScaleLog) {
		t.Fatalf("the pane's scale is in mode %d after a click on its L", got)
	}
	if c.Mode() != scale.Normal || c.ScaleOn(0, ScaleLog) {
		t.Fatal("the price pane went to log with it")
	}
	clickScale(t, m, 1, ScaleLog)
	if got := c.last.panes[0].ps; got != fitted {
		t.Fatalf("the pane's scale after L off is %+v, want %+v", got, fitted)
	}
	// The price pane's log leaves the pane's scale as it is.
	c.SetMode(scale.Log)
	m.frame()
	if got := c.last.panes[0].ps; got != fitted {
		t.Fatalf("the price pane's log changed the indicator pane's scale to %+v", got)
	}
	c.SetMode(scale.Normal)
	m.frame()

	// A: the pane keeps the range it shows, whatever comes into view, until A is on again.
	tripled := func() Study {
		s := rsiStudy(2000, 1)
		for i := range s.Series[0].Values {
			s.Series[0].Values[i] *= 3
		}
		return s
	}
	clickScale(t, m, 1, ScaleAuto)
	if c.ScaleOn(1, ScaleAuto) || !c.AutoScale() {
		t.Fatalf("the pane's A: on %v; the price pane's auto %v", c.ScaleOn(1, ScaleAuto), c.AutoScale())
	}
	c.SetStudies([]Study{tripled()})
	m.frame()
	if got := c.last.panes[0].ps.Range(); got != fitted.Range() {
		t.Fatalf("with auto off the pane shows %v, want %v as before", got, fitted.Range())
	}
	// Log with auto off keeps that range, in the log scale's units.
	clickScale(t, m, 1, ScaleLog)
	lf := c.last.panes[0].ps.Conv.Log
	want := scale.Range{Min: scale.ToLog(fitted.Min, lf), Max: scale.ToLog(fitted.Max, lf)}
	if got := c.last.panes[0].ps.Range(); !nearRange(got, want) {
		t.Fatalf("the pane's log with auto off shows %v, want %v", got, want)
	}
	clickScale(t, m, 1, ScaleLog)
	clickScale(t, m, 1, ScaleAuto)
	if got := c.last.panes[0].ps.Range(); !c.ScaleOn(1, ScaleAuto) || !(got.Max > 2*fitted.Max) {
		t.Fatalf("with auto on again the pane shows %v", got)
	}
	// Reset view turns a pane's auto scale on as it does the price pane's.
	clickScale(t, m, 1, ScaleAuto)
	c.ResetView()
	m.frame()
	if !c.ScaleOn(1, ScaleAuto) {
		t.Fatal("after ResetView the pane's auto scale is off")
	}
	// A pane that is gone takes its scale with it.
	clickScale(t, m, 1, ScaleLog)
	c.SetStudies(nil)
	m.frame()
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	m.frame()
	if c.last.panes[0].ps.Conv.Mode != scale.Normal {
		t.Fatal("a new pane has the log scale of the one that was removed")
	}
}

// A pane's scale goes by its first study, not by its number: when the pane above is removed the panes
// below move up and keep their scales.
func TestAPanesScaleMovesUpWithIt(t *testing.T) {
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	m := newMouse(c)
	clickScale(t, m, 2, ScaleLog)
	if c.ScaleOn(1, ScaleLog) || !c.ScaleOn(2, ScaleLog) {
		t.Fatalf("L of the second pane: the first has it %v, the second %v", c.ScaleOn(1, ScaleLog), c.ScaleOn(2, ScaleLog))
	}
	c.SetStudies([]Study{macdStudy(2000, 1)})
	m.frame()
	if !c.ScaleOn(1, ScaleLog) || c.last.panes[0].ps.Conv.Mode != scale.Log {
		t.Fatal("the pane lost its log scale when it moved up")
	}
}

// The strip the buttons are on is still the axis beside them, as on tradingview.com: a press between the
// buttons, dragged, stretches the scale, and the buttons stay.
func TestTheButtonsStripIsTheAxis(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	m.hover(axisX, 400)
	a, l := scaleButtons(t, c, 0)
	before := c.last.ps.Range()
	x, y := float32(a.Max.X+l.Min.X)/2, float32(a.Min.Y+a.Max.Y)/2
	m.press(x, y)
	m.drag(x, y-200)
	if got := c.last.ps.Range(); c.AutoScale() || !(got.Max-got.Min < before.Max-before.Min) {
		t.Fatalf("a drag up from between the buttons: auto %v, range %v, was %v", c.AutoScale(), got, before)
	}
	if _, ok := c.ScaleButton(0, ScaleAuto); !ok || c.ScaleOn(0, ScaleAuto) {
		t.Fatal("the buttons went during the drag, or A is still drawn on")
	}
	m.release(x, y-200)
	// A press on a button, dragged over the gap and let go there, is neither a click nor a drag.
	c.SetAutoScale(true)
	m.now += time.Second
	m.hover(axisX, 400)
	a, l = scaleButtons(t, c, 0)
	ax, ay := middle(a)
	m.press(ax, ay)
	m.drag(float32(a.Max.X+l.Min.X)/2, ay-100)
	m.release(float32(a.Max.X+l.Min.X)/2, ay-100)
	if !c.AutoScale() {
		t.Fatal("a press on A let go beside it turned auto scale off")
	}
}

// The buttons show while the plot is dragged, once the pointer is over the axis, as on tradingview.com.
func TestScaleButtonsDuringAPlotDrag(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	m.press(800, 400)
	m.drag(1000, 400)
	if _, ok := c.ScaleButton(0, ScaleAuto); ok {
		t.Fatal("the buttons show with the pointer on the plot")
	}
	m.drag(axisX, 400)
	if _, ok := c.ScaleButton(0, ScaleAuto); !ok {
		t.Fatal("no buttons with the dragged pointer over the axis")
	}
	m.release(axisX, 400)
}

// In percent with A off the range is fixed, as measured on tradingview.com: it stays, in percent, while
// the chart pans, and a drag of the plot up or down scrolls it.
func TestPercentWithAutoOffKeepsItsRange(t *testing.T) {
	c := testChart()
	c.SetMode(scale.Percent)
	m := newMouse(c)
	clickScale(t, m, 0, ScaleAuto)
	fixed := c.last.ps.Range()
	if c.AutoScale() || c.last.ps.Conv.Mode != scale.Percent {
		t.Fatalf("auto %v, drawn in mode %d", c.AutoScale(), c.last.ps.Conv.Mode)
	}
	base := c.last.ps.Conv.Base
	m.press(800, 400)
	m.drag(1300, 400)
	m.release(1300, 400)
	if got := c.last.ps.Range(); got != fixed || c.last.ps.Conv.Base == base {
		t.Fatalf("after a pan the range is %v from the base %v, want %v from another base than %v", got, c.last.ps.Conv.Base, fixed, base)
	}
	m.now += time.Second
	m.press(800, 400)
	m.drag(800, 600)
	m.release(800, 600)
	got := c.last.ps.Range()
	if !(got.Min > fixed.Min) || math.Abs((got.Max-got.Min)-(fixed.Max-fixed.Min)) > 1e-9 {
		t.Fatalf("a drag of the plot down by 100 dp left the range at %v, was %v", got, fixed)
	}
	// The axis itself can't be dragged in percent.
	m.now += time.Second
	m.press(axisX, 400)
	m.drag(axisX, 200)
	m.release(axisX, 200)
	if c.last.ps.Range() != got {
		t.Fatal("a drag of the axis in percent changed the range")
	}
}

// The log scale keeps a range set by hand, in its own units, and gives it back; percent and indexed fit
// the bars again. It is Lightweight Charts' PriceScale.setMode and what tradingview.com does.
func TestModeKeepsAManualRange(t *testing.T) {
	var r input.Router
	var ops op.Ops
	c := testChart()
	layoutFrame(c, &r, &ops)
	c.SetAutoScale(false)
	manual := scale.Range{Min: 80, Max: 130}
	c.manual = &manual
	layoutFrame(c, &r, &ops)

	c.SetMode(scale.Log)
	layoutFrame(c, &r, &ops)
	lf := c.last.ps.Conv.Log
	want := scale.Range{Min: scale.ToLog(80, lf), Max: scale.ToLog(130, lf)}
	if got := c.last.ps.Range(); c.AutoScale() || !nearRange(got, want) {
		t.Fatalf("log: auto %v, range %v, want %v", c.AutoScale(), got, want)
	}
	if got, want := c.last.ps.Price(c.last.ps.Y(100)), 100.0; math.Abs(got-want) > 1e-9 {
		t.Fatalf("the log scale puts 100 at %v", got)
	}
	c.SetMode(scale.Normal)
	layoutFrame(c, &r, &ops)
	if got := c.last.ps.Range(); c.AutoScale() || !nearRange(got, scale.Range{Min: 80, Max: 130}) {
		t.Fatalf("back in prices: auto %v, range %v", c.AutoScale(), got)
	}
	// The same mode again changes nothing.
	c.SetMode(scale.Normal)
	if c.AutoScale() {
		t.Fatal("setting the mode the chart has turned auto scale on")
	}
	for _, mode := range []scale.Mode{scale.Percent, scale.Indexed} {
		c.SetMode(scale.Normal)
		c.SetAutoScale(false)
		c.SetMode(mode)
		if !c.AutoScale() || c.manual != nil {
			t.Fatalf("mode %d: auto %v with the range %v", mode, c.AutoScale(), c.manual)
		}
		// Out of it with auto off, the range is the one the next frame fits.
		layoutFrame(c, &r, &ops)
		c.SetAutoScale(false)
		c.SetMode(scale.Log)
		layoutFrame(c, &r, &ops)
		auto := testChart()
		auto.SetMode(scale.Log)
		auto.axisW = c.axisW // the other mode's, which a few dp less don't change (axisShrink)
		layoutFrame(auto, &r, &ops)
		if c.AutoScale() || c.last.ps != auto.last.ps {
			t.Fatalf("from mode %d to log with auto off: auto %v, %+v, want %+v", mode, c.AutoScale(), c.last.ps, auto.last.ps)
		}
	}
}

// Panes whose first study has no ID have each their own scale, by their number.
func TestPanesWithoutAnIDHaveTheirOwnScales(t *testing.T) {
	c := testChart()
	a, b := rsiStudy(2000, 1), macdStudy(2000, 2)
	a.ID, b.ID = "", ""
	c.SetStudies([]Study{a, b})
	m := newMouse(c)
	clickScale(t, m, 2, ScaleLog)
	if c.ScaleOn(1, ScaleLog) || !c.ScaleOn(2, ScaleLog) {
		t.Fatalf("L of the second pane: the first has it %v, the second %v", c.ScaleOn(1, ScaleLog), c.ScaleOn(2, ScaleLog))
	}
}
