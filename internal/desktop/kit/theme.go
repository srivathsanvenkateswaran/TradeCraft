// Package kit is the desktop app's widgets, with the sizes and colours of the browser UI (web/css/app.css)
// and of TradingView where that has none.
package kit

import (
	"gioui.org/font"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/theme"
)

// Theme is what every widget needs to draw itself.
type Theme struct {
	theme.Tokens
	Shaper      *text.Shaper
	Font        font.Font
	SmallWeight font.Weight // for text under 13 sp, as chart.Theme has it

	// Host is the window's, for the widgets that show something above the window: tooltips, menus. A
	// window has one theme. When it switches themes, the new one gets the old one's host.
	Host *Host
}

// NewTheme is the kit's theme for a set of tokens. shaper has the fonts of package fonts.
func NewTheme(t theme.Tokens, shaper *text.Shaper) *Theme {
	return &Theme{Tokens: t, Shaper: shaper, Font: font.Font{Typeface: fonts.Typeface}, SmallWeight: font.Normal}
}
