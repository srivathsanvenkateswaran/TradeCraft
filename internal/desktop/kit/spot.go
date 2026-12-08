package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// Spot is a place in the window that has a tooltip while its caller says the pointer is on it: a button
// that something else draws and hit-tests, such as one of the chart's legend buttons. It takes no input:
// the pointer passes through it to what is under it. A tooltip is placed once for the Spot it hangs from,
// so a tip for another place takes another Spot.
type Spot struct {
	size image.Point
}

// anchor is the spot for its tooltip.
func (s *Spot) anchor() (event.Tag, image.Point) { return s, s.size }

// Layout puts the spot at the origin, size px large, and shows tip while over is true, as Host.Hover does
// for what is under the pointer. It draws nothing.
func (s *Spot) Layout(gtx layout.Context, th *Theme, size image.Point, over bool, tip Tip) layout.Dimensions {
	s.size = size
	if over && gtx.Enabled() && th.Host != nil {
		th.Host.Hover(gtx, s, tip)
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, s)
	area.Pop()
	pass.Pop()
	return layout.Dimensions{Size: size}
}
