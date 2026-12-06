package theme

import (
	"image/color"
	"math"
	"math/rand/v2"
	"testing"
)

// inBrowser is c over bg as a browser shows it: blended as the values are, gamma-encoded.
func inBrowser(c, bg color.NRGBA) [3]float64 {
	a := float64(c.A) / 255
	mix := func(c, bg uint8) float64 { return math.Round(float64(c)*a + float64(bg)*(1-a)) }
	return [3]float64{mix(c.R, bg.R), mix(c.G, bg.G), mix(c.B, bg.B)}
}

// decode and encode are the sRGB formula: a channel value to linear light, 0 to 1, and back.
func decode(v uint8) float64 {
	x := float64(v) / 255
	if x <= 0.04045 {
		return x / 12.92
	}
	return math.Pow((x+0.055)/1.055, 2.4)
}

func encode(l float64) float64 {
	if l <= 0.0031308 {
		return 255 * 12.92 * l
	}
	return 255 * (1.055*math.Pow(l, 1/2.4) - 0.055)
}

// nearest is the channel value closest to l.
func nearest(l float64) uint8 { return uint8(math.Round(min(max(encode(l), 0), 255))) }

// inLinear is c over bg blended in linear light.
func inLinear(c, bg color.NRGBA) [3]float64 {
	a := float64(c.A) / 255
	mix := func(c, bg uint8) float64 { return encode(decode(c)*a + decode(bg)*(1-a)) }
	return [3]float64{mix(c.R, bg.R), mix(c.G, bg.G), mix(c.B, bg.B)}
}

func checkLinearBlend(t *testing.T, c, bg color.NRGBA) {
	t.Helper()
	got := ForLinearBlend(c, bg)
	want, have := inBrowser(c, bg), inLinear(got, bg)
	for i := range want {
		if math.Abs(want[i]-have[i]) > 1 {
			t.Fatalf("%v over %v: %v gives %.2f, the browser %v", c, bg, got, have, want)
		}
	}
}

func TestForLinearBlend(t *testing.T) {
	for _, tk := range []Tokens{Dark, Light} {
		for _, c := range []color.NRGBA{tk.Grid, tk.AccentSoft, RGBA(242, 54, 69, 0.45), RGBA(8, 153, 129, 0.45)} {
			checkLinearBlend(t, c, tk.Bg)
		}
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	b := func() uint8 { return uint8(rnd.IntN(256)) }
	for range 20000 {
		checkLinearBlend(t, color.NRGBA{b(), b(), b(), b()}, color.NRGBA{b(), b(), b(), 255})
	}
}

// The alpha is the lowest 8-bit one at which the browser's rounded colour can be reached exactly,
// with every channel in range: one step lower, some channel leaves it. Only where the 8-bit
// channels miss that colour is the alpha higher.
func TestForLinearBlendTakesTheLowestAlphaInRange(t *testing.T) {
	// channels are the linear values that blend to exactly want at alpha, and whether all are in range.
	channels := func(want [3]float64, bg color.NRGBA, alpha uint8) (over [3]float64, inRange bool) {
		a := float64(alpha) / 255
		inRange = true
		for i, u := range [3]uint8{bg.R, bg.G, bg.B} {
			over[i] = (decode(uint8(want[i])) - decode(u)*(1-a)) / a
			inRange = inRange && over[i] > -1e-9 && over[i] < 1+1e-9
		}
		return over, inRange
	}
	// check returns how many steps below the alpha every channel is still in range.
	check := func(c, bg color.NRGBA) (steps int) {
		t.Helper()
		got, want := ForLinearBlend(c, bg), inBrowser(c, bg)
		if got.A == 0 {
			if want != [3]float64{float64(bg.R), float64(bg.G), float64(bg.B)} {
				t.Fatalf("%v over %v became transparent", c, bg)
			}
			return 0
		}
		if _, ok := channels(want, bg, got.A); !ok {
			t.Fatalf("%v over %v: at the alpha of %v a channel is out of range", c, bg, got)
		}
		for alpha := got.A - 1; alpha > 0; alpha-- {
			over, ok := channels(want, bg, alpha)
			if !ok {
				break
			}
			steps++
			lower := color.NRGBA{nearest(over[0]), nearest(over[1]), nearest(over[2]), alpha}
			have := inLinear(lower, bg)
			if math.Round(have[0]) == want[0] && math.Round(have[1]) == want[1] && math.Round(have[2]) == want[2] {
				t.Fatalf("%v over %v: %v, but %v gives the same colour with every channel in range", c, bg, got, lower)
			}
		}
		return steps
	}
	for _, tk := range []Tokens{Dark, Light} {
		for _, c := range []color.NRGBA{tk.Grid, tk.AccentSoft, {242, 54, 69, 115}, {8, 153, 129, 115}} {
			if check(c, tk.Bg) != 0 {
				t.Errorf("%s %v: one step below the alpha of %v every channel is still in range", tk.Name, c, ForLinearBlend(c, tk.Bg))
			}
		}
	}
	rnd := rand.New(rand.NewPCG(3, 4))
	b := func() uint8 { return uint8(rnd.IntN(256)) }
	for range 20000 {
		check(color.NRGBA{b(), b(), b(), uint8(1 + rnd.IntN(254))}, color.NRGBA{b(), b(), b(), 255})
	}
}

func TestForLinearBlendEnds(t *testing.T) {
	for _, bg := range []color.NRGBA{Dark.Bg, Light.Bg, {A: 255}} {
		for _, c := range []color.NRGBA{{242, 54, 69, 255}, {A: 255}, {255, 255, 255, 255}} {
			if got := ForLinearBlend(c, bg); got != c {
				t.Errorf("opaque %v over %v became %v", c, bg, got)
			}
			c.A = 0
			if got := ForLinearBlend(c, bg); got.A != 0 {
				t.Errorf("transparent %v over %v became %v", c, bg, got)
			}
		}
	}
}
