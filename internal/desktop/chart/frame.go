// The axes' sizes are ported from TradingView Lightweight Charts, Apache-2.0,
// src/gui/time-axis-widget.ts, src/gui/price-axis-widget.ts, src/gui/chart-widget.ts,
// src/gui/internal-layout-sizes-hints.ts and
// src/renderers/price-axis-renderer-options-provider.ts.

package chart

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// The axes' sizes in dp. The time axis' are Lightweight Charts' for TradingView's 12 px text, and so are the
// price labels' heights; the price axis' widths are as measured on tradingview.com (measurements file, section
// 29.1), which has less room at a label's sides than the library.
const (
	fontSize     = scale.FontSize
	axisBorder   = 1.0                                             // a line's width that stays free next to the plot
	textInset    = axisBorder + 8                                  // where a price label's text starts
	tagPadRight  = 5.0                                             // from a price label's text to its right edge
	labelOffset  = 5.0                                             // from the widest label to the axis' right edge
	tagPadY      = 2.5 / 12 * fontSize                             // price label paddingTop and paddingBottom
	crossPadY    = 2.0 / 12 * fontSize                             // what the crosshair's price label has on top of that
	countdownRow = 14.0                                            // how much further down than the price the countdown is
	timeTick     = 5.0                                             // tickLength
	timePadY     = 3.0 / 12 * fontSize                             // time axis paddingTop and paddingBottom
	timePadX     = 9.0 / 12 * fontSize                             // crosshair time label paddingHorizontal
	timeBottom   = 4.0 / 12 * fontSize                             // labelBottomOffset
	timeTextY    = axisBorder + timeTick + timePadY + fontSize/2.0 // the middle of the text
	// axisShrink is how much narrower the labels must get before the price axis shrinks,
	// so it doesn't jitter by a pixel as prices change.
	axisShrink = 6
)

// timeAxisHeight is TimeAxisWidget.optimalHeight made even (suggestTimeScaleHeight), in dp at any
// ratio.
var timeAxisHeight = func() float64 {
	h := math.Ceil(axisBorder + timeTick + fontSize + 2*timePadY + timeBottom)
	return h + math.Mod(h, 2)
}()

// frame is one frame's scales: everything drawing needs, in dp unless noted.
type frame struct {
	now    time.Time // by the chart's clock, for the countdown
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
	// decimals is the symbol's price precision (Chart.priceDecimals); minMove is 10^-decimals.
	decimals int
	ticks    []scale.PriceTick
	labels   []scale.TimeLabel

	last    int     // index of the last bar
	lineIdx int     // the last bar that has a price, which the price line shows, or -1
	tagIdx  int     // the last one that isn't right of the plot, which the price tag shows, or -1
	volIdx  int     // the last one of those that has a volume, which the volume label shows, or -1
	hover   int     // hovered bar, -1 when the crosshair is off, and the last one when the crosshair is right of it
	cross   int     // the bar the crosshair is on, which can be one to come (Chart.axisTimes)
	hoverY  float64 // crosshair y, dp from the top of the hovered pane
	// hoverPane is the pane the crosshair's horizontal line is in: 0 for the price pane, k+1 for panes[k].
	hoverPane int
	// syncOn is whether a synced crosshair (ShowCrosshairAt) is drawn, while the chart's own isn't: at display
	// bar synced, which can be one to come, with its horizontal line at syncY in the price pane when syncPrice.
	syncOn    bool
	synced    int
	syncY     float64
	syncPrice bool

	// panes are the indicator panes under the price pane, whose plot is plot.
	panes []paneFrame
	// gridSlot is which of the grid's column images drawGrid uses: 0 for the price pane, k+1 for panes[k].
	gridSlot int
	// left is the scale of the compares on a price scale of their own, on the left axis, with its ticks; zero
	// without one.
	left      scale.PriceScale
	leftTicks []scale.PriceTick
	// cut is how many of a study's values are drawn in replay, 0 for all (Chart.valuesEnd).
	cut int
	// wholeLines is BatchPaths: a line is one path (see fillPieces).
	wholeLines bool
}

// compute works out the frame's scales. The price axis is as wide as its widest label, and
// the labels depend on the visible bars, which depend on the plot width: so compute lays out
// with last frame's width and lays out again only if the labels no longer fit. After the first
// time the axis only gets wider, so that this ends. In Percent and Indexed another first bar changes
// every label, and it can take a few rounds. Layout skips it when preKey says nothing it reads has
// changed.
func (c *Chart) compute(gtx layout.Context) (frame, bool) {
	f := frame{now: c.now(), ratio: float64(gtx.Metric.PxPerDp), size: gtx.Constraints.Max, hover: -1, wholeLines: c.BatchPaths}
	c.ratio = f.ratio
	if c.status = c.dataStatus(); c.status == Ready && f.ratio <= 0 {
		c.status = TooSmall
	}
	if c.status != Ready {
		c.lastVisible = 0
		return f, false
	}
	// The kept width can be more than there is room for now, from a wider window or from longer labels.
	// Then the labels aren't measured below, so start again.
	if c.axisW == 0 || f.plotWidth(c.axisW) < minPlot {
		c.axisW = 60
	}
	// A view set up for the first plot width is set up again if the axis width changes. So is fitting the view to the plot: one that is only there
	// until the axis has its width must not leave its limits on the view.
	fresh, home, ranged, view, hold := c.fresh, c.home, c.ranged, c.view, c.hold
	for pass := 0; pass < 5; pass++ {
		c.fresh, c.home, c.ranged, c.view, c.hold = fresh, home, ranged, view, hold
		if c.status = c.computeScales(gtx, &f); c.status != Ready {
			return f, false
		}
		need := c.priceAxisWidth(gtx, &f)
		if need > c.axisW || pass == 0 && need < c.axisW-axisShrink {
			c.axisW = need
			continue
		}
		break
	}
	if !c.auto && c.manual == nil {
		c.freeze(&f)
	}
	c.setHover(&f)
	return f, true
}

// minPlot is the smallest plot that is drawn, in device pixels each way.
const minPlot = 10

// plotWidth is how wide the plot is next to a price axis of axisW dp, in device pixels.
func (f *frame) plotWidth(axisW int) int { return f.size.X - int(math.Round(float64(axisW)*f.ratio)) }

// computeScales works out f's scales with the price axis c.axisW wide. It says why when there is
// nothing to draw: TooSmall or NoPrices.
func (c *Chart) computeScales(gtx layout.Context, f *frame) Status {
	d := &c.disp
	n := len(d.bars)
	r := f.ratio
	f.axisW = float64(c.axisW)
	f.axisH = timeAxisHeight
	pw := f.plotWidth(c.axisW)
	// The panes share what the time axis leaves, less a separator above each indicator pane. ChartWidget
	// rounds the last pane's height up to a whole device pixel.
	c.paneNums = c.paneNumbers(c.paneNums)
	panes := len(c.paneNums)
	avail := float64(f.size.Y) - f.axisH*r - float64(panes*f.separator())
	c.paneHs = c.paneHeightsNow(c.paneHs, avail, panes, f)
	ph := c.paneHs[0]
	f.plot, f.panes = image.Rectangle{}, nil
	if pw < minPlot || ph < minPlot {
		return TooSmall
	}
	f.plot = image.Rect(0, 0, pw, ph)
	f.plotW, f.plotH = float64(pw)/r, float64(ph)/r
	c.layoutPanes(f, c.paneNums, c.paneHs)

	c.view.N = n
	held := c.hold.view == c.view
	offset := c.view.RightOffset
	c.view.SetWidth(f.plotW)
	if held { // a new plot width can move the view, but that isn't the user moving it
		c.hold.view = c.view
	}
	if c.fresh {
		// A view scrolled further back than the new series has bars would show its first two.
		if c.home || c.view.RightOffset > offset {
			c.view.RestoreDefault()
		}
		c.fresh, c.home = false, false
	}
	// A range waits for the bars it was asked for, while those are still being made (ReplaceSeries).
	if c.ranged.on && !c.rebuilding() {
		c.showRange()
		c.ranged = timeRange{}
	}
	f.view = c.view
	f.cut = c.valuesEnd()
	f.lo, f.hi = c.view.Visible()
	f.dlo, f.dhi = c.view.Drawn()
	f.last = n - 1
	c.lastVisible = max(0, f.hi-f.lo+1)
	if f.lo > f.hi {
		return NoPrices
	}
	c.compareFrame(f)

	// Autoscale on the bars in the strict visible range and the studies' values there, as the price
	// scale does; drawing covers one bar more each side.
	f.volume = c.ShowVolume && !d.typ.PriceOnly()
	pmin, pmax := math.Inf(1), math.Inf(-1)
	vmax := 0.0
	for i := f.lo; i <= f.hi; i++ {
		if lo, hi := d.span(i); finite(lo) && finite(hi) {
			pmin, pmax = math.Min(pmin, lo), math.Max(pmax, hi)
		}
		if v := d.bars[i].Volume; finite(v) {
			vmax = max(vmax, v)
		}
	}
	pmin, pmax = c.studySpan(f, 0, pmin, pmax)
	c.placeMarks()
	c.syncProfiles()
	if pmin > pmax { // none of the bars in view has a price
		return NoPrices
	}
	f.lineIdx, f.tagIdx = d.lastPriced(n-1), d.lastPriced(f.hi)
	f.decimals = c.priceDecimals()
	f.minMove = scale.MinMove(f.decimals)
	manual := false
	if conv := c.conv(f); c.manual != nil && conv.Mode == c.mode {
		conv.Log = c.manualLog
		f.ps = scale.ManualPriceScale(f.plotH, *c.manual, conv, c.inverted)
		manual = true
	} else {
		f.ps = scale.NewPriceScaleIn(f.plotH, pmin, pmax, f.minMove, conv, c.inverted)
	}
	m := c.margins()
	f.ps.MarginTop, f.ps.MarginBot = m.Top, m.Bottom
	c.markerScaleMargins(f, manual)
	f.vs, f.volIdx = scale.PriceScale{}, -1
	if f.volume {
		f.vs = scale.NewVolumeScale(f.plotH, vmax)
		f.volIdx = f.hi
		for f.volIdx >= 0 && !finite(d.bars[f.volIdx].Volume) {
			f.volIdx--
		}
	}
	f.ticks = f.ps.Ticks(fontSize, f.minMove)
	c.leftScale(f)
	c.paneScales(f)
	f.labels = scale.Labels(c.view, &c.marks, c.axisTimes(), c.data.Time)
	return Ready
}

// conv is the mode the frame is drawn in. Percent and Indexed measure from the open of the first
// bar in view that has one, as TradingView's main series does (its firstValue; measurements 31.5), where
// Lightweight Charts takes the close. On the types whose bars are built (Heikin Ashi, Renko and the others)
// it is the displayed bar's open (P). Without such a bar, or when the open is 0, there is nothing to measure
// from and the frame shows prices.
func (c *Chart) conv(f *frame) scale.Conv {
	if c.mode != scale.Percent && c.mode != scale.Indexed {
		return scale.Conv{Mode: c.mode, Fixed: true, Decimals: f.decimals}
	}
	if base, ok := c.baseIn(f.lo, f.hi); ok {
		return scale.Conv{Mode: c.mode, Base: base, Fixed: true, Decimals: f.decimals}
	}
	return scale.Conv{Fixed: true, Decimals: f.decimals}
}

// baseIn is what Percent and Indexed measure from with the bars lo to hi in view: the open of the first
// of them that has one, false when there is none or it is 0.
func (c *Chart) baseIn(lo, hi int) (float64, bool) {
	lo, hi = max(lo, 0), min(hi, len(c.disp.bars)-1)
	for i := lo; i <= hi; i++ {
		b := c.disp.bars[i]
		if !finite(b.Open) {
			continue
		}
		return b.Open, b.Open != 0
	}
	return 0, false
}

// Decimals is how many decimals the chart writes the symbol's prices with, and 2 without bars.
func (c *Chart) Decimals() int {
	if c.data == nil {
		return 2
	}
	return c.priceDecimals()
}

// priceDecimals is how many decimals the symbol's prices are written with: as many as they have, as far as the
// bars say, and by the size of the last one otherwise.
func (c *Chart) priceDecimals() int {
	if c.decVer != c.dataVer {
		c.decVer = c.dataVer
		c.dec, c.decOK = series.Decimals(c.data.Symbol, c.data.Bars)
	}
	if c.decOK {
		return c.dec
	}
	last := 1.0 // what web/js/chart.js takes without a price
	if i := c.disp.lastPriced(len(c.disp.bars) - 1); i >= 0 {
		last = c.disp.bars[i].Close
	}
	return scale.Precision(last)
}

// setHover puts the crosshair of f where the pointer is. It is the only part of a frame that
// depends on the pointer. The crosshair is on in any pane, and its horizontal line is in that one. While
// the plot is dragged it stays on at the edge of the pane the drag started in
// (PaneWidget._setCrosshairPosition).
func (c *Chart) setHover(f *frame) {
	c.ownHover(f)
	c.setSynced(f)
}

// ownHover is setHover for the chart's own pointer.
func (c *Chart) ownHover(f *frame) {
	f.hover, f.hoverY, f.hoverPane = -1, 0, -1
	if !c.hovering {
		return
	}
	x := float64(c.hover.X) / f.ratio
	pane := f.paneAt(c.hover.Y)
	if c.dragging {
		pane = min(c.dragPane, len(f.panes))
	}
	if pane < 0 {
		return
	}
	y, h := (float64(c.hover.Y)-float64(f.paneTop(pane)))/f.ratio, f.paneHeight(pane)
	if c.dragging {
		x, y = max(0, min(x, f.plotW-1)), max(0, min(y, h-1))
	}
	if x >= 0 && x < f.plotW && y >= 0 && y < h {
		f.cross = max(0, min(f.view.IndexAt(x), f.last+len(c.future)))
		f.hover = min(f.cross, f.last)
		f.hoverY, f.hoverPane = y, pane
	}
}

// priceAxisWidth is PriceAxisWidget.optimalWidth in dp: the widest of the first and last tick
// labels, the labels with the last price, the countdown and the volume, and the crosshair's label at
// the top and bottom of the pane, of the price pane and of every indicator pane, which share the axis'
// width (ChartWidget's _adjustSizeImpl), and the room beside them, made even. The bold labels are measured as
// the others, as on tradingview.com, where they reach into that room.
func (c *Chart) priceAxisWidth(gtx layout.Context, f *frame) int {
	var labels []string
	if len(f.ticks) > 0 {
		labels = append(labels, f.ticks[0].Label, f.ticks[len(f.ticks)-1].Label)
	}
	if f.tagIdx >= 0 {
		labels = append(labels, f.ps.Conv.PriceLabel(c.disp.bars[f.tagIdx].Close))
	}
	if s, ok := c.countdown(f); ok {
		labels = append(labels, countdownSize(s))
	}
	if f.volIdx >= 0 {
		labels = append(labels, scale.FormatVolume(c.disp.bars[f.volIdx].Volume))
	}
	top, bot := f.ps.Price(1), f.ps.Price(f.plotH-2)
	labels = append(labels,
		f.ps.Conv.PriceLabel(math.Floor(math.Min(top, bot))+0.11111111111111),
		f.ps.Conv.PriceLabel(math.Ceil(math.Max(top, bot))-0.11111111111111))
	c.batch.tags = c.priceTags(f, c.batch.tags)
	for _, t := range c.batch.tags {
		labels = append(labels, t.label)
	}
	for k := range f.panes {
		p := &f.panes[k]
		if len(p.ticks) > 0 {
			labels = append(labels, p.ticks[0].Label, p.ticks[len(p.ticks)-1].Label)
		}
		c.batch.tags = c.paneTags(f, k, c.batch.tags)
		for _, t := range c.batch.tags {
			labels = append(labels, t.label)
		}
		if !p.empty {
			top, bot := p.ps.Price(1), p.ps.Price(p.h-2)
			labels = append(labels, p.label(math.Floor(math.Min(top, bot))+0.11111111111111), p.label(math.Ceil(math.Max(top, bot))-0.11111111111111))
		}
	}
	w := 0.0
	for _, s := range labels {
		w = math.Max(w, c.tagTextWidth(gtx, f, s))
	}
	if w == 0 {
		w = 34 // DefaultOptimalWidth
	}
	res := int(textInset + math.Ceil(w) + tagPadRight + labelOffset)
	return res + res%2 // suggestPriceScaleWidth
}
