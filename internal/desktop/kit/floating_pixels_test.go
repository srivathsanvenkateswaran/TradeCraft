//go:build golden

package kit

import (
	"image"
	"image/color"
	"testing"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// The card's fill, its corner and the grip's dots, read in both themes at 1× and 2× (25.2): #131313 / #fff,
// corners of 6, dots of #555555 / #b8b8b8 in a box of 8 × 12 at 8, 13.
func TestFloatingCard(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{1, 2} {
			w, _, _, _ := floatingWindow(t, tokens, scale, image.Pt(100, 100))
			img := goldentest.Render(t, w.Ops(), image.Pt(800, 600).Mul(scale))
			px := func(x, y float64) color.NRGBA { // dp in the window, the middle of that device pixel
				c := img.RGBAAt(int(x*float64(scale)), int(y*float64(scale)))
				return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
			}
			th := NewTheme(tokens, shaper)
			for _, p := range []struct {
				what string
				x, y float64
				want color.NRGBA
			}{
				{"the card left of the dots", 104, 120, th.FloatingBg},
				{"the card under the dots", 112, 130, th.FloatingBg},
				{"the first dot", 108.5, 113.5, th.Grip},
				{"the last dot", 114.5, 123.5, th.Grip},
				{"between the dots", 111, 113.5, th.FloatingBg},
				{"the card's corner, cut off", 100, 100, th.Bg},
				{"inside the corner", 103, 103, th.FloatingBg},
			} {
				if p.what == "the card's corner, cut off" && tokens.Name == "light" {
					continue // the light card and its window are both white
				}
				if got := px(p.x, p.y); !closeColour(got, p.want, 3) {
					t.Errorf("%s at %d×: %s is %v, want %v", tokens.Name, scale, p.what, got, p.want)
				}
			}
		}
	}
}

// closeColour is whether a and b differ by at most d in each channel.
func closeColour(a, b color.NRGBA, d int) bool {
	diff := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return diff(a.R, b.R) <= d && diff(a.G, b.G) <= d && diff(a.B, b.B) <= d
}
