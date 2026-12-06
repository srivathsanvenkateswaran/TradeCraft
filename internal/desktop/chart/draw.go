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
)

var nan = math.NaN()

// batch is the chart's reusable drawing buffers.
type batch struct {
	up, down, upVol, downVol, grid, dash []rect
	xs                                   []float64
	cols                                 []scale.Column
	segs                                 []dash.Seg
	spans                                [][2]int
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

// barColor is the colour of display bar i.
func (c *Chart) barColor(i int) color.NRGBA {
	if c.disp.up(i) {
		return c.Theme.Up
	}
	return c.Theme.Down
}

// candles fills the candle rectangles for the drawn bars with the candlestick renderer's
// pixel rules: body and wick widths from scale.CandleWidths, rounded edges, and the wick in
// two pieces above and below the body, so no rectangle overlaps another.
func (c *Chart) candles(f *frame) {
	b := &c.batch
	b.up, b.down = b.up[:0], b.down[:0]
	d := &c.disp
	r := f.ratio
	py := func(p float64) int { return int(math.Round(f.ps.Y(p) * r)) }
	if f.view.Spacing*r < 1 {
		// Several bars per device pixel column: merge each column into one bar.
		col := math.MinInt
		var o, h, l, cl float64
		flush := func() {
			if col == math.MinInt {
				return
			}
			rr := rect{col, py(h), col + 1, py(l) + 1}
			if cl >= o {
				b.up = append(b.up, rr)
			} else {
				b.down = append(b.down, rr)
			}
		}
		for i := f.dlo; i <= f.dhi; i++ {
			bar := d.bars[i]
			x := int(math.Round(f.view.X(float64(i)) * r))
			if x != col {
				flush()
				col, o, h, l, cl = x, bar.Open, bar.High, bar.Low, bar.Close
				continue
			}
			h, l, cl = math.Max(h, bar.High), math.Min(l, bar.Low), bar.Close
		}
		flush()
		return
	}
	body, wick := scale.CandleWidths(f.view.Spacing, r)
	for i := f.dlo; i <= f.dhi; i++ {
		bar := d.bars[i]
		x := int(math.Round(f.view.X(float64(i)) * r))
		yo, yc := py(bar.Open), py(bar.Close)
		top, bot := min(yo, yc), max(yo, yc)
		high, low := py(bar.High), py(bar.Low)
		dst := &b.up
		if !d.up(i) {
			dst = &b.down
		}
		left := x - body/2
		*dst = append(*dst, rect{left, top, left + body, bot + 1})
		wl := x - wick/2
		if high < top {
			*dst = append(*dst, rect{wl, high, wl + wick, top})
		}
		if low > bot {
			*dst = append(*dst, rect{wl, bot + 1, wl + wick, low + 1})
		}
	}
}

// volume lays out the volume histogram on its own scale in the bottom 18% of the pane.
func (c *Chart) volume(f *frame) {
	b := &c.batch
	b.upVol, b.downVol = b.upVol[:0], b.downVol[:0]
	if !f.volume {
		return
	}
	r := f.ratio
	b.xs = b.xs[:0]
	for i := f.dlo; i <= f.dhi; i++ {
		b.xs = append(b.xs, f.view.X(float64(i)))
	}
	b.cols = scale.HistogramColumns(b.xs, f.view.Spacing, r, b.cols)
	tick := max(1, int(math.Floor(r)))
	base := int(math.Round(f.vs.Y(0) * r))
	topBase := base - tick/2
	botBase := topBase + tick
	for k, col := range b.cols {
		bar := c.disp.bars[f.dlo+k]
		y := int(math.Round(f.vs.Y(bar.Volume) * r))
		var rr rect
		if y <= topBase {
			rr = rect{col.Left, y, col.Right + 1, botBase}
		} else {
			rr = rect{col.Left, topBase, col.Right + 1, y - tick/2 + tick}
		}
		if bar.Close >= bar.Open {
			b.upVol = append(b.upVol, rr)
		} else {
			b.downVol = append(b.downVol, rr)
		}
	}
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
