package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// A Spot shows its tip while its caller says the pointer is on it, and lets the pointer through to what
// is under it: a click lands on the area below.
func TestSpotShowsATipAndTakesNoPress(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var host Host
	th.Host = &host
	below := &Area{}
	below.Label = "Below"
	var spot Spot
	clicks, over := 0, false
	w := kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
		at := op.Offset(image.Pt(100, 20)).Push(gtx.Ops)
		for below.Clicked(gtx) {
			clicks++
		}
		below.Layout(gtx, th, image.Pt(40, 30), 0)
		spot.Layout(gtx, th, image.Pt(40, 30), over, Tip{Name: "Remove"})
		at.Pop()
		host.Layout(gtx, th)
	})
	w.Move(120, 35)
	w.Advance(time.Second)
	if _, ok := w.Find("Remove"); ok {
		t.Error("a tip shows while the caller says the pointer isn't on the spot")
	}
	over = true
	w.Frame()
	w.Advance(600 * time.Millisecond)
	tip, ok := w.Find("Remove")
	if !ok {
		t.Fatal("no tip")
	}
	if tip.Min.Y < 50 {
		t.Errorf("the tip is at %v, not under the spot", tip)
	}
	w.Click(120, 35)
	if clicks != 1 {
		t.Errorf("%d clicks reached the area under the spot", clicks)
	}
}
