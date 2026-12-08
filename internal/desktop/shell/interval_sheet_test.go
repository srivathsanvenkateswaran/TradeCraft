//go:build golden

package shell

import (
	"fmt"
	"image"
	"image/draw"
	"testing"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// TestIntervalBoxSheets writes pictures of the change-interval box to put next to tradingview.com's, with
// -golden-local: in both themes at 1× and 2×, the middle 400 × 300 dp of a 1280 × 800 window with the box
// open on "4H" and on "4X". They are for looking at and aren't compared with anything.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/shell -run TestIntervalBoxSheets -golden-local
func TestIntervalBoxSheets(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheets are for looking at: run with -golden-local")
	}
	for _, name := range []string{theme.Dark.Name, theme.Light.Name} {
		for _, scale := range []int{1, 2} {
			for _, typed := range []string{"h", "x"} {
				js := fmt.Sprintf(`{"panes":[{"tf":"1D"}],"settings":{"theme":%q}}`, name)
				ts := boxShell(t, js, scale)
				ts.w.Press("4", 0)
				ts.w.Type(typed)
				ts.w.Frame()
				size := image.Pt(1280, 800).Mul(scale)
				img := goldentest.Render(t, ts.w.Ops(), size)
				crop := image.Rectangle{Min: image.Pt(440, 250), Max: image.Pt(840, 550)}
				part := image.NewRGBA(image.Rectangle{Max: crop.Size().Mul(scale)})
				draw.Draw(part, part.Rect, img, crop.Min.Mul(scale), draw.Src)
				goldentest.Check(t, "testdata/golden", fmt.Sprintf("interval-box-4%s-%s-%dx", typed, name, scale), part)
			}
		}
	}
}
