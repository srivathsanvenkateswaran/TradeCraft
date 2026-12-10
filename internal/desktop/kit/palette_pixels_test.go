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

// The opacity's track, thumb and field (30.3), in both themes: the track's line in the colour at its left
// end, the thumb's line (#fff / #000) and its middle (#000 / #fff) at 50%, and the field's line (#555555 /
// #dbdbdb, the SwatchEdge token, which is the field's measured line).
func TestOpacityLooksAsMeasured(t *testing.T) {
	for _, c := range []struct {
		tokens            theme.Tokens
		thumbLine, middle color.NRGBA
	}{
		{theme.Dark, theme.Hex("#ffffff"), theme.Hex("#000000")},
		{theme.Light, theme.Hex("#000000"), theme.Hex("#ffffff")},
	} {
		for _, scale := range []int{1, 2} {
			h := &Host{}
			th := NewTheme(c.tokens, shaper)
			th.Host = h
			p := &Palette{Value: theme.Hex("#f23645"), Opacity: true, Alpha: 128}
			size := image.Pt(400, 400).Mul(scale)
			w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
				Fill(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0, th.Bg)
				h.Layout(gtx, th)
			})
			p.OpenAt(h, scaled(image.Rect(20, 0, 60, 20), scale))
			w.Frame()
			w.Frame()
			img := goldentest.Render(t, w.Ops(), size)
			o := p.Rect().Min
			px := func(x, y float64) color.NRGBA { // dp in the card
				got := img.RGBAAt(o.X+int(x*float64(scale)), o.Y+int(y*float64(scale)))
				return color.NRGBA{R: got.R, G: got.G, B: got.B, A: 255}
			}
			thumbLeft := 12 + 0.502*157 // 128/255 of the way
			for _, k := range []struct {
				what string
				x, y float64
				want color.NRGBA
			}{
				{"the track's line at its top, past the thumb", 160.5, 288.5, theme.Hex("#f23645")},
				{"the thumb's line at its top", thumbLeft + 6, 288, c.thumbLine},
				{"the thumb's middle", thumbLeft + 6, 293.5, c.middle},
				{"the field's line", 189 + 20, 280.5, th.SwatchEdge},
				{"the line under the grid", 100, 214.5, theme.Hex(map[string]string{"dark": "#464646", "light": "#dbdbdb"}[c.tokens.Name])},
			} {
				if got := px(k.x, k.y); !closeColour(got, k.want, 6) {
					t.Errorf("%s at %d×, %s: %v, want %v", c.tokens.Name, scale, k.what, got, k.want)
				}
			}
		}
	}
}

// A context menu's look, by pixel in both themes: the fill under the pointer reaches the card's edges
// (Hover, #222 / #f2f2f2) and the line between groups is Border (#303030 / #ebebeb).
func TestContextMenuLook(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			m := contextMenu()
			w := newMenuWindow(t, scale, m)
			w.th.Tokens = tokens
			m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 100).Mul(scale), Max: image.Pt(300, 100).Mul(scale)})
			w.Frame()
			lock := w.rowAt(t, "Lock")
			w.Move(float32(lock.Min.X+lock.Dx()/2), float32(lock.Min.Y+lock.Dy()/2))
			w.Frame()
			img := goldentest.Render(t, w.Ops(), image.Pt(600, 400).Mul(scale))
			px := func(x, y int) color.NRGBA {
				c := img.RGBAAt(x, y)
				return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
			}
			th := NewTheme(tokens, shaper)
			if got := px(lock.Min.X+scale, lock.Min.Y+lock.Dy()/2); !closeColour(got, th.Hover, 3) {
				t.Errorf("%s at %d×: the hovered row's left end is %v, want %v", tokens.Name, scale, got, th.Hover)
			}
			remove, settings := w.rowAt(t, "Remove"), w.rowAt(t, "Settings…")
			y := remove.Max.Y + 6*scale
			if got := px(remove.Min.X+20*scale, y); !closeColour(got, th.Border, 3) {
				t.Errorf("%s at %d×: the line is %v, want %v", tokens.Name, scale, got, th.Border)
			}
			if got := px(remove.Min.X+20*scale, y-2*scale); !closeColour(got, th.MenuBg, 3) {
				t.Errorf("%s at %d×: above the line is %v", tokens.Name, scale, got)
			}
			_ = settings
		}
	}
}
