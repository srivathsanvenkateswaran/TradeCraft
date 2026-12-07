package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// Area is a button that the caller draws: a control whose look no ButtonKind has, such as the header's
// symbol button or a row of a popup with a switch in it. It is everything of a Button but the picture:
// where the pointer and the keyboard reach it, its focus ring, its tooltip, its name for screen readers
// and what a popup hangs from (Popup.From takes its &Button).
//
// The caller sets Label (the name, which isn't drawn), Tip, On, Open and Disabled as a Button's, asks
// Clicked, Hovered and Pressed before it draws, draws, and then lays the Area out over the drawing.
type Area struct {
	Button
}

// Pressed is whether the pointer is held down on the area.
func (a *Area) Pressed() bool { return a.pressed && a.hovered && !a.Disabled }

// Focused is whether the area has the keyboard's focus, which it shows with a ring.
func (a *Area) Focused() bool { return a.focused }

// Layout puts the area at the origin, size px large, and draws its focus ring with corners of radius.
// It draws nothing else.
func (a *Area) Layout(gtx layout.Context, th *Theme, size image.Point, radius unit.Dp) layout.Dimensions {
	b := &a.Button
	b.update(gtx)
	if th.Host != nil {
		if b.keyed {
			th.Host.HideTip()
		}
		// What has its menu open says nothing about itself.
		if b.hovered && !b.Open && !b.Tip.IsZero() {
			th.Host.Hover(gtx, b, b.Tip)
		}
	}
	b.keyed = false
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
		// No handler, for the reason Button.Layout gives.
	case b.Disabled:
		inner := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, &b.dead)
		inner.Pop()
	default:
		event.Op(gtx.Ops, b)
		pointer.CursorPointer.Add(gtx.Ops)
	}
	if b.focused {
		r := image.Rectangle{Max: size}
		width, rad := gtx.Dp(focusRing), gtx.Dp(radius)
		ring(gtx.Ops, r, rad, r.Inset(width), rad-width, th.Accent)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}
