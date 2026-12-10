package chart

import (
	"testing"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// A browser's Long position without a target, dragged away and back to where it was, reports nothing: no
// change, no undo entry. Dragged away, it reports one change, which writes its target.
func TestAPositionDraggedBackReportsNothing(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	p := c.data.Bars[1950].Close
	d, ok := drawings.Decode(state.Drawing{ID: new("l"), Type: new("long"), RR: new(2.0), Points: []state.Point{
		{Time: new(barTime(c, 1950)), Price: new(p)}, {Time: new(barTime(c, 1975)), Price: new(p * 0.99)},
	}})
	if !ok {
		t.Fatal("the long doesn't decode")
	}
	c.SetDrawings([]drawings.Drawing{d}, 1)
	m.frame()
	x, y := m.at(1960, p*1.005) // inside the target's zone
	m.click(x, y)
	c.DrawingEvents()
	m.press(x, y)
	m.drag(x+60, y+30)
	m.drag(x, y)
	m.release(x, y)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("dragged back: %+v", evs)
	}
	m.press(x, y)
	m.drag(x+60, y+30)
	m.release(x+60, y+30)
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawChanged}) || evs[0].Drawing.Target == nil {
		t.Errorf("dragged away: %+v", evs)
	}
}

// The chart's space says it is log on a log price scale only (a position's levels stay above 0 there).
func TestTheSpaceKnowsALogScale(t *testing.T) {
	for _, tc := range []struct {
		mode scale.Mode
		log  bool
	}{{scale.Normal, false}, {scale.Log, true}, {scale.Percent, false}, {scale.Indexed, false}} {
		m := drawMouse(t)
		m.c.SetMode(tc.mode)
		m.frame()
		sp, ok := m.c.space(&m.c.last)
		if !ok || sp.LogScale() != tc.log {
			t.Errorf("mode %v: LogScale is %v, %v", tc.mode, ok && sp.LogScale(), ok)
		}
	}
}
