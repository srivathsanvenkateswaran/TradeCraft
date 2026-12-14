// How the panes share the chart's height is ported from TradingView Lightweight Charts, Apache-2.0,
// src/gui/chart-widget.ts (_adjustSizeImpl) and src/gui/pane-separator.ts, with the stretch factors
// measured on tradingview.com.

package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"

	"tradecraft/internal/desktop/chart/scale"
)

// paneStretch is an indicator pane's share of the height for the price pane's 1. TradingView gives an
// indicator pane half the price pane's height (measurements file, "Indicator panes"); the browser version
// gives it 0.28 (web/js/chart.js setStretchFactor).
const paneStretch = 0.5

// paneMin is the least height of a pane, in dp: a drag of the line between two panes stops there (30.7), and a
// smaller window keeps every pane at least as high while it has room for that.
const paneMin = 30.0

// paneMinDecimals is the fewest decimals that an indicator pane's numbers have: Lightweight Charts' default price
// format, which the browser's indicator series keep. A share whose prices are whole has a MACD between them.
const paneMinDecimals = 2

// studyDecimals is how many decimals the numbers of a study in pane (Study.Pane) have, unless it has its own
// Precision: the symbol's, and in a pane of its own at least paneMinDecimals.
func (f *frame) studyDecimals(pane int) int {
	if pane == 0 {
		return f.decimals
	}
	return max(f.decimals, paneMinDecimals)
}

// paneFrame is an indicator pane in a frame: the pane below the price pane that shows the studies of one
// Study.Pane.
type paneFrame struct {
	pane  int             // the Study.Pane it shows
	owner string          // the ID of its first study, which its scale's settings go by (scalebuttons.go)
	rect  image.Rectangle // its plot, in device px at the chart's origin
	h     float64         // its height in dp
	ps    scale.PriceScale
	ticks []scale.PriceTick
	empty bool // none of its studies has a value in view: no scale, no ticks
	// Its numbers are those of its first study: volumes (Study.VolumeFormat), or with its Precision;
	// dec is the symbol's decimals, for a Precision of 0.
	volume         bool
	precision, dec int
}

// paneNumbers is the Study.Pane numbers above 0 that the studies have, from the smallest up. A study that
// is hidden, failed or pending keeps its pane, as on TradingView, where its legend row stays there. Numbers
// that no study has are closed up: the panes are shown one after the other in this order.
func (c *Chart) paneNumbers(dst []int) []int {
	dst = dst[:0]
	for i := range c.studies {
		if p := c.studies[i].Pane; p > 0 && !slices.Contains(dst, p) {
			dst = append(dst, p)
		}
	}
	for k := range c.compares {
		if p := c.comparePane(k); p > 0 {
			dst = append(dst, p)
		}
	}
	slices.Sort(dst)
	return dst
}

// paneHeights splits avail device pixels between the price pane and n indicator panes, which have stretch
// for the price pane's 1, as Lightweight Charts' ChartWidget does: each pane but the last gets its share
// rounded, and the last what is left, rounded up.
func paneHeights(dst []int, avail float64, n int, stretch float64) []int {
	dst = dst[:0]
	per := avail / (1 + stretch*float64(n))
	used := 0
	for i := range n + 1 {
		var h int
		switch {
		case i == n:
			h = int(math.Ceil(avail - float64(used)))
		case i == 0:
			h = int(math.Round(per))
		default:
			h = int(math.Round(per * stretch))
		}
		used += h
		dst = append(dst, h)
	}
	return dst
}

// weightedHeights is paneHeights with each pane's own share: avail device pixels split in the proportions of
// weights, the price pane's first, each but the last rounded and the last what is left, rounded up.
func weightedHeights(dst []int, avail float64, weights []float64) []int {
	dst = dst[:0]
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	used := 0
	for i, w := range weights {
		var h int
		if i == len(weights)-1 {
			h = int(math.Ceil(avail - float64(used)))
		} else {
			h = int(math.Round(avail * w / sum))
		}
		used += h
		dst = append(dst, h)
	}
	return dst
}

// keepLeast raises each of hs that is under least px to it, taking the room from the highest of the others, while
// they have it: no pane is lost in a window made smaller.
func keepLeast(hs []int, least int) {
	total := 0
	for _, h := range hs {
		total += h
	}
	if total < least*len(hs) {
		return
	}
	for i := range hs {
		for hs[i] < least {
			top := 0
			for j := range hs {
				if hs[j] > hs[top] {
					top = j
				}
			}
			take := min(least-hs[i], hs[top]-least)
			if take <= 0 {
				break
			}
			hs[i] += take
			hs[top] -= take
		}
	}
}

// paneOwnerOf is the owner of the indicator pane of Study.Pane num: its first study's ID, or "pane N" for a study
// without one (paneFrame.owner).
func (c *Chart) paneOwnerOf(num int) string {
	if k := num - comparePaneBase; k >= 0 && k < len(c.compares) {
		return comparePrefix + c.compares[k].Symbol
	}
	for i := range c.studies {
		if c.studies[i].Pane == num {
			if id := c.studies[i].ID; id != "" {
				return id
			}
			break
		}
	}
	return "pane " + strconv.Itoa(num)
}

// PaneOwners is the owner of each pane that PaneWeights returns, in the same order: "" for the price pane, and
// the uid of the indicator whose pane it is for the others.
func (c *Chart) PaneOwners() []string { return c.paneOwners() }

// paneOwners is the owners of the panes the chart has now, the price pane's "" first.
func (c *Chart) paneOwners() []string {
	own := []string{""}
	for _, num := range c.paneNums {
		own = append(own, c.paneOwnerOf(num))
	}
	return own
}

// followPanes puts the dragged shares in the order of the panes the chart has now: a pane that stays keeps its
// share, one that went is remembered, one that comes back gets its share again, and a new one gets the default
// share beside the price pane's (P: TradingView keeps the others' heights).
func (c *Chart) followPanes() {
	if c.paneW == nil {
		return
	}
	own := c.paneOwners()
	if slices.Equal(own, c.paneWOwn) {
		return
	}
	w0 := c.paneW[0]
	for i, o := range c.paneWOwn {
		if i > 0 && i < len(c.paneW) && !slices.Contains(own, o) && w0 > 0 {
			if c.paneWGone == nil {
				c.paneWGone = map[string]float64{}
			}
			c.paneWGone[o] = c.paneW[i] / w0
		}
	}
	w := []float64{w0}
	for _, o := range own[1:] {
		switch i := slices.Index(c.paneWOwn, o); {
		case i > 0 && i < len(c.paneW):
			w = append(w, c.paneW[i])
		case c.paneWGone[o] > 0:
			w = append(w, c.paneWGone[o]*w0)
		default:
			w = append(w, paneStretch*w0)
		}
	}
	c.paneW, c.paneWOwn = w, own
}

// paneHeightsNow is the heights of the price pane and n indicator panes in avail device pixels: the shares the
// user dragged them to (PaneWeights), or else the default ones.
func (c *Chart) paneHeightsNow(dst []int, avail float64, n int, f *frame) []int {
	c.followPanes()
	if len(c.paneW) != n+1 {
		c.paneW, c.paneWOwn = nil, nil // n + 1 owners always follow, so this is a list SetPaneWeights gave wrong
		dst = paneHeights(dst, avail, n, paneStretch)
	} else {
		dst = weightedHeights(dst, avail, c.paneW)
	}
	if n > 0 {
		keepLeast(dst, f.px(paneMin))
	}
	return dst
}

// PaneWeights is each pane's share of the height, the price pane's first: those of a drag of the line between
// panes, or the default ones (1, and paneStretch for each indicator pane).
func (c *Chart) PaneWeights() []float64 {
	c.followPanes()
	if c.paneW != nil {
		return slices.Clone(c.paneW)
	}
	w := []float64{1}
	for range c.paneNums {
		w = append(w, paneStretch)
	}
	return w
}

// SetPaneWeights gives the panes the chart has now these shares, the price pane's first; nil, or as many as
// there aren't panes, is the default ones. They last for the window's life, as a layout's heights do on
// TradingView (decision 26): another symbol has the same panes.
func (c *Chart) SetPaneWeights(w []float64) {
	c.paneW, c.paneWOwn = slices.Clone(w), nil
	if w != nil {
		c.paneWOwn = c.paneOwners()
	}
	c.modes.ver++
}

// separator is how many device pixel rows the line between two panes has: 1 dp, in whole pixels.
func (f *frame) separator() int { return f.lineWidth() }

// layoutPanes lays out the indicator panes of numbers below the price pane, each after a separator, in
// f.panes. heights are the price pane's and the panes', from paneHeights.
func (c *Chart) layoutPanes(f *frame, numbers, heights []int) {
	f.panes = c.paneBuf[:0]
	y := heights[0]
	for k, p := range numbers {
		y += f.separator()
		h := heights[k+1]
		f.panes = append(f.panes, paneFrame{pane: p, rect: image.Rect(0, y, f.plot.Dx(), y+h), h: float64(h) / f.ratio})
		y += h
	}
	c.paneBuf = f.panes
}

// paneScales fits each indicator pane's scale to its studies' values in view, which for a histogram
// include 0, with the price scale's margins: TradingView's Canvas › Margins hold for every pane. The panes
// measure in prices whatever the price pane's mode, unless a pane's own L has put it on a log scale, and a
// pane whose A is off keeps its range (scalebuttons.go).
func (c *Chart) paneScales(f *frame) {
	m := c.margins()
	for k := range f.panes {
		p := &f.panes[k]
		p.volume, p.precision, p.dec, p.owner = false, 0, f.studyDecimals(p.pane), c.paneOwnerOf(p.pane)
		for i := range c.studies {
			if c.studies[i].Pane == p.pane {
				p.volume, p.precision = c.studies[i].VolumeFormat, c.studies[i].Precision
				break
			}
		}
		if k := p.pane - comparePaneBase; k >= 0 && k < len(c.compares) {
			p.dec = c.cmp[k].dec // a compare's pane is in its own prices
		}
		minMove := scale.MinMove(p.dec) // the finest step that the labels can write
		switch {
		case p.volume:
			minMove = scale.MinMove(paneMinDecimals)
		case p.precision > 0:
			minMove = scale.MinMove(p.precision)
		}
		lo, hi := c.studySpan(f, p.pane, math.Inf(1), math.Inf(-1))
		p.empty = lo > hi
		var conv scale.Conv
		set := c.modes.panes[p.owner]
		if set != nil && set.log {
			conv.Mode = scale.Log
		}
		if set != nil && set.manual != nil {
			conv.Log = set.manualLog
			p.ps = scale.ManualPriceScale(p.h, *set.manual, conv, false)
		} else {
			p.ps = scale.NewPriceScaleIn(p.h, lo, hi, minMove, conv, false)
			if set != nil && set.fixed && !p.empty { // the range that A, turned off, keeps from here on
				r := p.ps.Range()
				set.manual, set.manualLog = &r, p.ps.Conv.Log
			}
		}
		p.ps.MarginTop, p.ps.MarginBot = m.Top, m.Bottom
		p.ticks = nil
		if p.empty {
			continue
		}
		p.ticks = p.ps.Ticks(fontSize, minMove)
		for i := range p.ticks {
			p.ticks[i].Label = p.label(p.ticks[i].Price)
		}
	}
	c.dropPaneScales(f.panes)
}

// label is v as the pane's axis prints it.
func (p *paneFrame) label(v float64) string { return studyLabel(p.volume, p.precision, p.dec, v) }

// inPane is f as it is for drawing in its indicator pane k, at the pane's origin: the plot is the pane's,
// with its scale and ticks, and nothing of the price pane's series.
func (f *frame) inPane(k int) frame {
	p := &f.panes[k]
	g := *f
	g.plot = image.Rect(0, 0, p.rect.Dx(), p.rect.Dy())
	g.plotH = p.h
	g.ps, g.ticks = p.ps, p.ticks
	g.volume, g.vs = false, scale.PriceScale{}
	g.lineIdx, g.tagIdx, g.volIdx = -1, -1, -1
	g.gridSlot = k + 1
	return g
}

// paneAxis is the part of the price axis next to indicator pane k, in device px.
func (f *frame) paneAxis(k int) image.Rectangle {
	r := f.panes[k].rect
	return image.Rect(r.Max.X, r.Min.Y, f.size.X, r.Max.Y)
}

// separators is the rows between the panes, across the plot and the price axis.
func (f *frame) separators(dst []rect) []rect {
	dst = dst[:0]
	top := f.plot.Max.Y
	for _, p := range f.panes {
		dst = append(dst, rect{0, top, f.size.X, p.rect.Min.Y})
		top = p.rect.Max.Y
	}
	return dst
}

// paneAt is the pane at device pixel row y: 0 for the price pane, k+1 for indicator pane k, or -1 on a
// separator or outside them.
func (f *frame) paneAt(y float32) int {
	if y >= 0 && y < float32(f.plot.Max.Y) {
		return 0
	}
	for k, p := range f.panes {
		if y >= float32(p.rect.Min.Y) && y < float32(p.rect.Max.Y) {
			return k + 1
		}
	}
	return -1
}

// paneTop and paneHeight are where pane i (as paneAt numbers it) starts, in device px, and how high it is
// in dp.
func (f *frame) paneTop(i int) int {
	if i <= 0 {
		return 0
	}
	return f.panes[i-1].rect.Min.Y
}

func (f *frame) paneHeight(i int) float64 {
	if i <= 0 {
		return f.plotH
	}
	return f.panes[i-1].h
}

// axisTag is a label on the price axis: where its middle is in its pane, in dp, its text and its fill.
type axisTag struct {
	y     float64
	label string
	col   color.NRGBA
	at    float64 // where its value is, in dp: y before the tag was moved into the pane or away from another
}

// paneTags appends to dst a tag with the last value in view of each line and histogram of the studies drawn
// in indicator pane k, in the colour the series has there. Dots have none, nor a series without a value in
// view, nor a pane without a scale, nor a value that is above or below the pane. A tag that is partly outside
// the pane is moved into it.
func (c *Chart) paneTags(f *frame, k int, dst []axisTag) []axisTag {
	p := &f.panes[k]
	if p.empty {
		return dst[:0]
	}
	dst = c.studyTags(f, p.pane, p.h, &p.ps, p, dst[:0])
	return c.compareTags(f, p.pane, p.h, &p.ps, p, dst)
}

// priceTags is paneTags for the price pane: tradingview.com has a tag for each line of an indicator there
// too (an EMA's, the three of Bollinger Bands), which the browser version doesn't. They are
// in the price scale's mode, as the last price is.
func (c *Chart) priceTags(f *frame, dst []axisTag) []axisTag {
	dst = c.studyTags(f, 0, f.plotH, &f.ps, nil, dst[:0])
	return c.compareTags(f, 0, f.plotH, &f.ps, nil, dst)
}

// studyTags appends the tags of the studies drawn in pane, which is h dp high and has the scale ps. p is
// the pane when it is an indicator pane, whose format the texts then have, and nil for the price pane.
func (c *Chart) studyTags(f *frame, pane int, h float64, ps *scale.PriceScale, p *paneFrame, dst []axisTag) []axisTag {
	for i := range c.studies {
		s := &c.studies[i]
		if !c.drawsOn(s, pane) {
			continue
		}
		for j := range s.Series {
			sr := &s.Series[j]
			if sr.Kind == DotsSeries {
				continue
			}
			for at := min(f.hi, len(sr.Values)-1); at >= f.lo; at-- {
				if v := sr.Values[at]; finite(v) {
					col := sr.Color
					if sr.Kind == HistogramSeries {
						col = sr.colorAt(at)
					}
					if py := ps.Y(v); py > -tagHalf && py < h+tagHalf {
						label := ""
						if p != nil {
							label = p.label(v)
						} else {
							label = ps.Conv.ValueLabel(v)
						}
						dst = append(dst, axisTag{y: intoPane(py, h), label: label, col: col, at: py})
					}
					break
				}
			}
		}
	}
	return dst
}

// spreadTags moves the tags that would overlap apart, as tradingview.com shows the tags of MACD's three
// values one above the other, and returns order, which it uses. One label stays where it is and the others
// go right above or below what is between them and it, each on the side its own place is on, which is
// PriceAxisWidget._fixLabelOverlap of Lightweight Charts v4 (src/gui/price-axis-widget.ts; v5 also moves
// the group back into the pane). The label that stays is the one at keep with below dp more under its
// row, which isn't one of tags: the last price, which was at keepAt before it was moved into the pane.
// With keep NaN it is the tag nearest above the middle of the pane, which is h dp high, or the highest
// tag when all are below the middle.
func spreadTags(tags []axisTag, order []int, keepAt, keep, below, h, gap float64) []int {
	order = order[:0]
	for i := range tags {
		order = append(order, i)
	}
	for i := 1; i < len(order); i++ { // a handful: sorted in place, by where they are, top first
		for j := i; j > 0 && tags[order[j]].at < tags[order[j-1]].at; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	// up and down are the first tag above and the first tag below the label that stays, in order.
	up, down := -1, 0
	lo, hi := keep, keep+below
	if math.IsNaN(keep) {
		if len(order) == 0 {
			return order
		}
		k := 0
		for i, o := range order {
			if tags[o].y <= h/2 {
				k = i
			}
		}
		lo, hi = tags[order[k]].y, tags[order[k]].y
		up, down = k-1, k+1
	} else {
		for i, o := range order {
			if tags[o].at <= keepAt {
				up, down = i, i+1
			}
		}
	}
	for i := up; i >= 0; i-- {
		t := &tags[order[i]]
		t.y = min(t.y, lo-gap)
		lo = t.y
	}
	for i := down; i < len(order); i++ {
		t := &tags[order[i]]
		t.y = max(t.y, hi+gap)
		hi = t.y
	}
	return order
}

// intoPane is where the middle of a tag at y goes in a pane h dp high: moved until all of it is next to
// the pane, if part of it is, as placeLabels does with the last price.
func intoPane(y, h float64) float64 {
	if y <= -tagHalf || y >= h+tagHalf {
		return y
	}
	return max(tagHalf, min(y, h-tagHalf))
}

// bottom is where the last pane ends and the time axis starts, in device px.
func (f *frame) bottom() int {
	if n := len(f.panes); n > 0 {
		return f.panes[n-1].rect.Max.Y
	}
	return f.plot.Max.Y
}
