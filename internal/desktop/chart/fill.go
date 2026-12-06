package chart

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/dash"
)

// rect is a device-pixel rectangle, max exclusive.
type rect struct{ x0, y0, x1, y1 int }

// fillRects paints rectangles in one colour, as one path or one clip.Rect each (BatchPaths).
func (c *Chart) fillRects(ops *op.Ops, rs []rect, col color.NRGBA) {
	if len(rs) == 0 {
		return
	}
	if !c.BatchPaths {
		for _, r := range rs {
			paint.FillShape(ops, col, clip.Rect{Min: image.Pt(r.x0, r.y0), Max: image.Pt(r.x1, r.y1)}.Op())
		}
		return
	}
	var p clip.Path
	p.Begin(ops)
	for _, r := range rs {
		if r.x1 <= r.x0 || r.y1 <= r.y0 {
			continue
		}
		p.MoveTo(f32.Pt(float32(r.x0), float32(r.y0)))
		p.LineTo(f32.Pt(float32(r.x1), float32(r.y0)))
		p.LineTo(f32.Pt(float32(r.x1), float32(r.y1)))
		p.LineTo(f32.Pt(float32(r.x0), float32(r.y1)))
		p.Close()
	}
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
}

// fillQuads paints quads (see dash.Quad) in one colour, as one path. They must not overlap.
func fillQuads(ops *op.Ops, qs [][4]dash.Pt, col color.NRGBA) {
	if len(qs) == 0 {
		return
	}
	pt := func(p dash.Pt) f32.Point { return f32.Pt(float32(p.X), float32(p.Y)) }
	var p clip.Path
	p.Begin(ops)
	for _, q := range qs {
		p.MoveTo(pt(q[0]))
		p.LineTo(pt(q[1]))
		p.LineTo(pt(q[2]))
		p.LineTo(pt(q[3]))
		p.Close()
	}
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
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
