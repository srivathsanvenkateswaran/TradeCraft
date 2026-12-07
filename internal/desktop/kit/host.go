package kit

import (
	"image"
	"math"
	"slices"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/theme"
)

// Placement is where a popup goes.
type Placement uint8

const (
	Below       Placement = iota // under its anchor, their left edges in line; above it when there is no room below
	BelowRight                   // under its anchor, their right edges in line; above it when there is no room below
	RightOf                      // to the right of its anchor, their tops in line; to its left when there is no room
	Above                        // over its anchor, their left edges in line; below it when there is no room above
	Centered                     // in the middle of the window
	TopCentered                  // a dialog: in the middle from left to right, 9% of the window's height from the top
)

// Lengths of the host, in dp, and what else app.css's .modal has.
const (
	popupMargin = 8    // between a popup and the window's edge
	dialogTop   = 0.09 // of the window's height, above a TopCentered popup
	scrimAlpha  = 0.45 // of black, under a modal popup
)

// Popup is something above the window's content: a menu, a dialog. The caller keeps it while it is open and
// may change its fields between frames.
type Popup struct {
	Anchor  image.Rectangle // what it hangs from, in pixels of the window; not used by Centered and TopCentered
	Place   Placement
	Modal   bool          // a scrim under it; presses outside close it and reach nothing else
	Content layout.Widget // laid out with Max = the window less an 8 dp margin; it draws its own card
	OnClose func()        // called once when the host closes it (Esc, a press outside, Close)

	rect    image.Rectangle // where it is in the window
	drawn   uint            // the host's frame it was drawn in last, plus 1; 0 since it was opened
	drawnAt image.Rectangle // its anchor then
	call    op.CallOp       // its content in this frame
	scrim   bool            // the tag of the scrim's handler
}

// Rect is where the popup was drawn last, in pixels of the window.
func (p *Popup) Rect() image.Rectangle { return p.rect }

// anchored is whether the popup hangs from its anchor.
func (p *Popup) anchored() bool { return p.Place != Centered && p.Place != TopCentered }

// Host is what a window has above its content: the popups, in the order they were opened. Its zero value
// is ready. The window attaches each frame to it, lays out its content and then the host:
//
//	gtx = host.Attach(gtx)
//	content(gtx)
//	host.Layout(gtx, th)
//
// Esc closes the top popup, and so does a press outside it. A press on the top popup's anchor doesn't: the
// button that opened a menu closes it at its click, instead of the menu closing at the press and opening
// again at the click. Under a modal popup a press reaches nothing else. Under the others it does, as
// TradingView's menus let a click through.
//
// The host reads Esc after the window's content has been laid out, and only while a popup is open. So
// what reads keys in the content reads none while Any is true, or it would take the popups' Esc.
//
// The host also tells the widgets where they are. Gio gives a widget the pointer's place relative to itself
// and nothing about where it is in the window, which a button has to know to open a menu below itself. The
// host gets the same events for the whole window, and the difference of the two places is the widget's.
// So a widget knows its place once the pointer has come to it, and not before.
type Host struct {
	popups  []*Popup       // bottom to top
	changed bool           // a popup was opened or closed since the last frame was asked for
	values  map[string]any // for Attach
	frame   uint           // counts Layout

	pressAt    f32.Point    // the last press, in the window
	pressFrame uint         // the frame it was read in, plus 1
	presses    [8]f32.Point // those since the last Layout, which haven't closed anything yet
	nPresses   int

	// The widget under the pointer, and the handler that says where the pointer is. Each widget gets one
	// that Gio hasn't seen in the frame before, because a new handler under the pointer is told so.
	following, wantFollow any
	enter                 [2]bool // the handlers' tags, used in turn
	enterTag              int
	enterAt               f32.Point
	entered               bool
}

// Open puts p on top of the others. One that is open already moves to the top. It is drawn from the next
// Layout on, which asks for the frame after it, for the content to show what has changed.
//
// Opening the top popup again where it is changes nothing and asks for no frame, so it may be called in
// every frame. With another anchor it counts as opened anew: the press at which a menu is opened somewhere
// else doesn't close it.
func (h *Host) Open(p *Popup) {
	if p == nil {
		return
	}
	i := slices.Index(h.popups, p)
	if i >= 0 && i == len(h.popups)-1 && p.Anchor == p.drawnAt {
		return
	}
	if i >= 0 {
		h.popups = slices.Delete(h.popups, i, i+1)
	}
	h.popups = append(h.popups, p)
	p.drawn = 0
	h.changed = true
}

// Close closes p, if it is open, and calls its OnClose.
func (h *Host) Close(p *Popup) {
	i := slices.Index(h.popups, p)
	if i < 0 {
		return
	}
	h.popups = slices.Delete(h.popups, i, i+1)
	h.changed = true
	if p.OnClose != nil {
		p.OnClose()
	}
}

// CloseAll closes the popups that are open, from the top down. One that an OnClose opens stays open.
func (h *Host) CloseAll() {
	for i := len(h.popups) - 1; i >= 0; i-- {
		if i < len(h.popups) {
			h.Close(h.popups[i])
		}
	}
}

// IsOpen is whether p is open.
func (h *Host) IsOpen(p *Popup) bool { return slices.Contains(h.popups, p) }

// Modal is whether a modal popup is open.
func (h *Host) Modal() bool {
	for _, p := range h.popups {
		if p.Modal {
			return true
		}
	}
	return false
}

// Any is whether a popup is open.
func (h *Host) Any() bool { return len(h.popups) > 0 }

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
			if h.nPresses < len(h.presses) {
				h.presses[h.nPresses] = e.Position
				h.nPresses++
			}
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

// closeTop closes the top popup.
func (h *Host) closeTop() {
	if n := len(h.popups); n > 0 {
		h.Close(h.popups[n-1])
	}
}

// pressed closes the top one of the popups that were on screen at a press at at, unless the press is on it
// or on what it hangs from.
func (h *Host) pressed(at image.Point) {
	for i := len(h.popups) - 1; i >= 0; i-- {
		p := h.popups[i]
		if p.drawn != h.frame { // opened since the frame before
			continue
		}
		if !at.In(p.rect) && !(p.anchored() && at.In(p.Anchor)) {
			h.Close(p)
		}
		return
	}
}

// Layout draws the popups above everything that was laid out before, and reads Esc and the presses that
// close them. It is called after the window's content, with the whole window as constraints and at its
// origin.
func (h *Host) Layout(gtx layout.Context, th *Theme) {
	gtx = h.Attach(gtx) // for the popups' contents
	window := gtx.Constraints.Max
	h.readPointer(gtx)
	for _, at := range h.presses[:h.nPresses] {
		h.pressed(at.Round())
	}
	h.nPresses = 0

	// The contents are laid out first: a text field in one takes Esc before the host does.
	margin := gtx.Dp(popupMargin)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, window.X-2*margin), max(0, window.Y-2*margin))}
	for i := 0; i < len(h.popups); i++ { // a content may open and close popups
		p := h.popups[i]
		if p.Content == nil || p.drawn == h.frame+1 {
			continue
		}
		p.drawn, p.drawnAt = h.frame+1, p.Anchor
		m := op.Record(gtx.Ops)
		size := cgtx.Constraints.Constrain(p.Content(cgtx).Size)
		p.call = m.Stop()
		at := place(p.Place, p.Anchor, size, window, margin, 0)
		p.rect = image.Rectangle{Min: at, Max: at.Add(size)}
	}
	for h.Any() {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			h.closeTop()
		}
	}

	// What is still open is drawn, each popup above everything before it.
	for _, p := range h.popups {
		if p.drawn != h.frame+1 {
			continue
		}
		m := op.Record(gtx.Ops)
		if p.Modal {
			area := clip.Rect{Max: window}.Push(gtx.Ops)
			event.Op(gtx.Ops, &p.scrim)
			paint.ColorOp{Color: theme.ForLinearBlend(theme.RGBA(0, 0, 0, scrimAlpha), th.Bg)}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			area.Pop()
		}
		at := op.Offset(p.rect.Min).Push(gtx.Ops)
		area := clip.Rect{Max: p.rect.Size()}.Push(gtx.Ops)
		event.Op(gtx.Ops, p) // what is under the popup gets nothing through it
		p.call.Add(gtx.Ops)
		area.Pop()
		at.Pop()
		op.Defer(gtx.Ops, m.Stop())
	}

	if h.wantFollow != h.following {
		h.following, h.entered = h.wantFollow, false
		h.enterTag ^= 1
		h.readPointer(gtx) // asks for the new handler's events
	}
	h.wantFollow = nil
	h.frame++

	// The host's handlers are above everything and let every event through.
	m := op.Record(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: window}.Push(gtx.Ops)
	event.Op(gtx.Ops, h)
	if h.following != nil {
		event.Op(gtx.Ops, &h.enter[h.enterTag])
	}
	area.Pop()
	pass.Pop()
	op.Defer(gtx.Ops, m.Stop())

	if h.changed {
		h.changed = false
		gtx.Execute(op.InvalidateCmd{})
	}
}

// place is where the top left corner of a popup of size goes in the window, for an anchor that it is gap
// away from. A popup that has no room on its side of the anchor goes to the other side if it has room
// there. After that it is moved into the window less the margin, and to the top left of that if it is
// larger.
func place(pl Placement, anchor image.Rectangle, size, window image.Point, margin, gap int) image.Point {
	fitsX := func(x int) bool { return x >= margin && x+size.X <= window.X-margin }
	fitsY := func(y int) bool { return y >= margin && y+size.Y <= window.Y-margin }
	var at image.Point
	switch pl {
	case Below, BelowRight, Above:
		at.X = anchor.Min.X
		if pl == BelowRight {
			at.X = anchor.Max.X - size.X
		}
		below, above := anchor.Max.Y+gap, anchor.Min.Y-gap-size.Y
		at.Y = below
		if pl == Above {
			at.Y = above
		}
		switch {
		case fitsY(at.Y):
		case pl == Above && fitsY(below):
			at.Y = below
		case pl != Above && fitsY(above):
			at.Y = above
		}
	case RightOf:
		at = image.Pt(anchor.Max.X+gap, anchor.Min.Y)
		if left := anchor.Min.X - gap - size.X; !fitsX(at.X) && fitsX(left) {
			at.X = left
		}
	case Centered:
		at = window.Sub(size).Div(2)
	case TopCentered:
		at = image.Pt((window.X-size.X)/2, int(math.Round(dialogTop*float64(window.Y))))
	}
	at.X = max(margin, min(at.X, window.X-margin-size.X))
	at.Y = max(margin, min(at.Y, window.Y-margin-size.Y))
	return at
}
