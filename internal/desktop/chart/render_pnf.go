package chart

import (
	"image/color"
	"math"
	"sort"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
)

// pfMinSize is the width and height in device pixels that a box needs to be drawn as an X or an O. In
// a smaller one there is no room for the hole of the O or the gaps between the arms of the X.
const pfMinSize = 5

// pfMaxDrawn is how many X and O are drawn at most. With more in view all boxes are filled. A frame that
// pans takes about 0.22 µs for each of them on an Apple M4, so this many leave it under 3 ms. It takes
// a large window and a stretched price axis to have more.
const pfMaxDrawn = 12000

// pfCell is one box of a point & figure column. With fill it is filled instead of drawn as an X or
// an O, and stands for all of the column's boxes in a row that are, since together they are one
// rectangle.
type pfCell struct {
	r    rect
	up   bool
	fill bool
}

func (c pfCell) isX() bool { return c.up && !c.fill }
func (c pfCell) isO() bool { return !c.up && !c.fill }

// pfCells appends the boxes of the drawn columns to dst, as far as they are in the plot. They go
// from left to right, and from the lowest price up within a column. A box is as wide as a candle's
// body, and goes from half a box below its price to half a box above it.
//
// However many boxes a column has, only those in the plot that are tall enough for an X or an O are
// looked at one by one, and no more than pfMaxDrawn of those.
func pfCells(dst []pfCell, f *frame, d *display) []pfCell {
	// Prices are whole numbers of boxes, and the boxes are counted from 0.
	number := func(price float64) int { return scale.Round(price / d.box) }
	edge := func(k int) float64 { return f.ps.Y((float64(k) - 0.5) * d.box) } // below box k, or above box k-1

	// The boxes that are both in a drawn column and in the plot are lo to hi.
	lo, hi := math.MaxInt, math.MinInt
	for _, col := range d.cols[f.dlo : f.dhi+1] {
		lo, hi = min(lo, number(col.Lo)), max(hi, number(col.Hi))
	}
	first, last := float64(lo), float64(hi)
	at := func(y float64) int { return scale.Round(min(max(f.ps.Price(y)/d.box, first), last)) }
	top, bottom := at(0), at(f.plotH)
	lo, hi = min(top, bottom), max(top, bottom)

	// Of those, tallLo to tallHi are tall enough for an X or an O. On a log scale a box is less tall
	// the further it is from 0, on the others they are all the same.
	width, _ := scale.CandleWidths(f.view.Spacing, f.ratio)
	tall := func(k int) bool { return math.Abs(edge(k+1)-edge(k))*f.ratio >= pfMinSize }
	tallLo, tallHi := hi+1, hi // none
	if tallest := min(max(0, lo), hi); width >= pfMinSize && tall(tallest) {
		tallLo = tallest - sort.Search(tallest-lo, func(i int) bool { return !tall(tallest - 1 - i) })
		tallHi = tallest + sort.Search(hi-tallest, func(i int) bool { return !tall(tallest + 1 + i) })
	}

	drawn := 0
	for _, col := range d.cols[f.dlo : f.dhi+1] {
		drawn += max(0, min(number(col.Hi), tallHi)-max(number(col.Lo), tallLo)+1)
	}
	if drawn > pfMaxDrawn {
		tallLo, tallHi = hi+1, hi
	}

	w, h := f.plot.Dx(), f.plot.Dy()
	for i := f.dlo; i <= f.dhi; i++ {
		x := f.px(f.view.X(float64(i))) - width/2
		if x+width <= 0 || x >= w {
			continue
		}
		col := &d.cols[i]
		add := func(a, b int, fill bool) { // boxes a to b as one cell
			if a > b {
				return
			}
			y0, y1 := f.px(edge(a)), f.px(edge(b+1))
			y0, y1 = min(y0, y1), max(y0, y1)
			y1 = max(y1, y0+1) // a short column doesn't disappear
			if y1 > 0 && y0 < h {
				dst = append(dst, pfCell{rect{x, y0, x + width, y1}, col.Up, fill})
			}
		}
		a, b := max(number(col.Lo), lo), min(number(col.Hi), hi)
		add(a, min(b, tallLo-1), true)
		for k := max(a, tallLo); k <= min(b, tallHi); k++ {
			add(k, k, false)
		}
		add(max(a, tallHi+1), b, true)
	}
	return dst
}

// pfRects lays out the boxes in batch's pf, and those that are filled in up and down. Columns
// overlap at some spacings. Each is on top of the one before it, and what it covers is cut away.
func (c *Chart) pfRects(f *frame) {
	b := &c.batch
	b.clearSeries()
	b.pf = pfCells(b.pf[:0], f, &c.disp)
	for i, cell := range b.pf {
		if !cell.fill {
			continue
		}
		b.pfOver = b.pfOver[:0]
		for _, next := range b.pf[i+1:] {
			if next.r.x0 >= cell.r.x1 {
				break
			}
			if next.fill {
				b.pfOver = append(b.pfOver, next.r)
			}
		}
		dst := &b.up
		if !cell.up {
			dst = &b.down
		}
		*dst = appendUncovered(*dst, cell.r, b.pfOver)
	}
}

// drawPF draws the boxes that pfRects laid out and didn't fill, as X in rising columns and O in
// falling ones. For other chart types it does nothing.
//
// The two strokes of an X cross, so each is in a path of its own, with the same one of every other
// X.
func (c *Chart) drawPF(ops *op.Ops, f *frame) {
	if c.disp.typ != PointFigure {
		return
	}
	b := &c.batch
	for _, rising := range []bool{false, true} {
		b.pfStrokes = b.pfStrokes[:0]
		for _, cell := range b.pf {
			if cell.isX() {
				b.pfStrokes = append(b.pfStrokes, pfDiagonal(cell.r, pfStroke(cell.r, f.ratio), rising))
			}
		}
		fillQuads(ops, f, b.pfStrokes, float32(f.barReach()), c.Theme.Up)
	}
	b.pfRings = b.pfRings[:0]
	for _, cell := range b.pf {
		if cell.isO() {
			b.pfRings = append(b.pfRings, cell.r)
		}
	}
	pfRings(ops, f, b.pfRings, c.Theme.Down)
}

// pfStroke is the width of the X and O strokes in a cell: 1 dp in whole pixels, but no more than a
// fifth of the cell's shorter side. With the inset, that leaves at least two fifths for the hole of
// the O, and arms for the X that are longer than they are wide.
func pfStroke(r rect, ratio float64) float64 {
	line := max(1, math.Round(ratio))
	return min(line, float64(min(r.x1-r.x0, r.y1-r.y0))/5)
}

// pfDiagonal is one stroke of an X: the diagonal of the cell without a margin of the stroke's width,
// from its top left or, if rising, its bottom left corner.
func pfDiagonal(r rect, width float64, rising bool) [4]dash.Pt {
	x0, x1 := float64(r.x0)+width, float64(r.x1)-width
	y0, y1 := float64(r.y0)+width, float64(r.y1)-width
	if rising {
		y0, y1 = y1, y0
	}
	return dash.Quad(dash.Seg{A: dash.Pt{X: x0, Y: y0}, B: dash.Pt{X: x1, Y: y1}}, width)
}

// pfRings paints an O in each cell. The middle of the stroke is the ellipse in the cell without a margin
// of the stroke's width, as for the X, so neighbours stay that far apart.
//
// Gio adds up how often and in which direction a path goes round a pixel, and fills it if that isn't
// 0. The inner edge goes round the other way than the outer one, which leaves the middle empty.
func pfRings(ops *op.Ops, f *frame, cells []rect, col color.NRGBA) {
	fillStrips(ops, f, len(cells), 0, func(i int) (x0, x1 float32) {
		return float32(cells[i].x0), float32(cells[i].x1)
	}, func(p *clip.Path, i int, _, _ float32) {
		r := cells[i]
		width := pfStroke(r, f.ratio)
		centre := f32.Pt(float32(r.x0+r.x1)/2, float32(r.y0+r.y1)/2)
		outer := f32.Pt(float32(float64(r.x1-r.x0)-width)/2, float32(float64(r.y1-r.y0)-width)/2)
		inner := outer.Sub(f32.Pt(float32(width), float32(width)))
		ellipse(p, centre, outer)
		ellipse(p, centre, f32.Pt(-inner.X, inner.Y))
	}, solid(f.plot.Dy(), col))
}
