package drawings

import "math"

// Move is a drag of the drawing's body from `from` to `to`, on screen. Every point moves by the same whole
// number of bars, the drag's rounded; a point that sat between bars keeps its fraction. In price, a line's
// points move by the drag's distance on screen, so on a log scale they keep their distance on screen and the
// ratio of their prices. A tool's Behaviour.Move replaces this: a position's (tool_positions.go) moves its
// levels by the entry's change of price. Without bars nothing moves.
func Move(d *Drawing, sp Space, from, to Pt) {
	axis := sp.Axis()
	i0, ok0 := axis.Position(sp.Time(from.X))
	i1, ok1 := axis.Position(sp.Time(to.X))
	if !ok0 || !ok1 || d.Info == nil {
		return
	}
	bars, dy := math.Round(i1-i0), to.Y-from.Y
	if b := behaviourOf(d.Info.ID); b != nil && b.Move != nil {
		b.Move(d, sp, bars, dy)
		return
	}
	moved := make([]Point, len(d.Points))
	for k, p := range d.Points {
		i, ok := axis.Position(p.Time) // a point between bars, saved on another timeframe, keeps its fraction
		if !ok {
			return
		}
		t, ok := axis.Time(i + bars)
		if !ok {
			return
		}
		moved[k] = Point{t, sp.Price(sp.Y(p.Price) + dy)}
	}
	d.SetPoints(moved) // SetPoints refuses a price the scale can't give
}

// DragHandle is a drag of handle h to the pointer at `at`. The point there is a click's: on a bar, moved by
// the magnet, and for a Lines tool's two points held by Shift to an angle from the other point. A tool's
// Behaviour.Drag takes it from there; without one the handle is point h, and a handle past the points does
// nothing.
func DragHandle(d *Drawing, sp Space, h int, at Pt, m Magnet, mods Mods) {
	if d.Info == nil {
		return
	}
	var to Point
	var ok bool
	if mods.Shift && len(d.Points) == 2 && (h == 0 || h == 1) && d.Info.Clicks == 2 && constrained(d.Info.ID) {
		to, ok = shifted(sp, d.Points[1-h], at, m, mods)
	} else {
		to, ok = Snap(sp, at, m, mods)
	}
	if !ok {
		return
	}
	if b := behaviourOf(d.Info.ID); b != nil && b.Drag != nil {
		b.Drag(d, sp, h, to, at, mods)
		return
	}
	if h < 0 || h >= len(d.Points) {
		return
	}
	points := append([]Point(nil), d.Points...)
	points[h] = to
	d.SetPoints(points)
}
