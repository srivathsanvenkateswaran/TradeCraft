package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kept"
)

// PriceLine is a line across a pane at a price that the app owns: an alert's, an order's or a position's. It is
// drawn over the series and under the crosshair, with its label in a box on the line and a tag on the pane's
// right price scale, and it carries no time, so a replay leaves it as it is.
type PriceLine struct {
	ID        string
	Price     float64
	Color     color.NRGBA
	Dash      []float32 // in dp, a dash's length then a gap's, as often as wanted; nil is solid
	Label     string    // the box on the line ("Alert", "Buy 1 @ 101.50", "+12.40"); "" has no box
	Tag       string    // the price scale's tag text; "" the price
	Draggable bool
	Close     bool // an × in the box
	// CloseOnHover shows the × only while the pointer is on the line's row, as TradingView's trading controls
	// "Visible on mouse over".
	CloseOnHover bool
	Pane         int // a Study.Pane: 0 for the price pane
	// Short is a line that starts at its label's box and ends at the plot's right edge, where the others cross the
	// whole plot: TradingView's "Extended price lines across the entire chart width" switched off. A line without
	// a label is never short.
	Short bool
	Align LineAlign // where across the plot the label's box is
	// Alert draws the line as tradingview.com draws an alert's (measurements 50.9): across the whole plot with a
	// small arrow on the price axis' left edge and no tag there, and its label only while the pointer is on the
	// line's row or the line is dragged: a box in the middle of the plot, outlined in the line's colour, with a
	// bin that reports "close", a ring near the plot's right end, and the price as a tag on the axis.
	Alert bool
	// Head makes the box TradingView's order and position box (measurements 50.3): Head, the quantity, in a
	// cell filled in the line's colour, then Label on the chart's background inside an outline of that colour,
	// 19 high with corners of 4. "" is the one-cell box.
	Head string
	// LabelColor is Label's colour in that box, a gain's green or a loss's red; the zero colour is the line's.
	LabelColor color.NRGBA
	// Buttons are circles in the line's colour at the box's left, the first nearest to it: TradingView's close
	// and reverse on a position's line, and confirm and discard on an order's that was dragged.
	Buttons []LineButton
	// Tabs are TradingView's ghost tabs at a position's box, "TP" above it and "SL" below, which show while
	// the pointer is at the box and are dragged out to a price: the drag reports "drag", "drop" and "cancel"
	// with the tab's Kind as the event's Part, and the line itself stays where it is.
	Tabs []LineTab
	// Grip draws TradingView's grip, two columns of dots in a cell of the line's colour, at the box's left
	// end: the sign of a line that can be dragged. With CloseOnHover it shows as the × does.
	Grip bool
	// TagOutline draws the price scale's tag as an outline in the line's colour on the chart's background, as
	// TradingView's working orders have it.
	TagOutline bool
}

// LineAlign is where a price line's box is across the plot: TradingView's "Order and position alignment".
type LineAlign uint8

const (
	AlignRight LineAlign = iota // at the plot's right end, as an alert's
	AlignCenter
	AlignLeft
)

// PriceLineEvent is what the pointer did to a price line: "drag" at each move that changes the price under it,
// "drop" when it is let go after a drag, "cancel" when a drag ends without a drop (the pointer was taken away),
// "close" for its ×, "click" for a click on it or its box, and a button's own Kind for a click on one of its
// Buttons. Price is the
// price under the pointer, snapped to the scale's tick, for "drag" and "drop", and the line's for the others.
type PriceLineEvent struct {
	Owner, ID string
	Kind      string // "drag", "drop", "close", "click"
	Price     float64
	// Part is the Kind of the line's tab that was dragged (PriceLine.Tabs), "" for the line itself.
	Part string
	// Shift is whether the Shift key was held at a "drag" or a "drop": TradingView drags an order's whole
	// group with it.
	Shift bool
}

// The look of a price line, in dp. TradingView's alert and order lines weren't measured (the measurements file has
// no row for them); these are proposals (P) in the price axis' own sizes, so that the box and the tag on the axis
// are as high as each other and as the last price's tag.
const (
	priceLineBoxPad   = 6.0  // between the label's text and the box's ends (P)
	priceLineBoxRight = 8.0  // from the box's right end to the plot's right edge, as the legend leaves it (P)
	priceLineCloseW   = 16.0 // the ×'s part at the box's right end (P)
	priceLineCross    = 3.5  // half of the ×'s width (P)
	priceLineRadius   = 2.0  // the box's corners, as the price axis' tags have them (P)
	// priceLineHit is how far from a line the pointer still takes it, besides half the line's width: TradingView's
	// for a drawing's line (measurements 30.2, "half the width plus 3 px").
	priceLineHit = 3.0

	// An alert's line, as tradingview.com's at 1× (measurements 50.9).
	alertBoxH      = 20.0 // the label's box, with its 1 px outline
	alertBoxPad    = 8.0  // between the outline and the text, and between the text and the divider
	alertBoxBin    = 25.0 // the bin's part, right of the divider
	alertBoxRadius = 4.0
	alertRingAt    = 36.5 // the ring's middle, left of the plot's right edge
	alertRingR     = 4.0  // its radius, to the middle of its 1.5 px line
	alertArrowW    = 6.0  // the arrow on the axis: 6 wide, 10 high, 1 px right of the plot
	alertArrowH    = 10.0
)

// alertRing is the ring's colour: tradingview.com's blue.
var alertRing = color.NRGBA{R: 0x29, G: 0x62, B: 0xff, A: 0xff}

// alertDivider is the line between an alert label's text and its bin, in the dark theme and the light one (P).
var alertDivider = [2]color.NRGBA{{R: 0x22, G: 0x22, B: 0x22, A: 0xff}, {R: 0xe0, G: 0xe0, B: 0xe0, A: 0xff}}

// priceLineState is the chart's price lines by owner, and what the pointer does to them.
type priceLineState struct {
	owners []string // in order, which is the order they are drawn in
	lines  map[string][]PriceLine
	// held is the price a line was dropped at, by owner and id, until its owner sets its lines again: the line
	// stays where it was let go meanwhile, rather than jumping back for the frames before the app moves it.
	held   map[[2]string]float64
	grab   lineGrab
	events []PriceLineEvent
	shift  bool             // the Shift key at the last move or release of the pointer
	drawn  []drawnPriceLine // as the last frame drew them, for the pointer and for tests
	rects  []rect           // a line's dashes
}

// lineGrab is a press on a price line and what it has become.
type lineGrab struct {
	on        bool
	owner, id string
	part      linePart
	pane      int
	draggable bool
	start     f32.Point
	button    string  // the Kind of the button that was pressed, for partButton
	moved     bool    // further than clickSlop: a drag
	price     float64 // the line's price, and while it is dragged the one under the pointer
	line      float64 // the line's own price, which "close" and "click" report
}

// tab is the Kind of the tab the press is on, "" when it is on the line.
func (g *lineGrab) tab() string {
	if g.part == partTab {
		return g.button
	}
	return ""
}

// linePart is what of a price line the pointer is on.
type linePart uint8

const (
	partLine linePart = iota
	partBox
	partClose
	partButton
	partTab
)

// drawnPriceLine is a price line as a frame drew it, in device pixels at the chart's origin.
type drawnPriceLine struct {
	owner, id       string
	pane            int
	draggable       bool
	price           float64
	y               int             // the row its middle is on
	span            [2]int          // where it starts and ends across
	dashes          int             // how many pieces it was drawn in: 1 when solid
	hit             image.Rectangle // where the pointer takes it
	box, close, tag image.Rectangle // its label's box, the × in it, and its tag on the axis; empty without
	label, tagText  string
	alert, hovered  bool                            // an alert's line, and whether the pointer is on its row or drags it
	buttons         [maxLineButtons]drawnLineButton // its Buttons that show, nbuttons of them
	nbuttons        int
	tabs            [maxLineTabs]drawnLineButton // its Tabs that show, ntabs of them
	ntabs           int
}

// SetPriceLines replaces the price lines of owner ("alerts", "orders") and leaves the other owners'. The owners'
// lines are drawn in the order of the owners' names, each owner's in its order, a later one over an earlier. A
// change draws the chart's body again no more than a move of the pointer does: the lines are over it.
func (c *Chart) SetPriceLines(owner string, lines []PriceLine) {
	s := &c.plines
	if s.lines == nil {
		s.lines = map[string][]PriceLine{}
	}
	for k := range s.held {
		if k[0] == owner {
			delete(s.held, k)
		}
	}
	if len(lines) == 0 {
		delete(s.lines, owner)
		if i, ok := slices.BinarySearch(s.owners, owner); ok {
			s.owners = slices.Delete(s.owners, i, i+1)
		}
		return
	}
	s.lines[owner] = slices.Clone(lines)
	if i, ok := slices.BinarySearch(s.owners, owner); !ok {
		s.owners = slices.Insert(s.owners, i, owner)
	}
}

// PriceLineEvents is what the pointer did to the price lines since the last call, in order. The call takes them:
// the next one has only what came after it.
func (c *Chart) PriceLineEvents() []PriceLineEvent {
	ev := c.plines.events
	c.plines.events = nil
	return ev
}

// PriceLineBox is where the line id of owner was drawn in the last frame, in device pixels at the chart's origin:
// its label's box, or the strip the pointer takes the line by when it has no label. It is false for a line that
// isn't on screen.
func (c *Chart) PriceLineBox(owner, id string) (image.Rectangle, bool) {
	for i := range c.plines.drawn {
		if d := &c.plines.drawn[i]; d.owner == owner && d.id == id {
			if !d.box.Empty() {
				return d.box, true
			}
			return d.hit, !d.hit.Empty()
		}
	}
	return image.Rectangle{}, false
}

// snapPrice is p on the nearest multiple of tick, a power of ten, written with no more decimals than tick has.
func snapPrice(p, tick float64) float64 {
	if !(tick > 0) || !finite(p) {
		return p
	}
	dec := max(0, int(math.Round(-math.Log10(tick))))
	v, err := strconv.ParseFloat(strconv.FormatFloat(math.Round(p/tick)*tick, 'f', dec, 64), 64)
	if err != nil {
		return p
	}
	return v
}

// lineScale is the price scale of pane (a Study.Pane) in f, the plot it is drawn in, and the decimals of its prices.
// It is false for a pane that isn't shown or has no scale.
func lineScale(f *frame, pane int) (ps scale.PriceScale, plot image.Rectangle, dec int, ok bool) {
	if pane == 0 {
		return f.ps, f.plot, f.decimals, true
	}
	for k := range f.panes {
		if p := &f.panes[k]; p.pane == pane && !p.empty {
			return p.ps, p.rect, f.studyDecimals(pane), true
		}
	}
	return ps, plot, 0, false
}

// linePrice is where line of owner is drawn: where the pointer drags it, where it was dropped, or its price.
func (s *priceLineState) linePrice(owner string, l *PriceLine) float64 {
	if g := &s.grab; g.on && g.moved && g.part != partTab && g.owner == owner && g.id == l.ID {
		return g.price
	}
	if p, ok := s.held[[2]string{owner, l.ID}]; ok {
		return p
	}
	return l.Price
}

// drawPriceLines draws the price lines in the plots of f, over the body and under the crosshair: each line across
// its pane, then its label's box at the plot's right end. The tags are priceLineTags'. A line whose price is
// above or below its pane isn't drawn, and takes no pointer.
func (c *Chart) drawPriceLines(gtx layout.Context, f *frame) {
	s := &c.plines
	s.drawn = s.drawn[:0]
	if len(s.owners) == 0 {
		return
	}
	ops := gtx.Ops
	lw := f.lineWidth()
	// The alert's line under the pointer: of those whose rows the pointer is on, the nearest, and of two as
	// near the one drawn later, which is on top. Only that one shows its label.
	overOwner, overK := "", -1
	if c.hovering && c.linesTakePointer() && !s.grab.on {
		hy, hx := int(c.hover.Y), int(c.hover.X)
		half, best := f.px(alertBoxH)/2, math.MaxInt
		for _, owner := range s.owners {
			for k := range s.lines[owner] {
				l := &s.lines[owner][k]
				ps, plot, _, ok := lineScale(f, l.Pane)
				price := s.linePrice(owner, l)
				if !l.Alert || !ok || !finite(price) {
					continue
				}
				y := plot.Min.Y + f.px(ps.Y(price))
				if y < plot.Min.Y || y >= plot.Max.Y || hy < y-half || hy >= y+half || hx < plot.Min.X || hx >= plot.Max.X {
					continue
				}
				if d := max(hy-y, y-hy); d <= best {
					best, overOwner, overK = d, owner, k
				}
			}
		}
	}
	for _, owner := range s.owners {
		for k := range s.lines[owner] {
			l := &s.lines[owner][k]
			ps, plot, dec, ok := lineScale(f, l.Pane)
			price := s.linePrice(owner, l)
			if !ok || !finite(price) {
				continue
			}
			y := plot.Min.Y + f.px(ps.Y(price))
			if y < plot.Min.Y || y >= plot.Max.Y {
				continue
			}
			col := l.Color
			if col.A == 0 {
				col = c.Theme.Accent
			}
			d := drawnPriceLine{owner: owner, id: l.ID, pane: l.Pane, draggable: l.Draggable, price: price, y: y,
				span: [2]int{plot.Min.X, plot.Max.X}, label: l.Label}
			top := y - lw/2
			d.hit = image.Rect(plot.Min.X, top-f.px(priceLineHit), plot.Max.X, top+lw+f.px(priceLineHit))

			// The box is measured before the line, which starts at it when it is short, and drawn over it.
			from := plot.Min.X
			var boxCall op.CallOp
			if l.Alert {
				d.alert = true
				on := owner == overOwner && k == overK
				d.hovered = on || s.grab.on && s.grab.owner == owner && s.grab.id == l.ID
				if d.hovered && l.Label != "" {
					m := op.Record(ops)
					d.box, d.close = c.alertLineBox(gtx, f, plot, y, l, col)
					boxCall = m.Stop()
				}
			} else if l.Label != "" {
				m := op.Record(ops)
				shown := *l
				// On the line's row: within the box's height of it, anywhere across the plot.
				half := f.tagRows(0) / 2
				hy := int(c.hover.Y)
				onRow := c.hovering && c.linesTakePointer() && hy >= y-half && hy <= y+half && int(c.hover.X) >= plot.Min.X && int(c.hover.X) < plot.Max.X
				if l.Close && l.CloseOnHover {
					shown.Close = onRow
				}
				if l.Grip && l.CloseOnHover {
					shown.Grip = onRow
				}
				if l.Head != "" {
					d.box, d.close = c.tradeLineBox(gtx, f, plot, y, &shown, col)
					c.lineButtons(gtx, f, plot, y, l, col, onRow, &d)
					c.lineTabs(gtx, f, plot, l, onRow, owner, &d)
				} else {
					d.box, d.close = c.priceLineBox(gtx, f, plot, y, &shown, col)
				}
				boxCall = m.Stop()
				if l.Short {
					from = max(plot.Min.X, d.box.Min.X)
					d.span[0], d.hit.Min.X = from, from
				}
			}
			pc := clip.Rect(plot).Push(ops)
			s.rects = s.rects[:0]
			if len(l.Dash) == 0 {
				s.rects = append(s.rects, rect{from, top, plot.Max.X, top + lw})
			} else {
				pat := make(dash.Pattern, len(l.Dash))
				for i, v := range l.Dash {
					pat[i] = math.Max(1, math.Round(float64(v)*f.ratio))
				}
				s.rects = c.dashedH(s.rects, from, plot.Max.X, top, lw, pat)
			}
			d.dashes = len(s.rects)
			c.fillDashes(ops, s.rects, col)
			if d.alert && d.hovered {
				c.alertLineRing(ops, f, plot, y)
			}
			if !d.box.Empty() {
				boxCall.Add(ops)
			}
			pc.Pop()

			d.tagText = l.Tag
			if d.tagText == "" {
				d.tagText = scale.Conv{Fixed: true, Decimals: dec}.PriceLabel(price)
			}
			s.drawn = append(s.drawn, d)
		}
	}
}

// priceLineBox draws the box of l's label on row y at the right end of plot, with its × if it has one, and returns
// where the box and the × are. The box is the line's colour with the label in black or white on it, as the price
// axis' tags are.
func (c *Chart) priceLineBox(gtx layout.Context, f *frame, plot image.Rectangle, y int, l *PriceLine, col color.NRGBA) (box, cl image.Rectangle) {
	ops := gtx.Ops
	w := f.px(priceLineBoxPad) + scale.Round(c.axisTextWidth(gtx, f, l.Label)*f.ratio) + f.px(priceLineBoxPad)
	if l.Close {
		w += f.px(priceLineCloseW)
	}
	h := f.tagRows(0)
	x1 := plot.Max.X - f.px(priceLineBoxRight)
	switch l.Align {
	case AlignLeft:
		x1 = plot.Min.X + f.px(priceLineBoxRight) + w
	case AlignCenter:
		x1 = (plot.Min.X+plot.Max.X)/2 + w/2
	}
	box = image.Rect(x1-w, y-h/2, x1, y-h/2+h)
	rad := f.px(priceLineRadius)
	paint.FillShape(ops, col, kept.RRect(clip.UniformRRect(box, rad)))
	text := contrast(col)
	base := float64(box.Min.Y+box.Max.Y)/2 + c.inkMiddle(gtx, l.Label, c.Theme.SmallWeight)
	c.axisText(gtx, l.Label, text, c.Theme.SmallWeight, box.Min.X+f.px(priceLineBoxPad), scale.Round(base))
	if !l.Close {
		return box, image.Rectangle{}
	}
	cl = image.Rect(x1-f.px(priceLineCloseW), box.Min.Y, x1, box.Max.Y)
	lw := f.lineWidth()
	sep := text
	sep.A = 0x66 // the line between the label and the ×, at 40 % (P)
	paint.FillShape(ops, sep, clip.Rect(image.Rect(cl.Min.X, box.Min.Y+lw, cl.Min.X+lw, box.Max.Y-lw)).Op())
	mid := f32.Pt(float32(cl.Min.X+cl.Max.X)/2, float32(cl.Min.Y+cl.Max.Y)/2)
	r := float32(priceLineCross * f.ratio)
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(mid.Add(f32.Pt(-r, -r)))
	p.LineTo(mid.Add(f32.Pt(r, r)))
	p.MoveTo(mid.Add(f32.Pt(r, -r)))
	p.LineTo(mid.Add(f32.Pt(-r, r)))
	paint.FillShape(ops, text, clip.Stroke{Path: p.End(), Width: float32(lw)}.Op())
	return box, cl
}

// alertLineBox draws the label of an alert's line l on row y in the middle of plot (measurements 50.9): the plot's
// background in a 1 px outline of the line's colour, the label in that colour, a divider and a bin. It returns
// where the box and the bin's part are.
func (c *Chart) alertLineBox(gtx layout.Context, f *frame, plot image.Rectangle, y int, l *PriceLine, col color.NRGBA) (box, bin image.Rectangle) {
	ops := gtx.Ops
	lw := f.lineWidth()
	pad, binW := f.px(alertBoxPad), f.px(alertBoxBin)
	tw := scale.Round(c.axisTextWidth(gtx, f, l.Label) * f.ratio)
	w := lw + pad + tw + pad + lw + binW + lw
	h := f.px(alertBoxH)
	x0 := (plot.Min.X+plot.Max.X)/2 - w/2 + 1
	box = image.Rect(x0, y-h/2, x0+w, y-h/2+h)
	rad := f.px(alertBoxRadius)
	paint.FillShape(ops, col, kept.RRect(clip.UniformRRect(box, rad)))
	paint.FillShape(ops, c.Theme.Bg, kept.RRect(clip.UniformRRect(box.Inset(lw), max(rad-lw, 0))))
	base := float64(box.Min.Y+box.Max.Y)/2 + c.inkMiddle(gtx, l.Label, c.Theme.SmallWeight)
	c.axisText(gtx, l.Label, col, c.Theme.SmallWeight, box.Min.X+lw+pad, scale.Round(base))
	bin = image.Rect(box.Max.X-lw-binW, box.Min.Y+lw, box.Max.X-lw, box.Max.Y-lw)
	div := alertDivider[0]
	if contrast(c.Theme.Bg).R == 0 {
		div = alertDivider[1]
	}
	paint.FillShape(ops, div, clip.Rect(image.Rect(bin.Min.X-lw, bin.Min.Y, bin.Min.X, bin.Max.Y)).Op())
	// The bin, our own drawing: a handle, a lid and a body that narrows, 11 by 12 in the middle of its part.
	r := float32(f.ratio)
	ox := float32(bin.Min.X+bin.Max.X)/2 - 5.5*r
	oy := float32(box.Min.Y+box.Max.Y)/2 - 6*r
	pt := func(x, y float32) f32.Point { return f32.Pt(ox+x*r, oy+y*r) }
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(pt(0, 2.5))
	p.LineTo(pt(11, 2.5))
	p.MoveTo(pt(3.5, 2.5))
	p.LineTo(pt(3.5, 0.5))
	p.LineTo(pt(7.5, 0.5))
	p.LineTo(pt(7.5, 2.5))
	p.MoveTo(pt(1.5, 2.5))
	p.LineTo(pt(2.5, 11.5))
	p.LineTo(pt(8.5, 11.5))
	p.LineTo(pt(9.5, 2.5))
	paint.FillShape(ops, col, clip.Stroke{Path: p.End(), Width: float32(lw)}.Op())
	return box, bin
}

// alertLineHovered is whether the last drawPriceLines drew an alert's line with its label, under the pointer.
func (c *Chart) alertLineHovered() bool {
	for i := range c.plines.drawn {
		if d := &c.plines.drawn[i]; d.alert && d.hovered {
			return true
		}
	}
	return false
}

// alertLineRing draws the ring a pointed-at alert line has near the plot's right end, over the line.
func (c *Chart) alertLineRing(ops *op.Ops, f *frame, plot image.Rectangle, y int) {
	lw := f.lineWidth()
	mid := f32.Pt(float32(plot.Max.X)-float32(alertRingAt*f.ratio), float32(y-lw/2)+float32(lw)/2)
	r := float32(alertRingR * f.ratio)
	disc := func(r float32, col color.NRGBA) {
		rnd := func(v float32) int { return int(math.Round(float64(v))) }
		paint.FillShape(ops, col, clip.Ellipse{Min: image.Pt(rnd(mid.X-r), rnd(mid.Y-r)), Max: image.Pt(rnd(mid.X+r), rnd(mid.Y+r))}.Op(ops))
	}
	disc(r+float32(0.75*f.ratio), alertRing)
	disc(r-float32(0.75*f.ratio), c.Theme.Bg)
}

// alertLineArrow draws the arrow an alert's line ends in, on the price axis' left edge at row y of the chart.
func (c *Chart) alertLineArrow(ops *op.Ops, f *frame, x, y int, col color.NRGBA) {
	w, h := float32(alertArrowW*f.ratio), float32(alertArrowH*f.ratio)
	x0, mid := float32(x+f.lineWidth()), float32(y)
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(x0, mid-h/2))
	p.LineTo(f32.Pt(x0+w, mid))
	p.LineTo(f32.Pt(x0, mid+h/2))
	p.Close()
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
}

// priceLineTags draws the tags of the lines that drawPriceLines drew in pane (a Study.Pane), on the price axis'
// part next to it, in the lines' colours, over the last price's tag and under the crosshair's.
func (c *Chart) priceLineTags(gtx layout.Context, f *frame, pane int) {
	s := &c.plines
	for i := range s.drawn {
		d := &s.drawn[i]
		if d.pane != pane {
			continue
		}
		_, plot, _, _ := lineScale(f, pane)
		col, outline := c.Theme.Accent, false
		for _, l := range s.lines[d.owner] {
			if l.ID == d.id {
				outline = l.TagOutline
				if l.Color.A != 0 {
					col = l.Color
				}
			}
		}
		if d.alert && !d.hovered {
			// No tag: the arrow, in the middle of the rows the label's box would take.
			c.alertLineArrow(gtx.Ops, f, plot.Max.X, d.y, col)
			continue
		}
		yDp := float64(d.y-plot.Min.Y) / f.ratio
		t := op.Offset(image.Pt(0, plot.Min.Y)).Push(gtx.Ops)
		if outline {
			c.outlinedPriceTag(gtx, f, yDp, d.tagText, col)
		} else {
			c.priceTag(gtx, f, yDp, 0, d.tagText, "", col)
		}
		t.Pop()
		d.tag = f.priceTagBox(yDp, 0, math.Ceil(c.tagTextWidth(gtx, f, d.tagText))).Add(image.Pt(0, plot.Min.Y))
	}
}

// drawPriceLineTags draws the tags of the indicator panes' lines, each clipped to its pane's part of the axis. The
// price pane's are drawn with the last price (drawOverlay).
func (c *Chart) drawPriceLineTags(gtx layout.Context, f *frame) {
	for k := range f.panes {
		p := &f.panes[k]
		has := false
		for i := range c.plines.drawn {
			has = has || c.plines.drawn[i].pane == p.pane
		}
		if !has {
			continue
		}
		cl := clip.Rect(image.Rect(f.plot.Max.X, p.rect.Min.Y, f.size.X, p.rect.Max.Y)).Push(gtx.Ops)
		c.priceLineTags(gtx, f, p.pane)
		cl.Pop()
	}
}

// priceLineAt is the price line under pos, in the chart's local device pixels, as the last frame drew it, and what
// of it: a button or a ×, then a box, then a line's band, and of each kind the last one drawn there, which is on
// top.
func (c *Chart) priceLineAt(pos f32.Point) (*drawnPriceLine, linePart, bool) {
	pt := image.Pt(int(math.Floor(float64(pos.X))), int(math.Floor(float64(pos.Y))))
	s := &c.plines
	// Every line's buttons, × and box come before any line's band: a box that shows is over the lines near it,
	// and a press on an alert's bin mustn't take the order's line 3 px under it.
	for i := len(s.drawn) - 1; i >= 0; i-- {
		d := &s.drawn[i]
		switch {
		case d.buttonAt(pt) != "":
			return d, partButton, true
		case d.tabAt(pt) != "":
			return d, partTab, true
		case pt.In(d.close):
			return d, partClose, true
		}
	}
	for i := len(s.drawn) - 1; i >= 0; i-- {
		if d := &s.drawn[i]; pt.In(d.box) {
			return d, partBox, true
		}
	}
	for i := len(s.drawn) - 1; i >= 0; i-- {
		if d := &s.drawn[i]; pt.In(d.hit) {
			return d, partLine, true
		}
	}
	return nil, 0, false
}

// linesTakePointer is whether the price lines take the pointer now: not while a drawing tool is armed, whose
// click goes to the drawing, nor while the chart waits for a bar to be picked.
func (c *Chart) linesTakePointer() bool { return c.drawIn.tool == "" && !c.pick.on }

// priceLinePress takes a press at pos on a price line: on a line that can be dragged, on any line's box, or on its
// ×. A press on a line that can't be dragged, beside its box, is the plot's.
func (c *Chart) priceLinePress(pos f32.Point) bool {
	if !c.linesTakePointer() {
		return false
	}
	d, part, ok := c.priceLineAt(pos)
	if !ok || part == partLine && !d.draggable {
		return false
	}
	c.plines.grab = lineGrab{on: true, owner: d.owner, id: d.id, part: part, pane: d.pane, draggable: d.draggable,
		start: pos, price: d.price, line: d.price}
	at := image.Pt(int(math.Floor(float64(pos.X))), int(math.Floor(float64(pos.Y))))
	switch part {
	case partButton:
		c.plines.grab.button = d.buttonAt(at)
	case partTab:
		c.plines.grab.button = d.tabAt(at)
	}
	return true
}

// priceLineDrag moves a pressed line with the pointer at pos, once it has gone further than a click's slop, and
// reports the price under the pointer when it changes. It says whether a line has the press, so that the chart
// doesn't pan.
func (c *Chart) priceLineDrag(pos f32.Point) bool {
	g := &c.plines.grab
	if !g.on {
		return false
	}
	if g.part == partClose || g.part == partButton || !g.draggable && g.part != partTab {
		return true
	}
	r := c.ratio
	if !g.moved && math.Abs(float64(pos.X-g.start.X))+math.Abs(float64(pos.Y-g.start.Y)) <= clickSlop*r {
		return true
	}
	g.moved = true
	ps, plot, dec, ok := lineScale(&c.last, g.pane)
	if !ok || !c.lastOK {
		return true
	}
	p := snapPrice(ps.Price((float64(pos.Y)-float64(plot.Min.Y))/r), scale.MinMove(dec))
	if finite(p) && p != g.price {
		g.price = p
		c.plines.events = append(c.plines.events, PriceLineEvent{Owner: g.owner, ID: g.id, Kind: "drag", Price: p, Part: g.tab(), Shift: c.plines.shift})
	}
	return true
}

// priceLineRelease ends a press on a price line at pos: a drag is dropped where it is, a press on the × let go on
// it closes, and one let go on the line or its box where it was pressed is a click. It says whether a line had the
// press.
func (c *Chart) priceLineRelease(pos f32.Point) bool {
	s := &c.plines
	g := s.grab
	if !g.on {
		return false
	}
	s.grab = lineGrab{}
	if g.moved {
		if g.part != partTab { // a tab's line is the app's to draw: the line it was dragged out of stays
			if s.held == nil {
				s.held = map[[2]string]float64{}
			}
			s.held[[2]string{g.owner, g.id}] = g.price
		}
		s.events = append(s.events, PriceLineEvent{Owner: g.owner, ID: g.id, Kind: "drop", Price: g.price, Part: g.tab(), Shift: s.shift})
		return true
	}
	d, part, ok := c.priceLineAt(pos)
	if !ok || g.part == partTab || d.owner != g.owner || d.id != g.id || (part == partClose) != (g.part == partClose) || (part == partButton) != (g.part == partButton) {
		return true
	}
	kind := "click"
	switch part {
	case partClose:
		kind = "close"
	case partButton:
		if kind = d.buttonAt(image.Pt(int(math.Floor(float64(pos.X))), int(math.Floor(float64(pos.Y))))); kind != g.button {
			return true
		}
	}
	s.events = append(s.events, PriceLineEvent{Owner: g.owner, ID: g.id, Kind: kind, Price: g.line})
	return true
}

// priceLineCancel forgets a press on a line, which then goes back to its price. A drag that was under way
// reports "cancel", so that what followed its "drag" events can forget it too.
func (c *Chart) priceLineCancel() {
	s := &c.plines
	if g := s.grab; g.on && g.moved {
		s.events = append(s.events, PriceLineEvent{Owner: g.owner, ID: g.id, Kind: "cancel", Price: g.line, Part: g.tab()})
	}
	s.grab = lineGrab{}
}

// addPriceLineInput gives the lines their cursors over the plots' own: a line that can be dragged, and its box,
// the up and down arrows; a box that only takes a click, and the ×, the hand.
func (c *Chart) addPriceLineInput(gtx layout.Context) {
	if !c.linesTakePointer() {
		return
	}
	for i := range c.plines.drawn {
		d := &c.plines.drawn[i]
		area := func(r image.Rectangle, cur pointer.Cursor) {
			if r.Empty() {
				return
			}
			a := clip.Rect(r).Push(gtx.Ops)
			cur.Add(gtx.Ops)
			a.Pop()
		}
		if d.draggable {
			area(d.hit, pointer.CursorRowResize)
			area(d.box, pointer.CursorRowResize)
		} else {
			area(d.box, pointer.CursorPointer)
		}
		area(d.close, pointer.CursorPointer)
		for i := 0; i < d.nbuttons; i++ {
			area(d.buttons[i].rect, pointer.CursorPointer)
		}
		for i := 0; i < d.ntabs; i++ {
			area(d.tabs[i].rect, pointer.CursorRowResize)
		}
	}
}
