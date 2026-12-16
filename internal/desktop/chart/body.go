// Where the axes' tick labels go is ported from TradingView Lightweight Charts, Apache-2.0,
// src/gui/price-axis-widget.ts and src/gui/time-axis-widget.ts.

package chart

import (
	"image"
	"math"

	"gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
)

// preKey is everything a frame's scales and body come from, except the pointer, the price axis'
// width and the clock, of which only the countdown's form counts. Whatever compute or drawBody
// reads has to be in here or bump Chart.dataVer when it changes, or the chart goes on showing the
// old body. The shaper is neither: it is set once, in New.
type preKey struct {
	data      uint64 // Chart.dataVer, for all of data and disp
	view      scale.View
	size      image.Point
	ratio     float32 // device pixels per dp
	ratioSp   float32 // device pixels per sp, which the text is sized in
	locale    system.Locale
	theme     Theme
	typ       Type
	conv      scale.Conv // without its base, which comes from data and view
	inverted  bool
	auto      bool
	manual    scale.Range // zero without one; conv.Log is its formula
	panes     uint32      // scaleState.ver, for the indicator panes' scales
	volume    bool
	margins   Margins
	noVert    bool   // NoVertGrid
	noHorz    bool   // NoHorzGrid
	legendVol bool   // LegendVolume
	batch     bool   // BatchPaths
	compares  uint64 // the compares' version (SetCompares)
	symLabels bool   // SymbolLabels
	trades    uint64 // the trade marks' version (SetTradeMarks)
	shade     uint64 // the out-of-session marks' version (SetSessionShade)
	// countdown is what the countdown under the last price is measured as (see countdownSize), or ""
	// without one.
	countdown string
}

// bodyKey is everything the cached body was drawn from.
type bodyKey struct {
	preKey
	axisW int // price axis width in dp
}

func (c *Chart) preKey(gtx layout.Context) preKey {
	k := preKey{
		data:      c.dataVer,
		view:      c.view,
		size:      gtx.Constraints.Max,
		ratio:     gtx.Metric.PxPerDp,
		ratioSp:   gtx.Metric.PxPerSp,
		locale:    gtx.Locale,
		theme:     c.Theme,
		typ:       c.disp.typ,
		conv:      scale.Conv{Mode: c.mode, Log: c.manualLog},
		inverted:  c.inverted,
		auto:      c.auto,
		panes:     c.modes.ver,
		volume:    c.ShowVolume,
		margins:   c.margins(),
		noVert:    c.NoVertGrid,
		noHorz:    c.NoHorzGrid,
		legendVol: c.LegendVolume,
		batch:     c.BatchPaths,
		compares:  c.cmpVer,
		symLabels: c.SymbolLabels,
		trades:    c.trades.ver,
		shade:     c.shade.ver,
	}
	if c.manual != nil {
		k.manual = *c.manual
	}
	// The last frame's countdown is also this frame's, if the rest of the key is the same.
	if c.lastOK {
		s, _ := c.countdown(&c.last)
		k.countdown = countdownSize(s)
	}
	return k
}

// nextFrame is the frame to draw now, in c.last. When only the pointer moved since the last one, or
// the countdown ticked, it keeps that one's scales. It is false when there is nothing to draw.
func (c *Chart) nextFrame(gtx layout.Context) bool {
	// compute can leave an axis width for the next frame, which then needs new scales.
	settled := c.last.axisW == float64(c.axisW)
	c.last.now = c.now()
	if c.lastOK && settled && !c.fresh && !c.ranged.on && c.preKey(gtx) == c.lastPre {
		c.setHover(&c.last)
		return true
	}
	c.scaleBuilds++
	c.last, c.lastOK = c.compute(gtx)
	c.lastPre = c.preKey(gtx) // after compute, which fits the view to the plot
	return c.lastOK
}

// addBody adds the body for the frame in c.last to gtx.Ops, recording it again if it changed, with the
// visible range's volume profiles between the price pane's grid and the rest (addVisibleProfiles).
//
// The recording is in c.body, which only the chart resets, so it is there for any later frame
// to call. The labels' glyph paths are in op lists of their own that the shaper makes once and
// never resets, and the recording keeps the ones it calls after the shaper drops them.
func (c *Chart) addBody(gtx layout.Context) {
	if k := (bodyKey{c.lastPre, int(c.last.axisW)}); !c.bodyOK || k != c.bodyKey {
		c.body.Reset()
		rec := gtx
		rec.Ops = &c.body
		m := op.Record(&c.body)
		g := op.Record(&c.body)
		c.drawPlotGrid(rec, &c.last)
		c.gridCall = g.Stop()
		c.gridCall.Add(&c.body)
		r := op.Record(&c.body)
		c.drawBody(rec, &c.last)
		c.restCall = r.Stop()
		c.restCall.Add(&c.body)
		c.bodyCall = m.Stop()
		c.bodyKey, c.bodyOK = k, true
		c.bodyBuilds++
	}
	c.gridCall.Add(gtx.Ops)
	c.addVisibleProfiles(gtx, &c.last)
	// The drawing layer is made before the axes' labels, which the bands of its marks are under. Its part
	// under the series goes here, over the grid and under the volume (measurements 30.11).
	c.draw.axisMarks = c.draw.axisMarks[:0]
	if c.prepareDrawings(gtx) {
		c.draw.underCall.Add(gtx.Ops)
		c.drawMarkBands(gtx, &c.last)
	}
	c.restCall.Add(gtx.Ops)
}

// drawPlotGrid draws the price pane's grid, the first part of the body. The grid's dots are opaque (see
// grid.go), so it is drawn on the background and the volume profiles over it. The library draws the
// profiles first and its translucent grid over them; where a dot crosses a profile the two orders differ by
// a little, and drawing the profiles under opaque dots would leave holes in them.
//
// The indicator panes' grids are drawn here too, so that the drawings' part under the series, which goes
// between this and the rest of the body, is over every pane's grid and under its studies, as TradingView
// draws a pane's grid first (measurements 30.11). Nothing the body draws before the panes reaches into them.
func (c *Chart) drawPlotGrid(gtx layout.Context, f *frame) {
	ops := gtx.Ops
	pc := clip.Rect(f.plot).Push(ops)
	c.drawSessionShade(ops, f, true) // under the grid (sessionshade.go)
	c.drawGrid(ops, f)
	pc.Pop()
	for k := range f.panes {
		g := f.inPane(k)
		t := op.Offset(image.Pt(0, f.panes[k].rect.Min.Y)).Push(ops)
		gc := clip.Rect(g.plot).Push(ops)
		c.drawSessionShade(ops, &g, false)
		c.drawGrid(ops, &g)
		gc.Pop()
		t.Pop()
	}
}

// drawBody draws the part of the chart that stays as it is while the pointer moves and the countdown
// ticks, after the price pane's grid (drawPlotGrid): the session and fixed range volume profiles, volume, series,
// price line, markers, studies, the indicator panes, and both axes' labels. It must not add input
// ops, or use anything that preKey doesn't cover.
func (c *Chart) drawBody(gtx layout.Context, f *frame) {
	ops := gtx.Ops
	lw := f.lineWidth()
	b := &c.batch
	b.compareLines = 0

	// ---- plot ----
	pc := clip.Rect(f.plot).Push(ops)
	c.drawProfiles(ops, f)

	c.percentBaseLine(f)
	c.fillRects(ops, b.percentBase, c.Theme.PercentBase)

	// From here on the order is tradingview.com's: the volume, the main series with its price line and its
	// markers, the studies.
	c.drawVolume(ops, f)
	c.seriesRects(f)
	c.fillRects(ops, b.up, c.Theme.Up)
	c.fillRects(ops, b.down, c.Theme.Down)
	c.fillRects(ops, b.upOver, c.Theme.Up)
	for _, g := range b.colored {
		c.fillRects(ops, g.rects, c.Theme.onBg(g.col))
	}
	c.fillRects(ops, b.upBorder, c.Theme.Up)
	c.fillRects(ops, b.downBorder, c.Theme.Down)
	for _, g := range b.coloredBorder {
		c.fillRects(ops, g.rects, c.Theme.onBg(g.col))
	}
	c.drawLine(ops, f)
	c.drawPF(ops, f)

	// The last-price line is at the last bar's close, in its colour, on whole pixel rows: dotted one pixel
	// in four from the plot's left edge, as on tradingview.com.
	b.dash = b.dash[:0]
	if f.lineIdx >= 0 {
		y := f.px(f.ps.Y(c.disp.bars[f.lineIdx].Close))
		b.dash = c.dashedH(b.dash, 0, f.plot.Dx(), y-lw/2, lw, dash.PriceLine(float64(lw)))
		c.fillDashes(ops, b.dash, c.lastValueColor(f, f.lineIdx))
	}

	// The markers are the main series', drawn with it (zOrder "normal"), so before the studies.
	c.drawSeriesMarkers(gtx, f)
	c.drawTradeMarks(gtx, f) // with them, as the series' own (trademarks.go)
	c.drawStudies(ops, f, 0)
	pc.Pop()

	// ---- price axis ----
	ac := clip.Rect(f.priceAxis()).Push(ops)
	c.axisTicks(gtx, f)
	ac.Pop()

	// ---- indicator panes ----
	c.drawPanes(gtx, f)

	// ---- time axis ----
	ay := f.bottom()
	tc := clip.Rect(f.timeAxis()).Push(ops)
	for _, l := range f.labels {
		w := c.Theme.SmallWeight
		if l.Bold {
			w = font.Bold
		}
		// Unlike the other labels these have the middle of the em box on the line, whatever the text.
		y := float64(timeTextY*f.ratio) + float64(c.metrics(gtx, l.Text, w).middle*axisFontPx(gtx))
		c.axisText(gtx, l.Text, c.Theme.Text, w, f.px(l.X)-c.measure(gtx, l.Text, w).X/2, ay+scale.Round(y))
	}
	tc.Pop()
}

// percentBaseLine lays out the line at the price that Percent and Indexed measure from in batch's
// percentBase. It is ported from TradingView Lightweight Charts, Apache-2.0,
// src/views/pane/series-horizontal-base-line-pane-view.ts. In the other modes there is none.
func (c *Chart) percentBaseLine(f *frame) {
	b := &c.batch
	b.percentBase = b.percentBase[:0]
	if y, ok := f.percentBaseY(); ok {
		lw := f.lineWidth()
		y -= lw / 2
		b.percentBase = append(b.percentBase, rect{0, y, f.plot.Dx(), y + lw})
	}
}

// percentBaseY is the pixel row of the price that Percent and Indexed measure from, in the price pane. There is
// none in the other modes, nor in an indicator's pane, which measures in its own values.
func (f *frame) percentBaseY() (int, bool) {
	if m := f.ps.Conv.Mode; f.gridSlot != 0 || m != scale.Percent && m != scale.Indexed {
		return 0, false
	}
	return f.px(f.ps.Y(f.ps.Conv.Base)), true
}

// seriesRects lays out the bars in batch's up, down, upBorder and downBorder, as the chart type
// draws them. The types that are a line have none, drawLine draws them. Point & figure has only the
// boxes that are too small for an X or an O, drawPF draws the others.
func (c *Chart) seriesRects(f *frame) {
	switch c.disp.typ {
	case HollowCandles:
		c.candleRects(f, true, true, true)
	case Bars:
		c.ohlcBarRects(f)
	case Columns:
		c.columnRects(f)
	case PointFigure:
		c.pfRects(f)
	case Line, LineMarkers, StepLine, Kagi, Area, Baseline:
		c.batch.clearSeries()
	default:
		c.candleRects(f, true, false, true)
	}
}

// lineWidth is the width of the grid, crosshair and price lines in device pixels.
func (f *frame) lineWidth() int { return max(1, int(math.Floor(f.ratio))) }

// px is v dp in whole device pixels, rounded as the browser does.
func (f *frame) px(v float64) int { return scale.Round(float64(v * f.ratio)) }

// priceAxis is the area right of the plot, in device pixels: the price pane's part of the price axis.
func (f *frame) priceAxis() image.Rectangle {
	return image.Rect(f.plot.Max.X, 0, f.size.X, f.plot.Max.Y)
}

// timeAxis is the area below the plot and the panes, in device pixels.
func (f *frame) timeAxis() image.Rectangle {
	return image.Rect(0, f.bottom(), f.plot.Max.X, f.size.Y)
}
