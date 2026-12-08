//go:build golden

package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/io/key"
	"gioui.org/unit"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// An area's focus ring is at its edge, or RingInset inside it: around the 38 dp fill of a 44 dp button.
func TestAreaRingInsetPixels(t *testing.T) {
	for _, inset := range []int{0, 3} {
		aw := newAreaWindow(t)
		aw.area.RingInset = unit.Dp(inset)
		aw.Press(key.NameTab, 0)
		if !aw.area.Focused() {
			t.Fatal("Tab didn't reach the area")
		}
		img := goldentest.Render(t, aw.Ops(), image.Pt(400, 300))
		accent := NewTheme(theme.Dark, shaper).Accent
		ringed := func(x int) bool {
			got := img.RGBAAt(x, 39) // the middle of the area's height, which is 38 from y 20
			return got == color.RGBA{accent.R, accent.G, accent.B, 255}
		}
		// The area is 60 wide from x 100. The ring's left side is from inset to inset + its width.
		for x := 96; x < 112; x++ {
			if want := x >= 100+inset && x < 100+inset+focusRing; ringed(x) != want {
				t.Errorf("with an inset of %d, x %d is in the ring: %v, want %v", inset, x, ringed(x), want)
			}
		}
	}
}
