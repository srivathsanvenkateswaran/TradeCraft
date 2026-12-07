package kit

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// Limits are the sizes a panel may have, in dp.
type Limits struct {
	Min      int // the panel is never smaller
	KeepRest int // what the panel leaves of the room for the rest, where that leaves it its Min
	Fallback int // its size before the user has dragged it
}

// ClampSize is size within l, for a panel in a room of available dp: at least Min, and no more than
// leaves KeepRest. In a room too small for both it is Min. It is clampSize of today's browser version
// (web/js/resize.js), in whole dp.
func ClampSize(size, available int, l Limits) int {
	return min(max(l.Min, available-l.KeepRest), max(l.Min, size))
}

// Resizer is the strip on a panel's edge that sets the panel's size. Dragging it away from the panel
// makes the panel larger. The strip draws nothing, as tradingview.com's doesn't, under the pointer or
// while it is dragged: the pointer's cursor says that it is there.
//
// The caller keeps it between frames, calls Update before it places the panel, and Add where the strip is
// then. Layout is both in one call, with the strip a frame behind the panel.
//
// The strip must be where the panel's size says: it moves with the panel, and a drag is measured from
// where the strip was in the last frame.
type Resizer struct {
	Vertical bool // the strip is on the panel's top edge (a bottom panel); false: on its left edge (a side panel)
	Limits   Limits

	dragging bool
	grab     float32 // where in the strip the press was, along the drag, in device pixels
	wanted   int
	moved    bool // the drag has asked for another size than the panel had
	// place is the size of the panel that the last Layout put the strip on the edge of, if placed.
	place  int
	placed bool
}

// Update reads the strip's events for a panel that was size dp in the last frame, in a room of available
// dp. newSize is the size the drag asks for, within the limits, and size when nothing is dragged; changed
// is whether that is another size. released is true once, when the drag ends, whether or not it changed
// anything: that is when to save the size.
func (r *Resizer) Update(gtx layout.Context, size, available int) (newSize int, changed, released bool) {
	moved, released := r.read(gtx, size)
	newSize = size
	if moved {
		newSize = ClampSize(r.wanted, available, r.Limits)
	}
	return newSize, newSize != size, released
}

// read reads the strip's events, which are measured from where the strip was in the last frame: on the
// edge of a panel of size dp. moved is whether the pointer dragged the strip, to where wanted says.
func (r *Resizer) read(gtx layout.Context, size int) (moved, released bool) {
	if !gtx.Enabled() {
		// Under a dialog the strip gets no events, also not the release of a drag that was under way.
		released = r.dragging
		r.dragging = false
		return false, released
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: r, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		at := e.Position.X
		if r.Vertical {
			at = e.Position.Y
		}
		switch e.Kind {
		case pointer.Press:
			if e.Source == pointer.Mouse && e.Buttons != pointer.ButtonPrimary {
				break
			}
			// The press that starts a drag takes the keyboard from a text field, as one on a button.
			gtx.Execute(key.FocusCmd{})
			r.dragging, r.grab, r.wanted, r.moved = true, at, size, false
		case pointer.Drag:
			if !r.dragging {
				break
			}
			// The strip keeps the place under the pointer that it was pressed at. Every event since the
			// last frame is measured from where the strip was in that frame, so they don't add up.
			r.wanted = size + int(math.Round(float64((r.grab-at)/gtx.Metric.PxPerDp)))
			moved = true
			if r.wanted != size {
				r.moved = true
			}
		case pointer.Release, pointer.Cancel:
			if r.dragging {
				r.dragging, released = false, true
			}
		}
	}
	return moved, released
}

// Dragging is whether the strip is held.
func (r *Resizer) Dragging() bool { return r.dragging }

// Wanted is the size the pointer asked for when it last moved in a drag, before the limits: less than
// Limits.Min when the strip is dragged into the panel, which a caller may read as closing it. It holds
// after the release, until the next press.
func (r *Resizer) Wanted() int { return r.wanted }

// Moved is whether the drag that is under way, or the last one, asked for another size than the panel had:
// a press and a release with nothing between them didn't. It holds after the release, until the next
// press, so a caller can tell at the release whether there is something to save.
func (r *Resizer) Moved() bool { return r.moved }

// Add puts the strip at the origin, as large as the constraints' Max.
func (r *Resizer) Add(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	if !gtx.Enabled() {
		// No handler, for the reason a button has none under a dialog (Button.reach).
		return layout.Dimensions{Size: size}
	}
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, r)
	// tradingview.com's strips have ew-resize and ns-resize.
	if r.Vertical {
		pointer.CursorNorthSouthResize.Add(gtx.Ops)
	} else {
		pointer.CursorEastWestResize.Add(gtx.Ops)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// Layout is Update and then Add, for a caller that has placed the panel before it knows the new size: the
// strip is at the origin for a panel of size dp, and the caller draws the panel with newSize from the
// next frame on. The theme isn't used: the strip has no picture.
func (r *Resizer) Layout(gtx layout.Context, _ *Theme, size, available int) (newSize int, changed, released bool) {
	// The events are measured from where the last Layout put the strip, which is a frame behind the size
	// it returned.
	at := size
	if r.placed {
		at = r.place
	}
	moved, released := r.read(gtx, at)
	newSize = size
	if moved {
		newSize = ClampSize(r.wanted, available, r.Limits)
	}
	r.place, r.placed = size, true
	r.Add(gtx)
	return newSize, newSize != size, released
}
