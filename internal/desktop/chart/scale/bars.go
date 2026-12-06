// Ported from TradingView Lightweight Charts, Apache-2.0, src/renderers/optimal-bar-width.ts,
// src/renderers/candlesticks-renderer.ts and src/renderers/histogram-renderer.ts.

package scale

import "math"

// Round is JavaScript's Math.round: a half goes up, also below zero, where math.Round takes it
// away from zero. The bar at the plot's left edge can have its centre there, so everything that
// puts a bar on a pixel has to round with this.
//
// When v is a product, convert it to float64 at the call. Otherwise Go may fuse it with what Round
// does to it, and a value next to a half can end on the other side.
func Round(v float64) int {
	f := math.Floor(v)
	if v-f >= 0.5 {
		f++
	}
	return int(f)
}

// CandleWidths are a candle's body and wick widths in device pixels for a bar spacing in
// CSS pixels and a device pixel ratio (optimalCandlestickWidth plus the renderer's parity
// fix, so the crosshair sits in the middle of a body).
func CandleWidths(spacing, ratio float64) (body, wick int) {
	body = optimalCandlestickWidth(spacing, ratio)
	line := int(math.Floor(ratio))
	if body >= 2 && line%2 != body%2 {
		body--
	}
	wick = min(line, int(math.Floor(spacing*ratio)))
	wick = max(line, min(wick, body))
	return body, wick
}

func optimalCandlestickWidth(spacing, ratio float64) int {
	if spacing >= 2.5 && spacing <= 4 {
		return int(math.Floor(3 * ratio))
	}
	coeff := 1 - 0.2*math.Atan(math.Max(4, spacing)-4)/(math.Pi*0.5)
	res := int(math.Floor(spacing * coeff * ratio))
	scaled := int(math.Floor(spacing * ratio))
	return max(int(math.Floor(ratio)), min(res, scaled))
}

// Column is one histogram bar's left and right device pixel columns, inclusive.
type Column struct{ Left, Right int }

// HistogramColumns lays out histogram bars whose centres are xs (CSS pixels, consecutive
// bars) the way PaneRendererHistogram does: a one-pixel gap between bars when there is room,
// neighbours aligned so the gaps are even, and widths evened out when bars are thin.
func HistogramColumns(xs []float64, spacing, ratio float64, dst []Column) []Column {
	dst = dst[:0]
	gap := max(1, int(math.Floor(ratio)))
	if math.Ceil(spacing*ratio) <= 1 {
		gap = 0
	}
	col := Round(float64(spacing*ratio)) - gap
	for _, x := range xs {
		c := Round(float64(x * ratio))
		var l, r int
		if col%2 != 0 {
			half := (col - 1) / 2
			l, r = c-half, c+half
		} else {
			half := col / 2
			l, r = c-half, c+half-1
		}
		dst = append(dst, Column{l, r})
	}
	for i := 1; i < len(dst); i++ {
		cur, prev := &dst[i], &dst[i-1]
		if cur.Left-prev.Right != gap+1 {
			if roundsUp(xs[i-1], ratio) {
				prev.Right = cur.Left - gap - 1
			} else {
				cur.Left = prev.Right + gap + 1
			}
		}
	}
	minW := int(math.Ceil(spacing * ratio))
	for i := range dst {
		if dst[i].Right < dst[i].Left {
			dst[i].Right = dst[i].Left
		}
		minW = min(minW, dst[i].Right-dst[i].Left+1)
	}
	if gap > 0 && minW < 4 {
		for i := range dst {
			if dst[i].Right-dst[i].Left+1 > minW {
				if roundsUp(xs[i], ratio) {
					dst[i].Right--
				} else {
					dst[i].Left++
				}
			}
		}
	}
	return dst
}

// roundsUp is whether the pixel a bar centred at x is drawn around is right of x.
func roundsUp(x, ratio float64) bool {
	c := float64(x * ratio)
	return float64(Round(c)) > c
}
