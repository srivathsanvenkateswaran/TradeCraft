//go:build golden

package chart

import (
	"image"
	"image/color"
	"testing"

	"tradecraft/internal/desktop/goldentest"
)

// The crosshair's labels go with its lines: the time's with the vertical line, the price's with the
// horizontal one (P). Read by pixel, in the label's fill, on the axes level with the pointer.
func TestNoTimeLabelWithoutTheVerticalLine(t *testing.T) {
	for k, want := range map[Cursor][2]bool{
		CursorCross: {true, true}, CursorArrow: {false, false}, CursorHLine: {true, false}, CursorVLine: {false, true},
	} {
		m := drawMouse(t)
		m.c.SetCursor(k)
		m.hover(600, 400)
		img := goldentest.Render(t, &m.ops, image.Pt(1600, 1000+top))
		fill := m.c.Theme.CrosshairLabel
		count := func(r image.Rectangle) int {
			n := 0
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					if img.RGBAAt(x, y) == (color.RGBA{fill.R, fill.G, fill.B, 255}) {
						n++
					}
				}
			}
			return n
		}
		f := &m.c.last
		price := f.priceAxis().Intersect(image.Rect(0, 390, 1600, 410)).Add(image.Pt(0, top))
		time := f.timeAxis().Intersect(image.Rect(590, 0, 610, 1000)).Add(image.Pt(0, top))
		if got := [2]bool{count(price) > 20, count(time) > 20}; got != want {
			t.Errorf("%s: the price's label %v and the time's %v, want %v", cursorNames[k], got[0], got[1], want)
		}
	}
}
