package chart

import (
	"image/color"

	"gioui.org/font"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/theme"
)

// Theme is the chart's colours: the app's tokens, which are TradingView's, and for what wasn't measured
// there the values web/js/chart.js and Lightweight Charts' defaults fix for both themes.
type Theme struct {
	Tokens                                                 theme.Tokens
	Bg, Text, Muted, Grid, Up, Down, Accent                color.NRGBA
	Border                                                 color.NRGBA // between the plot and its scales. TradingView has no line there: the background's colour
	Legend                                                 color.NRGBA // the legend's title and labels
	Crosshair, CrosshairLabel                              color.NRGBA // the tokens'
	BaseLine                                               color.NRGBA // #b2b5be in both themes (Lightweight Charts' default)
	VolumeUp, VolumeDown                                   color.NRGBA // rgba(38,166,154,0.5), rgba(239,83,80,0.5): TradingView's volume bars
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
		Bg:     t.Bg, Text: t.Text, Muted: t.Muted, Grid: t.Grid, Up: t.Up, Down: t.Down, Accent: t.Accent,
		Border:         t.Bg,
		Legend:         t.Legend,
		Crosshair:      t.Crosshair,
		CrosshairLabel: t.CrosshairLabel,
		BaseLine:       theme.Hex("#b2b5be"),
		VolumeUp:       theme.RGBA(38, 166, 154, 0.5),
		VolumeDown:     theme.RGBA(239, 83, 80, 0.5),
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

// onBg is what to paint c with over the theme's background. The theme has the browser's colours,
// and Gio blends translucent ones in another way (see theme.ForLinearBlend).
func (t *Theme) onBg(c color.NRGBA) color.NRGBA { return theme.ForLinearBlend(c, t.Bg) }

// Dark and Light are the chart's two themes.
var Dark, Light = ThemeFor(theme.Dark), ThemeFor(theme.Light)
