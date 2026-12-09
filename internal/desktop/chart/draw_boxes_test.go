package chart

import (
	"testing"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
)

// A translucent fill is drawn in the colour that looks, over the pane, as the browser's blend of it does: a
// Rectangle's purple at 0.2 is TradingView's shade, not Gio's lighter linear blend. An opaque one is as it is.
func TestAFillIsBlendedAsABrowserDoes(t *testing.T) {
	translucent := withAlpha(red, 51)
	c := sceneChart(t, 1, func(out *drawings.Scene) {
		out.Fills = append(out.Fills,
			drawings.Fill{P: []drawings.Pt{{X: 100, Y: 100}, {X: 200, Y: 100}, {X: 200, Y: 200}}, Color: translucent},
			drawings.Fill{P: []drawings.Pt{{X: 300, Y: 100}, {X: 400, Y: 100}, {X: 400, Y: 200}}, Color: red})
	})
	fills := shapesOf(c, shapeFill)
	if len(fills) != 2 {
		t.Fatalf("%d fills", len(fills))
	}
	if want := theme.ForLinearBlend(translucent, c.Theme.Bg); fills[0].col != want || want == translucent {
		t.Errorf("the translucent fill is %v, want %v", fills[0].col, want)
	}
	if fills[1].col != red {
		t.Errorf("the opaque fill is %v", fills[1].col)
	}
}
