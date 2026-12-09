package chart

import (
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
)

// crossLines is which of the crosshair's lines the last frame's dashes have.
func crossLines(c *Chart) (horizontal, vertical bool) {
	for _, d := range c.batch.dash {
		if d.x1-d.x0 > d.y1-d.y0 {
			horizontal = true
		} else {
			vertical = true
		}
	}
	return horizontal, vertical
}

var cursorNames = map[Cursor]string{CursorCross: "Cross", CursorDot: "Dot", CursorArrow: "Arrow", CursorHLine: "Horizontal cursor",
	CursorVLine: "Vertical cursor", CursorEraser: "Eraser"}

// Each mode draws the crosshair's lines of 24.8: both, none for Arrow, one for the two line cursors.
func TestCursorLines(t *testing.T) {
	for k, want := range map[Cursor][2]bool{
		CursorCross: {true, true}, CursorDot: {true, true}, CursorArrow: {false, false},
		CursorHLine: {true, false}, CursorVLine: {false, true}, CursorEraser: {true, true},
	} {
		m := drawMouse(t)
		m.c.SetCursor(k)
		m.hover(600, 400)
		if h, v := crossLines(m.c); h != want[0] || v != want[1] {
			t.Errorf("%s: horizontal %v and vertical %v, want %v", cursorNames[k], h, v, want)
		}
		if m.c.Cursor() != k {
			t.Errorf("%s: Cursor is %v", cursorNames[k], m.c.Cursor())
		}
	}
}

// The pointer's shape per mode, away from any drawing: the system's crosshair, none where the chart draws
// its own pointer, the arrow for Arrow. Over a drawing a mode without its own pointer has the drawing's.
func TestShapePointer(t *testing.T) {
	for k, want := range map[Cursor]pointer.Cursor{
		CursorCross: pointer.CursorCrosshair, CursorDot: pointer.CursorNone, CursorArrow: pointer.CursorDefault,
		CursorHLine: pointer.CursorCrosshair, CursorVLine: pointer.CursorCrosshair, CursorEraser: pointer.CursorNone,
	} {
		m := selectMouse(t)
		m.c.SetCursor(k)
		x, y := m.onLine(0.5)
		m.hover(x, y+200)
		if got := m.r.Cursor(); got != want {
			t.Errorf("%s away from the drawing: %v, want %v", cursorNames[k], got, want)
		}
		m.hover(x, y)
		want = pointer.CursorPointer
		if k == CursorEraser {
			want = pointer.CursorNone
		}
		if got := m.r.Cursor(); got != want {
			t.Errorf("%s on the drawing: %v, want %v", cursorNames[k], got, want)
		}
	}
}

// The Dot and the Eraser are drawn where the pointer is; the other modes draw nothing there, and neither is
// drawn with a tool armed.
func TestDotAndEraserAreDrawnAtThePointer(t *testing.T) {
	for _, k := range []Cursor{CursorCross, CursorDot, CursorArrow, CursorEraser} {
		m := drawMouse(t)
		m.c.SetCursor(k)
		m.hover(600, 400)
		r := m.c.pointerMode.drawn
		at := m.c.hover.Round()
		switch drawn := !r.Empty(); {
		case (k == CursorDot || k == CursorEraser) != drawn:
			t.Errorf("%s: drawn at %v", cursorNames[k], r)
		case drawn && !at.In(r):
			t.Errorf("%s: drawn at %v, the pointer at %v", cursorNames[k], r, at)
		}
		m.c.ArmTool("trend")
		m.hover(601, 400)
		if !m.c.pointerMode.drawn.Empty() {
			t.Errorf("%s with a tool armed: drawn at %v", cursorNames[k], m.c.pointerMode.drawn)
		}
	}
	m := drawMouse(t)
	m.c.SetCursor(CursorDot)
	m.hover(600, 400)
	if r := m.c.pointerMode.drawn; r.Dx() != 12 || r.Dy() != 12 {
		t.Errorf("at 2× the dot is %v, want 3 dp round", r)
	}
}

// A press of the Eraser on a drawing reports DrawErased with its id; the Eraser stays on and the chart
// doesn't pan.
func TestTheEraserErasesOnAPress(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	c.SetCursor(CursorEraser)
	view := c.view
	x, y := m.onLine(0.5)
	m.press(x, y)
	m.drag(x+60, y)
	m.release(x+60, y)
	evs := c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != DrawErased || evs[0].ID != "a" {
		t.Errorf("the events are %+v", evs)
	}
	if c.Cursor() != CursorEraser || c.view != view {
		t.Errorf("after erasing the cursor is %v and the view moved %v", c.Cursor(), c.view != view)
	}
}

// A locked drawing isn't erased, by its own lock or Lock all: the press pans.
func TestTheEraserSparesALockedDrawing(t *testing.T) {
	for _, all := range []bool{false, true} {
		m := drawMouse(t)
		c := m.c
		d := trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue())
		if !all {
			d.Raw.Locked = new(true)
		}
		c.SetDrawings([]drawings.Drawing{d}, 1)
		c.SetDrawMode(DrawMode{LockAll: all})
		c.SetCursor(CursorEraser)
		m.frame()
		view := c.view
		x, y := m.onLine(0.5)
		m.press(x, y)
		m.drag(x+60, y+20)
		m.release(x+60, y+20)
		for _, e := range c.DrawingEvents() {
			if e.Act == DrawErased {
				t.Errorf("lock all %v: the locked drawing was erased", all)
			}
		}
		if c.view == view {
			t.Errorf("lock all %v: the press on a locked drawing didn't pan", all)
		}
	}
}

func TestTheEraserPansOnEmptyChart(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	c.SetCursor(CursorEraser)
	view := c.view
	m.press(400, 300)
	m.drag(500, 300)
	m.release(500, 300)
	if c.view == view {
		t.Error("the Eraser's drag on empty chart didn't pan")
	}
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawErased {
			t.Errorf("an empty press erased %s", e.ID)
		}
	}
}

// The Eraser reaches a line within half its width and 3 dp, and an end within 8 dp (30.2).
func TestTheEraserReach(t *testing.T) {
	for _, tc := range []struct {
		dx, dy float32 // dp from the line's middle, or from its right end with end set
		end    bool
		erases bool
	}{{0, 3.9, false, true}, {0, 4.6, false, false}, {7.5, 0, true, true}, {0, 7.5, true, true}, {8.6, 0, true, false}} {
		m := drawMouse(t)
		c := m.c
		c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 100, blue())}, 1)
		c.SetCursor(CursorEraser)
		m.frame()
		x0, y0 := m.at(1940, 100)
		x1, _ := m.at(1980, 100)
		x := (x0 + x1) / 2
		if tc.end {
			x = x1
		}
		r := float32(c.last.ratio)
		m.click(x+tc.dx*r, y0+tc.dy*r)
		erased := false
		for _, e := range c.DrawingEvents() {
			erased = erased || e.Act == DrawErased
		}
		if erased != tc.erases {
			t.Errorf("%+v: erased %v", tc, erased)
		}
	}
}

// Hidden studies draw no pane and no row; the chart keeps them, takes new ones while hidden, and shows them
// again (the column's Hide indicators).
func TestHideStudies(t *testing.T) {
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	var r input.Router
	layoutAt(c, &r, 1000, 1028, 1)
	if len(c.last.panes) != 1 {
		t.Fatalf("%d panes before hiding", len(c.last.panes))
	}
	c.SetHideStudies(true)
	layoutAt(c, &r, 1000, 1028, 1)
	if len(c.last.panes) != 0 || len(c.Studies()) != 1 || !c.HidesStudies() {
		t.Errorf("hidden: %d panes, %d studies kept", len(c.last.panes), len(c.Studies()))
	}
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	layoutAt(c, &r, 1000, 1028, 1)
	if len(c.last.panes) != 0 || len(c.Studies()) != 2 {
		t.Errorf("set while hidden: %d panes, %d studies kept", len(c.last.panes), len(c.Studies()))
	}
	c.SetHideStudies(false)
	layoutAt(c, &r, 1000, 1028, 1)
	if len(c.last.panes) != 2 {
		t.Errorf("shown again: %d panes", len(c.last.panes))
	}
}

// Over a drawing the Dot gives way to the drawing's pointer, the hand: the two aren't shown together. Away
// from it the dot is back.
func TestTheDotGivesWayToADrawingsPointer(t *testing.T) {
	m := selectMouse(t)
	m.c.SetCursor(CursorDot)
	x, y := m.onLine(0.5)
	m.hover(x, y)
	if got := m.r.Cursor(); got != pointer.CursorPointer || !m.c.pointerMode.drawn.Empty() {
		t.Errorf("over the drawing the pointer is %v and the dot at %v", got, m.c.pointerMode.drawn)
	}
	m.hover(x, y+200)
	if got := m.r.Cursor(); got != pointer.CursorNone || m.c.pointerMode.drawn.Empty() {
		t.Errorf("away from it the pointer is %v and the dot at %v", got, m.c.pointerMode.drawn)
	}
}
