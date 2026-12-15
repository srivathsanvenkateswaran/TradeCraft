// Package icons has the app's icons: line drawings of our own, stroked in the colour and at the size
// the caller asks for.
//
// A drawing is an SVG file in src. The generator in gen turns each into a table of segments in
// icons_gen.go, so the app parses nothing when it starts and ships no SVG reader. After changing or
// adding a file, run go generate ./internal/desktop/icons.
//
// A drawing may go back along a line it has drawn, as an arrow's head does in one subpath ("l-4-4 4 4
// 4-4"): the line gets a round end where it turns back, and what is drawn twice is no darker. So the
// generator doesn't refuse it.
package icons

//go:generate go run ./gen

import (
	"image"
	"image/color"
	"iter"
	"math"
	"slices"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kept"
)

// Icon is one drawing: subpaths of lines and cubic Béziers in a square box, and the width they are
// stroked with, in the box's units. The stroke has round caps and joins (see strokeLine).
type Icon struct {
	box    float32 // the side of the box
	stroke float32
	// verbs has a letter for each segment, and coords the x and y of its points: M starts a subpath
	// at one point, L is a line to one point, C a cubic with two control points and its end, and Z
	// closes the subpath and has no point.
	verbs  string
	coords []float32
}

// Box is the side of the box the icon is drawn in, in its own units: 24 or 28. A drawing in the 28 box is
// made for 28 dp, a unit to a dp.
func (ic *Icon) Box() float32 { return ic.box }

// Draw draws the icon in col in a square of size, with its top left corner at the origin. The stroke
// is as wide as the drawing says for that size, rounded to whole pixels, and 1 px at least.
//
// Horizontal and vertical lines are moved onto the pixel grid, by half a pixel at most, so that they
// cover whole pixels and nothing of the ones next to them. The rest of the drawing follows the lines
// (see fit).
func (ic *Icon) Draw(gtx layout.Context, size unit.Dp, col color.NRGBA) layout.Dimensions {
	px := gtx.Dp(size)
	if px <= 0 {
		return layout.Dimensions{}
	}
	path := strokes.Path(iconAt{ic, px}, func(o *op.Ops) clip.PathSpec {
		var p clip.Path
		p.Begin(o)
		outlineIcon(outline{path: &p}, ic, px)
		return p.End()
	})
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: path}.Op())
	return layout.Dimensions{Size: image.Pt(px, px)}
}

// iconAt is an icon at a size in device pixels, which its path is the same for wherever it is drawn.
type iconAt struct {
	ic *Icon
	px int
}

// strokes and fills are the kept paths of the icons' strokes and of what DrawFilled fills, in each size they
// are drawn in. The app has some 150 icons, and a window draws most in one or two sizes.
var strokes, fills = kept.New[iconAt](1024), kept.New[iconAt](256)

// outlineIcon adds the outline of the icon's stroke to p, for a square of px.
func outlineIcon(p outline, ic *Icon, px int) {
	var buf [192]f32.Point // more than any icon has, so that Draw allocates nothing
	pts, width, _ := ic.fit(buf[:0], px)
	var lineBuf [256]f32.Point // the same for a subpath's straight pieces
	line := lineBuf[:0]
	i := 0
	for v := 0; v < len(ic.verbs); v++ {
		switch ic.verbs[v] {
		case 'M':
			strokeLine(p, line, false, width)
			line = append(line[:0], pts[i])
			i++
		case 'L':
			line = appendPoint(line, pts[i])
			i++
		case 'C':
			line = flatten(line, pts[i], pts[i+1], pts[i+2])
			i += 3
		case 'Z':
			strokeLine(p, line, true, width)
			line = line[:1] // a path that draws on starts where this subpath did
		}
	}
	strokeLine(p, line, false, width)
}

// fit appends the icon's points to pts, in pixels for a square of px, and returns them with the
// stroke's width and with how many rails it couldn't place.
//
// Every horizontal or vertical line of a pixel or longer is a rail: its y or x goes to the nearest
// place on the pixel grid where a stroke of that width is sharp. Everything else keeps its place
// between the rails on either side of it, and what is outside them all moves with the nearest one. So
// each axis is stretched piece by piece, like a hinted font's outline: a corner stays on the sides it
// joins, a closed shape stays closed, and nothing changes sides.
func (ic *Icon) fit(pts []f32.Point, px int) (fitted []f32.Point, width float32, unplaced int) {
	scale := float32(px) / ic.box
	for i := 0; i+1 < len(ic.coords); i += 2 {
		pts = append(pts, f32.Pt(ic.coords[i]*scale, ic.coords[i+1]*scale))
	}
	// The stroke is a whole number of pixels wide. Gio blends in linear light, where a line's pixel
	// that is covered by a fifth shows as much more than a fifth on the dark panel, and one covered by
	// nine tenths as a grey on the light one: a straight line with a fringe looks wider or paler than
	// the same icon's slanted lines.
	width = max(1, float32(int(ic.stroke*scale+0.5)))
	// An odd number of pixels is covered with the line's middle in the middle of a pixel, an even
	// number with its middle between two.
	var offset float32
	if int(width)%2 == 1 {
		offset = 0.5
	}
	var xs, ys rails
	var at, start f32.Point // the pen and where its subpath started
	i := 0
	for v := 0; v < len(ic.verbs); v++ {
		to := at
		switch ic.verbs[v] {
		case 'M':
			at, start = pts[i], pts[i]
			i++
			continue
		case 'L':
			to = pts[i]
			i++
		case 'C':
			at = pts[i+2]
			i += 3
			continue
		case 'Z':
			to = start
		}
		dx, dy := abs(to.X-at.X), abs(to.Y-at.Y)
		switch {
		case dx < straight && dy >= 1:
			xs.add(at.X)
		case dy < straight && dx >= 1:
			ys.add(at.Y)
		}
		at = to
	}
	unplaced = xs.place(offset) + ys.place(offset)
	if xs.n > 0 || ys.n > 0 {
		for i := range pts {
			pts[i] = f32.Pt(xs.move(pts[i].X), ys.move(pts[i].Y))
		}
	}
	return pts, width, unplaced
}

// straight is how far, in pixels, the ends of a line may be apart across it for the line to count as
// horizontal or vertical. Equal numbers in a source file come out equal, so it only has to cover the
// rounding of the table.
const straight = 0.01

func abs(v float32) float32 { return max(v, -v) }

// rails are the places on one axis where an icon has straight lines along the other, and where they
// go on the pixel grid.
type rails struct {
	// Ascending. Of more lines than this, only the first ones the icon draws are rails; the others
	// move with what is around them, as its curves do.
	from, to [24]float32
	n        int
	over     int // the lines that there was no room for
}

func (r *rails) add(v float32) {
	switch {
	case slices.Contains(r.from[:r.n], v):
	case r.n < len(r.from):
		r.from[r.n] = v
		r.n++
	default:
		r.over++
	}
}

// place finds each rail's place: the nearest one that is offset into a pixel. A rail that would land
// on the one before it, or before it, is dropped and stays between its neighbours like anything else:
// two lines less than a pixel apart must not become one. It returns how many lines have no place: the
// dropped ones and those there was no room for.
func (r *rails) place(offset float32) int {
	slices.Sort(r.from[:r.n])
	kept := 0
	for _, v := range r.from[:r.n] {
		// The 1/64 keeps numbers that are a hair under a tie, such as 3 × 0.75 as floats, with the
		// ties, which go up: lines that mirror each other in the source land a whole number apart.
		to := float32(math.Floor(float64(v-offset)+0.5+1.0/64)) + offset
		if kept > 0 && to <= r.to[kept-1] {
			continue
		}
		r.from[kept], r.to[kept] = v, to
		kept++
	}
	unplaced := r.n - kept + r.over
	r.n = kept
	return unplaced
}

// move is where v goes.
func (r *rails) move(v float32) float32 {
	switch {
	case r.n == 0:
		return v
	case v <= r.from[0]:
		return v + r.to[0] - r.from[0]
	case v >= r.from[r.n-1]:
		return v + r.to[r.n-1] - r.from[r.n-1]
	}
	i := 1
	for v > r.from[i] {
		i++
	}
	if v == r.from[i] {
		return r.to[i]
	}
	return r.to[i-1] + (v-r.from[i-1])*(r.to[i]-r.to[i-1])/(r.from[i]-r.from[i-1])
}

// All is every icon with its name, in the order of the names.
func All() iter.Seq2[string, *Icon] {
	return func(yield func(string, *Icon) bool) {
		for _, named := range all {
			if !yield(named.name, named.icon) {
				return
			}
		}
	}
}
