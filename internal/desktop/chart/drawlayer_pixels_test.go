//go:build golden

package chart

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/io/input"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
)

// A flat line w dp wide covers max(1, round(w · ratio)) whole rows of pixels in its colour, and nothing of the
// rows beside them: read from the rendered image (TestALineIsItsWidthInPixels reads the paths' bounds).
func TestADrawnLineCoversItsWidth(t *testing.T) {
	magenta := theme.Hex("#ff00ff")
	for _, tc := range []struct {
		ratio float32
		w     float64
		rows  int
	}{{1, 2, 2}, {2, 2, 4}, {1, 1, 1}, {2, 1, 2}, {2, 4, 8}} {
		sceneTool(t, func(out *drawings.Scene) {
			out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 100, Y: 200.3}, B: drawings.Pt{X: 400, Y: 200.3}, Color: magenta, Width: tc.w})
		})
		c := testChart()
		var r input.Router
		layoutAt(c, &r, 1000, 600, tc.ratio)
		c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, blue())}, 1)
		img := renderChart(t, c, image.Pt(1000, 600), tc.ratio)
		x := int(250 * tc.ratio)
		full, part := 0, 0
		for y := range img.Bounds().Dy() {
			px := img.RGBAAt(x, y)
			switch {
			case px == (color.RGBA{0xff, 0, 0xff, 0xff}):
				full++
			case px.R > 0x80 && px.B > 0x80 && px.G < 0x40:
				part++
			}
		}
		if full != tc.rows || part != 0 {
			t.Errorf("%v dp at %v×: %d rows in the line's colour and %d partly, want %d and 0", tc.w, tc.ratio, full, part, tc.rows)
		}
	}
}
