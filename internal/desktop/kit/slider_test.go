package kit

import (
	"image"
	"math"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// sliderWindow is a slider 169 dp wide, the opacity's, at 50, 50 dp, with what it said in each frame.
type sliderLog struct{ changed, released int }

func sliderWindow(t *testing.T, scale int, value float32) (*kittest.Window, *Slider, *sliderLog) {
	t.Helper()
	th := NewTheme(theme.Dark, shaper)
	th.Host = &Host{}
	s := &Slider{Value: value, Label: "Opacity"}
	log := &sliderLog{}
	w := kittest.New(t, image.Pt(400, 200).Mul(scale), float32(scale), func(gtx layout.Context) {
		if s.Changed(gtx) {
			log.changed++
		}
		if s.Released(gtx) {
			log.released++
		}
		defer op.Offset(image.Pt(gtx.Dp(50), gtx.Dp(50))).Push(gtx.Ops).Pop()
		gtx.Constraints.Min = image.Point{}
		s.Layout(gtx, th, 169)
	})
	w.Frame()
	return w, s, log
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 0.004 }

// A press puts the thumb's middle under the pointer, as a browser's range input: at 6 + 25% of the 157 dp
// the thumb travels the value is 0.25. The press changes it, and its release says so.
func TestSliderDrag(t *testing.T) {
	for _, scale := range []int{1, 2} {
		s := float32(scale)
		w, sl, log := sliderWindow(t, scale, 1)
		x := (50 + 6 + 0.25*157) * s
		w.Drag(x, 56*s, x, 56*s, 1)
		w.Frame()
		if !near(sl.Value, 0.25) || log.changed == 0 || log.released != 1 {
			t.Errorf("at %d×: after a press at 25%%: value %v, %d changes, %d releases", scale, sl.Value, log.changed, log.released)
		}
		// A drag to the middle goes through values on the way and is released once.
		*log = sliderLog{}
		w.Drag(x, 56*s, (50+6+0.5*157)*s, 56*s, 4)
		w.Frame()
		if !near(sl.Value, 0.5) || log.changed < 2 || log.released != 1 {
			t.Errorf("at %d×: after a drag to 50%%: value %v, %d changes, %d releases", scale, sl.Value, log.changed, log.released)
		}
	}
}

// Right adds 0.01 and with Shift 0.1, Left takes them away; each is a change and its end in one frame.
func TestSliderKeys(t *testing.T) {
	w, sl, log := sliderWindow(t, 1, 0.5)
	w.Click(50+6+0.5*157, 56) // the focus, at the value it has
	w.Frame()
	*log = sliderLog{}
	w.Press(key.NameRightArrow, 0)
	w.Frame()
	if !near(sl.Value, 0.51) || log.changed != 1 || log.released != 1 {
		t.Errorf("after Right: value %v, %d changes, %d releases", sl.Value, log.changed, log.released)
	}
	w.Press(key.NameRightArrow, key.ModShift)
	w.Frame()
	if !near(sl.Value, 0.61) {
		t.Errorf("after Shift+Right: value %v", sl.Value)
	}
	w.Press(key.NameLeftArrow, 0)
	w.Frame()
	if !near(sl.Value, 0.60) || log.changed != 3 || log.released != 3 {
		t.Errorf("after Left: value %v, %d changes, %d releases", sl.Value, log.changed, log.released)
	}
}

// The value stays between 0 and 1: a drag past either end, and keys at the ends.
func TestSliderClamps(t *testing.T) {
	w, sl, log := sliderWindow(t, 1, 0.5)
	w.Drag(100, 56, 600, 56, 3)
	w.Frame()
	if sl.Value != 1 {
		t.Errorf("dragged past the right end, the value is %v", sl.Value)
	}
	w.Press(key.NameRightArrow, key.ModShift)
	w.Frame()
	if sl.Value != 1 {
		t.Errorf("Shift+Right at the end made it %v", sl.Value)
	}
	w.Drag(100, 56, -300, 56, 3)
	w.Frame()
	if sl.Value != 0 {
		t.Errorf("dragged past the left end, the value is %v", sl.Value)
	}
	*log = sliderLog{}
	w.Press(key.NameLeftArrow, 0)
	w.Frame()
	if sl.Value != 0 || log.changed != 0 || log.released != 0 {
		t.Errorf("Left at 0: value %v, %d changes, %d releases", sl.Value, log.changed, log.released)
	}
}
