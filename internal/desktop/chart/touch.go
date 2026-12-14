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
	id    pointer.ID
	pos   f32.Point // in the chart's local device pixels
	start f32.Point // where it came down
	pane  int       // numbered as frame.paneAt
	draws bool      // it sets a drawing's point or drags a drawing, and doesn't pan
}

// pair is what the first two fingers started from. The zero value is before their first move.
type pair struct {
	x       float64 // their middle, in dp
	spread  float64 // how far apart they were, in dp
	spacing float64 // the bar spacing
}

// touch applies an event of a finger on a touch screen, which Gio reports one by one, each with its id.
// One finger drags as the mouse does. Two zoom by how much further apart they are than at the start, around
// the middle they started with, and don't pan, as on tradingview.com. When one lifts, the other goes on
// dragging from where it is. Further fingers wait until one of the two lifts. A finger has no crosshair. r
// is the device pixels per dp.
func (c *Chart) touch(e pointer.Event, r float64) {
	i := slices.IndexFunc(c.fingers, func(f finger) bool { return f.id == e.PointerID })
	ready := c.ready() && r > 0
	switch e.Kind {
	case pointer.Press:
		c.hovering, c.dragging = false, false // the mouse's crosshair and drag, where there is a mouse too
		c.setFinger(true)
		if i >= 0 || !c.inPlot(e.Position) {
			return
		}
		// A second finger while the first one sets a point, or holds a drawing it hasn't moved, makes a pinch
		// of the two: the first one's press on the drawings is undone.
		if len(c.fingers) == 1 && c.fingers[0].draws && c.dropFingerPress() {
			c.fingers[0].draws = false
		}
		// The first finger can be a press on the drawings, as the mouse's button.
		draws := len(c.fingers) == 0 && c.drawPress(e.Position, modsOf(e.Modifiers), true)
		c.fingers = append(c.fingers, finger{e.PointerID, e.Position, e.Position, c.last.paneAt(e.Position.Y), draws})
		if draws {
			return
		}
		if len(c.fingers) == 1 {
			c.holdPress(e.Position, true, e.PointerID) // a hold shows the bar's values (holdtip.go)
		} else {
			c.holdEnd() // a second finger: a pinch
		}
		c.pick.pressed = c.pick.on && ready && len(c.fingers) == 1
		c.pick.at = e.Position
	case pointer.Drag:
		if i < 0 {
			return
		}
		f := &c.fingers[i]
		if f.draws {
			f.pos = e.Position
			c.drawDrag(e.Position, modsOf(e.Modifiers))
			return
		}
		if c.fingers[0].draws {
			f.pos = e.Position // the first finger drags a drawing: the others wait, and keep their places
			return
		}
		if c.holdTip.finger && c.holdTip.id == e.PointerID && c.holdMove(e.Position) {
			f.pos = e.Position // the values tooltip follows the finger, and the chart doesn't pan
			return
		}
		from := f.pos
		if ready && len(c.fingers) > 1 && c.pair == (pair{}) {
			x, spread := c.grip(r)
			c.pair = pair{x, spread, c.view.Spacing}
		}
		f.pos = e.Position
		switch {
		case !ready:
			c.pair = pair{} // other bars are coming, with a view of their own
		case len(c.fingers) == 1:
			c.dragPlot(f.pane, from, f.pos, r)
		case i < 2:
			// From the start and not from the last move: Gio reports two fingers that move together as
			// one move after the other, and the second has to undo the first, also when that was cut
			// off at the largest or smallest spacing.
			_, spread := c.grip(r)
			spacing := c.pair.spacing * spread / c.pair.spread
			c.view.Zoom(c.pair.x, 10*(spacing/c.view.Spacing-1)) // Zoom counts in tenths
			c.moves++
		}
	case pointer.Release:
		if i < 0 {
			return
		}
		f := c.fingers[i]
		if f.draws {
			c.drawRelease(e.Position, modsOf(e.Modifiers))
		}
		// A tap on the plot that did nothing else leaves the crosshair where it was made, until the next
		// press (Task D70): a finger has no hover, so this is how it reads a price and a time.
		if !f.draws && len(c.fingers) == 1 && c.pair == (pair{}) && !c.holdTip.on && c.drawIn.tool == "" &&
			c.within(f.start, e.Position, touchDragSlop) && c.inPlot(e.Position) {
			defer func() { c.hover, c.hovering = e.Position, true }()
		}
		if c.holdTip.finger && c.holdTip.id == e.PointerID {
			c.holdEnd()
		}
		c.fingers = slices.Delete(c.fingers, i, i+1)
		if i < 2 {
			c.pair = pair{}
		}
		c.releasePick(e.Position, r)
	}
}

// otherFingerDown is a finger's press that lands where touch doesn't hear it, on an axis: a first finger
// that is still setting a point or holding a drawing makes a pinch of the two, as a second finger on the plot
// does, so its pending tap sets nothing.
func (c *Chart) otherFingerDown(e pointer.Event) {
	if e.Source != pointer.Touch || len(c.fingers) != 1 || !c.fingers[0].draws {
		return
	}
	if c.dropFingerPress() {
		c.fingers[0].draws = false
	}
}

// grip is the middle of the first two fingers and how far apart they are, in dp.
func (c *Chart) grip(r float64) (x, spread float64) {
	a, b := c.fingers[0].pos, c.fingers[1].pos
	d := b.Sub(a)
	return float64(a.X+b.X) / 2 / r, max(leastSpread, math.Hypot(float64(d.X), float64(d.Y))/r)
}
