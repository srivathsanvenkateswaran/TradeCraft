package chart

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kept"
	"tradecraft/internal/desktop/theme"
)

// LegendMark is a mark in the symbol's legend row after the title: the data's freshness, the market's state. It is
// TradingView's status pill's item (measurements 32.1): an icon if it has one, then Text, in Color on a tint of it.
// Tip is the tooltip LegendTip gives while the pointer is on it. Tint, when it isn't zero, is the colour the
// fill is a tint of instead of Color: TradingView's items have a darker word on a lighter colour's tint.
type LegendMark struct {
	ID, Text, Tip string
	Icon          func(gtx layout.Context, c color.NRGBA) // drawn in an 18 dp square
	Color, Tint   color.NRGBA
}

// LegendButton is a button on a line of its own under the symbol's values, such as Sell and Buy: TradingView
// Desktop's (measurements 47.2), a box with a line of 1 in Color around the pane's colour, Sub (the price) at 600
// over Text (the name) in capitals, both in Color.
type LegendButton struct {
	ID, Text, Sub string
	// Before is a small text between this button and the one before it, in the legend's colour: the spread
	// between Sell and Buy, as tradingview.com draws it ("0.01", 10/10 at 400, #dbdbdb / #000, 8 at each side,
	// measured 2026-12-21). The first button has none.
	Before string
	Color         color.NRGBA
	// Over and OverLight are the box's fill under the pointer in the dark and the light theme, and OverLine its
	// line there; the texts keep Color (tradingview.com's Sell and Buy, measurements 48). A button without
	// them looks the same under the pointer.
	Over, OverLight, OverLine color.NRGBA
}

// look is the button's text, fill and line colours in th, under the pointer or not.
func (b LegendButton) look(th theme.Tokens, over bool) (text, fill, line color.NRGBA) {
	text, fill, line = b.Color, th.Bg, b.Color
	if !over {
		return
	}
	if o := b.Over; th.Name != "light" && o.A != 0 {
		fill = o
	}
	if o := b.OverLight; th.Name == "light" && o.A != 0 {
		fill = o
	}
	if b.OverLine.A != 0 {
		line = b.OverLine
	}
	return
}

// extraPrefix starts the legend target of a mark or a button, before its ID: no study's ID has it.
const extraPrefix = "\x00extra:"

// The marks' look is TradingView's status pill item (measurements 32.1), in dp and sp; the buttons' and the gaps
// are proposals (P) in the legend's own sizes.
const (
	extraMarkH       = 18.0
	extraMarkRadius  = 2.0
	extraMarkPadL    = 2.0 // before the icon
	extraMarkPadText = 6.0 // before a text without an icon (P) and after the text
	extraMarkIcon    = 18.0
	extraMarkText    = 12  // sp
	extraGap         = 4.0 // between two extras, and between them and what is before them (P)
	// The buttons, as measured on TradingView Desktop (47.2): 34 high with corners of 6 and a line of 1, 10
	// between the line and the texts, the price 12/16 at 600 over the name 11/12 in capitals, 4 over and under
	// the line of buttons, 8 between a button and the spread (Before), and 8 between two without one (P).
	extraButtonH     = 34.0
	extraButtonPad   = 11.0 // the line and the 10 inside it
	extraButtonR     = 6.0
	extraButtonGap   = 8.0
	extraButtonsPad  = 4.0  // over and under the buttons' line
	extraButtonTop   = 2.0  // the price's line starts here
	extraButtonSubH  = 16.0 // the price's line
	extraButtonNameH = 12.0 // the name's line
	extraButtonSub   = 12   // sp, the price
	extraButtonName  = 11   // sp, the name
	extraButtonOn    = 10   // sp, the text between two buttons (Before)
	extraMarkAlpha   = 0.15 // the tint of a mark's colour in the light theme, 0.20 in the dark one (32.1)
	extraMarkAlphaDk = 0.20
)

// legendExtras is what the owners put in the legend's first row.
type legendExtras struct {
	owners  []string // in order, which is the order their extras are drawn in
	marks   map[string][]LegendMark
	buttons map[string][]LegendButton
	ver     uint64   // goes up with every change; the legend's key has it
	events  []string // the ids clicked since LegendExtraEvents
}

// SetLegendExtras replaces owner's marks and buttons in the symbol's legend row and leaves the other owners'. The
// owners' extras are drawn in the order of their names, each owner's in its order: marks after the title, buttons
// after the values. With none from any owner the legend is what it is without this.
func (c *Chart) SetLegendExtras(owner string, marks []LegendMark, buttons []LegendButton) {
	e := &c.extras
	if e.marks == nil {
		e.marks, e.buttons = map[string][]LegendMark{}, map[string][]LegendButton{}
	}
	e.ver++
	i, has := slices.BinarySearch(e.owners, owner)
	if len(marks) == 0 && len(buttons) == 0 {
		delete(e.marks, owner)
		delete(e.buttons, owner)
		if has {
			e.owners = slices.Delete(e.owners, i, i+1)
		}
		return
	}
	e.marks[owner], e.buttons[owner] = slices.Clone(marks), slices.Clone(buttons)
	if !has {
		e.owners = slices.Insert(e.owners, i, owner)
	}
}

// LegendExtraEvents is the ids of the marks and buttons clicked since the last call, in order. The call takes
// them.
func (c *Chart) LegendExtraEvents() []string {
	ev := c.extras.events
	c.extras.events = nil
	return ev
}

// LegendExtra is where the legend last drew the mark or the button with the id, in the chart's local device
// pixels, and whether it drew one.
func (c *Chart) LegendExtra(id string) (image.Rectangle, bool) {
	for _, h := range c.leg.hits {
		if h.act == ActExtra && h.study == extraPrefix+id {
			return c.outRect(h.r), true
		}
	}
	return image.Rectangle{}, false
}

// hasMarks and hasButtons say whether any owner has a mark, or a button.
func (e *legendExtras) hasMarks() bool {
	for _, o := range e.owners {
		if len(e.marks[o]) > 0 {
			return true
		}
	}
	return false
}

func (e *legendExtras) hasButtons() bool {
	for _, o := range e.owners {
		if len(e.buttons[o]) > 0 {
			return true
		}
	}
	return false
}

// extraTip is the tooltip of the extra whose target is study: a mark's Tip; a button has none.
func (c *Chart) extraTip(study string) string {
	for _, o := range c.extras.owners {
		for _, m := range c.extras.marks[o] {
			if extraPrefix+m.ID == study {
				return m.Tip
			}
		}
	}
	return ""
}

// legendMarks draws the marks from x on, in a row at y h high, behind a veil of the pane's colour, and returns
// where the last one ends.
func (c *Chart) legendMarks(gtx layout.Context, f *frame, area image.Rectangle, x, y, h int) int {
	l, ops, e := &c.leg, gtx.Ops, &c.extras
	alpha := extraMarkAlpha
	if c.Theme.Tokens.Name == theme.Dark.Name {
		alpha = extraMarkAlphaDk
	}
	start := x
	mh := f.px(extraMarkH)
	top := y + (h-mh)/2
	type placed struct {
		m    *LegendMark
		r    image.Rectangle
		call op.CallOp
		size image.Point
	}
	var buf [4]placed
	items := buf[:0]
	for _, o := range e.owners {
		for k := range e.marks[o] {
			m := &e.marks[o][k]
			call, size := c.text(gtx, m.Text, extraMarkText, m.Color, font.Normal)
			w := f.px(extraMarkPadText) + size.X + f.px(extraMarkPadText)
			if m.Icon != nil {
				w += f.px(extraMarkPadL+extraMarkIcon) - f.px(extraMarkPadText)
			}
			x += f.px(extraGap)
			items = append(items, placed{m, image.Rect(x, top, x+w, top+mh), call, size})
			x += w
		}
	}
	paint.FillShape(ops, c.Theme.LegendVeil, clip.Rect(image.Rect(start, y, x, y+h)).Op())
	for _, it := range items {
		m := it.m
		tint := m.Color
		if m.Tint != (color.NRGBA{}) {
			tint = m.Tint
		}
		paint.FillShape(ops, theme.ForLinearBlend(theme.RGBA(tint.R, tint.G, tint.B, alpha), c.Theme.Bg),
			kept.RRect(clip.UniformRRect(it.r, f.px(extraMarkRadius))))
		tx := it.r.Min.X + f.px(extraMarkPadText)
		if m.Icon != nil {
			s := f.px(extraMarkIcon)
			o := op.Offset(image.Pt(it.r.Min.X+f.px(extraMarkPadL), it.r.Min.Y+(it.r.Dy()-s)/2)).Push(ops)
			ig := gtx
			ig.Constraints = layout.Exact(image.Pt(s, s))
			m.Icon(ig, m.Color)
			o.Pop()
			tx = it.r.Min.X + f.px(extraMarkPadL) + s
		}
		drawAt(ops, it.call, image.Pt(tx, it.r.Min.Y+(it.r.Dy()-it.size.Y)/2))
		l.hit(legendTarget{act: ActExtra, study: extraPrefix + m.ID, ok: true}, it.r.Intersect(area))
	}
	return x
}

// legendButtons draws the buttons from x on, in a line that starts at y, and returns where the line ends with the
// room under it: the next row's top.
//
// The line ends before x1, where the chip of the rows that don't fit can be: a button that doesn't fit before it
// whole is left out with those after it, as a price is (fitPrices), and in a pane too low for the line there are
// none, and no line (P: TradingView Desktop's legend at such sizes couldn't be seen on 16 Dec 2026).
func (c *Chart) legendButtons(gtx layout.Context, f *frame, area image.Rectangle, x, x1, y int) int {
	l, ops, e := &c.leg, gtx.Ops, &c.extras
	top, bh := y+f.px(extraButtonsPad), f.px(extraButtonH)
	if top+bh > area.Max.Y {
		return y
	}
	x1 = min(x1, area.Max.X)
	first := true
owners:
	for _, o := range e.owners {
		for k := range e.buttons[o] {
			b := &e.buttons[o][k]
			t := legendTarget{act: ActExtra, study: extraPrefix + b.ID, ok: true}
			fg, bg, edge := b.look(c.Theme.Tokens, l.hover == t)
			name := strings.ToUpper(b.Text)
			sub, subSize := c.text(gtx, b.Sub, unit.Sp(extraButtonSub), fg, font.SemiBold)
			main, mainSize := c.text(gtx, name, unit.Sp(extraButtonName), fg, font.Normal)
			inner := max(subSize.X, mainSize.X)
			w := inner + 2*f.px(extraButtonPad)
			gap := 0
			var before op.CallOp
			var beforeSize image.Point
			if !first {
				gap = f.px(extraButtonGap)
				if b.Before != "" {
					before, beforeSize = c.text(gtx, b.Before, unit.Sp(extraButtonOn), c.Theme.Legend, font.Normal)
					gap += beforeSize.X + f.px(extraButtonGap)
				}
			}
			if x+gap+w > x1 {
				if first {
					return y
				}
				break owners
			}
			if beforeSize.X > 0 {
				at := image.Pt(x+f.px(extraButtonGap), top+(bh-beforeSize.Y)/2)
				l.drew(piece{call: before, size: beforeSize, text: b.Before}, at)
				drawAt(ops, before, at)
			}
			x += gap
			first = false
			r := image.Rect(x, top, x+w, top+bh)
			rad, line := f.px(extraButtonR), f.lineWidth()
			paint.FillShape(ops, edge, kept.RRect(clip.UniformRRect(r, rad)))
			paint.FillShape(ops, bg, kept.RRect(clip.UniformRRect(r.Inset(line), max(0, rad-line))))
			if l.hover == t && l.press == t {
				over := fg
				over.A = 0x33
				paint.FillShape(ops, over, kept.RRect(clip.UniformRRect(r, rad)))
			}
			tx := r.Min.X + f.px(extraButtonPad)
			subY := r.Min.Y + f.px(extraButtonTop) + (f.px(extraButtonSubH)-subSize.Y)/2
			l.drew(piece{call: sub, size: subSize, text: b.Sub}, image.Pt(tx+(inner-subSize.X)/2, subY))
			drawAt(ops, sub, image.Pt(tx+(inner-subSize.X)/2, subY))
			mainY := r.Min.Y + f.px(extraButtonTop+extraButtonSubH) + (f.px(extraButtonNameH)-mainSize.Y)/2
			l.drew(piece{call: main, size: mainSize, text: name}, image.Pt(tx+(inner-mainSize.X)/2, mainY))
			drawAt(ops, main, image.Pt(tx+(inner-mainSize.X)/2, mainY))
			l.hit(t, r.Intersect(area))
			x += w
		}
	}
	return top + bh + f.px(extraButtonsPad)
}

// legendButtonsHeight is how high the buttons' line is with the room over and under it, or 0 without buttons.
func (c *Chart) legendButtonsHeight(f *frame) int {
	if !c.extras.hasButtons() {
		return 0
	}
	return f.px(extraButtonsPad) + f.px(extraButtonH) + f.px(extraButtonsPad)
}

// legendMarksWidth is how wide legendMarks draws the marks, with the gap before each.
func (c *Chart) legendMarksWidth(gtx layout.Context, f *frame) int {
	w := 0
	for _, o := range c.extras.owners {
		for k := range c.extras.marks[o] {
			m := &c.extras.marks[o][k]
			_, size := c.text(gtx, m.Text, extraMarkText, m.Color, font.Normal)
			w += f.px(extraGap) + f.px(extraMarkPadText) + size.X + f.px(extraMarkPadText)
			if m.Icon != nil {
				w += f.px(extraMarkPadL+extraMarkIcon) - f.px(extraMarkPadText)
			}
		}
	}
	return w
}
