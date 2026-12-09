package chart

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/event"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
)

// What the shell asks of the drawings for the selected drawing's toolbar, its dialog and its menu (PR 5).

// Placing is whether a drawing is being placed: a tool is armed and its first point is set. The selected
// drawing's toolbar doesn't show meanwhile (measurements 25.1).
func (c *Chart) Placing() bool { return c.drawIn.placing != nil }

// Overriding is whether the chart draws a drawing that Override gave it in place of the saved one.
func (c *Chart) Overriding() bool { return c.draw.overOn }

// OverrideDrawing is the drawing Override gave the chart, while it draws one.
func (c *Chart) OverrideDrawing() (drawings.Drawing, bool) { return c.draw.over, c.draw.overOn }

// chartMenuPress is a press of the secondary button at pos that no drawing took: on the price pane's plot it
// asks for the chart's menu, with the price under the pointer, and is true. It starts nothing and leaves the
// selection as it is (Task D60).
func (c *Chart) chartMenuPress(pos f32.Point) bool {
	f := &c.last
	if !c.inPricePlot(pos) || !c.lastOK || c.drawIn.drag.on || c.drawIn.pressing {
		return false
	}
	price := f.ps.Price(float64(pos.Y) / f.ratio)
	label := scale.Conv{Fixed: true, Decimals: f.decimals}.PriceLabel(price)
	c.emit(DrawingEvent{Act: ChartMenu, At: image.Pt(int(pos.X), int(pos.Y)), Price: price, Label: label})
	return true
}

// axisMenuPress is a press of the secondary button on an axis: it asks for that axis's menu at pos.
func (c *Chart) axisMenuPress(axis event.Tag, pos f32.Point) {
	act := TimeAxisMenu
	if axis == &c.priceAxis {
		act = PriceAxisMenu
	}
	c.emit(DrawingEvent{Act: act, At: image.Pt(int(pos.X), int(pos.Y))})
}

// drawMenuPress is a press of the secondary button at pos, in the chart's local device pixels. On a drawing's
// body or handle it selects the drawing and asks for its menu (DrawMenu, with the pointer's place in At),
// starts no drag and sets no point, also while a tool is armed, and is true. Elsewhere it is false, and
// chartMenuPress has it.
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
