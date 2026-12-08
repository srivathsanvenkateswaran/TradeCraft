// Markers are ported from TradingView Lightweight Charts v5.2.1, Apache-2.0, src/plugins/series-markers/
// (utils.ts, pane-view.ts, primitive.ts, renderer.ts, series-markers-arrow.ts, series-markers-circle.ts,
// series-markers-square.ts and series-markers-text.ts) and src/helpers/mathex.ts (ceiledOdd, ceiledEven),
// with the markers that web/js/chart.js gives the main series (renderIndicators) and its 11 px font.

package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sort"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// Marker is a shape on a bar of the price pane, with an optional text, as an indicator draws crosses,
// pivots and candle patterns.
type Marker struct {
	// Time is a bar's time. A marker between two bars goes on the later one, one before the first bar on
	// the first and one after the last on the last, as Lightweight Charts puts it.
	Time     int64
	Position string // "aboveBar", "belowBar" or "inBar"
	Shape    string // "arrowUp", "arrowDown", "circle" or "square"
	Color    color.NRGBA
	Text     string
}

// The shape's sizes in dp, from the bar spacing (utils.ts).
const (
	minShapeSize   = 12
	maxShapeSize   = 30
	minShapeMargin = 3
	markTextMargin = 0.1 // of the text's height, above and below it (pane-view.ts)
)

func ceiledEven(x float64) int {
	c := int(math.Ceil(x))
	if c%2 != 0 {
		return c - 1
	}
	return c
}

func ceiledOdd(x float64) int {
	c := int(math.Ceil(x))
	if c%2 == 0 {
		return c - 1
	}
	return c
}

func shapeBase(spacing, coeff float64) int {
	return ceiledOdd(min(max(spacing, minShapeSize), maxShapeSize) * coeff)
}

// markerHeight is a marker's size at this bar spacing (calculateShapeHeight).
func markerHeight(spacing float64) int { return ceiledEven(float64(shapeBase(spacing, 1))) }

// markerMargin is the gap between a bar and its marker, and between two markers on a bar (shapeMargin).
func markerMargin(spacing float64) int { return max(shapeBase(spacing, 0.1), minShapeMargin) }

// shapeSize is how large a shape of a marker of size is drawn: the arrow's width, the circle's diameter and
// the square's side, plus one.
func shapeSize(shape string, size int) int {
	coeff := 1.0
	switch shape {
	case "circle":
		coeff = 0.8
	case "square":
		coeff = 0.7
	}
	return ceiledOdd(float64(max(size, minShapeSize)) * coeff)
}

// markerMargins is the room in dp the price scale keeps above and below the prices for markers at this
// spacing (_getAutoScaleMargins): one and a half markers and two gaps on a side that has any, half that on
// both sides when there are only markers in the bars.
func markerMargins(spacing float64, above, below, inBar bool) (top, bottom float64) {
	v := float64(markerHeight(spacing))*1.5 + float64(markerMargin(spacing))*2
	side := func(has bool) float64 {
		switch {
		case has:
			return v
		case inBar:
			return math.Ceil(v / 2)
		}
		return 0
	}
	return side(above), side(below)
}

// placedMark is a marker on the display bar it goes on.
type placedMark struct {
	bar int
	m   *Marker
}

// markState is the markers and bar colours of the drawn studies for the display bars of dataVer.
type markState struct {
	ver                  uint64 // dataVer + 1 when they were placed, 0 before
	marks                []placedMark
	above, below, inBar  bool          // which positions there are, for the price scale's margins
	barCols              []color.NRGBA // a colour per display bar, or nil
	anyBarCol            bool
	shapes, texts, group []markItem // see drawMarkers
	groups               []markGroup
}

// markItem is a marker laid out in a frame: device pixels for the shape, dp for its text.
type markItem struct {
	x, y   float32 // the shape's centre, device px
	size   int     // dp
	shape  string
	col    color.NRGBA
	text   string
	tx, ty float64 // the middle of the text, dp
}

// markGroup is the shapes of one colour.
type markGroup struct {
	col   color.NRGBA
	items []markItem
}

// drawsMarks is whether the markers and bar colours of s are drawn: those of a study that is drawn, whatever
// its pane.
func drawsMarks(s *Study) bool { return !s.Hidden && s.Err == "" && !s.Pending }

// placeMarks puts the drawn studies' markers on display bars and merges their bar colours, once for each
// dataVer.
func (c *Chart) placeMarks() {
	ms := &c.markState
	if ms.ver == c.dataVer+1 {
		return
	}
	ms.ver = c.dataVer + 1
	ms.marks = ms.marks[:0]
	ms.above, ms.below, ms.inBar = false, false, false
	ms.anyBarCol = false
	bars := c.disp.bars
	n := len(bars)
	recolor := c.disp.typ == Candles || c.disp.typ == HollowCandles || c.disp.typ == Bars
	for i := range c.studies {
		s := &c.studies[i]
		if !drawsMarks(s) || n == 0 {
			continue
		}
		for k := range s.Markers {
			m := &s.Markers[k]
			// timeToIndex with findNearest, then the series' bar at that index or the nearest one left of it.
			bar := min(sort.Search(n, func(j int) bool { return bars[j].Time >= m.Time }), n-1)
			ms.marks = append(ms.marks, placedMark{bar, m})
			switch m.Position {
			case "aboveBar":
				ms.above = true
			case "belowBar":
				ms.below = true
			case "inBar":
				ms.inBar = true
			}
		}
		if recolor && len(s.BarColors) > 0 {
			if !ms.anyBarCol {
				ms.barCols = slices.Grow(ms.barCols[:0], n)[:n]
				clear(ms.barCols)
				ms.anyBarCol = true
			}
			for j, col := range s.BarColors[:min(len(s.BarColors), n)] {
				if col != (color.NRGBA{}) {
					ms.barCols[j] = col
				}
			}
		}
	}
	// The browser sorts all markers by time; the sort is stable, so a bar's markers keep the studies' order.
	slices.SortStableFunc(ms.marks, func(a, b placedMark) int { return a.bar - b.bar })
}

// barCol is the colour a study gives display bar i, or the zero colour.
func (c *Chart) barCol(i int) color.NRGBA {
	if ms := &c.markState; ms.anyBarCol && i >= 0 && i < len(ms.barCols) {
		return ms.barCols[i]
	}
	return color.NRGBA{}
}

// markerScaleMargins sets the price scale's room for the markers (see markerMargins). Lightweight Charts asks
// for it whenever the series has markers, whether they are in view or not.
func (c *Chart) markerScaleMargins(f *frame) {
	ms := &c.markState
	if len(ms.marks) == 0 {
		return
	}
	f.ps.Above, f.ps.Below = markerMargins(f.view.Spacing, ms.above, ms.below, ms.inBar)
}

// markerPrice is the price a marker in position sits at on bar i: the high or the low, the other way
// round on an inverted scale, and the close in the bar, or the close on the types that are a line or
// columns (getPrice).
func (c *Chart) markerPrice(i int, position string) float64 {
	b := &c.disp.bars[i]
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area, Baseline, Kagi, Columns:
		return b.Close
	}
	high, low := b.High, b.Low
	if c.inverted {
		high, low = low, high
	}
	switch position {
	case "aboveBar":
		return high
	case "belowBar":
		return low
	}
	return b.Close
}

// layoutMarkers places the markers on the bars drawn in f, those from dlo to dhi, in batch's shapes and
// texts (_makeValid). Markers on one bar stack away from it in their order, each with its text further out
// than its shape, below the shape in the bar.
func (c *Chart) layoutMarkers(f *frame, textH float64) {
	ms := &c.markState
	ms.shapes, ms.texts = ms.shapes[:0], ms.texts[:0]
	from := sort.Search(len(ms.marks), func(k int) bool { return ms.marks[k].bar >= f.dlo })
	size := markerHeight(f.view.Spacing)
	half := float64(size) / 2
	margin := float64(markerMargin(f.view.Spacing))
	odd := float32(f.lineWidth()%2) / 2
	prev := -1
	var above, below float64
	for _, pm := range ms.marks[from:] {
		if pm.bar > f.dhi {
			break
		}
		if pm.bar != prev { // the next bar: the stacks start again
			above, below, prev = margin, margin, pm.bar
		}
		price := c.markerPrice(pm.bar, pm.m.Position)
		if !finite(price) {
			continue
		}
		m := pm.m
		x := f.view.X(float64(pm.bar))
		it := markItem{x: float32(f.px(x)) + odd, size: size, shape: m.Shape, col: m.Color, text: m.Text, tx: x}
		if it.col == (color.NRGBA{}) { // the canvas would keep the colour it had; this is the chart's text's
			it.col = c.Theme.Text
		}
		py := f.ps.Y(price)
		withText := m.Text != ""
		var y float64
		switch m.Position {
		case "aboveBar":
			y = py - half - above
			if withText {
				it.ty = y - half - textH*(0.5+markTextMargin)
				above += textH * (1 + 2*markTextMargin)
			}
			above += float64(size) + margin
		case "belowBar":
			y = py + half + below
			if withText {
				it.ty = y + half + margin + textH*(0.5+markTextMargin)
				below += textH * (1 + 2*markTextMargin)
			}
			below += float64(size) + margin
		case "inBar":
			y = py
			if withText {
				it.ty = y + half + margin + textH*(0.5+markTextMargin)
			}
		default:
			continue
		}
		it.y = float32(y * f.ratio)
		switch m.Shape {
		case "arrowUp", "arrowDown", "circle", "square":
			ms.shapes = append(ms.shapes, it)
		}
		if withText {
			ms.texts = append(ms.texts, it)
		}
	}
}

// drawSeriesMarkers draws the markers on the bars drawn in f: the shapes of each colour in strips (see
// fillStrips), then the texts, centred on the bar, in the marker's colour. The library draws one marker
// after the other; here a marker of one colour can be under an earlier one of another where they overlap.
func (c *Chart) drawSeriesMarkers(gtx layout.Context, f *frame) {
	ms := &c.markState
	if len(ms.marks) == 0 {
		return
	}
	c.layoutMarkers(f, float64(fontSize))
	groups := ms.groups[:0]
	for _, it := range ms.shapes {
		g := 0
		for g < len(groups) && groups[g].col != it.col {
			g++
		}
		if g == len(groups) {
			if g < cap(groups) {
				groups = groups[:g+1]
				groups[g].col, groups[g].items = it.col, groups[g].items[:0]
			} else {
				groups = append(groups, markGroup{col: it.col})
			}
		}
		groups[g].items = append(groups[g].items, it)
	}
	ms.groups = groups
	ops := gtx.Ops
	r := float32(f.ratio)
	reach := float32(shapeSize("arrowUp", markerHeight(f.view.Spacing))) * r // the widest shape
	for _, g := range groups {
		items := g.items
		fillStrips(ops, f, len(items), reach, func(i int) (x0, x1 float32) {
			h := float32(shapeSize(items[i].shape, items[i].size)) * r / 2
			return items[i].x - h, items[i].x + h
		}, func(p *clip.Path, i int, _, _ float32) {
			addMarkerShape(p, &items[i], r)
		}, solid(f.plot.Dy(), c.Theme.onBg(g.col)))
	}

	if len(ms.texts) == 0 {
		return
	}
	w := c.Theme.SmallWeight
	px := axisFontPx(gtx)
	middle := c.metrics(gtx, "0", w).middle * px
	for _, it := range ms.texts {
		m := op.Record(ops)
		d := c.label(gtx, ops, it.text, fontSize, it.col, w)
		call := m.Stop()
		x := int(math.Round(it.tx*f.ratio - float64(d.Size.X)/2))
		base := int(math.Round(it.ty*f.ratio + middle))
		drawAt(ops, call, image.Pt(x, base-(d.Size.Y-d.Baseline)))
	}
}

// addMarkerShape adds a marker's shape to p, at ratio r device pixels per dp (drawArrow, drawCircle,
// drawSquare). All shapes go round the same way, clockwise on screen as circle does, so that where markers
// of one colour overlap in the path Gio's non-zero rule fills both, as the library's separate fills do.
func addMarkerShape(p *clip.Path, it *markItem, r float32) {
	if it.shape == "circle" {
		circle(p, f32.Pt(it.x, it.y), float32(shapeSize("circle", it.size)-1)/2*r)
		return
	}
	var buf [7]f32.Point
	if pts := markerPolygon(it, r, &buf); len(pts) > 0 {
		addPolygon(p, pts)
	}
}

// markerPolygon is the corners of an arrow or a square, clockwise on screen. An arrow is a head as wide as
// the marker over a stem half as wide, both as high as half of it; the square is 0.7 of the marker.
func markerPolygon(it *markItem, r float32, buf *[7]f32.Point) []f32.Point {
	x, y := it.x, it.y
	switch it.shape {
	case "arrowUp":
		ha := float32(shapeSize("arrowUp", it.size)-1) / 2 * r
		hb := float32(ceiledOdd(float64(it.size)/2)-1) / 2 * r
		*buf = [7]f32.Point{{X: x - ha, Y: y}, {X: x, Y: y - ha}, {X: x + ha, Y: y},
			{X: x + hb, Y: y}, {X: x + hb, Y: y + ha}, {X: x - hb, Y: y + ha}, {X: x - hb, Y: y}}
		return buf[:]
	case "arrowDown": // the library's points from the last to the first
		ha := float32(shapeSize("arrowUp", it.size)-1) / 2 * r
		hb := float32(ceiledOdd(float64(it.size)/2)-1) / 2 * r
		*buf = [7]f32.Point{{X: x - hb, Y: y}, {X: x - hb, Y: y - ha}, {X: x + hb, Y: y - ha},
			{X: x + hb, Y: y}, {X: x + ha, Y: y}, {X: x, Y: y + ha}, {X: x - ha, Y: y}}
		return buf[:]
	case "square":
		s := float32(shapeSize("square", it.size))
		x0, y0 := x-(s-1)*r/2, y-(s-1)*r/2
		*buf = [7]f32.Point{{X: x0, Y: y0}, {X: x0 + s*r, Y: y0}, {X: x0 + s*r, Y: y0 + s*r}, {X: x0, Y: y0 + s*r}}
		return buf[:4]
	}
	return nil
}
