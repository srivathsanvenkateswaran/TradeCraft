package drawings

import "math"

// Gio rasterises a path into a texture as large as its bounds, so every line and fill of a scene is cut to
// the pane here, before the chart makes a path of it: a ray is never a segment 100,000 dp long. Nothing that
// isn't a finite number gets through.

// Bleed is how far past the pane's edges a line is kept, in dp: half the widest line of the width menu
// (4 dp), so that a line whose middle is just outside the pane still shows the half of its stroke that is
// inside. The chart's clip to the pane cuts the rest. A fill has no stroke and is cut at the edges.
const Bleed = 2.0

// ClipSegment is the part of the segment a–b inside the pane, from 0,0 to size, grown by Bleed on every
// side, edges included. It is false when no part is, or when a number isn't finite. A segment of no length
// inside is that point.
func ClipSegment(a, b Pt, size Pt) (Pt, Pt, bool) {
	return clipLine(a, b, size, 0, 1)
}

// Extend is the line through a and b inside the pane grown by Bleed: from a back past it to the edge when
// back is set, and from b on to the edge when forth is. It is false when a and b are the same point, when no part is
// inside, or when a number isn't finite.
func Extend(a, b Pt, size Pt, back, forth bool) (Pt, Pt, bool) {
	if a == b {
		return Pt{}, Pt{}, false
	}
	t0, t1 := 0.0, 1.0
	if back {
		t0 = math.Inf(-1)
	}
	if forth {
		t1 = math.Inf(1)
	}
	return clipLine(a, b, size, t0, t1)
}

// clipLine is Liang–Barsky: the points a + t (b − a) with t from t0 to t1 that are inside the pane grown by
// Bleed.
func clipLine(a, b Pt, size Pt, t0, t1 float64) (Pt, Pt, bool) {
	if !finitePt(a) || !finitePt(b) || !(size.X > 0) || !(size.Y > 0) || !finitePt(size) {
		return Pt{}, Pt{}, false
	}
	d, end := Pt{b.X - a.X, b.Y - a.Y}, 1.0
	if !finitePt(d) {
		// Points near the largest float64: go by half the difference, twice as far.
		d, end = Pt{b.X/2 - a.X/2, b.Y/2 - a.Y/2}, 2
		t0, t1 = t0*2, t1*2
	}
	for _, e := range [4][2]float64{{-d.X, a.X + Bleed}, {d.X, size.X + Bleed - a.X}, {-d.Y, a.Y + Bleed}, {d.Y, size.Y + Bleed - a.Y}} {
		p, q := e[0], e[1]
		if p == 0 {
			if q < 0 {
				return Pt{}, Pt{}, false // parallel to this edge and outside it
			}
			continue
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return Pt{}, Pt{}, false
			}
			t0 = math.Max(t0, r)
		} else {
			if r < t0 {
				return Pt{}, Pt{}, false
			}
			t1 = math.Min(t1, r)
		}
	}
	if math.IsInf(t0, 0) || math.IsInf(t1, 0) {
		return Pt{}, Pt{}, false // a point extended: no direction to go
	}
	at := func(t float64) Pt {
		switch t {
		case 0:
			return a
		case end:
			return b
		}
		return Pt{clamp(a.X+t*d.X, size.X), clamp(a.Y+t*d.Y, size.Y)}
	}
	return at(t0), at(t1), true
}

// clamp keeps v, a coordinate that rounding may have put a hair outside, inside −Bleed to hi + Bleed.
func clamp(v, hi float64) float64 { return math.Max(-Bleed, math.Min(hi+Bleed, v)) }

func finitePt(p Pt) bool { return finite(p.X) && finite(p.Y) }

// ClipPoly is the part of the convex polygon p inside the pane, appended to dst[:0], which mustn't share
// memory with p. It is empty when no part with an area is inside, or when a number isn't finite.
func ClipPoly(dst, p []Pt, size Pt) []Pt {
	dst = dst[:0]
	if len(p) < 3 || !(size.X > 0) || !(size.Y > 0) || !finitePt(size) {
		return dst
	}
	all := true
	for _, q := range p {
		if !finitePt(q) {
			return dst
		}
		all = all && q.X >= 0 && q.X <= size.X && q.Y >= 0 && q.Y <= size.Y
	}
	if all {
		dst = append(dst, p...)
	} else {
		// Sutherland–Hodgman against the four edges, through a second buffer: p → tmp → dst → tmp → dst.
		var buf [16]Pt
		tmp := buf[:0]
		tmp = clipEdge(tmp, p, 0, 0, false)
		dst = clipEdge(dst, tmp, 0, size.X, true)
		tmp = clipEdge(tmp[:0], dst, 1, 0, false)
		dst = clipEdge(dst[:0], tmp, 1, size.Y, true)
	}
	if len(dst) < 3 || area(dst) == 0 {
		return dst[:0]
	}
	return dst
}

// clipEdge appends to dst the polygon in cut by one edge of the pane: x (axis 0) or y (axis 1) at least at
// (upper false) or at most at (upper true).
func clipEdge(dst, in []Pt, axis int, at float64, upper bool) []Pt {
	coord := func(p Pt) float64 {
		if axis == 0 {
			return p.X
		}
		return p.Y
	}
	inside := func(p Pt) bool {
		if upper {
			return coord(p) <= at
		}
		return coord(p) >= at
	}
	cross := func(p, q Pt) Pt {
		t := (at - coord(p)) / (coord(q) - coord(p))
		if axis == 0 {
			return Pt{at, p.Y + t*(q.Y-p.Y)}
		}
		return Pt{p.X + t*(q.X-p.X), at}
	}
	for i, cur := range in {
		prev := in[(i+len(in)-1)%len(in)]
		switch cin, pin := inside(cur), inside(prev); {
		case cin && pin:
			dst = append(dst, cur)
		case cin:
			dst = append(dst, cross(prev, cur), cur)
		case pin:
			dst = append(dst, cross(prev, cur))
		}
	}
	return dst
}

// area is twice the signed area of polygon p.
func area(p []Pt) float64 {
	var s float64
	for i, a := range p {
		b := p[(i+1)%len(p)]
		s += a.X*b.Y - b.X*a.Y
	}
	return s
}
