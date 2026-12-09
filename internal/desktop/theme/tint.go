package theme

import (
	"image/color"
	"math"
)

// ForLinearBlendOn is the colour to draw over under, after ForLinearBlend(c, bg) was drawn over it, with a
// renderer that blends in linear light, so that under shows what a browser shows for c over it: a
// drawing's fill over a candle, which TradingView's canvas tints (measurements 30.11, Measure and a selected
// drawing). One colour can't be exact over bg and over other colours at once, as a browser blends the
// gamma-encoded values; the fill is drawn exact over bg, and then this colour over the parts of it that are
// on under. It has alpha 0 where nothing is to change, as over bg itself.
func ForLinearBlendOn(c, bg, under color.NRGBA) color.NRGBA {
	if c.A == 0 {
		return color.NRGBA{}
	}
	first := ForLinearBlend(c, bg)
	a := float64(first.A) / 255
	ch := func(c color.NRGBA) [3]uint8 { return [3]uint8{c.R, c.G, c.B} }
	f, u := ch(first), ch(under)
	var drawn [3]uint8 // what the first paint left over under, as the renderer stores it
	for i := range drawn {
		drawn[i] = uint8(math.Round(encoded(toLinear(f[i])*a + toLinear(u[i])*(1-a))))
	}
	return forResult(gradientAt(c, c, 0, under), color.NRGBA{drawn[0], drawn[1], drawn[2], 255})
}

// InBrowser is c over the opaque bg as a browser shows it, opaque: what ForLinearBlend(c, bg) draws there.
func InBrowser(c, bg color.NRGBA) color.NRGBA {
	v := gradientAt(c, c, 0, bg)
	return color.NRGBA{v[0], v[1], v[2], 255}
}
