package chart

import (
	"image"
	"image/color"
	"math"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
)

// A drawing's scene (drawings.Scene) is in dp in the price pane. Here it becomes paths in device pixels, each
// cut to the pane: Gio rasterises a path into a texture as large as its bounds, so no path is larger than the
// pane, however far a line goes. drawings.Build has cut every line to the pane grown by Bleed already; the
// polygons a line, a dot and a box make are cut to the pane itself here.

// shapeKind is what a shape of the layer is.
type shapeKind uint8

const (
	shapeLine   shapeKind = iota // solid lines with round ends
	shapeDashes                  // the dashes of one line
	shapeFill
	shapeDot
	shapeBox        // a label's box
	shapeText       // a line of a label's text
	shapeHandle     // a handle's line, as a disc or a square under its inside
	shapeHandleFill // a handle's inside, the pane's colour
	shapeRing       // the ring around the handle under the pointer
)

// shapeRec is a shape the layer's last build drew, which it keeps while drawLayer.recording is on, for
// tests: its bounds in device pixels, at the chart's
// origin, and how many contours or rectangles it has.
type shapeRec struct {
	kind     shapeKind
	col      color.NRGBA
	min, max f32.Point
	contours int
	over     bool // in the recording over the series (drawLayer.over), not the one under them
}

// sceneDraw is what drawing a scene needs and keeps from one build to the next.
type sceneDraw struct {
	pts      []f32.Point // the open path's contours, one after another
	starts   []int       // where each contour starts in pts
	boxes    []box32     // each line's bounds in the open path
	col      color.NRGBA // the open path's colour
	width    int         // and its lines' width in device px; 0 when no path is open
	poly     []f32.Point // a polygon before it is cut
	cut      [2][]f32.Point
	segs     []dash.Seg
	rects    []rect
	texts    []labelText // a label's lines, laid out
	clipPoly []f32.Point // a fill's polygon, kept while it is painted over the candles
}

// labelText is a line of a label, recorded, its size, and how far above its baseline the middle of its em
// box is, in ems (textMetrics.middle).
type labelText struct {
	call   op.CallOp
	dims   layout.Dimensions
	middle float64
}

// textCache keeps the lines of drawings' labels laid out and recorded from one build of the layer to the
// next: their text seldom changes while the chart pans, and laying a line out and painting its glyphs was a
// quarter of the build with the ranges' labels. A recording is the same wherever it is drawn. The cache is
// emptied at the start of a build once it holds maxCachedTexts lines, when no recording of the layer uses
// its operations any more.
type textCache struct {
	ops     op.Ops
	m       map[textKey]labelText
	used    int // the lines the build since the last trim asked for
	laidOut int // how many lines the cache has laid out, for tests
}

// textKey is a line of a label as it is laid out: its text, its size in device pixels a em, its colour.
type textKey struct {
	s   string
	px  int
	col color.NRGBA
}

// maxCachedTexts is how many lines the cache keeps: the labels of a few hundred ranges.
const maxCachedTexts = 1024

// trim empties the cache when it is full: when it holds maxCachedTexts lines, or twice what the last build
// asked for if that is more, so that a layer with more lines in view than maxCachedTexts, a hundred Fib
// retracements, isn't laid out again at every build. buildDrawings calls it before it records the layer.
func (tc *textCache) trim() {
	if len(tc.m) >= max(maxCachedTexts, 2*tc.used) {
		tc.ops.Reset()
		clear(tc.m)
	}
	tc.used = 0
}

// get is the line s laid out at size in col, from the cache or laid out now.
func (tc *textCache) get(c *Chart, gtx layout.Context, s string, size unit.Sp, col color.NRGBA) labelText {
	k := textKey{s, gtx.Sp(size), col}
	tc.used++
	if t, ok := tc.m[k]; ok {
		return t
	}
	if tc.m == nil {
		tc.m = map[textKey]labelText{}
	}
	m := op.Record(&tc.ops)
	dims := c.figuresLabel(gtx, &tc.ops, s, size, col)
	t := labelText{call: m.Stop(), dims: dims, middle: c.metrics(gtx, s, font.Normal).middle}
	tc.m[k] = t
	tc.laidOut++
	return t
}

// box32 is a rectangle in device px.
type box32 struct{ min, max f32.Point }

func (a box32) overlaps(b box32) bool {
	return a.min.X < b.max.X && b.min.X < a.max.X && a.min.Y < b.max.Y && b.min.Y < a.max.Y
}

// sceneCtx is a scene being drawn in a frame.
type sceneCtx struct {
	c     *Chart
	gtx   layout.Context // its Ops are the layer's
	ratio float64
	pw    float32 // the plot's size in device px
	ph    float32
	off   f32.Point // where the plot is at the chart's origin, which the shapes kept for tests add: not 0, 0 in an indicator pane
	over  bool      // drawing the layer's part over the series (drawLayer.over)
	// series is whether the pane has the main series, whose candles a fill over them tints: the price pane.
	series bool
}

// drawScene draws s: its fills, then its lines, dots and labels. It fills in each label's Rect. With typing,
// the lines of its Editable label aren't drawn: the text box shows them (Task D54).
func (c *Chart) drawScene(sc *sceneCtx, s *drawings.Scene, typing bool) {
	for i := range s.Fills {
		sc.fill(&s.Fills[i])
	}
	for i := range s.Lines {
		sc.line(&s.Lines[i])
	}
	for i := range s.Dots {
		sc.dot(&s.Dots[i])
	}
	for i := range s.Labels {
		sc.label(&s.Labels[i], typing && s.Labels[i].Editable)
	}
}

// lineWidth is a line of w dp in whole device pixels, at least one.
func (sc *sceneCtx) lineWidth(w float64) int { return max(1, int(math.Round(w*sc.ratio))) }

// pt is p in device px.
func (sc *sceneCtx) pt(p drawings.Pt) (float64, float64) { return p.X * sc.ratio, p.Y * sc.ratio }

// line draws l. A solid line is a quad with a half disc at each end, which shares a path with the lines
// before it that have its colour and width and whose bounds don't overlap its own: no two shapes of a path
// overlap. A dashed line is its dashes, butt ended, as a path of its own, or as rectangles when it is flat or
// upright. A flat or upright line is on whole pixels as the chart's own lines are.
//
// The line is cut to the pane grown by drawings.Bleed first, as drawings.Build has done already, so that a
// line that didn't come through it makes no more dashes than the pane holds; the cut moves the dashes' phase.
func (sc *sceneCtx) line(in *drawings.Line) {
	d := &sc.c.draw.sd
	l := *in
	a, b, ok := drawings.ClipSegment(l.A, l.B, drawings.Pt{X: float64(sc.pw) / sc.ratio, Y: float64(sc.ph) / sc.ratio})
	if !ok {
		return
	}
	if a != l.A {
		l.Phase += math.Hypot(a.X-l.A.X, a.Y-l.A.Y)
	}
	if b != l.B {
		l.Head = 0
	}
	l.A, l.B = a, b
	w := sc.lineWidth(l.Width)
	ax, ay := sc.pt(l.A)
	bx, by := sc.pt(l.B)
	flat, upright := l.A.Y == l.B.Y, l.A.X == l.B.X && l.A.Y != l.B.Y
	if l.Joined && (flat || upright) && sc.pattern(&l, w) == nil {
		if r := joinedSide(ax, ay, bx, by, w, flat); r.x0 < r.x1 && r.y0 < r.y1 {
			d := &sc.c.draw.sd
			d.poly = append(d.poly[:0], f32.Pt(float32(r.x0), float32(r.y0)), f32.Pt(float32(r.x1), float32(r.y0)),
				f32.Pt(float32(r.x1), float32(r.y1)), f32.Pt(float32(r.x0), float32(r.y1)))
			sc.addToPath(d.poly, w, l.Color)
		}
		return
	}
	half := float64(w) / 2
	if flat {
		ay = float64(scaleRound(ay)-w/2) + half
		by = ay
	} else if upright {
		ax = float64(scaleRound(ax)-w/2) + half
		bx = ax
	}
	if p := sc.pattern(&l, w); p != nil {
		period, ok := p.Period()
		if !ok {
			period = 1 // Split draws it solid
		}
		phase := math.Mod(l.Phase*sc.ratio, period)
		sc.flush()
		d.segs, _ = dash.Split(d.segs[:0], dash.Pt{X: ax, Y: ay}, dash.Pt{X: bx, Y: by}, p, phase)
		if flat || upright {
			sc.dashRects(d.segs, flat, w, l.Color)
		} else {
			sc.dashQuads(d.segs, w, l.Color)
		}
	} else {
		sc.stroke(ax, ay, bx, by, w, l.Color)
	}
	if l.Head > 0 && (ax != bx || ay != by) {
		// Two strokes from B, each 45° off the line, back along it.
		n := math.Hypot(bx-ax, by-ay)
		ux, uy := (ax-bx)/n, (ay-by)/n
		h := l.Head * sc.ratio
		for _, s := range [2]float64{1, -1} {
			c, si := math.Sqrt2/2, s*math.Sqrt2/2
			sc.stroke(bx, by, bx+h*(ux*c-uy*si), by+h*(ux*si+uy*c), w, l.Color)
		}
	}
}

// scaleRound is v rounded as the chart rounds a position to a pixel.
func scaleRound(v float64) int { return int(math.Floor(v + 0.5)) }

// pattern is l's dashes in device px for a line w px wide, or nil for a solid one.
func (sc *sceneCtx) pattern(l *drawings.Line, w int) dash.Pattern {
	if p := l.Pattern; p[0] > 0 || p[1] > 0 {
		return dash.Pattern{p[0] * sc.ratio, p[1] * sc.ratio}
	}
	switch l.Dash {
	case drawings.Dashed:
		return dash.Dashed(float64(w))
	case drawings.Dotted:
		return dash.Dotted(float64(w))
	}
	return nil
}

// stroke adds the line from a to b, w px wide with round ends, to the open path, or to a new one.
func (sc *sceneCtx) stroke(ax, ay, bx, by float64, w int, col color.NRGBA) {
	d := &sc.c.draw.sd
	r := float64(w) / 2
	d.poly = stadium(d.poly[:0], ax, ay, bx, by, r)
	sc.addToPath(d.poly, w, col)
}

// joinedSide is the pixels of a box's side from a to b, in device px, w px wide (drawings.Line.Joined): a
// flat side on the rows a flat line of that width is on, from the left side's first column to the right
// side's last, over the corners; an upright side on its columns, in the rows between the flat sides. It is
// empty for an upright side of a box less than two widths high, which the flat sides cover.
func joinedSide(ax, ay, bx, by float64, w int, flat bool) rect {
	if flat {
		y := scaleRound(ay) - w/2
		return rect{scaleRound(min(ax, bx)) - w/2, y, scaleRound(max(ax, bx)) - w/2 + w, y + w}
	}
	x := scaleRound(ax) - w/2
	return rect{x, scaleRound(min(ay, by)) - w/2 + w, x + w, scaleRound(max(ay, by)) - w/2}
}

// addToPath adds the convex polygon poly of a line w px wide to the open path of lines, or to a new one when
// that one has another colour or width or a shape that poly's bounds overlap.
func (sc *sceneCtx) addToPath(p []f32.Point, w int, col color.NRGBA) {
	d := &sc.c.draw.sd
	poly := sc.cutToPlot(p)
	if len(poly) < 3 {
		return
	}
	b := bounds(poly)
	if d.width != w || d.col != col || overlapsAny(d.boxes, b) {
		sc.flush()
		d.col, d.width = col, w
	}
	d.boxes = append(d.boxes, b)
	d.starts = append(d.starts, len(d.pts))
	d.pts = append(d.pts, poly...)
}

func overlapsAny(bs []box32, b box32) bool {
	for _, a := range bs {
		if a.overlaps(b) {
			return true
		}
	}
	return false
}

// flush paints the open path of lines, if there is one.
func (sc *sceneCtx) flush() {
	d := &sc.c.draw.sd
	if d.width == 0 {
		return
	}
	sc.paintContours(shapeLine, d.pts, d.starts, d.col)
	d.pts, d.starts, d.boxes, d.width = d.pts[:0], d.starts[:0], d.boxes[:0], 0
}

// paintContours fills the contours of pts that start at starts as one path, and records it.
func (sc *sceneCtx) paintContours(kind shapeKind, pts []f32.Point, starts []int, col color.NRGBA) {
	if len(starts) == 0 {
		return
	}
	ops := sc.gtx.Ops
	var p clip.Path
	p.Begin(ops)
	for i, s := range starts {
		end := len(pts)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		addPolygon(&p, pts[s:end])
	}
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
	if sc.c.draw.recording {
		b := bounds(pts)
		sc.c.draw.shapes = append(sc.c.draw.shapes, shapeRec{kind, col, b.min.Add(sc.off), b.max.Add(sc.off), len(starts), sc.over})
	}
}

// dashQuads paints the dashes segs of a slanted line w px wide as one path.
func (sc *sceneCtx) dashQuads(segs []dash.Seg, w int, col color.NRGBA) {
	d := &sc.c.draw.sd
	pts, starts := d.pts[:0], d.starts[:0]
	for _, s := range segs {
		q := dash.Quad(s, float64(w))
		d.poly = d.poly[:0]
		for _, c := range q {
			d.poly = append(d.poly, f32.Pt(float32(c.X), float32(c.Y)))
		}
		poly := sc.cutToPlot(d.poly)
		if len(poly) < 3 {
			continue
		}
		starts = append(starts, len(pts))
		pts = append(pts, poly...)
	}
	sc.paintContours(shapeDashes, pts, starts, col)
	d.pts, d.starts = pts[:0], starts[:0]
}

// dashRects paints the dashes of a flat or upright line w px wide, which is on whole pixels: as one path or a
// rectangle each, as BatchPaths says (fillRects). Not as the chart's own dotted lines' images (fillDashes): a
// line the pane's edge cuts has another length at each step of a pan, and the layer is replayed between
// builds anyway.
func (sc *sceneCtx) dashRects(segs []dash.Seg, flat bool, w int, col color.NRGBA) {
	d := &sc.c.draw.sd
	pw, ph := int(sc.pw), int(sc.ph)
	d.rects = d.rects[:0]
	for _, s := range segs {
		var r rect
		if flat {
			x0, x1 := scaleRound(s.A.X), scaleRound(s.B.X)
			y := int(math.Floor(s.A.Y - float64(w)/2 + 0.5))
			r = rect{min(x0, x1), y, max(x0, x1), y + w}
		} else {
			y0, y1 := scaleRound(s.A.Y), scaleRound(s.B.Y)
			x := int(math.Floor(s.A.X - float64(w)/2 + 0.5))
			r = rect{x, min(y0, y1), x + w, max(y0, y1)}
		}
		r = rect{max(r.x0, 0), max(r.y0, 0), min(r.x1, pw), min(r.y1, ph)}
		if r.x0 < r.x1 && r.y0 < r.y1 {
			d.rects = append(d.rects, r)
		}
	}
	if len(d.rects) == 0 {
		return
	}
	sc.c.fillRects(sc.gtx.Ops, d.rects, col)
	if !sc.c.draw.recording {
		return
	}
	lo, hi := d.rects[0], d.rects[0]
	for _, r := range d.rects {
		lo = rect{min(lo.x0, r.x0), min(lo.y0, r.y0), 0, 0}
		hi = rect{0, 0, max(hi.x1, r.x1), max(hi.y1, r.y1)}
	}
	sc.c.draw.shapes = append(sc.c.draw.shapes, shapeRec{shapeDashes, col,
		f32.Pt(float32(lo.x0), float32(lo.y0)).Add(sc.off), f32.Pt(float32(hi.x1), float32(hi.y1)).Add(sc.off), len(d.rects), sc.over})
}

// fill paints f's polygon. A translucent colour is drawn as a browser blends it over the pane
// (theme.ForLinearBlend). Under the series that is all: the candles are drawn over it (measurements 30.11).
// Over them, as Measure's box and a selected box are, the parts on the candles are painted again
// (tintCandles), so that they are tinted as the canvas tints them.
func (sc *sceneCtx) fill(f *drawings.Fill) {
	sc.flush()
	d := &sc.c.draw.sd
	d.poly = d.poly[:0]
	for _, p := range f.P {
		x, y := sc.pt(p)
		d.poly = append(d.poly, f32.Pt(float32(x), float32(y)))
	}
	poly := sc.cutToPlot(d.poly)
	sc.paintPolygon(shapeFill, poly, sc.c.fillColour(f.Color, sc.c.Theme.Bg))
	if sc.over && sc.series && f.Color.A > 0 && f.Color.A < 255 && len(poly) >= 3 {
		d.clipPoly = append(d.clipPoly[:0], poly...)
		sc.tintCandles(d.clipPoly, f.Color)
	}
}

// tintCandles paints the parts of the fill poly, in device px, that are on the main series' candles and the
// volume's columns a second time: for the rising and falling candles and columns, in theme.ForLinearBlendOn's
// colour for that colour, clipped to the fill and to the pixels each colour finally has (finalRegions). What
// the first paint left there becomes what a browser shows for col over it. A series drawn as a line (Line,
// Area, Baseline, a study, the price line) keeps the first paint: its antialiased edges mix it with what is
// under, and the chart keeps no outline of its strokes to clip to.
func (sc *sceneCtx) tintCandles(poly []f32.Point, col color.NRGBA) {
	c, ops := sc.c, sc.gtx.Ops
	b := &c.batch
	box := bounds(poly)
	within := rect{int(math.Floor(float64(box.min.X))), int(math.Floor(float64(box.min.Y))),
		int(math.Ceil(float64(box.max.X))), int(math.Ceil(float64(box.max.Y)))}
	// The volume's columns show their colour blended over the pane.
	unders := []color.NRGBA{c.Theme.Up, c.Theme.Down,
		theme.InBrowser(c.Theme.VolumeUp, c.Theme.Bg), theme.InBrowser(c.Theme.VolumeDown, c.Theme.Bg)}
	// The body's order: the volume, then rising bodies, falling bodies, the rising parts over falling ones,
	// the borders.
	regions := finalRegions([]rectGroup{{b.upVol, 2}, {b.downVol, 3},
		{b.up, 0}, {b.down, 1}, {b.upOver, 0}, {b.upBorder, 0}, {b.downBorder, 1}}, within)
	for k, under := range unders {
		rs := regions[k]
		tint := c.fillColour(col, under)
		if tint.A == 0 || len(rs) == 0 {
			continue
		}
		var path clip.Path
		path.Begin(ops)
		for _, r := range rs {
			path.MoveTo(f32.Pt(float32(r.x0), float32(r.y0)))
			path.LineTo(f32.Pt(float32(r.x1), float32(r.y0)))
			path.LineTo(f32.Pt(float32(r.x1), float32(r.y1)))
			path.LineTo(f32.Pt(float32(r.x0), float32(r.y1)))
			path.Close()
		}
		rects := clip.Outline{Path: path.End()}.Op()
		var p clip.Path
		p.Begin(ops)
		addPolygon(&p, poly)
		in := clip.Outline{Path: p.End()}.Op().Push(ops)
		paint.FillShape(ops, tint, rects)
		in.Pop()
		if c.draw.recording {
			c.draw.shapes = append(c.draw.shapes, shapeRec{shapeFill, tint, box.min.Add(sc.off), box.max.Add(sc.off), len(rs), sc.over})
		}
	}
}

// rectGroup is rectangles the body paints in one colour, numbered by col.
type rectGroup struct {
	rs  []rect
	col int
}

// finalRegions is, for each colour, the pixels within box that it has once the body has painted groups in
// their order: each group's rectangles less those of every later group, which paint over them. No pixel is
// in two colours' regions, so a second paint over them tints each once.
func finalRegions(groups []rectGroup, box rect) map[int][]rect {
	clipTo := func(r rect) rect {
		return rect{max(r.x0, box.x0), max(r.y0, box.y0), min(r.x1, box.x1), min(r.y1, box.y1)}
	}
	empty := func(r rect) bool { return r.x0 >= r.x1 || r.y0 >= r.y1 }
	out := map[int][]rect{}
	var pieces, next []rect
	for gi, g := range groups {
		for _, r := range g.rs {
			if r = clipTo(r); empty(r) {
				continue
			}
			pieces = append(pieces[:0], r)
			for _, later := range groups[gi+1:] {
				for _, cut := range later.rs {
					if cut = clipTo(cut); empty(cut) {
						continue
					}
					next = next[:0]
					for _, p := range pieces {
						next = subtractRect(next, p, cut)
					}
					pieces, next = next, pieces
				}
			}
			out[g.col] = append(out[g.col], pieces...)
		}
	}
	return out
}

// subtractRect appends to dst the parts of p outside cut: up to four rectangles.
func subtractRect(dst []rect, p, cut rect) []rect {
	if cut.x0 >= p.x1 || cut.x1 <= p.x0 || cut.y0 >= p.y1 || cut.y1 <= p.y0 {
		return append(dst, p)
	}
	if cut.y0 > p.y0 {
		dst = append(dst, rect{p.x0, p.y0, p.x1, cut.y0})
	}
	if cut.y1 < p.y1 {
		dst = append(dst, rect{p.x0, cut.y1, p.x1, p.y1})
	}
	y0, y1 := max(p.y0, cut.y0), min(p.y1, cut.y1)
	if cut.x0 > p.x0 {
		dst = append(dst, rect{p.x0, y0, cut.x0, y1})
	}
	if cut.x1 < p.x1 {
		dst = append(dst, rect{cut.x1, y0, p.x1, y1})
	}
	return dst
}

// fillKey is a fill's colour over what is under it, and the pane.
type fillKey struct{ col, under, bg color.NRGBA }

// fillColour is col as it is drawn over under: theme.ForLinearBlend over the pane, theme.ForLinearBlendOn's
// second paint over a candle. Each is worked out once for each colour and theme.
func (c *Chart) fillColour(col, under color.NRGBA) color.NRGBA {
	k := fillKey{col, under, c.Theme.Bg}
	if out, ok := c.draw.fillCols[k]; ok {
		return out
	}
	if c.draw.fillCols == nil || len(c.draw.fillCols) >= 256 {
		c.draw.fillCols = map[fillKey]color.NRGBA{}
	}
	out := theme.ForLinearBlend(col, k.bg)
	if under != k.bg {
		out = theme.ForLinearBlendOn(col, k.bg, under)
	}
	c.draw.fillCols[k] = out
	return out
}

// paintPolygon fills one polygon.
func (sc *sceneCtx) paintPolygon(kind shapeKind, poly []f32.Point, col color.NRGBA) {
	if len(poly) < 3 {
		return
	}
	d := &sc.c.draw.sd
	d.starts = append(d.starts[:0], 0)
	sc.paintContours(kind, poly, d.starts, col)
	d.starts = d.starts[:0]
}

// dotRing is how wide a dot's ring is, in dp: (P), the measurements give the ring's colour only.
const dotRing = 1.0

// dot paints a dot and the ring around it.
func (sc *sceneCtx) dot(dt *drawings.Dot) {
	sc.flush()
	d := &sc.c.draw.sd
	x, y := sc.pt(dt.At)
	for _, ring := range [2]bool{true, false} {
		r, col := dt.R*sc.ratio, dt.Color
		if ring {
			r, col = (dt.R+dotRing)*sc.ratio, dt.Ring
		}
		if col.A == 0 || !(r > 0) {
			continue
		}
		d.poly = circlePoly(d.poly[:0], x, y, r)
		sc.paintPolygon(shapeDot, sc.cutToPlot(d.poly), col)
	}
}

// label draws l: its box, then its lines of text, turned by Angle about At, and puts the box's corners in
// l.Rect. Without lines, it draws the box alone.
func (sc *sceneCtx) label(l *drawings.Label, noLines bool) {
	sc.flush()
	c, gtx, d := sc.c, sc.gtx, &sc.c.draw.sd
	size := unit.Sp(l.Size)
	em := float64(gtx.Sp(size)) // device px
	gap := l.LineGap * sc.ratio
	if !(gap > 0) {
		gap = em
	}
	// Each line is laid out once, or found laid out by an earlier build, and drawn from its recording when
	// the box's size is known.
	d.texts = d.texts[:0]
	widest := 0.0
	for _, s := range l.Lines {
		t := c.draw.textCache.get(c, gtx, s, size, l.Color)
		d.texts = append(d.texts, t)
		widest = max(widest, float64(t.dims.Size.X))
	}
	padX, padY := l.PadX*sc.ratio, l.PadY*sc.ratio
	w := max(l.MinWidth*sc.ratio, widest+2*padX)
	h := 2*padY + em + float64(max(len(l.Lines)-1, 0))*gap
	ax, ay := sc.pt(l.At)
	left, top := ax-along(l.H, w), ay-along(l.V, h)
	if l.Angle == 0 {
		left, top = float64(scaleRound(left)), float64(scaleRound(top))
		w, h = float64(scaleRound(w)), float64(scaleRound(h))
	}
	sin, cos := math.Sincos(l.Angle)
	turn := func(x, y float64) (float64, float64) {
		dx, dy := x-ax, y-ay
		return ax + dx*cos - dy*sin, ay + dx*sin + dy*cos
	}
	corners := [4][2]float64{{left, top}, {left + w, top}, {left + w, top + h}, {left, top + h}}
	var box box32
	for i, p := range corners {
		x, y := turn(p[0], p[1])
		l.Rect[i] = drawings.Pt{X: x / sc.ratio, Y: y / sc.ratio}
		q := f32.Pt(float32(x), float32(y))
		if i == 0 {
			box = box32{q, q}
		}
		box.min = f32.Pt(min(box.min.X, q.X), min(box.min.Y, q.Y))
		box.max = f32.Pt(max(box.max.X, q.X), max(box.max.Y, q.Y))
	}
	if !box.overlaps(box32{max: f32.Pt(sc.pw, sc.ph)}) {
		return
	}
	if l.Box {
		r := l.Radius * sc.ratio
		if l.BoxLine.A > 0 {
			d.poly = roundRect(d.poly[:0], left, top, w, h, r, turn)
			sc.paintPolygon(shapeBox, sc.cutToPlot(d.poly), l.BoxLine)
			in := sc.ratio // a 1 dp line, (P)
			d.poly = roundRect(d.poly[:0], left+in, top+in, w-2*in, h-2*in, max(0, r-in), turn)
		} else {
			d.poly = roundRect(d.poly[:0], left, top, w, h, r, turn)
		}
		sc.paintPolygon(shapeBox, sc.cutToPlot(d.poly), l.BoxFill)
	}
	if noLines {
		return
	}
	ops := gtx.Ops
	t := op.Affine(f32.AffineId().Rotate(f32.Pt(float32(ax), float32(ay)), float32(l.Angle))).Push(ops)
	for i := range l.Lines {
		call, dims := d.texts[i].call, d.texts[i].dims
		lw := float64(dims.Size.X)
		var x float64
		switch l.Align {
		case drawings.AlignStart:
			x = left + padX
		case drawings.AlignEnd:
			x = left + w - padX - lw
		default:
			x = left + (w-lw)/2
		}
		// The em box's middle in the middle of its row.
		mid := top + lineMiddle(l, i, em/sc.ratio)*sc.ratio
		base := mid + d.texts[i].middle*em
		at := image.Pt(scaleRound(x), scaleRound(base)-(dims.Size.Y-dims.Baseline))
		drawAt(ops, call, at)
		if c.draw.recording {
			c.draw.shapes = append(c.draw.shapes, shapeRec{shapeText, l.Color,
				f32.Pt(float32(at.X), float32(at.Y)).Add(sc.off), f32.Pt(float32(at.X+dims.Size.X), float32(at.Y+dims.Size.Y)).Add(sc.off), 1, sc.over})
		}
	}
	t.Pop()
}

// lineMiddle is how far under a label's top the middle of line i's em box is, in dp, for an em of em dp:
// the middle of its row, under the padding and the lines before it, and half a dp lower, where
// TradingView's text with its middle baseline is (measurements 24.6: Measure's first line 15.5 under the
// top of its label, not 15; the comparison of PR 6, item 11).
func lineMiddle(l *drawings.Label, i int, em float64) float64 {
	gap := l.LineGap
	if !(gap > 0) {
		gap = em
	}
	return l.PadY + em/2 + float64(i)*gap + 0.5
}

// along is how far a label's point is from its start along a side of length n.
func along(a drawings.Align, n float64) float64 {
	switch a {
	case drawings.AlignMiddle:
		return n / 2
	case drawings.AlignEnd:
		return n
	}
	return 0
}

// cutToPlot is the convex polygon p cut to the plot, in a buffer of the layer's; empty if nothing of it with
// an area is inside.
func (sc *sceneCtx) cutToPlot(p []f32.Point) []f32.Point {
	d := &sc.c.draw.sd
	inside := true
	for _, q := range p {
		if q.X < 0 || q.Y < 0 || q.X > sc.pw || q.Y > sc.ph || q.X != q.X || q.Y != q.Y {
			inside = false
			break
		}
	}
	if inside {
		return p
	}
	a, b := d.cut[0][:0], d.cut[1][:0]
	a = cutEdge(a, p, 0, 0, false)
	b = cutEdge(b, a, 0, sc.pw, true)
	a = cutEdge(a[:0], b, 1, 0, false)
	b = cutEdge(b[:0], a, 1, sc.ph, true)
	d.cut[0], d.cut[1] = a, b
	if len(b) < 3 {
		return b[:0]
	}
	return b
}

// cutEdge appends to dst the polygon in cut by x (axis 0) or y (axis 1) at least at (upper false) or at most
// at (upper true): Sutherland–Hodgman.
func cutEdge(dst, in []f32.Point, axis int, at float32, upper bool) []f32.Point {
	coord := func(p f32.Point) float32 {
		if axis == 0 {
			return p.X
		}
		return p.Y
	}
	inside := func(p f32.Point) bool {
		if upper {
			return coord(p) <= at
		}
		return coord(p) >= at
	}
	cross := func(p, q f32.Point) f32.Point {
		t := (at - coord(p)) / (coord(q) - coord(p))
		if axis == 0 {
			return f32.Pt(at, p.Y+t*(q.Y-p.Y))
		}
		return f32.Pt(p.X+t*(q.X-p.X), at)
	}
	for i, cur := range in {
		prev := in[(i+len(in)-1)%len(in)]
		switch cin, pin := inside(cur), inside(prev); {
		case cin && pin:
			dst = append(dst, cur)
		case cin:
			dst = append(dst, cross(prev, cur), cur)
		case pin:
			dst = append(dst, cross(prev, cur))
		}
	}
	return dst
}

// bounds is the rectangle around pts, which aren't empty.
func bounds(pts []f32.Point) box32 {
	b := box32{pts[0], pts[0]}
	for _, p := range pts[1:] {
		b.min = f32.Pt(min(b.min.X, p.X), min(b.min.Y, p.Y))
		b.max = f32.Pt(max(b.max.X, p.X), max(b.max.Y, p.Y))
	}
	return b
}

// arcSteps is how many straight pieces a half circle of radius r px is cut into, so that none is more than
// 0.05 px inside the arc.
func arcSteps(r float64) int {
	if r <= 0.05 {
		return 2
	}
	return max(2, int(math.Ceil(math.Pi/(2*math.Acos(1-0.05/r)))))
}

// stadium appends the outline of the line from a to b, r px either side, with half discs at its ends: a
// convex polygon.
func stadium(dst []f32.Point, ax, ay, bx, by, r float64) []f32.Point {
	dx, dy := bx-ax, by-ay
	n := math.Hypot(dx, dy)
	if n == 0 {
		return circlePoly(dst, ax, ay, r)
	}
	dx, dy = dx/n, dy/n
	start := math.Atan2(dx, -dy) // the angle of the normal (−dy, dx)·(−1): the line's left side
	k := arcSteps(r)
	steps := halfTurn(k)
	arc := func(cx, cy, from float64) {
		if steps == nil {
			for i := 0; i <= k; i++ {
				a := from - math.Pi*float64(i)/float64(k)
				dst = append(dst, f32.Pt(float32(cx+r*math.Cos(a)), float32(cy+r*math.Sin(a))))
			}
			return
		}
		// The angle from − π·i/k, by the sum formulas: one sine and cosine an arc, not one a point.
		sf, cf := math.Sincos(from)
		for _, t := range steps {
			cos, sin := cf*t[0]+sf*t[1], sf*t[0]-cf*t[1]
			dst = append(dst, f32.Pt(float32(cx+r*cos), float32(cy+r*sin)))
		}
	}
	arc(bx, by, start)
	arc(ax, ay, start+math.Pi)
	return dst
}

// halfTurns is, for each k up to maxHalfTurn, the cosine and sine of π·i/k for i from 0 to k: the steps of a
// half circle cut into k pieces, which every stroke's round ends take.
var halfTurns = func() [][][2]float64 {
	t := make([][][2]float64, maxHalfTurn+1)
	for k := 1; k <= maxHalfTurn; k++ {
		t[k] = make([][2]float64, k+1)
		for i := range t[k] {
			s, c := math.Sincos(math.Pi * float64(i) / float64(k))
			t[k][i] = [2]float64{c, s}
		}
	}
	return t
}()

// maxHalfTurn is the most pieces halfTurns has a table for: arcSteps gives 15 for a line 8 px wide.
const maxHalfTurn = 64

// halfTurn is halfTurns' table for k, or nil past it.
func halfTurn(k int) [][2]float64 {
	if k < 1 || k > maxHalfTurn {
		return nil
	}
	return halfTurns[k]
}

// circlePoly appends a circle of radius r around x, y as a polygon.
func circlePoly(dst []f32.Point, x, y, r float64) []f32.Point {
	k := 2 * arcSteps(r)
	for i := range k {
		a := 2 * math.Pi * float64(i) / float64(k)
		dst = append(dst, f32.Pt(float32(x+r*math.Cos(a)), float32(y+r*math.Sin(a))))
	}
	return dst
}

// roundRect appends the rectangle from left, top, w by h, with corners of radius r, each point turned by
// turn, as a polygon.
func roundRect(dst []f32.Point, left, top, w, h, r float64, turn func(x, y float64) (float64, float64)) []f32.Point {
	r = max(0, min(r, w/2, h/2))
	add := func(x, y float64) {
		x, y = turn(x, y)
		dst = append(dst, f32.Pt(float32(x), float32(y)))
	}
	if r == 0 {
		add(left, top)
		add(left+w, top)
		add(left+w, top+h)
		add(left, top+h)
		return dst
	}
	k := max(1, arcSteps(r)/2)
	corner := func(cx, cy, from float64) {
		for i := 0; i <= k; i++ {
			a := from + math.Pi/2*float64(i)/float64(k)
			add(cx+r*math.Cos(a), cy+r*math.Sin(a))
		}
	}
	corner(left+w-r, top+r, -math.Pi/2)
	corner(left+w-r, top+h-r, 0)
	corner(left+r, top+h-r, math.Pi/2)
	corner(left+r, top+r, math.Pi)
	return dst
}

// handleBlue is the selected drawing's handles' line and ring (25.3).
var handleBlue = color.NRGBA{0x1e, 0x53, 0xe5, 0xff}

// handle draws h at the selected size or the hover size, with the ring of the handle under the pointer.
// A line around the handle is a disc of handleBlue with the pane's colour inside it, and the ring a disc at
// 0.2 under them: the inside covers what isn't line or ring.
func (sc *sceneCtx) handle(h drawings.Handle, selected, ring bool) {
	d := &sc.c.draw.sd
	x, y := sc.pt(h.At)
	r, line, side := drawings.HandleHoverR, drawings.HandleHoverLine, drawings.HandleHoverSquare
	if selected {
		r, line, side = drawings.HandleR, drawings.HandleLine, drawings.HandleSquare
	}
	shape := func(kind shapeKind, half, corner float64, col color.NRGBA) {
		half, corner = half*sc.ratio, corner*sc.ratio
		if h.Square {
			d.poly = roundRect(d.poly[:0], x-half, y-half, 2*half, 2*half, corner, noTurn)
		} else {
			d.poly = circlePoly(d.poly[:0], x, y, half)
		}
		sc.paintPolygon(kind, sc.cutToPlot(d.poly), col)
	}
	if ring {
		half, corner := drawings.HandleRingR+drawings.HandleRingLine/2, 0.0
		if h.Square {
			half, corner = drawings.HandleRingSquare/2+drawings.HandleRingLine/2, drawings.HandleRingSquareRadius+drawings.HandleRingLine/2
		}
		shape(shapeRing, half, corner, theme.ForLinearBlend(withAlpha(handleBlue, 51), sc.c.Theme.Bg)) // as a browser blends it
	}
	if h.Square {
		shape(shapeHandle, side/2+line/2, drawings.HandleSquareRadius+line/2, handleBlue)
		shape(shapeHandleFill, side/2-line/2, max(0, drawings.HandleSquareRadius-line/2), sc.c.Theme.Bg)
		return
	}
	shape(shapeHandle, r+line/2, 0, handleBlue)
	shape(shapeHandleFill, r-line/2, 0, sc.c.Theme.Bg)
}

// noTurn leaves a point where it is.
func noTurn(x, y float64) (float64, float64) { return x, y }

// figuresLabel is Chart.label with every digit in a cell as wide as the font's 0, centred in it:
// a drawing's label, whose numbers TradingView writes in figures of one width (the comparison of PR 6,
// item 7). Gio's shaper can't ask Inter for its tabular figures, so its proportional digits are placed so,
// as the kit's Figures places them; what isn't a digit keeps the advance the font gives it.
func (c *Chart) figuresLabel(gtx layout.Context, ops *op.Ops, s string, size unit.Sp, col color.NRGBA) layout.Dimensions {
	px := gtx.Sp(size)
	cell := c.figureCell(gtx, px)
	params := text.Parameters{Font: c.Theme.Font, PxPerEm: fixed.I(px), MaxLines: 1, MaxWidth: 1 << 20, Locale: gtx.Locale}
	c.shaper.LayoutString(params, s)
	var box image.Rectangle
	base := 0
	var buf [32]text.Glyph
	path := buf[:0]
	var pen fixed.Int26_6
	rest := s
	for g, ok := c.shaper.NextGlyph(); ok; g, ok = c.shaper.NextGlyph() {
		adv := g.Advance
		r, n := utf8.DecodeRuneInString(rest)
		switch {
		case g.Flags&text.FlagClusterBreak == 0 || g.Runes != 1 || rest == "":
			for i := 0; i < int(g.Runes) && rest != ""; i++ {
				_, k := utf8.DecodeRuneInString(rest)
				rest = rest[k:]
			}
			g.X = pen
		case r >= '0' && r <= '9':
			rest = rest[n:]
			g.X, adv = pen+(cell-g.Advance)/2, cell
		default:
			rest = rest[n:]
			g.X = pen
		}
		pen += adv
		rb := image.Rect(g.X.Floor(), int(g.Y)-g.Ascent.Ceil(), (g.X + g.Advance).Ceil(), int(g.Y)+g.Descent.Ceil())
		if box == (image.Rectangle{}) {
			box, base = rb, int(g.Y)
		}
		box = box.Union(rb)
		if len(path) == cap(path) {
			c.fillGlyphs(ops, path, col)
			path = path[:0]
		}
		path = append(path, g)
	}
	c.fillGlyphs(ops, path, col)
	box.Min.X, box.Max.X = min(box.Min.X, 0), max(box.Max.X, pen.Ceil()) // the cells from the pen's start
	return layout.Dimensions{Size: box.Size(), Baseline: box.Dy() - base}
}

// figureCell is how wide the regular font's 0 is at px pixels an em, kept for each size: the width of
// TradingView's figures, whose 0 measures 7.6 px at 12 px, against Inter's 7.57 (the comparison of PR 6,
// item 7). Inter's widest digit, its 4 at 7.75, made the labels 2 to 2.5 dp wider than TradingView's.
func (c *Chart) figureCell(gtx layout.Context, px int) fixed.Int26_6 {
	if w, ok := c.draw.figureCells[px]; ok {
		return w
	}
	params := text.Parameters{Font: c.Theme.Font, PxPerEm: fixed.I(px), MaxLines: 1, MaxWidth: 1 << 20, Locale: gtx.Locale}
	c.shaper.LayoutString(params, "0")
	var cell fixed.Int26_6
	for g, ok := c.shaper.NextGlyph(); ok; g, ok = c.shaper.NextGlyph() {
		cell += g.Advance
	}
	if c.draw.figureCells == nil {
		c.draw.figureCells = map[int]fixed.Int26_6{}
	}
	c.draw.figureCells[px] = cell
	return cell
}
