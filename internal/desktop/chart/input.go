package chart

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/chart/scale"
)

// handleInput registers the chart's pointer area and applies this frame's pointer events.
// Gio reports positions in the chart's local device pixels; the view works in dp.
//
// The mapping is the browser's (Lightweight Charts' defaults): drag pans, vertical scroll
// (a mouse wheel, or two fingers up and down on a trackpad) zooms at the pointer, horizontal
// scroll (two fingers sideways, or Shift with a wheel) pans, and a trackpad pinch zooms the
// way Chrome's ctrl+wheel pinch events do. The crosshair stays on while dragging.
func (c *Chart) handleInput(gtx layout.Context) {
	c.handleKeys(gtx)
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, c)
	pointer.CursorCrosshair.Add(gtx.Ops)
	area.Pop()
	r := float64(gtx.Metric.PxPerDp)
	ready := c.ready() && r > 0
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  c,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			c.hover, c.hovering = e.Position, true
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				c.dragging, c.dragX = true, e.Position.X
			}
		case pointer.Drag:
			if c.dragging && ready {
				c.view.Pan(float64(e.Position.X-c.dragX) / r)
			}
			c.dragX = e.Position.X
			c.hover, c.hovering = e.Position, true
		case pointer.Release:
			c.dragging = false
			c.hover = e.Position
		case pointer.Cancel, pointer.Leave:
			// Cancel carries no position: the pointer was taken away, which is a leave.
			c.dragging, c.hovering = false, false
		case pointer.Move, pointer.Enter:
			c.hover, c.hovering = e.Position, true
		case pointer.Scroll:
			c.hover, c.hovering = e.Position, true
			if !ready {
				continue
			}
			dx, dy := scrollToCSS(float64(e.Scroll.X), r), scrollToCSS(float64(e.Scroll.Y), r)
			if e.Modifiers.Contain(key.ModShift) && dx == 0 {
				dx, dy = dy, 0
			}
			if dy != 0 {
				c.view.Zoom(float64(e.Position.X)/r, scale.WheelScale(dy))
			}
			if dx != 0 {
				c.view.Pan(scale.WheelPan(dx))
			}
		}
	}
}

// handleKeys applies the shortcuts of TradingView's price scale menu: ⌥L and ⌥P switch the log and
// percent scales on and off, ⌥I turns the scale upside down.
//
// On macOS ⌥ with a letter types another character (¬, π, and ⌥I starts an accent), but Gio names
// the key by what it types without ⌥, so the names are the plain letters.
//
// The filters need no focus, so they also match while a text field has it.
func (c *Chart) handleKeys(gtx layout.Context) {
	toggle := func(m scale.Mode) {
		if c.mode == m {
			m = scale.Normal
		}
		c.SetMode(m)
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "L", Required: key.ModAlt},
			key.Filter{Name: "P", Required: key.ModAlt},
			key.Filter{Name: "I", Required: key.ModAlt},
		)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case "L":
			toggle(scale.Log)
		case "P":
			toggle(scale.Percent)
		case "I":
			c.SetInverted(!c.inverted)
		}
	}
}
