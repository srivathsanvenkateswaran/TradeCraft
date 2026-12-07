// Package theme holds the colour tokens of web/css/app.css, so the desktop app and the browser
// UI share one look, and those of TradingView's menus and tooltips. It imports nothing from Gio.
package theme

import (
	"image/color"
	"math"
	"strings"
)

// Tokens is one theme's custom properties from app.css, by the same names.
type Tokens struct {
	Name                                                                                             string // "dark" or "light", as settings.theme
	Bg, Panel, Panel2, Border, Text, Muted, Accent, AccentSoft, Up, Down, Hover, Grid, Input, Scroll color.NRGBA

	// Not in app.css: menus and flyouts, a toggle that is on or the picked row of a menu, and tooltips.
	MenuBg, ToggleOnBg, ToggleOnText, TooltipBg, TooltipText color.NRGBA

	Scrim color.NRGBA // over the window under a dialog: TradingView's --color-other-modal-background

	ShadowAlpha float64 // of --shadow's black, 0 to 1
}

// Dark and Light are the [data-theme] blocks of web/css/app.css. The light theme's other colours are
// TradingView's. The dark theme's are stand-ins until TradingView's are sampled.
var (
	Dark = Tokens{
		Name: "dark", Bg: Hex("#131722"), Panel: Hex("#1e222d"), Panel2: Hex("#2a2e39"), Border: Hex("#2a2e39"),
		Text: Hex("#d1d4dc"), Muted: Hex("#787b86"), Accent: Hex("#2962ff"), AccentSoft: RGBA(41, 98, 255, 0.18),
		Up: Hex("#089981"), Down: Hex("#f23645"), Hover: Hex("#2a2e39"), Grid: RGBA(42, 46, 57, 0.6),
		Input: Hex("#131722"), Scroll: Hex("#363a45"),
		MenuBg: Hex("#1e222d"), ToggleOnBg: Hex("#d1d4dc"), ToggleOnText: Hex("#131722"),
		TooltipBg: Hex("#363a45"), TooltipText: Hex("#d1d4dc"), ShadowAlpha: 0.45,
		Scrim: RGBA(26, 26, 26, 0.4),
	}
	Light = Tokens{
		Name: "light", Bg: Hex("#ffffff"), Panel: Hex("#f8f9fd"), Panel2: Hex("#eef0f6"), Border: Hex("#e0e3eb"),
		Text: Hex("#131722"), Muted: Hex("#6a6d78"), Accent: Hex("#2962ff"), AccentSoft: RGBA(41, 98, 255, 0.12),
		Up: Hex("#089981"), Down: Hex("#f23645"), Hover: Hex("#eef0f6"), Grid: RGBA(224, 227, 235, 0.7),
		Input: Hex("#ffffff"), Scroll: Hex("#c9cdd6"),
		MenuBg: Hex("#ffffff"), ToggleOnBg: Hex("#131722"), ToggleOnText: Hex("#ffffff"),
		TooltipBg: Hex("#131722"), TooltipText: Hex("#ffffff"), ShadowAlpha: 0.15,
		Scrim: RGBA(209, 209, 209, 0.3),
	}
)

// ByName returns the theme called name ("dark" or "light").
func ByName(name string) (Tokens, bool) {
	switch name {
	case "dark":
		return Dark, true
	case "light":
		return Light, true
	}
	return Tokens{}, false
}

// Hex parses #rrggbb or #rrggbbaa.
func Hex(s string) color.NRGBA {
	s = strings.TrimPrefix(s, "#")
	var v [4]uint8
	v[3] = 255
	for i := 0; i+1 < len(s) && i < 8; i += 2 {
		var b uint8
		for _, c := range s[i : i+2] {
			b <<= 4
			switch {
			case c >= '0' && c <= '9':
				b |= uint8(c - '0')
			case c >= 'a' && c <= 'f':
				b |= uint8(c - 'a' + 10)
			case c >= 'A' && c <= 'F':
				b |= uint8(c - 'A' + 10)
			}
		}
		v[i/2] = b
	}
	return color.NRGBA{v[0], v[1], v[2], v[3]}
}

// RGBA is CSS rgba(r, g, b, a): the alpha, 0 to 1, rounded to the nearest of 255.
func RGBA(r, g, b uint8, a float64) color.NRGBA {
	return color.NRGBA{r, g, b, uint8(math.Round(math.Min(math.Max(a, 0), 1) * 255))}
}
