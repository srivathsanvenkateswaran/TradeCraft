package kit

import (
	"image"
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// A floating dialog is tradingview.com's chart Settings: the window under it isn't dimmed and stays in
// use, a press beside the card leaves it open, and Esc and the close button close it.
func TestFloatingDialog(t *testing.T) {
	under := &Button{Label: "Under"}
	clicks := 0
	w, h, th := dialogWindow(t, image.Pt(800, 600), 1, func(gtx layout.Context, th *Theme) {
		for under.Clicked(gtx) {
			clicks++
		}
		defer op.Offset(image.Pt(10, 10)).Push(gtx.Ops).Pop()
		under.Layout(gtx, th)
	})
	closes := 0
	d := &Dialog{Title: "Settings", Floating: true, Body: rows(th, 2, 20), OnClose: func() { closes++ }}
	d.Open(h, nil)
	w.Frame()
	w.Frame()
	if !d.IsOpen(h) || h.Modal() {
		t.Fatalf("open %v, the host modal %v; want an open dialog that isn't modal", d.IsOpen(h), h.Modal())
	}
	card := d.Rect()
	// A press beside the card reaches what is there and leaves the dialog open.
	w.Click(30, 25)
	if clicks != 1 || !d.IsOpen(h) {
		t.Errorf("after a press on the button under the dialog: %d clicks, open %v", clicks, d.IsOpen(h))
	}
	w.Click(float32(card.Max.X+40), float32(card.Max.Y+40))
	if !d.IsOpen(h) || closes != 0 {
		t.Errorf("a press beside the card closed the dialog")
	}
	// A press on the card reaches nothing under it.
	big := &Button{Label: "Behind"}
	behind := 0
	w2, h2, th2 := dialogWindow(t, image.Pt(800, 600), 1, func(gtx layout.Context, th *Theme) {
		for big.Clicked(gtx) {
			behind++
		}
		gtx.Constraints = layout.Exact(image.Pt(800, 600))
		big.Layout(gtx, th)
	})
	d2 := &Dialog{Title: "Settings", Floating: true, Body: rows(th2, 2, 20)}
	d2.Open(h2, nil)
	w2.Frame()
	w2.Frame()
	c := d2.Rect()
	w2.Click(float32(c.Min.X+c.Dx()/2), float32(c.Max.Y-5))
	if behind != 0 {
		t.Error("a press on the card reached the button behind it")
	}
	w2.Click(5, 5)
	if behind != 1 || !d2.IsOpen(h2) {
		t.Errorf("a press beside the card: %d clicks behind, open %v", behind, d2.IsOpen(h2))
	}

	// Esc closes it, and so does its close button.
	w.Press(key.NameEscape, 0)
	if d.IsOpen(h) || closes != 1 {
		t.Errorf("after Esc: open %v, %d closes", d.IsOpen(h), closes)
	}
	d.Open(h, nil)
	w.Frame()
	w.Frame()
	r, ok := w.FindButton("Close")
	if !ok {
		t.Fatal("the dialog has no close button")
	}
	w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	if d.IsOpen(h) || closes != 2 {
		t.Errorf("after the close button: open %v, %d closes", d.IsOpen(h), closes)
	}
	_ = theme.Dark
}

// A menu opened from a floating dialog closes at a press beside it, and the dialog stays.
func TestFloatingDialogKeepsItsMenusRule(t *testing.T) {
	sel := &Select{Options: []string{"One", "Two"}, Width: 100}
	w, h, th := dialogWindow(t, image.Pt(800, 600), 1, nil)
	d := &Dialog{Title: "Settings", Floating: true, Body: func(gtx layout.Context) layout.Dimensions { return sel.Layout(gtx, th) }}
	d.Open(h, nil)
	w.Frame()
	w.Frame()
	r, _ := w.FindButton("One")
	w.Click(float32(r.Min.X+10), float32(r.Min.Y+10))
	w.Frame()
	if len(h.popups) != 2 {
		t.Fatalf("%d popups open after a click on the select, want the dialog and the list", len(h.popups))
	}
	w.Click(5, 5)
	w.Frame()
	if len(h.popups) != 1 || !d.IsOpen(h) {
		t.Errorf("after a press beside both: %d popups, the dialog open %v", len(h.popups), d.IsOpen(h))
	}
}

// floatingWindow is a window of 800 × 600 dp with a handler of presses under the whole window, and a floating card at
// `at` dp whose content is a button 100 × 38, kept in the window less 20 dp at each side. The card goes
// where its drag puts it.
func floatingWindow(t *testing.T, tokens theme.Tokens, scale int, at image.Point) (w *kittest.Window, f *Floating, under, inside *int) {
	t.Helper()
	th := NewTheme(tokens, shaper)
	h := &Host{}
	th.Host = h
	f = &Floating{}
	b := &Button{Label: "Inside"}
	big := new(int) // the tag of the handler under the whole window
	under, inside = new(int), new(int)
	f.Content = func(gtx layout.Context) layout.Dimensions {
		for b.Clicked(gtx) {
			*inside++
		}
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(100), gtx.Dp(38)))
		return b.Layout(gtx, th)
	}
	pos := at.Mul(scale)
	w = kittest.New(t, image.Pt(800, 600).Mul(scale), float32(scale), func(gtx layout.Context) {
		paint.Fill(gtx.Ops, th.Bg)
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: big, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
				*under++
			}
		}
		area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
		event.Op(gtx.Ops, big)
		area.Pop()
		if to, ok := f.Moved(gtx); ok {
			pos = to
		}
		m := gtx.Dp(20)
		f.Layout(gtx, th, pos, image.Rect(m, m, gtx.Constraints.Max.X-m, gtx.Constraints.Max.Y-m))
		h.Layout(gtx, th)
	})
	w.Frame()
	return w, f, under, inside
}

// The card is 38 dp high and as wide as the grip, 24, and its content.
func TestFloatingCardSize(t *testing.T) {
	for _, scale := range []int{1, 2} {
		_, f, _, _ := floatingWindow(t, theme.Dark, scale, image.Pt(100, 100))
		if got, want := f.Rect(), scaled(image.Rect(100, 100, 224, 138), scale); got != want {
			t.Errorf("at %d×: the card is at %v, want %v", scale, got, want)
		}
	}
}

// A drag of the grip by 100, 40 moves the card by as much; a drag on the content doesn't move it.
func TestTheGripMovesTheCard(t *testing.T) {
	for _, scale := range []int{1, 2} {
		s := float32(scale)
		w, f, _, _ := floatingWindow(t, theme.Dark, scale, image.Pt(100, 100))
		w.Drag(112*s, 119*s, 212*s, 159*s, 5)
		w.Frame()
		if got, want := f.Rect().Min, image.Pt(200, 140).Mul(scale); got != want {
			t.Errorf("at %d×: after a drag of the grip the card is at %v, want %v", scale, got, want)
		}
		w.Drag(150*s, 159*s, 250*s, 199*s, 5)
		w.Frame()
		if got, want := f.Rect().Min, image.Pt(200, 140).Mul(scale); got != want {
			t.Errorf("at %d×: a drag on the content moved the card to %v", scale, got)
		}
	}
}

// Dragged past the right edge of what it is kept in, the card stops with its right edge on it.
func TestFloatingStaysWithin(t *testing.T) {
	w, f, _, _ := floatingWindow(t, theme.Dark, 1, image.Pt(100, 100))
	w.Drag(112, 119, 912, 119, 8)
	w.Frame()
	if got := f.Rect(); got.Max.X != 780 || got.Min.Y != 100 {
		t.Errorf("dragged far right, the card is at %v; its right edge should be at 780", got)
	}
	// Laid out at a place outside, it is moved in.
	_, f2, _, _ := floatingWindow(t, theme.Dark, 1, image.Pt(-50, 900))
	if got := f2.Rect(); got.Min != image.Pt(20, 600-20-38) {
		t.Errorf("laid out outside, the card is at %v", got)
	}
}

// A press on the card reaches nothing under it, and its own button gets its click.
func TestFloatingTakesThePointer(t *testing.T) {
	w, _, under, inside := floatingWindow(t, theme.Dark, 1, image.Pt(100, 100))
	w.Click(110, 105) // the grip, above its dots
	w.Click(150, 120) // the content's button
	if *under != 0 || *inside != 1 {
		t.Errorf("%d clicks under the card, %d on its button; want 0 and 1", *under, *inside)
	}
	w.Click(400, 400)
	if *under != 1 {
		t.Errorf("a click beside the card didn't reach the button under it")
	}
	w.Move(110, 120)
	if c := w.Cursor(); c != pointer.CursorGrab {
		t.Errorf("the pointer over the grip is %v, want grab", c)
	}
}
