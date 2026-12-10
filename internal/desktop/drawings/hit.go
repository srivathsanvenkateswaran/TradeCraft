package drawings

import "math"

// Hit is whether a press at `at` takes the drawing whose scene s is: a body line within half its width and
// reach of it (BodyReach, 30.2), or a point inside a body fill or inside a body label's Rect. A fill and a
// label have no reach around them. Past a line's ends the distance is to the end, so beyond a handle's reach
// nothing is hit there. It allocates nothing.
func Hit(s *Scene, at Pt, reach float64) bool { return hit(s, at, reach, false) }

// HitCentre is Hit for a finger: a body line is hit within tol of its middle, however wide it is
// (TouchTolerance), where Hit's reach is added to half its width.
func HitCentre(s *Scene, at Pt, tol float64) bool { return hit(s, at, tol, true) }

func hit(s *Scene, at Pt, reach float64, centre bool) bool {
	for i := range s.Lines {
		l := &s.Lines[i]
		r := reach
		if !centre {
			r += l.Width / 2
		}
		if l.Body && segmentDistance(l.A, l.B, at) <= r {
			return true
		}
	}
	for i := range s.Fills {
		f := &s.Fills[i]
		if f.Body && contains(f.P, at) {
			return true
		}
	}
	for i := range s.Labels {
		l := &s.Labels[i]
		if l.Body && l.Rect != ([4]Pt{}) && contains(l.Rect[:], at) {
			return true
		}
	}
	return false
}

// HitText is whether `at` is inside an Editable label of s: the drawing's text, or what stands in its place.
func HitText(s *Scene, at Pt) bool {
	for i := range s.Labels {
		if l := &s.Labels[i]; l.Editable && l.Rect != ([4]Pt{}) && contains(l.Rect[:], at) {
			return true
		}
	}
	return false
}

// HitHint is whether `at` is inside a Hint label of s: the "Add text" that opens the text box.
func HitHint(s *Scene, at Pt) bool {
	for i := range s.Labels {
		if l := &s.Labels[i]; l.Hint && l.Rect != ([4]Pt{}) && contains(l.Rect[:], at) {
			return true
		}
	}
	return false
}

// segmentDistance is the distance from p to the segment a–b, which is the distance to a when a is b.
func segmentDistance(a, b, p Pt) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.0
	if l2 := dx*dx + dy*dy; l2 > 0 {
		t = math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/l2))
	}
	return math.Hypot(p.X-(a.X+t*dx), p.Y-(a.Y+t*dy))
}

// contains is whether the convex polygon p, either way round, has `at` inside it or on its edge. A polygon
// of no area has nothing inside.
func contains(p []Pt, at Pt) bool {
	if len(p) < 3 {
		return false
	}
	var left, right, twice float64
	for i, a := range p {
		b := p[(i+1)%len(p)]
		c := (b.X-a.X)*(at.Y-a.Y) - (b.Y-a.Y)*(at.X-a.X)
		left, right = math.Max(left, c), math.Min(right, c)
		twice += a.X*b.Y - b.X*a.Y
	}
	return twice != 0 && (left <= 0 || right >= 0)
}

// HitHandle is the index of the handle nearest to `at` within tol, or -1. Of two as near, the first. A handle
// that is Off isn't hit.
func HitHandle(hs []Handle, at Pt, tol float64) int {
	best, bestD := -1, tol
	for i := range hs {
		if hs[i].Off {
			continue
		}
		if d := math.Hypot(hs[i].At.X-at.X, hs[i].At.Y-at.Y); d < bestD || d == bestD && best < 0 {
			best, bestD = i, d
		}
	}
	return best
}

// Empty is whether s has nothing in the pane: what Bounds is false for, without working the rectangle out.
// The chart asks it for every scene of every build.
func (s *Scene) Empty() bool {
	if len(s.Lines) > 0 || len(s.Dots) > 0 {
		return false
	}
	for i := range s.Fills {
		if len(s.Fills[i].P) > 0 {
			return false
		}
	}
	for i := range s.Labels {
		if !s.Labels[i].Hint {
			return false
		}
	}
	return true
}

// Bounds is the rectangle that holds everything of s in the pane, for leaving out a drawing that is off
// screen: its lines, fills and dots, and its labels' Rects, or their points before the chart has placed them,
// but for a Hint's.
// Marks are on the axes and don't count. It is false for a scene with nothing in the pane.
func Bounds(s *Scene) (lo, hi Pt, ok bool) {
	lo, hi = Pt{math.Inf(1), math.Inf(1)}, Pt{math.Inf(-1), math.Inf(-1)}
	add := func(p Pt, r float64) {
		lo.X, lo.Y = math.Min(lo.X, p.X-r), math.Min(lo.Y, p.Y-r)
		hi.X, hi.Y = math.Max(hi.X, p.X+r), math.Max(hi.Y, p.Y+r)
		ok = true
	}
	for _, l := range s.Lines {
		add(l.A, 0)
		add(l.B, 0)
	}
	for _, f := range s.Fills {
		for _, p := range f.P {
			add(p, 0)
		}
	}
	for _, d := range s.Dots {
		add(d.At, d.R)
	}
	for _, l := range s.Labels {
		if l.Hint {
			continue // there only while the pointer is on the drawing: what hangs from it doesn't follow it
		}
		if l.Rect == ([4]Pt{}) {
			add(l.At, 0)
			continue
		}
		for _, p := range l.Rect {
			add(p, 0)
		}
	}
	if !ok {
		return Pt{}, Pt{}, false
	}
	return lo, hi, true
}
