package theme

import (
	"image/color"
	"math"
)

// ForBlendOver is the colour to draw c with, over the opaque bg and over the colours under, with a
// renderer that blends in linear light, as Gio does, so that it looks as a browser's blend of c does over
// all of them: a drawing's fill over the pane and over the candles under it, which TradingView's canvas
// tints.
//
// A browser blends the gamma-encoded values, and no colour blended in linear light gives that over every
// colour under it: the result is a straight line in what is under it, the browser's a curve. ForLinearBlend
// matches the browser over bg exactly with the least alpha it can, which over a candle leaves the candle
// almost as it was. ForBlendOver gives up a little over bg for the colours under: of every alpha and
// colour, it takes the one whose largest error in any channel, counting an error over bg three times, as
// over most of a fill's area, is the least. With nothing under, and for an opaque or transparent c, it is
// ForLinearBlend.
func ForBlendOver(c, bg color.NRGBA, under ...color.NRGBA) color.NRGBA {
	if c.A == 0 || c.A == 255 || len(under) == 0 {
		return ForLinearBlend(c, bg)
	}
	a := float64(c.A) / 255
	ch := func(c color.NRGBA, i int) uint8 { return [3]uint8{c.R, c.G, c.B}[i] }
	// The browser's result in each channel over bg and over each colour under, and those colours in
	// linear light.
	type target struct {
		want, lin, weight float64
	}
	var ts [3][]target
	for i := range 3 {
		add := func(u color.NRGBA, w float64) {
			ts[i] = append(ts[i], target{float64(ch(c, i))*a + float64(ch(u, i))*(1-a), toLinear(ch(u, i)), w})
		}
		add(bg, 3)
		for _, u := range under {
			add(u, 1)
		}
	}
	// errorOf is the weighted largest error of channel i drawn in v with alpha al.
	errorOf := func(i int, v int, al float64) float64 {
		vl, e := linearOf[v], 0.0
		for _, t := range ts[i] {
			e = math.Max(e, t.weight*math.Abs(encoded(vl*al+t.lin*(1-al))-t.want))
		}
		return e
	}
	// channel is the value of channel i that is best with alpha al, and its error. Each target's error is a
	// V in the value, so their largest has one lowest point, which a binary search finds.
	channel := func(i int, al float64) (uint8, float64) {
		lo, hi := 0, 255
		for lo < hi {
			m := (lo + hi) / 2
			if errorOf(i, m, al) <= errorOf(i, m+1, al) {
				hi = m
			} else {
				lo = m + 1
			}
		}
		return uint8(lo), errorOf(i, lo, al)
	}
	try := func(alpha int) (color.NRGBA, float64) {
		al := float64(alpha) / 255
		var v [3]uint8
		worst := 0.0
		for i := range 3 {
			var e float64
			v[i], e = channel(i, al)
			worst = math.Max(worst, e)
		}
		return color.NRGBA{v[0], v[1], v[2], uint8(alpha)}, worst
	}
	// Every fourth alpha, then the ones around the best of those.
	best, bestE := color.NRGBA{}, math.Inf(1)
	for alpha := 1; alpha < 255; alpha += 4 {
		if col, e := try(alpha); e < bestE {
			best, bestE = col, e
		}
	}
	for alpha := max(1, int(best.A)-3); alpha <= min(254, int(best.A)+3); alpha++ {
		if col, e := try(alpha); e < bestE {
			best, bestE = col, e
		}
	}
	return best
}

// linearOf is toLinear of each channel value.
var linearOf = func() [256]float64 {
	var t [256]float64
	for v := range t {
		t[v] = toLinear(uint8(v))
	}
	return t
}()
