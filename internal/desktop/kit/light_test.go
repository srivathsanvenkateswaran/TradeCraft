package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
)

// A light dialog is tradingview.com's Go to: the window under it isn't dimmed and isn't modal, and a
// press beside the card closes it and reaches what is there.
func TestLightDialog(t *testing.T) {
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
	d := &Dialog{Title: "Go to", Light: true, Body: rows(th, 2, 20), OnClose: func() { closes++ }}
	d.Open(h, nil)
	w.Frame()
	w.Frame()
	if !d.IsOpen(h) || h.Modal() {
		t.Fatalf("open %v, the host modal %v; want an open dialog that isn't modal", d.IsOpen(h), h.Modal())
	}
	// A press on the card leaves it open and reaches nothing under it.
	card := d.Rect()
	w.Click(float32(card.Min.X+card.Dx()/2), float32(card.Max.Y-5))
	if !d.IsOpen(h) || clicks != 0 {
		t.Fatalf("after a press on the card: open %v, %d clicks under it", d.IsOpen(h), clicks)
	}
	w.Click(30, 25)
	if d.IsOpen(h) || closes != 1 || !d.Closed(layout.Context{}) {
		t.Errorf("after a press beside the card: open %v, %d closes", d.IsOpen(h), closes)
	}
	if clicks != 1 {
		t.Errorf("the press beside the card reached the button under it %d times, want once", clicks)
	}
	// Esc closes it too.
	d.Open(h, nil)
	w.Frame()
	w.Frame()
	w.Press(key.NameEscape, 0)
	if d.IsOpen(h) || closes != 2 {
		t.Errorf("after Esc: open %v, %d closes", d.IsOpen(h), closes)
	}
}

// With EnterDefault, Enter presses the main button also while Cancel has the focus, and Space presses
// Cancel. Without it, Enter on Cancel is Cancel.
func TestDialogEnterDefault(t *testing.T) {
	for _, on := range []bool{true, false} {
		cancel, ok := &Button{Label: "Cancel"}, &Button{Kind: Primary, Label: "Go to"}
		w, h, th := dialogWindow(t, image.Pt(800, 600), 1, nil)
		d := &Dialog{Title: "Go to", EnterDefault: on, Body: rows(th, 1, 20), Foot: []*Button{cancel, ok}, Default: ok}
		d.Open(h, nil)
		w.Frame()
		w.Frame()
		// Tab: the close button, then Cancel.
		w.Press(key.NameTab, 0)
		w.Press(key.NameTab, 0)
		if !cancel.focused {
			t.Fatalf("EnterDefault %v: two Tabs didn't reach Cancel", on)
		}
		w.Press(key.NameReturn, 0)
		w.Frame()
		gtx := layout.Context{}
		gotOK, gotCancel := ok.Clicked(gtx), cancel.Clicked(gtx)
		if gotOK != on || gotCancel == on {
			t.Errorf("EnterDefault %v: Enter on Cancel pressed the main button %v and Cancel %v", on, gotOK, gotCancel)
		}
		w.Press(key.NameSpace, 0)
		w.Frame()
		if !cancel.Clicked(gtx) || ok.Clicked(gtx) {
			t.Errorf("EnterDefault %v: Space on Cancel didn't press Cancel alone", on)
		}
	}
}
