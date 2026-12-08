package shell

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// regions is where the parts of the window are, in px, top to bottom: the header, the gap of the page
// colour under it, and the middle row, which is the chart (and from PR 5 the side panel and its rail at
// the right). From PR 7 the bottom bar is under the chart. Each region is inside the window; in a window
// too low for them the lower ones are empty.
type regions struct {
	header, gap, chart image.Rectangle
}

// regionsOf is the regions of a window of size px.
func regionsOf(gtx layout.Context, size image.Point) regions {
	header := min(gtx.Dp(headerHeight), size.Y)
	top := min(header+gtx.Dp(headerGap), size.Y)
	return regions{
		header: image.Rect(0, 0, size.X, header),
		gap:    image.Rect(0, header, size.X, top),
		chart:  image.Rect(0, top, size.X, size.Y),
	}
}

// layoutRegions draws the regions as s.regions has them.
//
// The chart is laid out in every frame, also when its rectangle is empty or a message covers it: its
// Status changes only in its Layout, and what the shell shows over it is read from Status after that.
func (s *Shell) layoutRegions(gtx layout.Context) {
	r := s.regions
	// The menus' clicks first: what they change shows in this frame's header and chart.
	s.mainMenuEvents(gtx)
	s.tfMenuEvents(gtx)
	s.typeMenuEvents(gtx)
	s.layoutHeader(gtx, r.header)
	paint.FillShape(gtx.Ops, s.th.Page, clip.Rect(r.gap).Op())
	cgtx := gtx
	cgtx.Constraints = layout.Exact(r.chart.Size())
	t := op.Offset(r.chart.Min).Push(gtx.Ops)
	s.chart.Layout(cgtx)
	t.Pop()
	s.legendEvents()
	s.anchorEvents()
	s.legendTooltip(gtx, r.chart.Min)
	s.pressOnChart(gtx, r.chart)
	s.layoutMessage(gtx)
	left, right := roundedCorners(r.chart, gtx.Constraints.Max.X)
	roundTopCorners(gtx.Ops, r.chart, gtx.Dp(chartRadius), s.th.Page, left, right)
}

// roundedCorners is which of the top corners of the chart at r, in a window width px wide, are rounded:
// those with the page colour beside them. A corner at the window's edge is square, as the corners of
// tradingview.com's toolbar and rail there are (measurements file, section 13).
func roundedCorners(r image.Rectangle, width int) (left, right bool) {
	return r.Min.X > 0, r.Max.X < width
}

// roundTopCorners rounds the top corners of r that left and right name by radius px, by painting what is
// outside the rounding in col. A rounded clip around the chart would cost a stencil pass over all of it in
// every frame.
func roundTopCorners(ops *op.Ops, r image.Rectangle, radius int, col color.NRGBA, left, right bool) {
	rad := float32(min(radius, r.Dx()/2, r.Dy()))
	if rad <= 0 {
		return
	}
	// k puts a cubic Bézier's control points so that it follows a quarter circle.
	const k = 0.5523
	corner := func(x0, y0, dx float32) {
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(f32.Pt(x0, y0))
		p.LineTo(f32.Pt(x0+dx*rad, y0))
		p.CubeTo(f32.Pt(x0+dx*rad*(1-k), y0), f32.Pt(x0, y0+rad*(1-k)), f32.Pt(x0, y0+rad))
		p.Close()
		paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
	}
	if left {
		corner(float32(r.Min.X), float32(r.Min.Y), 1)
	}
	if right {
		corner(float32(r.Max.X), float32(r.Min.Y), -1)
	}
}
