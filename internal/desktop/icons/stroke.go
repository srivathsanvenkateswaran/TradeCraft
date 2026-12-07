package icons

import (
	"math"

	"gioui.org/f32"
	"gioui.org/op/clip"
)

const (
	flatness  = 0.1  // how far, in pixels, the straight pieces of a curve may be from it
	roundness = 0.05 // the same for the pieces of a round join or cap
)

// flatten appends the cubic from the last point of line to to, as straight pieces.
func flatten(line []f32.Point, c1, c2, to f32.Point) []f32.Point {
	from := line[len(line)-1]
	// How far the curve's speed changes along it bounds how far it is from its chords (Wang's formula).
	bend := max(
		math.Hypot(float64(from.X-2*c1.X+c2.X), float64(from.Y-2*c1.Y+c2.Y)),
		math.Hypot(float64(c1.X-2*c2.X+to.X), float64(c1.Y-2*c2.Y+to.Y)),
	)
	n := min(64, max(1, int(math.Ceil(math.Sqrt(0.75*bend/flatness)))))
	for i := 1; i < n; i++ {
		t := float32(i) / float32(n)
		u := 1 - t
		a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		line = appendPoint(line, f32.Pt(a*from.X+b*c1.X+c*c2.X+d*to.X, a*from.Y+b*c1.Y+c*c2.Y+d*to.Y))
	}
	return appendPoint(line, to)
}

// appendPoint appends p unless the line is already there.
func appendPoint(line []f32.Point, p f32.Point) []f32.Point {
	if n := len(line); n > 0 && line[n-1] == p {
		return line
	}
	return append(line, p)
}

// outline is what the pieces of a stroke are drawn into: a clip.Path, or, in the tests, a record of them.
// It is no interface, which would move Draw's path to the heap.
type outline struct {
	path   *clip.Path
	record *[][]f32.Point
}

func (o outline) MoveTo(to f32.Point) {
	if o.record != nil {
		*o.record = append(*o.record, []f32.Point{to})
		return
	}
	o.path.MoveTo(to)
}

func (o outline) LineTo(to f32.Point) {
	if o.record != nil {
		last := len(*o.record) - 1
		(*o.record)[last] = append((*o.record)[last], to)
		return
	}
	o.path.LineTo(to)
}

func (o outline) Close() {
	if o.record == nil {
		o.path.Close()
	}
}

// strokeLine adds to p the outline of the line along pts, width wide, with round joins and round
// caps, or without ends if it is closed.
//
// clip.Stroke would do the same in one call. But to rasterise a contour Gio adds up what each side
// covers of every pixel between it and the contour's lowest point, in 16-bit floats, and for the one
// or two long contours that clip.Stroke makes of a line that isn't quite 0 at the end: the icon gets
// faint streaks of its colour below its lines, up to 13 of 255 on the dark panel at 2×. So the
// outline is in small contours, as the chart's lines are (chart.strokePieces): one for each straight
// piece with the join to the piece before it, and one for each cap.
//
// On the inner side of a bend two pieces overlap, and so do lines that cross. That depends on how
// Gio v0.10.3 fills: the pieces all go round the same way, the stencil adds up what they cover and
// the shader clamps the sum to 1. TestCrossingLinesAreSolid fails if another version fills differently.
func strokeLine(p outline, pts []f32.Point, closed bool, width float32) {
	n := len(pts)
	if closed && n > 1 && pts[n-1] == pts[0] {
		n--
	}
	if n < 2 {
		return
	}
	half := float64(width) / 2
	step := 2 * math.Acos(max(0, 1-roundness/half))
	at := func(c f32.Point, x, y float64) f32.Point { return f32.Pt(c.X+float32(x), c.Y+float32(y)) }
	// arc adds the points on the circle around c from the one at (x, y) from it, exclusive, to the one
	// angle further round, inclusive.
	arc := func(c f32.Point, x, y, angle float64) {
		m := max(1, math.Ceil(math.Abs(angle)/step))
		sin, cos := math.Sincos(angle / m)
		for range int(m) {
			x, y = x*cos-y*sin, x*sin+y*cos
			p.LineTo(at(c, x, y))
		}
	}
	// normal is half the width at a right angle to the piece from a to b. Turned a quarter the way
	// that arc counts, it points along the piece.
	normal := func(a, b f32.Point) (x, y float64) {
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		k := half / math.Hypot(dx, dy)
		return dy * k, -dx * k
	}

	pieces := n - 1
	var mx, my float64 // the normal of the piece before
	joined := false    // whether there is a piece before
	if closed {
		pieces = n
		mx, my = normal(pts[n-1], pts[0])
		joined = true
	}
	for i := range pieces {
		a, b := pts[i], pts[(i+1)%n]
		nx, ny := normal(a, b)
		// Which way the line turns at a: to the side the normals are on if above 0. The join is on the
		// other side, a slice of the circle around a between the two pieces' corners.
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		turn := mx*dx + my*dy
		// The line goes back the way it came, as nearly as its numbers can say. There is no side for a
		// join to be on: this piece starts with a cap, which is the round end of the piece before too.
		back := joined && math.Abs(turn) < 1e-6*half*math.Hypot(dx, dy) && mx*nx+my*ny < 0
		switch {
		case !joined || back:
			// A cap: half a circle around a, away from b.
			p.MoveTo(at(a, -nx, -ny))
			arc(a, -nx, -ny, math.Pi)
			p.Close()
			p.MoveTo(at(a, nx, ny))
		case turn < 0:
			p.MoveTo(a)
			p.LineTo(at(a, mx, my))
			arc(a, mx, my, math.Atan2(mx*ny-my*nx, mx*nx+my*ny))
		default:
			p.MoveTo(at(a, nx, ny))
		}
		p.LineTo(at(b, nx, ny))
		p.LineTo(at(b, -nx, -ny))
		p.LineTo(at(a, -nx, -ny))
		if joined && !back && turn > 0 {
			arc(a, -nx, -ny, math.Atan2(nx*my-ny*mx, nx*mx+ny*my))
			p.LineTo(a)
		}
		p.Close()
		mx, my, joined = nx, ny, true
	}
	if !closed {
		b := pts[n-1]
		p.MoveTo(at(b, mx, my))
		arc(b, mx, my, math.Pi)
		p.Close()
	}
}
