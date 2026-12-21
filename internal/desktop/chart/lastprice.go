// How the labels are kept next to the plot is ported from TradingView Lightweight Charts, Apache-2.0,
// src/gui/price-axis-widget.ts.

package chart

import (
	"image/color"
	"math"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/ta"
)

// tagHeight is the height of a label of the price axis in dp before it is rounded to whole device
// pixels (see tagRows). Labels are kept apart by what is drawn (tagGap).
const tagHeight = fontSize + 2*tagPadY

// tagGap is how far apart, in dp, the middles of two labels of the price axis are kept: what a label
// draws, in whole device pixels (tagRows), so that two of them touch and never overlap at any ratio.
// Moved by that much from a label, the next one's top is a whole number of device pixels from it.
func (f *frame) tagGap() float64 { return float64(f.tagRows(0)) / f.ratio }

// SetClock sets the clock that the countdown to the last bar's close goes by. It is time.Now unless
// set.
func (c *Chart) SetClock(now func() time.Time) { c.now = now }

// lastPrice draws the last visible bar's close on the price axis, in that bar's colour, with the
// countdown under it, its volume, and under them a tag for each line of the indicators on the price pane.
//
// While there is a countdown it asks for a frame at the next second.
func (c *Chart) lastPrice(gtx layout.Context, f *frame) {
	count, counting := c.countdown(f)
	price, volume, below := nan, nan, 0.0
	if f.tagIdx >= 0 {
		price = f.ps.Y(c.disp.bars[f.tagIdx].Close)
	}
	var volCol color.NRGBA
	if f.volIdx >= 0 {
		volume, volCol = c.volumeLabel(f)
	}
	if counting {
		below = f.countdownHeight()
		if !c.SymbolLabels { // the name chip doesn't tick
			c.counting = true
			c.askFrame(gtx, gtx.Now.Truncate(time.Second).Add(time.Second))
		}
	}
	// The indicators' tags and the volume's give way to the last price, and to each other.
	b := &c.batch
	b.tags = c.priceTags(f, b.tags)
	studies := len(b.tags)
	if f.volIdx >= 0 {
		b.tags = append(b.tags, axisTag{y: f.intoPlot(volume, 0), col: volCol, at: volume})
	}
	keep := f.intoPlot(price, below)
	b.order = spreadTags(b.tags, b.order, price, keep, below, f.plotH, f.tagGap())
	for _, t := range b.tags[:studies] {
		c.priceTag(gtx, f, t.y, 0, t.label, "", c.Theme.onBg(t.col))
	}
	if f.tagIdx >= 0 {
		c.priceTag(gtx, f, keep, 0, f.ps.Conv.PriceLabel(c.disp.bars[f.tagIdx].Close), count, c.lastValueColor(f, f.tagIdx))
	}
	if f.volIdx >= 0 {
		c.priceTag(gtx, f, b.tags[studies].y, 0, scale.FormatVolume(c.disp.bars[f.volIdx].Volume), "", volCol)
	}
}

// countdown is the time until the last bar closes, for the row under the last price. There is none
// when the bar has closed, and when the chart doesn't show the last bar's price: it is scrolled back,
// or the price is above or below the plot. With the types that are rebuilt it is the raw bar's close
// that counts. Kagi and point & figure never have one, as on TradingView. Neither has a plot that is too
// low for both rows, where it would push the price out.
//
// With SymbolLabels on the row has the series' symbol name instead, the chip that the labels of the compares
// have beside it, as long as the last price shows; it needs no frame at each second.
func (c *Chart) countdown(f *frame) (string, bool) {
	if c.disp.typ == Kagi || c.disp.typ == PointFigure || f.plot.Dy() < f.tagRows(0)+f.px(countdownRow) {
		return "", false
	}
	i := len(c.disp.bars) - 1
	if i < 0 || f.tagIdx != i || !f.labelShows(f.ps.Y(c.disp.bars[i].Close), f.countdownHeight()) {
		return "", false
	}
	if c.SymbolLabels && c.data != nil {
		if name := compareName(c.data.Symbol); name != "" {
			return name, true
		}
		return "", false // labels on and no name: nothing to say in the row
	}
	if c.replay != nil {
		return "", false
	}
	open := c.data.Bars[len(c.data.Bars)-1].Time
	if c.tf.Unit == "D" && c.tf.N > 1 {
		// A stock's bar of several days closes with the last session in it.
		end := ta.EarliestEndOf(c.data.Symbol, open, c.data.Tf)
		if at, ok := ta.CloseOf(c.data.Symbol, open, end); ok {
			end = at
		}
		return scale.CountdownTo(f.now, end)
	}
	return scale.Countdown(f.now, open, c.tf)
}

// countdownSize is the text that a countdown is measured as. It only changes with the countdown's
// form, so that the label and the axis keep their width while the seconds tick.
func countdownSize(s string) string { return zeros(s, '1') }

// countdownColor is what to draw the countdown with on a label of the colour bg: the price's colour at
// 75%. tradingview.com draws the price in #ffffff and the countdown in rgba(255, 255, 255, 0.75) (read
// from the fillStyle of its canvas; see the measurements file).
func countdownColor(bg color.NRGBA) color.NRGBA {
	text := contrast(bg)
	return theme.ForLinearBlend(theme.RGBA(text.R, text.G, text.B, 0.75), bg)
}

// countdownHeight is how much higher the last price's label is with a countdown, in dp.
func (f *frame) countdownHeight() float64 { return float64(f.px(countdownRow)) / f.ratio }

// volumeLabel is where the volume label would be, which is the top of the bar's column, in dp, and the
// column's colour.
func (c *Chart) volumeLabel(f *frame) (y float64, col color.NRGBA) {
	return f.vs.Y(c.disp.bars[f.volIdx].Volume), c.volumeColor(f.volIdx)
}

// tagHalf is how near to the plot's edge the middle of a label can be, in dp.
var tagHalf = math.Floor(tagHeight / 2)

// labelShows is whether any of a label at y with below dp more under its first row is next to the
// plot.
func (f *frame) labelShows(y, below float64) bool { return y > -tagHalf-below && y < f.plotH+tagHalf }

// placeLabels is where the labels with the last price and the volume go, as the middles of their first
// rows in dp, when they would be at price and volume. The label with the price has below dp more under
// its first row. NaN is for a label that isn't there.
//
// One that is partly above or below the plot is moved until all of it is next to it. After that the price
// stays where it is, and where the two would overlap the volume goes right above or below it, whichever
// side it is on. If there is no room left there, it goes over the plot's edge, where the axis cuts it off.
// This is TradingView's rule: PriceAxisWidget._fixLabelOverlap would move both. The crosshair's label is
// never moved and is on top of them. lastPrice does the same with the indicators' tags among them
// (spreadTags).
func (f *frame) placeLabels(price, volume, below float64) (p, v float64) {
	p, v = f.intoPlot(price, below), f.intoPlot(volume, 0)
	if math.IsNaN(price) || math.IsNaN(volume) {
		return p, v
	}
	tag := [1]axisTag{{y: v, at: volume}}
	var order [1]int
	spreadTags(tag[:], order[:0], price, p, below, f.plotH, f.tagGap())
	return p, tag[0].y
}

// intoPlot is where the middle of a label's first row goes when it would be at y, with below dp more
// under that row: one that is partly above or below the plot is moved until all of it is next to it.
func (f *frame) intoPlot(y, below float64) float64 {
	if !f.labelShows(y, below) {
		return y
	}
	if bottom := f.plotH - tagHalf - below; y > bottom {
		return bottom
	}
	return max(y, tagHalf)
}
