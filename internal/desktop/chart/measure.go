package chart

import (
	"gioui.org/f32"

	"tradecraft/internal/desktop/drawings"
)

// The transient tools, Measure (measurements 24.6) and Zoom in (24.7, zoombox.go): two presses on the price
// pane make a box that follows the pointer after the first. Measure's box stays after the second press,
// until the next press anywhere on the chart; Zoom in's zooms to it and goes. Neither is a drawing: it isn't
// selected or hit, has no handles, isn't in DrawingEvents but for ToolDone and DrawZoomed, and is never
// written. Their points are on bars' middles with y where the pointer is, without the magnet.

const (
	measureTool = "tool:measure"
	zoomInTool  = "tool:zoomin"
)

// transient is a transient tool's box.
type transient struct {
	tool string // measureTool or zoomInTool while there is a box, "" for none
	set  int    // 1: from a, following the pointer; 2: frozen (Measure only)
	a, b drawings.Point
}

// Measuring is whether Measure is armed, its box growing or still to start: the ruler button's Active state.
// After the second press it is false, the box fixed and the Cross cursor active again (24.6).
func (c *Chart) Measuring() bool { return c.drawIn.tool == measureTool }

// MeasureShown is whether a measure's box is on the chart, growing or fixed.
func (c *Chart) MeasureShown() bool {
	tr := &c.drawIn.trans
	return tr.tool == measureTool && tr.set > 0
}

// transientPress is the part of a press at pos that the transient tools take, which drawPress asks first.
// A frozen measure goes at any press, which then does what it does otherwise. With no tool armed, ⇧ and a
// press on the price pane off any drawing start a measure with that press as its first corner. With Measure
// or Zoom in armed, the press sets a corner. done is whether the press was the transient tools', and then
// took is whether the chart doesn't pan.
func (c *Chart) transientPress(pos f32.Point, mods drawings.Mods) (took, done bool) {
	in := &c.drawIn
	if in.trans.set == 2 {
		c.dropTransient(true)
	}
	if in.tool == "" && mods.Shift && c.inPricePlot(pos) {
		// A press on a drawing is the drawing's, so that a handle can be dragged with ⇧ (P: not tried).
		if _, _, hit := c.hitAt(pos); !hit {
			in.tool = measureTool
		}
	}
	tool := in.tool
	if tool != measureTool && tool != zoomInTool {
		return false, false
	}
	if !c.inPricePlot(pos) { // both start in the price pane only (overview, decision 17, P)
		return false, true
	}
	sp, ok := c.space(&c.last)
	if !ok {
		return true, true // nothing to measure on: the tool stays armed
	}
	p, ok := drawings.Snap(sp, c.dp(pos), drawings.Magnet{}, drawings.Mods{})
	if !ok {
		return true, true
	}
	in.pressing = true // the drag moves the box; the release is the chart's
	tr := &in.trans
	if tr.tool != tool || tr.set == 0 {
		*tr = transient{tool: tool, set: 1, a: p, b: p}
		c.showTransient()
		return true, true
	}
	tr.b = p
	if tool == zoomInTool {
		c.zoomToBox(sp, tr.a, tr.b)
		c.dropTransient(true)
	} else {
		tr.set = 2
		c.showTransient()
	}
	in.tool = ""
	c.emit(DrawingEvent{Act: ToolDone})
	return true, true
}

// transientMove moves a growing box's second corner to the pointer at pos, kept on the price pane. It is
// false when there is no growing box.
func (c *Chart) transientMove(pos f32.Point) bool {
	tr := &c.drawIn.trans
	if tr.set != 1 {
		return false
	}
	sp, ok := c.space(&c.last)
	if !ok {
		return true
	}
	if p, ok := drawings.Snap(sp, c.dp(c.inPlotPos(pos)), drawings.Magnet{}, drawings.Mods{}); ok && p != tr.b {
		tr.b = p
		c.showTransient()
	}
	return true
}

// dropTransient removes a growing box, and a frozen one too with all.
func (c *Chart) dropTransient(all bool) {
	tr := &c.drawIn.trans
	if tr.set == 0 || tr.set == 2 && !all {
		return
	}
	*tr = transient{}
	c.draw.trans, c.draw.transOn = drawings.Drawing{}, false
	c.draw.seq++
}

// showTransient has the layer draw the box as its tool builds it, over the drawings.
func (c *Chart) showTransient() {
	tr := &c.drawIn.trans
	info, ok := drawings.InfoOf(tr.tool)
	if !ok {
		return
	}
	c.draw.trans = drawings.Drawing{Info: info, Points: []drawings.Point{tr.a, tr.b}}
	c.draw.transOn = true
	c.draw.seq++
}
