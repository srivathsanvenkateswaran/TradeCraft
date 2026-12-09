package chart

import (
	"image"
	"image/color"
	"math"
	"sort"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/theme"
)

// rect is a device-pixel rectangle, max exclusive.
type rect struct{ x0, y0, x1, y1 int }

// fillRects paints rectangles in one colour, as one path or one clip.Rect each (BatchPaths).
func (c *Chart) fillRects(ops *op.Ops, rs []rect, col color.NRGBA) {
	if len(rs) == 0 {
		return
	}
	if !c.BatchPaths {
		fillEach(ops, rs, col)
		return
	}
	var p clip.Path
	p.Begin(ops)
	for len(rs) > 0 {
		n := addColumns(&p, rs)
		rs = rs[n:]
	}
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
}

// addColumns adds the first rectangles of rs to p as one contour, and is how many those are. Columns side by
// side that stand on the same row, or hang from it, have one outline around them, with 2 sides for each
// column where a rectangle has 4. A histogram is mostly such columns. Any other rectangle is a contour of its
// own. The pixels are the same: every side is on the edge of a pixel.
func addColumns(p *clip.Path, rs []rect) int {
	a := rs[0]
	if a.x1 <= a.x0 || a.y1 <= a.y0 {
		return 1
	}
	stands, hangs := 1, 1 // how many stand on a's lowest row, and hang from its highest
	for stands < len(rs) && rs[stands].y1 == a.y1 && rs[stands].follows(rs[stands-1]) {
		stands++
	}
	for hangs < len(rs) && rs[hangs].y0 == a.y0 && rs[hangs].follows(rs[hangs-1]) {
		hangs++
	}
	pt := func(x, y int) f32.Point { return f32.Pt(float32(x), float32(y)) }
	n := max(stands, hangs)
	end := rs[n-1].x1
	if stands >= hangs {
		p.MoveTo(pt(a.x0, a.y1))
		for i, r := range rs[:n] {
			p.LineTo(pt(r.x0, r.y0))
			if i == n-1 || rs[i+1].y0 != r.y0 {
				p.LineTo(pt(r.x1, r.y0))
			}
		}
		p.LineTo(pt(end, a.y1))
	} else {
		// From right to left, so that the contour goes round the same way.
		p.MoveTo(pt(end, a.y0))
		for i := n - 1; i >= 0; i-- {
			r := rs[i]
			p.LineTo(pt(r.x1, r.y1))
			if i == 0 || rs[i-1].y1 != r.y1 {
				p.LineTo(pt(r.x0, r.y1))
			}
		}
		p.LineTo(pt(a.x0, a.y0))
	}
	p.Close()
	return n
}

// follows is whether r isn't empty and starts in the column where q ends.
func (r rect) follows(q rect) bool { return r.x0 == q.x1 && r.x0 < r.x1 && r.y0 < r.y1 }

// fillEach paints rectangles in one colour, one clip.Rect each.
func fillEach(ops *op.Ops, rs []rect, col color.NRGBA) {
	for _, r := range rs {
		paint.FillShape(ops, col, clip.Rect{Min: image.Pt(r.x0, r.y0), Max: image.Pt(r.x1, r.y1)}.Op())
	}
}

// stripWidth is how many device pixel columns a path of fillStrips covers.
const stripWidth = 128

// fillStrips paints n shapes that go from left to right in paths of stripWidth columns each, with each
// band's colours in its own rows. Shape i covers the columns across(i), and can start up to reach pixels
// left of an earlier one. add adds what there is of it between the columns left and right to a path. It may
// add more, up to all of the shape.
//
// Gio rasterises every path into a texture as large as the path's bounds. A line from one side of the plot
// to the other has the bounds of nearly all of it, but the part of it in a strip is only as tall as the
// prices move there. Gio packs the textures of a frame into one, and next to one as wide as the plot half
// of it can stay empty. So the fills are cut into strips as well, though that makes them no smaller.
//
// The pixels are the same as with one path. A strip is cut at whole columns, and a shape on an edge is in
// the paths on both sides of it. A band only adds a rectangle that is filled from the texture.
func fillStrips(ops *op.Ops, f *frame, n int, reach float32, across func(i int) (x0, x1 float32), add func(p *clip.Path, i int, left, right float32), bands []theme.Band) {
	from := 0       // the shapes before it end left of the strip
	var p clip.Path // it is on the heap because of add, so there is one for all strips
	for left := 0; left < f.plot.Dx(); left += stripWidth {
		right := min(left+stripWidth, f.plot.Dx())
		empty := true
		for i := from; i < n; i++ {
			x0, x1 := across(i)
			if x0 >= float32(right)+reach {
				break
			}
			if x1 <= float32(left) {
				if i == from {
					from++
				}
				continue
			}
			if x0 >= float32(right) {
				continue
			}
			if empty {
				p.Begin(ops)
				empty = false
			}
			add(&p, i, float32(left), float32(right))
		}
		if empty {
			continue
		}
		fillBands(ops, p.End(), left, right, bands)
	}
}

// fillBands paints a path from column x0 to x1, with each band's colours in its own rows.
func fillBands(ops *op.Ops, p clip.PathSpec, x0, x1 int, bands []theme.Band) {
	defer clip.Outline{Path: p}.Op().Push(ops).Pop()
	for _, b := range bands {
		if b.From < b.To {
			paintBand(ops, x0, x1, b)
		}
	}
}

// paintBand paints the rows of b from column x0 to x1.
func paintBand(ops *op.Ops, x0, x1 int, b theme.Band) {
	defer clip.Rect{Min: image.Pt(x0, b.From), Max: image.Pt(x1, b.To)}.Push(ops).Pop()
	if b.First == b.Last {
		paint.ColorOp{Color: b.First}.Add(ops)
	} else {
		paint.LinearGradientOp{
			Stop1: f32.Pt(0, float32(b.From)+0.5), Color1: b.First,
			Stop2: f32.Pt(0, float32(b.To)-0.5), Color2: b.Last,
		}.Add(ops)
	}
	paint.PaintOp{}.Add(ops)
}

// fillPieces paints the pieces of lines of this width (see strokePieces), in strips or, with BatchPaths, as
// one path.
//
// Each path takes about 40 calls from Go to WebGL in a page. And Gio keeps the texture that the stencils of a
// frame are packed into only while they fit. The strips' heights are others in each frame of a pan, so about
// every second frame had to have a new one, for which the page waits for the graphics card's process. Beside the
// rectangles' paths, which are as wide as the plot, those of whole lines fit under each other.
func fillPieces(ops *op.Ops, f *frame, pieces [][]f32.Point, width float32, bands []theme.Band) {
	if f.wholeLines {
		if len(pieces) == 0 {
			return
		}
		var p clip.Path
		p.Begin(ops)
		for _, piece := range pieces {
			addPolygon(&p, piece)
		}
		fillBands(ops, p.End(), 0, f.plot.Dx(), bands)
		return
	}
	fillStrips(ops, f, len(pieces), width, func(i int) (x0, x1 float32) {
		x0, x1 = pieces[i][0].X, pieces[i][0].X
		for _, pt := range pieces[i][1:] {
			x0, x1 = min(x0, pt.X), max(x1, pt.X)
		}
		return x0, x1
	}, func(p *clip.Path, i int, _, _ float32) { addPolygon(p, pieces[i]) }, bands)
}

// fillToLevel paints what is between each of lines and the row y. Their points go from left to right, as
// the lines do.
func fillToLevel(ops *op.Ops, f *frame, lines [][]f32.Point, y float32, bands []theme.Band) {
	fillStrips(ops, f, len(lines), 0, func(i int) (x0, x1 float32) {
		return lines[i][0].X, lines[i][len(lines[i])-1].X
	}, func(p *clip.Path, i int, left, right float32) {
		// From the last point that isn't right of the strip's left edge to the first that isn't left of its
		// right edge.
		pts := lines[i]
		a := sort.Search(len(pts), func(k int) bool { return pts[k].X > left })
		b := sort.Search(len(pts), func(k int) bool { return pts[k].X >= right })
		pts = pts[max(0, a-1):min(b+1, len(pts))]
		p.MoveTo(f32.Pt(pts[0].X, y))
		for _, pt := range pts {
			p.LineTo(pt)
		}
		p.LineTo(f32.Pt(pts[len(pts)-1].X, y))
		p.Close()
	}, bands)
}

// fillQuads paints quads (see dash.Quad) in one colour. They must not overlap, and go from left to right
// but for reach pixels (see fillStrips).
func fillQuads(ops *op.Ops, f *frame, qs [][4]dash.Pt, reach float32, col color.NRGBA) {
	fillStrips(ops, f, len(qs), reach, func(i int) (x0, x1 float32) {
		q := &qs[i]
		return float32(min(q[0].X, q[1].X, q[2].X, q[3].X)), float32(max(q[0].X, q[1].X, q[2].X, q[3].X))
	}, func(p *clip.Path, i int, _, _ float32) {
		var pts [4]f32.Point
		for k, pt := range qs[i] {
			pts[k] = f32.Pt(float32(pt.X), float32(pt.Y))
		}
		addPolygon(p, pts[:])
	}, solid(f.plot.Dy(), col))
}

// addPolygon adds a closed polygon to p.
func addPolygon(p *clip.Path, pts []f32.Point) {
	p.MoveTo(pts[0])
	for _, pt := range pts[1:] {
		p.LineTo(pt)
	}
	p.Close()
}

// dashedH appends the dashes of a horizontal line from x0 to x1, w thick from y down, to dst.
// They start and end on whole device pixels.
func (c *Chart) dashedH(dst []rect, x0, x1, y, w int, p dash.Pattern) []rect {
	for _, s := range c.dashes(x0, x1, p) {
		dst = append(dst, rect{s[0], y, s[1], y + w})
	}
	return dst
}

// dashedV is dashedH for a vertical line from y0 to y1, w thick from x to the right.
func (c *Chart) dashedV(dst []rect, x, y0, y1, w int, p dash.Pattern) []rect {
	for _, s := range c.dashes(y0, y1, p) {
		dst = append(dst, rect{x, s[0], x + w, s[1]})
	}
	return dst
}

// dashes is the start and end of each dash between a and b, until the next call.
func (c *Chart) dashes(a, b int, p dash.Pattern) [][2]int {
	m := &c.batch
	m.segs, _ = dash.Split(m.segs[:0], dash.Pt{X: float64(a)}, dash.Pt{X: float64(b)}, p, 0)
	m.spans = m.spans[:0]
	for _, s := range m.segs {
		m.spans = append(m.spans, [2]int{int(math.Round(s.A.X)), int(math.Round(s.B.X))})
	}
	return m.spans
}
