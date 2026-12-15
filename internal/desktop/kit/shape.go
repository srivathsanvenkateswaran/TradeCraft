package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/kept"
)

// Fill fills r. It and the radius of its corners are in device pixels, as everywhere in the kit.
func Fill(gtx layout.Context, r image.Rectangle, radius int, col color.NRGBA) {
	ring(gtx.Ops, r, radius, image.Rectangle{}, 0, col)
}

// Border draws a line of 1 dp along the inside of r.
func Border(gtx layout.Context, r image.Rectangle, radius int, col color.NRGBA) {
	width := max(1, gtx.Dp(1))
	ring(gtx.Ops, r, radius, r.Inset(width), min(radius, r.Dx()/2, r.Dy()/2)-width, col)
}

// ring fills what outer has around inner, which is as far from it on every side, or empty. A radius is
// made to fit its rectangle.
//
// Only the corners are paths. Gio rasterises each path into a texture as large as the path's bounds, packs
// those of a frame into one and never makes that smaller again. So a dialog with its shadow as whole paths
// would keep tens of megabytes after it has closed.
func ring(ops *op.Ops, outer image.Rectangle, outerRadius int, inner image.Rectangle, innerRadius int, col color.NRGBA) {
	if outer.Empty() {
		return
	}
	outerRadius = max(0, min(outerRadius, outer.Dx()/2, outer.Dy()/2))
	corner := outerRadius // the side of the squares that have the corners
	width := 0            // from outer to inner
	if inner.Empty() {
		innerRadius = 0
	} else {
		innerRadius = max(0, min(innerRadius, inner.Dx()/2, inner.Dy()/2))
		width = inner.Min.X - outer.Min.X
		corner = max(corner, width+innerRadius)
	}

	rect := func(x0, y0, x1, y1 int) {
		if x0 < x1 && y0 < y1 {
			paint.FillShape(ops, col, clip.Rect{Min: image.Pt(x0, y0), Max: image.Pt(x1, y1)}.Op())
		}
	}
	x0, y0, x1, y1 := outer.Min.X, outer.Min.Y, outer.Max.X, outer.Max.Y
	if inner.Empty() {
		rect(x0+corner, y0, x1-corner, y0+corner)
		rect(x0, y0+corner, x1, y1-corner)
		rect(x0+corner, y1-corner, x1-corner, y1)
	} else {
		rect(x0+corner, y0, x1-corner, y0+width)
		rect(x0, y0+corner, x0+width, y1-corner)
		rect(x1-width, y0+corner, x1, y1-corner)
		rect(x0+corner, y1-width, x1-corner, y1)
	}
	if corner == 0 {
		return
	}
	for _, c := range [4]struct {
		at     image.Point
		dx, dy int // to the inside
	}{{image.Pt(x0, y0), 1, 1}, {image.Pt(x1, y0), -1, 1}, {image.Pt(x0, y1), 1, -1}, {image.Pt(x1, y1), -1, -1}} {
		k := ringCorner{c.at, c.dx, c.dy, outerRadius, innerRadius, width, corner, inner.Empty()}
		paint.FillShape(ops, col, clip.Outline{Path: ringCorners.Path(k, k.path)}.Op())
	}
}

// ringCorner is all that one of ring's corners is made from: the corner of outer, the direction to the
// inside, the radii, the width of the ring, the side of the square the corner fills and whether the ring is
// full inside.
type ringCorner struct {
	at                       image.Point
	dx, dy                   int
	outer, inner, width, sqr int
	full                     bool
}

// ringCorners are the kept paths of the corners of rings: buttons, menus and panels stay where they are while
// the pointer moves over the window.
var ringCorners = kept.New[ringCorner](2048)

// path records the corner's path into o.
func (k ringCorner) path(o *op.Ops) clip.PathSpec {
	pt := func(x, y float32) f32.Point {
		return f32.Pt(float32(k.at.X)+float32(k.dx)*x, float32(k.at.Y)+float32(k.dy)*y)
	}
	const c = 0.44771525 // from a quarter circle's square corner to its control points, of the radius
	o_, i, w, s := float32(k.outer), float32(k.inner), float32(k.width), float32(k.sqr)
	var p clip.Path
	p.Begin(o)
	p.MoveTo(pt(0, s))
	p.LineTo(pt(0, o_))
	p.CubeTo(pt(0, o_*c), pt(o_*c, 0), pt(o_, 0))
	p.LineTo(pt(s, 0))
	if k.full {
		p.LineTo(pt(s, s))
	} else {
		p.LineTo(pt(s, w))
		p.LineTo(pt(w+i, w))
		p.CubeTo(pt(w+i*c, w), pt(w, w+i*c), pt(w, w+i))
		p.LineTo(pt(w, s))
	}
	p.Close()
	return p.End()
}
