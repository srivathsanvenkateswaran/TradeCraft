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

// A switch is tradingview.com's: 38 × 20 dp. A click flips it, and so do Enter and Space when Tab has
// given it the focus. Changed says so once.
func TestSwitch(t *testing.T) {
	for _, scale := range []int{1, 2} {
		th := NewTheme(theme.Dark, shaper)
		s := &Switch{Label: "Dark theme"}
		changes := 0
		var size image.Point
		w := kittest.New(t, image.Pt(200, 100).Mul(scale), float32(scale), func(gtx layout.Context) {
			if s.Changed(gtx) {
				changes++
			}
			gtx.Constraints.Min = image.Point{}
			defer op.Offset(image.Pt(20, 10).Mul(scale)).Push(gtx.Ops).Pop()
			size = s.Layout(gtx, th).Size
		})
		if size != image.Pt(38, 20).Mul(scale) {
			t.Errorf("at %d× the switch is %v, want 38 × 20 dp", scale, size)
		}
		if r, ok := w.FindButton("Dark theme"); !ok || r != image.Rect(20*scale, 10*scale, 58*scale, 30*scale) {
			t.Errorf("at %d× the switch is found at %v: %v", scale, r, ok)
		}
		x, y := float32(30*scale), float32(20*scale)
		w.Click(x, y)
		if !s.On || changes != 1 {
			t.Errorf("at %d×, after a click: on %v, %d changes", scale, s.On, changes)
		}
		w.Frame()
		if changes != 1 {
			t.Errorf("at %d× the change was reported again", scale)
		}
		w.Press(key.NameTab, 0)
		w.Press(key.NameSpace, 0)
		w.Press(key.NameReturn, 0)
		if !s.On || changes != 3 {
			t.Errorf("at %d×, after Space and Enter: on %v, %d changes", scale, s.On, changes)
		}
		s.Disabled = true
		w.Frame()
		w.Click(x, y)
		if !s.On || changes != 3 {
			t.Errorf("at %d×, disabled, after a click: on %v, %d changes", scale, s.On, changes)
		}
	}
}

// Changed may be asked without events for a switch that is laid out with them, as one in a dialog is.
func TestSwitchIsAskedWithoutEvents(t *testing.T) {
	s := &Switch{Label: "Logarithmic"}
	changes := 0
	w, h, th := dialogWindow(t, image.Pt(800, 600), 1, func(gtx layout.Context, th *Theme) {
		if s.Changed(gtx) {
			changes++
		}
	})
	d := &Dialog{Title: "Scale", Body: func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return s.Layout(gtx, th)
	}}
	d.Open(h, nil)
	w.Frame()
	w.Frame()
	r, ok := w.FindButton("Logarithmic")
	if !ok {
		t.Fatal("the dialog has no switch")
	}
	w.Click(float32(r.Min.X+5), float32(r.Min.Y+5))
	if !s.On || changes != 1 {
		t.Errorf("after a click: on %v, %d changes", s.On, changes)
	}
	asleep(t, w, "after the click")
}
