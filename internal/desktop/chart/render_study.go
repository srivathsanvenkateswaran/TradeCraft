// How the studies' series are drawn is ported from TradingView Lightweight Charts, Apache-2.0,
// src/renderers/line-renderer-base.ts, src/renderers/draw-series-point-markers.ts and
// src/renderers/histogram-renderer.ts, with the series options web/js/chart.js gives an indicator's
// outputs (renderIndicators).

package chart

import (
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/chart/dash"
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
	c.drawCompares(ops, f, pane)
}

// contourPieces is how many straight pieces of a study's line are one polygon at most. A test sets it to 1
// to count the pieces.
var contourPieces = maxContour

// studyLine draws a LineSeries with the pieces of the lines of drawLine, several in a polygon where the
// line bends little (see strokePieces). A value
// that isn't a number ends a piece, and so does a break, which starts the next one. The browser gets the
// same picture from transparent points (lineData). A piece of one point isn't drawn.
func (c *Chart) studyLine(ops *op.Ops, f *frame, s *Series) {
	b := &c.batch
	width := s.width() * float32(f.ratio)
	b.line, b.outline, b.pieces = b.line[:0], b.outline[:0], b.pieces[:0]
	start := 0 // of the piece in b.line
	dashed := len(s.Dash) > 0
	var pattern dash.Pattern
	if dashed {
		pattern = append(b.dashPat[:0], s.Dash...)
		for i := range pattern {
			pattern[i] *= f.ratio
		}
		b.dashPat = pattern
		b.dashQuads = b.dashQuads[:0]
	}
	end := func() {
		if run := b.line[start:]; len(run) > 1 {
			if dashed {
				b.dashQuads = c.dashedRun(b.dashQuads, run, pattern, float64(width), float64(f.plot.Dy()))
			} else {
				b.pieces, b.outline = strokePieces(b.pieces, b.outline, run, width, contourPieces, float32(nearLine*f.ratio))
			}
		}
		start = len(b.line)
	}
	lo, hi := f.studyDrawn(len(s.Values))
	from, to := lo, hi
	if len(s.Through) > 0 && lo <= hi {
		// The line may come from a value far before the view and go to one far after it: it is cut where the
		// values drawn begin and end.
		if i, ok := s.beside(lo, -1, f.values(len(s.Values))); ok {
			from = i
		}
		if i, ok := s.beside(hi, 1, f.values(len(s.Values))); ok {
			to = i
		}
	}
	// cut is the point at value i of the line from a to b.
	cut := func(a, b f32.Point, i int) f32.Point {
		x := float32(f.view.X(float64(i)) * f.ratio)
		return f32.Pt(x, a.Y+(b.Y-a.Y)*(x-a.X)/(b.X-a.X))
	}
	prev := 0 // the value of b.line's last point
	for i := from; i <= to; i++ {
		v := s.Values[i]
		if !finite(v) && s.throughAt(i) {
			continue
		}
		if !finite(v) || s.breakAt(i) {
			end()
		}
		if finite(v) {
			p := f32.Pt(float32(f.view.X(float64(i))*f.ratio), float32(f.ps.Y(v)*f.ratio))
			if n := len(b.line); n > start {
				last := b.line[n-1]
				if prev < lo && i > lo {
					b.line[n-1] = cut(last, p, lo)
				}
				if i > hi {
					p = cut(last, p, hi)
				}
			}
			b.line, prev = append(b.line, p), i
		}
	}
	end()
	if dashed {
		fillQuads(ops, f, b.dashQuads, width, c.Theme.onBg(s.Color))
		return
	}
	fillPieces(ops, f, b.pieces, width, solid(f.plot.Dy(), c.Theme.onBg(s.Color)))
}

// dashedRun appends to dst the quads of the dashes of the line through run, whose pattern goes on across its
// bends: each dash is butt ended and width px thick. The points go from left to right. Each segment is cut to
// the pane, a line's width over and under it, before it is split, and the pattern's phase moves on by what was
// cut off, so that a line far off the scale makes no more dashes than the pane holds and the dashes stay where
// they would be.
func (c *Chart) dashedRun(dst [][4]dash.Pt, run []f32.Point, pattern dash.Pattern, width, height float64) [][4]dash.Pt {
	b := &c.batch
	period, ok := pattern.Period()
	lo, hi := -width, height+width
	phase := 0.0
	for k := 1; k < len(run); k++ {
		ax, ay := float64(run[k-1].X), float64(run[k-1].Y)
		bx, by := float64(run[k].X), float64(run[k].Y)
		length := math.Hypot(bx-ax, by-ay)
		t0, t1, in := clipSpan(ay, by, lo, hi)
		if !in {
			if ok {
				phase = math.Mod(phase+length, period)
			}
			continue
		}
		skipped := t0 * length
		pa := dash.Pt{X: ax + (bx-ax)*t0, Y: ay + (by-ay)*t0}
		pb := dash.Pt{X: ax + (bx-ax)*t1, Y: ay + (by-ay)*t1}
		start := phase
		if ok {
			start = math.Mod(phase+skipped, period)
		}
		b.segs, _ = dash.Split(b.segs[:0], pa, pb, pattern, start)
		if ok {
			phase = math.Mod(phase+length, period)
		}
		for _, sg := range b.segs {
			dst = append(dst, dash.Quad(sg, width))
		}
	}
	return dst
}

// clipSpan is the part of the line from y0 to y1, as shares t0 to t1 of its length, that is between lo and hi,
// and whether any is.
func clipSpan(y0, y1, lo, hi float64) (t0, t1 float64, in bool) {
	t0, t1 = 0, 1
	d := y1 - y0
	if d == 0 {
		return 0, 1, y0 >= lo && y0 <= hi
	}
	ta, tb := (lo-y0)/d, (hi-y0)/d
	if ta > tb {
		ta, tb = tb, ta
	}
	t0, t1 = max(t0, ta), min(t1, tb)
	return t0, t1, t0 < t1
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
		dst := colorGroup(&groups, s.colorAt(lo+k))
		*dst = appendUncovered(*dst, r, b.histOver(k))
	}
	b.histGroups = groups
	for _, g := range groups {
		c.fillRects(ops, g.rects, c.Theme.onBg(g.col))
	}
}
