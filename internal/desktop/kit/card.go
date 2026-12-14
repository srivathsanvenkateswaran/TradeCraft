package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/unit"
)

// The corners of the cards above the window, in dp: TradingView's (tradingview-ui-measurements.md, 1.4), and
// those of the drawing column's flyouts and menus, read again on 2026-12-09 (24.4).
const (
	MenuRadius   unit.Dp = 6
	DialogRadius unit.Dp = 20
	FlyoutRadius unit.Dp = 10
)

// MenuCard draws a menu's card at r: its shadow, its fill and the line around it, with corners of
// MenuRadius. What the menu holds is drawn after it. Menu draws its own with it; it is for a popup that
// lays its rows out itself.
func MenuCard(gtx layout.Context, th *Theme, r image.Rectangle) {
	menuCard(gtx, th, r, MenuRadius, th.MenuBg)
}

// MenuCardRounded is MenuCard with corners of radius, as TradingView's Layout setup menu has 10
// (tradingview-ui-measurements.md, 31.2).
func MenuCardRounded(gtx layout.Context, th *Theme, r image.Rectangle, radius unit.Dp) {
	menuCard(gtx, th, r, radius, th.MenuBg)
}

// menuCard is MenuCard with corners of radius and the fill.
func menuCard(gtx layout.Context, th *Theme, r image.Rectangle, radius unit.Dp, fill color.NRGBA) {
	rad := gtx.Dp(radius)
	Shadow(gtx, th, r, rad, th.Bg)
	Fill(gtx, r, rad, fill)
	if th.MenuEdge != th.MenuBg { // the light theme's card has no line
		Border(gtx, r, rad, th.MenuEdge)
	}
}

// DialogCard draws a dialog's card at r: its shadow, its fill and the line around it, with corners of
// DialogRadius. scrim is whether the window under it is dimmed, as under a modal popup without NoScrim:
// the shadow is drawn for what it falls on. Dialog draws its own with it; it is for a popup that isn't a
// Dialog, such as a box without a head.
func DialogCard(gtx layout.Context, th *Theme, r image.Rectangle, scrim bool) {
	dialogCard(gtx, th, r, gtx.Dp(DialogRadius), scrim)
}

// dialogCard is DialogCard with corners of radius device pixels.
func dialogCard(gtx layout.Context, th *Theme, r image.Rectangle, radius int, scrim bool) {
	under := th.Bg
	if scrim {
		under = Scrimmed(th)
	}
	Shadow(gtx, th, r, radius, under)
	Fill(gtx, r, radius, th.Panel)
	if th.DialogEdge != th.Panel { // the light theme's card has no line
		Border(gtx, r, radius, th.DialogEdge)
	}
}

// Scrimmed is what a browser shows for the window's background under a modal popup's scrim.
func Scrimmed(th *Theme) color.NRGBA {
	a := float64(th.Scrim.A) / 255
	mix := func(over, under uint8) uint8 { return uint8(math.Round(float64(over)*a + float64(under)*(1-a))) }
	return color.NRGBA{R: mix(th.Scrim.R, th.Bg.R), G: mix(th.Scrim.G, th.Bg.G), B: mix(th.Scrim.B, th.Bg.B), A: 255}
}
