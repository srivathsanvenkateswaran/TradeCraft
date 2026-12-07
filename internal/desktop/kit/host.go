package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// Host is what a window has above its content. Its zero value is ready.
//
// It also tells the widgets where they are. Gio gives a widget the pointer's place relative to itself and
// nothing about where it is in the window, which a button has to know to open a menu below itself. The
// host gets the same events for the whole window, and the difference of the two places is the widget's.
// So a widget knows its place once the pointer has come to it, and not before.
type Host struct {
	values map[string]any // for Attach
	frame  uint           // counts Layout

	pressAt    f32.Point // the last press, in the window
	pressFrame uint      // the frame it was read in, plus 1

	// The widget under the pointer, and the handler that says where the pointer is. Each widget gets one
	// that Gio hasn't seen in the frame before, because a new handler under the pointer is told so.
	following, wantFollow any
	enter                 [2]bool // the handlers' tags, used in turn
	enterTag              int
	enterAt               f32.Point
	entered               bool
}

const hostKey = "tradecraft/kit.Host"

// Attach returns gtx with the host in it, where the widgets that are laid out with it find the host. The
// window's content and the host itself are laid out with what it returns.
func (h *Host) Attach(gtx layout.Context) layout.Context {
	if gtx.Values == nil {
		if h.values == nil {
			h.values = map[string]any{hostKey: h}
		}
		gtx.Values = h.values
	} else {
		gtx.Values[hostKey] = h
	}
	return gtx
}

// hostOf is the host that gtx was attached to, or nil.
func hostOf(gtx layout.Context) *Host {
	h, _ := gtx.Values[hostKey].(*Host)
	return h
}

// follow is called by a widget in every frame in which the pointer is over it. At the end of the first of
// them the host adds a handler that Gio hasn't seen in the frame before, as the widget does in that frame:
// a new handler under the pointer is told so, and both are told in the same event.
func (h *Host) follow(who any) { h.wantFollow = who }

// enteredAt is where the origin of who's own coordinates is in the window, when at is where the handler
// that who added with follow was told the pointer is. It is known a frame after that.
func (h *Host) enteredAt(gtx layout.Context, who any, at f32.Point) (image.Point, bool) {
	h.readPointer(gtx)
	if h.following != who || !h.entered {
		return image.Point{}, false
	}
	return h.enterAt.Sub(at).Round(), true
}

// pressedAt is where the origin of a widget's own coordinates is in the window, when it read a press at at
// in this frame.
func (h *Host) pressedAt(gtx layout.Context, at f32.Point) (image.Point, bool) {
	h.readPointer(gtx)
	if h.pressFrame != h.frame+1 {
		return image.Point{}, false
	}
	return h.pressAt.Sub(at).Round(), true
}

// readPointer reads what the host's handlers were told.
func (h *Host) readPointer(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: h, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			h.pressAt, h.pressFrame = e.Position, h.frame+1
		}
	}
	if h.following == nil {
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &h.enter[h.enterTag], Kinds: pointer.Enter})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Enter {
			h.enterAt, h.entered = e.Position, true
		}
	}
}

// Layout is called after the window's content, with the whole window as constraints and at its origin.
func (h *Host) Layout(gtx layout.Context, th *Theme) {
	h.readPointer(gtx)
	if h.wantFollow != h.following {
		h.following, h.entered = h.wantFollow, false
		h.enterTag ^= 1
		h.readPointer(gtx) // asks for the new handler's events
	}
	h.wantFollow = nil
	h.frame++

	// The handlers are above everything and let every event through.
	m := op.Record(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, h)
	if h.following != nil {
		event.Op(gtx.Ops, &h.enter[h.enterTag])
	}
	area.Pop()
	pass.Pop()
	op.Defer(gtx.Ops, m.Stop())
}
