package chart

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kept"
)

// TradingView's order and position lines (measurements 50.3, "The lines on the chart"): the two-cell box, the
// round buttons at its left and the outlined tag on the price scale. The lines themselves, their colours and
// their dashes are the app's to give (PriceLine.Color and Dash).

// LineButton is a round button at the left of a line's box.
type LineButton struct {
	Kind  string // what a click on it reports as the event's Kind: "close", "reverse", "confirm", "discard"
	Glyph LineGlyph
	// OnHover shows the button only while the pointer is on the line's row, as TradingView's close and reverse.
	OnHover bool
}

// LineTab is a ghost tab at a position's box (PriceLine.Tabs).
type LineTab struct {
	Kind  string // what a drag of it reports as the event's Part: "tp", "sl"
	Label string // "TP", "SL"
	Above bool   // over the box; else under it
}

// LineGlyph is what a LineButton draws. They are TradeCraft's own strokes.
type LineGlyph uint8

const (
	GlyphCross   LineGlyph = iota // ×
	GlyphReverse                  // an arrow up beside an arrow down
	GlyphCheck                    // ✓
	GlyphUndo                     // an arrow that turns back
)

// The box and the buttons, in dp.
const (
	tradeBoxH      = 19.0 // measured
	tradeBoxRadius = 4.0  // measured
	tradeBoxPad    = 6.0  // between a cell's text and its ends (P)
	tradeBoxClose  = 18.0 // the × cell (P)
	lineButtonGap  = 4.0  // between the box and a button, and between buttons (P)
	maxLineButtons = 4
	// A ghost tab (measurements 51): as high as the box, 6 from it, its left at the box's left, a grip and the
	// name inside a grey outline with a point at its right.
	lineTabGap  = 6.0
	lineTabPad  = 5.0
	lineTabTip  = 6.0
	lineGripW   = 12.0 // the grip's cell in a box, and its room in a tab
	maxLineTabs = 2
)

// drawnLineButton is a LineButton as a frame drew it.
type drawnLineButton struct {
	rect image.Rectangle
	kind string
}

// buttonAt is the Kind of d's button at pt, "" for none.
func (d *drawnPriceLine) buttonAt(pt image.Point) string {
	for i := 0; i < d.nbuttons; i++ {
		if pt.In(d.buttons[i].rect) {
			return d.buttons[i].kind
		}
	}
	return ""
}

// tabAt is the Kind of d's tab at pt, "" for none.
func (d *drawnPriceLine) tabAt(pt image.Point) string {
	for i := 0; i < d.ntabs; i++ {
		if pt.In(d.tabs[i].rect) {
			return d.tabs[i].kind
		}
	}
	return ""
}

// PriceLineTab is where the tab of kind of the line id of owner was drawn in the last frame, in device pixels
// at the chart's origin. It is false for a tab that doesn't show.
func (c *Chart) PriceLineTab(owner, id, kind string) (image.Rectangle, bool) {
	for i := range c.plines.drawn {
		if d := &c.plines.drawn[i]; d.owner == owner && d.id == id {
			for k := 0; k < d.ntabs; k++ {
				if d.tabs[k].kind == kind {
					return d.tabs[k].rect, true
				}
			}
		}
	}
	return image.Rectangle{}, false
}

// lineGrip draws TradingView's grip, two columns of three dots, at the middle of r in col.
func (c *Chart) lineGrip(gtx layout.Context, f *frame, r image.Rectangle, col color.NRGBA) {
	dot, gap := max(1, f.px(1.5)), f.px(3)
	x0 := (r.Min.X+r.Max.X)/2 - (gap+dot)/2
	y0 := (r.Min.Y+r.Max.Y)/2 - (2*gap+dot)/2
	for i := 0; i < 2; i++ {
		for k := 0; k < 3; k++ {
			x, y := x0+i*gap, y0+k*gap
			paint.FillShape(gtx.Ops, col, clip.Rect(image.Rect(x, y, x+dot, y+dot)).Op())
		}
	}
}

// lineTabs draws l's ghost tabs at d's box while the pointer is at it, and keeps where: on the line's row, or
// between the tabs over and under the box. A tab that is being dragged doesn't show: the app draws its line.
func (c *Chart) lineTabs(gtx layout.Context, f *frame, plot image.Rectangle, l *PriceLine, onRow bool, owner string, d *drawnPriceLine) {
	if len(l.Tabs) == 0 || d.box.Empty() {
		return
	}
	if g := &c.plines.grab; g.on && g.part == partTab && g.moved {
		return
	}
	h, gap := f.tradeBoxRows(), f.px(lineTabGap)
	hx, hy := int(c.hover.X), int(c.hover.Y)
	held := c.plines.grab.on && c.plines.grab.part == partTab && c.plines.grab.owner == owner && c.plines.grab.id == l.ID
	near := c.hovering && c.linesTakePointer() && hx >= d.box.Min.X-f.px(lineButtonGap) && hx < d.box.Max.X &&
		hy >= d.box.Min.Y-gap-h && hy < d.box.Max.Y+gap+h
	if !onRow && !near && !held {
		return
	}
	ops := gtx.Ops
	lw := f.lineWidth()
	col := c.Theme.Muted
	for _, t := range l.Tabs {
		if d.ntabs == maxLineTabs {
			break
		}
		tip := f.px(lineTabTip)
		w := f.px(lineGripW) + scale.Round(c.axisTextWidth(gtx, f, t.Label)*f.ratio) + f.px(lineTabPad) + tip
		r := image.Rect(d.box.Min.X, d.box.Max.Y+gap, d.box.Min.X+w, d.box.Max.Y+gap+h)
		if t.Above {
			r = image.Rect(d.box.Min.X, d.box.Min.Y-gap-h, d.box.Min.X+w, d.box.Min.Y-gap)
		}
		if r.Min.Y < plot.Min.Y || r.Max.Y > plot.Max.Y {
			continue
		}
		// The outline: a box whose right end is a point.
		shape := func(in int) clip.PathSpec {
			x0, y0, x1, y1 := float32(r.Min.X+in), float32(r.Min.Y+in), float32(r.Max.X-in), float32(r.Max.Y-in)
			var p clip.Path
			p.Begin(ops)
			p.MoveTo(f32.Pt(x0, y0))
			p.LineTo(f32.Pt(x1-float32(tip), y0))
			p.LineTo(f32.Pt(x1, (y0+y1)/2))
			p.LineTo(f32.Pt(x1-float32(tip), y1))
			p.LineTo(f32.Pt(x0, y1))
			p.Close()
			return p.End()
		}
		paint.FillShape(ops, col, clip.Outline{Path: shape(0)}.Op())
		paint.FillShape(ops, c.Theme.Bg, clip.Outline{Path: shape(lw)}.Op())
		c.lineGrip(gtx, f, image.Rect(r.Min.X, r.Min.Y, r.Min.X+f.px(lineGripW), r.Max.Y), col)
		mid := float64(r.Min.Y+r.Max.Y) / 2
		c.axisText(gtx, t.Label, col, c.Theme.SmallWeight, r.Min.X+f.px(lineGripW), scale.Round(mid+c.inkMiddle(gtx, t.Label, c.Theme.SmallWeight)))
		d.tabs[d.ntabs] = drawnLineButton{rect: r, kind: t.Kind}
		d.ntabs++
	}
}

// PriceLineButton is where the button of kind of the line id of owner was drawn in the last frame, in device
// pixels at the chart's origin. It is false for a button that doesn't show.
func (c *Chart) PriceLineButton(owner, id, kind string) (image.Rectangle, bool) {
	for i := range c.plines.drawn {
		if d := &c.plines.drawn[i]; d.owner == owner && d.id == id {
			for k := 0; k < d.nbuttons; k++ {
				if d.buttons[k].kind == kind {
					return d.buttons[k].rect, true
				}
			}
		}
	}
	return image.Rectangle{}, false
}

// tradeBoxRows is the box's height in device pixels, of the line's parity so that the line is at its middle.
func (f *frame) tradeBoxRows() int {
	h := f.px(tradeBoxH)
	if h%2 != f.lineWidth()%2 {
		h++
	}
	return h
}

// tradeLineBox draws l's box in TradingView's form on row y of plot and returns where it and its × are: the
// Head in white on the line's colour, then the Label, and the × when it has one, on the chart's background
// inside an outline of the colour.
func (c *Chart) tradeLineBox(gtx layout.Context, f *frame, plot image.Rectangle, y int, l *PriceLine, col color.NRGBA) (box, cl image.Rectangle) {
	ops := gtx.Ops
	pad, lw := f.px(tradeBoxPad), f.lineWidth()
	headW := pad + scale.Round(c.axisTextWidth(gtx, f, l.Head)*f.ratio) + pad
	labelW := pad + scale.Round(c.axisTextWidth(gtx, f, l.Label)*f.ratio) + pad
	w := headW + labelW
	if l.Close {
		w += f.px(tradeBoxClose)
	}
	grip := 0
	if l.Grip {
		grip = f.px(lineGripW)
		w += grip
	}
	h := f.tradeBoxRows()
	x1 := plot.Max.X - f.px(priceLineBoxRight)
	switch l.Align {
	case AlignLeft:
		x1 = plot.Min.X + f.px(priceLineBoxRight) + w
	case AlignCenter:
		x1 = (plot.Min.X+plot.Max.X)/2 + w/2
	}
	box = image.Rect(x1-w, y-h/2, x1, y-h/2+h)
	rad := f.px(tradeBoxRadius)
	paint.FillShape(ops, col, kept.RRect(clip.UniformRRect(box, rad)))
	if grip > 0 {
		// The grip's cell, a shade under the quantity's.
		c.lineGrip(gtx, f, image.Rect(box.Min.X, box.Min.Y, box.Min.X+grip, box.Max.Y), contrast(col))
		paint.FillShape(ops, contrast(col), clip.Rect(image.Rect(box.Min.X+grip-lw, box.Min.Y+2*lw, box.Min.X+grip, box.Max.Y-2*lw)).Op())
	}
	inner := image.Rect(box.Min.X+grip+headW, box.Min.Y+lw, box.Max.X-lw, box.Max.Y-lw)
	paint.FillShape(ops, c.Theme.Bg, kept.RRect(clip.RRect{Rect: inner, NE: rad - lw, SE: rad - lw}))
	mid := float64(box.Min.Y+box.Max.Y) / 2
	c.axisText(gtx, l.Head, contrast(col), c.Theme.SmallWeight, box.Min.X+grip+pad, scale.Round(mid+c.inkMiddle(gtx, l.Head, c.Theme.SmallWeight)))
	text := l.LabelColor
	if text.A == 0 {
		text = col
	}
	c.axisText(gtx, l.Label, text, c.Theme.SmallWeight, inner.Min.X+pad, scale.Round(mid+c.inkMiddle(gtx, l.Label, c.Theme.SmallWeight)))
	if !l.Close {
		return box, image.Rectangle{}
	}
	cl = image.Rect(x1-f.px(tradeBoxClose), box.Min.Y, x1, box.Max.Y)
	paint.FillShape(ops, col, clip.Rect(image.Rect(cl.Min.X, box.Min.Y, cl.Min.X+lw, box.Max.Y)).Op())
	c.lineGlyph(gtx, f, cl, GlyphCross, col)
	return box, cl
}

// lineButtons draws l's buttons that show at the left of d's box, the first nearest to it, and keeps where.
func (c *Chart) lineButtons(gtx layout.Context, f *frame, plot image.Rectangle, y int, l *PriceLine, col color.NRGBA, onRow bool, d *drawnPriceLine) {
	size, gap := f.tradeBoxRows(), f.px(lineButtonGap)
	x := d.box.Min.X
	for _, b := range l.Buttons {
		if b.OnHover && !onRow || d.nbuttons == maxLineButtons {
			continue
		}
		x -= gap + size
		if x < plot.Min.X {
			break
		}
		r := image.Rect(x, y-size/2, x+size, y-size/2+size)
		paint.FillShape(gtx.Ops, col, kept.RRect(clip.UniformRRect(r, size/2)))
		c.lineGlyph(gtx, f, r, b.Glyph, contrast(col))
		d.buttons[d.nbuttons] = drawnLineButton{rect: r, kind: b.Kind}
		d.nbuttons++
	}
}

// lineGlyph strokes g at the middle of r in col.
func (c *Chart) lineGlyph(gtx layout.Context, f *frame, r image.Rectangle, g LineGlyph, col color.NRGBA) {
	mid := f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	u := float32(f.ratio) // a dp
	at := func(x, y float32) f32.Point { return mid.Add(f32.Pt(x*u, y*u)) }
	var p clip.Path
	p.Begin(gtx.Ops)
	switch g {
	case GlyphCross:
		p.MoveTo(at(-3.5, -3.5))
		p.LineTo(at(3.5, 3.5))
		p.MoveTo(at(3.5, -3.5))
		p.LineTo(at(-3.5, 3.5))
	case GlyphReverse:
		// Up at the left, down at the right.
		p.MoveTo(at(-2.5, 4.5))
		p.LineTo(at(-2.5, -4.5))
		p.MoveTo(at(-5, -2))
		p.LineTo(at(-2.5, -4.5))
		p.LineTo(at(0, -2))
		p.MoveTo(at(2.5, -4.5))
		p.LineTo(at(2.5, 4.5))
		p.MoveTo(at(0, 2))
		p.LineTo(at(2.5, 4.5))
		p.LineTo(at(5, 2))
	case GlyphCheck:
		p.MoveTo(at(-4, 0.5))
		p.LineTo(at(-1.5, 3))
		p.LineTo(at(4, -3))
	case GlyphUndo:
		// Three quarters of a circle from its left, anticlockwise through the bottom, with a head at its start.
		const rad = 3.5
		for i := 0; i <= 12; i++ {
			a := math.Pi + float64(i)/12*1.5*math.Pi
			pt := at(float32(rad*math.Cos(a)), float32(-rad*math.Sin(a))+0.5)
			if i == 0 {
				p.MoveTo(pt)
			} else {
				p.LineTo(pt)
			}
		}
		p.MoveTo(at(-5.5, -1.5))
		p.LineTo(at(-3.5, 0.5))
		p.LineTo(at(-1.5, -1.5))
	}
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: float32(f.lineWidth())}.Op())
}

// outlinedPriceTag is priceTag as an outline: the tag's box on the chart's background with a line of col
// around it and the text in col.
func (c *Chart) outlinedPriceTag(gtx layout.Context, f *frame, y float64, s string, col color.NRGBA) {
	box := f.priceTagBox(y, 0, math.Ceil(c.tagTextWidth(gtx, f, s)))
	rad, lw := f.px(2), f.lineWidth()
	paint.FillShape(gtx.Ops, col, kept.RRect(clip.RRect{Rect: box, NE: rad, SE: rad}))
	in := image.Rect(box.Min.X+lw, box.Min.Y+lw, box.Max.X-lw, box.Max.Y-lw)
	paint.FillShape(gtx.Ops, c.Theme.Bg, kept.RRect(clip.RRect{Rect: in, NE: rad - lw, SE: rad - lw}))
	base := float64(box.Min.Y+box.Max.Y)/2 + c.inkMiddle(gtx, s, c.Theme.SmallWeight)
	c.axisValue(gtx, s, col, c.Theme.SmallWeight, f.plot.Max.X+f.px(textInset), scale.Round(base))
}
