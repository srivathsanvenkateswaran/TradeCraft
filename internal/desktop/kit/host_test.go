package kit

import (
	"image"
	"maps"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// box is a popup's content of a fixed size, in device pixels, that keeps the constraints it got.
type box struct {
	size image.Point
	got  layout.Constraints
}

func (b *box) layout(gtx layout.Context) layout.Dimensions {
	b.got = gtx.Constraints
	return layout.Dimensions{Size: gtx.Constraints.Constrain(b.size)}
}

// hostWindow is a window of 400 × 300 with a host. content is laid out before the host, at the origin.
func hostWindow(t *testing.T, scale float32, h *Host, content func(gtx layout.Context)) *kittest.Window {
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	return kittest.New(t, image.Pt(400, 300), scale, func(gtx layout.Context) {
		if content != nil {
			cgtx := gtx
			cgtx.Constraints.Min = image.Point{}
			content(cgtx)
		}
		h.Layout(gtx, th)
	})
}

// under is a button of the window's content at (20, 10), which counts its clicks.
type under struct {
	Button
	clicks int
}

func (u *under) layout(gtx layout.Context) {
	for u.Clicked(gtx) {
		u.clicks++
	}
	defer op.Offset(image.Pt(20, 10)).Push(gtx.Ops).Pop()
	u.Layout(gtx, NewTheme(theme.Dark, shaper))
}

func TestPopupIsAboveTheContent(t *testing.T) {
	var h Host
	below := under{Button: Button{Label: "Below"}}
	inside := &Button{Label: "Inside"}
	clicks := 0
	th := NewTheme(theme.Dark, shaper)
	p := &Popup{At: image.Rect(10, 0, 20, 8), Content: func(gtx layout.Context) layout.Dimensions {
		for inside.Clicked(gtx) {
			clicks++
		}
		at := op.Offset(image.Pt(40, 2)).Push(gtx.Ops)
		inside.Layout(gtx, th)
		at.Pop()
		return layout.Dimensions{Size: image.Pt(200, 100)}
	}}
	w := hostWindow(t, 1, &h, below.layout)
	w.Move(60, 20) // over both buttons
	if !below.Hovered() {
		t.Fatal("without a popup the button below isn't hovered")
	}
	h.Open(p)
	w.Frame()
	if below.Hovered() {
		t.Error("the button under the popup is hovered")
	}
	if !inside.Hovered() {
		t.Error("the popup's button isn't hovered under the pointer")
	}
	w.Click(60, 20)
	if clicks != 1 || below.clicks != 0 {
		t.Errorf("a click on the popup's button: %d clicks for it and %d for the one below", clicks, below.clicks)
	}
	// A part of the popup with nothing in it covers the content too.
	w.Click(25, 12)
	if below.clicks != 0 || below.Hovered() || !h.IsOpen(p) {
		t.Errorf("a click on the popup beside its button: %d clicks below, hovered %v, open %v", below.clicks, below.Hovered(), h.IsOpen(p))
	}
	if w.Cursor() != pointer.CursorDefault {
		t.Errorf("over the popup beside its button the cursor is %v", w.Cursor())
	}
}

func TestEscClosesTheTopPopupOnly(t *testing.T) {
	var h Host
	var closed []string
	first := &Popup{Place: Centered, Content: (&box{size: image.Pt(100, 100)}).layout, OnClose: func() { closed = append(closed, "first") }}
	second := &Popup{Place: Centered, Content: (&box{size: image.Pt(50, 50)}).layout, OnClose: func() { closed = append(closed, "second") }}
	escapes := 0
	w := hostWindow(t, 1, &h, func(gtx layout.Context) {
		// As the shell does: it reads no key while a popup is open.
		if h.Any() {
			return
		}
		for {
			e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if e.(key.Event).State == key.Press {
				escapes++
			}
		}
	})
	h.Open(first)
	h.Open(second)
	w.Frame()

	w.Press(key.NameEscape, 0)
	if !slices.Equal(closed, []string{"second"}) || h.IsOpen(second) || !h.IsOpen(first) || !h.Any() {
		t.Fatalf("after one Esc: closed %v, first open %v, second open %v", closed, h.IsOpen(first), h.IsOpen(second))
	}
	w.Press(key.NameEscape, 0)
	if !slices.Equal(closed, []string{"second", "first"}) || h.Any() {
		t.Fatalf("after two: closed %v, any open %v", closed, h.Any())
	}
	if escapes != 0 {
		t.Errorf("the content got %d of the popups' Esc", escapes)
	}
	w.Press(key.NameEscape, 0)
	if escapes != 1 || len(closed) != 2 {
		t.Errorf("the third Esc: the content got %d, closed %v", escapes, closed)
	}
	if _, ok := w.Wakeup(); ok {
		t.Error("a frame is asked for after the popups have closed")
	}
}

func TestPressOutside(t *testing.T) {
	for _, modal := range []bool{false, true} {
		var h Host
		below := under{Button: Button{Label: "Below"}}
		closed := 0
		p := &Popup{
			At: image.Rect(200, 100, 260, 120), Modal: modal,
			Content: (&box{size: image.Pt(100, 80)}).layout, OnClose: func() { closed++ },
		}
		w := hostWindow(t, 1, &h, below.layout)
		h.Open(p)
		w.Frame()

		// Inside it, and on what it hangs from, is not outside.
		w.Click(250, 150)
		w.Click(210, 110)
		if !h.IsOpen(p) || closed != 0 {
			t.Fatalf("modal %v: a press on the popup or its anchor closed it", modal)
		}
		w.Move(30, 20)
		if below.Hovered() == modal {
			t.Errorf("modal %v: the button beside the popup is hovered: %v", modal, below.Hovered())
		}
		w.Click(30, 20)
		if h.IsOpen(p) || closed != 1 {
			t.Errorf("modal %v: after a press outside it is open: %v, closed %d times", modal, h.IsOpen(p), closed)
		}
		if want := map[bool]int{false: 1, true: 0}[modal]; below.clicks != want {
			t.Errorf("modal %v: the button under the press got %d clicks, want %d", modal, below.clicks, want)
		}
		// Without the popup the button is like before.
		w.Click(30, 20)
		if want := map[bool]int{false: 2, true: 1}[modal]; below.clicks != want || !below.Hovered() {
			t.Errorf("modal %v: after it closed the button has %d clicks, want %d, hovered %v", modal, below.clicks, want, below.Hovered())
		}
	}
}

// A press closes the popups that aren't modal from the top down, until one has the press in it or is
// modal. A dialog is closed by a press on its scrim only when nothing is above it.
func TestPressOutsideClosesTheMenusAboveIt(t *testing.T) {
	var h Host
	var closed []string
	mk := func(name string, p *Popup) *Popup {
		p.OnClose = func() { closed = append(closed, name) }
		return p
	}
	dialog := mk("dialog", &Popup{Place: Centered, Modal: true, Content: (&box{size: image.Pt(300, 200)}).layout}) // (50,50)-(350,250)
	menu := mk("menu", &Popup{At: image.Rect(100, 100, 150, 120), Content: (&box{size: image.Pt(80, 60)}).layout}) // (100,120)-(180,180)
	sub := mk("sub", &Popup{At: image.Rect(100, 130, 180, 150), Place: RightOf, Content: (&box{size: image.Pt(60, 60)}).layout})
	w := hostWindow(t, 1, &h, nil)
	open := func() {
		closed = closed[:0]
		h.Open(dialog)
		h.Open(menu)
		h.Open(sub)
		w.Frame()
	}
	for _, tc := range []struct {
		name string
		x, y float32
		want []string
	}{
		{"in the submenu", 200, 150, nil},
		{"on the row the submenu hangs from", 120, 140, nil},
		{"in the menu beside that row", 120, 170, []string{"sub"}},
		{"on the button the menu hangs from", 120, 110, []string{"sub"}},
		{"in the dialog", 300, 220, []string{"sub", "menu"}},
		{"on the scrim", 10, 10, []string{"sub", "menu"}},
	} {
		open()
		w.Click(tc.x, tc.y)
		if !slices.Equal(closed, tc.want) {
			t.Errorf("a press %s closed %v, want %v", tc.name, closed, tc.want)
		}
	}
	h.CloseAll()
	closed = closed[:0]
	h.Open(dialog)
	w.Frame()
	w.Click(10, 10)
	if !slices.Equal(closed, []string{"dialog"}) {
		t.Errorf("a press on the scrim of a dialog with nothing above it closed %v", closed)
	}

	// Any button of the mouse closes. What an OnClose opens at the press stays open.
	other := 0
	menu.OnClose = func() { h.Open(&Popup{Content: (&box{size: image.Pt(10, 10)}).layout, OnClose: func() { other++ }}) }
	h.Open(menu)
	w.Frame()
	w.Send(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: f32.Pt(300, 250)})
	if h.IsOpen(menu) || other != 0 || !h.Any() {
		t.Errorf("a press of the other button: the menu is open %v, the popup that opened then was closed %d times", h.IsOpen(menu), other)
	}
}

// A menu that the content opens at a press, as for a right click, isn't closed by that press. The next one
// outside it closes it.
func TestPopupOpenedAtAPressStaysOpen(t *testing.T) {
	var h Host
	menu := &Popup{Content: (&box{size: image.Pt(80, 60)}).layout}
	var tag bool
	w := hostWindow(t, 1, &h, func(gtx layout.Context) {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &tag, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Buttons == pointer.ButtonSecondary {
				at := e.Position.Round()
				menu.At = image.Rectangle{Min: at, Max: at}
				h.Open(menu)
			}
		}
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &tag)
	})
	right := pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: f32.Pt(100, 100)}
	w.Send(right)
	if !h.IsOpen(menu) || menu.Rect() != image.Rect(100, 100, 180, 160) {
		t.Fatalf("after the press that opened it the menu is open: %v, at %v", h.IsOpen(menu), menu.Rect())
	}
	right.Kind, right.Buttons = pointer.Release, 0
	w.Send(right)
	// Another one somewhere else moves it there: the content gets the press too.
	right.Kind, right.Buttons, right.Position = pointer.Press, pointer.ButtonSecondary, f32.Pt(250, 200)
	w.Send(right)
	if !h.IsOpen(menu) || menu.Rect().Min != image.Pt(250, 200) {
		t.Errorf("after a second press beside it the menu is open: %v, at %v", h.IsOpen(menu), menu.Rect())
	}
	right.Kind, right.Buttons = pointer.Release, 0
	w.Send(right)
	w.Click(20, 20)
	if h.IsOpen(menu) {
		t.Error("a click beside the menu left it open")
	}
}

func TestOpenAndClose(t *testing.T) {
	var h Host
	var closed []string
	mk := func(name string, modal bool) *Popup {
		return &Popup{Place: Centered, Modal: modal, Content: (&box{size: image.Pt(10, 10)}).layout, OnClose: func() { closed = append(closed, name) }}
	}
	a, b, c := mk("a", false), mk("b", true), mk("c", false)
	if h.Any() || h.Modal() || h.IsOpen(a) {
		t.Error("a new host has a popup")
	}
	h.Close(a) // not open
	h.Open(a)
	h.Open(b)
	h.Open(c)
	if !h.Any() || !h.Modal() || !h.IsOpen(a) || !h.IsOpen(b) || !h.IsOpen(c) {
		t.Error("three opened popups aren't all open")
	}
	h.Open(a) // to the top: Esc closes it first
	w := hostWindow(t, 1, &h, nil)
	w.Press(key.NameEscape, 0)
	if !slices.Equal(closed, []string{"a"}) {
		t.Errorf("Esc closed %v, want the one that was opened again", closed)
	}
	// Closing one closes what was opened from it, which is above it.
	h.Close(b)
	h.Close(b)
	if !slices.Equal(closed, []string{"a", "c", "b"}) || h.Any() {
		t.Errorf("after Close of the lower one: closed %v", closed)
	}
	h.Open(c)
	h.Open(a)
	h.Open(b)
	h.Close(b)
	if !slices.Equal(closed, []string{"a", "c", "b", "b"}) || h.Modal() || !h.IsOpen(a) {
		t.Errorf("after Close of the top one: closed %v, modal %v", closed, h.Modal())
	}
	h.CloseAll()
	if !slices.Equal(closed, []string{"a", "c", "b", "b", "a", "c"}) || h.Any() {
		t.Errorf("CloseAll closed %v, from the top down", closed)
	}
	// A popup without OnClose, and one that opens another when it closes.
	d := &Popup{Content: (&box{}).layout}
	d.OnClose = func() { h.Open(a) }
	h.Open(d)
	h.Open(&Popup{Content: (&box{}).layout})
	h.CloseAll()
	if !h.IsOpen(a) || h.IsOpen(d) {
		t.Error("a popup that was opened while all were closed isn't open")
	}
}

func TestPopupsStayInTheWindow(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		s := func(v int) int { return int(float32(v) * scale) }
		window := image.Pt(400, 300)
		var h Host
		w := kittest.New(t, window, scale, func(gtx layout.Context) { h.Layout(gtx, NewTheme(theme.Dark, shaper)) })
		margin := s(8)
		inside := image.Rectangle{Min: image.Pt(margin, margin), Max: window.Sub(image.Pt(margin, margin))}
		open := func(p *Popup) image.Rectangle {
			h.CloseAll()
			h.Open(p)
			w.Frame()
			return p.Rect()
		}
		content := &box{size: image.Pt(120, 90)}

		// Below an anchor at the bottom edge there is no room: it opens above.
		anchor := image.Rect(100, 270, 160, 296)
		if got, want := open(&Popup{At: anchor, Content: content.layout}), image.Rect(100, 180, 220, 270); got != want {
			t.Errorf("%gx, below an anchor at the bottom: %v, want %v", scale, got, want)
		}
		// At the right edge it is moved to the left.
		anchor = image.Rect(340, 10, 396, 40)
		got := open(&Popup{At: anchor, Content: content.layout})
		if got.Max.X > 400-margin || got.Min.Y != 40 || got.Size() != content.size {
			t.Errorf("%gx, below an anchor at the right: %v", scale, got)
		}
		if want := image.Rect(400-margin-120, 40, 400-margin, 130); got != want {
			t.Errorf("%gx, below an anchor at the right: %v, want %v", scale, got, want)
		}
		// One that is wider and higher than the window gets the window less the margin.
		big := &box{size: image.Pt(1000, 1000)}
		got = open(&Popup{At: anchor, Content: big.layout})
		if want := (layout.Constraints{Max: window.Sub(image.Pt(2*margin, 2*margin))}); big.got != want || got != inside {
			t.Errorf("%gx, too large a popup: constraints %v, want %v; at %v, want %v", scale, big.got, want, got, inside)
		}
		if scale == 1 && big.got.Max.X != 384 {
			t.Errorf("the most a popup gets of 400 px is %d", big.got.Max.X)
		}
		// Wherever the anchor is, and whichever way the popup opens, all of it is in the window.
		for _, place := range []Placement{Below, BelowRight, RightOf, Above, Centered} {
			for _, anchor := range []image.Rectangle{
				image.Rect(0, 0, 30, 20), image.Rect(370, 0, 400, 20), image.Rect(0, 280, 30, 300), image.Rect(370, 280, 400, 300),
				image.Rect(180, 140, 220, 160), image.Rect(-50, -50, -10, -10), image.Rect(500, 400, 520, 420),
			} {
				if got := open(&Popup{At: anchor, Place: place, Content: content.layout}); !got.In(inside) || got.Size() != content.size {
					t.Errorf("%gx, placement %d at %v: %v isn't inside %v", scale, place, anchor, got, inside)
				}
			}
		}
		// The window gets smaller: the popup comes along.
		p := &Popup{At: image.Rect(300, 200, 340, 220), Content: content.layout}
		open(p)
		w.Resize(image.Pt(260, 200))
		if got := p.Rect(); !got.In(image.Rect(margin, margin, 260-margin, 200-margin)) {
			t.Errorf("%gx, in a smaller window: %v", scale, got)
		}
	}
}

func TestPlacements(t *testing.T) {
	window, size := image.Pt(1000, 800), image.Pt(200, 100)
	anchor := image.Rect(400, 300, 460, 330)
	for _, tc := range []struct {
		name   string
		place  Placement
		anchor image.Rectangle
		gap    int
		want   image.Point
	}{
		{"Below", Below, anchor, 0, image.Pt(400, 330)},
		{"Below with a gap", Below, anchor, 4, image.Pt(400, 334)},
		{"BelowRight", BelowRight, anchor, 0, image.Pt(260, 330)},
		{"RightOf", RightOf, anchor, 0, image.Pt(460, 300)},
		{"RightOf with a gap", RightOf, anchor, 4, image.Pt(464, 300)},
		{"Above", Above, anchor, 0, image.Pt(400, 200)},
		{"Above with a gap", Above, anchor, 4, image.Pt(400, 196)},
		{"Centered", Centered, anchor, 0, image.Pt(400, 350)},
		// What doesn't fit on its side goes to the other one, with the gap.
		{"Below at the bottom", Below, image.Rect(400, 700, 460, 730), 4, image.Pt(400, 596)},
		{"BelowRight at the bottom", BelowRight, image.Rect(400, 700, 460, 730), 0, image.Pt(260, 600)},
		{"Above at the top", Above, image.Rect(400, 50, 460, 80), 4, image.Pt(400, 84)},
		{"RightOf at the right", RightOf, image.Rect(900, 300, 960, 330), 4, image.Pt(696, 300)},
		// With room on neither side it stays on its own and is moved into the window.
		{"Below with no room", Below, image.Rect(400, 60, 460, 760), 0, image.Pt(400, 692)},
		{"RightOf with no room", RightOf, image.Rect(100, 300, 900, 330), 0, image.Pt(792, 300)},
		{"at the left edge", BelowRight, image.Rect(20, 300, 80, 330), 0, image.Pt(8, 330)},
	} {
		if got := place(tc.place, tc.anchor, size, window, 8, tc.gap); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A popup that doesn't divide the window's room evenly has the odd pixel before it, as tradingview.com's
// change-interval box has: 273 × 193 in a window of 1280 × 800 is at 504, 304.
func TestCenteredRoundsUp(t *testing.T) {
	if got, want := place(Centered, image.Rectangle{}, image.Pt(273, 193), image.Pt(1280, 800), 8, 0), image.Pt(504, 304); got != want {
		t.Errorf("the box is at %v, want %v", got, want)
	}
	if got, want := place(Centered, image.Rectangle{}, image.Pt(840, 680), image.Pt(1280, 800), 8, 0), image.Pt(220, 60); got != want {
		t.Errorf("symbol search is at %v, want %v", got, want)
	}
}

// A flush popup keeps no margin to the window's edges: it hangs where its anchor says, also at the
// window's top, and one that is too high gets the window's whole height.
func TestFlushPopupsReachTheWindowsEdges(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		window := image.Pt(400, 300)
		var h Host
		w := kittest.New(t, window, scale, func(gtx layout.Context) { h.Layout(gtx, NewTheme(theme.Dark, shaper)) })
		open := func(p *Popup) image.Rectangle {
			h.CloseAll()
			h.Open(p)
			w.Frame()
			return p.Rect()
		}
		// To the right of a button in the window's top left corner, from the window's top.
		small := &box{size: image.Pt(120, 90)}
		anchor := image.Rect(0, 0, 52, 38)
		if got, want := open(&Popup{At: anchor, Place: RightOf, Flush: true, Content: small.layout}), image.Rect(52, 0, 172, 90); got != want {
			t.Errorf("%gx, flush at the top: %v, want %v", scale, got, want)
		}
		if got := open(&Popup{At: anchor, Place: RightOf, Content: small.layout}); got.Min.Y == 0 {
			t.Errorf("%gx, a popup that isn't flush is at the window's top: %v", scale, got)
		}
		// Too high for the window: all of the window's height, over its anchor.
		big := &box{size: image.Pt(120, 1000)}
		got := open(&Popup{At: image.Rect(100, 0, 140, 38), Flush: true, Content: big.layout})
		if want := image.Rect(100, 0, 220, 300); got != want || big.got.Max != window {
			t.Errorf("%gx, a high flush popup: %v, want %v; it got %v", scale, got, want, big.got.Max)
		}
	}
}

// Covers knows where the open popups were drawn in the last frame: not before one was drawn, nor after it
// has closed.
func TestCovers(t *testing.T) {
	var h Host
	w := hostWindow(t, 1, &h, nil)
	card := &Popup{Place: Centered, Stay: true, Content: (&box{size: image.Pt(100, 60)}).layout}
	menu := &Popup{At: image.Rect(20, 20, 40, 30), Content: (&box{size: image.Pt(50, 40)}).layout}
	inCard, inMenu, beside := image.Pt(200, 150), image.Pt(30, 50), image.Pt(350, 250)
	want := func(when string, overCard, overMenu bool) {
		t.Helper()
		if h.Covers(inCard) != overCard || h.Covers(inMenu) != overMenu || h.Covers(beside) {
			t.Errorf("%s: the card's point is covered: %v, the menu's: %v, the one beside them: %v; want %v, %v, false",
				when, h.Covers(inCard), h.Covers(inMenu), h.Covers(beside), overCard, overMenu)
		}
	}
	want("with nothing open", false, false)
	h.Open(card)
	want("before the card is drawn", false, false)
	w.Frame()
	want("with the card", true, false)
	h.Open(menu)
	w.Frame()
	want("with both", true, true)
	h.Close(card) // and the menu above it
	want("after both closed", false, false)
	h.Open(card)
	want("opened again, before it is drawn", false, false)
}

func TestHostAsksForNoFramesWhenNothingChanges(t *testing.T) {
	var h Host
	p := &Popup{Place: Centered, Content: (&box{size: image.Pt(100, 100)}).layout}
	w := hostWindow(t, 1, &h, nil)
	frames := w.Frames()
	for range 3 {
		w.Frame()
	}
	if _, ok := w.Wakeup(); ok || w.Frames() != frames+3 {
		t.Errorf("without a popup: %d frames for 3, another one asked for: %v", w.Frames()-frames, ok)
	}

	// Opening asks for one frame after the one that shows the popup, and closing too.
	h.Open(p)
	frames = w.Frames()
	w.Frame()
	if _, ok := w.Wakeup(); ok || w.Frames() != frames+2 {
		t.Errorf("after Open: %d frames, another one asked for: %v", w.Frames()-frames, ok)
	}
	frames = w.Frames()
	for range 3 {
		w.Frame()
	}
	if _, ok := w.Wakeup(); ok || w.Frames() != frames+3 {
		t.Errorf("with a popup open: %d frames for 3, another one asked for: %v", w.Frames()-frames, ok)
	}
	// The pointer moving over the popup and beside it draws nothing.
	w.Move(200, 150)
	w.Move(210, 160)
	w.Move(20, 20)
	if w.Frames() != frames+3 {
		t.Errorf("%d frames for moves of the pointer", w.Frames()-frames-3)
	}
	frames = w.Frames()
	w.Press(key.NameEscape, 0)
	if _, ok := w.Wakeup(); ok || w.Frames() != frames+2 {
		t.Errorf("after Esc: %d frames, another one asked for: %v", w.Frames()-frames, ok)
	}
}

// A content may open its popup in every frame in which it should be open.
func TestOpeningAgainAsksForNoFrame(t *testing.T) {
	var h Host
	p := &Popup{At: image.Rect(100, 100, 150, 120), Content: (&box{size: image.Pt(80, 60)}).layout}
	below := &Popup{Place: Centered, Content: (&box{size: image.Pt(30, 30)}).layout}
	h.Open(below)
	w := hostWindow(t, 1, &h, func(layout.Context) { h.Open(p) })
	frames := w.Frames()
	w.Frame()
	w.Frame()
	if _, ok := w.Wakeup(); ok || w.Frames() != frames+2 {
		t.Errorf("%d frames for 2, another one asked for: %v", w.Frames()-frames, ok)
	}
	w.Click(20, 20)
	if !h.IsOpen(p) {
		t.Error("a popup that is opened in every frame was closed for good")
	}
}

// A popup that its content closes isn't drawn in that frame. One that Esc closes is gone in the next, which
// follows at once.
func TestClosedPopupIsGone(t *testing.T) {
	var h Host
	th := NewTheme(theme.Dark, shaper)
	closeIt := false
	var p *Popup
	p = &Popup{Place: Centered, Content: func(gtx layout.Context) layout.Dimensions {
		d := th.Label(gtx, "In the popup", Body, th.Text)
		if closeIt {
			h.Close(p)
			d.Size.X++ // if it were drawn, it would be this wide
		}
		return d
	}}
	w := hostWindow(t, 1, &h, nil)
	h.Open(p)
	w.Frame()
	if _, ok := w.Find("In the popup"); !ok {
		t.Fatal("an open popup isn't drawn")
	}
	w.Press(key.NameEscape, 0)
	if _, ok := w.Find("In the popup"); ok {
		t.Error("the popup is still drawn after Esc")
	}
	h.Open(p)
	w.Frame()
	closeIt = true
	frames, was := w.Frames(), p.Rect()
	w.Frame()
	if _, ok := w.Find("In the popup"); ok || w.Frames() != frames+2 || p.Rect() != was {
		t.Errorf("after its content closed it the popup is drawn: %v, after %d frames, at %v and before at %v", ok, w.Frames()-frames, p.Rect(), was)
	}
}

// A popup whose content closes one below it doesn't keep the one above it from being drawn.
func TestClosingALowerPopupSkipsNone(t *testing.T) {
	var h Host
	th := NewTheme(theme.Dark, shaper)
	label := func(s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, s, Body, th.Text) }
	}
	closeIt := false
	first := &Popup{Place: Centered, Content: label("first")}
	second := &Popup{At: image.Rect(10, 10, 20, 20), Content: func(gtx layout.Context) layout.Dimensions {
		if closeIt {
			closeIt = false
			h.closeOne(first)
		}
		return label("second")(gtx)
	}}
	third := &Popup{At: image.Rect(200, 10, 220, 20), Content: label("third")}
	w := hostWindow(t, 1, &h, nil)
	h.Open(first)
	h.Open(second)
	h.Open(third)
	w.Frame()
	closeIt = true
	w.Frame()
	for _, s := range []string{"second", "third"} {
		if _, ok := w.Find(s); !ok {
			t.Errorf("after the first popup was closed, %q isn't drawn", s)
		}
	}
}

func TestHostLayoutDoesNotAllocate(t *testing.T) {
	var h Host
	th := NewTheme(theme.Dark, shaper)
	h.Open(&Popup{Place: Centered, Modal: true, Content: (&box{size: image.Pt(300, 200)}).layout})
	h.Open(&Popup{At: image.Rect(100, 100, 150, 120), Content: (&box{size: image.Pt(80, 60)}).layout})
	gtx := testContext(image.Pt(800, 600), 2)
	var r input.Router
	gtx.Source = r.Source()
	draw := func() {
		gtx.Ops.Reset()
		h.Layout(gtx, th)
	}
	for range 3 {
		draw()
		r.Frame(gtx.Ops)
	}
	if n := testing.AllocsPerRun(50, draw); n != 0 {
		t.Errorf("%v allocations for a frame of popups without events", n)
	}
}

// A popup hangs from a button wherever the button is in that frame: without the pointer ever having been
// there, inside other layouts, in another popup, and after the window has changed.
func TestPopupHangsFromAButton(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		var h Host
		th := NewTheme(theme.Dark, shaper)
		th.Host = &h
		left, right, inMenu := &Button{Label: "Left"}, &Button{Kind: Bar, Label: "Right"}, &Button{Label: "More"}
		shown := true
		px := func(dp int) int { return int(float32(dp) * scale) }
		w := kittest.New(t, image.Pt(400, 300), scale, func(gtx layout.Context) {
			layout.Inset{Top: 10, Left: 20, Right: 30}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return left.Layout(gtx, th) }),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !shown {
							return layout.Dimensions{}
						}
						return right.Layout(gtx, th)
					}),
				)
			})
			h.Layout(gtx, th)
		})
		leftAt := image.Pt(px(20), px(10))
		rightAt := func(window int) image.Point { return image.Pt(window-px(30)-right.size.X, px(10)) }

		// A button that the pointer never came to.
		menu := &Popup{From: left, Content: func(gtx layout.Context) layout.Dimensions {
			defer op.Offset(image.Pt(7, 9)).Push(gtx.Ops).Pop()
			inMenu.Layout(gtx, th)
			return layout.Dimensions{Size: image.Pt(120, 80)}
		}}
		h.Open(menu)
		frames := w.Frames()
		w.Frame()
		if got, want := menu.Rect().Min, leftAt.Add(image.Pt(0, left.size.Y)); got != want {
			t.Errorf("%gx: the menu of a button that the pointer never came to is at %v, want %v", scale, got, want)
		}
		if w.Frames() != frames+2 { // the one that shows it and the one that opening asks for
			t.Errorf("%gx: %d frames to open a menu at a button", scale, w.Frames()-frames)
		}
		// A press on the button isn't outside its menu.
		w.Click(float32(leftAt.X)+3, float32(leftAt.Y)+3)
		if !h.IsOpen(menu) {
			t.Errorf("%gx: a press on the button closed its menu", scale)
		}

		// A button in a popup, with BelowRight from a button at the right.
		sub := &Popup{From: inMenu, Place: RightOf, Content: (&box{size: image.Pt(50, 30)}).layout}
		other := &Popup{From: right, Place: BelowRight, Content: (&box{size: image.Pt(70, 30)}).layout}
		h.Open(sub)
		h.Open(other)
		w.Frame()
		if got, want := sub.Rect().Min, menu.Rect().Min.Add(image.Pt(7+inMenu.size.X, 9)); got != want {
			t.Errorf("%gx: the popup of a button in a popup is at %v, want %v", scale, got, want)
		}
		if got, want := other.Rect().Max, rightAt(400).Add(image.Pt(right.size.X, 0)); got.X != want.X || got.Y != want.Y+right.size.Y+30 {
			t.Errorf("%gx: the popup of the button at the right ends at %v, the button's top right is %v", scale, got, want)
		}

		// The window gets narrower: the popup is at the button in the same frame.
		frames = w.Frames()
		w.Resize(image.Pt(330, 300))
		if got, want := other.Rect().Max.X, rightAt(330).X+right.size.X; got != want || w.Frames() != frames+1 {
			t.Errorf("%gx: in a narrower window the popup ends at %d, want %d, after %d frames", scale, got, want, w.Frames()-frames)
		}
		// The button is gone: the popup stays where it was.
		was := other.Rect()
		shown = false
		w.Frame()
		if other.Rect() != was {
			t.Errorf("%gx: without its button the popup moved from %v to %v", scale, was, other.Rect())
		}
		if _, ok := w.Wakeup(); ok {
			t.Errorf("%gx: a frame is asked for with popups at rest", scale)
		}
	}
}

// probe is a handler at its origin, for the host to find.
type probe struct {
	tag  bool
	size image.Point
}

func (p *probe) anchor() (event.Tag, image.Point) { return &p.tag, p.size }

func (p *probe) layout(gtx layout.Context) layout.Dimensions {
	defer clip.Rect{Max: p.size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.tag)
	return layout.Dimensions{Size: p.size}
}

// The host finds a handler through a router of its own that gets the frame's operations and gives the
// handler the focus. This fails if another Gio no longer says where the focused handler is.
func TestLocateFindsAHandlerInTheFrame(t *testing.T) {
	var h Host
	gtx := testContext(image.Pt(800, 600), 1)
	plain, nested, inMacro, deferred, missing, unused := &probe{size: image.Pt(10, 20)}, &probe{size: image.Pt(30, 40)},
		&probe{size: image.Pt(5, 6)}, &probe{size: image.Pt(7, 8)}, &probe{}, &probe{size: image.Pt(1, 1)}

	plain.layout(gtx)
	a := op.Offset(image.Pt(100, 50)).Push(gtx.Ops)
	cut := clip.Rect{Max: image.Pt(300, 300)}.Push(gtx.Ops)
	b := op.Offset(image.Pt(11, 22)).Push(gtx.Ops)
	nested.layout(gtx)
	b.Pop()
	cut.Pop()
	a.Pop()

	m := op.Record(gtx.Ops)
	inMacro.layout(gtx)
	call := m.Stop()
	c := op.Offset(image.Pt(400, 300)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	c.Pop()

	m = op.Record(gtx.Ops)
	deferred.layout(gtx)
	call = m.Stop()
	d := op.Offset(image.Pt(60, 500)).Push(gtx.Ops)
	op.Defer(gtx.Ops, call)
	d.Pop()

	m = op.Record(gtx.Ops) // recorded and never added
	unused.layout(gtx)
	m.Stop()

	for _, tc := range []struct {
		name  string
		p     *probe
		want  image.Rectangle
		found bool
	}{
		{"at the origin", plain, image.Rect(0, 0, 10, 20), true},
		{"under two offsets and a clip", nested, image.Rect(111, 72, 141, 112), true},
		{"in a macro", inMacro, image.Rect(400, 300, 405, 306), true},
		{"deferred", deferred, image.Rect(60, 500, 67, 508), true},
		{"not laid out", missing, image.Rectangle{}, false},
		{"in a macro that isn't added", unused, image.Rectangle{}, false},
		{"again, after others", nested, image.Rect(111, 72, 141, 112), true},
	} {
		if got, found := h.locate(gtx, tc.p); got != tc.want || found != tc.found {
			t.Errorf("%s: %v, found %v; want %v, %v", tc.name, got, found, tc.want, tc.found)
		}
	}
	// In the next frame a handler that is gone isn't found where it was.
	gtx.Ops.Reset()
	plain.layout(gtx)
	if _, found := h.locate(gtx, nested); found {
		t.Error("a handler of the frame before is found")
	}
	if got, found := h.locate(gtx, plain); !found || got != image.Rect(0, 0, 10, 20) {
		t.Errorf("in the next frame: %v, found %v", got, found)
	}
}

// A text field under a popup stops typing when the popup opens. A field in the popup that asks for the
// focus gets it.
func TestAPopupTakesTheFocus(t *testing.T) {
	var h Host
	var fs FocusSet
	th := NewTheme(theme.Dark, shaper)
	below, inside := &TextField{Width: 100}, &TextField{Width: 100}
	ask := false
	w := hostWindow(t, 1, &h, func(gtx layout.Context) { below.Layout(gtx, th, &fs) })
	menu := &Popup{At: image.Rect(200, 100, 260, 120), Content: (&box{size: image.Pt(80, 60)}).layout}
	dialog := &Popup{Place: Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
		if ask {
			ask = false
			inside.Focus(gtx)
		}
		return inside.Layout(gtx, th, &fs)
	}}
	w.Click(10, 10)
	w.Type("BTC")
	if below.Text() != "BTC" {
		t.Fatalf("the field has %q", below.Text())
	}
	h.Open(menu)
	w.Frame()
	w.Type("leak")
	if below.Text() != "BTC" {
		t.Errorf("with a menu open the field under it has %q", below.Text())
	}
	// The menu keeps the focus it took: the frames after its first don't take it again from a field.
	w.Click(10, 10) // closes the menu, and the field has the press
	w.Type("USDT")
	was := below.Text()
	if !strings.Contains(was, "USDT") || h.Any() {
		t.Errorf("after the menu closed at a press on the field, it has %q", was)
	}

	ask = true
	h.Open(dialog)
	w.Frame()
	w.Type("eth")
	if inside.Text() != "eth" || below.Text() != was {
		t.Errorf("a field that asks for the focus in its popup's first frame has %q, the one below %q", inside.Text(), below.Text())
	}
}

// The popups under a modal one are laid out without events.
func TestPopupsUnderAModalGetNoEvents(t *testing.T) {
	var h Host
	enabled := map[string]bool{}
	mk := func(name string, modal bool) *Popup {
		return &Popup{Place: Centered, Modal: modal, Content: func(gtx layout.Context) layout.Dimensions {
			enabled[name] = gtx.Enabled()
			return layout.Dimensions{Size: image.Pt(50, 50)}
		}}
	}
	w := hostWindow(t, 1, &h, nil)
	h.Open(mk("menu", false))
	h.Open(mk("dialog", true))
	h.Open(mk("confirm", true))
	h.Open(mk("select", false))
	w.Frame()
	if want := map[string]bool{"menu": false, "dialog": false, "confirm": true, "select": true}; !maps.Equal(enabled, want) {
		t.Errorf("laid out with events: %v, want %v", enabled, want)
	}
}

// One popup for two buttons: a click on the second while it hangs from the first moves it there, also when
// the press and the release come before a frame.
func TestSharedPopupMovesToTheOtherButton(t *testing.T) {
	var h Host
	menu := &Popup{Content: (&box{size: image.Pt(80, 40)}).layout}
	a, b := &Button{Label: "One"}, &Button{Label: "Two"}
	w := row(t, 1, &h, func(gtx layout.Context, btn *Button) {
		for btn.Clicked(gtx) {
			if h.IsOpen(menu) && menu.From == btn {
				h.Close(menu)
				continue
			}
			menu.From = btn
			h.Open(menu)
		}
	}, a, b)
	bx := float32(20 + a.size.X + 10 + 5)
	w.Click(30, 20)
	if !h.IsOpen(menu) || menu.Rect().Min != image.Pt(20, 10+34) {
		t.Fatalf("after a click on the first button the menu is open %v at %v", h.IsOpen(menu), menu.Rect())
	}
	w.Move(bx, 20)
	w.Send(mouseDown(bx, 20), mouseUp(bx, 20))
	if !h.IsOpen(menu) || menu.Rect().Min != image.Pt(int(bx)-5, 10+34) {
		t.Errorf("after a click on the second button the menu is open %v at %v", h.IsOpen(menu), menu.Rect())
	}
	w.Send(mouseDown(bx, 20), mouseUp(bx, 20))
	if h.IsOpen(menu) {
		t.Error("a click on the button the menu hangs from left it open")
	}
}

// A popup that is opened again somewhere else keeps the focus where it is.
func TestMovingAPopupKeepsItsFocus(t *testing.T) {
	var h Host
	var fs FocusSet
	th := NewTheme(theme.Dark, shaper)
	f := &TextField{Width: 100}
	p := &Popup{At: image.Rect(50, 50, 60, 60), Content: func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th, &fs) }}
	w := hostWindow(t, 1, &h, nil)
	h.Open(p)
	w.Frame()
	w.Click(float32(p.Rect().Min.X+10), float32(p.Rect().Min.Y+10))
	w.Type("ab")
	p.At = image.Rect(150, 100, 160, 110)
	h.Open(p)
	w.Frame()
	if p.Rect().Min != image.Pt(150, 110) {
		t.Fatalf("the popup is at %v", p.Rect())
	}
	w.Type("cd")
	if f.Text() != "abcd" {
		t.Errorf("after the popup moved its field has %q, want \"abcd\"", f.Text())
	}
}

// Tab goes through what is in a modal popup and nothing else.
func TestTabStaysInAModalPopup(t *testing.T) {
	var h Host
	th := NewTheme(theme.Dark, shaper)
	under := &Button{Label: "Under"}
	a, b := &Button{Label: "Cancel"}, &Button{Kind: Primary, Label: "Ok"}
	dialog := &Popup{Place: Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
		d := a.Layout(gtx, th)
		defer op.Offset(image.Pt(d.Size.X+8, 0)).Push(gtx.Ops).Pop()
		return layout.Dimensions{Size: image.Pt(d.Size.X+8+b.Layout(gtx, th).Size.X, d.Size.Y)}
	}}
	w := hostWindow(t, 1, &h, func(gtx layout.Context) {
		if h.Modal() {
			gtx = gtx.Disabled()
		}
		under.Layout(gtx, th)
	})
	w.Press(key.NameTab, 0)
	if !under.focused {
		t.Fatal("Tab doesn't reach the window's button")
	}
	h.Open(dialog)
	w.Frame()
	var got []string
	for range 5 {
		w.Press(key.NameTab, 0)
		switch {
		case a.focused && !b.focused && !under.focused:
			got = append(got, "a")
		case b.focused && !a.focused && !under.focused:
			got = append(got, "b")
		default:
			got = append(got, "?")
		}
	}
	if want := "a b a b a"; strings.Join(got, " ") != want {
		t.Errorf("Tab in a dialog goes to %v, want %s", got, want)
	}
	w.Press(key.NameTab, key.ModShift)
	if !b.focused {
		t.Error("Shift+Tab from the first button doesn't go to the last")
	}
}

// A popup that was opened from a button with the keyboard gives the focus back to it when it closes.
func TestFocusReturnsToTheButton(t *testing.T) {
	var h Host
	menu := &Popup{Content: (&box{size: image.Pt(80, 40)}).layout}
	a, b := &Button{Label: "Menu"}, &Button{Label: "Other"}
	w := row(t, 1, &h, func(gtx layout.Context, btn *Button) {
		for btn == a && btn.Clicked(gtx) {
			if h.IsOpen(menu) {
				h.Close(menu)
				continue
			}
			menu.From = a
			h.Open(menu)
		}
	}, a, b)
	w.Press(key.NameTab, 0)
	w.Press(key.NameReturn, 0)
	if !h.IsOpen(menu) || a.focused {
		t.Fatalf("after Enter on the button: the menu is open %v, the button has the focus %v", h.IsOpen(menu), a.focused)
	}
	w.Press(key.NameEscape, 0)
	if h.IsOpen(menu) || !a.focused {
		t.Errorf("after Esc: the menu is open %v, the button has the focus %v", h.IsOpen(menu), a.focused)
	}
	asleep(t, w, "after the focus is back")

	// Closed by a press somewhere else: the press says where the focus is.
	w.Press(key.NameReturn, 0)
	w.Click(300, 80)
	if h.IsOpen(menu) || a.focused {
		t.Errorf("after a press beside the menu: it is open %v, the button has the focus %v", h.IsOpen(menu), a.focused)
	}
	// Opened with the pointer: the button didn't have the focus and doesn't get it.
	w.Click(30, 20)
	w.Press(key.NameEscape, 0)
	if h.IsOpen(menu) || a.focused {
		t.Errorf("after a click and Esc: the menu is open %v, the button has the focus %v", h.IsOpen(menu), a.focused)
	}

	// A dialog over the window's content, which has no events while it is open.
	th := NewTheme(theme.Dark, shaper)
	under := &Button{Label: "Settings"}
	dialog := &Popup{Place: Centered, Modal: true, From: under, Content: (&box{size: image.Pt(80, 40)}).layout}
	w = hostWindow(t, 1, &h, func(gtx layout.Context) {
		if under.Clicked(gtx) {
			h.Open(dialog)
		}
		if h.Modal() {
			gtx = gtx.Disabled()
		}
		under.Layout(gtx, th)
	})
	w.Press(key.NameTab, 0)
	w.Press(key.NameSpace, 0)
	if !h.IsOpen(dialog) || under.focused {
		t.Fatalf("after Space on the button: the dialog is open %v, the button has the focus %v", h.IsOpen(dialog), under.focused)
	}
	w.Press(key.NameEscape, 0)
	if h.IsOpen(dialog) || !under.focused {
		t.Errorf("after Esc: the dialog is open %v, the button has the focus %v", h.IsOpen(dialog), under.focused)
	}
	w.Press(key.NameSpace, 0)
	if !h.IsOpen(dialog) {
		t.Error("Space after the dialog closed doesn't open it again: the button doesn't have the focus")
	}
}

// The focus that is due to go back to a button goes to a popup's keeping only if that popup is opened in
// the frame in which the caller hears that the other one closed. One that is opened later leaves the
// button its focus, and gives nothing back when it closes.
func TestOnlyAPopupOpenedAtOnceTakesTheFocusBack(t *testing.T) {
	var h Host
	menu := &Popup{Content: (&box{size: image.Pt(80, 40)}).layout}
	later := &Popup{Place: Centered, Modal: true, Content: (&box{size: image.Pt(80, 40)}).layout}
	a, b := &Button{Label: "Menu"}, &Button{Label: "Other"}
	openLater, openIn := false, 0
	w := row(t, 1, &h, func(gtx layout.Context, btn *Button) {
		if btn == a && openIn > 0 {
			if openIn--; openIn == 0 {
				h.Open(later)
			}
		}
		for btn == a && btn.Clicked(gtx) {
			menu.From = a
			h.Open(menu)
		}
		if btn == a && openLater {
			openLater = false
			h.Open(later)
		}
	}, a, b)
	w.Press(key.NameTab, 0)
	w.Press(key.NameReturn, 0)
	if !h.IsOpen(menu) {
		t.Fatal("Enter on the button doesn't open the menu")
	}
	// Closed and another one opened in the same frame: that one keeps the focus for the button.
	h.Close(menu)
	h.Open(later)
	w.Frame()
	if a.focused || later.back == nil {
		t.Errorf("a popup opened as the menu closed: the button has the focus %v, the popup keeps it %v", a.focused, later.back != nil)
	}
	w.Press(key.NameEscape, 0)
	if !a.focused {
		t.Error("after that popup closed the button hasn't the focus")
	}
	// Closed, and another one opened two frames later: the button has its focus by then.
	w.Press(key.NameReturn, 0)
	h.Close(menu)
	w.Frame()
	if !a.focused {
		t.Fatal("after the menu closed the button hasn't the focus")
	}
	openLater = true
	w.Frame()
	if !h.IsOpen(later) || later.back != nil {
		t.Errorf("a popup opened later: open %v, it keeps a focus to give back %v", h.IsOpen(later), later.back != nil)
	}
	h.Close(later)
	w.Frame()
	// Closed, and another one opened in the next frame, before the button has the focus again: the button
	// doesn't get it, now or when that one closes, and takes it from nothing in the popup.
	for range 2 {
		if !a.focused {
			w.Press(key.NameTab, 0)
		}
	}
	w.Press(key.NameReturn, 0)
	if !h.IsOpen(menu) || menu.back == nil {
		t.Fatalf("the menu is open %v, to give the focus back %v", h.IsOpen(menu), menu.back != nil)
	}
	openIn = 2
	h.Close(menu)
	w.Frame()
	if !h.IsOpen(later) || later.back != nil || a.focused {
		t.Errorf("a popup opened a frame later: open %v, it keeps a focus %v, the button has the focus %v", h.IsOpen(later), later.back != nil, a.focused)
	}
}

// A modal popup without a scrim is as modal as one with it: a press beside it closes it and reaches
// nothing under it, and the window's content gets no events.
func TestModalPopupWithoutAScrimBlocksTheWindow(t *testing.T) {
	var h Host
	var u under
	w := hostWindow(t, 1, &h, u.layout)
	closed := 0
	p := &Popup{Place: Centered, Modal: true, NoScrim: true, Content: (&box{size: image.Pt(100, 80)}).layout, OnClose: func() { closed++ }}
	h.Open(p)
	w.Frame()
	if !h.Modal() {
		t.Fatal("the host has no modal popup")
	}
	u.Label = "Under"
	w.Frame()
	w.Click(30, 20) // on the button of the window's content
	if closed != 1 || h.IsOpen(p) {
		t.Errorf("a press beside it: closed %d times, open %v", closed, h.IsOpen(p))
	}
	if u.clicks != 0 {
		t.Errorf("the click reached the button under it %d times", u.clicks)
	}
}
