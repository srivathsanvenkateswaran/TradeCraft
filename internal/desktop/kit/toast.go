package kit

import (
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
)

// ToastKind is what a toast is about, which its left edge shows.
type ToastKind uint8

const (
	Info    ToastKind = iota // the accent colour
	Failure                  // the down colour: something went wrong
	Alert                    // amber: an alert has fired
)

// app.css's .toasts and .toast, in dp.
const (
	toastTime             = 3500 * time.Millisecond
	toastCorner   unit.Dp = 14 // from the window's bottom right corner
	toastGap      unit.Dp = 8  // between two
	toastMaxWidth unit.Dp = 360
	toastPadX     unit.Dp = 12
	toastPadY     unit.Dp = 10
	toastEdge     unit.Dp = 3 // the coloured left edge
	toastRadius   unit.Dp = 6
)

type toast struct {
	text  string
	kind  ToastKind
	d     time.Duration
	until time.Time       // set in the first frame that shows it
	rect  image.Rectangle // where it was drawn last

	// What ToastWith adds to a toast of a text and a kind.
	o      ToastOptions
	card   Area   // the whole card, whose press ToastClicked reports
	close  Button // its ×
	closed bool   // the × was pressed: it goes in the next frame
	action Button // the button under the text, whose press ToastAction reports
	// A card's link and its ×, which are drawn by the card itself.
	linkArea, closeArea Area
}

// ToastOptions is a toast with more than a text: an event's, such as a fired alert's.
type ToastOptions struct {
	ID    string // what ToastClicked reports for a press on the card; "" reports nothing
	Title string // a line over the text, semi-bold; "" for none
	Text  string
	Note  string // a small line under the text in the muted colour, such as the time; "" for none
	Kind  ToastKind
	For   time.Duration // how long it shows; 0 is the usual 3.5 s
	Stay  bool          // it shows until its × is pressed, whatever For says
	Close bool          // it has an × at its top right corner
	// Action, when set, is the label of a button under the text (P): a press on it is reported by ToastAction
	// with the ID, and takes the toast away.
	Action string
	// Group and Most: of the toasts of a group, the newest Most show. An older one goes when a newer one
	// comes, and a line over them says how many went, in the words More gives, until none of the
	// group is left. Most 0 is no limit.
	Group string
	Most  int
	More  func(n int) string
	// Card, when set, draws the toast in tradingview.com's frame at the bottom left of the chart
	// (toastcard.go), with Title, Text and Note as the card's title, text and time.
	Card *ToastCard
}

// Toast shows text at the bottom right of the window for 3.5 s.
//
// It is called while the window's frame is laid out, before the host, as the handler of an event is. What
// calls it at another time asks the window for a frame.
func (h *Host) Toast(text string, kind ToastKind) { h.ToastFor(text, kind, toastTime) }

// ToastFor is Toast for another length of time.
func (h *Host) ToastFor(text string, kind ToastKind, d time.Duration) {
	if d <= 0 {
		d = toastTime
	}
	h.toasts = append(h.toasts, &toast{text: text, kind: kind, d: d})
}

// ToastWith shows a toast with a title, a note, a close button or a limit to its group, as o says. Like
// Toast it is called while the window's frame is laid out, before the host.
func (h *Host) ToastWith(o ToastOptions) {
	d := o.For
	if d <= 0 {
		d = toastTime
	}
	h.toasts = append(h.toasts, &toast{text: o.Text, kind: o.Kind, d: d, o: o})
	if o.Group == "" || o.Most <= 0 {
		return
	}
	n := 0
	for _, t := range h.toasts {
		if t.o.Group == o.Group {
			n++
		}
	}
	for i := 0; n > o.Most && i < len(h.toasts); {
		if h.toasts[i].o.Group != o.Group {
			i++
			continue
		}
		h.toasts = append(h.toasts[:i], h.toasts[i+1:]...) // the oldest of the group
		n--
		if h.toastMore == nil {
			h.toastMore = map[string]int{}
		}
		h.toastMore[o.Group]++
	}
}

// ToastClicked is the id of a toast whose card was pressed since it was asked last, one press at a call.
func (h *Host) ToastClicked() (id string, ok bool) {
	if len(h.toastClicks) == 0 {
		return "", false
	}
	id = h.toastClicks[0]
	h.toastClicks = h.toastClicks[1:]
	return id, true
}

// ToastAction is the id of a toast whose button was pressed since it was asked last, one press at a call.
func (h *Host) ToastAction() (id string, ok bool) {
	if len(h.toastActions) == 0 {
		return "", false
	}
	id = h.toastActions[0]
	h.toastActions = h.toastActions[1:]
	return id, true
}

// layoutToasts draws the toasts above each other, the newest lowest, drops those whose time is over and
// asks for the frame in which the next one goes.
func (h *Host) layoutToasts(gtx layout.Context, th *Theme) {
	if len(h.toasts) == 0 {
		return
	}
	now := gtx.Now
	kept := h.toasts[:0]
	var next time.Time
	groups := map[string]bool{}
	for _, t := range h.toasts {
		// What was pressed on it in the frame before: its × takes it away, its card is reported.
		for t.close.Clicked(gtx) {
			t.closed = true
		}
		for t.action.Clicked(gtx) {
			if !t.closed {
				h.toastActions = append(h.toastActions, t.o.ID)
				t.closed = true
			}
		}
		for t.closeArea.Clicked(gtx) {
			t.closed = true
		}
		for t.linkArea.Clicked(gtx) {
			if !t.closed {
				h.toastActions = append(h.toastActions, t.o.ID) // a card stays when its link is pressed
			}
		}
		for t.card.Clicked(gtx) {
			if t.o.ID != "" && !t.closed {
				h.toastClicks = append(h.toastClicks, t.o.ID)
			}
		}
		if t.until.IsZero() {
			t.until = now.Add(t.d)
		}
		if t.closed || !t.o.Stay && !now.Before(t.until) {
			continue
		}
		if !t.o.Stay && (next.IsZero() || t.until.Before(next)) {
			next = t.until
		}
		if t.o.Group != "" {
			groups[t.o.Group] = true
		}
		kept = append(kept, t)
	}
	clear(h.toasts[len(kept):]) // not to keep their texts
	h.toasts = kept
	for g := range h.toastMore {
		if !groups[g] {
			delete(h.toastMore, g) // the group is empty: its count starts anew
		}
	}
	if len(kept) == 0 {
		return
	}
	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}

	// The cards are at the chart's bottom left; the others at the window's bottom right.
	var cards []*toast
	plain := make([]*toast, 0, len(kept))
	for _, t := range kept {
		if t.o.Card != nil {
			cards = append(cards, t)
		} else {
			plain = append(plain, t)
		}
	}
	h.layoutToastCards(gtx, th, cards)
	kept = plain

	window := gtx.Constraints.Max
	corner := gtx.Dp(toastCorner)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, min(gtx.Dp(toastMaxWidth), window.X-2*corner)), 1<<20)}
	bottom := window.Y - corner
	counted := map[string]bool{}
	for i := len(kept) - 1; i >= 0; i-- {
		t := kept[i]
		m := op.Record(gtx.Ops)
		var size image.Point
		if t.o.Title == "" && t.o.Note == "" && !t.o.Close && t.o.ID == "" && t.o.Action == "" {
			size = th.toastCard(cgtx, t.text, t.kind).Size
		} else {
			size = th.toastEvent(cgtx, t).Size
		}
		card := m.Stop()
		at := image.Pt(window.X-corner-size.X, bottom-size.Y)
		t.rect = image.Rectangle{Min: at, Max: at.Add(size)}
		if at.Y < 0 && i < len(kept)-1 {
			// It and the older ones wait until the newer ones have gone. A short older one that would
			// fit isn't shown before it: they come in the order they were sent.
			for j := range kept[:i+1] {
				kept[j].rect = image.Rectangle{}
			}
			break
		}
		m = op.Record(gtx.Ops)
		off := op.Offset(at).Push(gtx.Ops)
		card.Add(gtx.Ops)
		off.Pop()
		op.Defer(gtx.Ops, m.Stop())
		bottom = at.Y - gtx.Dp(toastGap)
		// Over the oldest of a group that shows: how many of it went.
		g := t.o.Group
		if n := h.toastMore[g]; n > 0 && !counted[g] && t.o.More != nil && !slices.ContainsFunc(kept[:i], func(o *toast) bool { return o.o.Group == g }) {
			counted[g] = true
			m := op.Record(gtx.Ops)
			size := th.toastCard(cgtx, t.o.More(n), t.kind).Size
			card := m.Stop()
			at := image.Pt(window.X-corner-size.X, bottom-size.Y)
			if at.Y < 0 {
				continue
			}
			m = op.Record(gtx.Ops)
			off := op.Offset(at).Push(gtx.Ops)
			card.Add(gtx.Ops)
			off.Pop()
			op.Defer(gtx.Ops, m.Stop())
			bottom = at.Y - gtx.Dp(toastGap)
		}
	}
}

// toastActionGap is the room between a toast's text and its button, in dp (P).
const toastActionGap unit.Dp = 8

// toastCloseBox is the × of an event's toast, in dp: a Ghost button's box at the card's top right corner (P).
const toastCloseBox unit.Dp = 24

// toastEvent draws an event's toast at the origin, at most gtx.Constraints.Max.X wide: the title over the
// text over the note, with the × at the top right when it has one. The whole card takes a press.
func (th *Theme) toastEvent(gtx layout.Context, t *toast) layout.Dimensions {
	line := max(1, gtx.Dp(1))
	edge, padX, padY := gtx.Dp(toastEdge), gtx.Dp(toastPadX), gtx.Dp(toastPadY)
	box := 0
	if t.o.Close {
		box = gtx.Dp(toastCloseBox)
	}
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-edge-line-2*padX-box), 1<<20)}
	m := op.Record(gtx.Ops)
	w, y := 0, 0
	part := func(s string, st TextStyle, col color.NRGBA) {
		if s == "" {
			return
		}
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		d := th.Wrapped(lgtx, s, st, col).Size
		at.Pop()
		w, y = max(w, d.X), y+d.Y+gtx.Dp(2)
	}
	part(t.o.Title, Emphasis, th.Text)
	part(t.text, Body, th.Text)
	part(t.o.Note, Small, th.Muted)
	content := m.Stop()
	y = max(y-gtx.Dp(2), 0)
	// The action's button under the text, 8 dp below it (P), as a dialog's foot button in the compact size.
	var action op.CallOp
	actionAt := 0
	if t.o.Action != "" {
		t.action.Kind, t.action.Size, t.action.Label = Primary, Compact, t.o.Action
		actionAt = y + gtx.Dp(toastActionGap)
		m := op.Record(gtx.Ops)
		bgtx := lgtx
		bgtx.Constraints.Min = image.Point{}
		d := t.action.Layout(bgtx, th)
		action = m.Stop()
		w, y = max(w, d.Size.X), actionAt+d.Size.Y
	}

	size := image.Pt(edge+padX+w+box+padX+line, line+padY+y+padY+line)
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(toastRadius)
	Shadow(gtx, th, r, radius, th.Bg)
	Fill(gtx, r, radius, th.Panel)
	Border(gtx, r, radius, th.Border)
	col := th.Accent
	switch t.kind {
	case Failure:
		col = th.Down
	case Alert:
		col = th.Warning
	}
	left := clip.Rect{Max: image.Pt(edge, size.Y)}.Push(gtx.Ops)
	Fill(gtx, r, radius, col)
	left.Pop()
	at := op.Offset(image.Pt(edge+padX, line+padY)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	at.Pop()
	t.card.Layout(gtx, th, size, toastRadius)
	if t.o.Action != "" {
		// Over the card's area, so that its press is the button's.
		at := op.Offset(image.Pt(edge+padX, line+padY+actionAt)).Push(gtx.Ops)
		action.Add(gtx.Ops)
		at.Pop()
	}
	if t.o.Close {
		t.close.Kind, t.close.Icon, t.close.Size, t.close.Tip = Ghost, icons.Close, Mini, Tip{Name: "Close"}
		at := op.Offset(image.Pt(size.X-line-box-gtx.Dp(4), line+gtx.Dp(4))).Push(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints = layout.Constraints{Max: image.Pt(box, box)}
		t.close.Layout(bgtx, th)
		at.Pop()
	}
	return layout.Dimensions{Size: size}
}

// toastCard draws a toast at the origin, at most gtx.Constraints.Max.X wide.
func (th *Theme) toastCard(gtx layout.Context, s string, kind ToastKind) layout.Dimensions {
	line := max(1, gtx.Dp(1))
	edge, padX, padY := gtx.Dp(toastEdge), gtx.Dp(toastPadX), gtx.Dp(toastPadY)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-edge-line-2*padX), 1<<20)}
	m := op.Record(gtx.Ops)
	text := th.Wrapped(lgtx, s, Body, th.Text).Size
	content := m.Stop()

	size := image.Pt(edge+padX+text.X+padX+line, line+padY+text.Y+padY+line)
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(toastRadius)
	Shadow(gtx, th, r, radius, th.Bg)
	Fill(gtx, r, radius, th.Panel)
	Border(gtx, r, radius, th.Border)
	col := th.Accent
	switch kind {
	case Failure:
		col = th.Down
	case Alert:
		col = th.Warning
	}
	// The left edge is the card's left end, with its corners. Fill makes only the corners paths: clipped by
	// a path of the whole card, Mesa left the straight part a little short of full, which shows as a tint of
	// the background on a light one.
	left := clip.Rect{Max: image.Pt(edge, size.Y)}.Push(gtx.Ops)
	Fill(gtx, r, radius, col)
	left.Pop()
	at := op.Offset(image.Pt(edge+padX, line+padY)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	at.Pop()
	return layout.Dimensions{Size: size}
}
