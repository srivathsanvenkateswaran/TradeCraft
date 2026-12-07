package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// Hint is a part of the window that has a tooltip and nothing else, such as a status light. The pointer
// over it shows the tip. It isn't a button: a click on it does nothing and Tab passes it by.
type Hint struct {
	Tip Tip

	hovered bool
	size    image.Point
}

// anchor is the hint for its tooltip.
func (h *Hint) anchor() (event.Tag, image.Point) { return h, h.size }

// Hovered is whether the pointer is over the hint.
func (h *Hint) Hovered() bool { return h.hovered }

// Layout puts the hint at the origin, size px large, over what the caller drew there. It draws nothing.
func (h *Hint) Layout(gtx layout.Context, th *Theme, size image.Point) layout.Dimensions {
	h.size = size
	if !gtx.Enabled() {
		h.hovered = false
		return layout.Dimensions{Size: size}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: h, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			h.hovered = e.Kind == pointer.Enter
		}
	}
	if h.hovered && th.Host != nil && !h.Tip.IsZero() {
		th.Host.Hover(gtx, h, h.Tip)
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	if h.Tip.Name != "" {
		semantic.DescriptionOp(h.Tip.Name).Add(gtx.Ops)
	}
	event.Op(gtx.Ops, h)
	return layout.Dimensions{Size: size}
}
