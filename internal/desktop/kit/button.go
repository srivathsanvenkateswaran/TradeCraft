package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/theme"
)

// ButtonKind is what a button looks like.
type ButtonKind uint8

const (
	Plain   ButtonKind = iota // .btn: a line around it, in dialogs and forms
	Primary                   // .btn.primary: the dialog's main button, in the accent colour
	Danger                    // .btn.danger: Plain with its text in the down colour
	Bar                       // .tb: no fill until hovered, in the top and bottom bars
	Segment                   // .tf-group button: one of a row of choices, such as the timeframes
	Tab                       // .tabs button
	Toggle                    // TradingView's: dark while on
	Ghost                     // an icon without a fill, muted until hovered, in legend and list rows
)

// Button is a button of any kind. The caller keeps it between frames and sets the exported fields before
// Layout.
//
// Small is for Plain, Primary, Danger and Ghost only.
//
// It doesn't take the keyboard's focus, so a click on it leaves a text field typing.
type Button struct {
	Kind     ButtonKind
	Label    string
	Icon     *icons.Icon
	Small    bool
	On       bool // a toggle that is on, a Bar button whose option is on, the selected Segment or Tab
	Open     bool // its menu is open: drawn as hovered
	Disabled bool

	hovered bool
	pressed bool
	clicks  int // not yet returned by Clicked
	size    image.Point
	origin  image.Point // of its coordinates in the window, see Rect

	// probe is the tag of a handler that is there while the pointer is over the button. Its first event
	// is where the pointer is, which the host is told in the same event (Host.follow). probing is whether
	// the host's is still awaited.
	probe   bool
	probing bool
	probeAt f32.Point
}

// disabledAlpha is how much of a disabled button's text and icon shows. TradingView's are pale like this;
// app.css has no rule for it.
const disabledAlpha = 0.4

// metrics are a kind's lengths in dp.
type metrics struct {
	height, pad, iconPad unit.Dp // iconPad: at the sides of a button with only an icon
	minWidth             unit.Dp
	icon                 unit.Dp
	text                 TextStyle
}

const buttonGap = 6 // dp between the icon and the label
const buttonRadius = 4

func (b *Button) metrics() metrics {
	switch b.Kind {
	case Bar, Toggle:
		return metrics{height: 32, pad: 9, iconPad: 7, icon: 18, text: Body}
	case Segment:
		return metrics{height: 32, pad: 6, iconPad: 6, minWidth: 34, icon: 18, text: Body}
	case Tab:
		return metrics{height: 30, pad: 10, iconPad: 6, icon: 18, text: Body}
	case Ghost:
		if b.Small {
			return metrics{height: 18, pad: 2, iconPad: 2, icon: 14, text: Small}
		}
		return metrics{height: 24, pad: 3, iconPad: 3, icon: 18, text: Body}
	}
	if b.Small {
		return metrics{height: 24, pad: 8, iconPad: 5, icon: 14, text: Small}
	}
	return metrics{height: 28, pad: 12, iconPad: 5, icon: 18, text: Body}
}

// colours are what a button is drawn with now. A fill or a line with no alpha isn't drawn.
type colours struct{ fill, line, content color.NRGBA }

func (b *Button) colours(th *Theme) colours {
	hot := (b.hovered || b.Open) && !b.Disabled
	c := colours{content: th.Text}
	under := th.Bg // what its content is on, for a disabled button's pale content
	switch b.Kind {
	case Plain, Danger:
		c.fill, c.line = th.Panel, th.Border
		if hot {
			c.fill = th.Hover
		}
		if b.Kind == Danger {
			c.content = th.Down
		}
	case Primary:
		c.fill = th.Accent
		if hot {
			c.fill = brighter(th.Accent)
		}
		c.line, c.content = c.fill, color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	case Bar:
		if hot {
			c.fill = th.Hover
		}
		if b.On {
			c.content = th.Accent
		}
	case Segment:
		switch {
		case b.On:
			// The bars it is in have the window's background.
			c.fill, c.content = theme.ForLinearBlend(th.AccentSoft, th.Bg), th.Accent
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
	}
	if b.Disabled {
		if c.fill.A == 255 {
			under = c.fill
		}
		c.content = theme.ForLinearBlend(theme.RGBA(c.content.R, c.content.G, c.content.B, disabledAlpha), under)
	}
	return c
}

// brighter is CSS's filter: brightness(1.1), which .btn.primary:hover has.
func brighter(c color.NRGBA) color.NRGBA {
	up := func(v uint8) uint8 { return uint8(min(255, (int(v)*11+5)/10)) }
	return color.NRGBA{R: up(c.R), G: up(c.G), B: up(c.B), A: c.A}
}

// update reads the pointer's events.
func (b *Button) update(gtx layout.Context) {
	if b.Disabled {
		b.clicks = 0
	}
	if b.Disabled || !gtx.Enabled() {
		b.hovered, b.pressed, b.probing = false, false, false
		return
	}
	h := hostOf(gtx)
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: b, Kinds: pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			b.hovered = true
		case pointer.Leave:
			b.hovered = false
		case pointer.Cancel:
			b.hovered, b.pressed = false, false
		case pointer.Press:
			if h != nil {
				if at, ok := h.pressedAt(gtx, e.Position); ok {
					b.origin = at
				}
			}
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
	if h == nil || !b.hovered {
		b.probing = false
		return
	}
	h.follow(b)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.probe, Kinds: pointer.Enter})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Enter {
			b.probeAt, b.probing = e.Position, true
		}
	}
	if b.probing {
		if at, ok := h.enteredAt(gtx, b, b.probeAt); ok {
			b.origin, b.probing = at, false
		}
	}
}

// Clicked is whether the button was clicked. It is true once for each click.
func (b *Button) Clicked(gtx layout.Context) bool {
	b.update(gtx)
	if b.clicks == 0 {
		return false
	}
	b.clicks--
	return true
}

// Hovered is whether the pointer is over the button, which isn't disabled.
func (b *Button) Hovered() bool { return b.hovered && !b.Disabled }

// Rect is where the button was laid out, in pixels of the window, for a popup to open at.
//
// Its place is known when the pointer has come to it or pressed it, in a window that has a Host that the
// frame is attached to. Before that, and without one, the rectangle is at the origin. If the button has
// moved since without the pointer, it is still where the button was.
func (b *Button) Rect() image.Rectangle {
	return image.Rectangle{Min: b.origin, Max: b.origin.Add(b.size)}
}

// Layout draws the button. It is as wide as its icon and label with the kind's padding, or as wide as the
// constraints say, with the label cut off or the content in the middle. Its height is the kind's.
func (b *Button) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	b.update(gtx)
	m := b.metrics()
	c := b.colours(th)

	pad := gtx.Dp(m.pad)
	if b.Label == "" {
		pad = gtx.Dp(m.iconPad)
	}
	icon, gap := 0, 0
	if b.Icon != nil {
		icon = gtx.Dp(m.icon)
		if b.Label != "" {
			gap = gtx.Dp(buttonGap)
		}
	}
	// The label is drawn into a macro, to know how wide the button is before its fill is drawn.
	var label layout.Dimensions
	var text op.CallOp
	if b.Label != "" {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-2*pad-icon-gap), 1<<20)}
		rec := op.Record(gtx.Ops)
		label = th.Label(lgtx, b.Label, m.text, c.content)
		text = rec.Stop()
	}
	content := icon + gap + label.Size.X
	size := image.Pt(max(content+2*pad, gtx.Dp(m.minWidth), gtx.Constraints.Min.X), gtx.Dp(m.height))
	size.X = min(size.X, max(gtx.Constraints.Max.X, 0))
	b.size = size

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	if !b.Disabled {
		event.Op(gtx.Ops, b)
		if b.hovered && hostOf(gtx) != nil {
			event.Op(gtx.Ops, &b.probe)
		}
		pointer.CursorPointer.Add(gtx.Ops)
	}
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(buttonRadius)
	if c.fill.A != 0 {
		Fill(gtx, r, radius, c.fill)
	}
	if c.line.A != 0 && c.line != c.fill {
		Border(gtx, r, radius, c.line)
	}
	x := max((size.X-content)/2, 0)
	if b.Icon != nil {
		at := op.Offset(image.Pt(x, (size.Y-icon)/2)).Push(gtx.Ops)
		b.Icon.Draw(gtx, m.icon, c.content)
		at.Pop()
		x += icon + gap
	}
	baseline := 0
	if b.Label != "" {
		y := (size.Y - label.Size.Y) / 2
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		text.Add(gtx.Ops)
		at.Pop()
		baseline = size.Y - y - label.Size.Y + label.Baseline
	}
	area.Pop()
	return layout.Dimensions{Size: size, Baseline: baseline}
}
