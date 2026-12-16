package chart

import (
	"image"
	"image/color"
	"slices"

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

// LegendButton is a button in the symbol's legend row after the values, such as Buy and Sell: Text, then Sub in a
// smaller size, in black or white on Fill.
type LegendButton struct {
	ID, Text, Sub string
	Fill          color.NRGBA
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
	extraMarkText    = 12   // sp
	extraGap         = 4.0  // between two extras, and between them and what is before them (P)
	extraButtonPad   = 6.0  // between a button's text and its ends (P)
	extraButtonSub   = 11   // sp, Sub's size (P)
	extraButtonR     = 4.0  // its corners (P)
	extraSubGap      = 4.0  // between Text and Sub (P)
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

// legendButtons draws the buttons from x on, in a row at y h high, and returns where the last one ends.
func (c *Chart) legendButtons(gtx layout.Context, f *frame, area image.Rectangle, x, y, h int) int {
	l, ops, e := &c.leg, gtx.Ops, &c.extras
	bh := f.px(legendButtonH)
	top := y + (h-bh)/2
	for _, o := range e.owners {
		for k := range e.buttons[o] {
			b := &e.buttons[o][k]
			fg := contrast(b.Fill)
			main, mainSize := c.text(gtx, b.Text, legendText, fg, font.Normal)
			var sub op.CallOp
			var subSize image.Point
			w := f.px(extraButtonPad) + mainSize.X + f.px(extraButtonPad)
			if b.Sub != "" {
				sub, subSize = c.text(gtx, b.Sub, unit.Sp(extraButtonSub), countdownColor(b.Fill), font.Normal)
				w += f.px(extraSubGap) + subSize.X
			}
			x += f.px(extraGap)
			r := image.Rect(x, top, x+w, top+bh)
			t := legendTarget{act: ActExtra, study: extraPrefix + b.ID, ok: true}
			rad := f.px(extraButtonR)
			paint.FillShape(ops, b.Fill, kept.RRect(clip.UniformRRect(r, rad)))
			if l.hover == t {
				over := fg
				over.A = 0x1a // a tenth of the text's colour over the fill under the pointer (P)
				if l.press == t {
					over.A = 0x33
				}
				paint.FillShape(ops, over, kept.RRect(clip.UniformRRect(r, rad)))
			}
			tx := r.Min.X + f.px(extraButtonPad)
			drawAt(ops, main, image.Pt(tx, r.Min.Y+(r.Dy()-mainSize.Y)/2))
			if b.Sub != "" {
				drawAt(ops, sub, image.Pt(tx+mainSize.X+f.px(extraSubGap), r.Min.Y+(r.Dy()-subSize.Y)/2))
			}
			l.hit(t, r.Intersect(area))
			x += w
		}
	}
	return x
}

// legendButtonsWidth is how wide legendButtons draws the buttons, with the gap before each.
func (c *Chart) legendButtonsWidth(gtx layout.Context, f *frame) int {
	w := 0
	for _, o := range c.extras.owners {
		for k := range c.extras.buttons[o] {
			b := &c.extras.buttons[o][k]
			_, main := c.text(gtx, b.Text, legendText, color.NRGBA{}, font.Normal)
			w += f.px(extraGap) + f.px(extraButtonPad) + main.X + f.px(extraButtonPad)
			if b.Sub != "" {
				_, sub := c.text(gtx, b.Sub, unit.Sp(extraButtonSub), color.NRGBA{}, font.Normal)
				w += f.px(extraSubGap) + sub.X
			}
		}
	}
	return w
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
