// Package chart is a native candlestick chart drawn with Gio, styled like the browser UI's
// Lightweight Charts setup (web/js/chart.js). It is a spike: candles, volume, one overlay line,
// axes, grid, crosshair and legend, with pan and cursor-anchored zoom.
package chart

import "math"

// View maps bar indices to x pixels. All lengths are device pixels.
//
// Bar i's centre sits at x = Width + (i - Right) * Spacing, so Right is the (fractional) bar
// index at the plot's right edge. Lightweight Charts keeps the same two numbers (bar spacing and
// right offset).
type View struct {
	Width   float64 // plot width in px
	Spacing float64 // px per bar
	Right   float64 // bar index at the right edge
}

// X is the centre of bar i.
func (v View) X(i float64) float64 { return v.Width + (i-v.Right)*v.Spacing }

// Index is the fractional bar index at x.
func (v View) Index(x float64) float64 { return v.Right - (v.Width-x)/v.Spacing }

// Visible is the first and last bar index (inclusive, clamped to n bars) that touch the plot,
// with one bar of slack on each side so partly visible candles are drawn. lo > hi when none are.
func (v View) Visible(n int) (lo, hi int) {
	lo = int(math.Floor(v.Index(0))) - 1
	hi = int(math.Ceil(v.Index(v.Width))) + 1
	return max(lo, 0), min(hi, n-1)
}

// Pan moves the chart by dx px (positive drags the bars right, showing older ones).
func (v *View) Pan(dx float64) { v.Right -= dx / v.Spacing }

// Zoom scales the bar spacing by factor and keeps the bar under x where it was, the way
// TradingView anchors wheel and pinch zoom at the cursor.
func (v *View) Zoom(factor, x, minSpacing, maxSpacing float64) {
	at := v.Index(x)
	v.Spacing = clamp(v.Spacing*factor, minSpacing, maxSpacing)
	v.Right = at + (v.Width-x)/v.Spacing
}

// Clamp keeps at least a few bars of the n on screen, so the chart can't be dragged away.
func (v *View) Clamp(n int) {
	if n == 0 {
		return
	}
	keep := math.Min(5, float64(n))
	minRight := keep - 1                                // the first bars still show at the right edge
	maxRight := float64(n-1) + v.Width/v.Spacing - keep // the last bars still show at the left edge
	v.Right = clamp(v.Right, minRight, maxRight)
}

// PriceScale maps prices to y pixels over a pane of height H, with Lightweight Charts' default
// margins (20% top, 10% bottom).
type PriceScale struct {
	Top, H   float64 // pane top and height in px
	Min, Max float64 // price range that fills the pane between the margins
}

const marginTop, marginBottom = 0.2, 0.1

// NewPriceScale fits lo..hi into the pane.
func NewPriceScale(top, h, lo, hi float64) PriceScale {
	if !(hi > lo) {
		pad := math.Max(math.Abs(lo)*0.01, 1e-9)
		lo, hi = lo-pad, hi+pad
	}
	inner := 1 - marginTop - marginBottom
	span := (hi - lo) / inner
	return PriceScale{Top: top, H: h, Min: lo - span*marginBottom, Max: hi + span*marginTop}
}

// Y is the pixel row of price p.
func (s PriceScale) Y(p float64) float64 { return s.Top + (s.Max-p)/(s.Max-s.Min)*s.H }

// Price is the price at pixel row y.
func (s PriceScale) Price(y float64) float64 { return s.Max - (y-s.Top)/s.H*(s.Max-s.Min) }

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }
