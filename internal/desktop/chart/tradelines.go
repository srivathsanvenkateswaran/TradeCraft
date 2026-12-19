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
	inner := image.Rect(box.Min.X+headW, box.Min.Y+lw, box.Max.X-lw, box.Max.Y-lw)
	paint.FillShape(ops, c.Theme.Bg, kept.RRect(clip.RRect{Rect: inner, NE: rad - lw, SE: rad - lw}))
	mid := float64(box.Min.Y+box.Max.Y) / 2
	c.axisText(gtx, l.Head, contrast(col), c.Theme.SmallWeight, box.Min.X+pad, scale.Round(mid+c.inkMiddle(gtx, l.Head, c.Theme.SmallWeight)))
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
