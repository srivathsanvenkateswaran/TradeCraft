package chart

import (
	"math"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
)

// paneMouse is a mouse on a chart with RSI in pane 1 and MACD in pane 2, at 2×.
func paneMouse(t *testing.T) *mouse {
	t.Helper()
	m := drawMouse(t)
	m.c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	m.frame()
	return m
}

// heights is the panes' heights in device px, the price pane first.
func heights(c *Chart) []int {
	f := &c.last
	hs := []int{f.plot.Dy()}
	for _, p := range f.panes {
		hs = append(hs, p.rect.Dy())
	}
	return hs
}

// sepY is the middle row of the line above indicator pane k, in the device px the mouse sends.
func (m *mouse) sepY(k int) float32 {
	r := m.c.last.panes[k].rect
	return float32(r.Min.Y) - float32(m.c.last.separator())/2
}

// dragSep drags the line above pane k by dy device px, in steps.
func (m *mouse) dragSep(k int, dy float32) {
	y := m.sepY(k)
	m.press(400, y)
	for i := 1; i <= 4; i++ {
		m.drag(400, y+dy*float32(i)/4)
	}
	m.release(400, y+dy)
}

// A drag of the line between two panes moves both with the pointer; the others keep their heights (30.7: 100
// up made 459 and 229 into 359 and 329).
func TestDraggingASeparatorResizesItsTwoPanes(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	before := heights(c)
	m.dragSep(0, -200)
	got := heights(c)
	if got[0] != before[0]-200 || got[1] != before[1]+200 || got[2] != before[2] {
		t.Errorf("after 200 px up the heights are %v, before %v", got, before)
	}
	m.dragSep(1, 60)
	got2 := heights(c)
	if got2[0] != got[0] || got2[1] != got[1]+60 || got2[2] != got[2]-60 {
		t.Errorf("after 60 px down on the second line the heights are %v, before %v", got2, got)
	}
}

// A pane never gets smaller than 30 dp, the price pane neither.
func TestPanesKeepAMinimumHeight(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	least := c.last.px(30)
	m.dragSep(0, -5000)
	if h := heights(c); h[0] != least {
		t.Errorf("dragged to the top: %v", h)
	}
	m.dragSep(0, 5000)
	if h := heights(c); h[1] != least {
		t.Errorf("dragged to the bottom: %v", h)
	}
	m.dragSep(1, 5000)
	if h := heights(c); h[2] != least || h[1] < least {
		t.Errorf("the second line to the bottom: %v", h)
	}
}

// The hit strip is 7 dp: 3 above the line, the line, 3 below, with the row-resize pointer and the strip filled
// rgba(68, 138, 255, 0.2) under the pointer.
func TestTheSeparatorsHitStrip(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	line := c.last.panes[0].rect.Min.Y - c.last.separator()
	px := c.last.px
	for _, tc := range []struct {
		y  int
		on bool
	}{
		{line - px(3), true}, {line + c.last.separator() + px(3) - 1, true}, {line - px(3) - 1, false}, {line + c.last.separator() + px(3), false},
	} {
		m.hover(400, float32(tc.y))
		on := m.r.Cursor() == pointer.CursorRowResize
		if on != tc.on || (c.sep.fill != (c.sep.strips[0])) != !tc.on {
			t.Errorf("at %d (the line at %d): the pointer is row-resize %v, the strip filled %v", tc.y, line, on, c.sep.fill == c.sep.strips[0])
		}
	}
	if c.sep.fillColor != sepHover {
		t.Errorf("the strip's fill is %v", c.sep.fillColor)
	}
	if got := c.sep.strips[0].Dy(); got != px(3)*2+c.last.separator() {
		t.Errorf("the strip is %d px high", got)
	}
}

// A drag of the line is one undo entry: one ScaleDragged at the release, without a name (30.6), with the views
// before and after. A press that doesn't move reports nothing.
func TestAPaneDragIsAnUndoEntry(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	c.DrawingEvents()
	before := c.Scales()
	m.dragSep(0, -100)
	evs := c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != ScaleDragged || evs[0].Label != "" {
		t.Fatalf("the events are %+v", evs)
	}
	if !evs[0].ScalesBefore.Same(before) || evs[0].ScalesAfter.Same(before) || !evs[0].ScalesAfter.Same(c.Scales()) {
		t.Error("the event's views aren't those before and after")
	}
	h := heights(c)
	c.ApplyScales(evs[0].ScalesAfter, evs[0].ScalesBefore)
	m.frame()
	if heights(c)[0] == h[0] {
		t.Error("putting the view back left the heights")
	}
	m.press(400, m.sepY(0))
	m.release(400, m.sepY(0))
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("a click on the line: %+v", evs)
	}
}

// The heights stay when an indicator's values arrive again, and the weights go back and forth.
func TestPaneWeightsSurviveARebuild(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	m.dragSep(0, -150)
	h := heights(c)
	w := c.PaneWeights()
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	m.frame()
	if got := heights(c); got[0] != h[0] || got[1] != h[1] || got[2] != h[2] {
		t.Errorf("after the studies came again the heights are %v, before %v", got, h)
	}
	c.SetPaneWeights(nil)
	m.frame()
	if heights(c)[0] == h[0] {
		t.Error("the default weights left the heights")
	}
	c.SetPaneWeights(w)
	m.frame()
	if got := heights(c); got[0] != h[0] {
		t.Errorf("the weights given back make %v, before %v", got, h)
	}
}

// The dragged heights stay when an indicator is added or removed: the panes that stay keep their shares, and a
// new pane gets the default share beside the price pane's (P: TradingView keeps the others).
func TestAddingAnIndicatorKeepsTheDraggedHeights(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	m.dragSep(0, -150)
	h := heights(c)
	ratio := func(hs []int) float64 { return float64(hs[0]) / float64(hs[1]) }
	vol := rsiStudy(2000, 3)
	vol.ID, vol.Name = "vol", "Vol"
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2), vol})
	m.frame()
	got := heights(c)
	if len(got) != 4 || math.Abs(ratio(got)-ratio(h)) > 0.02 {
		t.Errorf("with a third pane the heights are %v, before %v", got, h)
	}
	w := c.PaneWeights()
	if math.Abs(w[3]-paneStretch*w[0]) > 1e-9 {
		t.Errorf("the new pane's share is %v, the price pane's %v", w[3], w[0])
	}
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	m.frame()
	if got := heights(c); len(got) != 2 || math.Abs(ratio(got)-ratio(h)) > 0.02 {
		t.Errorf("with RSI alone the heights are %v, before %v", got, h)
	}
}

// A window made smaller afterwards keeps every pane, each at least 30 dp while there is room for that.
func TestASmallerWindowKeepsEveryPane(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	m.dragSep(0, 600) // a tall price pane
	m.gtx.Constraints.Max.Y, m.gtx.Constraints.Min.Y = 400, 400
	m.frame()
	for i, h := range heights(c) {
		if h < c.last.px(30) {
			t.Errorf("in a window 400 px high pane %d is %d px: %v", i, h, heights(c))
		}
	}
}

// The line's pointer is row-resize, a pane's price axis ns-resize.
func TestTheSeparatorsPointer(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	m.hover(400, m.sepY(0))
	if got := m.r.Cursor(); got != pointer.CursorRowResize {
		t.Errorf("on the line: %v", got)
	}
	p := c.last.panes[0].rect
	m.hover(axisX, float32(p.Min.Y+p.Dy()/3))
	if got := m.r.Cursor(); got != pointer.CursorNorthSouthResize {
		t.Errorf("on RSI's axis: %v", got)
	}
}

// A drag of a pane's axis stretches its range about its middle by 24.10's rule with that axis's height and turns
// its fit off; the price pane's stays on. It is an undo entry "scale price" (30.6, 30.7).
func TestDraggingAPanesAxisStretchesItsScale(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	c.DrawingEvents()
	p := c.last.panes[0]
	r0 := p.ps.Range()
	ratio := c.last.ratio
	press := float32(p.rect.Max.Y) - float32(80*ratio) // 80 dp above the axis's bottom, then 30 down
	m.press(axisX, press)
	m.drag(axisX, press+float32(15*ratio))
	m.drag(axisX, press+float32(30*ratio))
	m.release(axisX, press+float32(30*ratio))
	q := c.last.panes[0]
	want := scale.PriceDragCoeff(q.h, q.h-80, q.h-50) // 24.10's rule with the pane's axis's height
	got := (q.ps.Range().Max - q.ps.Range().Min) / (r0.Max - r0.Min)
	if math.Abs(got-want) > 1e-6 || want <= 1 {
		t.Errorf("the range is %v times as long, want %v", got, want)
	}
	if c.ScaleOn(1, ScaleAuto) || !c.AutoScale() {
		t.Errorf("RSI's fit is on %v, the price pane's %v", c.ScaleOn(1, ScaleAuto), c.AutoScale())
	}
	evs := c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != ScaleDragged || evs[0].Label != "scale price" {
		t.Errorf("the events are %+v", evs)
	}
	// 30.7's numbers: 1.392 times for a press 132 dp above a 229 dp axis's bottom and 50 dp down.
	if got := scale.PriceDragCoeff(229, 229-132, 229-82); math.Abs(got-1.392) > 0.001 {
		t.Errorf("24.10's rule gives %v for 30.7's drag", got)
	}
}

// A double click on a pane's axis fits it again, as an undo entry too.
func TestADoubleClickOnAPanesAxisFitsItAgain(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	p := c.last.panes[0].rect
	y := float32(p.Min.Y + p.Dy()/3)
	m.press(axisX, y)
	m.drag(axisX, y+60)
	m.release(axisX, y+60)
	c.DrawingEvents()
	m.now += time.Second
	m.click(axisX, y)
	m.click(axisX, y)
	if !c.ScaleOn(1, ScaleAuto) {
		t.Error("a double click left the fit off")
	}
	if evs := c.DrawingEvents(); len(evs) != 1 || evs[0].Act != ScaleDragged || evs[0].Label != "scale price" {
		t.Errorf("the events are %+v", evs)
	}
}

// A press on the line between the panes is the line's: a Vertical line through the panes isn't moved by it.
func TestPaneDragsAreNotDrawingDrags(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{level(t, "v", "vline", barTime(c, 1960), 100)}, 1)
	m.frame()
	x, _ := m.at(1960, 100)
	c.DrawingEvents()
	y := m.sepY(0) - float32(c.last.px(2)) // in the strip, over the price pane
	m.hover(x, y)
	m.press(x, y)
	m.drag(x+80, y-40)
	m.release(x+80, y-40)
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawChanged || e.Act == DrawSelected {
			t.Errorf("the press on the line acted on the drawing: %+v", e)
		}
	}
}

// A drag of the price axis, of a pane's axis or of the line between panes that the system cancels ends where it
// is, as Lightweight Charts ends a drag at a cancel (TestCancelEndsAnAxisDrag), and is an undo entry as at a
// release.
func TestACancelledAxisDragIsAnUndoEntry(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	c.DrawingEvents()
	p := c.last.panes[0].rect
	for _, at := range [][2]float32{{axisX, 300}, {axisX, float32(p.Min.Y + p.Dy()/3)}, {400, m.sepY(0)}} {
		before := c.Scales()
		m.press(at[0], at[1])
		m.drag(at[0], at[1]+40)
		m.drag(at[0], at[1]+80)
		m.cancel()
		evs := c.DrawingEvents()
		if c.Scales().Same(before) || len(evs) != 1 || evs[0].Act != ScaleDragged || !evs[0].ScalesBefore.Same(before) || !evs[0].ScalesAfter.Same(c.Scales()) {
			t.Errorf("a cancelled drag at %v: the events %+v", at, acts(evs))
		}
	}
}

// Hiding the indicators and showing them again keeps the heights dragged, and so does a pane that goes and comes
// back (an indicator's removal undone): the chart remembers a gone pane's share (re-review, Minor 2).
func TestHidingIndicatorsKeepsTheDraggedHeights(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	m.dragSep(0, -150)
	h := heights(c)
	c.SetHideStudies(true)
	m.frame()
	c.SetHideStudies(false)
	m.frame()
	if got := heights(c); len(got) != 3 || got[0] != h[0] || got[1] != h[1] {
		t.Errorf("after Hide and Show the heights are %v, before %v", got, h)
	}
	c.SetStudies([]Study{macdStudy(2000, 2)})
	m.frame()
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	m.frame()
	if got := heights(c); len(got) != 3 || got[0] != h[0] || got[1] != h[1] {
		t.Errorf("after RSI went and came back the heights are %v, before %v", got, h)
	}
}
