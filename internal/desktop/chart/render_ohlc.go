// Ported from TradingView Lightweight Charts, Apache-2.0, src/renderers/candlesticks-renderer.ts,
// src/renderers/bars-renderer.ts, src/renderers/optimal-bar-width.ts and
// src/helpers/canvas-helpers.ts.

package chart

import (
	"image/color"
	"math"

	"tradecraft/internal/desktop/chart/scale"
)

// candleRects fills the batch with candles, with Lightweight Charts' pixel rules: bodies and
// wicks in up and down, borders in upBorder and downBorder. Any of the three can be left out.
// The wick is in two pieces above and below the body. Without borders, one that is as wide as the body
// is one piece with it. With borders the body is what is inside them, and a hollow candle that closed
// at or above its open has none.
//
// On an inverted scale the library's wicks end a row earlier, at the high and at the low, and so do
// these.
//
// A bar that doesn't have all four prices is left out, as the library does with whitespace.
//
// A bar that a study colours (Study.BarColors) has its body, border and wick in that colour, in batch's
// colored and coloredBorder, as web/js/chart.js gives such a bar color, borderColor and wickColor. A hollow
// candle that closed at or above its open is filled then too, as the browser's colour fills its body.
//
// Lightweight Charts paints one bar after the other. Neighbours overlap where a body is wider than
// the bar spacing, from 2.5 to 3 dp and under 1 dp, and the later one is on top. Here each colour is painted at
// once: up, then down, then batch's upOver, then a study's colours. So a bar that the next one is
// partly over is left whole where that one is opaque and is painted later or has the same colour. Where a
// falling bar is under a rising one, what is over it goes into upOver. A bar is cut instead under one in a
// translucent colour, which an indicator can give, and where it has a study's colour itself and the next one has
// another. Cutting all of them took 2.3 rectangles for a candle at 0.66 dp, and this takes 1.5.
func (c *Chart) candleRects(f *frame, body, border, wick bool) {
	b := &c.batch
	b.clearSeries()
	if f.view.Spacing*f.ratio < 1 {
		c.mergedRects(f)
		return
	}
	d := &c.disp
	bodyW, wickW := scale.CandleWidths(f.view.Spacing, f.ratio)
	bw := f.lineWidth() // _calculateBorderWidth comes to this for its border of 1 dp
	hollow := d.typ == HollowCandles
	thin := body && wick && !border && wickW == bodyW
	bodyAt := func(i int) rect { // empty for a bar that is left out
		if !d.hasPrices(i) {
			return rect{}
		}
		y0, y1 := f.px(f.ps.Y(d.bars[i].Open)), f.px(f.ps.Y(d.bars[i].Close))
		x := f.px(f.view.X(float64(i))) - bodyW/2
		return rect{x, min(y0, y1), x + bodyW, max(y0, y1) + 1}
	}

	// paintOf is the colour of bar i: one that a study gives it, or none, and whether it rose.
	paintOf := func(i int) (p barPaint) {
		p.col = c.barCol(i)
		p.up = p.col == (color.NRGBA{}) && d.up(i)
		return p
	}
	wickEnd, borderEnd := math.MinInt, math.MinInt // where the previous bar's end on the right
	var before rect                                // the previous bar's body, or all of a thin one behind its wick
	var beforePaint barPaint
	next := []rect{bodyAt(f.dlo)}
	nextPaint := paintOf(f.dlo)
	for i := f.dlo; i <= f.dhi; i++ {
		r, paint, prev := next[0], nextPaint, before
		before = rect{}
		if i < f.dhi {
			next[0], nextPaint = bodyAt(i+1), paintOf(i+1)
		} else {
			next = nil
		}
		if r == (rect{}) {
			continue
		}
		over := next
		if border || !body {
			over = nil // borders and wicks each start where the previous bar's end
		}
		col := paint.col
		// upOver is painted after the falling bars, so one of those that comes next is cut out of it.
		overTop := over
		if nextPaint.opaque() {
			if nextPaint != (barPaint{}) {
				overTop = nil
			}
			if col == (color.NRGBA{}) || nextPaint == paint {
				over = nil
			}
		}
		dst, dstBorder := &b.up, &b.upBorder
		if !paint.up {
			dst, dstBorder = &b.down, &b.downBorder
		}
		if col != (color.NRGBA{}) {
			dst, dstBorder = colorGroup(&b.colored, col), colorGroup(&b.coloredBorder, col)
		}
		// Whether a part of this bar can be over a falling one.
		onFalling := !border && body && paint.up && prev != (rect{}) && beforePaint == (barPaint{})
		beforeSame := beforePaint == paint && paint.opaque()
		before, beforePaint = r, paint

		bar := d.bars[i]
		if body && !thin && !(hollow && bar.Close >= bar.Open && col == (color.NRGBA{})) {
			fill := r
			if border {
				fill = rect{r.x0 + bw, r.y0 + bw, r.x1 - bw, r.y1 - bw}
			}
			if fill.x0 < fill.x1 && fill.y0 < fill.y1 {
				*dst = appendUncovered(*dst, fill, over)
				if onFalling && fill.x0 < prev.x1 {
					b.upOver = appendUncovered(b.upOver, rect{fill.x0, fill.y0, min(fill.x1, prev.x1), fill.y1}, overTop)
				}
			}
		}
		if wick {
			x0 := f.px(f.view.X(float64(i))) - wickW/2
			x1 := x0 + wickW
			x0, wickEnd = min(max(x0, wickEnd), x1-1), x1
			y0, y1 := f.px(f.ps.Y(bar.High)), f.px(f.ps.Y(bar.Low))+1
			if y0 > y1 { // inverted
				y0, y1 = y1, y0
			}
			if thin { // from the high to the low, and what the body has left of a wick that is cut
				before = rect{x0, min(y0, r.y0), x1, max(y1, r.y1)}
				if r.x0 < x0 {
					left := rect{r.x0, r.y0, x0, r.y1}
					switch {
					case onFalling:
						b.upOver = appendUncovered(b.upOver, left, overTop)
					case beforeSame && left.within(prev): // the previous one's wick is there already
					default:
						*dst = appendUncovered(*dst, left, over)
					}
				}
				*dst = appendUncovered(*dst, before, over)
				continue
			}
			if y0 < r.y0 {
				*dst = appendUncovered(*dst, rect{x0, y0, x1, r.y0}, over)
			}
			if y1 > r.y1 {
				*dst = appendUncovered(*dst, rect{x0, r.y1, x1, y1}, over)
			}
		}
		if border {
			r.x0, borderEnd = min(max(r.x0, borderEnd), r.x1-1), r.x1
			if f.view.Spacing*f.ratio > float64(2*bw) {
				*dstBorder = hollowRects(*dstBorder, r, bw)
			} else {
				*dstBorder = append(*dstBorder, r)
			}
		}
	}
}

// barPaint is what a bar is painted in: the colour a study gives it, or the up or the down colour.
type barPaint struct {
	col color.NRGBA
	up  bool
}

// opaque is whether a bar painted in p hides what is under it. The up and down colours do.
func (p barPaint) opaque() bool { return p.col == (color.NRGBA{}) || p.col.A == 255 }

// within is whether all of r is in q.
func (r rect) within(q rect) bool {
	return r.x0 >= q.x0 && r.x1 <= q.x1 && r.y0 >= q.y0 && r.y1 <= q.y1
}

// hollowRects appends the four sides of body, bw thick, to dst (fillRectInnerBorder). Where they
// leave nothing open inside it appends the whole body.
//
// Like the original it doesn't make the top and bottom thinner for a body that is less than bw
// high, so a candle that closed where it opened has a line that is thicker than its ends at 2×.
func hollowRects(dst []rect, body rect, bw int) []rect {
	w, h := body.x1-body.x0, body.y1-body.y0
	x0, x1 := body.x0+bw, body.x1-bw // between the left and the right side
	if h < bw {
		x0, x1 = min(x0, x1), max(x0, x1)
		return append(dst,
			rect{body.x0, body.y0, x0, body.y1},
			rect{x0, body.y1 - bw, x1, body.y0 + bw},
			rect{x1, body.y0, body.x1, body.y1})
	}
	if w <= 2*bw || h <= 2*bw {
		return append(dst, body)
	}
	return append(dst,
		rect{body.x0, body.y0, x0, body.y1},
		rect{x1, body.y0, body.x1, body.y1},
		rect{x0, body.y0, x1, body.y0 + bw},
		rect{x0, body.y1 - bw, x1, body.y1})
}

// ohlcBarRects fills the batch with bars: a thin line from high to low (thinBars), a tick on its
// left at the open and one on its right at the close. Zoomed out there are no ticks. Those of
// neighbours overlap at many spacings and the later bar is on top, as in candleRects, which leaves out
// the same bars.
func (c *Chart) ohlcBarRects(f *frame) {
	b := &c.batch
	b.clearSeries()
	if f.view.Spacing*f.ratio < 1 {
		c.mergedRects(f)
		return
	}
	d := &c.disp
	line := f.lineWidth()
	width := max(line, int(math.Floor(f.view.Spacing*0.3*f.ratio))) // optimalBarWidth
	if width%2 != line%2 && width >= 2 {
		width--
	}
	half := line / 2
	side := (3*width + 1) / 2                      // how far the ticks reach: 1.5 widths, rounded up
	per, left := 1, half                           // rectangles for one bar, and how far they reach to the left
	if f.view.Spacing >= math.Floor(1.5*f.ratio) { // dp against device pixels, as in the original
		per, left = 3, side
	}

	// Each bar's rectangles, from left to right. Those of a bar that is left out are empty.
	b.ohlc = b.ohlc[:0]
	for i := f.dlo; i <= f.dhi; i++ {
		bar := d.bars[i]
		x := f.px(f.view.X(float64(i)))
		if !d.hasPrices(i) {
			for range per {
				b.ohlc = append(b.ohlc, rect{x0: x - left, x1: x - left})
			}
			continue
		}
		high, low := f.px(f.ps.Y(bar.High)), f.px(f.ps.Y(bar.Low))
		r := rect{x - half, min(high, low) - half, x - half + line, 0}
		r.y1 = max(max(high, low)+half, r.y0+line)
		if per == 1 {
			b.ohlc = append(b.ohlc, r)
			continue
		}
		tick := func(price float64) int { // its top, so that it stays within the line
			return min(max(r.y0, f.px(f.ps.Y(price))-half), r.y1-line)
		}
		open, cl := tick(bar.Open), tick(bar.Close)
		b.ohlc = append(b.ohlc, rect{x - side, open, r.x0, open + line}, r, rect{r.x1, cl, x + side + 1, cl + line})
	}

	end := 0 // of the rectangles of bars that start left of where this one ends
	for k := 0; k < len(b.ohlc); k += per {
		rs := b.ohlc[k : k+per]
		if rs[0].x0 == rs[0].x1 {
			continue
		}
		for end = max(end, k+per); end < len(b.ohlc) && b.ohlc[end].x0 < rs[per-1].x1; {
			end += per
		}
		dst := &b.up
		if !d.up(f.dlo + k/per) {
			dst = &b.down
		}
		if col := c.barCol(f.dlo + k/per); col != (color.NRGBA{}) {
			dst = colorGroup(&b.colored, col) // the library's bar color
		}
		for _, r := range rs {
			*dst = appendUncovered(*dst, r, b.ohlc[k+per:end])
		}
	}
}

// mergedRects draws several bars per device pixel column as one line from the highest high to the
// lowest low, without borders, whatever the type. It has the colour that the type gives a bar from
// the first open to the last close: for hollow candles that depends on the close before the
// column, not on the open (see display.from). The bars that don't have all four prices don't count. When a
// study colours the last of them, the line has that colour, which the library paints last.
func (c *Chart) mergedRects(f *frame) {
	d := &c.disp
	for i := f.dlo; i <= f.dhi; {
		x := f.px(f.view.X(float64(i)))
		high, low := math.Inf(-1), math.Inf(1)
		first, last := -1, -1 // of the bars that count
		for ; i <= f.dhi && f.px(f.view.X(float64(i))) == x; i++ {
			if !d.hasPrices(i) {
				continue
			}
			if first < 0 {
				first = i
			}
			last = i
			high, low = max(high, d.bars[i].High), min(low, d.bars[i].Low)
		}
		if first < 0 {
			continue
		}
		dst := &c.batch.up
		if d.bars[last].Close < d.from(first) {
			dst = &c.batch.down
		}
		if col := c.barCol(last); col != (color.NRGBA{}) {
			dst = colorGroup(&c.batch.colored, col)
		}
		y0, y1 := f.px(f.ps.Y(high)), f.px(f.ps.Y(low))
		*dst = append(*dst, rect{x, min(y0, y1), x + 1, max(y0, y1) + 1})
	}
}

// clearSeries empties the buffers the series is laid out in.
func (b *batch) clearSeries() {
	b.up, b.down, b.upBorder, b.downBorder = b.up[:0], b.down[:0], b.upBorder[:0], b.downBorder[:0]
	b.upOver, b.colored, b.coloredBorder = b.upOver[:0], b.colored[:0], b.coloredBorder[:0]
}

// colorGroup is where the rectangles in col go in groups, which gets a group for it if it has none. The
// pointer holds until the next call with the same groups.
func colorGroup(groups *[]colorRects, col color.NRGBA) *[]rect {
	gs := *groups
	for k := range gs {
		if gs[k].col == col {
			return &gs[k].rects
		}
	}
	n := len(gs)
	if n < cap(gs) {
		gs = gs[:n+1]
		gs[n].col, gs[n].rects = col, gs[n].rects[:0]
	} else {
		gs = append(gs, colorRects{col: col})
	}
	*groups = gs
	return &gs[n].rects
}

// appendUncovered appends the parts of r that none of over covers to dst, as rectangles that
// don't overlap.
func appendUncovered(dst []rect, r rect, over []rect) []rect {
	for k, o := range over {
		x0, y0, x1, y1 := max(r.x0, o.x0), max(r.y0, o.y0), min(r.x1, o.x1), min(r.y1, o.y1)
		if x0 >= x1 || y0 >= y1 {
			continue
		}
		rest := over[k+1:]
		if r.y0 < y0 {
			dst = appendUncovered(dst, rect{r.x0, r.y0, r.x1, y0}, rest)
		}
		if r.x0 < x0 {
			dst = appendUncovered(dst, rect{r.x0, y0, x0, y1}, rest)
		}
		if x1 < r.x1 {
			dst = appendUncovered(dst, rect{x1, y0, r.x1, y1}, rest)
		}
		if y1 < r.y1 {
			dst = appendUncovered(dst, rect{r.x0, y1, r.x1, r.y1}, rest)
		}
		return dst
	}
	return append(dst, r)
}
