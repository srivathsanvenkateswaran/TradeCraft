package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/theme"
)

// ButtonKind is what a button looks like.
type ButtonKind uint8

const (
	Plain      ButtonKind = iota // a line around it and no fill, in dialogs and forms
	Primary                      // the dialog's main button, in TradingView's inverted fill
	Danger                       // Plain in the down colour
	Bar                          // .tb: no fill until hovered, in the top and bottom bars
	Segment                      // .tf-group button: one of a row of choices, such as the timeframes
	Tab                          // .tabs button
	Toggle                       // TradingView's: dark while on
	Ghost                        // an icon without a fill, muted until hovered, in legend and list rows
	Underlined                   // a tab of TradingView's dialogs: its label over a line while it is on
)

// Button is a button of any kind. The caller keeps it between frames and sets the exported fields before
// Layout.
//
// A press on a button takes the keyboard's focus from a text field and doesn't give it to the button. Tab
// does: a button with the focus has a ring, and Enter, the keypad's Enter and Space click it.
//
// A popup hangs from a button with Popup.From. The host finds where the button is in the window.
type Button struct {
	Kind  ButtonKind
	Label string
	Icon  *icons.Icon
	// Size is for Plain, Primary, Danger and Ghost; the other kinds have one size. Regular, the zero value,
	// is TradingView's button in dialogs: 34 dp high with corners of 8 dp and a label of 16 sp.
	Size     Size
	On       bool // a toggle that is on, a Bar button whose option is on, the selected Segment or Tab
	Open     bool // its menu is open: drawn as hovered
	Disabled bool
	// Solid fills a Danger button with the down colour at rest too, as tradingview.com's Delete in "Delete
	// this alert?" is (measurements 50.2).
	Solid bool
	// Tip is the button's tooltip, which the window's host (Theme.Host) shows. A button without a Label
	// has the tip's name for screen readers.
	Tip Tip

	chevron bool // a Select's: the label is at the left and a small triangle at the right
	// spaceOnly is for a checkbox, which Space flips and Enter doesn't, as a browser's.
	spaceOnly bool
	// inDialog is for a Bar button with only an icon in a dialog's head: its corners are 8 dp, as those of
	// the dialog's other buttons.
	inDialog bool

	hovered bool
	pressed bool
	focused bool
	key     key.Name // Enter, the keypad's Enter or Space, while it is held on the focused button
	keyed   bool     // a key came since the last Layout
	clicks  int      // not yet returned by Clicked
	size    image.Point
	dead    bool // the tag of a disabled button's handler
}

// anchor is the button for a popup that hangs from it.
func (b *Button) anchor() (event.Tag, image.Point) {
	if b.Disabled {
		return &b.dead, b.size
	}
	return b, b.size
}

// disabledAlpha is how much of a disabled button's text and icon shows: the opacity of tradingview.com's
// disabled Undo and Redo buttons.
const disabledAlpha = 0.5

// metrics are a kind's lengths in dp.
type metrics struct {
	height, pad, iconPad unit.Dp // iconPad: at the sides of a button with only an icon
	// lead is left of an icon that has a label, where that isn't pad. iconBox is the square the icon is in
	// the middle of, where it is larger than the icon. gap is between that and the label.
	lead, iconBox, gap unit.Dp
	minWidth           unit.Dp
	icon               unit.Dp
	radius             unit.Dp
	text               TextStyle
	// selectText is a select's, where it isn't text; selectPad is left of its label, where it isn't pad.
	selectText TextStyle
	selectPad  unit.Dp
}

const buttonGap = 6 // dp between the icon and the label

// select.tb in app.css: 22 dp right of the label, with a triangle of 8 × 4 dp that ends 4 dp from the edge.
const (
	chevronPad    = 22
	chevronWidth  = 8
	chevronHeight = 4
	chevronRight  = 4
)
const (
	buttonRadius = 4
	largeRadius  = 8
	barRadius    = 6
	// barInset is from a bar button's box to its icon's box of 28 dp, on TradingView: 3 dp, which puts an
	// icon alone in the middle of the 34 dp.
	barInset = 3
)

// The chevron of a select of TradingView's size, in dp: an icon of 18 that ends 4 from the edge.
const (
	largeChevron      = 18
	largeChevronRight = 4
	largeChevronGap   = 2 // between the label's room and the chevron
)

// An Underlined button, in dp: a line of 24 for its text and 8 under that, of which the lower 4 are the
// line (tradingview-ui-measurements.md, 8.3: a tab is 32 high and its line is at 28 to 32).
const (
	underlinedHeight = 32
	underlinedText   = 24
	underlinedLine   = 4
)

func (b *Button) metrics() metrics {
	m := b.kindMetrics()
	if m.gap == 0 {
		m.gap = buttonGap
	}
	if m.radius == 0 && b.Kind != Underlined {
		m.radius = buttonRadius
	}
	return m
}

// measured is whether the button has the size of TradingView's buttons in dialogs.
func (b *Button) measured() bool {
	switch b.Kind {
	case Plain, Primary, Danger:
		return b.Size != Compact && b.Size != Mini
	}
	return b.inDialog
}

func (b *Button) kindMetrics() metrics {
	if b.Kind == Underlined {
		return metrics{height: underlinedHeight, icon: 18, text: lead}
	}
	if b.measured() {
		// TradingView's dialog buttons (tradingview-ui-measurements.md, 1.5 and 8.2): the label is 16 sp
		// and 12 dp from the edge, a select's 14 sp and 9 dp.
		return metrics{height: 34, pad: 12, iconPad: 8, icon: 18, radius: largeRadius, text: wide, selectText: Roomy, selectPad: 9}
	}
	// The rest is the browser UI's (P), but the Bar.
	switch b.Kind {
	case Bar:
		// TradingView's top bar (the same file, 2): the box that is filled under the pointer is 34 dp high
		// in a bar of 38, so two buttons are 4 dp apart. The icon is in a box of 28, which is 3 dp from the
		// box's edge, and the label 4 dp after it and 8 dp from the edge.
		return metrics{height: 34, pad: 8, iconPad: barInset, lead: barInset, iconBox: 28, gap: 4, icon: 18, radius: barRadius, text: Roomy}
	case Toggle:
		return metrics{height: 32, pad: 9, iconPad: 7, icon: 18, text: Body}
	case Segment:
		return metrics{height: 32, pad: 6, iconPad: 6, minWidth: 34, icon: 18, text: Body}
	case Tab:
		return metrics{height: 30, pad: 10, iconPad: 6, icon: 18, text: Body}
	case Ghost:
		if b.Size == Mini {
			return metrics{height: 18, pad: 2, iconPad: 2, icon: 14, text: Small}
		}
		return metrics{height: 24, pad: 3, iconPad: 3, icon: 18, text: Body}
	}
	if b.Size == Mini {
		return metrics{height: 24, pad: 8, iconPad: 5, icon: 14, text: Small}
	}
	return metrics{height: 28, pad: 12, iconPad: 5, icon: 18, text: Body}
}

// colours are what a button is drawn with now. A fill or a line with no alpha isn't drawn.
type colours struct{ fill, line, content color.NRGBA }

func (b *Button) colours(th *Theme) colours {
	hot := (b.hovered || b.Open) && !b.Disabled
	held := hot && b.pressed
	c := colours{content: th.Text}
	under := th.Bg // what its content is on, for a disabled button's pale content
	switch b.Kind {
	case Plain, Danger:
		switch {
		case b.chevron: // TradingView's select: a quiet line, and the bars' fill under the pointer
			c.line = th.Border
			if hot {
				c.fill = th.Hover
			}
		case b.Kind == Danger: // proposed (P): TradingView's danger button wasn't seen, see the measurements file
			c.line, c.content = th.Down, th.Down
			if hot || b.Solid {
				c.fill, c.content = th.Down, th.OnDanger
			}
		default: // TradingView's outlined button: it takes the main button's fill under the pointer
			c.line, c.content = th.Strong, th.Strong
			if hot {
				c.fill, c.content = th.ToggleOnBg, th.ToggleOnText
			}
			if held {
				c.fill = th.PrimaryHover
			}
			if hot {
				c.line = c.fill
			}
		}
	case Primary:
		c.fill, c.content = th.ToggleOnBg, th.ToggleOnText
		if hot && !held { // pressed, TradingView's has the fill it has at rest
			c.fill = th.PrimaryHover
		}
		c.line = c.fill
	case Bar:
		switch {
		case b.On: // TradingView's toolbar-button-background-active and -text-active
			c.fill, c.content = th.AccentSoft, th.Accent
		case hot:
			c.fill = th.Hover
		}
	case Segment:
		switch {
		case b.On:
			c.fill, c.content = th.AccentSoft, th.Accent
		case hot:
			c.fill = th.Hover
		}
	case Tab:
		c.content = th.Muted
		if hot || b.On {
			c.fill, c.content = th.Hover, th.Text
		}
	case Toggle:
		switch {
		case b.On:
			c.fill, c.content = th.ToggleOnBg, th.ToggleOnText
		case hot:
			c.fill = th.Hover
		}
	case Ghost:
		if !hot && !b.On {
			c.content = th.Muted
		}
	case Underlined:
		// The label is the same on every tab. The line under the selected one is drawn by Layout.
	}
	if b.Disabled && b.Kind == Primary {
		c.fill, c.line, c.content = th.DisabledBg, th.DisabledBg, th.DisabledText
	} else if b.Disabled {
		if c.fill.A == 255 {
			under = c.fill
		}
		c.content = theme.ForLinearBlend(theme.RGBA(c.content.R, c.content.G, c.content.B, disabledAlpha), under)
		if b.Kind == Plain && !b.chevron {
			c.line = c.content // the outlined button's line is as pale as its label
		}
	}
	return c
}

// update reads the button's events.
func (b *Button) update(gtx layout.Context) {
	if b.Disabled {
		b.clicks = 0
	}
	if b.Disabled || !gtx.Enabled() {
		b.hovered, b.pressed, b.focused, b.key = false, false, false, ""
		return
	}
	filters := [...]event.Filter{
		pointer.Filter{Target: b, Kinds: pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel},
		key.FocusFilter{Target: b},
		key.Filter{Focus: b, Name: key.NameSpace},
		key.Filter{Focus: b, Name: key.NameReturn},
		key.Filter{Focus: b, Name: key.NameEnter},
	}
	n := len(filters)
	if b.spaceOnly {
		n -= 2
	}
	for {
		ev, ok := gtx.Event(filters[:n]...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			b.focused, b.key = e.Focus, ""
			// The focus came by Tab, which the button doesn't see, or back from a popup: the tooltip
			// goes as for a key.
			b.keyed = b.keyed || e.Focus
		case key.Event:
			b.keyed = true
			switch {
			case !b.focused:
			case e.State == key.Press:
				b.key = e.Name
			case b.key == e.Name:
				b.key = ""
				b.clicks++
			}
		case pointer.Event:
			switch e.Kind {
			case pointer.Enter:
				b.hovered = true
			case pointer.Leave:
				b.hovered = false
			case pointer.Cancel:
				b.hovered, b.pressed = false, false
			case pointer.Press:
				// As in a browser, where a click on a button takes the focus from a field. The button
				// doesn't get it: a ring around every button that was clicked would be in the way.
				gtx.Execute(key.FocusCmd{})
				if e.Source == pointer.Mouse && e.Buttons != pointer.ButtonPrimary {
					break
				}
				b.pressed = true
			case pointer.Release:
				if b.pressed && b.hovered {
					b.clicks++
				}
				b.pressed = false
			}
		}
	}
}

// Clicked is whether the button was clicked. It is true once for each click.
//
// It may be asked with a context without events, such as the window's content's while a dialog is open,
// for a button that is laid out with events, as a dialog's are: the clicks that Layout found are returned,
// and the button keeps what it knows of the pointer and the focus.
func (b *Button) Clicked(gtx layout.Context) bool {
	if gtx.Enabled() || b.Disabled {
		b.update(gtx)
	}
	if b.clicks == 0 {
		return false
	}
	b.clicks--
	return true
}

// Hovered is whether the pointer is over the button, which isn't disabled.
func (b *Button) Hovered() bool { return b.hovered && !b.Disabled }

// Focused is whether the button has the keyboard's focus, as of its last Layout.
func (b *Button) Focused() bool { return b.focused }

// read, reach and ring are what Button.Layout and Area.Layout share: everything of a button but its
// picture.

// read reads the button's events at the start of a Layout and tells the host about its tooltip.
func (b *Button) read(gtx layout.Context, th *Theme) {
	// A click that is found here wasn't there for a Clicked before this Layout: that of a caller who asks
	// with a context without events, or after Layout. It hears of it in the next frame.
	if was := b.clicks; gtx.Enabled() {
		if b.update(gtx); b.clicks > was {
			gtx.Execute(op.InvalidateCmd{})
		}
	} else {
		b.update(gtx)
	}
	if th.Host != nil {
		if b.keyed {
			th.Host.HideTip()
		}
		// A button whose menu is open says nothing about itself.
		if b.hovered && !b.Open && !b.Tip.IsZero() {
			th.Host.Hover(gtx, b, b.Tip)
		}
	}
	b.keyed = false
}

// reach makes size at the origin the button's area: what screen readers are told about it, its handler
// and the pointer's cursor over it. The caller draws the button in the area and pops it.
func (b *Button) reach(gtx layout.Context, size image.Point) clip.Stack {
	b.size = size
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	semantic.Button.Add(gtx.Ops)
	semantic.EnabledOp(!b.Disabled && gtx.Enabled()).Add(gtx.Ops)
	semantic.SelectedOp(b.On).Add(gtx.Ops)
	switch {
	case b.Label != "":
		semantic.DescriptionOp(b.Label).Add(gtx.Ops)
	case b.Tip.Name != "":
		semantic.DescriptionOp(b.Tip.Name).Add(gtx.Ops)
	}
	switch {
	case !gtx.Enabled():
		// No handler: one that is there without having asked for events isn't told that the pointer is
		// over it, also not when it asks again. So a button under a dialog would be dead after it.
	case b.Disabled:
		// It takes the presses, as a browser's does, so that they don't reach what is under it. It has
		// another tag for the reason above, and its own area: Gio leaves an area out of what it tells
		// screen readers when its handler asks for no presses.
		inner := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, &b.dead)
		inner.Pop()
	default:
		event.Op(gtx.Ops, b)
	}
	return area
}

// ring draws the ring of a button that has the keyboard's focus, inside its edge, with corners of
// radius device pixels.
func (b *Button) ring(gtx layout.Context, th *Theme, radius int) {
	if !b.focused {
		return
	}
	r := image.Rectangle{Max: b.size}
	width := gtx.Dp(focusRing)
	ring(gtx.Ops, r, radius, r.Inset(width), radius-width, th.Accent)
}

// Layout draws the button. It is as wide as its icon and label with the kind's padding, or as wide as the
// constraints say, with the label cut off or the content in the middle. Its height is the kind's.
// Fits is whether a button of a label alone shows all of it in width px: its words and the room at their
// sides. A caller with a shorter wording for a narrow place asks it first.
func (b *Button) Fits(gtx layout.Context, th *Theme, width int) bool {
	m := b.metrics()
	return th.Measure(gtx, b.Label, m.text).X+2*gtx.Dp(m.pad) <= width
}

func (b *Button) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	b.read(gtx, th)
	m := b.metrics()
	c := b.colours(th)

	style := m.text
	pad := gtx.Dp(m.pad)
	if b.chevron {
		if m.selectText != 0 {
			style = m.selectText
		}
		if m.selectPad != 0 {
			pad = gtx.Dp(m.selectPad)
		}
	}
	padLeft := pad
	if b.Label == "" {
		pad = gtx.Dp(m.iconPad)
		padLeft = pad
	}
	// icon is the square the icon is in the middle of.
	icon, gap := 0, 0
	if b.Icon != nil {
		icon = gtx.Dp(max(m.icon, m.iconBox))
		if b.Label != "" {
			gap = gtx.Dp(m.gap)
			if m.lead != 0 {
				padLeft = gtx.Dp(m.lead)
			}
		}
	}
	chevronPad := gtx.Dp(chevronPad)
	if b.chevron && b.measured() {
		chevronPad = gtx.Dp(largeChevron) + gtx.Dp(largeChevronRight) + gtx.Dp(largeChevronGap)
	}
	// The label is drawn into a macro, to know how wide the button is before its fill is drawn.
	var label layout.Dimensions
	var text op.CallOp
	if b.Label != "" {
		lgtx := gtx
		room := gtx.Constraints.Max.X - padLeft - pad - icon - gap
		if b.chevron {
			room += pad - chevronPad
		}
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, room), 1<<20)}
		rec := op.Record(gtx.Ops)
		label = th.Label(lgtx, b.Label, style, c.content)
		text = rec.Stop()
	}
	content := icon + gap + label.Size.X
	padRight := pad
	if b.chevron {
		padRight = chevronPad
	}
	size := image.Pt(max(content+padLeft+padRight, gtx.Dp(m.minWidth), gtx.Constraints.Min.X), gtx.Dp(m.height))
	size.X = min(size.X, max(gtx.Constraints.Max.X, 0))
	area := b.reach(gtx, size)
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(m.radius)
	if b.Kind == Underlined {
		if b.On {
			// The line's ends are round, as those of the bar's line under it are.
			Fill(gtx, image.Rectangle{Min: image.Pt(0, size.Y-gtx.Dp(underlinedLine)), Max: size}, gtx.Dp(underlinedLine)/2, th.ToggleOnBg)
		}
	}
	if c.fill.A != 0 {
		Fill(gtx, r, radius, c.fill)
	}
	if c.line.A != 0 && c.line != c.fill {
		Border(gtx, r, radius, c.line)
	}
	b.ring(gtx, th, radius)
	// The content is in the middle of what the paddings leave, which is the button's middle when they are
	// the same.
	x := max(padLeft+(size.X-padLeft-padRight-content)/2, 0)
	if b.chevron {
		x = padLeft
	}
	muted := th.Muted
	if b.Disabled {
		muted = theme.ForLinearBlend(theme.RGBA(muted.R, muted.G, muted.B, disabledAlpha), th.Bg)
	}
	switch {
	case b.chevron && b.measured():
		px := gtx.Dp(largeChevron)
		at := op.Offset(image.Pt(size.X-gtx.Dp(largeChevronRight)-px, (size.Y-px)/2)).Push(gtx.Ops)
		icons.ChevronDown.Draw(gtx, largeChevron, muted)
		at.Pop()
	case b.chevron:
		w, h := gtx.Dp(chevronWidth), gtx.Dp(chevronHeight)
		left, top := float32(size.X-gtx.Dp(chevronRight)-w), float32((size.Y-h)/2)
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(left, top))
		p.LineTo(f32.Pt(left+float32(w), top))
		p.LineTo(f32.Pt(left+float32(w)/2, top+float32(h)))
		p.Close()
		paint.FillShape(gtx.Ops, muted, clip.Outline{Path: p.End()}.Op())
	}
	if b.Icon != nil {
		px := gtx.Dp(m.icon)
		at := op.Offset(image.Pt(x+(icon-px)/2, (size.Y-px)/2)).Push(gtx.Ops)
		b.Icon.Draw(gtx, m.icon, c.content)
		at.Pop()
		x += icon + gap
	}
	baseline := 0
	if b.Label != "" {
		y := (size.Y - label.Size.Y) / 2
		if b.Kind == Underlined {
			y = (gtx.Dp(underlinedText) - label.Size.Y) / 2
		}
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		text.Add(gtx.Ops)
		at.Pop()
		baseline = size.Y - y - label.Size.Y + label.Baseline
	}
	area.Pop()
	return layout.Dimensions{Size: size, Baseline: baseline}
}
