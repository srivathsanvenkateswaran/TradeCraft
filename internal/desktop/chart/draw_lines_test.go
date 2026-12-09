package chart

import (
	"testing"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// The line tools of the Lines section on the chart (PR 4), with their real behaviours.

// level is a saved one-point drawing of the tool typ at bar time t and price p.
func level(t *testing.T, id, typ string, tm, p float64) drawings.Drawing {
	t.Helper()
	d, ok := drawings.Decode(state.Drawing{ID: new(id), Type: new(typ), Color: new(blue()),
		Points: []state.Point{{Time: new(tm), Price: new(p)}}})
	if !ok {
		t.Fatalf("the %s doesn't decode", typ)
	}
	return d
}

// A selected Horizontal line that another window moves far above the view shows no line, no handle and no
// label on the axis, and stays selected.
func TestALevelOutsideThePaneShowsNothing(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	f := &c.last
	c.SetDrawings([]drawings.Drawing{level(t, "h", "hline", barTime(c, 1950), 101)}, 1)
	m.frame()
	c.Select("h")
	m.frame()
	if len(shapesOf(c, shapeLine)) != 1 || len(handles(c)) != 1 || len(marksOf(c, markPriceLabel)) != 1 {
		t.Fatalf("in view: %d lines, %d handles, %d price labels",
			len(shapesOf(c, shapeLine)), len(handles(c)), len(marksOf(c, markPriceLabel)))
	}
	c.SetDrawings([]drawings.Drawing{level(t, "h", "hline", barTime(c, 1950), f.ps.Price(-5000))}, 2)
	m.frame()
	if len(c.draw.shapes) != 0 || len(c.draw.axisMarks) != 0 {
		t.Errorf("far above: the layer drew %+v and the axes %+v", c.draw.shapes, c.draw.axisMarks)
	}
	if id, _ := c.Selected(); id != "h" {
		t.Errorf("the selection is %q", id)
	}
	if n, _ := c.DrawingHandles("h"); n != 0 {
		t.Errorf("%d handles", n)
	}
}
