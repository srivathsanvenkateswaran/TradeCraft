// Ported from TradingView Lightweight Charts, Apache-2.0, src/renderers/walk-line.ts,
// src/renderers/line-renderer-base.ts, src/renderers/draw-series-point-markers.ts,
// src/renderers/area-renderer-base.ts, src/renderers/baseline-renderer-area.ts,
// src/renderers/baseline-renderer-line.ts, src/renderers/gradient-style-cache.ts and
// src/renderers/histogram-renderer.ts.

package chart

import (
	"image/color"
	"math"
	"slices"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// Widths and sizes in dp. The first is in web/js/chart.js, which leaves the second at Lightweight
// Charts' default.
const (
	lineTypeWidth = 2.0
	markerRadius  = lineTypeWidth/2 + 2
)

// seriesLineWidth is how wide the line of type t is at that bar spacing, both in dp.
//
// Kagi's gets wider with the spacing, as on TradingView, and is the same for both directions. Seen there
// were 1 px at a spacing of 3, 2 at 8.75, and 3, 4 and 5 further in, but not where the steps are. Here they
// are at 0.3 of the spacing, rounded down to whole dp, which agrees with all of that: 2 from 6.7 on, 3 from
// 10, 4 from 13.3 and 5 from 16.7. The 0.3 is from how wide Lightweight Charts makes the lines of bars
// (optimalBarWidth), but that rounds down in device pixels, so at 2× it has steps between these.
func seriesLineWidth(t Type, spacing float64) float64 {
	if t == Kagi {
		return min(max(1, math.Floor(0.3*spacing)), 5)
	}
	return lineTypeWidth
}

// kagiSnap is whether the line of type t is drawn on whole pixels, and if so how far the middle of it is
// from the edge of a pixel: half a pixel if the line is an odd number of them wide. Only Kagi's is, so that
// a line of 1 px isn't spread over two and pale. It needs a width in whole pixels, and bars that are at least
// that far apart: rounding would put closer ones on top of each other in some places and not in others.
func (f *frame) kagiSnap(t Type) (odd float64, ok bool) {
	w := seriesLineWidth(t, f.view.Spacing) * f.ratio
	if t != Kagi || w != math.Floor(w) || f.view.Spacing*f.ratio < w {
		return 0, false
	}
	return math.Mod(w, 2) / 2, true
}

// drawLine draws the types that are a line through the closes. For the others it does nothing.
func (c *Chart) drawLine(ops *op.Ops, f *frame) {
	d, b := &c.disp, &c.batch
	switch d.typ {
	case Line, LineMarkers, StepLine, Kagi, Area, Baseline:
	default:
		return
	}
	width := seriesLineWidth(d.typ, f.view.Spacing) * f.ratio
	step := d.typ == StepLine || d.typ == Kagi
	h := f.plot.Dy()
	base, baseRow := f.middle() // used by Baseline only
	odd, _ := f.kagiSnap(d.typ)

	b.line, b.outline = b.line[:0], b.outline[:0]
	b.above, b.below, b.corners = b.above[:0], b.below[:0], b.corners[:0]
	b.pieces, b.downPieces = b.pieces[:0], b.downPieces[:0] // the line; the second are Kagi's yin lines
	stroke := func(dst *[][]f32.Point, pts []f32.Point) {
		*dst, b.outline = strokePieces(*dst, b.outline, pts, float32(width))
	}
	fill := func(pieces [][]f32.Point, bands []theme.Band) { fillPieces(ops, f, pieces, float32(width), bands) }
	eachRun(f, d, func(g *frame) {
		n := len(b.line)
		b.line = linePoints(b.line, g, d, step)
		pts := b.line[n:]
		if d.typ == Kagi {
			b.kagiRuns(pts, d.yang[g.dlo:g.dhi+1])
			for _, run := range b.yang {
				n := len(b.pieces)
				stroke(&b.pieces, run)
				lengthen(b.pieces[n:], float32(odd))
				if &run[0] != &pts[0] {
					b.corners = append(b.corners, kagiCorner(run[0], run[1], width/2, odd, f.view.Spacing*f.ratio < width))
				}
			}
			for _, run := range b.yin {
				n := len(b.downPieces)
				stroke(&b.downPieces, run)
				lengthen(b.downPieces[n:], float32(odd))
			}
			return
		}
		stroke(&b.pieces, pts)
		switch d.typ {
		case Area:
			b.above = append(b.above, pts)
		case Baseline:
			b.splitAtBase(pts, float32(base))
		}
	})

	th := &c.Theme
	b.bands = b.bands[:0]
	switch d.typ {
	case Kagi:
		fill(b.pieces, solid(h, th.Up))
		fill(b.downPieces, solid(h, th.Down))
		// A line is on top of the one before it. That is wrong now where a yang line starts.
		fillQuads(ops, f, b.corners, float32(width), th.Up)
	case Area:
		b.bands = theme.GradientBands(b.bands, 0, float64(h), th.AreaTop, th.AreaBottom, th.Bg, 0, h)
		fillToLevel(ops, f, b.above, float32(h), b.bands)
		fill(b.pieces, solid(h, th.Accent))
	case Baseline:
		// TradingView's gradients are a plot's height long each way from the base, wherever the base is.
		b.bands = theme.GradientBands(b.bands, base-float64(h), base, th.BaseTopFill1, th.BaseTopFill2, th.Bg, 0, baseRow)
		b.bands = theme.GradientBands(b.bands, base, base+float64(h), th.BaseBotFill1, th.BaseBotFill2, th.Bg, baseRow, h)
		fillToLevel(ops, f, b.above, float32(base), b.bands)
		fillToLevel(ops, f, b.below, float32(base), b.bands)
		c.baselineMiddle(ops, f)
		fill(b.pieces, []theme.Band{{To: baseRow, First: th.Up, Last: th.Up}, {From: baseRow, To: h, First: th.Down, Last: th.Down}})
	default:
		fill(b.pieces, solid(h, th.Accent))
	}
	if d.typ == LineMarkers {
		c.drawMarkers(ops, f)
	}
}

// baselineMiddle draws the dotted line in the middle of a Baseline chart, as measured on tradingview.com:
// a lineWidth wide, dotted one pixel in five from the plot's left edge. As a grid line is, it is centred on
// the pixel edge in the middle, so with an odd width its outer rows have half its colour: at 1× it is two
// rows at half.
func (c *Chart) baselineMiddle(ops *op.Ops, f *frame) {
	b, lw, w := &c.batch, f.lineWidth(), f.plot.Dx()
	p := dash.BaselineMiddle(float64(lw))
	from, to := gridSpan(f.px(f.plotH/2), lw)
	b.middle, b.middleHalf = b.middle[:0], b.middleHalf[:0]
	if lw%2 == 1 {
		b.middleHalf = c.dashedH(b.middleHalf, 0, w, from, 1, p)
		b.middleHalf = c.dashedH(b.middleHalf, 0, w, to-1, 1, p)
		from, to = from+1, to-1
	}
	if to > from {
		b.middle = c.dashedH(b.middle, 0, w, from, to-from, p)
	}
	th := &c.Theme
	m := th.BaselineMiddle
	c.fillRects(ops, b.middle, m)
	c.fillRects(ops, b.middleHalf, th.onBg(theme.RGBA(m.R, m.G, m.B, float64(m.A)/255/2)))
}

// middle is where Baseline's base is in device pixels, and the first pixel row that has the colours
// below it. As in a canvas gradient, that depends on the row's centre. As on TradingView the base is a
// place and not a price: half way down the plot, wherever the prices are.
func (f *frame) middle() (y float64, row int) {
	y = float64(f.plot.Dy()) / 2
	return y, int(math.Ceil(y - 0.5))
}

// middlePrice is the price at Baseline's base, half way down the plot.
func (f *frame) middlePrice() float64 { return f.ps.Price(f.plotH / 2) }

// eachRun calls do for each stretch of drawn bars that have a price, with a copy of f in which
// only those are drawn (dlo to dhi).
func eachRun(f *frame, d *display, do func(g *frame)) {
	g := *f
	for i := f.dlo; i <= f.dhi; i++ {
		if !finite(d.bars[i].Close) {
			continue
		}
		g.dlo = i
		for i < f.dhi && finite(d.bars[i+1].Close) {
			i++
		}
		g.dhi = i
		do(&g)
	}
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// linePoints appends the closes of the drawn bars to dst, in device pixels. They all need to have
// a price (see eachRun). A step line goes flat to the next bar and then up or down to its close.
// A single bar is a flat piece as wide as the bar spacing. Kagi's points are rounded as the candles, the
// crosshair and the price line are (see kagiSnap).
func linePoints(dst []f32.Point, f *frame, d *display, step bool) []f32.Point {
	x := func(i int) float32 { return float32(f.view.X(float64(i)) * f.ratio) }
	y := func(i int) float32 { return float32(f.ps.Y(d.bars[i].Close) * f.ratio) }
	if odd, ok := f.kagiSnap(d.typ); ok {
		x = func(i int) float32 { return float32(float64(f.px(f.view.X(float64(i)))) + odd) }
		y = func(i int) float32 { return float32(float64(f.px(f.ps.Y(d.bars[i].Close))) + odd) }
	}
	if f.dlo == f.dhi {
		mid, half := x(f.dlo), float32(f.view.Spacing*f.ratio/2)
		return append(dst, f32.Pt(mid-half, y(f.dlo)), f32.Pt(mid+half, y(f.dlo)))
	}
	prev := y(f.dlo)
	dst = append(dst, f32.Pt(x(f.dlo), prev))
	for i := f.dlo + 1; i <= f.dhi; i++ {
		p := f32.Pt(x(i), y(i))
		if step {
			dst = append(dst, f32.Pt(p.X, prev))
		}
		dst = append(dst, p)
		prev = p.Y
	}
	return dst
}

// kagiRuns cuts a Kagi's step line, with the state yang of each of its bars, where the colour
// changes. That is after the flat piece to the next bar: the piece up or down to a close is in
// that bar's colour already. The parts are in b.yang and b.yin until the next call.
func (b *batch) kagiRuns(pts []f32.Point, yang []bool) {
	b.yang, b.yin = b.yang[:0], b.yin[:0]
	for i := 0; i < len(yang); {
		first := i
		for i++; i < len(yang) && yang[i] == yang[first]; i++ {
		}
		// Bar k has the points 2k-1 to 2k+1: the corner before it, its close and the next corner.
		run := pts[max(0, 2*first-1):min(2*i, len(pts))]
		if yang[first] {
			b.yang = append(b.yang, run)
		} else {
			b.yin = append(b.yin, run)
		}
	}
}

// lengthen makes the line of pieces (see strokePieces) longer by that much at both ends. A line on whole
// pixels that is an odd number of them wide starts and ends in the middle of one, and this fills it.
func lengthen(pieces [][]f32.Point, by float32) {
	if len(pieces) == 0 || by == 0 {
		return
	}
	move := func(p []f32.Point, a, b int, by float32) { // its points a and b, away from the other end
		d := p[1].Sub(p[0])
		d = d.Mul(by / float32(math.Hypot(float64(d.X), float64(d.Y))))
		p[a], p[b] = p[a].Add(d), p[b].Add(d)
	}
	move(pieces[0], 0, 3, -by)
	move(pieces[len(pieces)-1], 1, 2, by)
}

// kagiCorner is where the line that starts at from, up or down towards to, covers the one before
// it. That is the end of that one's flat piece, and a pixel more, so that it doesn't show through in
// the middle of the new line. With dense, when the lines are closer than they are wide, it is all
// of its last piece. half is half the line's width, and odd is how much longer lengthen made both lines. If
// to is from, the new line starts with its flat piece.
func kagiCorner(from, to f32.Point, half, odd float64, dense bool) [4]dash.Pt {
	x0, x1 := float64(from.X)-half, float64(from.X)
	y0, y1 := float64(from.Y), float64(to.Y)
	switch {
	case dense:
	case from == to:
		x0, x1 = x1-odd, x1+odd
		y0, y1 = y0-half, y0+half
	default:
		if x1 += min(1, half); odd > 0 {
			x1 = float64(from.X) + odd
		}
		out := math.Copysign(odd, y1-y0)
		y0, y1 = y0-out, y0+min(max(y1-y0+out, -half), half)
	}
	return [4]dash.Pt{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
}

// drawMarkers puts a dot on each close. They are centred on a whole pixel column, as candles are,
// but not on a row (see fillDots).
func (c *Chart) drawMarkers(ops *op.Ops, f *frame) {
	odd := float64(f.lineWidth()%2) / 2
	b := &c.batch
	b.markers = b.markers[:0]
	for i := f.dlo; i <= f.dhi; i++ {
		if v := c.disp.bars[i].Close; finite(v) {
			x := float64(f.px(f.view.X(float64(i)))) + odd
			b.markers = append(b.markers, f32.Pt(float32(x), float32(f.ps.Y(v)*f.ratio)))
		}
	}
	c.fillDots(ops, f, markerRadius, c.Theme.Accent)
}

// octagon is the corners of the octagon around a unit circle, each with the point where the side
// after it touches the circle. Those are the control and end points of the circle's eight arcs.
var octagon = func() (o [8][2]f32.Point) {
	for i := range o {
		a, out := (float64(i)+0.5)*math.Pi/4, 1/math.Cos(math.Pi/8)
		o[i][0] = f32.Pt(float32(math.Cos(a)*out), float32(math.Sin(a)*out))
		o[i][1] = f32.Pt(float32(math.Cos(a+math.Pi/8)), float32(math.Sin(a+math.Pi/8)))
	}
	return o
}()

// circle adds a circle to p. Its eight quadratic curves are at most r/319 outside the real one.
func circle(p *clip.Path, centre f32.Point, r float32) { ellipse(p, centre, f32.Pt(r, r)) }

// ellipse adds an ellipse with these radii to p. With one of them negative it goes round the other
// way.
func ellipse(p *clip.Path, centre, radii f32.Point) {
	at := func(q f32.Point) f32.Point { return f32.Pt(centre.X+q.X*radii.X, centre.Y+q.Y*radii.Y) }
	p.MoveTo(at(octagon[7][1]))
	for _, q := range octagon {
		p.QuadTo(at(q[0]), at(q[1]))
	}
	p.Close()
}

// splitAtBase appends the polygons between a line and baseY to b.above and b.below, with their points in
// b.outline. Each starts and ends on the base, and the base closes it (see fillToLevel). Where the line crosses the base,
// one ends and the next starts. Where it lies on the base there is none.
func (b *batch) splitAtBase(pts []f32.Point, baseY float32) {
	start := len(b.outline) // of the polygon that the line is at
	side := float32(0)      // of the line above the base: 1, below it: -1, not known yet: 0
	add := func(p f32.Point) {
		if n := len(b.outline); n == start || b.outline[n-1] != p {
			b.outline = append(b.outline, p)
		}
	}
	end := func(x float32) { // ends a polygon at x on the base and starts one there
		add(f32.Pt(x, baseY))
		switch {
		case side > 0:
			b.above = append(b.above, b.outline[start:])
		case side < 0:
			b.below = append(b.below, b.outline[start:])
		}
		side, start = 0, len(b.outline)
		add(f32.Pt(x, baseY))
	}
	for i, p := range pts {
		if i == 0 {
			add(f32.Pt(p.X, baseY))
		}
		up := baseY - p.Y
		if up*side < 0 {
			q := pts[i-1]
			end(q.X + (p.X-q.X)*(baseY-q.Y)/(p.Y-q.Y))
		}
		if up == 0 {
			end(p.X)
			continue
		}
		side = float32(math.Copysign(1, float64(up)))
		add(p)
	}
	if side != 0 {
		end(pts[len(pts)-1].X)
	}
}

// strokePieces appends polygons to dst that together are the line along pts as a canvas strokes
// it, with round joins and butt caps (clip.Stroke has round caps). There is one for each straight
// piece, which includes the join with the piece before it. Their points are appended to buf.
//
// One outline around the whole line would be fewer points. But to rasterise a contour Gio adds up
// what each side covers of every pixel between it and the contour's lowest point, in 16-bit floats.
// With thousands of sides that isn't quite 0 at the end, and the line leaves a faint haze of its
// colour below it. Contours of one piece keep what is added up, and where, small.
//
// On the inner side of a bend two pieces overlap. Shapes in one path otherwise never do in this
// package. The pieces of one opaque line are the exception, and so are its dots (see drawMarkers). It
// depends on how Gio v0.10.3 fills: they all go round the same way, the stencil adds up what they cover,
// and the shader (cover.frag) clamps the sum to 1. Where two edges share a pixel the sum can be a little
// high, as it can with clip.Stroke. TestLinesAreSolidInBends and TestMarkersAreSolidWhereTheyOverlap fail
// if another version of Gio fills differently.
func strokePieces(dst [][]f32.Point, buf, pts []f32.Point, width float32) ([][]f32.Point, []f32.Point) {
	return strokeLine(dst, buf, pts, width, false)
}

// mergedPieces is how many straight pieces one polygon of strokeLine has at most with merge. More would be
// fewer points still, but a contour has to stay small (see strokePieces).
const mergedPieces = 8

// strokeLine is strokePieces. With merge, a piece that bends so little from the one before it that it
// needs no join becomes part of that one's polygon: two more points instead of four, and the corners
// between them are the earlier piece's, which is within 0.05 px of the line's edge. An indicator's smooth
// line is mostly such pieces. Its polygons don't have a piece's four points first then, which lengthen
// needs.
func strokeLine(dst [][]f32.Point, buf, pts []f32.Point, width float32, merge bool) ([][]f32.Point, []f32.Point) {
	half := float64(width) / 2
	// The joins are cut into straight lines that stay within 0.05 px of the arc. A join whose arc is at
	// most 0.05 px long is left out: what it would fill is thinner than that. Both are compared by the
	// sine and the cosine of the angle between the normals, which don't need a trigonometric call.
	arc := 2 * math.Acos(max(0, 1-0.05/half))
	sq := half * half
	oneStep := sq * math.Cos(arc)                    // the dot product of the normals within one step
	tiny := sq * math.Sin(min(0.05/half, math.Pi/2)) // their cross product where the arc is 0.05 px
	off := func(p f32.Point, x, y float64) f32.Point { return f32.Pt(p.X+float32(x), p.Y+float32(y)) }
	a := pts[0]
	var mx, my float64 // half the width, at a right angle to the previous piece; 0 before the first
	// The last polygon while more pieces can be merged into it: where it starts in buf, and how many
	// points it has along the line's first side, after which a merged piece's two points go.
	last, side := -1, 0
	for _, b := range pts[1:] {
		if a == b {
			continue
		}
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		k := half / math.Sqrt(dx*dx+dy*dy)
		nx, ny := dy*k, -dx*k
		if merge && last >= 0 && side <= mergedPieces && nx*mx+ny*my > 0 && math.Abs(nx*my-ny*mx) <= tiny {
			buf = slices.Insert(buf, last+side, off(b, nx, ny), off(b, -nx, -ny))
			dst[len(dst)-1] = buf[last:]
			side++
			a, mx, my = b, nx, ny
			continue
		}
		start := len(buf)
		last, side = start, 2
		buf = append(buf, off(a, nx, ny), off(b, nx, ny), off(b, -nx, -ny), off(a, -nx, -ny))
		// The join goes from this piece's corner on the outer side of the bend round a to the
		// previous piece's corner, and then to a. On one side it comes after the fourth point, on
		// the other it would have to come before the first, so there it is appended backwards.
		cross, dot := nx*my-ny*mx, nx*mx+ny*my
		if turn := mx*dx + my*dy; turn != 0 && !(dot > 0 && math.Abs(cross) <= tiny) {
			sign := 1.0
			if turn > 0 {
				sign = -1
			}
			join := len(buf)
			if dot >= oneStep {
				// One step turns this piece's normal into the previous one's. The polygon goes straight
				// from there to its far corner at a and not by a, which adds a sliver of the two pieces.
				buf = append(buf, off(a, sign*mx, sign*my))
			} else {
				angle := math.Atan2(cross, dot)
				m := max(1, math.Ceil(math.Abs(angle)/arc))
				sin, cos := math.Sincos(angle / m)
				x, y := sign*nx, sign*ny
				for range int(m) {
					x, y = x*cos-y*sin, x*sin+y*cos
					buf = append(buf, off(a, x, y))
				}
				buf = append(buf, a)
			}
			if turn < 0 {
				slices.Reverse(buf[join:])
			}
		}
		dst = append(dst, buf[start:])
		a, mx, my = b, nx, ny
	}
	return dst, buf
}

// solid is one colour for a plot h pixels high.
func solid(h int, col color.NRGBA) []theme.Band {
	return []theme.Band{{To: h, First: col, Last: col}}
}

// columnRects fills the batch with columns from 0 to the close, coloured by the previous close.
func (c *Chart) columnRects(f *frame) {
	b := &c.batch
	b.clearSeries()
	b.up, b.down = c.histogram(f, &f.ps, func(b *series.Candle) float64 { return b.Close }, (*display).up, b.up, b.down)
}
