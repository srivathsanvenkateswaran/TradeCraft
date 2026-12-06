package theme

import (
	"image/color"
	"math"
)

// ForLinearBlend is the colour to draw over the opaque bg with a renderer that blends in linear
// light, as Gio does, to get what a browser shows for c. Browsers blend the gamma-encoded values.
//
// The browser's result, rounded to 8 bits, can be reached exactly from a lowest alpha on: below it
// some channel would have to be less than 0 or more than 1. The colour has that alpha, rounded up
// to 8 bits, so that what else lies under it, such as a grid line, shows through. Its channels
// are rounded too, and where they then miss the result it has the next alpha at which they don't.
//
// A slightly lower alpha can still round to the result with a channel cut off at 0 or 255. Those
// aren't used: measured over other fills than bg, they were further from what Chrome shows.
func ForLinearBlend(c, bg color.NRGBA) color.NRGBA {
	if c.A == 0 || c.A == 255 {
		return c
	}
	a := float64(c.A) / 255
	under := [3]uint8{bg.R, bg.G, bg.B}
	var want [3]uint8 // what the browser shows
	least := 0.0      // below this alpha, some channel can't reach want exactly
	for i, v := range [3]uint8{c.R, c.G, c.B} {
		want[i] = uint8(math.Round(float64(v)*a + float64(under[i])*(1-a)))
		w, u := toLinear(want[i]), toLinear(under[i])
		switch {
		case w < u:
			least = max(least, (u-w)/u)
		case w > u:
			least = max(least, (w-u)/(1-u))
		}
	}
	// The channels have 8 bits, which at a low alpha can be too coarse: then take the next alpha.
	for alpha := int(math.Ceil(least * 255)); alpha < 255; alpha++ {
		if over, ok := solve(want, under, float64(alpha)/255); ok {
			return color.NRGBA{over[0], over[1], over[2], uint8(alpha)}
		}
	}
	return color.NRGBA{want[0], want[1], want[2], 255}
}

// solve finds the channels that, blended over under with alpha in linear light, round to want.
func solve(want, under [3]uint8, alpha float64) (over [3]uint8, ok bool) {
	if alpha == 0 {
		return over, want == under
	}
	for i := range over {
		rest := toLinear(under[i]) * (1 - alpha)
		over[i] = fromLinear((toLinear(want[i]) - rest) / alpha)
		if fromLinear(toLinear(over[i])*alpha+rest) != want[i] {
			return over, false
		}
	}
	return over, true
}

// toLinear decodes an sRGB channel to linear light, 0 to 1.
func toLinear(v uint8) float64 {
	x := float64(v) / 255
	if x <= 0.04045 {
		return x / 12.92
	}
	return math.Pow((x+0.055)/1.055, 2.4)
}

// fromLinear encodes linear light as the nearest sRGB channel value.
func fromLinear(l float64) uint8 {
	l = min(max(l, 0), 1)
	if l <= 0.0031308 {
		l *= 12.92
	} else {
		l = 1.055*math.Pow(l, 1/2.4) - 0.055
	}
	return uint8(math.Round(l * 255))
}
