package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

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
