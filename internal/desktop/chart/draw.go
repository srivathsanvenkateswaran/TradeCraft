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

	"tradecraft/internal/desktop/chart/scale"
)

var nan = math.NaN()

// rect is a device-pixel rectangle, max exclusive.
type rect struct{ x0, y0, x1, y1 int }

// batch is the chart's reusable per-frame buffers.
type batch struct {
	up, down, upVol, downVol, grid, dash []rect
	xs                                   []float64
	cols                                 []scale.Column
}

// Layout draws the chart into gtx.Constraints.Max and handles its input.
func (c *Chart) Layout(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	c.handleInput(gtx)
	paint.FillShape(gtx.Ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
	c.scratch.Reset()
	if f, ok := c.compute(gtx); ok {
		c.draw(gtx, &f)
	}
	return layout.Dimensions{Size: size}
}

func (c *Chart) draw(gtx layout.Context, f *frame) {
	ops := gtx.Ops
	r := f.ratio
	d := c.data
	lw := max(1, int(math.Floor(r))) // grid, crosshair and border width
	b := &c.batch
	px := func(v float64) int { return int(math.Round(v * r)) }

	// ---- plot ----
	pc := clip.Rect(f.plot).Push(ops)
	b.grid = b.grid[:0]
	for _, t := range f.ticks {
		y := px(t.Y) - lw/2
		b.grid = append(b.grid, rect{0, y, f.plot.Dx(), y + lw})
	}
	for _, l := range f.labels {
		x := px(l.X) - lw/2
		b.grid = append(b.grid, rect{x, 0, x + lw, f.plot.Dy()})
	}
	c.fillRects(ops, b.grid, c.Theme.Grid)

	c.volume(f)
	c.fillRects(ops, b.upVol, withAlpha(c.Theme.Up, c.Theme.VolumeAlpha))
	c.fillRects(ops, b.downVol, withAlpha(c.Theme.Down, c.Theme.VolumeAlpha))
	c.candles(f)
	c.fillRects(ops, b.up, c.Theme.Up)
	c.fillRects(ops, b.down, c.Theme.Down)
	for _, l := range d.Lines {
		c.strokeLine(ops, f, l)
	}

	// The dashed price line follows the last bar (priceLineSource: LastBar), in its colour.
	last := d.Bars[f.last]
	y := px(f.ps.Y(last.Close))
	b.dash = hDashes(b.dash[:0], 0, f.plot.Dx(), y-lw/2, lw, 2*lw, 2*lw)
	c.fillRects(ops, b.dash, c.barColor(f.last))

	// Crosshair (LargeDashed), vertical line on the hovered bar, horizontal at the pointer.
	if f.hover >= 0 {
		x := px(f.view.X(float64(f.hover))) - lw/2
		y := px(f.hoverY) - lw/2
		b.dash = hDashes(b.dash[:0], 0, f.plot.Dx(), y, lw, 6*lw, 6*lw)
		b.dash = vDashes(b.dash, x, 0, f.plot.Dy(), lw, 6*lw, 6*lw)
		c.fillRects(ops, b.dash, c.Theme.Crosshair)
	}
	pc.Pop()

	// ---- price axis ----
	ax := f.plot.Max.X
	paint.FillShape(ops, c.Theme.Border, clip.Rect{Min: image.Pt(ax, 0), Max: image.Pt(ax+lw, f.plot.Max.Y)}.Op())
	ac := clip.Rect{Min: image.Pt(ax, 0), Max: image.Pt(f.size.X, f.plot.Max.Y)}.Push(ops)
	for _, t := range f.ticks {
		call, sz := c.text(gtx, scale.FormatPrice(t.Price), fontSize, c.Theme.Text, font.Normal)
		drawAt(ops, call, image.Pt(ax+px(textInset), px(t.Y)-sz.Y/2))
	}
	// The tag shows the last visible bar's close in that bar's colour; overlays on the main
	// pane get no tag, as in the browser.
	tagCol := c.barColor(f.tagIdx)
	c.priceTag(gtx, f, f.ps.Y(d.Bars[f.tagIdx].Close), scale.FormatPrice(d.Bars[f.tagIdx].Close), tagCol, contrast(tagCol))
	if f.hover >= 0 {
		c.priceTag(gtx, f, f.hoverY, scale.FormatPrice(f.ps.Price(f.hoverY)), c.Theme.CrosshairLabel, contrast(c.Theme.CrosshairLabel))
	}
	ac.Pop()

	// ---- time axis ----
	ay := f.plot.Max.Y
	paint.FillShape(ops, c.Theme.Border, clip.Rect{Min: image.Pt(0, ay), Max: image.Pt(f.size.X, ay+lw)}.Op())
	tc := clip.Rect{Min: image.Pt(0, ay), Max: image.Pt(f.plot.Max.X, f.size.Y)}.Push(ops)
	yMid := ay + px(axisBorder+axisTick+timePadY+fontSize/2)
	for _, l := range f.labels {
		w := font.Normal
		if l.Bold {
			w = font.Bold
		}
		call, sz := c.text(gtx, l.Text, fontSize, c.Theme.Text, w)
		drawAt(ops, call, image.Pt(px(l.X)-sz.X/2, yMid-sz.Y/2))
	}
	if f.hover >= 0 {
		call, sz := c.text(gtx, scale.CrosshairTime(c.times[f.hover], d.Time), fontSize, contrast(c.Theme.CrosshairLabel), font.Normal)
		w := sz.X + 2*px(timePadX)
		x := px(f.view.X(float64(f.hover))) - w/2
		x = max(0, min(x, f.plot.Dx()-w))
		top, bot := ay+lw, ay+px(axisBorder+axisTick+fontSize+2*timePadY)
		paint.FillShape(ops, c.Theme.CrosshairLabel, clip.Rect{Min: image.Pt(x, top), Max: image.Pt(x+w, bot)}.Op())
		drawAt(ops, call, image.Pt(x+px(timePadX), (top+bot)/2-sz.Y/2))
	}
	tc.Pop()

	c.legend(gtx, f)
}

// barColor is the candle colour of bar i: up when it closed at or above its open.
func (c *Chart) barColor(i int) color.NRGBA {
	if b := c.data.Bars[i]; b.Close < b.Open {
		return c.Theme.Down
	}
	return c.Theme.Up
}

// candles fills the candle rectangles for the drawn bars with the candlestick renderer's
// pixel rules: body and wick widths from scale.CandleWidths, rounded edges, and the wick in
// two pieces above and below the body, so no rectangle overlaps another.
func (c *Chart) candles(f *frame) {
	b := &c.batch
	b.up, b.down = b.up[:0], b.down[:0]
	d := c.data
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
			bar := d.Bars[i]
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
		bar := d.Bars[i]
		x := int(math.Round(f.view.X(float64(i)) * r))
		yo, yc := py(bar.Open), py(bar.Close)
		top, bot := min(yo, yc), max(yo, yc)
		high, low := py(bar.High), py(bar.Low)
		dst := &b.up
		if bar.Close < bar.Open {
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
	d := c.data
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
		bar := d.Bars[f.dlo+k]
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

func (c *Chart) strokeLine(ops *op.Ops, f *frame, l Line) {
	r := float32(f.ratio)
	var p clip.Path
	p.Begin(ops)
	pen, drawn := false, false
	for i := f.dlo; i <= f.dhi && i < len(l.Values); i++ {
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

// priceTag is a filled label on the price axis centred on y (dp), as PriceAxisViewRenderer
// draws the last-value and crosshair labels: border, tick and paddings around the text, the
// outer corners rounded.
func (c *Chart) priceTag(gtx layout.Context, f *frame, y float64, s string, bg, fg color.NRGBA) {
	r := f.ratio
	call, sz := c.text(gtx, s, fontSize, fg, font.Normal)
	h := int(math.Round((fontSize + 2*tagPadY) * r))
	if line := max(1, int(math.Floor(r))); h%2 != line%2 {
		h++
	}
	top := int(math.Round(y*r)) - h/2
	ax := f.plot.Max.X
	w := int(math.Round((axisBorder+axisTick+2*axisPadInner)*r)) + sz.X
	rad := int(math.Round(2 * r))
	paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: image.Rect(ax, top, ax+w, top+h), NE: rad, SE: rad}.Op(gtx.Ops))
	drawAt(gtx.Ops, call, image.Pt(ax+int(math.Round(textInset*r)), top+(h-sz.Y)/2))
}

// legend is the top-left block of web/js/chart.js's updateLegend: name · tf · source, then
// OHLC and change for the hovered (or last) bar, then one row per overlay.
func (c *Chart) legend(gtx layout.Context, f *frame) {
	d := c.data
	i := f.hover
	if i < 0 {
		i = f.last
	}
	bar := d.Bars[i]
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
		prev := d.Bars[i-1].Close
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
		x, y = gtx.Dp(8), y+rowH
		put(l.Label, 12, c.Theme.Muted, font.Normal, gtx.Dp(8))
		v := nan
		if i < len(l.Values) {
			v = l.Values[i]
		}
		put(scale.FormatPrice(v), 12, l.Color, font.Normal, 0)
	}
}

// text shapes s and returns it as a macro with its size. Gio's shaper caches recent layouts, so
// re-shaping the same labels each frame is cheap.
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

// fillRects paints rectangles in one colour, as one path or one clip.Rect each (BatchPaths).
func (c *Chart) fillRects(ops *op.Ops, rs []rect, col color.NRGBA) {
	if len(rs) == 0 {
		return
	}
	if !c.BatchPaths {
		for _, r := range rs {
			paint.FillShape(ops, col, clip.Rect{Min: image.Pt(r.x0, r.y0), Max: image.Pt(r.x1, r.y1)}.Op())
		}
		return
	}
	var p clip.Path
	p.Begin(ops)
	for _, r := range rs {
		if r.x1 <= r.x0 || r.y1 <= r.y0 {
			continue
		}
		p.MoveTo(f32.Pt(float32(r.x0), float32(r.y0)))
		p.LineTo(f32.Pt(float32(r.x1), float32(r.y0)))
		p.LineTo(f32.Pt(float32(r.x1), float32(r.y1)))
		p.LineTo(f32.Pt(float32(r.x0), float32(r.y1)))
		p.Close()
	}
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
}

func hDashes(dst []rect, x0, x1, y, w, on, off int) []rect {
	for x := x0; x < x1; x += on + off {
		dst = append(dst, rect{x, y, min(x+on, x1), y + w})
	}
	return dst
}

func vDashes(dst []rect, x, y0, y1, w, on, off int) []rect {
	for y := y0; y < y1; y += on + off {
		dst = append(dst, rect{x, y, x + w, min(y+on, y1)})
	}
	return dst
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
