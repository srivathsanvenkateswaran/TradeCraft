package chart

import (
	"testing"

	"tradecraft/internal/desktop/drawings"
)

// PR 9's text in PR 10's panes.

// A line's "Add text" is hit where the line is drawn, in an indicator's pane too, and the text box is asked for
// at the text's place in the window.
func TestALinesTextInAnIndicatorPane(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{paneTrend(t, c, "p", "rsi", 1940, 50, 1980, 50)}, 1)
	c.Select("p")
	m.frame()
	pane := c.last.panes[0].rect
	onLine := func() (float32, float32) { return m.inPane(1960, 50) }
	m.hover(onLine()) // selected and under the pointer, the line shows its "Add text"
	r, ok := c.TextRect("p")
	if !ok {
		t.Fatal("the line's Add text has no place")
	}
	if !r.In(pane) {
		t.Fatalf("the text is at %v, the line's pane at %v", r, pane)
	}
	c.DrawingEvents()
	x, y := float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2)
	m.hover(x, y)
	if !c.drawIn.hoverHint {
		t.Error("the pointer on the Add text isn't on the hint")
	}
	m.click(x, y)
	var asked *DrawingEvent
	evs := c.DrawingEvents()
	for i := range evs {
		if evs[i].Act == DrawText {
			asked = &evs[i]
		}
	}
	if asked == nil {
		t.Fatal("a click on the selected line's text asked for no text box")
	}
	if asked.ID != "p" || asked.Rect != r {
		t.Errorf("the box is asked for %q at %v, want p at %v", asked.ID, asked.Rect, r)
	}
	// The same height in the price pane's own coordinates isn't the text.
	c.Select("p")
	m.hover(onLine())
	c.DrawingEvents()
	m.hover(x, y-float32(pane.Min.Y))
	if c.drawIn.hoverHint {
		t.Error("the pointer in the price pane is on the hint")
	}
	m.click(x, y-float32(pane.Min.Y))
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawText {
			t.Error("a click in the price pane, as far under its top as the text is under RSI's, opened the text box")
		}
	}
}

// A Text placed in an indicator's pane asks for its box there, and is that pane's drawing.
func TestATextPlacedInAnIndicatorPane(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.ArmTool("text")
	c.DrawingEvents()
	pane := c.last.panes[0].rect
	x, y := m.inPane(1960, 50)
	m.click(x, y)
	m.frame()
	for _, e := range c.DrawingEvents() {
		if e.Act != DrawText {
			continue
		}
		if !e.Pending || e.Drawing.Pane == nil || *e.Drawing.Pane != "rsi" {
			t.Errorf("the new Text: pending %v, pane %v", e.Pending, e.Drawing.Pane)
		}
		if !e.Rect.Overlaps(pane) || e.Rect.Min.Y < pane.Min.Y {
			t.Errorf("its box is asked for at %v, RSI's pane is at %v", e.Rect, pane)
		}
		return
	}
	t.Fatal("the placed Text asked for no box")
}
