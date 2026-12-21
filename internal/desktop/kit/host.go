package kit

import (
	"image"
	"slices"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/theme"
)

// Placement is where a popup goes.
type Placement uint8

const (
	Below      Placement = iota // under its anchor, their left edges in line; above it when there is no room below
	BelowRight                  // under its anchor, their right edges in line; above it when there is no room below
	RightOf                     // to the right of its anchor, their tops in line; to its left when there is no room
	Above                       // over its anchor, their left edges in line; below it when there is no room above
	// LeftOf is to the left of its anchor, level with it; to its right when there is no room: for a tip that
	// must stay in its anchor's row, clear of what is above it.
	LeftOf
	Centered // in the middle of the window: a dialog
	// AtPoint has its top left corner on its anchor's, and moves up and left to fit the window: a right-click
	// menu at the pointer (30.12).
	AtPoint
)

// popupMargin is between a popup and the window's edge, in dp.
const popupMargin = 8

// Anchor is a widget of the kit that a popup can hang from: a Button or an Area.
type Anchor interface {
	// anchor is the tag of a handler that the widget adds at its origin in every frame, and its size.
	anchor() (event.Tag, image.Point)
}

// Popup is something above the window's content: a menu, a dialog. The caller keeps it while it is open and
// may change its fields between frames.
type Popup struct {
	// From is the widget it hangs from, or nil. The host finds it among what was laid out with events in
	// the frame. So a modal popup can't hang from a button of the window's content, which is laid out
	// without events under it: it would stay where it was last, or go to the window's top left corner.
	From    Anchor
	At      image.Rectangle // without From: what it hangs from, in pixels of the window, such as the place of a right click
	Place   Placement       // Centered hangs from nothing
	Gap     unit.Dp         // between it and what it hangs from
	Lift    unit.Dp         // RightOf: its top is this far above what it hangs from
	Modal   bool            // nothing under it gets events: presses outside close it and reach nothing else
	NoScrim bool            // a modal popup that leaves the window as light as it is, as TradingView's indicator settings
	// Stay keeps a popup that isn't modal open at a press beside it, which reaches what it is on: a card
	// that floats over a window in use, as tradingview.com's chart Settings. What was opened after it,
	// such as a list of one of its selects, closes at such a press as ever.
	Stay    bool
	Flush   bool          // it keeps no margin to the window's edges, as the menus of TradingView's top bar
	Content layout.Widget // laid out with Max = the window less an 8 dp margin, or all of it if Flush; it draws its own card
	OnClose func()        // called once when the host closes it (Esc, a press outside, Close)
	// KeepTop is for a Centered popup whose height changes while it is open: its top stays where it was
	// in its first frame, unless it has to move up into the window, from where it doesn't come down again.
	// When the window's size changes the popup is in its middle again.
	KeepTop bool

	rect      image.Rectangle // where it is in the window
	hangs     image.Rectangle // where what it hangs from is in the window
	drawn     uint            // the host's frame it was drawn in last, plus 1; 0 since it was opened
	drawnAt   image.Rectangle // At then
	drawnFrom Anchor          // From then
	fresh     bool            // it wasn't open before, and takes the focus in its next frame
	back      event.Tag       // what had the focus when it opened, if that is what it hangs from
	scrim     bool            // the tag of the handler that keeps the pointer from what is under a modal popup
	top       int             // with KeepTop: where its top was, once hasTop is set
	hasTop    bool
	topWindow image.Point // the window's size then
}

// Rect is where the popup was drawn last, in pixels of the window.
func (p *Popup) Rect() image.Rectangle { return p.rect }

// anchored is whether the popup hangs from something.
func (p *Popup) anchored() bool { return p.Place != Centered }

// Host is what a window has above its content: the popups, in the order they were opened. Its zero value
// is ready. A window has one, which its theme's Host field points to, and lays it out after its content:
//
//	if host.Modal() {
//		gtx = gtx.Disabled()
//	}
//	content(gtx)
//	host.Layout(windowGtx, th)
//
// Layout must not be called while an op.Record of the frame is open: it reads the frame's operations to
// find the widgets that popups hang from.
//
// Under a modal popup nothing gets events. A handler over the whole window takes the pointer's, and the
// host lays the popups under a modal one out without events. The window's content is laid out before the
// host, so the window does that itself, as above. The window is dimmed by the theme's scrim, which is
// TradingView's under symbol search, unless the popup says NoScrim.
//
// Esc closes the top popup. A press outside closes the popups that aren't modal, from the top down, until
// one has the press in it or hangs from what was pressed, or is modal. A modal one is closed by a press
// outside it when it is the top one. The button that opened a menu isn't outside it: it closes the menu
// at its click, instead of the menu closing at the press and opening again at the click. Under a modal
// popup a press reaches nothing else. Under the others it does, as TradingView's menus let a click through.
//
// A popup takes the keyboard's focus when it opens, so a text field under it stops typing. A field in it
// that asks for the focus gets it. One that isn't modal has the focus itself, for its keys. A modal one
// only takes it from what had it, so Tab goes through its fields and buttons and nothing else: what is
// under it is laid out without events. When a popup closes that was opened from a button with the
// keyboard, the button has the focus again, unless a press closed it, or was in it or on its button if it
// isn't modal. If another popup is opened as it closes, the button has the focus when that one closes.
//
// The host reads Esc after the popups have been laid out, so a text field in one takes it first, and only
// while a popup is open. What reads keys in the window's content reads none while Any is true, or it would
// take the popups' Esc. A popup that Esc closes is still drawn in that frame and gone in the next, which
// the host asks for.
type Host struct {
	// GOOS is the window's system: "darwin" prints keys as glyphs in tooltips and menus, anything else as
	// words, and gives text fields a Mac's editing keys. Empty is runtime.GOOS. The browser version sets
	// it, as a program in a browser runs on "js" whatever the machine is.
	GOOS string

	tips   tooltip
	toasts []*toast
	// toastMore counts, by group, the toasts that went because their group shows only so many, and
	// toastClicks is the ids of the toasts whose cards were pressed, until ToastClicked takes them.
	toastMore   map[string]int
	toastClicks []string
	// toastActions is the ids of the toasts whose buttons were pressed, until ToastAction takes them.
	toastActions []string
	// toastLeft is where the chart starts across the window (SetToastLeft), and toastGroups what is kept of
	// each group of card toasts.
	toastLeft   int
	toastGroups map[string]*toastGroup
	th          *Theme // of the Layout that is running or ran last, for what a popup's content draws

	popups  []*Popup // bottom to top
	order   []*Popup // those of a Layout, while it runs
	changed bool     // a popup was opened or closed since the last frame was asked for
	// refocus gets the focus at the end of the Layout after the one in which its popup was closed. In that
	// one it may have no handler: a button under a modal popup doesn't.
	refocus     event.Tag
	refocusNext bool
	// refocusAt is the frame, as frame counts them, in which the caller hears that refocus's popup has
	// closed: the one a popup has to be opened in to take the focus's return over.
	refocusAt uint
	inPopups  bool // Layout is laying the popups out, and hasn't counted its frame yet
	frame     uint // counts Layout

	// locator reads a frame's operations to tell where a handler is. Gio tells a widget nothing about
	// where it is in the window, and its router keeps that to itself except for the handler that has
	// the focus: so this router, which gets no events, gives the focus to the handler that is looked for.
	locator input.Router
	lookups uint // how often it did, for tests
}

// Open puts p on top of the others. One that is open already moves to the top. It is drawn from the next
// Layout on, which asks for the frame after it, for the content to show what has changed.
//
// Opening the top popup again where it is changes nothing and asks for no frame, so it may be called in
// every frame. With another At or From it counts as opened anew: the press at which a menu is opened
// somewhere else doesn't close it. It keeps the focus as it is then, with a field in it that is typed in.
func (h *Host) Open(p *Popup) {
	if p == nil {
		return
	}
	i := slices.Index(h.popups, p)
	if i >= 0 && i == len(h.popups)-1 && p.At == p.drawnAt && p.From == p.drawnFrom {
		return
	}
	if i >= 0 {
		h.popups = slices.Delete(h.popups, i, i+1)
	} else {
		// What is due to get the focus back from a popup that has just closed, such as the button of a
		// menu whose pick opens this one, gets it when this one closes: now it would take it from a
		// field in here. That is for a popup opened in the frame in which the other one's closing is
		// known. One that comes a frame later, while the focus is still on its way, keeps nothing for
		// the button, which then doesn't get the focus at all.
		p.fresh, p.back = true, nil
		if h.refocus != nil && (h.frame == h.refocusAt || h.inPopups && h.frame+1 == h.refocusAt) {
			p.back = h.refocus
		}
		h.refocus, h.refocusNext = nil, false
	}
	h.popups = append(h.popups, p)
	p.drawn = 0
	h.changed = true
}

// Close closes p, if it is open, and before it the popups above it, from the top down: those were opened
// from it, as a select's menu is from a dialog. Each one's OnClose is called.
//
// So what opens another popup for something that was chosen in p closes p first. Menu does: it closes at
// the pick and reports it afterwards.
func (h *Host) Close(p *Popup) {
	i := slices.Index(h.popups, p)
	if i < 0 {
		return
	}
	for n := len(h.popups) - 1; n > i; n-- {
		if n < len(h.popups) && h.popups[n] != p {
			h.closeOne(h.popups[n])
		}
	}
	h.closeOne(p)
}

// closeOne closes p alone.
func (h *Host) closeOne(p *Popup) {
	i := slices.Index(h.popups, p)
	if i < 0 {
		return
	}
	h.popups = slices.Delete(h.popups, i, i+1)
	h.changed = true
	if p.back != nil {
		h.refocus, h.refocusNext, p.back = p.back, false, nil
		h.refocusAt = h.frame
		if h.inPopups { // what closes it here is heard of in the next frame
			h.refocusAt++
		}
	}
	if p.OnClose != nil {
		p.OnClose()
	}
}

// CloseAll closes the popups that are open, from the top down. One that an OnClose opens stays open.
func (h *Host) CloseAll() {
	for i := len(h.popups) - 1; i >= 0; i-- {
		if i < len(h.popups) {
			h.closeOne(h.popups[i])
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

// Covers is whether an open popup was drawn over at, a point of the window in pixels, in the last frame. What
// gets the pointer's events through the router needs no such question. It is for input that comes another
// way, such as a trackpad's pinch.
func (h *Host) Covers(at image.Point) bool {
	for _, p := range h.popups {
		if p.drawn == h.frame && at.In(p.rect) {
			return true
		}
	}
	return false
}

// locate is where a is in the window, if it was laid out in this frame before the call. What is inside an
// op.Record that is still open, or was deferred after the call, isn't found.
func (h *Host) locate(gtx layout.Context, a Anchor) (image.Rectangle, bool) {
	tag, size := a.anchor()
	h.lookups++
	src := h.locator.Source()
	for {
		if _, ok := src.Event(key.FocusFilter{Target: tag}); !ok {
			break
		}
	}
	src.Execute(key.FocusCmd{Tag: tag})
	h.locator.Frame(gtx.Ops)
	if !src.Focused(tag) {
		return image.Rectangle{}, false
	}
	at := h.locator.EditorState().Selection.Transform.Transform(f32.Point{}).Round()
	return image.Rectangle{Min: at, Max: at.Add(size)}, true
}

// pressed closes the popups that a press at at closes.
func (h *Host) pressed(at image.Point) {
	closed := false
	for i := len(h.popups) - 1; i >= 0; i-- {
		if i >= len(h.popups) { // an OnClose closed more
			continue
		}
		p := h.popups[i]
		if p.drawn != h.frame { // opened since the frame before
			continue
		}
		if at.In(p.rect) || p.anchored() && at.In(p.hangs) {
			// A press in a menu or on its button says where the focus goes, as one that closes it does:
			// the button gets no ring for what the pointer did. A dialog still gives the focus back.
			if !p.Modal {
				p.back = nil
			}
			return
		}
		if p.Modal && closed {
			return
		}
		if p.Stay {
			continue
		}
		p.back = nil // the press says where the focus goes
		h.closeOne(p)
		if p.Modal {
			return
		}
		closed = true
	}
}

// Layout draws the popups above everything that was laid out before, and reads Esc and the presses that
// close them. It is called after the window's content, with the whole window as constraints and at its
// origin.
func (h *Host) Layout(gtx layout.Context, th *Theme) {
	window := gtx.Constraints.Max
	h.th = th
	// The wheel is only asked for while there is a tooltip to hide, as each turn of it is a frame then.
	// The host takes nothing of the distance, so what is under the pointer scrolls as without it.
	kinds := pointer.Press
	if h.tips.phase == tipWaiting || h.tips.phase == tipShown {
		kinds |= pointer.Scroll
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: h, Kinds: kinds})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			h.HideTip()
			if e.Kind == pointer.Press {
				h.pressed(e.Position.Round())
			}
		}
	}

	// Each popup is drawn above everything before it. A content may open and close popups: those of the
	// start are gone through, and one that is opened is drawn in the next frame.
	h.order = append(h.order[:0], h.popups...)
	modal := -1 // the top one that is
	for i, p := range h.order {
		if p.Modal {
			modal = i
		}
	}
	h.inPopups = true
	for i, p := range h.order {
		if p.Content == nil || !h.IsOpen(p) {
			continue
		}
		pgtx := gtx
		if i < modal {
			pgtx = gtx.Disabled()
		}
		// A popup that isn't modal has the focus from its first frame on, unless something in it asks
		// for it. A modal one only takes it away: with the focus it would be a stop for Tab between
		// its last field and its first.
		if !p.Modal {
			for {
				if _, ok := pgtx.Event(key.FocusFilter{Target: p}); !ok {
					break
				}
			}
		}
		if p.fresh {
			p.fresh, p.hasTop = false, false
			if p.From != nil {
				if tag, _ := p.From.anchor(); gtx.Focused(tag) {
					p.back = tag
				}
			}
			if p.Modal {
				pgtx.Execute(key.FocusCmd{})
			} else {
				pgtx.Execute(key.FocusCmd{Tag: p})
			}
		}
		p.drawn, p.drawnAt, p.drawnFrom = h.frame+1, p.At, p.From
		margin := gtx.Dp(popupMargin)
		if p.Flush {
			margin = 0
		}
		cgtx := pgtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, window.X-2*margin), max(0, window.Y-2*margin))}
		m := op.Record(gtx.Ops)
		size := cgtx.Constraints.Constrain(p.Content(cgtx).Size)
		content := m.Stop()
		if !h.IsOpen(p) { // its content closed it
			continue
		}
		switch {
		case p.From == nil:
			p.hangs = p.At
		case p.anchored():
			// What it hangs from is in the window's content or in a popup below, which are in the
			// frame by now. If it isn't there any more, the popup stays where it was.
			if r, ok := h.locate(gtx, p.From); ok {
				p.hangs = r
			}
		}
		hangs := p.hangs
		if p.Place == RightOf {
			hangs.Min.Y -= gtx.Dp(p.Lift)
		}
		at := place(p.Place, hangs, size, window, margin, gtx.Dp(p.Gap))
		if p.KeepTop && p.Place == Centered {
			if p.hasTop && p.topWindow == window {
				at.Y = max(margin, min(p.top, window.Y-margin-size.Y))
			}
			p.top, p.hasTop, p.topWindow = at.Y, true, window
		}
		p.rect = image.Rectangle{Min: at, Max: at.Add(size)}

		m = op.Record(gtx.Ops)
		if p.Modal {
			area := clip.Rect{Max: window}.Push(gtx.Ops)
			event.Op(gtx.Ops, &p.scrim)
			if !p.NoScrim {
				paint.ColorOp{Color: theme.ForLinearBlend(th.Scrim, th.Bg)}.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
			}
			area.Pop()
		}
		off := op.Offset(p.rect.Min).Push(gtx.Ops)
		// What is under the popup gets nothing through it. The content isn't cut to the popup's size:
		// its shadow is outside.
		area := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, p)
		area.Pop()
		content.Add(gtx.Ops)
		off.Pop()
		op.Defer(gtx.Ops, m.Stop())
	}
	clear(h.order) // not to keep closed popups alive
	h.order = h.order[:0]
	h.inPopups = false
	h.frame++

	for h.Any() {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			h.closeOne(h.popups[len(h.popups)-1])
		}
	}

	switch {
	case h.refocus == nil:
	case !h.refocusNext:
		h.refocusNext, h.changed = true, true
	default:
		gtx.Execute(key.FocusCmd{Tag: h.refocus})
		h.refocus, h.refocusNext = nil, false
	}

	h.layoutToasts(gtx, th)
	h.layoutTip(gtx, th)

	// The host's handler for presses is above everything and lets every event through.
	m := op.Record(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: window}.Push(gtx.Ops)
	event.Op(gtx.Ops, h)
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
	case LeftOf:
		at = image.Pt(anchor.Min.X-gap-size.X, anchor.Min.Y)
		if right := anchor.Max.X + gap; !fitsX(at.X) && fitsX(right) {
			at.X = right
		}
	case AtPoint:
		at = anchor.Min
	case Centered:
		// The odd pixel is before it, where TradingView's change-interval box has it.
		at = image.Pt((window.X-size.X+1)/2, (window.Y-size.Y+1)/2)
	}
	at.X = max(margin, min(at.X, window.X-margin-size.X))
	at.Y = max(margin, min(at.Y, window.Y-margin-size.Y))
	return at
}
