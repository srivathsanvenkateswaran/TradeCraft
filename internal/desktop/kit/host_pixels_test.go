//go:build golden

package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// Under a modal popup the window is as dark as under app.css's .modal-bg, black at 45%, and the popup is
// above that. Popups are drawn in the order they were opened.
func TestScrimAndOrderPixels(t *testing.T) {
	red, green := color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 255}
	fill := func(col color.NRGBA, size image.Point) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			Fill(gtx, image.Rectangle{Max: size}, 0, col)
			return layout.Dimensions{Size: size}
		}
	}
	for _, tc := range []struct {
		tokens theme.Tokens
		scrim  color.RGBA // what a browser shows for the background under the scrim
	}{{theme.Dark, color.RGBA{22, 24, 31, 255}}, {theme.Light, color.RGBA{241, 241, 241, 255}}} {
		th := NewTheme(tc.tokens, shaper)
		var h Host
		size := image.Pt(200, 150)
		// The red one is opened first and is modal, the green one lies over its right half.
		h.Open(&Popup{Anchor: image.Rect(40, 0, 40, 40), Modal: true, Content: fill(red, image.Pt(80, 60))})
		h.Open(&Popup{Anchor: image.Rect(80, 0, 80, 60), Content: fill(green, image.Pt(80, 60))})
		gtx := testContext(size, 1)
		paint.Fill(gtx.Ops, th.Bg)
		h.Layout(gtx, th)
		img := goldentest.Render(t, gtx.Ops, size)
		near := func(a, b color.RGBA) bool {
			d := func(x, y uint8) uint8 { return max(x, y) - min(x, y) }
			return d(a.R, b.R) <= 1 && d(a.G, b.G) <= 1 && d(a.B, b.B) <= 1
		}
		for _, c := range []struct {
			what string
			at   image.Point
			want color.RGBA
		}{
			{"the scrim", image.Pt(10, 10), tc.scrim},
			{"the scrim at the far corner", image.Pt(199, 149), tc.scrim},
			{"the modal popup", image.Pt(50, 50), color.RGBA{R: 255, A: 255}},
			{"the popup above it", image.Pt(100, 70), color.RGBA{G: 255, A: 255}},
			{"the popup above it, beside the modal one", image.Pt(140, 110), color.RGBA{G: 255, A: 255}},
		} {
			if got := img.RGBAAt(c.at.X, c.at.Y); !near(got, c.want) {
				t.Errorf("%s, %s at %v is %v, want %v", th.Name, c.what, c.at, got, c.want)
			}
		}
	}
}

// A popup's content draws its shadow outside its size. The host doesn't cut that off.
func TestPopupIsNotCutToItsSize(t *testing.T) {
	th := NewTheme(theme.Light, shaper)
	var h Host
	size := image.Pt(200, 150)
	card := image.Pt(80, 50)
	h.Open(&Popup{Place: Centered, Content: func(gtx layout.Context) layout.Dimensions {
		Shadow(gtx, th, image.Rectangle{Max: card}, 6)
		Fill(gtx, image.Rectangle{Max: card}, 6, th.MenuBg)
		return layout.Dimensions{Size: card}
	}})
	gtx := testContext(size, 1)
	paint.Fill(gtx.Ops, th.Bg)
	h.Layout(gtx, th)
	img := goldentest.Render(t, gtx.Ops, size)
	// The card is at (60,50)-(140,100) and its shadow is darkest below it.
	if got := img.RGBAAt(100, 104).G; got > 245 {
		t.Errorf("4 px below the card the green is %d: there is no shadow", got)
	}
	if got := img.RGBAAt(54, 80).G; got > 250 {
		t.Errorf("6 px left of the card the green is %d: there is no shadow", got)
	}
	if got := img.RGBAAt(100, 75); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("the card is %v", got)
	}
}
