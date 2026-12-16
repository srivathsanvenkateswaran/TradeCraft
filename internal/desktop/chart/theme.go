package chart

import (
	"image/color"

	"gioui.org/font"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/theme"
)

// Theme is the chart's colours: the app's tokens and the chart's own, all as measured on tradingview.com
// (the "Colours" table of the measurements file). There is no
// colour for a line between the plot and its scales: TradingView draws none.
type Theme struct {
	Tokens                                  theme.Tokens
	Bg, Text, Muted, Grid, Up, Down, Accent color.NRGBA
	Legend                                  color.NRGBA // the legend's title and labels
	Crosshair, CrosshairLabel               color.NRGBA // the tokens'
	// The dotted line in the middle of a Baseline chart: #8c8c8c in both themes, as measured.
	BaselineMiddle color.NRGBA
	// The line at the price that Percent and Indexed measure from: #636363 and #b8b8b8, as measured on
	// TradingView's embed widget.
	PercentBase color.NRGBA
	// PaneSeparator is the line between two panes: TradingView's page colour, #222222 and #ebebeb, as measured.
	PaneSeparator        color.NRGBA
	LoadingDots          color.NRGBA // the legend's loading dots: TradingView's --color-default-gray, the tokens' Muted
	VolumeUp, VolumeDown color.NRGBA // rgba(38,166,154,0.5), rgba(239,83,80,0.5): TradingView's volume bars
	AreaTop, AreaBottom  color.NRGBA // Accent at 0.28 at the plot's top and at 0 at its bottom
	// A baseline chart's fills, as measured: Up at 0.28 a plot's height above the base and at 0.05 at the
	// base, Down at 0.05 at the base and at 0.28 a plot's height below it.
	BaseTopFill1, BaseTopFill2, BaseBotFill1, BaseBotFill2 color.NRGBA
	// The legend's indicator rows, as measured on tradingview.com (measurements file, section 7.1).
	LegendArgs   color.NRGBA // an indicator's inputs after its name: #8c8c8c and #636363
	LegendOff    color.NRGBA // the name and inputs of a hidden indicator: #555555 and #b8b8b8
	LegendBorder color.NRGBA // around the row under the pointer and around the collapse button: #303030 and #dbdbdb
	// LegendButtonHover and LegendButtonDown are under a row's button with the pointer on it and while it
	// is pressed: #222222 and #303030 in the dark theme, #f2f2f2 and #ebebeb in the light one.
	LegendButtonHover, LegendButtonDown color.NRGBA
	// LegendVeil is behind a row's text and LegendToggle is the collapse button's fill: TradingView's pane
	// colour at 50% and at 80%. Gio blends in linear light, so the alphas here are the ones that give about
	// what a browser shows for those over a line or a candle; over the background itself any alpha does.
	LegendVeil, LegendToggle color.NRGBA
	// LegendToggleHover is over the collapse button under the pointer: rgba(184,184,184,0.2) and
	// rgba(99,99,99,0.15), and its arrow is then LegendToggleArrow: #f2f2f2 and #000000.
	LegendToggleHover, LegendToggleArrow color.NRGBA
	LegendNote                           color.NRGBA // the provider's notes: #f7a600, the browser version's
	// The A and L buttons on the price axis, off: the letter, #dbdbdb and #000000, and the line around it,
	// #464646 and #ebebeb. The other states are the tokens' and the legend buttons' (scalebuttons.go).
	ScaleButtonText, ScaleButtonBorder color.NRGBA
	// The navigation buttons (30.8, 30.12): NavButton #222222 and #fff, NavButtonHover under the pointer, the same
	// #222222 in the dark theme and #f2f2f2 in the light one, NavIcon #b8b8b8 and #000, and the shadow's black at
	// NavShadow, 0.4 and 0.2.
	NavButton, NavButtonHover, NavIcon color.NRGBA
	NavShadow                          float64
	// PlusHover is the crosshair's plus button under the pointer: #636363 and #555555 (30.12).
	PlusHover color.NRGBA
	// SessionPre and SessionPost are behind the bars before the open and after the close (sessionshade.go):
	// tradingview.com's #ff9800 and #2962ff at 8% in both themes (measurements 48).
	SessionPre, SessionPost color.NRGBA
	Font                    font.Font
	SmallWeight             font.Weight // weight for text under 13 sp, except the time axis' bold marks; font.Normal by default
}

// ThemeFor builds the chart theme for a set of tokens. The fills of Area and Baseline are the tokens'
// Accent, Up and Down at the alphas measured on tradingview.com.
func ThemeFor(t theme.Tokens) Theme {
	with := func(c color.NRGBA, a float64) color.NRGBA { return theme.RGBA(c.R, c.G, c.B, a) }
	pick := func(dark, light color.NRGBA) color.NRGBA {
		if t.Name == theme.Dark.Name {
			return dark
		}
		return light
	}
	return Theme{
		Tokens: t,
		Bg:     t.Bg, Text: t.Text, Muted: t.Muted, Grid: t.Grid, Up: t.Up, Down: t.Down, Accent: t.Accent,
		Legend:            t.Legend,
		Crosshair:         t.Crosshair,
		CrosshairLabel:    t.CrosshairLabel,
		BaselineMiddle:    theme.Hex("#8c8c8c"),
		PercentBase:       pick(theme.Hex("#636363"), theme.Hex("#b8b8b8")),
		PaneSeparator:     t.Page,
		SessionPre:        color.NRGBA{0xff, 0x98, 0x00, 0x14},
		SessionPost:       color.NRGBA{0x29, 0x62, 0xff, 0x14},
		LoadingDots:       t.Muted,
		VolumeUp:          theme.RGBA(38, 166, 154, 0.5),
		VolumeDown:        theme.RGBA(239, 83, 80, 0.5),
		AreaTop:           with(t.Accent, 0.28),
		AreaBottom:        with(t.Accent, 0),
		BaseTopFill1:      with(t.Up, 0.28),
		BaseTopFill2:      with(t.Up, 0.05),
		BaseBotFill1:      with(t.Down, 0.05),
		BaseBotFill2:      with(t.Down, 0.28),
		LegendArgs:        pick(theme.Hex("#8c8c8c"), theme.Hex("#636363")),
		LegendOff:         pick(theme.Hex("#555555"), theme.Hex("#b8b8b8")),
		LegendBorder:      pick(theme.Hex("#303030"), theme.Hex("#dbdbdb")),
		LegendButtonHover: pick(theme.Hex("#222222"), theme.Hex("#f2f2f2")),
		LegendButtonDown:  pick(theme.Hex("#303030"), theme.Hex("#ebebeb")),
		LegendVeil:        pick(with(t.Bg, 0.78), with(t.Bg, 0.38)),
		LegendToggle:      pick(with(t.Bg, 0.97), with(t.Bg, 0.72)),
		LegendToggleHover: theme.ForLinearBlend(pick(theme.RGBA(184, 184, 184, 0.2), theme.RGBA(99, 99, 99, 0.15)), t.Bg),
		LegendToggleArrow: pick(theme.Hex("#f2f2f2"), theme.Hex("#000000")),
		LegendNote:        theme.Hex("#f7a600"),
		ScaleButtonText:   pick(theme.Hex("#dbdbdb"), theme.Hex("#000000")),
		ScaleButtonBorder: pick(theme.Hex("#464646"), theme.Hex("#ebebeb")),
		NavButton:         pick(theme.Hex("#222222"), theme.Hex("#ffffff")),
		NavButtonHover:    pick(theme.Hex("#222222"), theme.Hex("#f2f2f2")),
		PlusHover:         pick(theme.Hex("#636363"), theme.Hex("#555555")),
		NavIcon:           pick(theme.Hex("#b8b8b8"), theme.Hex("#000000")),
		NavShadow:         map[bool]float64{true: 0.4, false: 0.2}[t.Name == theme.Dark.Name],
		Font:              font.Font{Typeface: fonts.Typeface},
		SmallWeight:       font.Normal,
	}
}

// onBg is what to paint c with over the theme's background. The theme has the browser's colours,
// and Gio blends translucent ones in another way (see theme.ForLinearBlend).
func (t *Theme) onBg(c color.NRGBA) color.NRGBA { return theme.ForLinearBlend(c, t.Bg) }

// Dark and Light are the chart's two themes.
var Dark, Light = ThemeFor(theme.Dark), ThemeFor(theme.Light)
