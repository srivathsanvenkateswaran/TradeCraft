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

// inLinear is c over bg blended in linear light, with the sRGB formula.
func inLinear(c, bg color.NRGBA) [3]float64 {
	a := float64(c.A) / 255
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	mix := func(c, bg uint8) float64 {
		l := lin(c)*a + lin(bg)*(1-a)
		if l <= 0.0031308 {
			return 255 * 12.92 * l
		}
		return 255 * (1.055*math.Pow(l, 1/2.4) - 0.055)
	}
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

// Red volume on white can't keep its alpha of 115: no green value is dark enough. 1 - linear(164)
// = 0.629 of the white has to go, which is 161 of 255. On dark the alpha can be lower than 115.
func TestForLinearBlendTakesTheSmallestAlpha(t *testing.T) {
	down := color.NRGBA{242, 54, 69, 115}
	if got := ForLinearBlend(down, Light.Bg); got.A != 161 {
		t.Errorf("on white %v, want alpha 161", got)
	}
	if got := ForLinearBlend(down, Dark.Bg); got.A != 47 {
		t.Errorf("on dark %v, want alpha 47", got)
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
