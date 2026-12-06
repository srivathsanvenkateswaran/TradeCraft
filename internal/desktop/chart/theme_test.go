package chart

import (
	"image/color"
	"math"
	"testing"
)

// Every translucent colour of both themes, drawn over the background in linear light as Gio does,
// is what the browser shows: the gamma-encoded values blended.
func TestTranslucentColoursMatchTheBrowser(t *testing.T) {
	decode := func(v uint8) float64 {
		if x := float64(v) / 255; x > 0.04045 {
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return float64(v) / 255 / 12.92
	}
	encode := func(l float64) float64 {
		if l > 0.0031308 {
			return 255 * (1.055*math.Pow(l, 1/2.4) - 0.055)
		}
		return 255 * 12.92 * l
	}
	for _, th := range []Theme{Dark, Light} {
		for name, c := range map[string]color.NRGBA{
			"Grid": th.Grid, "AccentSoft": th.Tokens.AccentSoft,
			"up volume": withAlpha(th.Up, th.VolumeAlpha), "down volume": withAlpha(th.Down, th.VolumeAlpha),
			"AreaTop": th.AreaTop, "AreaBottom": th.AreaBottom,
			"BaseTopFill1": th.BaseTopFill1, "BaseTopFill2": th.BaseTopFill2,
			"BaseBotFill1": th.BaseBotFill1, "BaseBotFill2": th.BaseBotFill2,
		} {
			if c.A == 0 || c.A == 255 {
				t.Errorf("%s %s isn't translucent: %v", th.Tokens.Name, name, c)
			}
			got := th.onBg(c)
			for _, ch := range [][3]uint8{{c.R, got.R, th.Bg.R}, {c.G, got.G, th.Bg.G}, {c.B, got.B, th.Bg.B}} {
				a, ga := float64(c.A)/255, float64(got.A)/255
				browser := math.Round(float64(ch[0])*a + float64(ch[2])*(1-a))
				gio := encode(decode(ch[1])*ga + decode(ch[2])*(1-ga))
				if math.Abs(browser-gio) > 1 {
					t.Errorf("%s %s: %v drawn as %v gives %.2f, the browser %v", th.Tokens.Name, name, c, got, gio, browser)
				}
			}
		}
	}
}
