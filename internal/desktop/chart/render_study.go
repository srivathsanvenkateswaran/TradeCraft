// How the studies' series are drawn is ported from TradingView Lightweight Charts, Apache-2.0,
// src/renderers/line-renderer-base.ts, src/renderers/draw-series-point-markers.ts and
// src/renderers/histogram-renderer.ts, with the series options web/js/chart.js gives an indicator's
// outputs (renderIndicators).

package chart

import (
	"image/color"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// dotRadius is the radius of a DotsSeries' dots in dp, web/js/chart.js's pointMarkersRadius.
const dotRadius = 1.5

// colorRects is rectangles in one colour.
type colorRects struct {
	col   color.NRGBA
	rects []rect
}

// drawStudies draws the studies of a pane, in the price pane over the bars and the volume, each one's levels
// and then its series in their order, as the browser adds them. A translucent colour is the one the browser
// shows over the background (Theme.onBg); over a bar it is a little off.
func (c *Chart) drawStudies(ops *op.Ops, f *frame, pane int) {
	for i := range c.studies {
		s := &c.studies[i]
		if !c.drawsOn(s, pane) {
			continue
		}
		c.studyLevels(ops, f, s)
		for j := range s.Series {
			switch sr := &s.Series[j]; sr.Kind {
			case HistogramSeries:
				c.studyHistogram(ops, f, sr)
			case DotsSeries:
				c.studyDots(ops, f, sr)
			default:
				c.studyLine(ops, f, sr)
			}
		}
	}
}

// studyLine draws a LineSeries with the pieces of the lines of drawLine, of which those that hardly bend
// share a polygon (see strokeLine). A value that isn't a number ends a piece, and so does a break, which
// starts the next one. The browser gets the
// same picture from transparent points (lineData). A piece of one point isn't drawn.
func (c *Chart) studyLine(ops *op.Ops, f *frame, s *Series) {
	b := &c.batch
	width := s.width() * float32(f.ratio)
	b.line, b.outline, b.pieces, b.straight = b.line[:0], b.outline[:0], b.pieces[:0], 0
	start := 0 // of the piece in b.line
	end := func() {
		if run := b.line[start:]; len(run) > 1 {
			b.pieces, b.outline = strokeLine(b.pieces, b.outline, run, width, true)
			b.straight += len(run) - 1
		}
		start = len(b.line)
	}
	lo, hi := f.studyDrawn(len(s.Values))
	for i := lo; i <= hi; i++ {
		v := s.Values[i]
		if !finite(v) || s.breakAt(i) {
			end()
		}
		if finite(v) {
			b.line = append(b.line, f32.Pt(float32(f.view.X(float64(i))*f.ratio), float32(f.ps.Y(v)*f.ratio)))
		}
	}
	end()
	fillPieces(ops, f, b.pieces, width, solid(f.plot.Dy(), c.Theme.onBg(s.Color)))
}

// studyDots draws a dot on each of a DotsSeries' values, as drawMarkers does on each close.
func (c *Chart) studyDots(ops *op.Ops, f *frame, s *Series) {
	b := &c.batch
	b.markers = b.markers[:0]
	odd := float64(f.lineWidth()%2) / 2
	lo, hi := f.studyDrawn(len(s.Values))
	for i := lo; i <= hi; i++ {
		if v := s.Values[i]; finite(v) {
			x := float64(f.px(f.view.X(float64(i)))) + odd
			b.markers = append(b.markers, f32.Pt(float32(x), float32(f.ps.Y(v)*f.ratio)))
		}
	}
	c.fillDots(ops, f, dotRadius, c.Theme.onBg(s.Color))
}

// fillDots paints a circle of radius dp around each point of batch's markers, which go from left to right,
// all in one colour. They are centred on a whole pixel column, which the points are, and grow by half a
// pixel when lines are an odd number of pixels wide.
//
// As in the browser they are one shape, however much they overlap. Gio fills that as it does the bends of
// a line (see strokePieces).
func (c *Chart) fillDots(ops *op.Ops, f *frame, radius float64, col color.NRGBA) {
	b := &c.batch
	r := float32(radius*f.ratio + float64(f.lineWidth()%2)/2)
	fillStrips(ops, f, len(b.markers), 0,
		func(i int) (x0, x1 float32) { return b.markers[i].X - r, b.markers[i].X + r },
		func(p *clip.Path, i int, _, _ float32) { circle(p, b.markers[i], r) },
		solid(f.plot.Dy(), col))
}

// studyHistogram draws a HistogramSeries' columns from 0, as drawVolume draws the volume's, in the colour
// of each value.
func (c *Chart) studyHistogram(ops *op.Ops, f *frame, s *Series) {
	lo, hi := f.studyDrawn(len(s.Values))
	if lo > hi {
		return
	}
	c.histColumns(f, &f.ps, lo, hi, func(i int) float64 { return s.Values[i] })
	b := &c.batch
	groups := b.histGroups[:0]
	for k, r := range b.hist {
		if r.y0 == r.y1 {
			continue
		}
		col, g := s.colorAt(lo+k), 0
		for g < len(groups) && groups[g].col != col {
			g++
		}
		if g == len(groups) {
			if g < cap(groups) {
				groups = groups[:g+1]
				groups[g].col, groups[g].rects = col, groups[g].rects[:0]
			} else {
				groups = append(groups, colorRects{col: col})
			}
		}
		groups[g].rects = appendUncovered(groups[g].rects, r, b.histOver(k))
	}
	b.histGroups = groups
	for _, g := range groups {
		c.fillRects(ops, g.rects, c.Theme.onBg(g.col))
	}
}
