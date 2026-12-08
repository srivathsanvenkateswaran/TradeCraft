package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
)

// A dialog with HideTitle has no head: its body starts at the card's top, the title is there only for
// screen readers, and there is no close button.
func TestDialogWithAHiddenTitle(t *testing.T) {
	for _, scale := range []int{1, 2} {
		w, h, _ := dialogWindow(t, image.Pt(1280, 800).Mul(scale), float32(scale), nil)
		body := &box{size: image.Pt(1<<20, 1<<20)}
		d := &Dialog{Title: "Symbol search", HideTitle: true, Wide: true, Fitted: true, Body: body.layout}
		d.Open(h, nil)
		w.Frame()
		card := d.popup.Rect()
		if r, ok := w.Find("Symbol search"); !ok || r != card {
			t.Errorf("%d×: the title is at %v (found %v), the card at %v", scale, r, ok, card)
		}
		if _, ok := w.FindButton("Close"); ok {
			t.Errorf("%d×: there is a close button", scale)
		}
		// The body has all of the card's height but the 20 dp under it.
		if body.got.Max.Y != card.Dy()-20*scale {
			t.Errorf("%d×: the body gets %v in a card %d high", scale, body.got, card.Dy())
		}
		// A visible title has its head: the body starts 68 dp down, under a close button.
		d.Close(h)
		d.HideTitle = false
		d.Open(h, nil)
		w.Frame()
		if _, ok := w.FindButton("Close"); !ok || body.got.Max.Y != d.popup.Rect().Dy()-(68+20)*scale {
			t.Errorf("%d×: with its title shown the body gets %v and the close button is there: %v", scale, body.got, ok)
		}
	}
}

// Height and Margin: tradingview.com's symbol search is 840 × 680 at most and 20 dp from the window's edges
// at least, in the middle.
func TestDialogHeightAndMargin(t *testing.T) {
	for _, tc := range []struct {
		window image.Point
		card   image.Rectangle
	}{
		{image.Pt(1280, 800), image.Rect(220, 60, 1060, 740)},
		{image.Pt(1280, 600), image.Rect(220, 20, 1060, 580)},
		{image.Pt(850, 800), image.Rect(20, 60, 830, 740)},
	} {
		for _, scale := range []int{1, 2} {
			w, h, _ := dialogWindow(t, tc.window.Mul(scale), float32(scale), nil)
			body := &box{size: image.Pt(10, 10)} // a body that asks for little: the card keeps its height
			d := &Dialog{Title: "Symbol search", HideTitle: true, Width: 840, Height: 680, Margin: 20, Fitted: true, Body: body.layout}
			d.Open(h, nil)
			w.Frame()
			want := image.Rectangle{Min: tc.card.Min.Mul(scale), Max: tc.card.Max.Mul(scale)}
			if got := d.popup.Rect(); got != want {
				t.Errorf("%d× in %v: the card is at %v, want %v", scale, tc.window, got, want)
			}
		}
	}
}

// Fit gives the card a size by the window's: here, as symbol search, 840 × 680 in a window wider than
// 800 dp and 560 × 562 in one 800 dp wide or less, 20 dp from the edges at least.
func TestDialogFit(t *testing.T) {
	fit := func(gtx layout.Context, window image.Point) image.Point {
		if window.X <= gtx.Dp(800) {
			return image.Pt(gtx.Dp(560), gtx.Dp(562))
		}
		return image.Pt(gtx.Dp(840), gtx.Dp(680))
	}
	for _, tc := range []struct {
		window image.Point
		card   image.Rectangle
	}{
		{image.Pt(1280, 800), image.Rect(220, 60, 1060, 740)},
		{image.Pt(801, 800), image.Rect(20, 60, 781, 740)},
		{image.Pt(800, 800), image.Rect(120, 119, 680, 681)},
		{image.Pt(500, 800), image.Rect(20, 119, 480, 681)},
		{image.Pt(600, 560), image.Rect(20, 20, 580, 540)},
	} {
		for _, scale := range []int{1, 2} {
			w, h, _ := dialogWindow(t, tc.window.Mul(scale), float32(scale), nil)
			d := &Dialog{Title: "Symbol search", HideTitle: true, Fit: fit, Margin: 20, Fitted: true, Body: (&box{size: image.Pt(10, 10)}).layout}
			d.Open(h, nil)
			w.Frame()
			want := image.Rectangle{Min: tc.card.Min.Mul(scale), Max: tc.card.Max.Mul(scale)}
			if got := d.popup.Rect(); got != want {
				t.Errorf("%d× in %v: the card is at %v, want %v", scale, tc.window, got, want)
			}
		}
	}
}

// OnClose is called however the dialog closes.
func TestDialogOnClose(t *testing.T) {
	w, h, _ := dialogWindow(t, image.Pt(1280, 800), 1, nil)
	calls := 0
	d := &Dialog{Title: "Symbol search", Body: (&box{size: image.Pt(100, 50)}).layout, OnClose: func() { calls++ }}
	for _, how := range []string{"Esc", "a press beside it", "the close button", "Close"} {
		d.Open(h, nil)
		w.Frame()
		switch how {
		case "Esc":
			w.Press(key.NameEscape, 0)
		case "a press beside it":
			w.Click(40, 400)
		case "the close button":
			r, _ := w.FindButton("Close")
			w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
		case "Close":
			d.Close(h)
		}
		if d.IsOpen(h) || calls != 1 {
			t.Errorf("%s: open %v, OnClose called %d times", how, d.IsOpen(h), calls)
		}
		calls = 0
	}
}

// Pad puts a row's content further in than the 10 dp of the Indicators dialog's rows.
func TestListPad(t *testing.T) {
	for _, tc := range []struct {
		pad  int
		want int
	}{{0, 10}, {20, 20}} {
		l := &List{Selected: -1, Pad: unit.Dp(tc.pad), RowHeight: 58}
		lw := newListWindow(t, l, 3, image.Pt(400, 300), 2)
		lw.Frame()
		if r, ok := lw.Find("row 1"); !ok || r.Min.X != 2*tc.want || r.Min.Y < 2*58 || r.Max.Y > 2*2*58 {
			t.Errorf("Pad %d: the second row's text is at %v (found %v)", tc.pad, r, ok)
		}
	}
}
