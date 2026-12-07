package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/theme"
)

// A card's shadow is TradingView's box-shadow for menus and dialogs, two layers of one colour each:
// 0 3px 9px, and 0 0 2px around the card.
const (
	shadowDown = 3 // dp
	shadowBlur = 9 // dp
	edgeBlur   = 2 // dp
)

// Shadow draws the soft shadow of a card at r with corners of that radius. The card goes on top of it.
//
// A browser blurs a shadow's edge with a Gaussian that has half the blur's length as its standard
// deviation. So a layer has half its alpha at its edge, next to nothing a blur's length outside, and
// more under the card. Here it is nested rectangles, from a blur's length outside to where the card
// covers it. Each is only drawn around the next one, with the alpha in the middle between their
// edges: on top of each other, most of them would darken a dark background by less than one of its 255
// steps and so not at all.
//
// under is the colour the shadow falls on: the window's background, or what its scrim makes of that
// (Scrimmed). The colours are right over it and fills like it, such as panels. Over others they are off,
// as Gio blends in linear light: a solid candle beside the card is lighter than in the browser.
func Shadow(gtx layout.Context, th *Theme, r image.Rectangle, radius int, under color.NRGBA) {
	// The wide layer's rectangles are 1 dp apart: with more, the light theme's steps can be seen. The
	// narrow one falls off within 2 dp, so its are a pixel apart.
	shadowLayer(gtx, under, r, radius, shadowDown, shadowBlur, th.ShadowAlpha, max(1, gtx.Dp(1)))
	shadowLayer(gtx, under, r, radius, 0, edgeBlur, th.ShadowEdgeAlpha, 1)
}

// shadowLayer draws black with the alpha most, blurred over blur dp and moved down, behind a card at r
// that is over under. Its rectangles are step pixels apart.
func shadowLayer(gtx layout.Context, under color.NRGBA, r image.Rectangle, radius int, down, blur unit.Dp, most float64, step int) {
	px := float64(gtx.Metric.PxPerDp)
	sigma := float64(blur) / 2 * px
	r = r.Add(image.Pt(0, gtx.Dp(down)))
	// at is the rectangle whose edge is out pixels outside the shadow's, and the radius of its corners.
	at := func(out int) (image.Rectangle, int) {
		blurred := 1.9*sigma + 0.75*float64(out) // how round the blur makes a square corner
		return r.Inset(-out), int(math.Round(math.Hypot(blurred, float64(radius))))
	}
	for out, last := gtx.Dp(blur), -gtx.Dp(down); out > last; out -= step {
		alpha := most * math.Erfc((float64(out)-float64(step)/2)/sigma/math.Sqrt2) / 2
		outer, outerRadius := at(out)
		var inner image.Rectangle // the last one has none
		var innerRadius int
		if out-step > last {
			inner, innerRadius = at(out - step)
		}
		col := theme.RGBA(0, 0, 0, alpha)
		// Over black, every alpha gives the browser's black, and the lowest is none. The shadow keeps its
		// own there, for what else is under it.
		if blended := theme.ForLinearBlend(col, under); blended.A != 0 {
			col = blended
		}
		ring(gtx.Ops, outer, outerRadius, inner, innerRadius, col)
	}
}
