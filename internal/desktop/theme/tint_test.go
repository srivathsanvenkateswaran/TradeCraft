package theme

import (
	"image/color"
	"math"
	"testing"
)

// The drawings' fills on TradingView (measurements 25.4, 24.6, 24.7), as the canvas blends them, over the
// measured pane (#000000, #ffffff) and the measured candles (#089981, #f23645). ForBlendOver's colour,
// blended in linear light as Gio does, is close to the canvas over the pane and over each candle, and
// closer over the candles than ForLinearBlend's, which only the pane decided: TradingView's fills tint the
// candles under them. The bounds, 13 levels of 255 over the pane and 37 over a candle, are the worst of
// these fills with ForBlendOver; no linear-light colour matches the canvas over all three.
func TestAFillTintsTheCandlesAsTheCanvasDoes(t *testing.T) {
	fills := map[string]color.NRGBA{
		"Rectangle":           RGBA(156, 39, 176, 0.2),
		"a range":             RGBA(41, 98, 255, 0.15),
		"Measure up":          RGBA(41, 98, 255, 0.2),
		"Measure down":        RGBA(247, 82, 95, 0.2),
		"Zoom in's box":       RGBA(41, 98, 255, 0.3),
		"Zoom in's outline":   RGBA(41, 98, 255, 0.8),
		"Parallel channel":    RGBA(41, 98, 255, 0.2),
		"a position's stop":   RGBA(242, 54, 69, 0.2),
		"a position's profit": RGBA(8, 153, 129, 0.2),
	}
	candles := []color.NRGBA{Hex("#089981"), Hex("#f23645")}
	for _, pane := range []color.NRGBA{Hex("#000000"), Hex("#ffffff")} {
		for name, fill := range fills {
			got := ForBlendOver(fill, pane, candles...)
			worst := func(c color.NRGBA, under color.NRGBA) float64 {
				want, have := inBrowser(fill, under), inLinear(c, under)
				e := 0.0
				for i := range want {
					e = math.Max(e, math.Abs(want[i]-have[i]))
				}
				return e
			}
			overPane := worst(got, pane)
			overCandles, before := 0.0, 0.0
			for _, u := range candles {
				overCandles = math.Max(overCandles, worst(got, u))
				before = math.Max(before, worst(ForLinearBlend(fill, pane), u))
			}
			t.Logf("%s over %v: %v, %.1f off over the pane and %.1f over the candles (ForLinearBlend %.1f)", name, pane, got, overPane, overCandles, before)
			if overPane > 13 || overCandles > 37 {
				t.Errorf("%s over %v: %v is %.1f off over the pane and %.1f over the candles", name, pane, got, overPane, overCandles)
			}
			if overCandles > before {
				t.Errorf("%s over %v: %.1f off over the candles, ForLinearBlend %.1f", name, pane, overCandles, before)
			}
		}
	}
}

// Without anything under it but the pane, and for an opaque or transparent colour, it is ForLinearBlend.
func TestForBlendOverWithNothingUnder(t *testing.T) {
	bg := Hex("#000000")
	for _, c := range []color.NRGBA{RGBA(156, 39, 176, 0.2), Hex("#2962ff"), {}} {
		if got, want := ForBlendOver(c, bg), ForLinearBlend(c, bg); got != want {
			t.Errorf("%v alone: %v, want %v", c, got, want)
		}
	}
	if got := ForBlendOver(Hex("#2962ff"), bg, Hex("#089981")); got != Hex("#2962ff") {
		t.Errorf("an opaque colour: %v", got)
	}
}
