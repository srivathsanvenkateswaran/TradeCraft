package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// A hint shows its tooltip under the pointer and is no stop for Tab: the button after it gets the focus.
func TestHintHasATooltipAndNoFocus(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var host Host
	th.Host = &host
	hint := &Hint{Tip: Tip{Name: "All data sources responding"}}
	next := &Area{}
	next.Label = "Next"
	clicks := 0
	w := kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
		at := op.Offset(image.Pt(100, 20)).Push(gtx.Ops)
		hint.Layout(gtx, th, image.Pt(38, 38))
		at.Pop()
		at = op.Offset(image.Pt(200, 20)).Push(gtx.Ops)
		for next.Clicked(gtx) {
			clicks++
		}
		next.Layout(gtx, th, image.Pt(38, 38), 6)
		at.Pop()
		host.Layout(gtx, th)
	})
	w.Move(119, 39)
	if !hint.Hovered() {
		t.Fatal("the hint isn't hovered")
	}
	w.Advance(400 * time.Millisecond)
	if _, ok := w.Find("All data sources responding"); ok {
		t.Error("the tooltip is there before its delay")
	}
	w.Advance(200 * time.Millisecond)
	tip, ok := w.Find("All data sources responding")
	if !ok {
		t.Fatal("no tooltip on the hint")
	}
	if mid := (tip.Min.X + tip.Max.X) / 2; tip.Min.Y < 58 || mid < 117 || mid > 121 {
		t.Errorf("the tooltip's text is at %v, the hint at (100,20)-(138,58)", tip)
	}
	// A click on it does nothing but hide the tooltip, as a press does on any tooltip: the pointer is still
	// over it, and the button after it has neither the focus nor a click.
	w.Click(119, 39)
	w.Frame()
	if !hint.Hovered() || next.Focused() || clicks != 0 {
		t.Errorf("after a click on the hint: hovered %v, the next button focused %v and clicked %d times", hint.Hovered(), next.Focused(), clicks)
	}
	if _, ok := w.Find("All data sources responding"); ok {
		t.Error("the tooltip is still there after a press on the hint")
	}
	w.Move(300, 200)
	if hint.Hovered() {
		t.Error("the hint is still hovered")
	}
	w.Press(key.NameTab, 0)
	if !next.Focused() {
		t.Error("Tab stopped at the hint")
	}
}
