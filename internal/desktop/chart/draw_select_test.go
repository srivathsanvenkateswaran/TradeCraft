package chart

import (
	"image"
	"math"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
)

// selectMouse is a mouse on a chart with Trendlines (the real tool) from bar 1940 at price 100 to bar 1980 at
// 104, and the other ones given.
func selectMouse(t *testing.T, more ...drawings.Drawing) *mouse {
	t.Helper()
	m := drawMouse(t)
	c := m.c
	ds := append([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue())}, more...)
	c.SetDrawings(ds, 1)
	m.frame()
	return m
}

// onLine is a point on drawing a's line, a share k of the way from its first point to its second, in device px.
func (m *mouse) onLine(k float64) (float32, float32) {
	x0, y0 := m.at(1940, 100)
	x1, y1 := m.at(1980, 104)
	return x0 + float32(k)*(x1-x0), y0 + float32(k)*(y1-y0)
}

// handles is the outlines of handles in the layer.
func handles(c *Chart) []shapeRec { return shapesOf(c, shapeHandle) }

// radius is a round shape's radius in dp.
func radius(c *Chart, s shapeRec) float64 { return float64(s.max.X-s.min.X) / 2 / c.last.ratio }

// The pointer near a drawing shows its handles at the hover size; away from it, none.
func TestHoverShowsHandles(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	x, y := m.onLine(0.5)
	m.hover(x, y+6) // 3 dp below the line
	hs := handles(c)
	if len(hs) != 2 {
		t.Fatalf("%d handles", len(hs))
	}
	for _, h := range hs {
		// A 1 dp line around a radius of 5.5: its outside is 6 dp from the middle.
		if r := radius(c, h); math.Abs(r-6) > 0.05 || h.col != handleBlue {
			t.Errorf("a handle of radius %v in %v", r, h.col)
		}
	}
	m.hover(x, y+40)
	if hs := handles(c); len(hs) != 0 {
		t.Errorf("%d handles 20 dp away", len(hs))
	}
}

// The pointer is a hand over a body, the arrow over a round handle and the crosshair elsewhere.
func TestHoverCursor(t *testing.T) {
	m := selectMouse(t)
	x, y := m.onLine(0.5)
	m.hover(x, y)
	if got := m.r.Cursor(); got != pointer.CursorPointer {
		t.Errorf("on the body: %v", got)
	}
	m.hover(m.onLine(0))
	if got := m.r.Cursor(); got != pointer.CursorDefault {
		t.Errorf("on a handle: %v", got)
	}
	m.hover(x, y+100)
	if got := m.r.Cursor(); got != pointer.CursorCrosshair {
		t.Errorf("away: %v", got)
	}
	m.hover(x, y)
	m.c.ArmTool("trend")
	m.hover(x, y+1)
	if got := m.r.Cursor(); got != pointer.CursorCrosshair {
		t.Errorf("on the body with a tool armed: %v", got)
	}
}

// A click on a body selects it: its handles have the selected size and colours.
func TestAClickSelects(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	if evs := c.DrawingEvents(); len(evs) != 1 || evs[0].Act != DrawSelected || evs[0].ID != "a" {
		t.Fatalf("the events are %+v", evs)
	}
	m.hover(m.onLine(0.5))
	m.hover(m.onLine(0.5)) // a frame with nothing new
	hs := handles(c)
	if len(hs) != 2 {
		t.Fatalf("%d handles", len(hs))
	}
	for _, h := range hs {
		if r := radius(c, h); math.Abs(r-6) > 0.05 || h.col != handleBlue {
			t.Errorf("a handle of radius %v in %v", r, h.col)
		}
	}
	// The inside is the pane's colour, 5.25 − 0.75 dp across.
	for _, s := range shapesOf(c, shapeHandleFill) {
		if r := radius(c, s); math.Abs(r-4.5) > 0.05 || s.col != c.Theme.Bg {
			t.Errorf("a handle's inside of radius %v in %v", r, s.col)
		}
	}
}

// A click on a drawing that isn't dragged past the slop selects it and moves it by nothing, and the chart
// doesn't pan.
func TestAClickOnADrawingDoesntMoveIt(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	view := c.view
	x, y := m.onLine(0.5)
	m.press(x, y)
	m.drag(x+2, y+1)
	m.drag(x+3, y+3) // 3 dp from the press, inside the 4 dp slop
	m.release(x+3, y+3)
	evs := c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != DrawSelected {
		t.Fatalf("the events are %+v", evs)
	}
	if c.view != view {
		t.Error("the chart panned")
	}
	if c.draw.ownOn {
		t.Error("the chart draws a moved copy")
	}
	m.frame()
	if l := shapesOf(c, shapeLine); len(l) != 1 {
		t.Fatalf("%d lines", len(l))
	}
}

// A press on empty chart deselects, and pans as ever.
func TestAClickOnEmptyChartDeselects(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	c.DrawingEvents()
	view := c.view
	x, y := m.onLine(0.5)
	m.press(x, y+200)
	m.drag(x+60, y+200)
	m.release(x+60, y+200)
	if evs := c.DrawingEvents(); len(evs) != 1 || evs[0].Act != DrawSelected || evs[0].ID != "" {
		t.Fatalf("the events are %+v", evs)
	}
	if c.view == view {
		t.Error("the chart didn't pan")
	}
	if _, ok := c.Selected(); ok {
		t.Error("still selected")
	}
}

// Of two drawings on one place, the later one is hit.
func TestTheTopDrawingIsHit(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{
		trend(t, "under", barTime(c, 1940), 100, barTime(c, 1980), 104, blue()),
		trend(t, "over", barTime(c, 1940), 104, barTime(c, 1980), 100, blue()),
	}, 1)
	m.frame()
	m.click(m.at(1960, 102))
	if id, _ := c.Selected(); id != "over" {
		t.Errorf("selected %q", id)
	}
}

// A drag of the body moves the drawing by whole bars and the drag's distance in price, written once at the
// release.
func TestDraggingABodyMovesByWholeBars(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	view := c.view
	f := &c.last
	x, y := m.onLine(0.5)
	dx, dy := float32(2.4*f.view.Spacing*f.ratio), float32(30*f.ratio)
	before := [2]float64{f.ps.Y(100), f.ps.Y(104)}
	m.press(x, y)
	m.drag(x+dx/2, y+dy/2)
	m.drag(x+dx, y+dy)
	m.release(x+dx, y+dy)
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawSelected, DrawChanged}) || evs[1].Label != "move" || evs[1].ID != "a" {
		t.Fatalf("the events are %+v", evs)
	}
	d := decoded(t, evs[1])
	for k, want := range []int{1942, 1982} {
		if d.Points[k].Time != barTime(c, want) {
			t.Errorf("point %d is at %v, want bar %d", k, d.Points[k].Time, want)
		}
		if y := c.last.ps.Y(d.Points[k].Price); math.Abs(y-before[k]-30) > 0.01 {
			t.Errorf("point %d moved %v dp down, want 30", k, y-before[k])
		}
	}
	if c.view != view {
		t.Error("the chart panned")
	}
}

// However many steps a drag has, one event, at the release.
func TestADragWritesOnce(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	c.DrawingEvents()
	x, y := m.onLine(0.5)
	m.press(x, y)
	for i := range 20 {
		m.drag(x+float32(10*i), y+float32(3*i))
		if evs := c.DrawingEvents(); len(evs) != 0 {
			t.Fatalf("step %d: %+v", i, evs)
		}
	}
	m.release(x+190, y+57)
	if evs := c.DrawingEvents(); len(evs) != 1 || evs[0].Act != DrawChanged {
		t.Errorf("the events are %+v", evs)
	}
}

// A drag of a handle moves its point only.
func TestDraggingAHandleMovesOnePoint(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	c.DrawingEvents()
	x, y := m.onLine(1)
	tx, ty := m.at(1990, 98)
	m.press(x, y)
	m.drag(tx, ty)
	m.release(tx, ty)
	evs := c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != DrawChanged || evs[0].Label != "change" {
		t.Fatalf("the events are %+v", evs)
	}
	d := decoded(t, evs[0])
	if d.Points[0] != (drawings.Point{Time: barTime(c, 1940), Price: 100}) {
		t.Errorf("the first point went to %+v", d.Points[0])
	}
	if d.Points[1].Time != barTime(c, 1990) || !near01(c.last.ps.Y(d.Points[1].Price), c.last.ps.Y(98)) {
		t.Errorf("the second point is %+v", d.Points[1])
	}
}

// A handle's drag goes through the magnet and Shift.
func TestHandleDragUsesTheMagnetAndShift(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	c.SetDrawMode(DrawMode{Magnet: drawings.Magnet{On: true, Mode: drawings.MagnetStrong}})
	x, y := m.onLine(1)
	high := c.disp.bars[1990].High
	tx, ty := m.at(1990, high)
	m.press(x, y)
	m.drag(tx, ty-40)
	m.release(tx, ty-40)
	evs := c.DrawingEvents()
	if len(evs) < 2 || decoded(t, evs[len(evs)-1]).Points[1].Price != high {
		t.Fatalf("with the magnet: %+v", evs)
	}

	c.SetDrawMode(DrawMode{})
	c.SetDrawings([]drawings.Drawing{decoded(t, evs[len(evs)-1])}, 2)
	m.frame()
	x, y = m.at(1990, high)
	// About 15° up from the other point, which Shift holds the handle to.
	x0, y0 := m.at(1940, 100)
	tx, _ = m.at(1995, 103)
	ty = y0 - (tx-x0)*0.27
	m.press(x, y)
	m.sendMods(pointer.Move, pointer.ButtonPrimary, tx, ty, key.ModShift)
	m.sendMods(pointer.Release, 0, tx, ty, key.ModShift)
	evs = c.DrawingEvents()
	if len(evs) == 0 {
		t.Fatal("no event with Shift")
	}
	if d := decoded(t, evs[len(evs)-1]); d.Points[1].Price != d.Points[0].Price {
		t.Errorf("with Shift the prices are %v and %v", d.Points[0].Price, d.Points[1].Price)
	}
}

// The handle under the pointer of the selected drawing has a ring around it.
func TestTheHandleUnderThePointerHasARing(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	m.hover(m.onLine(1))
	m.frame()
	rings := shapesOf(c, shapeRing)
	if len(rings) != 1 {
		t.Fatalf("%d rings", len(rings))
	}
	r := rings[0]
	if got := radius(c, r); math.Abs(got-9) > 0.05 || r.col != theme.ForLinearBlend(withAlpha(handleBlue, 51), c.Theme.Bg) {
		t.Errorf("the ring is %v dp out, in %v", got, r.col)
	}
	x1, y1 := m.onLine(1)
	if mx, my := (r.min.X+r.max.X)/2, (r.min.Y+r.max.Y)/2; math.Abs(float64(mx-x1)) > 0.5 || math.Abs(float64(my-y1)) > 0.5 {
		t.Errorf("the ring is around %v, %v; the handle is at %v, %v", mx, my, x1, y1)
	}
}

// A locked drawing is selected by a press, shows no handles, and a drag on it pans the chart.
func TestALockedDrawingPans(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	d := trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue())
	d.Raw.Locked = new(true)
	c.SetDrawings([]drawings.Drawing{d}, 1)
	m.frame()
	lockedPans(t, m)
}

func lockedPans(t *testing.T, m *mouse) {
	t.Helper()
	c := m.c
	view := c.view
	x, y := m.onLine(0.5)
	m.press(x, y)
	m.drag(x+60, y+20)
	m.release(x+60, y+20)
	if c.view == view {
		t.Error("the chart didn't pan")
	}
	evs := c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != DrawSelected || evs[0].ID != "a" {
		t.Errorf("the events are %+v", evs)
	}
	m.frame()
	if hs := handles(c); len(hs) != 0 || c.draw.ownOn {
		t.Errorf("%d handles; moved copy %v", len(hs), c.draw.ownOn)
	}
}

func TestLockAllLocksEveryDrawing(t *testing.T) {
	m := selectMouse(t)
	m.c.SetDrawMode(DrawMode{LockAll: true})
	lockedPans(t, m)
}

// A drag that the pointer's going away or Esc cancels puts the drawing back, and says nothing.
func TestCancelPutsTheDrawingBack(t *testing.T) {
	for _, how := range []string{"cancel", "esc"} {
		m := selectMouse(t)
		c := m.c
		m.click(m.onLine(0.5))
		c.DrawingEvents()
		x, y := m.onLine(0.5)
		m.press(x, y)
		m.drag(x+80, y+40)
		if !c.draw.ownOn {
			t.Fatalf("%s: the drag moved nothing", how)
		}
		if how == "cancel" {
			m.cancel()
		} else {
			c.CancelDrawing()
		}
		m.release(x+80, y+40)
		m.frame()
		if evs := c.DrawingEvents(); len(evs) != 0 || c.draw.ownOn {
			t.Errorf("%s: events %+v, moved copy %v", how, evs, c.draw.ownOn)
		}
		if id, _ := c.Selected(); id != "a" {
			t.Errorf("%s: selected %q", how, id)
		}
	}
}

func TestSelectByID(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	if !c.Select("a") {
		t.Fatal("Select(a) is false")
	}
	if id, ok := c.Selected(); !ok || id != "a" {
		t.Errorf("selected %q", id)
	}
	if c.Select("zz") {
		t.Error("Select of no drawing is true")
	}
	if id, _ := c.Selected(); id != "a" {
		t.Errorf("a failed Select changed the selection to %q", id)
	}
	if !c.Select("") {
		t.Error(`Select("") is false`)
	}
	if _, ok := c.Selected(); ok {
		t.Error("still selected")
	}
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("Select reported %+v", evs)
	}
}

// DrawingBox is the box around the drawing's line on screen.
func TestDrawingBox(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	r, ok := c.DrawingBox("a")
	if !ok {
		t.Fatal("no box")
	}
	x0, y0 := m.onLine(0)
	x1, y1 := m.onLine(1)
	if math.Abs(float64(r.Min.X)-float64(x0)) > 1 || math.Abs(float64(r.Max.X)-float64(x1)) > 1 ||
		math.Abs(float64(r.Min.Y)-float64(min(y0, y1))) > 1 || math.Abs(float64(r.Max.Y)-float64(max(y0, y1))) > 1 {
		t.Errorf("the box is %v; the line from %v,%v to %v,%v", r, x0, y0, x1, y1)
	}
	if _, ok := c.DrawingBox("zz"); ok {
		t.Error("a box for no drawing")
	}
}

// A finger on a drawing selects it and drags it, and doesn't pan.
func TestAFingerDragsADrawing(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue())}, 1)
	s.frame()
	f := &c.last
	x, y := float32(f.view.X(1960)), float32(f.ps.Y(102))
	view := c.view
	s.down(1, x, y)
	s.move(1, x+30, y+20)
	s.move(1, x+60, y+40)
	s.up(1, x+60, y+40)
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawSelected, DrawChanged}) {
		t.Fatalf("the events are %+v", evs)
	}
	if c.view != view {
		t.Error("the finger panned")
	}
}

// A frame in which nothing changed builds nothing and asks for no frame.
func TestSelectedDrawingIsIdle(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	m.hover(m.onLine(0.5))
	builds := c.DrawingBuilds()
	for range 5 {
		m.frame()
	}
	if c.DrawingBuilds() != builds {
		t.Errorf("%d builds in five frames with nothing new", c.DrawingBuilds()-builds)
	}
	if _, ok := c.NextFrame(); ok {
		t.Error("the chart asks for a frame")
	}
	// The pointer moving along the line, on the same drawing, builds nothing either.
	x, y := m.onLine(0.4)
	m.hover(x, y)
	b := c.DrawingBuilds()
	m.hover(x+1, y)
	if c.DrawingBuilds() != b {
		t.Error("a move along the line built the layer")
	}
}

// The pointer takes a 2 dp Trendline 4 dp from its middle and not 5, and its handle 8 dp past its end and not
// 9, as TradingView (measurements 30.2).
func TestHoverCursorAtTheMeasuredDistances(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 100, blue())}, 1)
	m.frame()
	x0, y := m.at(1940, 100)
	x1, _ := m.at(1980, 100)
	mid := (x0 + x1) / 2
	r := float32(c.last.ratio)
	for _, tc := range []struct {
		x, y float32
		want pointer.Cursor
	}{
		// A hair inside 4 and 8 dp: the positions go through float32.
		{mid, y + 4*r - 0.01, pointer.CursorPointer}, {mid, y - 4*r + 0.01, pointer.CursorPointer}, {mid, y + 5*r, pointer.CursorCrosshair},
		{x1 + 8*r - 0.01, y, pointer.CursorDefault}, {x1 + 9*r, y, pointer.CursorCrosshair},
	} {
		m.hover(tc.x, tc.y)
		if got := m.r.Cursor(); got != tc.want {
			t.Errorf("at %v, %v from the line: %v, want %v", (tc.x-mid)/r, (tc.y-y)/r, got, tc.want)
		}
	}
}

// While a drawing's body is dragged the pointer is a closed hand, `grabbing`, as on TradingView.
func TestDraggingABodyGrabs(t *testing.T) {
	m := selectMouse(t)
	x, y := m.onLine(0.5)
	m.press(x, y)
	m.drag(x+40, y+20)
	if got := m.r.Cursor(); got != pointer.CursorGrabbing {
		t.Errorf("while dragging the body: %v", got)
	}
	m.release(x+40, y+20)
	if got := m.r.Cursor(); got == pointer.CursorGrabbing {
		t.Error("still grabbing after the release")
	}
}

// A right press on the price pane beside any drawing asks for the chart's menu at the pointer, with the price
// there as the axis writes it in prices: no pan starts, and the selected drawing stays selected.
func TestARightPressOnEmptyChart(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	m.click(m.onLine(0.5))
	c.DrawingEvents()
	off := c.RightOffset()
	x, y := float32(300), float32(80)
	m.send(pointer.Press, pointer.ButtonSecondary, x, y)
	m.send(pointer.Move, pointer.ButtonSecondary, x-80, y+30)
	m.send(pointer.Release, 0, x-80, y+30)
	evs := c.DrawingEvents()
	if got := acts(evs); !sameActs(got, []DrawAct{ChartMenu}) {
		t.Fatalf("the events are %v", got)
	}
	e := evs[0]
	f := &c.last
	price := f.ps.Price(float64(y) / f.ratio)
	if e.At != image.Pt(int(x), int(y)) || e.Price != price || e.Label != f.ps.Conv.PriceLabel(price) {
		t.Errorf("the menu is at %v for %v %q; want %v %q", e.At, e.Price, e.Label, price, f.ps.Conv.PriceLabel(price))
	}
	if sel, _ := c.Selected(); sel != "a" {
		t.Errorf("selected %q", sel)
	}
	if c.RightOffset() != off {
		t.Error("the right drag panned the chart")
	}
	// In percent the price is still a price, written as the axis writes prices.
	c.SetMode(scale.Percent)
	m.frame()
	m.send(pointer.Press, pointer.ButtonSecondary, x, y)
	m.send(pointer.Release, 0, x, y)
	evs = c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != ChartMenu || strings.Contains(evs[0].Label, "%") {
		t.Errorf("in percent the events are %+v", evs)
	}
}

// A right press on an axis asks for that axis's menu, and starts no drag of it.
func TestARightPressOnTheAxes(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	c.DrawingEvents()
	spacing, auto := c.Spacing(), c.AutoScale()
	for _, p := range []struct {
		x, y float32
		want DrawAct
	}{{axisX, 300, PriceAxisMenu}, {400, axisY, TimeAxisMenu}} {
		m.send(pointer.Press, pointer.ButtonSecondary, p.x, p.y)
		m.send(pointer.Move, pointer.ButtonSecondary, p.x-60, p.y-60)
		m.send(pointer.Release, 0, p.x-60, p.y-60)
		evs := c.DrawingEvents()
		if len(evs) != 1 || evs[0].Act != p.want || evs[0].At != image.Pt(int(p.x), int(p.y)) {
			t.Errorf("a right press at %v, %v: %+v", p.x, p.y, evs)
		}
	}
	if c.Spacing() != spacing || c.AutoScale() != auto {
		t.Errorf("a right drag on an axis stretched it: spacing %v, auto %v", c.Spacing(), c.AutoScale())
	}
}

// With CtrlClickMenu, as on a Mac, a Ctrl-click on an axis asks for its menu as a right click does, and drags
// nothing: not the axes, not an indicator pane's axis, not the line between panes. Off a Mac a Ctrl-drag of the
// price axis stretches it as before.
func TestACtrlClickOnTheAxesAsksForTheirMenus(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	c.CtrlClickMenu = true
	c.DrawingEvents()
	spacing, auto, hs := c.Spacing(), c.AutoScale(), heights(c)
	p := c.last.panes[0].rect
	for _, tc := range []struct {
		x, y float32
		want DrawAct
		pane int
	}{{axisX, 200, PriceAxisMenu, 0}, {400, axisY, TimeAxisMenu, 0}, {axisX, float32(p.Min.Y + p.Dy()/3), PriceAxisMenu, 1}} {
		m.sendMods(pointer.Press, pointer.ButtonPrimary, tc.x, tc.y, key.ModCtrl)
		m.sendMods(pointer.Move, pointer.ButtonPrimary, tc.x-60, tc.y+60, key.ModCtrl)
		m.sendMods(pointer.Release, 0, tc.x-60, tc.y+60, key.ModCtrl)
		evs := c.DrawingEvents()
		if len(evs) != 1 || evs[0].Act != tc.want || evs[0].Pane != tc.pane || evs[0].At != image.Pt(int(tc.x), int(tc.y)) {
			t.Errorf("a Ctrl-click at %v, %v: %+v", tc.x, tc.y, evs)
		}
	}
	y := m.sepY(0)
	m.sendMods(pointer.Press, pointer.ButtonPrimary, 400, y, key.ModCtrl)
	m.sendMods(pointer.Move, pointer.ButtonPrimary, 400, y-80, key.ModCtrl)
	m.sendMods(pointer.Release, 0, 400, y-80, key.ModCtrl)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("a Ctrl-drag of the line between panes: %+v", evs)
	}
	if c.Spacing() != spacing || c.AutoScale() != auto || !c.ScaleOn(1, ScaleAuto) || heights(c)[0] != hs[0] {
		t.Errorf("a Ctrl-drag moved something: spacing %v, auto %v, RSI's fit %v, heights %v (%v)", c.Spacing(), c.AutoScale(), c.ScaleOn(1, ScaleAuto), heights(c), hs)
	}
	c.CtrlClickMenu = false
	m.sendMods(pointer.Press, pointer.ButtonPrimary, axisX, 200, key.ModCtrl)
	m.sendMods(pointer.Move, pointer.ButtonPrimary, axisX, 260, key.ModCtrl)
	m.sendMods(pointer.Release, 0, axisX, 260, key.ModCtrl)
	if c.AutoScale() {
		t.Error("off a Mac a Ctrl-drag of the price axis didn't stretch it")
	}
}

// A right press on an indicator pane's plot asks for the chart's menu with that pane's value (P: TradingView's
// menu there wasn't measured); one on the plus button or a navigation button asks for the chart's menu and
// clicks nothing, also a Mac's Ctrl-click; one on the line between panes asks for nothing (P).
func TestMenusOnPanesAndControls(t *testing.T) {
	m := paneMouse(t)
	c := m.c
	c.PlusButton, c.NavButtons, c.CtrlClickMenu = true, true, true
	m.frame()
	c.DrawingEvents()
	p := c.last.panes[0]
	y := float32(p.rect.Min.Y + p.rect.Dy()/2)
	m.send(pointer.Press, pointer.ButtonSecondary, 400, y)
	m.send(pointer.Release, 0, 400, y)
	evs := c.DrawingEvents()
	want := p.ps.Price((float64(y) - float64(p.rect.Min.Y)) / c.last.ratio)
	if len(evs) != 1 || evs[0].Act != ChartMenu || evs[0].Pane != 1 || evs[0].Price != want || evs[0].Label != p.label(want) {
		t.Errorf("a right press in RSI's pane: %+v", evs)
	}
	m.hover(400, 300)
	b := c.plus.box
	x, by := float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2
	m.hover(x, by)
	for _, ctrl := range []bool{false, true} {
		if ctrl {
			m.sendMods(pointer.Press, pointer.ButtonPrimary, x, by, key.ModCtrl)
			m.sendMods(pointer.Release, 0, x, by, key.ModCtrl)
		} else {
			m.send(pointer.Press, pointer.ButtonSecondary, x, by)
			m.send(pointer.Release, 0, x, by)
		}
		if got := acts(c.DrawingEvents()); !sameActs(got, []DrawAct{ChartMenu}) {
			t.Errorf("a menu press (Ctrl %v) on the plus button: %v", ctrl, got)
		}
	}
	y = m.sepY(0)
	m.send(pointer.Press, pointer.ButtonSecondary, 400, y)
	m.send(pointer.Release, 0, 400, y)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("a right press on the line between panes: %+v", acts(evs))
	}
}
