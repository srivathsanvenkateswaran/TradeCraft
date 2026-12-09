package chart

import (
	"image"
	"slices"
	"testing"

	"gioui.org/io/pointer"
)

// A right press on a drawing selects it and asks for its menu at the pointer; the view doesn't move and the
// drawing doesn't either.
func TestARightPressOnADrawingAsksForItsMenu(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	c.DrawingEvents()
	off := c.RightOffset()
	x, y := m.onLine(0.5)
	m.send(pointer.Press, pointer.ButtonSecondary, x, y)
	m.send(pointer.Move, pointer.ButtonSecondary, x-80, y+30)
	m.send(pointer.Release, 0, x-80, y+30)
	evs := c.DrawingEvents()
	if got := acts(evs); !slices.Equal(got, []DrawAct{DrawSelected, DrawMenu}) {
		t.Fatalf("the events are %v", got)
	}
	at := evs[1].At
	if evs[1].ID != "a" || at != image.Pt(int(x), int(y)) {
		t.Errorf("the menu is for %q at %v", evs[1].ID, at)
	}
	if sel, _ := c.Selected(); sel != "a" {
		t.Errorf("selected %q", sel)
	}
	if c.RightOffset() != off {
		t.Error("the right drag panned the chart")
	}
}

// With a tool armed, a right press on a drawing places no point.
func TestARightPressWhileArmedPlacesNothing(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	c.ArmTool("trend")
	c.DrawingEvents()
	x, y := m.onLine(0.5)
	m.send(pointer.Press, pointer.ButtonSecondary, x, y)
	m.send(pointer.Release, 0, x, y)
	if c.Placing() {
		t.Error("a right press set a point")
	}
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawCreated {
			t.Error("a right press made a drawing")
		}
	}
}
