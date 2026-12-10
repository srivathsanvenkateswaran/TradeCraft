//go:build golden

package chart

import (
	"image"
	"image/color"
	"testing"
)

// The plus button by pixel (24.8, 30.8): the box in #303030 dark and #000 light, a white ring of radius 7 and a
// white plus of 8 × 8 with 1 dp lines, at 1× and 2×.
func TestThePlusButtonPixels(t *testing.T) {
	for _, th := range []Theme{Dark, Light} {
		for _, ratio := range []float32{1, 2} {
			c := New(shaper, th)
			c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: testBars(2000)})
			c.PlusButton = true
			img := renderChart(t, c, image.Pt(1000, 600), ratio)
			b := c.plus.box
			if !c.plus.on || b.Dx() != int(21*ratio) {
				t.Fatalf("%s at %v×: the button is %v", th.Tokens.Name, ratio, b)
			}
			s := int(ratio)
			at := func(x, y int) color.RGBA { return img.RGBAAt(b.Min.X+x, b.Min.Y+y) }
			same := func(got color.RGBA, want color.NRGBA) bool {
				d := func(a, b uint8) int { return max(int(a), int(b)) - min(int(a), int(b)) }
				return d(got.R, want.R) <= 2 && d(got.G, want.G) <= 2 && d(got.B, want.B) <= 2
			}
			white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			mid := b.Dx() / 2
			for _, p := range []struct {
				what string
				x, y int
				want color.NRGBA
			}{
				{"the box inside its top left corner", 2 * s, 1 * s, th.CrosshairLabel},
				{"the box at its top right corner", b.Dx() - 1, 0, th.CrosshairLabel},
				{"the box between the ring and its edge", mid, 1 * s, th.CrosshairLabel},
				{"the plus's middle", mid, mid, white},
				{"the plus's left end", mid - 3*s, mid, white},
				{"between the plus and the ring", mid + 5*s, mid + 5*s/2, th.CrosshairLabel},
				{"the ring at its right", mid + 7*s, mid, white},
				{"the ring at its top", mid, mid - 7*s, white},
			} {
				if got := at(p.x, p.y); !same(got, p.want) {
					t.Errorf("%s at %v×: %s (%d, %d) is %v, want %v", th.Tokens.Name, ratio, p.what, p.x, p.y, got, p.want)
				}
			}
		}
	}
}
