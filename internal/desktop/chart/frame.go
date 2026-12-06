// The axes' sizes are ported from TradingView Lightweight Charts, Apache-2.0,
// src/gui/time-axis-widget.ts, src/gui/price-axis-widget.ts, src/gui/chart-widget.ts,
// src/gui/internal-layout-sizes-hints.ts and
// src/renderers/price-axis-renderer-options-provider.ts.

package chart

import (
	"image"
	"math"

	"gioui.org/font"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart/scale"
)

// Axis sizes from Lightweight Charts' price-axis and time-axis widgets, in dp for the 11 px
// font web/js/chart.js sets.
const (
	fontSize     = scale.FontSize
	axisBorder   = 1.0
	axisTick     = 5.0                                             // tickLength
	axisPadInner = fontSize / 12.0 * axisTick                      // paddingInner and paddingOuter
	labelOffset  = 5.0                                             // Constants.LabelOffset
	tagPadY      = 2.5 / 12 * fontSize                             // price label paddingTop and paddingBottom
	crossPadY    = 2.0 / 12 * fontSize                             // what the crosshair's price label has on top of that
	timePadY     = 3.0 / 12 * fontSize                             // time axis paddingTop and paddingBottom
	timePadX     = 9.0 / 12 * fontSize                             // crosshair time label paddingHorizontal
	timeTextY    = axisBorder + axisTick + timePadY + fontSize/2.0 // the middle of the text
	timeBottom   = 4.0 / 12 * fontSize                             // labelBottomOffset
	textInset    = axisTick + axisPadInner                         // where a price label's text starts; a tick's is rounded to dp
	// axisShrink is how much narrower the labels must get before the price axis shrinks,
	// so it doesn't jitter by a pixel as prices change.
	axisShrink = 6
)

// timeAxisHeight is TimeAxisWidget.optimalHeight made even (suggestTimeScaleHeight), in dp at any
// ratio.
var timeAxisHeight = func() float64 {
	h := math.Ceil(axisBorder + axisTick + fontSize + 2*timePadY + timeBottom)
	return h + math.Mod(h, 2)
}()

// frame is one frame's scales: everything drawing needs, in dp unless noted.
type frame struct {
	ratio  float64
	size   image.Point     // device px
	plot   image.Rectangle // device px, at the chart's origin
	plotW  float64         // dp
	plotH  float64         // dp
	axisW  float64         // dp
	axisH  float64         // dp
	view   scale.View
	lo, hi int // bars the price scale fits (strict visible range)
	dlo    int // bars drawn (one more each side), dlo..dhi
	dhi    int

	ps      scale.PriceScale
	volume  bool             // whether the volume histogram shows
	vs      scale.PriceScale // its scale, zero when it doesn't
	minMove float64
	ticks   []scale.PriceTick
	labels  []scale.TimeLabel

	last    int     // index of the last bar
	lineIdx int     // the last bar that has a price, which the price line shows, or -1
	tagIdx  int     // the last one that isn't right of the plot, which the price tag shows, or -1
	hover   int     // hovered bar, -1 when the crosshair is off
	hoverY  float64 // crosshair y, dp
}

// compute works out the frame's scales. The price axis is as wide as its widest label, and
// the labels depend on the visible bars, which depend on the plot width: so compute lays out
// with last frame's width and lays out again only if the labels no longer fit. Layout skips it
// when preKey says nothing it reads has changed.
func (c *Chart) compute(gtx layout.Context) (frame, bool) {
	f := frame{ratio: float64(gtx.Metric.PxPerDp), size: gtx.Constraints.Max, hover: -1}
	c.ratio = f.ratio
	if c.data == nil || len(c.disp.bars) == 0 || f.ratio <= 0 {
		c.lastVisible = 0
		return f, false
	}
	if c.axisW == 0 {
		c.axisW = 60
	}
	// A new series is shown from its last 160 bars with the final plot width, so the reset
	// is redone if the axis width changes.
	fresh := c.fresh
	for pass := 0; pass < 2; pass++ {
		c.fresh = fresh
		if !c.computeScales(gtx, &f) {
			return f, false
		}
		need := c.priceAxisWidth(gtx, &f)
		if need > c.axisW || need < c.axisW-axisShrink {
			c.axisW = need
			continue
		}
		break
	}
	c.setHover(&f)
	return f, true
}

func (c *Chart) computeScales(gtx layout.Context, f *frame) bool {
	d := &c.disp
	n := len(d.bars)
	r := f.ratio
	f.axisW = float64(c.axisW)
	f.axisH = timeAxisHeight
	pw := f.size.X - int(math.Round(f.axisW*r))
	// ChartWidget rounds the last pane's height up to a whole device pixel.
	ph := int(math.Ceil(float64(f.size.Y) - f.axisH*r))
	if pw < 10 || ph < 10 {
		return false
	}
	f.plot = image.Rect(0, 0, pw, ph)
	f.plotW, f.plotH = float64(pw)/r, float64(ph)/r

	c.view.N = n
	held := c.hold.view == c.view
	c.view.SetWidth(f.plotW)
	if held { // a new plot width can move the view, but that isn't the user moving it
		c.hold.view = c.view
	}
	if c.fresh {
		c.view.Reset()
		c.fresh = false
	}
	f.view = c.view
	f.lo, f.hi = c.view.Visible()
	f.dlo, f.dhi = c.view.Drawn()
	f.last = n - 1
	c.lastVisible = max(0, f.hi-f.lo+1)
	if f.lo > f.hi {
		return false
	}

	// Autoscale on the bars in the strict visible range and the overlays there, as the price
	// scale does; drawing covers one bar more each side.
	f.volume = c.ShowVolume && !d.typ.PriceOnly()
	pmin, pmax := math.Inf(1), math.Inf(-1)
	vmax := 0.0
	for i := f.lo; i <= f.hi; i++ {
		if lo, hi := d.span(i); finite(lo) && finite(hi) {
			pmin, pmax = math.Min(pmin, lo), math.Max(pmax, hi)
		}
		vmax = math.Max(vmax, d.bars[i].Volume)
	}
	for _, l := range c.data.Lines {
		if !c.shows(l) {
			continue
		}
		for _, v := range l.Values[f.lo : f.hi+1] {
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				pmin, pmax = math.Min(pmin, v), math.Max(pmax, v)
			}
		}
	}
	if pmin > pmax { // none of the bars in view has a price
		return false
	}
	f.lineIdx, f.tagIdx = d.lastPriced(n-1), d.lastPriced(f.hi)
	last := 1.0 // what web/js/chart.js takes without a price
	if f.lineIdx >= 0 {
		last = d.bars[f.lineIdx].Close
	}
	f.minMove = scale.MinMove(scale.Precision(last))
	f.ps = scale.NewPriceScale(f.plotH, pmin, pmax, f.minMove)
	f.vs = scale.PriceScale{}
	if f.volume {
		f.vs = scale.NewVolumeScale(f.plotH, vmax)
	}
	f.ticks = f.ps.Ticks(fontSize, f.minMove)
	f.labels = scale.Labels(c.view, &c.marks, d.times, fontSize, c.data.Time)
	return true
}

// setHover puts the crosshair of f where the pointer is. It is the only part of a frame that
// depends on the pointer.
func (c *Chart) setHover(f *frame) {
	f.hover, f.hoverY = -1, 0
	if !c.hovering {
		return
	}
	x, y := float64(c.hover.X)/f.ratio, float64(c.hover.Y)/f.ratio
	if x >= 0 && x < f.plotW && y >= 0 && y < f.plotH {
		f.hover = max(0, min(f.view.IndexAt(x), f.last))
		f.hoverY = y
	}
}

// shows is whether the overlay l can be drawn: it has a value for each display bar.
func (c *Chart) shows(l Overlay) bool { return len(l.Values) == len(c.disp.bars) }

// priceAxisWidth is PriceAxisWidget.optimalWidth in dp: the widest of the first and last tick
// labels, the price tag and the crosshair label at the top and bottom of the pane, plus the
// axis' border, tick and paddings, made even.
func (c *Chart) priceAxisWidth(gtx layout.Context, f *frame) int {
	var labels []string
	if len(f.ticks) > 0 {
		labels = append(labels, scale.FormatPrice(f.ticks[0].Price), scale.FormatPrice(f.ticks[len(f.ticks)-1].Price))
	}
	if f.tagIdx >= 0 {
		labels = append(labels, scale.FormatPrice(c.disp.bars[f.tagIdx].Close))
	}
	top, bot := f.ps.Price(1), f.ps.Price(f.plotH-2)
	labels = append(labels,
		scale.FormatPrice(math.Floor(math.Min(top, bot))+0.11111111111111),
		scale.FormatPrice(math.Ceil(math.Max(top, bot))-0.11111111111111))
	w := 0.0
	for _, s := range labels {
		w = math.Max(w, float64(c.measure(gtx, s, font.Normal).X)/f.ratio)
	}
	if w == 0 {
		w = 34 // DefaultOptimalWidth
	}
	res := int(math.Ceil(axisBorder + axisTick + 2*axisPadInner + labelOffset + w))
	return res + res%2 // suggestPriceScaleWidth
}
