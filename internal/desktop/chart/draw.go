package chart

import (
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

var nan = math.NaN()

// batch is the chart's reusable drawing buffers.
type batch struct {
	up, down, upBorder, downBorder []rect        // the series
	ohlc                           []rect        // Bars' lines and ticks, before ohlcBarRects cuts them
	hist                           []rect        // a histogram's columns, before histogram cuts them
	line, outline                  []f32.Point   // see drawLine: the points of the line, and of its pieces
	pieces, downPieces             [][]f32.Point // and those pieces, which are in outline
	bands                          []theme.Band
	pf                             []pfCell     // point & figure's boxes
	pfOver                         []rect       // what is on top of one of them
	pfStrokes                      [][4]dash.Pt // one diagonal of each X
	upVol, downVol, grid, dash     []rect
	xs                             []float64
	cols                           []scale.Column
	segs                           []dash.Seg
	spans                          [][2]int
}

// Layout draws the chart into gtx.Constraints.Max and handles its input. The body is drawn
// from a recording that is made again only when something it shows changes, so a frame where
// just the pointer moved costs no more than the overlay. One frame can hold the chart once:
// a second Layout in it can reset the recording the first one called.
func (c *Chart) Layout(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	c.handleInput(gtx)
	paint.FillShape(gtx.Ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
	c.scratch.Reset()
	if c.nextFrame(gtx) {
		c.addBody(gtx)
		c.drawOverlay(gtx, &c.last)
	}
	return layout.Dimensions{Size: size}
}

// barColor is the colour of display bar i, which its price line and label have too. Where the
// whole line has one colour it is that.
func (c *Chart) barColor(i int) color.NRGBA {
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area:
		return c.Theme.Accent
	}
	if c.disp.up(i) {
		return c.Theme.Up
	}
	return c.Theme.Down
}

// volume lays out the volume histogram on its own scale in the bottom 18% of the pane.
func (c *Chart) volume(f *frame) {
	b := &c.batch
	b.upVol, b.downVol = b.upVol[:0], b.downVol[:0]
	if f.volume {
		b.upVol, b.downVol = c.histogram(f, &f.vs, func(b *series.Candle) float64 { return b.Volume }, b.upVol, b.downVol)
	}
}

// histogram appends a column from 0 to value for each drawn bar to up, or to down if the bar
// closed below its open. Zoomed out, several bars can share a pixel column. The later one is on
// top then, and what it covers of the others is cut away.
func (c *Chart) histogram(f *frame, ps *scale.PriceScale, value func(*series.Candle) float64, up, down []rect) ([]rect, []rect) {
	b := &c.batch
	b.xs = b.xs[:0]
	for i := f.dlo; i <= f.dhi; i++ {
		b.xs = append(b.xs, f.view.X(float64(i)))
	}
	b.cols = scale.HistogramColumns(b.xs, f.view.Spacing, f.ratio, b.cols)
	tick := f.lineWidth()
	topBase := f.px(ps.Y(0)) - tick/2
	botBase := topBase + tick
	b.hist = b.hist[:0]
	for k, col := range b.cols {
		r := rect{col.Left, topBase, col.Right + 1, topBase} // nothing, for a bar without a value
		if v := value(&c.disp.bars[f.dlo+k]); finite(v) {
			if y := f.px(ps.Y(v)); y <= topBase {
				r.y0, r.y1 = y, botBase
			} else {
				r.y1 = y - tick/2 + tick
			}
		}
		b.hist = append(b.hist, r)
	}
	for k, r := range b.hist {
		if r.y0 == r.y1 {
			continue
		}
		end := k + 1
		for end < len(b.hist) && b.hist[end].x0 < r.x1 {
			end++
		}
		dst := &up
		if bar := &c.disp.bars[f.dlo+k]; bar.Close < bar.Open {
			dst = &down
		}
		*dst = appendUncovered(*dst, r, b.hist[k+1:end])
	}
	return up, down
}

func (c *Chart) strokeLine(ops *op.Ops, f *frame, l Overlay) {
	r := float32(f.ratio)
	var p clip.Path
	p.Begin(ops)
	pen, drawn := false, false
	for i := f.dlo; i <= f.dhi; i++ {
		v := l.Values[i]
		if math.IsNaN(v) || math.IsInf(v, 0) {
			pen = false
			continue
		}
		pt := f32.Pt(float32(f.view.X(float64(i)))*r, float32(f.ps.Y(v))*r)
		if pen {
			p.LineTo(pt)
		} else {
			p.MoveTo(pt)
			pen = true
		}
		drawn = true
	}
	spec := p.End()
	if drawn {
		paint.FillShape(ops, l.Color, clip.Stroke{Path: spec, Width: l.Width * r}.Op())
	}
}

// legend is the top-left block of web/js/chart.js's updateLegend: name · tf · source, then
// OHLC and change for the hovered (or last) bar, then one row per overlay.
func (c *Chart) legend(gtx layout.Context, f *frame) {
	d := c.data
	i := f.hover
	if i < 0 {
		i = f.last
	}
	bar := c.disp.bars[i]
	x, y := gtx.Dp(8), gtx.Dp(6)
	rowH := gtx.Dp(20)
	put := func(s string, size unit.Sp, col color.NRGBA, w font.Weight, gap int) {
		call, sz := c.text(gtx, s, size, col, w)
		drawAt(gtx.Ops, call, image.Pt(x, y+(rowH-sz.Y)/2))
		x += sz.X + gap
	}
	tick := d.Symbol
	if k := strings.IndexByte(tick, ':'); k >= 0 {
		tick = tick[k+1:]
	}
	put(tick+" · "+d.Tf+" · "+d.Provider, 13, c.Theme.Text, font.SemiBold, gtx.Dp(8))
	col := c.Theme.Text // no previous bar: no change, default colour
	chg := nan
	if i > 0 {
		prev := c.disp.bars[i-1].Close
		chg = (bar.Close - prev) / prev * 100
		col = c.Theme.Up
		if chg < 0 {
			col = c.Theme.Down
		}
	}
	for _, v := range []struct {
		k string
		v float64
	}{{"O", bar.Open}, {"H", bar.High}, {"L", bar.Low}, {"C", bar.Close}} {
		put(v.k, 12, c.Theme.Muted, font.Normal, gtx.Dp(2))
		put(scale.FormatPrice(v.v), 12, col, font.Normal, gtx.Dp(6))
	}
	put(scale.FormatPct(chg), 12, col, font.Normal, 0)
	for _, l := range d.Lines {
		if !c.shows(l) {
			continue
		}
		x, y = gtx.Dp(8), y+rowH
		put(l.Label, 12, c.Theme.Muted, font.Normal, gtx.Dp(8))
		put(scale.FormatPrice(l.Values[i]), 12, l.Color, font.Normal, 0)
	}
}

// text shapes s and returns it as a macro with its size. The macro is in gtx.Ops.
// Gio's shaper caches recent layouts, so re-shaping the same labels each frame is cheap.
func (c *Chart) text(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	m := op.Record(gtx.Ops)
	sz := c.label(gtx, gtx.Ops, s, size, col, w)
	return m.Stop(), sz
}

// measure is the size text drawn with text would have, without drawing it.
func (c *Chart) measure(gtx layout.Context, s string, w font.Weight) image.Point {
	return c.label(gtx, &c.scratch, s, fontSize, c.Theme.Text, w)
}

func (c *Chart) label(gtx layout.Context, ops *op.Ops, s string, size unit.Sp, col color.NRGBA, w font.Weight) image.Point {
	gtx.Ops = ops
	cm := op.Record(ops)
	paint.ColorOp{Color: col}.Add(ops)
	mat := cm.Stop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	fnt := c.Theme.Font
	fnt.Weight = w
	return widget.Label{MaxLines: 1}.Layout(gtx, c.shaper, fnt, size, s, mat).Size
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
