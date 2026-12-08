package kit

import (
	"image"
	"testing"

	"gioui.org/layout"
)

// A Fitted body of a dialog without a foot reaches the card's bottom edge when the dialog is Flush, as the
// list of tradingview.com's Indicators dialog does.
func TestDialogFlushBodyReachesTheBottom(t *testing.T) {
	w, h, _ := dialogWindow(t, image.Pt(400, 300), 1, nil)
	body := &box{size: image.Pt(1<<20, 1<<20)}
	d := &Dialog{Title: "Indicators", Body: body.layout, Fitted: true, Flush: true}
	d.Open(h, nil)
	w.Frame()
	// The card is 234 high in this window: the body has what is under the head.
	if want := (layout.Constraints{Min: image.Pt(376, 0), Max: image.Pt(376, 234-68)}); body.got != want {
		t.Errorf("the body gets %v, want %v", body.got, want)
	}
	// With a foot the body ends above it as before.
	d.Left = func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(10, 20)} }
	w.Frame()
	if body.got.Max.Y != 234-68-20-20-16 {
		t.Errorf("with a foot of 20 the body gets %d of height", body.got.Max.Y)
	}
}
