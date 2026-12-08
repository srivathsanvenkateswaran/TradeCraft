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

// TestHeaderSheets writes pictures of the header to put next to tradingview.com's, with -golden-local: in
// both themes at 1× and 2×, the top left 640 × 330 dp of a 1280 × 800 window with the interval menu open
// and a row under the pointer, with the main menu open, and (640 × 720 dp) with the chart-type menu open
// and a row under the pointer, and the header of a window 300 dp wide, scrolled, with its arrows. They are
// for looking at and aren't compared with anything.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/shell -run TestHeaderSheets -golden-local
func TestHeaderSheets(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheets are for looking at: run with -golden-local")
	}
	for _, name := range []string{theme.Dark.Name, theme.Light.Name} {
		for _, scale := range []int{1, 2} {
			open := func(size image.Point) *testShell {
				js := fmt.Sprintf(`{"panes":[{"tf":"1h"}],"settings":{"theme":%q,"favoriteTfs":["30s","5m","1h","1W"]}}`, name)
				ts := openTestShell(t, js, &memPrefs{}, size.Mul(scale), float32(scale))
				waitForLoad(t, ts.Shell, ts.w, ts.data)
				return ts
			}
			shot := func(ts *testShell, what string, crop image.Point) {
				ts.w.Frame()
				size := ts.regions.header.Size()
				size.Y = ts.regions.chart.Max.Y
				img := goldentest.Render(t, ts.w.Ops(), size)
				part := image.NewRGBA(image.Rectangle{Max: crop.Mul(scale)})
				draw.Draw(part, part.Rect, img, image.Point{}, draw.Src)
				goldentest.Check(t, "testdata/golden", fmt.Sprintf("header-%s-%s-%dx", what, name, scale), part)
			}
			at := func(ts *testShell, name string) (float32, float32) {
				r := button(t, ts.w, name)
				return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
			}

			ts := open(image.Pt(1280, 800))
			press(t, ts.w, "Chart interval")
			x, y := at(ts, "15 seconds")
			ts.w.Move(x-float32(20*scale), y)
			shot(ts, "intervals", image.Pt(640, 330))

			ts = open(image.Pt(1280, 800))
			press(t, ts.w, "Main menu")
			x, y = at(ts, "Help")
			ts.w.Move(x, y)
			shot(ts, "mainmenu", image.Pt(640, 240))

			ts = open(image.Pt(1280, 800))
			press(t, ts.w, "Candles")
			x, y = at(ts, "Line")
			ts.w.Move(x, y)
			shot(ts, "charttype", image.Pt(640, 720))

			ts = open(image.Pt(300, 400))
			ts.w.Move(float32(150*scale), float32(19*scale))
			ts.w.Scroll(float32(150*scale), float32(19*scale), float32(60*scale), 0)
			x, y = at(ts, "W")
			ts.w.Move(x, y)
			shot(ts, "narrow", image.Pt(300, 46))
		}
	}
}
