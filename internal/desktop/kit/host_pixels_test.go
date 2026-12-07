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
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		th := NewTheme(tokens, shaper)
		// What a browser shows for the background under the theme's scrim.
		under := Scrimmed(th)
		scrim := color.RGBA{under.R, under.G, under.B, 255}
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
			{"the scrim", image.Pt(10, 10), scrim},
			{"the scrim at the far corner", image.Pt(199, 149), scrim},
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
		Shadow(gtx, th, image.Rectangle{Max: card}, 6, th.Bg)
		Fill(gtx, image.Rectangle{Max: card}, 6, th.MenuBg)
		return layout.Dimensions{Size: card}
	}})
	gtx := testContext(size, 1)
	paint.Fill(gtx.Ops, th.Bg)
	h.Layout(gtx, th)
	img := goldentest.Render(t, gtx.Ops, size)
	// The card is at (60,50)-(140,100) and its shadow is darkest below it.
	if got := img.RGBAAt(100, 101).G; got > 245 {
		t.Errorf("2 px below the card the green is %d: there is no shadow", got)
	}
	if got := img.RGBAAt(58, 80).G; got > 250 {
		t.Errorf("2 px left of the card the green is %d: there is no shadow", got)
	}
	if got := img.RGBAAt(100, 75); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("the card is %v", got)
	}
}

// A modal popup with NoScrim blocks the window and leaves it as light as it was: tradingview.com's
// indicator settings and Go to have no scrim.
func TestModalPopupWithoutAScrimPixels(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		th := NewTheme(tokens, shaper)
		var h Host
		size := image.Pt(200, 150)
		h.Open(&Popup{Place: Centered, Modal: true, NoScrim: true, Content: func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(80, 60)}
		}})
		gtx := testContext(size, 1)
		paint.Fill(gtx.Ops, th.Bg)
		h.Layout(gtx, th)
		img := goldentest.Render(t, gtx.Ops, size)
		want := color.RGBA{th.Bg.R, th.Bg.G, th.Bg.B, 255}
		for _, at := range []image.Point{{10, 10}, {199, 149}, {100, 75}} {
			if got := img.RGBAAt(at.X, at.Y); got != want {
				t.Errorf("%s: %v is %v, want the window's %v", th.Name, at, got, want)
			}
		}
	}
}
