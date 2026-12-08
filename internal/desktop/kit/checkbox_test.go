package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// A checkbox is tradingview.com's: a box of 18 dp and its label 8 dp after it, in 14 sp. A click on the box
// or on the label flips it, and so do Enter and Space when Tab has given it the focus.
func TestCheckbox(t *testing.T) {
	for _, scale := range []int{1, 2} {
		th := NewTheme(theme.Dark, shaper)
		c := &Checkbox{Label: "Volume"}
		changes := 0
		var size image.Point
		w := kittest.New(t, image.Pt(300, 100).Mul(scale), float32(scale), func(gtx layout.Context) {
			if c.Changed(gtx) {
				changes++
			}
			gtx.Constraints.Min = image.Point{}
			defer op.Offset(image.Pt(20, 10).Mul(scale)).Push(gtx.Ops).Pop()
			size = c.Layout(gtx, th).Size
		})
		label, ok := w.Find("Volume")
		if !ok {
			t.Fatalf("at %d× the label isn't drawn", scale)
		}
		if size.Y != 18*scale || size.X != (18+8)*scale+label.Dx() {
			t.Errorf("at %d× the checkbox is %v, want 18 dp high and the box, 8 dp and the label of %d wide", scale, size, label.Dx())
		}
		if label.Min.X != (20+18+8)*scale {
			t.Errorf("at %d× the label starts at %d, want 8 dp after the box", scale, label.Min.X)
		}
		if mid := (label.Min.Y + label.Max.Y) / 2; mid < 18*scale || mid > 20*scale {
			t.Errorf("at %d× the label's middle is at %d, want the box's at %d", scale, mid, 19*scale)
		}
		if r, ok := w.FindButton("Volume"); !ok || r != (image.Rectangle{Min: image.Pt(20, 10).Mul(scale), Max: image.Pt(20, 10).Mul(scale).Add(size)}) {
			t.Errorf("at %d× the checkbox is found at %v: %v", scale, r, ok)
		}
		w.Click(float32(29*scale), float32(19*scale)) // the box
		if !c.Value || changes != 1 {
			t.Errorf("at %d×, after a click on the box: %v, %d changes", scale, c.Value, changes)
		}
		w.Click(float32(label.Min.X+4), float32(19*scale)) // the label
		if c.Value || changes != 2 {
			t.Errorf("at %d×, after a click on the label: %v, %d changes", scale, c.Value, changes)
		}
		w.Frame()
		if changes != 2 {
			t.Errorf("at %d× the change was reported again", scale)
		}
		w.Press(key.NameTab, 0)
		w.Press(key.NameSpace, 0)
		w.Press(key.NameSpace, 0)
		if c.Value || changes != 4 {
			t.Errorf("at %d×, after Space twice: %v, %d changes", scale, c.Value, changes)
		}
		c.Disabled = true
		w.Frame()
		w.Click(float32(29*scale), float32(19*scale))
		if c.Value || changes != 4 {
			t.Errorf("at %d×, disabled, after a click: %v, %d changes", scale, c.Value, changes)
		}
	}
}

// Enter doesn't flip a checkbox, as on tradingview.com, where Space does.
func TestCheckboxTakesSpaceNotEnter(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	c := &Checkbox{Label: "Volume"}
	w := kittest.New(t, image.Pt(300, 100), 1, func(gtx layout.Context) {
		c.Changed(gtx)
		gtx.Constraints.Min = image.Point{}
		c.Layout(gtx, th)
	})
	w.Press(key.NameTab, 0)
	w.Press(key.NameReturn, 0)
	w.Press(key.NameEnter, 0)
	if c.Value {
		t.Error("Enter flipped the checkbox")
	}
	w.Press(key.NameSpace, 0)
	if !c.Value {
		t.Error("Space didn't flip the checkbox")
	}
}
