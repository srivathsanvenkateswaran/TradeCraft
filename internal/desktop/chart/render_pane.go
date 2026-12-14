// The indicator panes are drawn as TradingView Lightweight Charts, Apache-2.0, draws the panes of
// src/gui/pane-widget.ts and src/gui/price-axis-widget.ts, with the separators of
// src/gui/pane-separator.ts and the price lines of src/renderers/horizontal-line-renderer.ts, in the colours
// and sizes measured on tradingview.com.

package chart

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
)

// drawPanes draws the indicator panes under the price pane, each with its studies and its part of the price
// axis with tick labels and a tag for each series' last value, and the lines between the panes. Their grids
// are drawPlotGrid's.
func (c *Chart) drawPanes(gtx layout.Context, f *frame) {
	ops := gtx.Ops
	for k := range f.panes {
		p := &f.panes[k]
		g := f.inPane(k)
		t := op.Offset(image.Pt(0, p.rect.Min.Y)).Push(ops)
		pc := clip.Rect(g.plot).Push(ops)
		c.drawStudies(ops, &g, p.pane) // over the pane's grid, which drawPlotGrid drew
		pc.Pop()
		ac := clip.Rect(g.priceAxis()).Push(ops)
		c.axisTicks(gtx, &g)
		b := &c.batch
		b.tags = c.paneTags(f, k, b.tags)
		b.order = spreadTags(b.tags, b.order, nan, nan, 0, p.h, g.tagGap())
		for _, t := range b.tags {
			c.priceTag(gtx, &g, t.y, 0, t.label, "", c.Theme.onBg(t.col))
		}
		ac.Pop()
		t.Pop()
	}
	b := &c.batch
	// A clip.Rect each in both drawings: one path of them would have a stencil as tall as the panes for a
	// few rows.
	b.separators = f.separators(b.separators)
	fillEach(ops, b.separators, c.Theme.PaneSeparator)
}

// axisTicks draws the tick labels of f's price scale on its price axis, but for those that its edges would cut
// off.
func (c *Chart) axisTicks(gtx layout.Context, f *frame) {
	tx := f.plot.Max.X + f.px(textInset)
	for _, t := range f.ticks {
		if !f.ps.LabelShows(t.Y) {
			continue
		}
		w := c.Theme.SmallWeight
		if t.Bold {
			w = font.Bold
		}
		y := float64(t.Y*f.ratio) + c.inkMiddle(gtx, t.Label, w)
		c.axisText(gtx, t.Label, c.Theme.Text, w, tx, scale.Round(y))
	}
}

// studyLevels draws a study's levels as dotted lines across the plot, without a label, under its series
// (Series.paneViews puts the price lines first). They lie on whole pixel rows, as the last-price line does.
// Each level is an image of its own (see fillDashes). batch's levels has the last one's dashes.
func (c *Chart) studyLevels(ops *op.Ops, f *frame, s *Study) {
	lw := f.lineWidth()
	b := &c.batch
	for _, v := range s.Levels {
		if finite(v) {
			y := f.px(f.ps.Y(v))
			b.levels = c.dashedH(b.levels[:0], 0, f.plot.Dx(), y-lw/2, lw, dash.Level(float64(lw)))
			c.fillDashes(ops, b.levels, c.Theme.Muted)
		}
	}
}

// crosshairLines appends the crosshair's dashes to dst: the horizontal line in the pane the pointer is in,
// and the vertical line through every pane, its dashes starting at the top of each. Each pane cuts off what
// is outside it.
func (c *Chart) crosshairLines(dst []rect, f *frame, horizontal, vertical bool) []rect {
	return c.crossDashes(dst, f, f.cross, f.hoverPane, f.hoverY, horizontal, vertical)
}

// crossDashes is crosshairLines for a crosshair at display bar cross, with its horizontal line at y dp in
// pane.
func (c *Chart) crossDashes(dst []rect, f *frame, cross, pane int, y float64, horizontal, vertical bool) []rect {
	lw := f.lineWidth()
	p := dash.Crosshair(float64(lw))
	x := f.px(f.view.X(float64(cross))) - lw/2
	top := f.paneTop(pane)
	n := len(dst)
	if horizontal {
		dst = c.dashedH(dst, 0, f.plot.Dx(), top+f.px(y)-lw/2, lw, p)
		dst = cutTo(dst, n, image.Rect(0, top, f.plot.Dx(), top+f.px(f.paneHeight(pane))))
	}
	for i := 0; vertical && i <= len(f.panes); i++ {
		r := f.plot
		if i > 0 {
			r = f.panes[i-1].rect
		}
		n = len(dst)
		dst = cutTo(c.dashedV(dst, x, r.Min.Y, r.Max.Y, lw, p), n, r)
	}
	return dst
}

// cutTo cuts the rectangles of rs from from on to r, and drops those that are then empty.
func cutTo(rs []rect, from int, r image.Rectangle) []rect {
	out := rs[:from]
	for _, q := range rs[from:] {
		q = rect{max(q.x0, r.Min.X), max(q.y0, r.Min.Y), min(q.x1, r.Max.X), min(q.y1, r.Max.Y)}
		if q.x0 < q.x1 && q.y0 < q.y1 {
			out = append(out, q)
		}
	}
	return out
}

// paneCrosshairLabel is the text of the crosshair's tag on the axis of the indicator pane the pointer is
// in, in that pane's units, and the pane, as frame.panes has it. There is none in the price pane, or in a
// pane without values, which has no scale.
func (f *frame) paneCrosshairLabel() (k int, label string, ok bool) {
	k = f.hoverPane - 1
	if f.hover < 0 || k < 0 || f.panes[k].empty {
		return 0, "", false
	}
	p := &f.panes[k]
	return k, p.label(p.ps.Price(f.hoverY)), true
}

// paneCrosshairTag draws the tag of paneCrosshairLabel.
func (c *Chart) paneCrosshairTag(gtx layout.Context, f *frame) {
	k, label, ok := f.paneCrosshairLabel()
	if !ok {
		return
	}
	g := f.inPane(k)
	defer op.Offset(image.Pt(0, f.panes[k].rect.Min.Y)).Push(gtx.Ops).Pop()
	defer clip.Rect(g.priceAxis()).Push(gtx.Ops).Pop()
	c.priceTag(gtx, &g, f.hoverY, crossPadY, label, "", c.Theme.CrosshairLabel)
}
