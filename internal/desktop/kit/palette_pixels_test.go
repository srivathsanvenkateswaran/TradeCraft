//go:build golden

package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// The ring around the current colour and the one around the swatch under the pointer are tradingview.com's
// (measurements file, 8.4): 2 wide, 3 outside the swatch, #dbdbdb / #000000 for the current colour and
// #555555 / #dbdbdb under the pointer. The values here are the measured ones, written out.
func TestPaletteRingPixels(t *testing.T) {
	for _, c := range []struct {
		tokens         theme.Tokens
		current, hover color.NRGBA
	}{
		{theme.Dark, theme.Hex("#dbdbdb"), theme.Hex("#555555")},
		{theme.Light, theme.Hex("#000000"), theme.Hex("#dbdbdb")},
	} {
		for _, scale := range []int{1, 2} {
			h := &Host{}
			th := NewTheme(c.tokens, shaper)
			th.Host = h
			p := &Palette{Value: theme.Hex("#2962ff")} // the base colours' seventh
			size := image.Pt(400, 300).Mul(scale)
			w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
				Fill(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0, th.Bg)
				h.Layout(gtx, th)
			})
			p.OpenAt(h, scaled(image.Rect(20, 0, 60, 20), scale))
			w.Frame()
			w.Frame()
			// The popup is at 20,20. Orange, the base colours' second, is under the pointer.
			at := func(i int) image.Point { // swatch i's top left corner in the window, dp
				y := 15 + 23*(i/10)
				if i/10 >= 2 {
					y += 6
				}
				return image.Pt(20+12+23*(i%10), 20+y)
			}
			o := at(11)
			w.Move(float32((o.X+8)*scale), float32((o.Y+8)*scale))
			w.Frame()
			img := goldentest.Render(t, w.Ops(), size)
			px := func(pt image.Point) color.NRGBA {
				got := img.RGBAAt(pt.X*scale+scale/2, pt.Y*scale+scale/2)
				return color.NRGBA{R: got.R, G: got.G, B: got.B, A: 255}
			}
			for _, k := range []struct {
				what string
				i    int
				dx   int // left of the swatch's left edge, at its middle row
				want color.NRGBA
			}{
				{"the current colour's ring", 16, 4, c.current},
				{"the current colour's ring, its outer dp", 16, 5, c.current},
				{"between the current colour and its ring", 16, 2, th.MenuBg},
				{"outside the current colour's ring", 16, 6, th.MenuBg},
				{"the ring under the pointer", 11, 4, c.hover},
				{"beside a swatch that has neither", 13, 4, th.MenuBg},
			} {
				s := at(k.i)
				if got := px(image.Pt(s.X-k.dx, s.Y+8)); !sameColour(got, k.want) {
					t.Errorf("%s at %d×, %s: %v, want %v", c.tokens.Name, scale, k.what, got, k.want)
				}
			}
		}
	}
}
