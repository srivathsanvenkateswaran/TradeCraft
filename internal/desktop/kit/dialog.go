package kit

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
)

// Lengths of a dialog, in dp. They are TradingView's (tradingview-ui-measurements.md, 1.4, 1.5, 3 and 8)
// except those marked (P), which it doesn't give. The card's corners are card.go's.
const (
	dialogWidth = 380 // the indicator settings
	dialogWide  = 840 // symbol search, the indicators
	dialogPad   = 20  // left and right of everything, above the title, and under a body without a foot
	dialogRow   = 34  // the close button, and the foot's buttons
	dialogGap   = 12  // between the foot's buttons, and between a long title and the close button
	// The close button's box is 17 dp from the card's top and right: 3 dp nearer the edge than the title.
	dialogCrossOut = 3
	dialogTitle    = 28 // the title's line
	dialogHeadGap  = 20 // under the title
	dialogFootGap  = 16 // over the foot: the foot's own padding (8.3); a body brings what it has under its last row
	dialogFootPad  = 16 // under the foot

	// app.css's, for a window that is too small (P): TradingView's rule wasn't measured.
	dialogWidthPart = 0.94 // of the window's width, at most
	dialogWidePart  = 0.96
	dialogHighPart  = 0.78 // of the window's height, at most
)

// Dialog is a card in the middle of the window: a head with the title and a close button, a body, and a
// foot with buttons. The window under it is dimmed by the theme's scrim, as under TradingView's symbol
// search, unless NoScrim is set, as for its indicator settings and Go to. The caller keeps it between frames and may change its fields while it is
// open.
//
// It is a modal popup of the host. While it is open nothing under it gets events, Host.Modal is true, and
// Tab goes through the close button, the body's fields and buttons and the foot's buttons only. Esc, the
// close button and a press beside the card close it; a text field in it takes Esc first.
//
// The body is as wide as the card less 20 dp at each side. It is as high as it says, and the dialog scrolls
// it when the window has no room for that: by the wheel, by a scrollbar, and to a field that Tab goes to.
// A dialog that is opened is at its top.
//
// Enter presses Default when nothing in the dialog takes Enter: a text field does, and a button that has
// the focus.
//
// The button that opened the dialog with the keyboard, which Open is told, has the focus again when it
// closes.
type Dialog struct {
	Title string
	Wide  bool    // 840 dp instead of 380
	Width unit.Dp // another width than those two, or 0
	// Body draws the body, gtx.Constraints.Max.X wide.
	Body layout.Widget
	// Pinned, when set, is drawn over the body's left part and stays where it is while the body scrolls, as
	// the sections' column of tradingview.com's chart Settings beside a long section: the Body leaves it the
	// room. The body counts as at least as high as it is. In a card too low for all of it, it moves up with
	// the body just as far as its end needs. It is laid out after the Body, with the same constraints.
	Pinned layout.Widget
	// Fitted is for a body that scrolls itself, such as a field over a List. It gets all of the card's width,
	// for rows from edge to edge, and in Max.Y the room there is in the window. It stays within that, and the
	// dialog doesn't scroll it.
	Fitted bool
	// Flush is for a Fitted body in a dialog without a foot: it reaches the card's bottom edge, as the list
	// of tradingview.com's Indicators dialog does, instead of ending 20 dp above it.
	Flush bool
	// Radius is the card's corners when they aren't DialogRadius: tradingview.com's Indicators dialog has 12.
	Radius unit.Dp
	Foot   []*Button     // right-aligned, in the Regular size; none, and no Left: no foot
	Left   layout.Widget // at the left of the foot (a hint text, a select), or nil
	// Default is the button that Enter presses, usually the foot's main one, or nil.
	Default *Button
	// NoScrim leaves the window under the dialog as light as it is. Nothing under it gets events all the same.
	NoScrim bool
	// HideTitle leaves the head out: the title is for screen readers only and there is no close button, as
	// in tradingview.com's symbol search. The body starts at the card's top.
	HideTitle bool
	// Height, when set, is how high the card is when the window has the room, with the body as high as the
	// rest. Without it the card is as high as what it holds, at most 78% of the window's height.
	Height unit.Dp
	// Margin, when set, is the least room between the card and the window's edges, in place of the share
	// of the window that the card may take otherwise.
	Margin unit.Dp
	// Fit, when set, is the card's largest size in a window of window device pixels, in place of the width
	// and Height: for a dialog whose size goes by the window's, as symbol search's, which is smaller in a
	// window 800 dp wide or less. The card keeps Margin from the window's edges all the same, and is as
	// high as Fit says.
	Fit func(gtx layout.Context, window image.Point) image.Point
	// Floating is a dialog that isn't modal, as tradingview.com's chart Settings: the window under it isn't
	// dimmed and gets its events, Host.Modal stays false, and a press beside the card reaches what is
	// there and leaves the dialog open. Esc, while nothing was opened after it, and the close button close
	// it. Tab isn't kept inside it.
	Floating bool
	// Light is a dialog that isn't modal and goes at a press beside it, as tradingview.com's Go to: the
	// window under it isn't dimmed, Host.Modal stays false, and a press beside the card closes the dialog
	// and reaches what is there, as under a menu. Tab isn't kept inside it.
	Light bool
	// EnterDefault has Enter press Default also while a button of the head or the foot has the focus, as
	// in tradingview.com's Go to, where Enter goes wherever the focus is. Space presses the focused button.
	EnterDefault bool
	// KeepTop keeps the card's top where it was when the dialog opened while its height changes, as
	// TradingView's indicator settings when another tab is shown, instead of putting its middle in the
	// window's again. It still moves up into the window when it has to, and is in the window's middle
	// again when the window's size changes.
	KeepTop bool
	// OnClose is called whenever the dialog closes: by Esc, a press beside it, its close button or Close.
	OnClose func()

	host    *Host
	popup   Popup
	close   Button
	closed  bool // by something else than Close, and Closed hasn't said so yet
	closing bool // Close is running

	scroller scroller
	bar      Scrollbar
	over     bool        // the pointer is over the body; its address is the tag of that handler
	off      int         // how far the body is scrolled, in device pixels
	most     int         // how far it can be
	bodyAt   image.Point // where the body's origin was drawn last, in the card
}

// Open opens the dialog above everything else that h has. from is the button that opens it, as for
// Menu.Open, or nil; the dialog doesn't hang from it.
func (d *Dialog) Open(h *Host, from Anchor) {
	if d.popup.Content == nil {
		d.popup = Popup{Place: Centered, Modal: true, Content: d.layout, OnClose: d.onClose}
	}
	if !h.IsOpen(&d.popup) {
		d.off, d.closed = 0, false
	}
	d.host = h
	d.popup.From, d.popup.NoScrim, d.popup.KeepTop = from, d.NoScrim, d.KeepTop
	d.popup.Modal, d.popup.Stay = !d.Floating && !d.Light, d.Floating
	h.Open(&d.popup)
}

// Close closes the dialog, and before it what was opened from it, such as the list of a select.
func (d *Dialog) Close(h *Host) {
	d.closing = true
	h.Close(&d.popup)
	d.closing = false
}

// Rect is where the card was drawn last, in pixels of the window.
func (d *Dialog) Rect() image.Rectangle { return d.popup.Rect() }

// BodyAt is where the body's origin was drawn last, in pixels of the window: what the body draws at a place
// of its own is that far from the window's corner.
func (d *Dialog) BodyAt() image.Point { return d.popup.Rect().Min.Add(d.bodyAt) }

// ScrollTo scrolls the body so that y, in device pixels from its top, is at the top of what shows, or as near
// to it as the body's height lets it be. A Body may call it while it is laid out: that frame shows it.
func (d *Dialog) ScrollTo(y int) { d.off = max(0, y) }

// IsOpen is whether the dialog is open.
func (d *Dialog) IsOpen(h *Host) bool { return h != nil && h.IsOpen(&d.popup) }

// Closed is whether the dialog was closed by Esc, the close button or a press beside it, or by the host
// with something under it. It is true once, in the frame after that, and not for Close.
//
// It reads no events, so any context will do.
func (d *Dialog) Closed(layout.Context) bool {
	closed := d.closed
	d.closed = false
	return closed
}

func (d *Dialog) onClose() {
	if !d.closing {
		d.closed = true
	}
	if d.OnClose != nil {
		d.OnClose()
	}
}

// layout is the popup's content.
func (d *Dialog) layout(gtx layout.Context) layout.Dimensions {
	h := d.host
	for d.close.Clicked(gtx) {
		h.Close(&d.popup)
	}
	if !h.IsOpen(&d.popup) {
		return layout.Dimensions{}
	}
	// The host gives a popup the window less its margin.
	margin := gtx.Dp(popupMargin)
	window := gtx.Constraints.Max.Add(image.Pt(2*margin, 2*margin))
	part := dialogWidthPart
	if d.Wide {
		part = dialogWidePart
	}
	// The most the window leaves it: a share of it, or all of it less Margin.
	most := image.Pt(
		min(int(math.Round(part*float64(window.X))), gtx.Constraints.Max.X),
		min(int(math.Round(dialogHighPart*float64(window.Y))), gtx.Constraints.Max.Y),
	)
	if d.Margin > 0 {
		room := window.Sub(image.Pt(2*gtx.Dp(d.Margin), 2*gtx.Dp(d.Margin)))
		most = image.Pt(max(0, min(room.X, gtx.Constraints.Max.X)), max(0, min(room.Y, gtx.Constraints.Max.Y)))
	}
	size := image.Pt(min(gtx.Dp(d.width()), most.X), most.Y)
	switch {
	case d.Fit != nil:
		fit := d.Fit(gtx, window)
		size = image.Pt(min(fit.X, most.X), min(fit.Y, most.Y))
	case d.Height > 0:
		size.Y = min(gtx.Dp(d.Height), most.Y)
	}
	d.popup.NoScrim = d.NoScrim
	dims := d.card(gtx, h.th, size.X, size.Y)

	// Enter that nothing in the dialog has taken: keys go to who asks first, and its fields and buttons
	// have by now. A menu over the dialog asks after it, so the dialog asks only while it is the top
	// popup. Under another dialog it has no events.
	// Its body may have closed it, and it may have been the only one.
	for len(h.popups) > 0 && h.popups[len(h.popups)-1] == &d.popup {
		ev, ok := gtx.Event(key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && d.Default != nil && !d.Default.Disabled {
			d.Default.clicks++
			gtx.Execute(op.InvalidateCmd{}) // for a caller that asks Clicked before the host is laid out
		}
	}
	return dims
}

// width is how wide the card is when the window has the room.
func (d *Dialog) width() unit.Dp {
	switch {
	case d.Width > 0:
		return d.Width
	case d.Wide:
		return dialogWide
	}
	return dialogWidth
}

// card draws the dialog at the origin, width device pixels wide and at most maxHeight high.
func (d *Dialog) card(gtx layout.Context, th *Theme, width, maxHeight int) layout.Dimensions {
	pad := gtx.Dp(dialogPad)
	top := pad + gtx.Dp(dialogTitle) + gtx.Dp(dialogHeadGap) // of the body
	if d.HideTitle {
		top = 0
	}

	// The foot and the body are drawn into macros: the card is as high as they are.
	bottom := pad // under the body
	var foot op.CallOp
	hasFoot := len(d.Foot) > 0 || d.Left != nil
	if hasFoot {
		m := op.Record(gtx.Ops)
		bottom = gtx.Dp(dialogFootGap) + d.layoutFoot(gtx, th, max(0, width-2*pad)) + gtx.Dp(dialogFootPad)
		foot = m.Stop()
	} else if d.Fitted && d.Flush {
		bottom = 0
	}
	room := max(0, maxHeight-top-bottom)
	bgtx := gtx
	bgtx.Constraints = layout.Constraints{Min: image.Pt(max(0, width-2*pad), 0), Max: image.Pt(max(0, width-2*pad), 1<<20)}
	left := pad
	if d.Fitted {
		left = 0
		bgtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, room)}
	}
	content := 0
	m := op.Record(gtx.Ops)
	if d.Body != nil {
		content = d.Body(bgtx).Size.Y
	}
	body := m.Stop()
	pinnedH := 0
	var pinned op.CallOp
	if d.Pinned != nil {
		m := op.Record(gtx.Ops)
		pinnedH = d.Pinned(bgtx).Size.Y
		pinned = m.Stop()
		content = max(content, pinnedH)
	}
	view := min(content, room)
	d.most = content - view

	for gtx.Enabled() {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.over, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			d.over = e.Kind == pointer.Enter
		}
	}
	off := min(d.off, d.most)
	var bar op.CallOp
	if d.most > 0 {
		off = max(0, min(off+d.scroller.update(gtx, off, d.most-off), d.most))
		sgtx := gtx
		sgtx.Constraints = layout.Constraints{Max: image.Pt(width, view)}
		m := op.Record(gtx.Ops)
		Scroll(sgtx, th, &d.bar, d.over, float32(off)/float32(content), float32(off+view)/float32(content))
		bar = m.Stop()
		off = max(0, min(off+int(math.Round(float64(d.bar.ScrollDistance())*float64(content))), d.most))
	}
	if d.most == 0 || !gtx.Enabled() {
		d.over = false // its handler isn't there
	}
	d.off = off

	// A window that hasn't room for the head and the foot cuts the card off at the most it may be.
	r := image.Rectangle{Max: image.Pt(width, min(top+view+bottom, maxHeight))}
	if d.Height > 0 || d.Fit != nil {
		r.Max.Y = maxHeight
	}
	radius := DialogRadius
	if d.Radius > 0 {
		radius = d.Radius
	}
	dialogCard(gtx, th, r, gtx.Dp(radius), !d.NoScrim && !d.Floating && !d.Light)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	if d.HideTitle {
		semantic.LabelOp(d.Title).Add(gtx.Ops)
	} else {
		d.layoutHead(gtx, th, width)
	}

	area := clip.Rect{Min: image.Pt(0, top), Max: image.Pt(width, top+view)}.Push(gtx.Ops)
	if d.most > 0 && gtx.Enabled() {
		event.Op(gtx.Ops, &d.over)
		d.scroller.add(gtx.Ops)
	}
	d.bodyAt = image.Pt(left, top-off)
	at := op.Offset(d.bodyAt).Push(gtx.Ops)
	body.Add(gtx.Ops)
	at.Pop()
	if d.Pinned != nil {
		at := op.Offset(image.Pt(left, top-min(off, max(0, pinnedH-view)))).Push(gtx.Ops)
		pinned.Add(gtx.Ops)
		at.Pop()
	}
	if d.most > 0 {
		at = op.Offset(image.Pt(width-gtx.Dp(scrollbarWidth), top)).Push(gtx.Ops)
		bar.Add(gtx.Ops)
		at.Pop()
	}
	area.Pop()

	if hasFoot {
		// In a card of a set height the body's part is as high as the rest, so the foot is at the bottom
		// however short the body is.
		slot := view
		if d.Height > 0 || d.Fit != nil {
			slot = room
		}
		at = op.Offset(image.Pt(pad, top+slot+gtx.Dp(dialogFootGap))).Push(gtx.Ops)
		foot.Add(gtx.Ops)
		at.Pop()
	}
	return layout.Dimensions{Size: r.Size()}
}

// layoutHead draws the title and the close button at the top of a card that is width device pixels wide.
func (d *Dialog) layoutHead(gtx layout.Context, th *Theme, width int) {
	pad, row := gtx.Dp(dialogPad), gtx.Dp(dialogRow)
	b := &d.close
	b.Kind, b.inDialog, b.Icon, b.spaceOnly = Bar, true, icons.Close, d.EnterDefault
	if b.Tip.Name == "" {
		b.Tip = Tip{Name: "Close"}
	}
	bgtx := gtx
	bgtx.Constraints = layout.Constraints{Max: image.Pt(width, row)}
	right := width - pad + gtx.Dp(dialogCrossOut)
	m := op.Record(gtx.Ops)
	cross := b.Layout(bgtx, th).Size
	button := m.Stop()
	at := op.Offset(image.Pt(right-cross.X, pad-gtx.Dp(dialogCrossOut))).Push(gtx.Ops)
	button.Add(gtx.Ops)
	at.Pop()

	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, right-cross.X-gtx.Dp(dialogGap)-pad), row)}
	_, sp := th.face(heading)
	at = op.Offset(image.Pt(pad, pad+(gtx.Dp(dialogTitle)-lineBox(gtx, sp))/2)).Push(gtx.Ops)
	th.Label(tgtx, d.Title, heading, th.Text)
	at.Pop()
}

// layoutFoot draws what Left is and the buttons in a row of width device pixels, and returns how high that
// is.
func (d *Dialog) layoutFoot(gtx layout.Context, th *Theme, width int) int {
	gap := gtx.Dp(dialogGap)
	// The buttons are drawn from the left, to know how wide they are together.
	bgtx := gtx
	bgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	m := op.Record(gtx.Ops)
	var buttons image.Point
	for _, b := range d.Foot {
		if b == nil {
			continue
		}
		if buttons.X > 0 {
			buttons.X += gap
		}
		b.Size, b.spaceOnly = Regular, d.EnterDefault
		at := op.Offset(image.Pt(buttons.X, 0)).Push(gtx.Ops)
		size := b.Layout(bgtx, th).Size
		at.Pop()
		buttons.X += size.X
		buttons.Y = max(buttons.Y, size.Y)
	}
	row := m.Stop()

	var left image.Point
	var hint op.CallOp
	if d.Left != nil {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, width-buttons.X-gap), 1<<20)}
		m := op.Record(gtx.Ops)
		left = d.Left(lgtx).Size
		hint = m.Stop()
	}
	height := max(buttons.Y, left.Y)
	if d.Left != nil {
		at := op.Offset(image.Pt(0, (height-left.Y)/2)).Push(gtx.Ops)
		hint.Add(gtx.Ops)
		at.Pop()
	}
	at := op.Offset(image.Pt(width-buttons.X, (height-buttons.Y)/2)).Push(gtx.Ops)
	row.Add(gtx.Ops)
	at.Pop()
	return height
}
