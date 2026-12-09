package chart

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// What the shell asks of the drawings for the selected drawing's toolbar, its dialog and its menu (PR 5).

// Placing is whether a drawing is being placed: a tool is armed and its first point is set. The selected
// drawing's toolbar doesn't show meanwhile (measurements 25.1).
func (c *Chart) Placing() bool { return c.drawIn.placing != nil }

// Overriding is whether the chart draws a drawing that Override gave it in place of the saved one.
func (c *Chart) Overriding() bool { return c.draw.overOn }

// OverrideDrawing is the drawing Override gave the chart, while it draws one.
func (c *Chart) OverrideDrawing() (drawings.Drawing, bool) { return c.draw.over, c.draw.overOn }

// drawMenuPress is a press of the secondary button at pos, in the chart's local device pixels. On a drawing's
// body or handle it selects the drawing and asks for its menu (DrawMenu, with the pointer's place in At),
// starts no drag and sets no point, also while a tool is armed, and is true. Elsewhere it is false: the
// chart's own menu is Task D60's.
func (c *Chart) drawMenuPress(pos f32.Point) bool {
	i, _, ok := c.hitAt(pos)
	if !ok || c.drawIn.drag.on || c.drawIn.pressing {
		return false
	}
	id := c.draw.shown[i].ID()
	c.selectDrawing(id, true)
	c.emit(DrawingEvent{Act: DrawMenu, ID: id, At: image.Pt(int(pos.X), int(pos.Y))})
	return true
}

// styledRaw is a drawing being made with its tool's remembered style (ToolStyle).
func (c *Chart) styledRaw(raw state.Drawing) state.Drawing {
	if c.ToolStyle == nil {
		return raw
	}
	return c.ToolStyle(raw)
}

// styledPreview is the drawing in progress with its tool's remembered style, as it will be made.
func (c *Chart) styledPreview(d drawings.Drawing) drawings.Drawing {
	if c.ToolStyle == nil {
		return d
	}
	if styled, ok := drawings.Decode(c.ToolStyle(d.Raw)); ok {
		return styled
	}
	return d
}

// Preview is the drawing in progress as it is drawn, while there is one.
func (c *Chart) Preview() (drawings.Drawing, bool) { return c.preview() }

// asksForMenu is whether a press asks for a drawing's menu: the secondary button, or with CtrlClickMenu the
// primary one with Ctrl, as a Mac's Ctrl-click.
func (c *Chart) asksForMenu(e pointer.Event) bool {
	return e.Buttons == pointer.ButtonSecondary ||
		c.CtrlClickMenu && e.Buttons == pointer.ButtonPrimary && e.Modifiers.Contain(key.ModCtrl)
}
