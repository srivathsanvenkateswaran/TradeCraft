package chart

import (
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// A release the chart never hears, as under a modal dialog, ends a drag of a drawing: the next press on empty
// chart pans and writes nothing.
func TestALostReleaseEndsADrag(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	x, y := m.onLine(0.5)
	m.press(x, y)
	m.drag(x+80, y+40)
	// A frame with the chart disabled, as the shell lays it out under a modal dialog, and the release then,
	// which the chart doesn't hear.
	m.ops.Reset()
	gtx := testContext()
	gtx.Ops, gtx.Source = &m.ops, m.r.Source()
	c.Layout(gtx.Disabled())
	m.r.Frame(&m.ops)
	m.release(x+80, y+40)
	c.DrawingEvents()
	view := c.view
	m.press(x, y+300)
	m.drag(x+60, y+300)
	m.release(x+60, y+300)
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawChanged {
			t.Errorf("a press on empty chart after a lost release wrote %+v", e)
		}
	}
	if c.view == view {
		t.Error("the press on empty chart didn't pan")
	}
}

// When the state takes the last drawing away, the chart neither draws its marks nor hits it.
func TestARemovedDrawingIsNotHit(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	c.DrawingEvents()
	c.SetDrawings(nil, 2)
	m.frame()
	if n := len(c.draw.axisMarks); n != 0 {
		t.Errorf("%d marks of a removed drawing", n)
	}
	if _, ok := c.Selected(); ok {
		t.Error("a removed drawing is still selected")
	}
	view := c.view
	x, y := m.onLine(0.5)
	m.hover(x, y)
	if got := m.r.Cursor(); got != pointer.CursorCrosshair {
		t.Errorf("over where the drawing was the cursor is %v", got)
	}
	m.press(x, y)
	m.drag(x+60, y)
	m.release(x+60, y)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("a drag where it was: %+v", evs)
	}
	if c.view == view {
		t.Error("the drag didn't pan")
	}
}

// The bands and the handle under the pointer's ring are the measured colours as a browser blends them.
func TestBandsAndRingAreBlendedAsInABrowser(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	m.hover(m.onLine(1))
	m.frame()
	band := theme.ForLinearBlend(theme.RGBA(41, 98, 255, 0.25), c.Theme.Bg)
	for _, k := range []axisMarkKind{markPriceBand, markTimeBand} {
		if b := marksOf(c, k); len(b) != 1 || b[0].col != band {
			t.Errorf("band %d is %+v, want %v", k, b, band)
		}
	}
	ring := theme.ForLinearBlend(withAlpha(handleBlue, 51), c.Theme.Bg)
	if r := shapesOf(c, shapeRing); len(r) != 1 || r[0].col != ring {
		t.Errorf("the ring is %+v, want %v", r, ring)
	}
}

// Two fingers while a tool is armed zoom, and set no point; the finger that stays doesn't make the view jump.
func TestTwoFingersZoomWhileATool(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.NewID = func() string { return "f" }
	c.ArmTool("trend")
	spacing := c.view.Spacing
	s.down(1, 300, 200)
	s.down(2, 350, 200)
	s.move(2, 450, 200)
	if c.view.Spacing == spacing {
		t.Error("two fingers didn't zoom")
	}
	if _, ok := c.preview(); ok || c.drawIn.placing != nil {
		t.Error("the first finger set a point")
	}
	s.up(1, 300, 200)
	view := c.view
	s.move(2, 451, 200)
	if d := math.Abs(c.view.RightOffset - view.RightOffset); d > 1 {
		t.Errorf("a 1 dp move of the finger left moved the view by %v bars", d)
	}
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("the events are %+v", evs)
	}
}

// A wheel zoom in the middle of a body drag keeps the drawing's press where it was on the chart: the drag
// goes from the press's time and price, not from its place on screen.
func TestAZoomDuringADragKeepsThePress(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	x, y := m.onLine(0.5)
	sp, _ := c.space(&c.last)
	pressT := sp.Time(float64(x) / 2)
	m.press(x, y)
	m.drag(x+30, y)
	c.ZoomAt(100, 3) // around a place far from the pointer
	m.frame()
	m.drag(x+30, y+1)
	m.release(x+30, y+1)
	evs := c.DrawingEvents()
	if len(evs) == 0 || evs[len(evs)-1].Act != DrawChanged {
		t.Fatalf("the events are %+v", evs)
	}
	sp, _ = c.space(&c.last)
	ax := sp.Axis()
	i0, _ := ax.Position(pressT)
	i1, _ := ax.Position(sp.Time(float64(x+30) / 2))
	first, _ := ax.Position(barTime(c, 1940))
	want, _ := ax.Time(first + math.Round(i1-i0))
	if got := decoded(t, evs[len(evs)-1]).Points[0].Time; got != want {
		t.Errorf("the first point went to %v, want %v (%v bars on)", got, want, math.Round(i1-i0))
	}
}

// In the touch mode only the selected drawing's handles are hit, as only its are shown.
func TestTouchHitsOnlyTheSelectedsHandles(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	c.SetDrawMode(DrawMode{Touch: true})
	m.frame()
	x, y := m.onLine(0)
	if i, h, ok := c.hitAt(f32.Pt(x, y)); !ok || h != -1 {
		t.Errorf("at the unselected drawing's end: drawing %d, handle %d, %v; want its body", i, h, ok)
	}
	c.Select("a")
	m.frame()
	if _, h, ok := c.hitAt(f32.Pt(x, y)); !ok || h != 0 {
		t.Errorf("at the selected drawing's end: handle %d, %v", h, ok)
	}
}

// The chart's copy of a placed or dragged drawing goes at the next SetDrawings once its event was read,
// whether or not the state has it; and one whose points the state has goes at once.
func TestTheOwnCopyGoesOnceToldAndSet(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	m.pressAt(1980, 104)
	c.DrawingEvents() // read, and never written
	c.SetDrawings(nil, 7)
	if c.draw.ownOn {
		t.Error("an own copy whose event was read stays after SetDrawings")
	}

	m = selectMouse(t)
	c = m.c
	x, y := m.onLine(0.5)
	m.press(x, y)
	m.drag(x+60, y+30)
	m.release(x+60, y+30)
	// An unrelated SetDrawings before the shell read the event keeps the moved copy.
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue())}, 2)
	if !c.draw.ownOn {
		t.Error("the moved copy went before its event was read")
	}
}

// While a point is being set by a held press, the preview stays in the plot when the pointer leaves it.
func TestThePreviewStaysInThePlot(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	x, y := m.at(1950, 100)
	m.press(x, y)
	m.drag(1590, y) // over the price axis
	pv, ok := c.preview()
	if !ok {
		t.Fatal("no preview")
	}
	sp, _ := c.space(&c.last)
	if px := sp.X(pv.Points[1].Time); px > c.last.plotW+c.view.Spacing {
		t.Errorf("the preview ends at x %v dp, past the plot's %v", px, c.last.plotW)
	}
}

// With Lock all the drawing in progress still has a handle on its set point.
func TestLockAllKeepsThePreviewsHandles(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawMode(DrawMode{LockAll: true})
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	m.hover(m.at(1970, 103))
	m.frame()
	if n := len(shapesOf(c, shapeHandle)); n != 1 {
		t.Errorf("%d handles on the drawing in progress", n)
	}
}

// A new series drops a drawing half placed, a drag, the selection and the chart's copy of a placed drawing.
func TestSetSeriesResetsTheDrawings(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	m.pressAt(1980, 104)
	c.ArmTool("trend")
	m.pressAt(1940, 101)
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Bars: testBars(2000)})
	if c.drawIn.placing != nil || c.draw.ownOn || c.draw.previewOn || c.drawIn.drag.on {
		t.Error("a drawing of the old series is left")
	}
	if _, ok := c.Selected(); ok {
		t.Error("the selection is left")
	}
	if c.Tool() != "trend" {
		t.Errorf("the tool is %q", c.Tool())
	}
}

// A drawing that the state takes away while it is dragged goes: the drag ends and the release reports nothing.
func TestSetDrawingsEndsTheDragOfAGoneDrawing(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	x, y := m.onLine(0.5)
	m.press(x, y)
	m.drag(x+60, y+30)
	c.DrawingEvents()
	c.SetDrawings(nil, 2)
	m.drag(x+80, y+30)
	m.release(x+80, y+30)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("the release of a gone drawing's drag: %+v", evs)
	}
	if c.draw.ownOn || c.drawIn.drag.on {
		t.Error("the chart keeps the gone drawing")
	}
}

// A reload of the same symbol and interval, as for more bars, keeps the selection.
func TestAReloadKeepsTheSelection(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(2000)})
	if id, _ := c.Selected(); id != "a" {
		t.Errorf("after a reload the selection is %q", id)
	}
}

// A second finger during the last tap of a placement makes a pinch: the tap sets nothing, so the line isn't made
// and goes on waiting for its last point with the first one it has.
func TestASecondFingerDuringTheLastTap(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.NewID = func() string { return "f" }
	c.ArmTool("trend")
	s.down(1, 300, 200)
	s.up(1, 300, 200)
	s.down(1, 400, 150) // the last point's press
	s.down(2, 450, 150)
	s.move(2, 550, 150)
	s.up(1, 400, 150)
	s.up(2, 550, 150)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("the events are %+v", evs)
	}
	if c.drawIn.finishing || c.drawIn.placing == nil || c.drawIn.placing.Set() != 1 {
		t.Errorf("the line isn't waiting for its last point: finishing %v, placing %v", c.drawIn.finishing, c.drawIn.placing != nil)
	}
	if c.Tool() != "trend" {
		t.Errorf("the tool is %q", c.Tool())
	}
}

// A drawing that another window locks while it is dragged stays where it was: the drag ends and the release
// reports nothing, as TradingView's lock keeps a drawing from moving.
func TestSetDrawingsEndsTheDragOfADrawingLockedSince(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	x, y := m.onLine(0.5)
	m.press(x, y)
	m.drag(x+60, y+30)
	c.DrawingEvents()
	locked := c.draw.saved[0]
	locked.Edit(func(raw *state.Drawing) { raw.Locked = new(true) })
	c.SetDrawings([]drawings.Drawing{locked}, 2)
	m.drag(x+80, y+30)
	m.release(x+80, y+30)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("the release of a locked drawing's drag: %+v", evs)
	}
	if c.draw.ownOn || c.drawIn.drag.on {
		t.Error("the chart keeps the drag's copy")
	}
}
