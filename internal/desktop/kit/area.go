package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
)

// Area is a button that the caller draws: a control whose look no ButtonKind has, such as the header's
// symbol button or a row of a popup with a switch in it. It is everything of a Button but the picture:
// where the pointer and the keyboard reach it, its focus ring, its tooltip, its name for screen readers
// and what a popup hangs from (Popup.From takes it, or its &Button).
//
// The caller sets Label (the name, which isn't drawn), Tip, On, Open and Disabled as a Button's, asks
// Clicked, Hovered and Pressed before it draws, draws, and then lays the Area out over the drawing.
type Area struct {
	Button
	// RingInset is how far inside the area its focus ring is, for an area that is larger than what the
	// caller draws in it, such as the 38 dp fill in the 44 dp button of the shell's rail.
	RingInset unit.Dp
}

// Pressed is whether the pointer is held down on the area.
func (a *Area) Pressed() bool { return a.pressed && a.hovered && !a.Disabled }

// Focused is whether the area has the keyboard's focus, which it shows with a ring.
func (a *Area) Focused() bool { return a.focused }

// Layout puts the area at the origin, size px large, and draws its focus ring with corners of radius,
// RingInset inside its edge.
// It draws nothing else.
func (a *Area) Layout(gtx layout.Context, th *Theme, size image.Point, radius unit.Dp) layout.Dimensions {
	b := &a.Button
	b.read(gtx, th)
	area := b.reach(gtx, size)
	if inset := gtx.Dp(a.RingInset); inset > 0 && b.focused {
		r := image.Rectangle{Max: size}.Inset(inset)
		width, rad := gtx.Dp(focusRing), gtx.Dp(radius)
		ring(gtx.Ops, r, rad, r.Inset(width), rad-width, th.Accent)
	} else {
		b.ring(gtx, th, gtx.Dp(radius))
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}
