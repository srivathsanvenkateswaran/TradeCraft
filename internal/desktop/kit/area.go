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
}

// Pressed is whether the pointer is held down on the area.
func (a *Area) Pressed() bool { return a.pressed && a.hovered && !a.Disabled }

// Focused is whether the area has the keyboard's focus, which it shows with a ring.
func (a *Area) Focused() bool { return a.focused }

// Layout puts the area at the origin, size px large, and draws its focus ring with corners of radius.
// It draws nothing else.
func (a *Area) Layout(gtx layout.Context, th *Theme, size image.Point, radius unit.Dp) layout.Dimensions {
	b := &a.Button
	b.read(gtx, th)
	area := b.reach(gtx, size)
	b.ring(gtx, th, gtx.Dp(radius))
	area.Pop()
	return layout.Dimensions{Size: size}
}
