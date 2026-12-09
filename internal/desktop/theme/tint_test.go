package theme

import (
	"image/color"
	"math"
	"testing"
)

// A translucent fill drawn with ForLinearBlend over the pane, then with ForLinearBlendOn over a candle under
// it, shows what the canvas does over both: the drawings' fills (measurements 25.4, 24.6, 24.7) over the
// measured panes #000000 and #ffffff and the measured candles #089981 and #f23645, within one level of 255.
func TestAFillOverACandleIsTheCanvas(t *testing.T) {
	fills := []color.NRGBA{
		RGBA(156, 39, 176, 0.2), RGBA(41, 98, 255, 0.15), RGBA(41, 98, 255, 0.2), RGBA(247, 82, 95, 0.2),
		RGBA(41, 98, 255, 0.3), RGBA(41, 98, 255, 0.8), RGBA(242, 54, 69, 0.2), RGBA(8, 153, 129, 0.2),
	}
	for _, pane := range []color.NRGBA{Hex("#000000"), Hex("#ffffff")} {
		for _, fill := range fills {
			first := ForLinearBlend(fill, pane)
			if got, want := inLinear(first, pane), inBrowser(fill, pane); !near3(got, want, 0.5) {
				t.Errorf("%v over the pane %v: %v, want %v", fill, pane, got, want)
			}
			for _, candle := range []color.NRGBA{Hex("#089981"), Hex("#f23645")} {
				drawn := nearest3(inLinear(first, candle))
				second := ForLinearBlendOn(fill, pane, candle)
				got := inLinear(second, drawn)
				if want := inBrowser(fill, candle); !near3(got, want, 1) {
					t.Errorf("%v over the candle %v on %v: %v (second paint %v), want %v", fill, candle, pane, got, second, want)
				}
			}
		}
	}
}

// Over the pane itself ForLinearBlendOn paints nothing.
func TestForLinearBlendOnThePane(t *testing.T) {
	fill, pane := RGBA(156, 39, 176, 0.2), Hex("#000000")
	if got := ForLinearBlendOn(fill, pane, pane); got.A != 0 {
		t.Errorf("over the pane: %v", got)
	}
}

func near3(a, b [3]float64, tol float64) bool {
	for i := range a {
		if math.Abs(math.Round(a[i])-b[i]) > tol {
			return false
		}
	}
	return true
}

// nearest3 is c as the 8-bit colour a renderer stores.
func nearest3(c [3]float64) color.NRGBA {
	r := func(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 255))) }
	return color.NRGBA{r(c[0]), r(c[1]), r(c[2]), 255}
}

// InBrowser is c over the opaque bg as a browser shows it, opaque.
func TestInBrowser(t *testing.T) {
	c, bg := RGBA(38, 166, 154, 0.5), Hex("#000000")
	want := inBrowser(c, bg)
	if got := InBrowser(c, bg); got.A != 255 || float64(got.R) != want[0] || float64(got.G) != want[1] || float64(got.B) != want[2] {
		t.Errorf("InBrowser is %v, want %v", got, want)
	}
}
