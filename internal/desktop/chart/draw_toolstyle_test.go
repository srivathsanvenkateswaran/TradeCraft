package chart

import (
	"testing"

	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// With ToolStyle set, a drawing is in its tool's remembered style from the first point: the preview and the
// drawing made at the last click.
func TestThePreviewHasTheToolsStyle(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ToolStyle = func(raw state.Drawing) state.Drawing {
		raw.Color = new("#f23645")
		return raw
	}
	c.ArmTool("trend")
	m.pressAt(1940, 100)
	x, y := m.at(1970, 103)
	m.hover(x, y)
	p, ok := c.preview()
	if !ok || p.Style().Line != theme.Hex("#f23645") {
		t.Fatalf("the preview is %v in %v", ok, p.Style().Line)
	}
	m.click(x, y)
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawCreated && (e.Drawing.Color == nil || *e.Drawing.Color != "#f23645") {
			t.Errorf("the drawing made is in %v", e.Drawing.Color)
		}
	}
}

// A tool without a remembered style is asked once a placement, not at each move of the pointer, and its
// preview isn't decoded again.
func TestAnUnstyledToolIsAskedOncePerPlacement(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	asked := 0
	c.ToolStyle = func(raw state.Drawing) state.Drawing {
		asked++
		return raw
	}
	c.ArmTool("trend")
	m.pressAt(1940, 100)
	for i := range 5 {
		x, y := m.at(1950+i*5, 101)
		m.hover(x, y)
	}
	if asked != 1 {
		t.Errorf("the tool's style was asked %d times for one placement's moves", asked)
	}
	x, y := m.at(1975, 103)
	m.click(x, y) // the drawing made asks once more
	c.ArmTool("trend")
	m.pressAt(1990, 104)
	m.hover(m.at(2000, 104))
	if asked != 3 {
		t.Errorf("after a second placement it was asked %d times, want 3", asked)
	}
}
