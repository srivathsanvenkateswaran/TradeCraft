package chart

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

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
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

var nan = math.NaN()

// batch is the chart's reusable drawing buffers.
type batch struct {
	up, down, upBorder, downBorder []rect        // the series
	upOver                         []rect        // the parts of rising candles that are over falling ones
	colored, coloredBorder         []colorRects  // bars in the colours studies give them (Study.BarColors)
	ohlc                           []rect        // Bars' lines and ticks, before ohlcBarRects cuts them
	hist                           []rect        // a histogram's columns, before histogram cuts them
	histGroups                     []colorRects  // a study's histogram's columns, by colour
	line, outline                  []f32.Point   // see drawLine: the points of the line, and of its pieces
	pieces, downPieces             [][]f32.Point // and those pieces, which are in outline
	above, below                   [][]f32.Point // what the fills reach up and down to; Area has only the first
	yang, yin                      [][]f32.Point // see kagiRuns, parts of line
	corners                        [][4]dash.Pt  // see kagiCorner
	markers                        []f32.Point   // where the dots of LineMarkers are
	bands                          []theme.Band
	pf                             []pfCell     // point & figure's boxes
	pfOver                         []rect       // what is on top of one of them
	pfStrokes                      [][4]dash.Pt // one diagonal of each X
	pfRings                        []rect       // the boxes with an O
	upVol, downVol, grid, dash     []rect
	percentBase                    []rect    // see percentBaseLine
	levels, separators             []rect    // see studyLevels and drawPanes
	tags                           []axisTag // see paneTags and lastPrice
	order                          []int     // see spreadTags
	middle, middleHalf             []rect    // see baselineMiddle
	gridCross                      [3][]rect // see drawGrid
	volRest, volCut, volOver       []rect    // see drawVolume
	xs                             []float64
	cols                           []scale.Column
	segs                           []dash.Seg
	spans                          [][2]int
	prof                           [profParts][]frect // see layoutProfile
}

// Layout draws the chart into gtx.Constraints.Max and handles its input. The body is drawn
// from a recording that is made again only when something it shows changes, so a frame where
// just the pointer moved costs no more than the overlay. One frame can hold the chart once:
// a second Layout in it can reset the recording the first one called.
func (c *Chart) Layout(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	c.wantFrame = time.Time{}
	c.takeRebuild()
	c.handleInput(gtx)
	paint.FillShape(gtx.Ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
	c.scratch.Reset()
	c.counting = false
	c.dots = false
	c.modes.hits = c.modes.hits[:0]
	if c.nextFrame(gtx) {
		c.addBody(gtx)
		c.drawOverlay(gtx, &c.last)
	} else if c.leg.hits, c.leg.ok = c.leg.hits[:0], false; c.status == NoPrices {
		// TradingView's legend has its title when no bar in view has a price.
		c.legendStatic(gtx, &c.last, []legendRow{{[]legendPart{c.legendTitlePart()}}})
	} else if c.data != nil && (c.status == NoBars || c.status == NothingToShow) {
		// TradingView keeps the title on a chart with nothing to draw, with "∅" for each value, and the
		// chart has no axes: the plot is all of it.
		f := c.last
		f.plot = image.Rectangle{Max: f.size}
		c.legendStatic(gtx, &f, c.emptyLegendRows())
	}
	if !c.dots {
		c.loadingSince = time.Time{}
	}
	c.addInput(gtx)
	return layout.Dimensions{Size: size}
}

// barColor is the colour of display bar i in f, which its price line and label have too. Where the
// whole line has one colour it is that.
//
// For Baseline it goes by the bar's price against the base's. With the scale inverted that isn't the
// colour the line has there, which goes by the side of the base on screen. TradingView has both.
//
// A colour a study gives the bar (Study.BarColors) doesn't change it: the browser's legend colours its values
// by the change, whatever colour the bar is drawn in. lastValueColor takes it.
func (c *Chart) barColor(f *frame, i int) color.NRGBA {
	var up bool
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area:
		return c.Theme.Accent
	case Baseline:
		up = c.disp.bars[i].Close >= f.middlePrice()
	default:
		up = c.disp.up(i)
	}
	if up {
		return c.Theme.Up
	}
	return c.Theme.Down
}

// lastValueColor is the colour of the price line and its tag at display bar i: the colour a study gives
// the bar, as the library's last value has the bar's own colour, or else barColor.
func (c *Chart) lastValueColor(f *frame, i int) color.NRGBA {
	if col := c.barCol(i); col != (color.NRGBA{}) {
		return col
	}
	return c.barColor(f, i)
}

// volume lays out the volume histogram on its own scale in the bottom quarter of the pane.
func (c *Chart) volume(f *frame) {
	b := &c.batch
	b.upVol, b.downVol = b.upVol[:0], b.downVol[:0]
	if f.volume {
		b.upVol, b.downVol = c.histogram(f, &f.vs, func(b *series.Candle) float64 { return b.Volume }, volumeUp, b.upVol, b.downVol)
	}
}

// drawVolume draws the volume histogram over the series and the price line, which are in the batch.
//
// Its colour is corrected for how Gio blends (see Theme.onBg), and that depends on what is under it. So
// the columns are cut along the bars, the price line and the line of percentBaseLine, and each part gets its
// own correction. The line in the middle of a Baseline chart is above all columns. Lines that aren't
// rectangles have no such part. Over them the colour is the background's.
func (c *Chart) drawVolume(ops *op.Ops, f *frame) {
	c.volume(f)
	b, th := &c.batch, &c.Theme
	var line color.NRGBA
	if len(b.dash) > 0 {
		line = c.lastValueColor(f, f.lineIdx)
	}
	for _, v := range []struct {
		cols []rect
		col  color.NRGBA
	}{{b.upVol, th.VolumeUp}, {b.downVol, th.VolumeDown}} {
		b.volRest = append(b.volRest[:0], v.cols...)
		over := func(rects []rect, col color.NRGBA) {
			if len(rects) == 0 {
				return
			}
			b.volCut, b.volOver = cutRects(b.volCut[:0], b.volOver[:0], b.volRest, rects, f.barReach())
			b.volRest, b.volCut = b.volCut, b.volRest
			c.fillRects(ops, b.volOver, theme.ForLinearBlend(v.col, col))
		}
		// What is on top first.
		over(b.dash, line)
		for _, g := range b.coloredBorder {
			over(g.rects, th.onBg(g.col))
		}
		over(b.upBorder, th.Up)
		over(b.downBorder, th.Down)
		for _, g := range b.colored {
			over(g.rects, th.onBg(g.col))
		}
		over(b.upOver, th.Up)
		over(b.down, th.Down)
		over(b.up, th.Up)
		over(b.percentBase, th.PercentBase)
		c.fillRects(ops, b.volRest, th.onBg(v.col))
	}
}

// barReach is more than the width of a bar with all its rectangles, in device pixels.
func (f *frame) barReach() int { return 2*f.px(f.view.Spacing) + 8 }

// cutRects appends the parts of rs that are outside under to out and those inside it to in. Both
// go from left to right, except that a rectangle can be up to reach pixels left of an earlier one.
// The rectangles of rs don't overlap. Those of under can, and what is inside two of them is in once.
func cutRects(out, in, rs, under []rect, reach int) ([]rect, []rect) {
	from := 0
	for _, r := range rs {
		for from < len(under) && under[from].x1 <= r.x0-reach {
			from++
		}
		n := len(in)
		for _, u := range under[from:] {
			if u.x0 >= r.x1+reach {
				break
			}
			if u.y1 <= r.y0 || u.y0 >= r.y1 || u.x1 <= r.x0 || u.x0 >= r.x1 {
				continue
			}
			in = appendUncovered(in, rect{max(r.x0, u.x0), max(r.y0, u.y0), min(r.x1, u.x1), min(r.y1, u.y1)}, in[n:])
		}
		out = appendUncovered(out, r, in[n:])
	}
	return out, in
}

// volumeUp is whether the volume of bar i has the up colour. That goes by close against open with every
// type, also where the bar's own colour doesn't.
func volumeUp(d *display, i int) bool { return !(d.bars[i].Close < d.bars[i].Open) }

// volumeColor is the colour of bar i's volume in labels. Its column is translucent.
func (c *Chart) volumeColor(i int) color.NRGBA {
	if volumeUp(&c.disp, i) {
		return withAlpha(c.Theme.VolumeUp, 255)
	}
	return withAlpha(c.Theme.VolumeDown, 255)
}

// histogram appends a column from 0 to value for each drawn bar to up, or to down if isUp says so.
// Zoomed out, several bars can share a pixel column. The later one is on
// top then, and what it covers of the others is cut away.
func (c *Chart) histogram(f *frame, ps *scale.PriceScale, value func(*series.Candle) float64, isUp func(d *display, i int) bool, up, down []rect) ([]rect, []rect) {
	c.histColumns(f, ps, f.dlo, f.dhi, func(i int) float64 { return value(&c.disp.bars[i]) })
	b := &c.batch
	for k, r := range b.hist {
		if r.y0 == r.y1 {
			continue
		}
		dst := &up
		if !isUp(&c.disp, f.dlo+k) {
			dst = &down
		}
		*dst = appendUncovered(*dst, r, b.histOver(k))
	}
	return up, down
}

// histColumns lays out a column from 0 to value(i) for i from lo to hi in batch's hist, one for each i,
// empty where there is no value.
func (c *Chart) histColumns(f *frame, ps *scale.PriceScale, lo, hi int, value func(i int) float64) {
	b := &c.batch
	b.xs = b.xs[:0]
	for i := lo; i <= hi; i++ {
		b.xs = append(b.xs, f.view.X(float64(i)))
	}
	b.cols = scale.HistogramColumns(b.xs, f.view.Spacing, f.ratio, b.cols)
	tick := f.lineWidth()
	topBase := f.px(ps.Y(0)) - tick/2
	botBase := topBase + tick
	b.hist = b.hist[:0]
	for k, col := range b.cols {
		r := rect{col.Left, topBase, col.Right + 1, topBase} // nothing, for a bar without a value
		if v := value(lo + k); finite(v) {
			if y := f.px(ps.Y(v)); y <= topBase {
				r.y0, r.y1 = y, botBase
			} else {
				r.y1 = y - tick/2 + tick
			}
		}
		b.hist = append(b.hist, r)
	}
}

// histOver is the columns of batch's hist after column k that are on top of a part of it.
func (b *batch) histOver(k int) []rect {
	end := k + 1
	for end < len(b.hist) && b.hist[end].x0 < b.hist[k].x1 {
		end++
	}
	return b.hist[k+1 : end]
}

// text shapes s and returns it as a macro with its size. The macro is in gtx.Ops.
// Gio's shaper caches recent layouts, so re-shaping the same labels each frame is cheap.
func (c *Chart) text(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	m := op.Record(gtx.Ops)
	d := c.label(gtx, gtx.Ops, s, size, col, w)
	return m.Stop(), d.Size
}

// axisText draws s in the axes' size, with its baseline from (x, base) on.
func (c *Chart) axisText(gtx layout.Context, s string, col color.NRGBA, w font.Weight, x, base int) {
	m := op.Record(gtx.Ops)
	d := c.label(gtx, gtx.Ops, s, fontSize, col, w)
	drawAt(gtx.Ops, m.Stop(), image.Pt(x, base-(d.Size.Y-d.Baseline)))
}

// axisValue is axisText for a text that is another one in nearly every frame while the chart moves: a label
// of the price axis with the last bar in view's price, its volume or an indicator's value, and the countdown.
//
// Gio keeps the path of a run of glyphs and builds a new one for a text it hasn't drawn yet, 40 KB or so of
// garbage each, and its renderer a new vertex buffer for that path. With an RSI and a MACD that was 460 KB
// in every frame of a pan. So such a text is painted glyph by glyph, each from a path that is kept
// (glyphPath), and has the pixels of the same text as one path.
func (c *Chart) axisValue(gtx layout.Context, s string, col color.NRGBA, w font.Weight, x, base int) {
	m := op.Record(gtx.Ops)
	fnt := c.Theme.Font
	fnt.Weight = w
	params := text.Parameters{Font: fnt, PxPerEm: fixed.I(gtx.Sp(fontSize)), MaxLines: 1, MaxWidth: 1 << 20, Locale: gtx.Locale}
	space := c.spaceGlyph(params)
	c.shaper.LayoutString(params, s)
	baseline, first := 0, true
	for g, ok := c.shaper.NextGlyph(); ok; g, ok = c.shaper.NextGlyph() {
		if first {
			baseline, first = int(g.Y), false
		}
		if g.Bounds.Min.X >= g.Bounds.Max.X {
			continue // a space
		}
		at := op.Offset(image.Pt(g.X.Floor(), int(g.Y))).Push(gtx.Ops)
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: c.glyphPath(space, g)}.Op())
		at.Pop()
	}
	drawAt(gtx.Ops, m.Stop(), image.Pt(x, base-baseline))
}

// glyphAt is a glyph, which has its font and size in its ID, and where between two pixels it starts, in
// 64ths of one.
type glyphAt struct {
	id     text.GlyphID
	phase  fixed.Int26_6
	offset fixed.Point26_6
}

// maxGlyphPaths is how many paths glyphPath keeps before it starts again. The digits, a point, a comma and a
// sign at each of the 64 places would be 832 for one size and weight, of 1 to 3 KB each.
const maxGlyphPaths = 2048

// glyphPath is the path of g alone, from the pixel it starts in on. The part of a pixel that g starts at is
// in the path, as a glyph's place after a space: Gio's renderer keeps a path's pixels whatever its offset
// is (v0.10.3, gpu.go), so the path is only ever moved by whole pixels. The chart keeps the paths itself:
// Gio's own 1,000 are shared with every other text of the window.
func (c *Chart) glyphPath(space text.GlyphID, g text.Glyph) clip.PathSpec {
	key := glyphAt{g.ID, g.X & 63, g.Offset}
	if p, ok := c.glyphPaths[key]; ok {
		return p
	}
	if c.glyphPaths == nil || len(c.glyphPaths) >= maxGlyphPaths {
		c.glyphPaths = map[glyphAt]clip.PathSpec{}
	}
	pair := [2]text.Glyph{{ID: space}, {ID: g.ID, X: key.phase, Offset: g.Offset}}
	p := c.shaper.Shape(pair[:])
	c.glyphPaths[key] = p
	return p
}

// spaceGlyph is the space's glyph in the font and size of params. It lays a text out, so it comes before
// the text that the glyphs are for.
func (c *Chart) spaceGlyph(params text.Parameters) text.GlyphID {
	key := spaceKey{params.PxPerEm, params.Font.Weight}
	space, ok := c.spaces[key]
	if ok {
		return space
	}
	c.shaper.LayoutString(params, " ")
	for g, more := c.shaper.NextGlyph(); more; g, more = c.shaper.NextGlyph() {
		space = g.ID
		break
	}
	for _, more := c.shaper.NextGlyph(); more; _, more = c.shaper.NextGlyph() {
	}
	if c.spaces == nil {
		c.spaces = map[spaceKey]text.GlyphID{}
	}
	c.spaces[key] = space
	return space
}

// axisFontPx is the size the axes' text is drawn in, in device pixels.
func axisFontPx(gtx layout.Context) float64 { return float64(gtx.Sp(fontSize)) }

// textMetrics is what a canvas' measureText gives for a string, in units of the font size. How the
// axes' labels are placed with it is ported from TradingView Lightweight Charts, Apache-2.0,
// src/model/text-width-cache.ts.
type textMetrics struct {
	width           float64
	ascent, descent float64 // how far the ink reaches above and below the baseline
	middle          float64 // how far above the baseline the middle of the em box is (textBaseline "middle")
}

// metrics measures s. It doesn't depend on the size the text is drawn in, as Gio doesn't hint.
func (c *Chart) metrics(gtx layout.Context, s string, w font.Weight) textMetrics {
	const em = 512 // device pixels, enough for the rounding to 1/64 of one not to matter
	fnt := c.Theme.Font
	fnt.Weight = w
	c.shaper.LayoutString(text.Parameters{Font: fnt, PxPerEm: em * 64, MaxLines: 1, MaxWidth: 1 << 20, Locale: gtx.Locale}, s)
	var m textMetrics
	top, bottom := math.Inf(1), math.Inf(-1)
	for g, ok := c.shaper.NextGlyph(); ok; g, ok = c.shaper.NextGlyph() {
		m.width += float64(g.Advance) / (64 * em)
		if g.Bounds.Min.Y < g.Bounds.Max.Y {
			top, bottom = min(top, float64(g.Bounds.Min.Y)/(64*em)), max(bottom, float64(g.Bounds.Max.Y)/(64*em))
		}
		if a, d := float64(g.Ascent), float64(g.Descent); a+d > 0 {
			m.middle = (a/(a+d) - d/(a+d)) / 2
		}
	}
	if top < bottom {
		m.ascent, m.descent = -top, bottom
	}
	return m
}

// inkMiddle is how far above the baseline the middle of the ink of s is, in device pixels, in the
// axes' size. A label is centred on a line by having its baseline that far below it, which is
// TextWidthCache.yMidCorrection. It measures the digits from 2 on as 0.
func (c *Chart) inkMiddle(gtx layout.Context, s string, w font.Weight) float64 {
	m := c.metrics(gtx, zeros(s, '2'), w)
	return float64((m.ascent - m.descent) / 2 * axisFontPx(gtx))
}

// axisTextWidth is the width of s in the axes' size and weight, in dp.
func (c *Chart) axisTextWidth(gtx layout.Context, f *frame, s string) float64 {
	return c.metrics(gtx, s, c.Theme.SmallWeight).width * axisFontPx(gtx) / f.ratio
}

// zeros is s with a 0 for every digit from first on, which the library measures so that labels don't
// change their size and place with each price.
func zeros(s string, first rune) string {
	return strings.Map(func(r rune) rune {
		if r >= first && r <= '9' {
			return '0'
		}
		return r
	}, s)
}

// measure is the size text drawn with text would have, without drawing it.
func (c *Chart) measure(gtx layout.Context, s string, w font.Weight) image.Point {
	return c.label(gtx, &c.scratch, s, fontSize, c.Theme.Text, w).Size
}

// label draws s on one line, as widget.Label does: the same glyph paths in the same places. It leaves out
// two things. One is looking for bitmap glyphs, for which Gio reads each outline of a new text a second
// time, and the bundled font has none. The other is the text for screen readers, which Gio only has on
// Android.
func (c *Chart) label(gtx layout.Context, ops *op.Ops, s string, size unit.Sp, col color.NRGBA, w font.Weight) layout.Dimensions {
	fnt := c.Theme.Font
	fnt.Weight = w
	c.shaper.LayoutString(text.Parameters{
		Font: fnt, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: 1 << 20, Locale: gtx.Locale,
	}, s)
	var box image.Rectangle
	base := 0
	// The same glyphs in other paths give other pixels, so a long text is cut where widget.Label cuts it.
	var buf [32]text.Glyph
	path := buf[:0]
	for g, ok := c.shaper.NextGlyph(); ok; g, ok = c.shaper.NextGlyph() {
		r := image.Rect(g.X.Floor(), int(g.Y)-g.Ascent.Ceil(), (g.X + g.Advance).Ceil(), int(g.Y)+g.Descent.Ceil())
		if box == (image.Rectangle{}) {
			box, base = r, int(g.Y)
		}
		box = box.Union(r)
		if len(path) == cap(path) {
			c.fillGlyphs(ops, path, col)
			path = path[:0]
		}
		path = append(path, g)
	}
	c.fillGlyphs(ops, path, col)
	return layout.Dimensions{Size: box.Size(), Baseline: box.Dy() - base}
}

// fillGlyphs paints glyphs of one line of text as one path.
func (c *Chart) fillGlyphs(ops *op.Ops, gs []text.Glyph, col color.NRGBA) {
	if len(gs) == 0 {
		return
	}
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(gs[0].X)/64, float32(gs[0].Y)))).Push(ops).Pop()
	paint.FillShape(ops, col, clip.Outline{Path: c.shaper.Shape(gs)}.Op())
}

func drawAt(ops *op.Ops, call op.CallOp, pt image.Point) {
	t := op.Offset(pt).Push(ops)
	call.Add(ops)
	t.Pop()
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// contrast picks black or white text for a label background, as Lightweight Charts does.
func contrast(bg color.NRGBA) color.NRGBA {
	l := 0.199*float64(bg.R) + 0.687*float64(bg.G) + 0.114*float64(bg.B)
	if l > 160 {
		return color.NRGBA{0, 0, 0, 255}
	}
	return color.NRGBA{255, 255, 255, 255}
}

// askFrame asks for a frame at at, and remembers the earliest one this Layout asked for (NextFrame).
func (c *Chart) askFrame(gtx layout.Context, at time.Time) {
	if c.wantFrame.IsZero() || at.Before(c.wantFrame) {
		c.wantFrame = at
	}
	gtx.Execute(op.InvalidateCmd{At: at})
}

// NextFrame is when the last Layout asked for its next frame: the countdown's second, the loading dots'
// step. A Layout with a disabled context, as under a modal popup, can't ask for it itself; its caller
// can.
func (c *Chart) NextFrame() (time.Time, bool) { return c.wantFrame, !c.wantFrame.IsZero() }
