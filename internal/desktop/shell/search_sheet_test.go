//go:build golden

package shell

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// TestSearchSheets writes pictures of symbol search to put next to tradingview.com's, with -golden-local: in
// both themes at 1× and 2×, a 1280 × 800 window with five results for ETH and the second one highlighted
// with Down, and the row for a text that found nothing. They are for looking at and aren't compared with
// anything.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/shell -run TestSearchSheets -golden-local
func TestSearchSheets(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheets are for looking at: run with -golden-local")
	}
	for _, name := range []string{theme.Dark.Name, theme.Light.Name} {
		for _, scale := range []int{1, 2} {
			open := func(table map[string][]Symbol) *testShell {
				js := fmt.Sprintf(`{"panes":[{"tf":"1h"}],"settings":{"theme":%q}}`, name)
				return searchShellOn(t, js, image.Pt(1280, 800).Mul(scale), float32(scale), table)
			}
			shot := func(ts *testShell, what string) {
				ts.w.Frame()
				img := goldentest.Render(t, ts.w.Ops(), image.Pt(1280, 800).Mul(scale))
				goldentest.Check(t, "testdata/golden", fmt.Sprintf("search-%s-%s-%dx", what, name, scale), img)
			}
			ts := open(map[string][]Symbol{"ETH": ethResults})
			ts.openTyped(t, "eth")
			ts.w.Press(key.NameDownArrow, 0)
			ts.w.Press(key.NameDownArrow, 0)
			shot(ts, "eth")

			ts = open(nil)
			ts.openTyped(t, "vod.l")
			shot(ts, "raw")
		}
	}
}
