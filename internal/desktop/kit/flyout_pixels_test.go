//go:build golden

package kit

import (
	"image"
	"image/color"
	"testing"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// The drawing column's flyouts and menus (ToolCard) have corners of 10 dp and, in the dark theme, the fill
// tradingview.com's glass shows over the chart (the comparison of 2026-12-09); other menus, flyout or not,
// keep 6 dp and MenuBg.
func TestFlyoutCardPixels(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, kind := range []string{"flyout", "beside", "menu", "other flyout"} {
			m := &Menu{Flyout: kind == "flyout" || kind == "other flyout", Beside: kind == "beside", ToolCard: kind == "flyout" || kind == "beside",
				Items: []MenuItem{{Label: "Trendline"}, {Label: "Ray"}}}
			w := newMenuWindow(t, 1, m)
			w.th = NewTheme(tokens, shaper)
			w.th.Host = w.h
			w.open()
			card := m.popup.Rect()
			img := goldentest.Render(t, w.Ops(), image.Pt(600, 400))
			px := func(x, y int) color.NRGBA {
				c := img.RGBAAt(x, y)
				return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
			}
			fill, radius := w.th.MenuBg, 6
			if m.ToolCard {
				fill, radius = w.th.FlyoutBg, 10
			}
			if got := px(card.Min.X+card.Dx()/2, card.Max.Y-3); !sameColour(got, fill) {
				t.Errorf("%s %s: the card's fill is %v, want %v", tokens.Name, kind, got, fill)
			}
			// The pixel 2 in from the bottom left corner both ways: inside a corner of 6, outside one of 10.
			inside := px(card.Min.X+2, card.Max.Y-3) == px(card.Min.X+card.Dx()/2, card.Max.Y-3)
			// The dark card's line of 1 dp runs round the corner there: the light one, without it, shows the
			// corner alone.
			if want := radius == 6; tokens.Name == "light" && inside != want {
				t.Errorf("%s %s: the corner's pixel is the card's %v, want %v for a radius of %d", tokens.Name, kind, inside, want, radius)
			}
		}
	}
}
