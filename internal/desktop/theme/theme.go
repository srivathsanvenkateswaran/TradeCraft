// Package theme holds the desktop app's colours: TradingView's, as measured on tradingview.com and written
// down in docs/superpowers/specs/tradingview-ui-measurements.md. The browser UI (web/css/app.css) keeps
// its own. It imports nothing from Gio.
package theme

import (
	"image/color"
	"math"
	"strings"
)

// Tokens is one theme's colours. Each is a row of the "Colours" table of the measurements file, which says
// where on tradingview.com it was read.
type Tokens struct {
	Name string // "dark" or "light", as settings.theme

	Bg     color.NRGBA // the chart, the bars and the panels
	Page   color.NRGBA // behind the panels: the gaps between them
	Panel  color.NRGBA // a dialog's card
	Panel2 color.NRGBA // a raised surface inside a card
	Border color.NRGBA // separators, and the line around a field or a select

	Text, Muted color.NRGBA
	Strong      color.NRGBA // an outlined button's label and line

	Accent     color.NRGBA // the focus ring, links, a bar button that is on
	AccentSoft color.NRGBA // the fill of the selected one of a row of choices
	Up, Down   color.NRGBA
	OnDanger   color.NRGBA // a danger button's label on its fill of Down
	Warning    color.NRGBA // an alert's edge
	Hover      color.NRGBA // under the pointer: bar buttons, menu and list rows
	Grid       color.NRGBA // the chart's grid lines
	Scroll     color.NRGBA // a scrollbar's thumb
	Selection  color.NRGBA // selected text
	// RowSelected is a watchlist row that is selected, as the row being dragged is, and DropRing the fill
	// inside the ring at the end of the line that marks where a dragged row would go.
	RowSelected, DropRing color.NRGBA

	MenuBg, MenuEdge color.NRGBA // a menu's card and the line around it
	DialogEdge       color.NRGBA // the line around a dialog's card

	// The inverted fill: a toggle that is on, the picked row of a menu, a dialog's main button, the line
	// under the selected tab.
	ToggleOnBg, ToggleOnText color.NRGBA
	PrimaryHover             color.NRGBA // the main button under the pointer, an outlined one while pressed
	TabTrack                 color.NRGBA // the line under a row of underlined tabs

	// The star at the right of a menu's row: its box under the pointer, and that box on the picked row.
	StarHover, StarHoverOn color.NRGBA
	// A switch: its track while it is off, and its thumb. On, the track is ToggleOnBg.
	SwitchOff, SwitchThumb color.NRGBA

	DisabledBg, DisabledText color.NRGBA // a filled button that is disabled

	// A text field's line while the pointer is on it, and the fill of one of a number field's two step
	// buttons under the pointer.
	FieldHover, StepHover color.NRGBA
	// The line around a colour button, which is also the ring around a swatch of the colour popup under
	// the pointer, and the ring around the popup's current colour.
	SwatchEdge, SwatchRing color.NRGBA

	TooltipBg, TooltipText color.NRGBA
	TooltipKey             color.NRGBA // a key's box in a tooltip, and the line before the keys

	// FlyoutBg is the card of the drawing column's flyouts and menus.
	FlyoutBg color.NRGBA

	// ToolChevron is the chevron on the strip at the right of a drawing-column button, which opens its
	// flyout or its menu.
	ToolChevron color.NRGBA
	// FloatingBg is the card of the selected drawing's toolbar, and Grip the dots of the grip at its left
	// (measurements 25.2).
	FloatingBg, Grip color.NRGBA

	Scrim color.NRGBA // over the window under a dialog

	Legend                    color.NRGBA // the chart legend's title and labels
	Crosshair, CrosshairLabel color.NRGBA // the chart's crosshair lines, and the fill of its labels on the scales

	// A card's shadow is two of black: one 9 dp wide and 3 dp down, and one 2 dp wide around the card.
	// These are their alphas, 0 to 1.
	ShadowAlpha, ShadowEdgeAlpha float64
}

// Dark and Light are tradingview.com's two themes.
var (
	Dark = Tokens{
		Name: "dark", Bg: Hex("#000000"), Page: Hex("#222222"), Panel: Hex("#101010"), Panel2: Hex("#222222"),
		Border: Hex("#303030"), Text: Hex("#b8b8b8"), Muted: Hex("#8c8c8c"), Strong: Hex("#ffffff"),
		Accent: Hex("#2962ff"), AccentSoft: Hex("#132042"), Up: Hex("#089981"), Down: Hex("#f23645"),
		Hover: Hex("#222222"), Grid: RGBA(242, 242, 242, 0.2), Scroll: Hex("#303030"),
		Selection: Hex("#143a87"), OnDanger: Hex("#ffffff"), Warning: Hex("#ff9800"),
		RowSelected: Hex("#142e61"), DropRing: Hex("#222222"),
		DisabledBg: Hex("#303030"), DisabledText: Hex("#555555"),
		FieldHover: Hex("#707070"), StepHover: Hex("#303030"), SwatchEdge: Hex("#555555"), SwatchRing: Hex("#dbdbdb"),
		MenuBg: Hex("#0e0e0e"), MenuEdge: Hex("#111111"), DialogEdge: Hex("#1d1d1d"),
		ToggleOnBg: Hex("#f2f2f2"), ToggleOnText: Hex("#000000"), PrimaryHover: Hex("#dbdbdb"), TabTrack: Hex("#464646"),
		StarHover: Hex("#464646"), StarHoverOn: RGBA(99, 99, 99, 0.4), SwitchOff: Hex("#636363"), SwitchThumb: Hex("#222222"),
		TooltipBg: Hex("#303030"), TooltipText: Hex("#f2f2f2"), TooltipKey: Hex("#636363"),
		ToolChevron: Hex("#8c8c8c"), FlyoutBg: Hex("#131313"), FloatingBg: Hex("#131313"), Grip: Hex("#555555"),
		Scrim:  RGBA(26, 26, 26, 0.4),
		Legend: Hex("#dbdbdb"), Crosshair: Hex("#9c9c9c"), CrosshairLabel: Hex("#303030"),
		ShadowAlpha: 1, ShadowEdgeAlpha: 1,
	}
	Light = Tokens{
		Name: "light", Bg: Hex("#ffffff"), Page: Hex("#ebebeb"), Panel: Hex("#ffffff"), Panel2: Hex("#f2f2f2"),
		Border: Hex("#ebebeb"), Text: Hex("#000000"), Muted: Hex("#707070"), Strong: Hex("#000000"),
		Accent: Hex("#2962ff"), AccentSoft: Hex("#e3effd"), Up: Hex("#089981"), Down: Hex("#f23645"),
		Hover: Hex("#f2f2f2"), Grid: RGBA(34, 34, 34, 0.2), Scroll: Hex("#9c9c9c"),
		Selection: Hex("#bbd9fb"), OnDanger: Hex("#ffffff"), Warning: Hex("#ff9800"),
		RowSelected: Hex("#bbd9fb"), DropRing: Hex("#ffffff"),
		DisabledBg: Hex("#ebebeb"), DisabledText: Hex("#b8b8b8"),
		FieldHover: Hex("#a8a8a8"), StepHover: Hex("#f2f2f2"), SwatchEdge: Hex("#dbdbdb"), SwatchRing: Hex("#000000"),
		MenuBg: Hex("#ffffff"), MenuEdge: Hex("#ffffff"), DialogEdge: Hex("#ffffff"),
		ToggleOnBg: Hex("#222222"), ToggleOnText: Hex("#ffffff"), PrimaryHover: Hex("#464646"), TabTrack: Hex("#f2f2f2"),
		StarHover: Hex("#dbdbdb"), StarHoverOn: RGBA(99, 99, 99, 0.4), SwitchOff: Hex("#9c9c9c"), SwitchThumb: Hex("#ffffff"),
		TooltipBg: Hex("#222222"), TooltipText: Hex("#f2f2f2"), TooltipKey: Hex("#636363"),
		ToolChevron: Hex("#000000"), FlyoutBg: Hex("#ffffff"), FloatingBg: Hex("#ffffff"), Grip: Hex("#b8b8b8"),
		Scrim:  RGBA(209, 209, 209, 0.3),
		Legend: Hex("#000000"), Crosshair: Hex("#9c9c9c"), CrosshairLabel: Hex("#000000"),
		ShadowAlpha: 0.08, ShadowEdgeAlpha: 0.14,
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
