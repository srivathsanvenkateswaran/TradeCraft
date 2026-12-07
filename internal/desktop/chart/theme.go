package chart

import (
	"image/color"

	"gioui.org/font"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/theme"
)

// Theme is the chart's colours: the app's tokens, plus the values web/js/chart.js and
// Lightweight Charts' defaults fix for both themes.
type Theme struct {
	Tokens                                                 theme.Tokens
	Bg, Text, Muted, Border, Grid, Up, Down, Accent        color.NRGBA
	Crosshair, CrosshairLabel                              color.NRGBA // #9598a1, #131722 in both themes (Lightweight Charts' defaults)
	PercentBase                                            color.NRGBA // the line at the price that Percent and Indexed measure from: #b2b5be in both themes (Lightweight Charts' default)
	BaselineMiddle                                         color.NRGBA // the dotted line in the middle of a Baseline chart: #8c8c8c in both themes, as on TradingView
	LoadingDots                                            color.NRGBA // the legend's loading dots: TradingView's --color-default-gray, #8c8c8c dark and #707070 light
	VolumeAlpha                                            uint8       // 0x73
	AreaTop, AreaBottom                                    color.NRGBA // rgba(41,98,255,0.35), rgba(41,98,255,0.02)
	BaseTopFill1, BaseTopFill2, BaseBotFill1, BaseBotFill2 color.NRGBA // rgba(8,153,129,0.25), (…,0.02), rgba(242,54,69,0.02), (…,0.25)
	Font                                                   font.Font
	SmallWeight                                            font.Weight // weight for text under 13 sp, except the time axis' bold marks; font.Normal by default
}

// ThemeFor builds the chart theme for a set of tokens.
func ThemeFor(t theme.Tokens) Theme {
	up, down := theme.RGBA(8, 153, 129, 0), theme.RGBA(242, 54, 69, 0)
	with := func(c color.NRGBA, a float64) color.NRGBA { return theme.RGBA(c.R, c.G, c.B, a) }
	return Theme{
		Tokens: t,
		Bg:     t.Bg, Text: t.Text, Muted: t.Muted, Border: t.Border, Grid: t.Grid, Up: t.Up, Down: t.Down, Accent: t.Accent,
		Crosshair:      theme.Hex("#9598a1"),
		CrosshairLabel: theme.Hex("#131722"),
		PercentBase:    theme.Hex("#b2b5be"),
		BaselineMiddle: theme.Hex("#8c8c8c"),
		LoadingDots:    loadingDotsColour(t),
		VolumeAlpha:    0x73,
		AreaTop:        theme.RGBA(41, 98, 255, 0.35),
		AreaBottom:     theme.RGBA(41, 98, 255, 0.02),
		BaseTopFill1:   with(up, 0.25),
		BaseTopFill2:   with(up, 0.02),
		BaseBotFill1:   with(down, 0.02),
		BaseBotFill2:   with(down, 0.25),
		Font:           font.Font{Typeface: fonts.Typeface},
		SmallWeight:    font.Normal,
	}
}

// loadingDotsColour is the colour of the legend's loading dots in the theme (measurements file, section 14.3).
func loadingDotsColour(t theme.Tokens) color.NRGBA {
	if t.Name == "light" {
		return theme.Hex("#707070")
	}
	return theme.Hex("#8c8c8c")
}

// onBg is what to paint c with over the theme's background. The theme has the browser's colours,
// and Gio blends translucent ones in another way (see theme.ForLinearBlend).
func (t *Theme) onBg(c color.NRGBA) color.NRGBA { return theme.ForLinearBlend(c, t.Bg) }

// Dark and Light are the chart's two themes.
var Dark, Light = ThemeFor(theme.Dark), ThemeFor(theme.Light)
