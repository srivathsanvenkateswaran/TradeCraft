package drawings

import "math"

// Move is a drag of the drawing's body from `from` to `to`, on screen. Every point moves by the same whole
// number of bars, the drag's rounded; a point that sat between bars keeps its fraction. In price, a line's
// points move by the drag's distance on screen, so on a log scale they keep their distance on screen and the
// ratio of their prices. A position's entry moves by the drag on screen, and its stop's corner and target by
// the entry's change of price, so they keep their distances from it in price (measurements 25.1, a body drag
// on a log scale). A tool's Behaviour.Move replaces this. Without bars nothing moves.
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
	position := isPosition(d.Info.ID)
	var delta float64 // a position's change of price: its entry's
	if position && len(d.Points) > 0 {
		delta = sp.Price(sp.Y(d.Points[0].Price)+dy) - d.Points[0].Price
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
		price := sp.Price(sp.Y(p.Price) + dy)
		if position {
			price = p.Price + delta
		}
		moved[k] = Point{t, price}
	}
	var target *float64
	if position && d.Raw.Target != nil {
		if target = new(*d.Raw.Target + delta); !finite(*target) {
			return
		}
	}
	if d.SetPoints(moved) && target != nil { // SetPoints refuses a price the scale can't give
		d.Raw.Target = target
	}
}

// isPosition is whether the tool is Long or Short position.
func isPosition(id string) bool { return id == "long" || id == "short" }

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
