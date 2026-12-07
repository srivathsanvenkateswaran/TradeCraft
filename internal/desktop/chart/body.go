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
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
)

// preKey is everything a frame's scales and body come from, except the pointer, the price axis'
// width and the clock, of which only the countdown's form counts. Whatever compute or drawBody
// reads has to be in here or bump Chart.dataVer when it changes, or the chart goes on showing the
// old body. The shaper is neither: it is set once, in New.
type preKey struct {
	data     uint64 // Chart.dataVer, for all of data and disp
	view     scale.View
	size     image.Point
	ratio    float32 // device pixels per dp
	ratioSp  float32 // device pixels per sp, which the text is sized in
	locale   system.Locale
	theme    Theme
	typ      Type
	conv     scale.Conv // without its base, which comes from data and view
	inverted bool
	auto     bool
	manual   scale.Range // zero without one; conv.Log is its formula
	volume   bool
	batch    bool // BatchPaths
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
		data:     c.dataVer,
		view:     c.view,
		size:     gtx.Constraints.Max,
		ratio:    gtx.Metric.PxPerDp,
		ratioSp:  gtx.Metric.PxPerSp,
		locale:   gtx.Locale,
		theme:    c.Theme,
		typ:      c.disp.typ,
		conv:     scale.Conv{Mode: c.mode, Log: c.manualLog},
		inverted: c.inverted,
		auto:     c.auto,
		volume:   c.ShowVolume,
		batch:    c.BatchPaths,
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
	if c.lastOK && settled && !c.fresh && c.preKey(gtx) == c.lastPre {
		c.setHover(&c.last)
		return true
	}
	c.scaleBuilds++
	c.last, c.lastOK = c.compute(gtx)
	c.lastPre = c.preKey(gtx) // after compute, which fits the view to the plot
	return c.lastOK
}

// addBody adds the body for the frame in c.last to gtx.Ops, recording it again if it changed.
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
		c.drawBody(rec, &c.last)
		c.bodyCall = m.Stop()
		c.bodyKey, c.bodyOK = k, true
		c.bodyBuilds++
	}
	c.bodyCall.Add(gtx.Ops)
}

// drawBody draws the part of the chart that stays as it is while the pointer moves and the countdown
// ticks: grid, series, price line, volume, overlay lines, and both axes' borders and labels. It must
// not add input ops, or use anything that preKey doesn't cover.
func (c *Chart) drawBody(gtx layout.Context, f *frame) {
	ops := gtx.Ops
	lw := f.lineWidth()
	b := &c.batch

	// ---- plot ----
	pc := clip.Rect(f.plot).Push(ops)
	b.grid = b.grid[:0]
	for _, t := range f.ticks {
		y := f.px(t.Y) - lw/2
		b.grid = append(b.grid, rect{0, y, f.plot.Dx(), y + lw})
	}
	for _, l := range f.labels {
		x := f.px(l.X) - lw/2
		b.grid = append(b.grid, rect{x, 0, x + lw, f.plot.Dy()})
	}
	c.fillRects(ops, b.grid, c.Theme.onBg(c.Theme.Grid))

	c.percentBaseLine(f)
	c.fillRects(ops, b.percentBase, c.Theme.PercentBase)

	// From here on the order is the one in which web/js/chart.js adds its series, as Lightweight
	// Charts draws them: the main series with its price line, volume, the overlays.
	c.seriesRects(f)
	c.fillRects(ops, b.up, c.Theme.Up)
	c.fillRects(ops, b.down, c.Theme.Down)
	c.fillRects(ops, b.upBorder, c.Theme.Up)
	c.fillRects(ops, b.downBorder, c.Theme.Down)
	c.drawLine(ops, f)
	c.drawPF(ops, f)

	// The dashed price line follows the last bar (priceLineSource: LastBar), in its colour.
	b.dash = b.dash[:0]
	if f.lineIdx >= 0 {
		y := f.px(f.ps.Y(c.disp.bars[f.lineIdx].Close))
		b.dash = c.dashedH(b.dash, 0, f.plot.Dx(), y-lw/2, lw, dash.Dashed(float64(lw)))
		c.fillRects(ops, b.dash, c.barColor(f, f.lineIdx))
	}

	c.drawVolume(ops, f)
	for _, l := range c.data.Lines {
		if c.shows(l) {
			c.strokeLine(ops, f, l)
		}
	}
	pc.Pop()

	// ---- price axis ----
	ax := f.plot.Max.X
	priceBorder, timeBorder := f.axisBorders()
	paint.FillShape(ops, c.Theme.Border, clip.Rect(priceBorder).Op())
	ac := clip.Rect(f.priceAxis()).Push(ops)
	tx := ax + f.px(float64(scale.Round(textInset)))
	for _, t := range f.ticks {
		y := float64(t.Y*f.ratio) + c.inkMiddle(gtx, t.Label, c.Theme.SmallWeight)
		c.axisText(gtx, t.Label, c.Theme.Text, c.Theme.SmallWeight, tx, scale.Round(y))
	}
	ac.Pop()

	// ---- time axis ----
	ay := f.plot.Max.Y
	paint.FillShape(ops, c.Theme.Border, clip.Rect(timeBorder).Op())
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
// percentBase. It is
// ported from TradingView Lightweight Charts, Apache-2.0,
// src/views/pane/series-horizontal-base-line-pane-view.ts, whose defaults web/js/chart.js leaves as
// they are. In the other modes there is none.
func (c *Chart) percentBaseLine(f *frame) {
	b := &c.batch
	b.percentBase = b.percentBase[:0]
	if m := f.ps.Conv.Mode; m == scale.Percent || m == scale.Indexed {
		lw := f.lineWidth()
		y := f.px(f.ps.Y(f.ps.Conv.Base)) - lw/2
		b.percentBase = append(b.percentBase, rect{0, y, f.plot.Dx(), y + lw})
	}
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

// lineWidth is the width of the grid, crosshair, price and border lines in device pixels.
func (f *frame) lineWidth() int { return max(1, int(math.Floor(f.ratio))) }

// px is v dp in whole device pixels, rounded as the browser does.
func (f *frame) px(v float64) int { return scale.Round(float64(v * f.ratio)) }

// axisBorders is the line between the plot and each axis, in device pixels. The one above the
// time axis stops where the two meet: Lightweight Charts' TimeAxisWidget draws it across its own
// width, and the PriceAxisStub below the price axis only a square in its corner.
func (f *frame) axisBorders() (price, time image.Rectangle) {
	lw := f.lineWidth()
	ax, ay := f.plot.Max.X, f.plot.Max.Y
	return image.Rect(ax, 0, ax+lw, ay), image.Rect(0, ay, ax+lw, ay+lw)
}

// priceAxis is the area right of the plot, in device pixels.
func (f *frame) priceAxis() image.Rectangle {
	return image.Rect(f.plot.Max.X, 0, f.size.X, f.plot.Max.Y)
}

// timeAxis is the area below the plot, in device pixels.
func (f *frame) timeAxis() image.Rectangle {
	return image.Rect(0, f.plot.Max.Y, f.plot.Max.X, f.size.Y)
}
