package chart

import (
	"image/color"
	"math"
	"reflect"
	"testing"

	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/theme/themetest"
)

// linearOf is an sRGB channel in linear light, 0 to 1.
func linearOf(v uint8) float64 {
	if x := float64(v) / 255; x > 0.04045 {
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return float64(v) / 255 / 12.92
}

// encodedOf is linear light as an sRGB channel.
func encodedOf(l float64) float64 {
	if l > 0.0031308 {
		return 255 * (1.055*math.Pow(l, 1/2.4) - 0.055)
	}
	return 255 * 12.92 * l
}

// Every translucent colour of both themes, drawn over the background in linear light as Gio does,
// is what the browser shows: the gamma-encoded values blended.
func TestTranslucentColoursMatchTheBrowser(t *testing.T) {
	for _, th := range []Theme{Dark, Light} {
		for name, c := range map[string]color.NRGBA{
			"Grid":      th.Grid,
			"up volume": th.VolumeUp, "down volume": th.VolumeDown,
			"AreaTop":      th.AreaTop,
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
				gio := encodedOf(linearOf(ch[1])*ga + linearOf(ch[2])*(1-ga))
				if math.Abs(browser-gio) > 1 {
					t.Errorf("%s %s: %v drawn as %v gives %.2f, the browser %v", th.Tokens.Name, name, c, got, gio, browser)
				}
			}
		}
	}
}

// Every row of the measurements file's "Colours" table is a token of the theme or a colour of the chart's
// own, so a row can't outlive what it describes. The chart's own have their row's values, and each that
// was measured on tradingview.com has a row.
func TestTokensAreTheMeasuredOnes(t *testing.T) {
	rows, names := themetest.Colours(t)
	tokens := reflect.TypeOf(theme.Tokens{})
	for _, name := range names {
		if _, ok := tokens.FieldByName(name); ok {
			continue // package theme's test compares these
		}
		if _, ok := reflect.TypeOf(Theme{}).FieldByName(name); !ok {
			t.Errorf("the table's row %s is neither a token nor a colour of the chart", name)
			continue
		}
		themetest.Check(t, "light "+name, reflect.ValueOf(Light).FieldByName(name).Interface(), rows[name].Light)
		themetest.Check(t, "dark "+name, reflect.ValueOf(Dark).FieldByName(name).Interface(), rows[name].Dark)
	}
	for _, name := range measuredOnChart {
		if _, ok := rows[name]; !ok {
			t.Errorf("the table has no row %s", name)
		}
	}
}

// measuredOnChart are the chart's own colours that were read on tradingview.com.
var measuredOnChart = []string{
	"VolumeUp", "VolumeDown", "BaselineMiddle", "AreaTop", "AreaBottom", "BaseTopFill1", "BaseTopFill2", "BaseBotFill1", "BaseBotFill2",
}
