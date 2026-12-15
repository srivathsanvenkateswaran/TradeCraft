package chart

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kept"
)

// The crosshair's plus button (measurements 24.8, 30.8 and 30.12): at the price pane's right edge, level with the
// pointer, while the crosshair's horizontal line is drawn there and PlusButton is on. A click on it is
// PlusClicked, with the price and the box, for which the app opens TradingView's menu under the box (30.12). The button takes the press: the chart doesn't pan, and a drawing under
// it isn't hit.

// The button's lengths in dp (24.8): a 21 × 21 box with its left corners rounded, and in it a plus of 8 × 8
// with 1 dp lines inside a 1 dp ring of radius 7.
const (
	plusBox    = 21.0
	plusRadius = 2.0
	plusRing   = 7.0
	plusCross  = 8.0
	plusLine   = 1.0
)

// plusState is where the button was drawn last and what the pointer does on it.
type plusState struct {
	on  bool
	box image.Rectangle // in the chart's local device pixels
	// The parts' lengths in device pixels and the box's colour as they were drawn, for tests.
	ring, cross, line, radius int
	fill                      color.NRGBA
	tag                       byte // its address is the button's input tag
	pressed                   bool
}

// placePlus puts the button where it goes in f, or nowhere. It is shown while the crosshair's horizontal line
// is in the price pane, and not while a tool is armed, whose press sets a point (P).
func (c *Chart) placePlus(f *frame) {
	p := &c.plus
	p.on = false
	horizontal, _ := c.pointerMode.cursor.crosshairParts()
	if !c.PlusButton || !horizontal || f.hover < 0 || f.hoverPane != 0 || c.drawIn.tool != "" || c.drawIn.drag.on || c.pick.line {
		return
	}
	size := f.px(plusBox)
	mid := f.px(f.hoverY)
	top := mid - size/2
	p.box = image.Rect(f.plot.Max.X-size, top, f.plot.Max.X, top+size)
	p.on = true
}

// drawPlus draws the button as placePlus put it: the box in the crosshair's label colour, #303030 dark and #000
// light, and the ring and the plus in white in both themes (30.8).
func (c *Chart) drawPlus(gtx layout.Context, f *frame) {
	p := &c.plus
	if !p.on {
		return
	}
	ops := gtx.Ops
	p.radius, p.ring, p.cross, p.line = f.px(plusRadius), f.px(plusRing), f.px(plusCross), max(1, f.px(plusLine))
	p.fill = c.Theme.CrosshairLabel
	if c.hovering && c.onPlus(c.hover) {
		p.fill = c.Theme.PlusHover // under the pointer (30.12)
	}
	defer clip.Rect(f.plot).Push(ops).Pop()
	paint.FillShape(ops, p.fill, kept.RRect(clip.RRect{Rect: p.box, NW: p.radius, SW: p.radius}))
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	size := p.box.Dx()
	centre := f32.Pt(float32(p.box.Min.X)+float32(size)/2, float32(p.box.Min.Y)+float32(size)/2)
	// The ring: a circle of radius ring with a line of line px, as a path with the inside the other way round.
	half := float32(p.line) / 2
	k := plusCircle{centre, float32(p.ring), half}
	paint.FillShape(ops, white, clip.Outline{Path: plusRings.Path(k, k.path)}.Op())
	// The plus, its bars through the box's middle row and column.
	left, top := p.box.Min.X+(size-p.cross)/2, p.box.Min.Y+(size-p.cross)/2
	midX, midY := p.box.Min.X+(size-p.line)/2, p.box.Min.Y+(size-p.line)/2
	paint.FillShape(ops, white, clip.Rect(image.Rect(left, midY, left+p.cross, midY+p.line)).Op())
	paint.FillShape(ops, white, clip.Rect(image.Rect(midX, top, midX+p.line, top+p.cross)).Op())
}

// plusCircle is the plus button's ring: its centre, its radius and half its line's width, in device pixels.
type plusCircle struct {
	centre       f32.Point
	radius, half float32
}

// plusRings are the kept paths of the plus button's ring, in each place the crosshair has put it lately.
var plusRings = kept.New[plusCircle](512)

// path records the ring's path into o: a circle with the inside the other way round.
func (k plusCircle) path(o *op.Ops) clip.PathSpec {
	var ring clip.Path
	ring.Begin(o)
	circle(&ring, k.centre, k.radius+k.half)
	ellipse(&ring, k.centre, f32.Pt(-(k.radius-k.half), k.radius-k.half))
	return ring.End()
}

// PlusBox is where the plus button was drawn last, in the chart's local device pixels, while it is there.
func (c *Chart) PlusBox() (image.Rectangle, bool) { return c.outRect(c.plus.box), c.plus.on }

// onPlus is whether pos, in the chart's local device pixels, is on the button as it was drawn last.
func (c *Chart) onPlus(pos f32.Point) bool {
	return c.plus.on && image.Pt(int(pos.X), int(pos.Y)).In(c.plus.box)
}

// addPlusInput registers the button as it was drawn last, over the plot, with the hand for its pointer (30.12).
func (c *Chart) addPlusInput(gtx layout.Context) {
	if !c.plus.on {
		return
	}
	a := clip.Rect(c.plus.box).Push(gtx.Ops)
	event.Op(gtx.Ops, &c.plus.tag)
	pointer.CursorPointer.Add(gtx.Ops)
	a.Pop()
}

// handlePlus reads the button's events: a press and a release on it is a click, which asks for a line at the
// price level with its middle.
func (c *Chart) handlePlus(gtx layout.Context) {
	p := &c.plus
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.tag, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			p.pressed = startsDrag(e) && !c.asksForMenu(e) && c.onPlus(e.Position) // a Mac's Ctrl-click is a menu
		case pointer.Release:
			if p.pressed && c.onPlus(e.Position) && c.lastOK {
				f := &c.last
				mid := (p.box.Min.Y + p.box.Max.Y) / 2
				price := f.ps.Price(float64(mid) / f.ratio)
				label := scale.Conv{Fixed: true, Decimals: f.decimals}.PriceLabel(price)
				c.emit(DrawingEvent{Act: PlusClicked, At: image.Pt(p.box.Max.X-1, mid), Rect: p.box, Price: price, Label: label})
			}
			p.pressed = false
		case pointer.Cancel:
			p.pressed = false
		}
	}
}
