package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// A number field with Stepper has TradingView's two step buttons while the pointer is on it. They and the
// arrows up and down ask for steps, which the caller takes with Stepped.
func TestStepper(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		f := TextField{Numeric: true, Stepper: true, Width: 100}
		f.SetText("14")
		w := newForm(t, scale, &f)
		px := func(v float32) float32 { return v * scale }
		if _, ok := w.FindButton("Increase"); ok {
			t.Fatalf("at %v×: the step buttons are there without the pointer", scale)
		}
		// The field is at 20,10 and 100 × 34. Its slot is 22 × 28, 3 from its right, top and bottom.
		w.Move(px(40), px(27))
		w.Frame()
		up, ok := w.FindButton("Increase")
		down, ok2 := w.FindButton("Decrease")
		s := int(scale)
		if want := image.Rect(95, 13, 117, 27); !ok || up != scaled(want, s) {
			t.Fatalf("at %v×: Increase is at %v, %v; want %v", scale, up, ok, scaled(want, s))
		}
		if want := image.Rect(95, 27, 117, 41); !ok2 || down != scaled(want, s) {
			t.Fatalf("at %v×: Decrease is at %v, %v; want %v", scale, down, ok2, scaled(want, s))
		}
		if !f.Hovered() {
			t.Errorf("at %v×: the field doesn't know the pointer is on it", scale)
		}
		if c := w.Cursor(); c != pointer.CursorText {
			t.Errorf("at %v×: the cursor over the number is %v", scale, c)
		}
		w.Move(px(106), px(20))
		if c := w.Cursor(); c != pointer.CursorDefault {
			t.Errorf("at %v×: the cursor over a step button is %v", scale, c)
		}
		steps := func() (n int) {
			w.do(func(gtx layout.Context) { n = f.Stepped(gtx) })
			return n
		}
		w.Click(px(106), px(20))
		if got := steps(); got != 1 {
			t.Errorf("at %v×: a click on Increase is %d steps", scale, got)
		}
		// The field has the keyboard after a step, and its text is as it was: the caller sets it.
		if !w.ask(f.Focused) || f.Text() != "14" {
			t.Errorf("at %v×: after the click the field is focused %v with %q", scale, w.ask(f.Focused), f.Text())
		}
		w.Click(px(106), px(34))
		w.Click(px(106), px(34))
		if got := steps(); got != -2 {
			t.Errorf("at %v×: two clicks on Decrease are %d steps", scale, got)
		}
		w.Press(key.NameUpArrow, 0)
		w.Press(key.NameUpArrow, 0)
		w.Press(key.NameDownArrow, 0)
		if got := steps(); got != 1 {
			t.Errorf("at %v×: up, up, down are %d steps", scale, got)
		}
		if got := steps(); got != 0 {
			t.Errorf("at %v×: Stepped says %d again", scale, got)
		}
		// Away from the field the buttons are gone.
		w.Move(px(300), px(200))
		w.Frame()
		if _, ok := w.FindButton("Increase"); ok || f.Hovered() {
			t.Errorf("at %v×: the step buttons stay when the pointer has left", scale)
		}
	}
}

// A field without Stepper leaves the arrows to who reads them, and has no step buttons.
func TestNoStepperWithoutAsking(t *testing.T) {
	f := TextField{Numeric: true, Width: 100}
	w := newForm(t, 1, &f)
	w.Move(40, 27)
	w.Frame()
	if _, ok := w.FindButton("Increase"); ok {
		t.Error("a field without Stepper has step buttons")
	}
	w.Click(40, 27)
	w.Press(key.NameUpArrow, 0)
	var n int
	w.do(func(gtx layout.Context) { n = f.Stepped(gtx) })
	if n != 0 {
		t.Errorf("a field without Stepper stepped by %d", n)
	}
}

// A select's list has the headers of its sections, which aren't options, and a select with a Label shows
// that instead of its option.
func TestSelectSections(t *testing.T) {
	h := &Host{GOOS: "darwin"}
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	s := &Select{Options: []string{"close", "open", "RSI 14: RSI"}, Heads: map[int]string{0: "Price", 2: "Another indicator"}, Width: 160}
	menu := &Select{Label: "Defaults", Options: []string{"Reset settings"}, Value: -1, Width: 100}
	changes, resets := 0, 0
	w := kittest.New(t, image.Pt(600, 500), 1, func(gtx layout.Context) {
		if s.Changed(gtx) {
			changes++
		}
		if menu.Changed(gtx) {
			resets++
			menu.Value = -1
		}
		gtx.Constraints.Min = image.Point{}
		at := op.Offset(image.Pt(50, 10)).Push(gtx.Ops)
		s.Layout(gtx, th)
		at.Pop()
		at = op.Offset(image.Pt(300, 10)).Push(gtx.Ops)
		menu.Layout(gtx, th)
		at.Pop()
		h.Layout(gtx, th)
	})
	w.Click(60, 20)
	w.Frame()
	// A menu writes its headers in capitals.
	for _, text := range []string{"PRICE", "ANOTHER INDICATOR", "open", "RSI 14: RSI"} {
		if _, ok := w.Find(text); !ok {
			t.Fatalf("the list has no %q: %v", text, w.Texts())
		}
	}
	// A click on a header picks nothing; one on the option under the second header picks the third option.
	head, _ := w.Find("ANOTHER INDICATOR")
	w.Click(float32(head.Min.X+5), float32(head.Min.Y+5))
	w.Frame()
	if changes != 0 || s.Value != 0 {
		t.Fatalf("a click on a header: %d changes, value %d", changes, s.Value)
	}
	opt, ok := w.Find("RSI 14: RSI")
	if !ok {
		t.Fatal("the list closed at a click on a header")
	}
	w.Click(float32(opt.Min.X+5), float32(opt.Min.Y+5))
	w.Frame()
	if changes != 1 || s.Value != 2 {
		t.Errorf("a click on the third option: %d changes, value %d", changes, s.Value)
	}

	// The select with a Label is a button with that name, whatever is picked, and reports each pick.
	if r, ok := w.FindButton("Defaults"); !ok || r.Size() != image.Pt(100, 34) {
		t.Fatalf("the Defaults select is at %v, %v", r, ok)
	}
	for range 2 {
		w.Click(310, 20)
		w.Frame()
		item, ok := w.Find("Reset settings")
		if !ok {
			t.Fatal("no \"Reset settings\" in the list")
		}
		w.Click(float32(item.Min.X+5), float32(item.Min.Y+5))
		w.Frame()
	}
	if _, ok := w.FindButton("Defaults"); resets != 2 || !ok {
		t.Errorf("two picks of \"Reset settings\" were reported %d times; the button is there: %v", resets, ok)
	}
}

// A dialog with KeepTop stays at its top when it gets higher, and moves up when it would leave the window.
func TestDialogKeepsItsTop(t *testing.T) {
	w, h, _ := dialogWindow(t, image.Pt(1280, 800), 1, nil)
	height := 100
	d := &Dialog{Title: "RSI", NoScrim: true, KeepTop: true, Body: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
	}}
	d.Open(h, nil)
	w.Frame()
	// 68 of head, the body and 20 under it: 188 high, in the window's middle.
	if got, want := d.Rect(), image.Rect(450, 306, 830, 494); got != want {
		t.Fatalf("the dialog opens at %v, want %v", got, want)
	}
	height = 300
	w.Frame()
	if got, want := d.Rect(), image.Rect(450, 306, 830, 694); got != want {
		t.Errorf("higher, the dialog is at %v, want %v", got, want)
	}
	// The window leaves 78% of its height, 624: the card ends 8 above the window's bottom.
	height = 2000
	w.Frame()
	if got := d.Rect(); got.Dy() != 624 || got.Max.Y != 792 {
		t.Errorf("too high for its place, the dialog is at %v", got)
	}
	// Opened again it is in the middle again.
	height = 100
	d.Close(h)
	w.Frame()
	d.Open(h, nil)
	w.Frame()
	if got, want := d.Rect(), image.Rect(450, 306, 830, 494); got != want {
		t.Errorf("opened again the dialog is at %v, want %v", got, want)
	}
	// Without KeepTop a dialog's middle stays in the window's.
	plain := &Dialog{Title: "Plain", Body: d.Body}
	d.Close(h)
	plain.Open(h, nil)
	w.Frame()
	height = 300
	w.Frame()
	if got, want := plain.Rect(), image.Rect(450, 206, 830, 594); got != want {
		t.Errorf("without KeepTop the higher dialog is at %v, want %v", got, want)
	}
}

// A field without Stepper draws no frame while the pointer moves on it: it asks where the pointer is only
// for its step buttons.
func TestAPlainFieldDrawsNoFrameForAMove(t *testing.T) {
	plain, stepped := TextField{Width: 100}, TextField{Numeric: true, Stepper: true, Width: 100}
	w := newForm(t, 1, &plain, &stepped)
	w.Move(40, 27) // onto the first field, at 20,10
	w.Frame()
	before := w.Frames()
	w.Move(60, 30)
	w.Move(80, 25)
	if got := w.Frames() - before; got != 0 {
		t.Errorf("two moves on a plain field drew %d frames", got)
	}
	if !plain.Hovered() {
		t.Error("the plain field doesn't know the pointer is on it")
	}
	w.Move(40, 67) // onto the second, at 20,50
	w.Frame()
	before = w.Frames()
	w.Move(110, 60) // onto its Increase button, which is drawn under the pointer
	if got := w.Frames() - before; got == 0 {
		t.Error("a move onto a step button drew no frame")
	}
}

// A Whole number field takes no decimal point, as TradingView's whole-number inputs.
func TestWholeNumberField(t *testing.T) {
	whole, any := TextField{Numeric: true, Whole: true}, TextField{Numeric: true}
	w := newForm(t, 1, &whole, &any)
	w.do(whole.Focus)
	w.Type("2.7")
	if whole.Text() != "27" {
		t.Errorf("2.7 typed into a whole-number field is %q", whole.Text())
	}
	w.do(any.Focus)
	w.Type("2.7")
	if any.Text() != "2.7" {
		t.Errorf("2.7 typed into a number field is %q", any.Text())
	}
}

// KeepTop is about the card's height changing in one window: when the window's size changes the card is
// in its middle again.
func TestKeepTopLetsGoWhenTheWindowChanges(t *testing.T) {
	w, h, _ := dialogWindow(t, image.Pt(1280, 800), 1, nil)
	height := 100
	d := &Dialog{Title: "RSI", NoScrim: true, KeepTop: true, Body: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
	}}
	d.Open(h, nil)
	w.Frame()
	height = 300
	w.Frame()
	if got := d.Rect().Min.Y; got != 306 {
		t.Fatalf("higher, the dialog's top is at %d, want 306", got)
	}
	w.Resize(image.Pt(1280, 1200))
	w.Frame()
	// 388 high in a window of 1200.
	if got, want := d.Rect(), image.Rect(450, 406, 830, 794); got != want {
		t.Errorf("after the window grew the dialog is at %v, want %v", got, want)
	}
}

// A field with Places takes no digit past them after its point: the order ticket's price at the symbol's
// tick (dogfood 2026-12-21, S2-2, where "45800" typed after "45990.00" made 45990.0045800). A digit before the
// point, or one that keeps the places, is taken; a text set from outside is taken as it is.
func TestPlacesFieldTakesNoDigitPastThem(t *testing.T) {
	f := TextField{Numeric: true, Places: 2}
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	w.Type("45990.00")
	if f.Text() != "45990.00" {
		t.Fatalf("45990.00 typed is %q", f.Text())
	}
	w.Type("45800")
	if f.Text() != "45990.00" {
		t.Errorf("45800 typed after 45990.00 made %q, want it refused", f.Text())
	}
	f.SelectAll() // typing replaces it
	w.Frame()
	for _, r := range "45800.125" {
		w.Type(string(r))
	}
	if f.Text() != "45800.12" {
		t.Errorf("45800.125 typed key by key is %q, want 45800.12", f.Text())
	}
	f.SelectAll()
	w.Frame()
	w.Type("1.005") // a paste of more places: refused whole, not cut to a price nobody typed
	if f.Text() != "45800.12" {
		t.Errorf("a paste past the places made %q", f.Text())
	}
	f.SetText("1.23456")
	if f.Text() != "1.23456" {
		t.Errorf("SetText gave %q", f.Text())
	}
}
