//go:build golden

package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/op"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// A checkbox's colours are tradingview.com's (measurements file, 23): the box is the inverted fill while it
// is on, with the tick in the dark of a switch's thumb, and has only a line of that fill while it is off.
func TestCheckboxPixels(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			for _, on := range []bool{false, true} {
				th := NewTheme(tokens, shaper)
				size := image.Pt(120, 40).Mul(scale)
				gtx := testContext(size, float32(scale))
				paint.Fill(gtx.Ops, th.Panel)
				at := op.Offset(image.Pt(10, 10).Mul(scale)).Push(gtx.Ops)
				(&Checkbox{Label: "Volume", Value: on}).Layout(gtx, th)
				at.Pop()
				img := goldentest.Render(t, gtx.Ops, size)
				px := func(x, y int) color.NRGBA { // dp in the checkbox, the middle of that dp
					c := img.RGBAAt((10+x)*scale+scale/2, (10+y)*scale+scale/2)
					return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
				}
				inside := th.Panel
				if on {
					inside = th.ToggleOnBg
				}
				for _, c := range []struct {
					what string
					x, y int
					want color.NRGBA
				}{
					{"the line at the left", 0, 9, th.ToggleOnBg},
					{"the line at the top", 9, 0, th.ToggleOnBg},
					{"inside, near the corner", 3, 14, inside},
					{"beside the box", 19, 9, th.Panel},
					{"above the box", 9, -1, th.Panel},
				} {
					if got := px(c.x, c.y); !sameColour(got, c.want) {
						t.Errorf("%s at %d×, on %v, %s at (%d, %d): %v, want %v", tokens.Name, scale, on, c.what, c.x, c.y, got, c.want)
					}
				}
				// The tick's lowest point is 7 dp from the box's left and 12 from its top.
				bend := th.Panel
				if on {
					bend = th.SwitchThumb
				}
				if got := px(7, 11); !sameColour(got, bend) {
					t.Errorf("%s at %d×, on %v: at the tick's bend it is %v, want %v", tokens.Name, scale, on, got, bend)
				}
			}
		}
	}
}
