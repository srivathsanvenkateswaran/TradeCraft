package chart

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/series"
)

// Theme is the dark theme of web/css/app.css and the Lightweight Charts options in web/js/chart.js.
type Theme struct {
	Bg, Text, Muted, Border, Grid, Up, Down, Crosshair, CrosshairLabel color.NRGBA
	Font                                                               font.Font
}

// Dark is the TradingView-style dark theme the browser UI uses.
var Dark = Theme{
	Bg:             Hex("#131722"),
	Text:           Hex("#d1d4dc"),
	Muted:          Hex("#787b86"),
	Border:         Hex("#2a2e39"),
	Grid:           color.NRGBA{42, 46, 57, 153}, // rgba(42,46,57,0.6)
	Up:             Hex("#089981"),
	Down:           Hex("#f23645"),
	Crosshair:      Hex("#9598a1"),
	CrosshairLabel: Hex("#131722"),
}

// Hex parses #rrggbb or #rrggbbaa.
func Hex(s string) color.NRGBA {
	s = strings.TrimPrefix(s, "#")
	var v [4]uint8
	v[3] = 255
	for i := 0; i+1 < len(s) && i < 8; i += 2 {
		var b uint8
		for _, c := range s[i : i+2] {
			b <<= 4
			switch {
			case c >= '0' && c <= '9':
				b |= uint8(c - '0')
			case c >= 'a' && c <= 'f':
				b |= uint8(c - 'a' + 10)
			case c >= 'A' && c <= 'F':
				b |= uint8(c - 'A' + 10)
			}
		}
		v[i/2] = b
	}
	return color.NRGBA{v[0], v[1], v[2], v[3]}
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// Line is an overlay series (an indicator output), one value per bar, NaN where empty.
type Line struct {
	Label  string
	Color  color.NRGBA
	Width  float32 // in dp
	Values []float64
}

// Data is what the chart shows.
type Data struct {
	Symbol, Tf, Provider string
	Bars                 []series.Candle
	Lines                []Line
	Loc                  *time.Location // time zone for axis labels
	Intraday             bool
	weights              []uint8
}

// Chart is the chart widget. The zero value is not usable; call New.
type Chart struct {
	Theme  Theme
	shaper *text.Shaper

	data  *Data
	view  View
	fresh bool // set the initial view on the next layout

	hover    f32.Point
	hovering bool
	dragging bool
	dragX    float32

	pendingZoom []zoomReq

	minSpacing, maxSpacing float64
	lastVisible            int

	up, down, upVol, downVol, grid, dash []rect
	pts                                  []f32.Point
}

type zoomReq struct {
	factor float64
	x      float32
}

type rect struct{ x0, y0, x1, y1 float32 }

// New makes a chart that draws text with shaper.
func New(shaper *text.Shaper, th Theme) *Chart {
	return &Chart{Theme: th, shaper: shaper}
}

// SetData replaces the chart's data and resets the view to the latest bars.
func (c *Chart) SetData(d *Data) {
	if d.Loc == nil {
		d.Loc = time.UTC
	}
	d.weights = TimeWeights(d.Bars, d.Loc)
	c.data = d
	c.fresh = true
}

// Data is the chart's data, nil before SetData.
func (c *Chart) Data() *Data { return c.data }

// Zoom queues a zoom by factor anchored at window x (a pinch gesture). It applies on the next layout.
func (c *Chart) Zoom(factor float64, x float32) {
	c.pendingZoom = append(c.pendingZoom, zoomReq{factor, x})
}

// SetHover puts the crosshair at window pixel pt, as if the pointer were there (for screenshots).
func (c *Chart) SetHover(pt f32.Point) { c.hover, c.hovering = pt, true }

// Pan scrolls by dx device pixels (used by the benchmark).
func (c *Chart) Pan(dx float64) {
	c.view.Pan(dx)
	if c.data != nil {
		c.view.Clamp(len(c.data.Bars))
	}
}

// ZoomAt zooms by factor at plot x right away (used by the benchmark).
func (c *Chart) ZoomAt(factor, x float64) {
	c.view.Zoom(factor, x, c.minSpacing, c.maxSpacing)
	if c.data != nil {
		c.view.Clamp(len(c.data.Bars))
	}
}

// VisibleBars is how many bars the last frame drew.
func (c *Chart) VisibleBars() int { return c.lastVisible }

// PlotWidth is the plot width of the last frame, in px.
func (c *Chart) PlotWidth() float64 { return c.view.Width }

// Layout draws the chart into gtx.Constraints.Max and handles its input.
func (c *Chart) Layout(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	scale := gtx.Metric.PxPerDp
	c.minSpacing, c.maxSpacing = 0.5*float64(scale), 50*float64(scale)
	paint.FillShape(gtx.Ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
	if c.data == nil || len(c.data.Bars) == 0 {
		return layout.Dimensions{Size: size}
	}
	d := c.data
	n := len(d.Bars)

	// Layout: plot, price axis on the right, time axis at the bottom.
	axisW := c.priceAxisWidth(gtx)
	axisH := gtx.Dp(28)
	plot := image.Rect(0, 0, size.X-axisW, size.Y-axisH)
	if plot.Dx() < 10 || plot.Dy() < 10 {
		return layout.Dimensions{Size: size}
	}
	c.view.Width = float64(plot.Dx())
	if c.fresh {
		c.view.Spacing = 6 * float64(scale) // Lightweight Charts' default bar spacing
		c.view.Right = float64(n-1) + 8     // rightOffset: 8 in web/js/chart.js
		c.fresh = false
	}

	c.handleInput(gtx, size)

	lo, hi := c.view.Visible(n)
	c.lastVisible = max(0, hi-lo+1)
	if lo > hi {
		return layout.Dimensions{Size: size}
	}

	// Autoscale on the visible bars (and overlays), like Lightweight Charts' default.
	pmin, pmax := math.Inf(1), math.Inf(-1)
	vmax := 0.0
	for i := lo; i <= hi; i++ {
		b := d.Bars[i]
		pmin, pmax = math.Min(pmin, b.Low), math.Max(pmax, b.High)
		vmax = math.Max(vmax, b.Volume)
	}
	for _, l := range d.Lines {
		for i := lo; i <= hi && i < len(l.Values); i++ {
			if v := l.Values[i]; !math.IsNaN(v) {
				pmin, pmax = math.Min(pmin, v), math.Max(pmax, v)
			}
		}
	}
	ps := NewPriceScale(0, float64(plot.Dy()), pmin, pmax)
	// Volume sits in the bottom 18% of the plot (scaleMargins top 0.82).
	volTop := float64(plot.Dy()) * 0.82
	volY := func(v float64) float32 {
		if vmax <= 0 {
			return float32(plot.Dy())
		}
		return float32(volTop + (1-v/vmax)*(float64(plot.Dy())-volTop))
	}

	lineW := float32(max(1, math.Floor(float64(scale))))
	ticks, _ := PriceTicks(ps.Price(float64(plot.Dy())), ps.Price(0), max(2, plot.Dy()/gtx.Dp(36)))
	marks := TimeMarks(c.view, d.Bars, d.weights, lo, hi, float64(gtx.Dp(70)), d.Loc)

	// ---- plot area ----
	pc := clip.Rect(plot).Push(gtx.Ops)
	c.grid = c.grid[:0]
	for _, p := range ticks {
		y := snap(ps.Y(p))
		c.grid = append(c.grid, rect{0, y, float32(plot.Dx()), y + lineW})
	}
	for _, m := range marks {
		x := snap(c.view.X(float64(m.Index)))
		c.grid = append(c.grid, rect{x, 0, x + lineW, float32(plot.Dy())})
	}
	fillRects(gtx.Ops, c.grid, c.Theme.Grid)

	c.bars(gtx, lo, hi, ps, volY)
	fillRects(gtx.Ops, c.upVol, withAlpha(c.Theme.Up, 0x73))
	fillRects(gtx.Ops, c.downVol, withAlpha(c.Theme.Down, 0x73))
	fillRects(gtx.Ops, c.up, c.Theme.Up)
	fillRects(gtx.Ops, c.down, c.Theme.Down)

	for _, l := range d.Lines {
		c.strokeLine(gtx, l, lo, hi, ps, float32(l.Width)*scale)
	}

	last := d.Bars[n-1]
	lastCol := c.Theme.Up
	if last.Close < last.Open {
		lastCol = c.Theme.Down
	}
	// Last-price line: dashed (LineStyle.Dashed is 2px on, 2px off per px of width), bar coloured.
	ly := snap(ps.Y(last.Close))
	c.dash = hDashes(c.dash[:0], 0, float32(plot.Dx()), ly, lineW, 2*lineW, 2*lineW)
	fillRects(gtx.Ops, c.dash, lastCol)

	hoverIdx := -1
	if c.hovering && !c.dragging && image.Pt(int(c.hover.X), int(c.hover.Y)).In(plot) {
		// Crosshair (LargeDashed: 6px on, 6px off), vertical line snapped to the bar.
		hoverIdx = int(math.Round(c.view.Index(float64(c.hover.X))))
		hoverIdx = max(0, min(hoverIdx, n-1))
		x := snap(c.view.X(float64(hoverIdx)))
		y := snap(float64(c.hover.Y))
		c.dash = hDashes(c.dash[:0], 0, float32(plot.Dx()), y, lineW, 6*lineW, 6*lineW)
		c.dash = vDashes(c.dash, x, 0, float32(plot.Dy()), lineW, 6*lineW, 6*lineW)
		fillRects(gtx.Ops, c.dash, c.Theme.Crosshair)
	}
	pc.Pop()

	// ---- price axis ----
	ax := plot.Max.X
	paint.FillShape(gtx.Ops, c.Theme.Border, clip.Rect{Min: image.Pt(ax, 0), Max: image.Pt(ax+int(lineW), size.Y-axisH)}.Op())
	padX := gtx.Dp(8)
	// Tags on the axis (last price, overlay values, crosshair) hide the tick labels they cover,
	// as on the browser chart.
	tags := []float64{ps.Y(last.Close)}
	for _, l := range d.Lines {
		if v := lastValue(l.Values); !math.IsNaN(v) {
			tags = append(tags, ps.Y(v))
		}
	}
	if hoverIdx >= 0 {
		tags = append(tags, float64(c.hover.Y))
	}
	tagH := float64(gtx.Sp(11) + gtx.Dp(6))
	for _, p := range ticks {
		y := ps.Y(p)
		if y < 8 || y > float64(plot.Dy())-8 {
			continue
		}
		covered := false
		for _, ty := range tags {
			covered = covered || math.Abs(ty-y) < tagH
		}
		if covered {
			continue
		}
		call, sz := c.text(gtx, FormatPrice(p), 11, c.Theme.Text, font.Normal) // the browser formats ticks with fmtPrice too
		drawAt(gtx.Ops, call, image.Pt(ax+padX, int(y)-sz.Y/2))
	}
	for _, l := range d.Lines {
		if v := lastValue(l.Values); !math.IsNaN(v) {
			c.axisLabel(gtx, ax, axisW, ps.Y(v), FormatPrice(v), l.Color, contrast(l.Color))
		}
	}
	c.axisLabel(gtx, ax, axisW, ps.Y(last.Close), FormatPrice(last.Close), lastCol, contrast(lastCol))
	if hoverIdx >= 0 {
		c.axisLabel(gtx, ax, axisW, float64(c.hover.Y), FormatPrice(ps.Price(float64(c.hover.Y))), c.Theme.CrosshairLabel, color.NRGBA{255, 255, 255, 255})
	}

	// ---- time axis ----
	ay := plot.Max.Y
	paint.FillShape(gtx.Ops, c.Theme.Border, clip.Rect{Min: image.Pt(0, ay), Max: image.Pt(size.X, ay+int(lineW))}.Op())
	// The crosshair's time tag hides the marks it covers.
	tagX0, tagX1 := math.Inf(1), math.Inf(-1)
	if hoverIdx >= 0 {
		hx := c.view.X(float64(hoverIdx))
		half := float64(gtx.Dp(60))
		tagX0, tagX1 = hx-half, hx+half
	}
	for _, m := range marks {
		if x := c.view.X(float64(m.Index)); x > tagX0 && x < tagX1 {
			continue
		}
		w := font.Normal
		if d.weights[m.Index] >= wDay && d.Intraday || d.weights[m.Index] >= wYear {
			w = font.SemiBold
		}
		call, sz := c.text(gtx, m.Label, 11, c.Theme.Text, w)
		x := int(c.view.X(float64(m.Index))) - sz.X/2
		if x < 0 || x+sz.X > plot.Dx() {
			continue
		}
		drawAt(gtx.Ops, call, image.Pt(x, ay+(axisH-sz.Y)/2))
	}
	if hoverIdx >= 0 {
		c.timeLabel(gtx, hoverIdx, plot, axisH)
	}

	c.legend(gtx, hoverIdx)
	return layout.Dimensions{Size: size}
}

func (c *Chart) handleInput(gtx layout.Context, size image.Point) {
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, c)
	pointer.CursorCrosshair.Add(gtx.Ops)
	area.Pop()
	n := len(c.data.Bars)
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  c,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				c.dragging, c.dragX = true, e.Position.X
			}
		case pointer.Drag:
			if c.dragging {
				c.view.Pan(float64(e.Position.X - c.dragX))
				c.dragX = e.Position.X
			}
			c.hover = e.Position
		case pointer.Release, pointer.Cancel:
			c.dragging = false
			c.hover = e.Position
		case pointer.Move, pointer.Enter:
			c.hover, c.hovering = e.Position, true
		case pointer.Leave:
			c.hovering = false
		case pointer.Scroll:
			c.hover, c.hovering = e.Position, true
			dx, dy := float64(e.Scroll.X), float64(e.Scroll.Y)
			if e.Modifiers.Contain(key.ModShift) && dx == 0 { // Shift+wheel pans
				dx, dy = dy, 0
			}
			// Horizontal scroll (two-finger swipe) pans; vertical scroll (wheel or two-finger
			// up/down) zooms at the cursor, as on TradingView.
			if dx != 0 {
				c.view.Pan(-dx)
			}
			if dy != 0 {
				c.view.Zoom(math.Exp(-dy*0.0035), float64(e.Position.X), c.minSpacing, c.maxSpacing)
			}
		}
	}
	for _, z := range c.pendingZoom {
		c.view.Zoom(z.factor, float64(z.x), c.minSpacing, c.maxSpacing)
	}
	c.pendingZoom = c.pendingZoom[:0]
	c.view.Clamp(n)
}

// bars fills the candle and volume rectangles for bars lo..hi, snapped to device pixels.
func (c *Chart) bars(gtx layout.Context, lo, hi int, ps PriceScale, volY func(float64) float32) {
	c.up, c.down, c.upVol, c.downVol = c.up[:0], c.down[:0], c.upVol[:0], c.downVol[:0]
	d := c.data
	sp := c.view.Spacing
	bottom := float32(ps.Top + ps.H)
	if sp < 1 {
		// Several bars per pixel column: merge each column into one bar.
		col := math.Inf(-1)
		var o, h, l, cl, v float64
		flush := func() {
			if math.IsInf(col, -1) {
				return
			}
			x := float32(col)
			r := rect{x, snap(ps.Y(h)), x + 1, snap(ps.Y(l)) + 1}
			vr := rect{x, volY(v), x + 1, bottom}
			if cl >= o {
				c.up, c.upVol = append(c.up, r), append(c.upVol, vr)
			} else {
				c.down, c.downVol = append(c.down, r), append(c.downVol, vr)
			}
		}
		for i := lo; i <= hi; i++ {
			b := d.Bars[i]
			x := math.Floor(c.view.X(float64(i)))
			if x != col {
				flush()
				col, o, h, l, cl, v = x, b.Open, b.High, b.Low, b.Close, b.Volume
				continue
			}
			h, l, cl, v = math.Max(h, b.High), math.Min(l, b.Low), b.Close, math.Max(v, b.Volume)
		}
		flush()
		return
	}
	// Body width ~80% of the spacing; wick is one CSS px (2 device px on Retina) when there's room.
	wick := max(1, math.Floor(float64(gtx.Metric.PxPerDp)))
	body := max(1, math.Floor(sp*0.8))
	if body < wick*3 {
		wick = 1
	}
	if int(body-wick)%2 != 0 && body > wick {
		body-- // same parity as the wick so it sits in the middle
	}
	for i := lo; i <= hi; i++ {
		b := d.Bars[i]
		cx := math.Round(c.view.X(float64(i)))
		bx0 := float32(cx - math.Floor(body/2))
		bx1 := bx0 + float32(body)
		wx0 := float32(cx - math.Floor(wick/2))
		wx1 := wx0 + float32(wick)
		yo, yc := snap(ps.Y(b.Open)), snap(ps.Y(b.Close))
		top, bot := min(yo, yc), max(yo, yc)
		if bot-top < 1 {
			bot = top + 1
		}
		yh, yl := snap(ps.Y(b.High)), snap(ps.Y(b.Low))
		dst := &c.up
		vdst := &c.upVol
		if b.Close < b.Open {
			dst, vdst = &c.down, &c.downVol
		}
		*dst = append(*dst, rect{bx0, top, bx1, bot})
		// The wick in two pieces, above and below the body, so no rectangle overlaps another.
		if yh < top {
			*dst = append(*dst, rect{wx0, yh, wx1, top})
		}
		if yl+1 > bot {
			*dst = append(*dst, rect{wx0, bot, wx1, yl + 1})
		}
		*vdst = append(*vdst, rect{bx0, volY(b.Volume), bx1, bottom})
	}
}

func (c *Chart) strokeLine(gtx layout.Context, l Line, lo, hi int, ps PriceScale, width float32) {
	var p clip.Path
	p.Begin(gtx.Ops)
	pen := false
	for i := max(lo, 0); i <= hi && i < len(l.Values); i++ {
		v := l.Values[i]
		if math.IsNaN(v) {
			pen = false
			continue
		}
		pt := f32.Pt(float32(c.view.X(float64(i))), float32(ps.Y(v)))
		if pen {
			p.LineTo(pt)
		} else {
			p.MoveTo(pt)
			pen = true
		}
	}
	paint.FillShape(gtx.Ops, l.Color, clip.Stroke{Path: p.End(), Width: width}.Op())
}

func (c *Chart) priceAxisWidth(gtx layout.Context) int {
	// Wide enough for the last price with its separators, like the price scale's own sizing.
	s := "0,000.00"
	if c.data != nil && len(c.data.Bars) > 0 {
		s = FormatPrice(c.data.Bars[len(c.data.Bars)-1].High * 1.5)
	}
	_, sz := c.text(gtx, s, 11, c.Theme.Text, font.Normal)
	return sz.X + gtx.Dp(16)
}

// axisLabel is a filled tag on the price axis with the value in it.
func (c *Chart) axisLabel(gtx layout.Context, ax, w int, y float64, s string, bg, fg color.NRGBA) {
	call, sz := c.text(gtx, s, 11, fg, font.Normal)
	h := sz.Y + gtx.Dp(4)
	top := int(y) - h/2
	paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: image.Rect(ax, top, ax+w, top+h), NE: gtx.Dp(2), SE: gtx.Dp(2)}.Op(gtx.Ops))
	drawAt(gtx.Ops, call, image.Pt(ax+gtx.Dp(8), top+(h-sz.Y)/2))
}

func (c *Chart) timeLabel(gtx layout.Context, i int, plot image.Rectangle, axisH int) {
	d := c.data
	t := time.Unix(d.Bars[i].Time, 0).In(d.Loc)
	s := t.Format("02 Jan '06")
	if d.Intraday {
		s += t.Format(" 15:04")
	}
	call, sz := c.text(gtx, s, 11, color.NRGBA{255, 255, 255, 255}, font.Normal)
	padX := gtx.Dp(8)
	w := sz.X + 2*padX
	x := int(c.view.X(float64(i))) - w/2
	x = max(0, min(x, plot.Dx()-w))
	top := plot.Max.Y + 1
	paint.FillShape(gtx.Ops, c.Theme.CrosshairLabel, clip.Rect{Min: image.Pt(x, top), Max: image.Pt(x+w, top+axisH-1)}.Op())
	drawAt(gtx.Ops, call, image.Pt(x+padX, top+(axisH-sz.Y)/2))
}

// legend is the top-left row of web/js/chart.js's updateLegend: name · tf · source, then OHLC
// and change for the hovered (or last) bar, then one row per overlay.
func (c *Chart) legend(gtx layout.Context, hover int) {
	d := c.data
	i := hover
	if i < 0 {
		i = len(d.Bars) - 1
	}
	b := d.Bars[i]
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
	col := c.Theme.Up
	chg := math.NaN()
	if i > 0 {
		prev := d.Bars[i-1].Close
		chg = (b.Close - prev) / prev * 100
		if chg < 0 {
			col = c.Theme.Down
		}
	}
	for _, f := range []struct {
		k string
		v float64
	}{{"O", b.Open}, {"H", b.High}, {"L", b.Low}, {"C", b.Close}} {
		put(f.k, 12, c.Theme.Muted, font.Normal, gtx.Dp(2))
		put(FormatPrice(f.v), 12, col, font.Normal, gtx.Dp(6))
	}
	if !math.IsNaN(chg) {
		sign := "+"
		if chg < 0 {
			sign = ""
		}
		put(sign+trimFloat(chg)+"%", 12, col, font.Normal, 0)
	}
	for _, l := range d.Lines {
		x, y = gtx.Dp(8), y+rowH
		put(l.Label, 12, c.Theme.Text, font.Normal, gtx.Dp(8))
		v := math.NaN()
		if i < len(l.Values) {
			v = l.Values[i]
		}
		put(FormatPrice(v), 12, l.Color, font.Normal, 0)
	}
}

func trimFloat(v float64) string { return FormatAxisPrice(math.Round(v*100)/100, 0.01) }

// text shapes s and returns it as a macro with its size. Gio's shaper caches recent layouts, so
// re-shaping the same labels each frame is cheap.
func (c *Chart) text(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	m := op.Record(gtx.Ops)
	cm := op.Record(gtx.Ops)
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	mat := cm.Stop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	f := c.Theme.Font
	f.Weight = w
	dims := widget.Label{MaxLines: 1}.Layout(gtx, c.shaper, f, size, s, mat)
	return m.Stop(), dims.Size
}

func drawAt(ops *op.Ops, call op.CallOp, pt image.Point) {
	t := op.Offset(pt).Push(ops)
	call.Add(ops)
	t.Pop()
}

// BatchPaths makes fillRects draw each colour's rectangles as one path. Gio's renderer then
// rasterises that path into a stencil texture as big as the path's bounds (the whole plot), which
// costs GPU memory while the chart moves. When false, each rectangle is its own pixel-aligned
// clip.Rect, which Gio draws without a stencil pass.
var BatchPaths = true

// fillRects paints rectangles in one colour.
func fillRects(ops *op.Ops, rs []rect, col color.NRGBA) {
	if len(rs) == 0 {
		return
	}
	if !BatchPaths {
		for _, r := range rs {
			paint.FillShape(ops, col, clip.Rect{Min: image.Pt(int(r.x0), int(r.y0)), Max: image.Pt(int(r.x1), int(r.y1))}.Op())
		}
		return
	}
	var p clip.Path
	p.Begin(ops)
	for _, r := range rs {
		p.MoveTo(f32.Pt(r.x0, r.y0))
		p.LineTo(f32.Pt(r.x1, r.y0))
		p.LineTo(f32.Pt(r.x1, r.y1))
		p.LineTo(f32.Pt(r.x0, r.y1))
		p.Close()
	}
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
}

func hDashes(dst []rect, x0, x1, y, w, on, off float32) []rect {
	for x := x0; x < x1; x += on + off {
		dst = append(dst, rect{x, y, min(x+on, x1), y + w})
	}
	return dst
}

func vDashes(dst []rect, x, y0, y1, w, on, off float32) []rect {
	for y := y0; y < y1; y += on + off {
		dst = append(dst, rect{x, y, x + w, min(y+on, y1)})
	}
	return dst
}

func snap(v float64) float32 { return float32(math.Floor(v)) }

func lastValue(vs []float64) float64 {
	if len(vs) == 0 {
		return math.NaN()
	}
	return vs[len(vs)-1]
}

// contrast picks black or white text for a label background, as Lightweight Charts does.
func contrast(bg color.NRGBA) color.NRGBA {
	l := 0.199*float64(bg.R) + 0.687*float64(bg.G) + 0.114*float64(bg.B)
	if l > 160 {
		return color.NRGBA{0, 0, 0, 255}
	}
	return color.NRGBA{255, 255, 255, 255}
}
