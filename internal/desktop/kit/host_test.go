package kit

import (
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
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
	return kittest.New(t, image.Pt(400, 300), scale, func(gtx layout.Context) {
		gtx = h.Attach(gtx)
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
	p := &Popup{Anchor: image.Rect(10, 0, 20, 8), Content: func(gtx layout.Context) layout.Dimensions {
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
	// A button in a popup knows where it is in the window.
	if got, want := inside.Rect().Min, image.Pt(50, 10); got != want {
		t.Errorf("the popup's button is at %v, want %v", got, want)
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
			Anchor: image.Rect(200, 100, 260, 120), Modal: modal,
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

// A press closes one popup: the top one, also when it is inside one below that.
func TestPressOutsideClosesOnePopup(t *testing.T) {
	var h Host
	var closed []string
	dialog := &Popup{Place: Centered, Modal: true, Content: (&box{size: image.Pt(300, 200)}).layout, OnClose: func() { closed = append(closed, "dialog") }}
	menu := &Popup{Anchor: image.Rect(100, 100, 150, 120), Content: (&box{size: image.Pt(80, 60)}).layout, OnClose: func() { closed = append(closed, "menu") }}
	other := 0
	w := hostWindow(t, 1, &h, nil)
	h.Open(dialog)
	h.Open(menu)
	w.Frame()
	w.Click(300, 200) // in the dialog
	if !slices.Equal(closed, []string{"menu"}) {
		t.Fatalf("a press in the dialog beside its menu closed %v", closed)
	}
	h.Open(menu)
	w.Frame()
	w.Click(10, 10) // outside both
	if !slices.Equal(closed, []string{"menu", "menu"}) || !h.IsOpen(dialog) {
		t.Fatalf("a press outside both closed %v", closed)
	}
	// Any button of the mouse closes it. A popup that opens at a press isn't closed by that press.
	menu.OnClose = func() {
		closed = append(closed, "menu")
		h.Open(&Popup{Content: (&box{size: image.Pt(10, 10)}).layout, OnClose: func() { other++ }})
	}
	h.Open(menu)
	w.Frame()
	right := pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: f32.Pt(10, 10)}
	w.Send(right)
	if len(closed) != 3 || other != 0 || !h.Any() {
		t.Errorf("a press of the other button closed %v, and the popup that opened then %d times", closed, other)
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
				menu.Anchor = image.Rectangle{Min: at, Max: at}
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
	h.Close(b)
	h.Close(b)
	if !slices.Equal(closed, []string{"a", "b"}) || h.Modal() || !h.Any() {
		t.Errorf("after Close: closed %v, modal %v", closed, h.Modal())
	}
	h.Open(a)
	h.Open(b)
	h.CloseAll()
	if !slices.Equal(closed, []string{"a", "b", "b", "a", "c"}) || h.Any() {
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
		w := kittest.New(t, window, scale, func(gtx layout.Context) { h.Layout(h.Attach(gtx), NewTheme(theme.Dark, shaper)) })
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
		if got, want := open(&Popup{Anchor: anchor, Content: content.layout}), image.Rect(100, 180, 220, 270); got != want {
			t.Errorf("%gx, below an anchor at the bottom: %v, want %v", scale, got, want)
		}
		// At the right edge it is moved to the left.
		anchor = image.Rect(340, 10, 396, 40)
		got := open(&Popup{Anchor: anchor, Content: content.layout})
		if got.Max.X > 400-margin || got.Min.Y != 40 || got.Size() != content.size {
			t.Errorf("%gx, below an anchor at the right: %v", scale, got)
		}
		if want := image.Rect(400-margin-120, 40, 400-margin, 130); got != want {
			t.Errorf("%gx, below an anchor at the right: %v, want %v", scale, got, want)
		}
		// One that is wider and higher than the window gets the window less the margin.
		big := &box{size: image.Pt(1000, 1000)}
		got = open(&Popup{Anchor: anchor, Content: big.layout})
		if want := (layout.Constraints{Max: window.Sub(image.Pt(2*margin, 2*margin))}); big.got != want || got != inside {
			t.Errorf("%gx, too large a popup: constraints %v, want %v; at %v, want %v", scale, big.got, want, got, inside)
		}
		if scale == 1 && big.got.Max.X != 384 {
			t.Errorf("the most a popup gets of 400 px is %d", big.got.Max.X)
		}
		// Wherever the anchor is, and whichever way the popup opens, all of it is in the window.
		for _, place := range []Placement{Below, BelowRight, RightOf, Above, Centered, TopCentered} {
			for _, anchor := range []image.Rectangle{
				image.Rect(0, 0, 30, 20), image.Rect(370, 0, 400, 20), image.Rect(0, 280, 30, 300), image.Rect(370, 280, 400, 300),
				image.Rect(180, 140, 220, 160), image.Rect(-50, -50, -10, -10), image.Rect(500, 400, 520, 420),
			} {
				if got := open(&Popup{Anchor: anchor, Place: place, Content: content.layout}); !got.In(inside) || got.Size() != content.size {
					t.Errorf("%gx, placement %d at %v: %v isn't inside %v", scale, place, anchor, got, inside)
				}
			}
		}
		// The window gets smaller: the popup comes along.
		p := &Popup{Anchor: image.Rect(300, 200, 340, 220), Content: content.layout}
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
		{"TopCentered", TopCentered, anchor, 0, image.Pt(400, 72)},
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
	p := &Popup{Anchor: image.Rect(100, 100, 150, 120), Content: (&box{size: image.Pt(80, 60)}).layout}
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
	if !h.IsOpen(p) || !h.IsOpen(below) {
		t.Error("a popup that is opened in every frame was closed for good, or the one below it was closed")
	}
}

// A popup that was closed in a frame isn't drawn in it any more, and one that was opened is.
func TestClosedPopupIsGoneAtOnce(t *testing.T) {
	var h Host
	laid := 0
	th := NewTheme(theme.Dark, shaper)
	p := &Popup{Place: Centered, Content: func(gtx layout.Context) layout.Dimensions {
		laid++
		return th.Label(gtx, "In the popup", Body, th.Text)
	}}
	w := hostWindow(t, 1, &h, nil)
	h.Open(p)
	w.Frame()
	if _, ok := w.Find("In the popup"); !ok || laid == 0 {
		t.Fatal("an open popup isn't drawn")
	}
	w.Send(key.Event{Name: key.NameEscape, State: key.Press})
	if _, ok := w.Find("In the popup"); ok {
		t.Error("the popup is still drawn after Esc")
	}
}

func TestHostLayoutDoesNotAllocate(t *testing.T) {
	var h Host
	th := NewTheme(theme.Dark, shaper)
	h.Open(&Popup{Place: TopCentered, Modal: true, Content: (&box{size: image.Pt(300, 200)}).layout})
	h.Open(&Popup{Anchor: image.Rect(100, 100, 150, 120), Content: (&box{size: image.Pt(80, 60)}).layout})
	gtx := h.Attach(testContext(image.Pt(800, 600), 2))
	draw := func() {
		gtx.Ops.Reset()
		h.Layout(gtx, th)
	}
	draw()
	if n := testing.AllocsPerRun(50, draw); n != 0 {
		t.Errorf("%v allocations for a frame of popups without events", n)
	}
}
