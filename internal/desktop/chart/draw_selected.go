package chart

import "tradecraft/internal/desktop/drawings"

// What the shell asks of the drawings for the selected drawing's toolbar, its dialog and its menu (PR 5).

// Placing is whether a drawing is being placed: a tool is armed and its first point is set. The selected
// drawing's toolbar doesn't show meanwhile (measurements 25.1).
func (c *Chart) Placing() bool { return c.drawIn.placing != nil }

// Overriding is whether the chart draws a drawing that Override gave it in place of the saved one.
func (c *Chart) Overriding() bool { return c.draw.overOn }

// OverrideDrawing is the drawing Override gave the chart, while it draws one.
func (c *Chart) OverrideDrawing() (drawings.Drawing, bool) { return c.draw.over, c.draw.overOn }
