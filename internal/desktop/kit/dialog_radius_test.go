//go:build golden

package kit

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/goldentest"
)

// A dialog's Radius is its card's corners: with 12, the pixel 5 dp inside the card's corner both ways is
// the card's, which with the usual 20 is outside the rounding.
func TestDialogRadius(t *testing.T) {
	for _, c := range []struct {
		radius int
		inside bool
	}{{0, false}, {12, true}} {
		w, h, th := dialogWindow(t, image.Pt(600, 400), 1, nil)
		d := &Dialog{Title: "Indicators", Radius: unit.Dp(c.radius), Body: func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 100)}
		}}
		d.Open(h, nil)
		w.Frame()
		card := d.Rect()
		img := goldentest.Render(t, w.Ops(), image.Pt(600, 400))
		at := card.Min.Add(image.Pt(5, 5))
		got := img.RGBAAt(at.X, at.Y)
		isCard := got.A == 255 && max(got.G, th.Panel.G)-min(got.G, th.Panel.G) <= 2
		if isCard != c.inside {
			t.Errorf("Radius %d: the pixel 5 inside the corner is %v, the card's fill is %v", c.radius, got, th.Panel)
		}
	}
}
