package shell

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kept"
)

// regions is where the parts of the window are, in px: the header, the gap of the page colour under it,
// and the middle row, which is the chart with the bottom bar under it, a gap, the side panel, the line of
// the page colour after it and the rail at the window's right edge. Each region is inside the window; in
// a window too low for them the bottom bar has what there is under the gap and the chart the rest, which
// may be nothing. A closed panel and its line are empty, and so is the whole right-hand side with its gap
// in a window too narrow for the rail.
type regions struct {
	header, gap, chart, bottom    image.Rectangle
	sideGap, side, sideLine, rail image.Rectangle
	// The bottom panel and the gap of the page colour over it, under the chart and the bottom bar and as
	// wide as they are; both empty while the panel is closed (bottompanel.go).
	panel, panelGap image.Rectangle
	tools, toolsGap image.Rectangle // the drawing column and the gap right of it (drawbar.go)
}

// regionsOf is the regions of a window of size px, with a side panel of side dp, 0 for none, the rail or
// not, and a bottom panel of panel dp, 0 for none.
func regionsOf(gtx layout.Context, size image.Point, side int, rail bool, panel int) regions {
	header := min(gtx.Dp(headerHeight), size.Y)
	top := min(header+gtx.Dp(headerGap), size.Y)
	// The bottom panel is at the window's foot, and the chart with its bottom bar ends over the panel's gap.
	foot := size.Y
	r := regions{}
	if panel > 0 {
		at := max(top, size.Y-gtx.Dp(unit.Dp(panel)))
		foot = max(top, at-gtx.Dp(panelGap))
		r.panel = image.Rect(0, at, size.X, size.Y)
		r.panelGap = image.Rect(0, foot, size.X, at)
	}
	bar := max(top, foot-gtx.Dp(bottomBarHeight))
	r.header = image.Rect(0, 0, size.X, header)
	r.gap = image.Rect(0, header, size.X, top)
	r.chart = image.Rect(0, top, size.X, bar)
	r.bottom = image.Rect(0, bar, size.X, foot)
	columnRegions(gtx, &r, size, top)
	// The panel and its gap are as wide as the chart.
	across := func(x0, x1 int) {
		if panel > 0 {
			r.panel.Min.X, r.panel.Max.X, r.panelGap.Min.X, r.panelGap.Max.X = x0, x1, x0, x1
		}
	}
	across(r.chart.Min.X, r.chart.Max.X)
	if !rail {
		return r
	}
	// From the right edge, each part as wide as what is left allows.
	x := size.X
	take := func(dp unit.Dp) image.Rectangle {
		left := max(0, x-gtx.Dp(dp))
		part := image.Rect(left, top, x, size.Y)
		x = left
		return part
	}
	r.rail = take(railWidth)
	if side > 0 {
		r.sideLine = take(railLine)
		r.side = take(unit.Dp(side))
	}
	r.sideGap = take(rightGap)
	r.chart.Max.X, r.bottom.Max.X = x, x
	across(r.chart.Min.X, x)
	return r
}

// layoutRegions draws the regions as s.regions has them.
//
// The chart is laid out in every frame, also when its rectangle is empty or a message covers it: its
// Status changes only in its Layout, and what the shell shows over it is read from Status after that.
func (s *Shell) layoutRegions(gtx layout.Context) {
	s.alertsFrame(gtx)  // the alerts' answers and fires, and each chart's alert lines (alertlines.go)
	s.tradingFrame(gtx) // the account's changes, each chart's order lines, and the ticket's room at the chart's right (trading.go)
	r := s.regions
	// The menus' clicks first: what they change shows in this frame's header and chart.
	s.mainMenuEvents(gtx)
	s.tfMenuEvents(gtx)
	s.typeMenuEvents(gtx)
	s.bottomBarEvents(gtx)
	s.watchQuotes(gtx.Now, s.watchShown())
	s.watchlistEvents(gtx)
	s.drawBarEvents(gtx)
	s.drawToolbarEvents(gtx)
	s.chartMenuEvents(gtx)
	s.replayBarEvents(gtx)
	s.slotPresses(gtx) // a press on a chart that isn't active makes it active before the chart has the press
	s.layoutHeader(gtx, r.header)
	paint.FillShape(gtx.Ops, s.th.Page, clip.Rect(r.gap).Op())
	if len(s.slots) > 1 {
		paint.FillShape(gtx.Ops, s.th.Page, clip.Rect(r.chart).Op()) // the gaps between the charts
	}
	rects := s.chartRects(gtx, r.chart)
	for i, sl := range s.slots {
		s.within(sl, func() {
			s.rect = rects[i]
			if s.hidden(sl) {
				return
			}
			if sl != s.cur() {
				s.syncModes() // the active chart's are set with the column's events
			}
			cgtx := gtx
			cgtx.Constraints = layout.Exact(s.rect.Size())
			t := op.Offset(s.rect.Min).Push(gtx.Ops)
			s.shadeSessions()            // the bars outside the regular session, when the bars changed (extended.go)
			rec := s.snapshotRecord(gtx) // a chart snapshot asked for takes the chart's drawing of this frame (snapshot.go)
			s.chart.Layout(cgtx)
			s.snapshotRecorded(gtx, rec)
			t.Pop()
			s.placeInstant()
			s.drawEvents(gtx)
		})
	}
	s.replayPicks()
	s.syncCrosshair(gtx) // after every chart's own crosshair is known
	s.syncTime(gtx)
	s.syncRangeView(gtx)
	s.layoutDrawBar(gtx)
	s.layoutDrawToolbar(gtx)
	s.watchRange()
	s.layoutReplayBar(gtx)
	s.layoutBottomBar(gtx, r.bottom)
	s.layoutBottomPanel(gtx)
	s.forEachSlot(func(sl *slot) {
		if s.hidden(sl) {
			return
		}
		s.legendEvents()
		s.legendExtraEvents()
		s.alertLineEvents()
		s.scaleEvents(gtx)
		s.anchorEvents()
		s.legendTooltip(gtx, s.rect.Min)
		s.scaleTooltip(gtx, s.rect.Min)
		s.navTooltip(gtx, s.rect.Min)
		s.pressOnChart(gtx, s.rect)
	})
	// The splitters over the charts' edges, then the text box over the chart with its handler for presses.
	s.layoutSplitters(gtx, r.chart)
	s.layoutTextBox(gtx)
	s.forEachSlot(func(sl *slot) {
		if s.hidden(sl) {
			return
		}
		s.layoutMessage(gtx)
		left, right := roundedCorners(s.rect, gtx.Constraints.Max.X)
		roundTopCorners(gtx.Ops, s.rect, gtx.Dp(chartRadius), s.th.Page, left, right)
	})
	s.layoutFrame(gtx)
	s.layoutSide(gtx)
}

// hidden is whether sl isn't laid out: another chart is maximized.
func (s *Shell) hidden(sl *slot) bool { return s.maximized != nil && s.maximized != sl }

// roundedCorners is which of the top corners of the chart at r, in a window width px wide, are rounded:
// those with the page colour beside them. A corner at the window's edge is square, as the corners of
// tradingview.com's toolbar and rail there are (measurements file, section 13).
func roundedCorners(r image.Rectangle, width int) (left, right bool) {
	return r.Min.X > 0, r.Max.X < width
}

// topCorner is a corner that roundTopCorners rounds: its place, the direction to the inside and the radius.
type topCorner struct{ x0, y0, dx, rad float32 }

// topCorners are the kept paths of the corners that roundTopCorners rounds: two for each chart and panel.
var topCorners = kept.New[topCorner](256)

// path records the corner's path into o.
func (c topCorner) path(o *op.Ops) clip.PathSpec {
	// k puts a cubic Bézier's control points so that it follows a quarter circle.
	const k = 0.5523
	x0, y0, dx, rad := c.x0, c.y0, c.dx, c.rad
	var p clip.Path
	p.Begin(o)
	p.MoveTo(f32.Pt(x0, y0))
	p.LineTo(f32.Pt(x0+dx*rad, y0))
	p.CubeTo(f32.Pt(x0+dx*rad*(1-k), y0), f32.Pt(x0, y0+rad*(1-k)), f32.Pt(x0, y0+rad))
	p.Close()
	return p.End()
}

// roundTopCorners rounds the top corners of r that left and right name by radius px, by painting what is
// outside the rounding in col. A rounded clip around the chart would cost a stencil pass over all of it in
// every frame.
func roundTopCorners(ops *op.Ops, r image.Rectangle, radius int, col color.NRGBA, left, right bool) {
	rad := float32(min(radius, r.Dx()/2, r.Dy()))
	if rad <= 0 {
		return
	}
	corner := func(x0, y0, dx float32) {
		k := topCorner{x0, y0, dx, rad}
		paint.FillShape(ops, col, clip.Outline{Path: topCorners.Path(k, k.path)}.Op())
	}
	if left {
		corner(float32(r.Min.X), float32(r.Min.Y), 1)
	}
	if right {
		corner(float32(r.Max.X), float32(r.Min.Y), -1)
	}
}
