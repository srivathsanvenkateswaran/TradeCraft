package chart

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart/scale"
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

// menuPress is a press that asks for a menu at pos: a drawing's, or else the chart's. On the plus button and a
// navigation button it is the chart's, as on the plot under them (P), and a drawing under them isn't hit; on the
// line between panes it is none (P). It is whether a menu was asked for.
func (c *Chart) menuPress(pos f32.Point) bool {
	if _, sep := c.sepAt(pos); sep {
		return false
	}
	if c.onControl(pos) {
		return c.chartMenuPress(pos)
	}
	return c.drawMenuPress(pos) || c.chartMenuPress(pos)
}

// chartMenuPress is a press of the secondary button at pos that no drawing took: on a pane's plot it asks for the
// chart's menu, with the price under the pointer or, in an indicator's pane, its value there (Pane k+1; P), and is
// true. It starts nothing and leaves the selection as it is (Task D60).
func (c *Chart) chartMenuPress(pos f32.Point) bool {
	f := &c.last
	k := c.drawPaneAt(pos)
	if k == paneNone || !c.lastOK || c.drawIn.drag.on || c.drawIn.pressing {
		return false
	}
	at := image.Pt(int(pos.X), int(pos.Y))
	if k >= 0 {
		p := &f.panes[k]
		if p.empty {
			return false
		}
		v := p.ps.Price((float64(pos.Y) - float64(p.rect.Min.Y)) / f.ratio)
		c.emit(DrawingEvent{Act: ChartMenu, At: at, Price: v, Label: p.label(v), Pane: k + 1})
		return true
	}
	price := f.ps.Price(float64(pos.Y) / f.ratio)
	label := scale.Conv{Fixed: true, Decimals: f.decimals}.PriceLabel(price)
	c.emit(DrawingEvent{Act: ChartMenu, At: at, Price: price, Label: label})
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
// body or handle it drops a drawing half placed, selects the drawing and asks for its menu (DrawMenu, with
// the pointer's place in At), starts no drag and sets no point, also while a tool is armed, and is true.
// Elsewhere it is false, and chartMenuPress has it.
func (c *Chart) drawMenuPress(pos f32.Point) bool {
	i, _, ok := c.hitAt(pos)
	if !ok || c.drawIn.drag.on || c.drawIn.pressing {
		return false
	}
	id := c.draw.shown[i].ID()
	c.dropPlacing() // a drawing half placed goes first; the tool stays armed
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
	p := c.drawIn.placing
	if c.ToolStyle == nil || p == c.styledFor && !c.styled {
		return d
	}
	raw := c.ToolStyle(d.Raw)
	if p != c.styledFor {
		// The tool's style doesn't change during a placement: one that gives back the drawing as it was
		// has none, and isn't asked again until the next placement.
		c.styledFor, c.styled = p, raw.Color != d.Raw.Color || raw.Style != d.Raw.Style
		if !c.styled {
			return d
		}
	}
	if styled, ok := drawings.Decode(raw); ok {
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

// menuHoldDelay is how long a finger is held still on a drawing to open its menu: about TradingView's first press
// and hold for its values tooltip (30.8's 697 ms; later holds take 404 ms, 30.12), as a long press on a drawing
// wasn't measured (P).
const menuHoldDelay = 700 * time.Millisecond

// menuHold is the one finger that is down, while it may yet become a long press.
type menuHold struct {
	on    bool
	id    pointer.ID
	at    f32.Point // where it came down, in the chart's local device pixels
	since time.Time
	done  bool // it moved, or asked for the menu already
}

// holdForMenu is a finger held still on a drawing: after menuHoldDelay it selects the drawing and asks for
// its menu, as a right click does, and the finger then neither drags the drawing nor pans. It runs after
// each frame's events.
func (c *Chart) holdForMenu(gtx layout.Context) {
	h := &c.menuHold
	if len(c.fingers) != 1 || c.drawIn.tool != "" {
		*h = menuHold{}
		return
	}
	f := &c.fingers[0]
	if !h.on || h.id != f.id {
		*h = menuHold{on: true, id: f.id, at: f.pos, since: gtx.Now}
	}
	if h.done {
		return
	}
	if !c.within(h.at, f.pos, touchDragSlop) {
		h.done = true
		return
	}
	if gtx.Now.Sub(h.since) < menuHoldDelay {
		c.askFrame(gtx, h.since.Add(menuHoldDelay))
		return
	}
	h.done = true
	i, _, ok := c.hitAt(h.at)
	if !ok {
		return
	}
	if c.drawIn.drag.on {
		c.cancelDrag()
	}
	f.draws = true // the rest of its moves go nowhere
	c.holdEnd()    // the menu answers the hold, and the values tooltip doesn't (holdtip.go)
	id := c.draw.shown[i].ID()
	c.selectDrawing(id, true)
	c.emit(DrawingEvent{Act: DrawMenu, ID: id, At: image.Pt(int(h.at.X), int(h.at.Y))})
}
