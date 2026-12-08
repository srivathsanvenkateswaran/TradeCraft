// How the labels are kept next to the plot is ported from TradingView Lightweight Charts, Apache-2.0,
// src/gui/price-axis-widget.ts.

package chart

import (
	"image/color"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
)

// tagHeight is the height that the labels of the price axis are kept apart by, in dp. What is drawn
// is a little more, in whole device pixels (see tagRows).
const tagHeight = fontSize + 2*tagPadY

// SetClock sets the clock that the countdown to the last bar's close goes by. It is time.Now unless
// set.
func (c *Chart) SetClock(now func() time.Time) { c.now = now }

// lastPrice draws the last visible bar's close on the price axis, in that bar's colour, with the
// countdown under it, and its volume. Overlays on the main pane get no label, as in the browser.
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
		c.counting = true
		below = f.countdownHeight()
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Truncate(time.Second).Add(time.Second)})
	}
	price, volume = f.placeLabels(price, volume, below)
	if f.tagIdx >= 0 {
		c.priceTag(gtx, f, price, 0, f.ps.Conv.PriceLabel(c.disp.bars[f.tagIdx].Close), count, c.barColor(f, f.tagIdx))
	}
	if f.volIdx >= 0 {
		c.priceTag(gtx, f, volume, 0, scale.FormatVolume(c.disp.bars[f.volIdx].Volume), "", volCol)
	}
}

// countdown is the time until the last bar closes, for the row under the last price. There is none
// when the bar has closed, and when the chart doesn't show the last bar's price: it is scrolled back,
// or the price is above or below the plot. With the types that are rebuilt it is the raw bar's close
// that counts. Kagi and point & figure never have one, as on TradingView. Neither has a plot that is too
// low for both rows, where it would push the price out.
func (c *Chart) countdown(f *frame) (string, bool) {
	if c.disp.typ == Kagi || c.disp.typ == PointFigure || f.plot.Dy() < 2*f.tagRows(0) {
		return "", false
	}
	i := len(c.disp.bars) - 1
	if i < 0 || f.tagIdx != i || !f.labelShows(f.ps.Y(c.disp.bars[i].Close), f.countdownHeight()) {
		return "", false
	}
	return scale.Countdown(f.now, c.data.Bars[len(c.data.Bars)-1].Time, c.tf)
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
func (f *frame) countdownHeight() float64 { return float64(f.tagRows(0)) / f.ratio }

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
// never moved and is on top of them.
func (f *frame) placeLabels(price, volume, below float64) (p, v float64) {
	into := func(y, below float64) float64 {
		if !f.labelShows(y, below) {
			return y
		}
		if bottom := f.plotH - tagHalf - below; y > bottom {
			return bottom
		}
		return max(y, tagHalf)
	}
	p, v = into(price, below), into(volume, 0)
	if above, under := p-tagHeight, p+below+tagHeight; volume <= price && v > above {
		v = above
	} else if volume > price && v < under {
		v = under
	}
	return p, v
}
