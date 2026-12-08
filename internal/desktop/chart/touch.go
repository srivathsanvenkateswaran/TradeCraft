package chart

import (
	"math"
	"slices"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// leastSpread is the smallest distance between two fingers that a zoom goes by, in dp. Two that meet in a
// point would zoom by nothing over nothing.
const leastSpread = 10

// finger is one that was put on a pane's plot and is still down.
type finger struct {
	id   pointer.ID
	pos  f32.Point // in the chart's local device pixels
	pane int       // numbered as frame.paneAt
}

// touch applies an event of a finger on a touch screen, which Gio reports one by one, each with its id.
// One finger drags as the mouse does. Two zoom and pan, so that what is under them stays there: each move
// zooms by how much further apart they are than before it, around their middle, and pans by how far the
// middle went. Further fingers wait until one of the two lifts. A finger has no crosshair. r is the device
// pixels per dp.
func (c *Chart) touch(e pointer.Event, r float64) {
	i := slices.IndexFunc(c.fingers, func(f finger) bool { return f.id == e.PointerID })
	ready := c.ready() && r > 0
	switch e.Kind {
	case pointer.Press:
		c.hovering = false // the mouse's crosshair, where there is a mouse too
		if i >= 0 || !c.inPlot(e.Position) {
			return
		}
		c.fingers = append(c.fingers, finger{e.PointerID, e.Position, c.last.paneAt(e.Position.Y)})
		c.pick.pressed = c.pick.on && ready && len(c.fingers) == 1
		c.pick.at = e.Position
	case pointer.Drag:
		if i < 0 {
			return
		}
		from, spread := c.grip(r)
		c.fingers[i].pos = e.Position
		to, now := c.grip(r)
		if !ready {
			return
		}
		c.dragPlot(c.fingers[0].pane, from, to, r)
		if now != spread {
			c.view.Zoom(float64(to.X)/r, 10*(now/spread-1)) // Zoom counts in tenths
		}
	case pointer.Release:
		if i < 0 {
			return
		}
		c.fingers = slices.Delete(c.fingers, i, i+1)
		c.releasePick(e.Position, r)
	}
}

// grip is what the fingers hold the chart by: the point that moves it, and how far apart they are in dp.
// For one finger that is where it is, and a distance that never changes.
func (c *Chart) grip(r float64) (at f32.Point, spread float64) {
	if len(c.fingers) == 1 {
		return c.fingers[0].pos, leastSpread
	}
	a, b := c.fingers[0].pos, c.fingers[1].pos
	d := b.Sub(a)
	return a.Add(b).Mul(0.5), max(leastSpread, math.Hypot(float64(d.X), float64(d.Y))/r)
}
