// How the panes share the chart's height is ported from TradingView Lightweight Charts, Apache-2.0,
// src/gui/chart-widget.ts (_adjustSizeImpl) and src/gui/pane-separator.ts, with the stretch factors
// measured on tradingview.com.

package chart

import (
	"image"
	"image/color"
	"math"
	"slices"

	"tradecraft/internal/desktop/chart/scale"
)

// paneStretch is an indicator pane's share of the height for the price pane's 1. TradingView gives an
// indicator pane half the price pane's height (measurements file, "Indicator panes"); the browser version
// gives it 0.28 (web/js/chart.js setStretchFactor).
const paneStretch = 0.5

// paneMinMove is the price step of an indicator pane's scale: Lightweight Charts' default price format,
// precision 2, which the browser's indicator series keep.
const paneMinMove = 0.01

// paneFrame is an indicator pane in a frame: the pane below the price pane that shows the studies of one
// Study.Pane.
type paneFrame struct {
	pane   int             // the Study.Pane it shows
	rect   image.Rectangle // its plot, in device px at the chart's origin
	h      float64         // its height in dp
	ps     scale.PriceScale
	ticks  []scale.PriceTick
	empty  bool // none of its studies has a value in view: no scale, no ticks
	volume bool // its numbers are volumes (Study.VolumeFormat of its first study)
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
// include 0, with the price scale's margins. The panes measure in prices whatever the price pane's mode.
func (c *Chart) paneScales(f *frame) {
	for k := range f.panes {
		p := &f.panes[k]
		p.volume = false
		for i := range c.studies {
			if c.studies[i].Pane == p.pane {
				p.volume = c.studies[i].VolumeFormat
				break
			}
		}
		lo, hi := c.studySpan(f, p.pane, math.Inf(1), math.Inf(-1))
		p.empty = lo > hi
		p.ps = scale.NewPriceScale(p.h, lo, hi, paneMinMove)
		p.ticks = nil
		if p.empty {
			continue
		}
		p.ticks = p.ps.Ticks(fontSize, paneMinMove)
		if p.volume {
			for i := range p.ticks {
				p.ticks[i].Label = scale.FormatVolume(p.ticks[i].Price)
			}
		}
	}
}

// label is v as the pane's axis prints it.
func (p *paneFrame) label(v float64) string {
	if p.volume {
		return scale.FormatVolume(v)
	}
	return scale.FormatPrice(v)
}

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

// axisTag is a label on the price axis: where its middle is in its pane, in dp, its text and its colour.
type axisTag struct {
	y     float64
	label string
	col   color.NRGBA
}

// paneTags appends to dst a tag with the last value in view of each line and histogram of the studies drawn
// in indicator pane k, in the colour the series has there, as the browser's lastValueVisible for panes
// above 0. Dots have none, nor a series without a value in view, nor a pane without a scale. A tag that is
// partly outside the pane is moved into it.
func (c *Chart) paneTags(f *frame, k int, dst []axisTag) []axisTag {
	dst = dst[:0]
	p := &f.panes[k]
	if p.empty {
		return dst
	}
	for i := range c.studies {
		s := &c.studies[i]
		if !c.drawsOn(s, p.pane) {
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
					dst = append(dst, axisTag{intoPane(p.ps.Y(v), p.h), p.label(v), col})
					break
				}
			}
		}
	}
	return dst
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
