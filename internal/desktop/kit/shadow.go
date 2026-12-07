package kit

import (
	"image"
	"math"

	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/theme"
)

const (
	// --shadow in app.css: 0 8px 32px.
	shadowDown = 8  // dp
	shadowBlur = 32 // dp

	// How much larger each of the shadow's rectangles is on every side, in dp. With 5, the light theme's
	// steps can be seen.
	shadowStep = 2
)

// Shadow draws the soft shadow of a card at r with corners of that radius. The card goes on top of it.
//
// A browser blurs the shadow's edge with a Gaussian that has half the blur's length as its standard
// deviation. So the shadow has half its alpha at its edge, next to nothing a blur's length outside, and
// more under the card. Here it is nested rectangles, from a blur's length outside to where the bottom of
// the card covers it. Each is only drawn around the next one, with the alpha in the middle between their
// edges: on top of each other, most of them would darken a dark background by less than one of its 255
// steps and so not at all.
//
// The colours are right over the window's background and fills like it, such as panels. Over others they
// are off, as Gio blends in linear light: a solid candle beside the card is up to about 15 of 255 lighter
// than in the browser, and up to about 20 in the 4 dp just below a card of the dark theme.
func Shadow(gtx layout.Context, th *Theme, r image.Rectangle, radius int) {
	const sigma = shadowBlur / 2
	r = r.Add(image.Pt(0, gtx.Dp(shadowDown)))
	// at is the rectangle whose edge is out dp outside the shadow's, and the radius of its corners.
	at := func(out float64) (image.Rectangle, int) {
		blurred := float64(gtx.Metric.PxPerDp) * (1.9*sigma + 0.75*out) // how round the blur makes a square corner
		return r.Inset(-gtx.Dp(unit.Dp(out))), int(math.Round(math.Hypot(blurred, float64(radius))))
	}
	for out := float64(shadowBlur); out > -shadowDown; out -= shadowStep {
		alpha := th.ShadowAlpha * math.Erfc((out-shadowStep/2)/sigma/math.Sqrt2) / 2
		outer, outerRadius := at(out)
		var inner image.Rectangle // the last one has none
		var innerRadius int
		if out-shadowStep > -shadowDown {
			inner, innerRadius = at(out - shadowStep)
		}
		ring(gtx.Ops, outer, outerRadius, inner, innerRadius, theme.ForLinearBlend(theme.RGBA(0, 0, 0, alpha), th.Bg))
	}
}
