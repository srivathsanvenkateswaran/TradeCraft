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
	return forResult(gradientAt(c, c, 0, bg), bg)
}

// gradientAt is what a browser shows at t, 0 to 1, of a gradient from c0 to c1 over the opaque bg. It
// interpolates and blends the gamma-encoded values.
func gradientAt(c0, c1 color.NRGBA, t float64, bg color.NRGBA) [3]uint8 {
	mix := func(a, b uint8) float64 { return float64(a)*(1-t) + float64(b)*t }
	a := mix(c0.A, c1.A) / 255
	over := func(c float64, under uint8) uint8 { return uint8(math.Round(c*a + float64(under)*(1-a))) }
	return [3]uint8{over(mix(c0.R, c1.R), bg.R), over(mix(c0.G, c1.G), bg.G), over(mix(c0.B, c1.B), bg.B)}
}

// forResult is the colour that gives want when it is blended over the opaque bg in linear light,
// with the alpha that ForLinearBlend describes.
func forResult(want [3]uint8, bg color.NRGBA) color.NRGBA {
	under := [3]uint8{bg.R, bg.G, bg.B}
	least := 0.0 // below this alpha, some channel can't reach want exactly
	for i := range want {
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

// Band is part of a vertical gradient: the pixel rows From to To-1. First is the colour at the
// centre of the first row and Last at the centre of the last one.
type Band struct {
	From, To    int
	First, Last color.NRGBA
}

// bandError is how far, of 255, the middle of a band may be from the browser's colour before the
// band is split. The rounding of its ends comes on top of that.
const bandError = 0.3

// GradientBands appends the rows from to to-1 of a vertical gradient to dst. It goes from c0 at y0
// to c1 at y1, which don't have to be whole rows, over the opaque bg.
//
// ForLinearBlend on its own makes only the ends of a gradient right. A renderer that also
// interpolates in linear light, as Gio does, is too light between them. So the gradient is cut
// into bands that are short enough for the difference not to show, with the right colour at both
// ends of each. The bands start and end on whole rows and don't share any, so nothing is blended
// twice where they meet.
func GradientBands(dst []Band, y0, y1 float64, c0, c1, bg color.NRGBA, from, to int) []Band {
	if from >= to {
		return dst
	}
	at := func(row int) [3]uint8 {
		return gradientAt(c0, c1, min(max((float64(row)+0.5-y0)/(y1-y0), 0), 1), bg)
	}
	first, last := at(from), at(to-1)
	if to-from > 2 {
		for i := range first {
			middle := encoded((toLinear(first[i]) + toLinear(last[i])) / 2)
			if middle-(float64(first[i])+float64(last[i]))/2 > bandError {
				cut := from + (to-from)/2
				dst = GradientBands(dst, y0, y1, c0, c1, bg, from, cut)
				return GradientBands(dst, y0, y1, c0, c1, bg, cut, to)
			}
		}
	}
	return append(dst, Band{from, to, forResult(first, bg), forResult(last, bg)})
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
func fromLinear(l float64) uint8 { return uint8(math.Round(encoded(l))) }

// encoded is linear light as an sRGB channel value that isn't rounded.
func encoded(l float64) float64 {
	l = min(max(l, 0), 1)
	if l <= 0.0031308 {
		return 255 * 12.92 * l
	}
	return 255 * (1.055*math.Pow(l, 1/2.4) - 0.055)
}
