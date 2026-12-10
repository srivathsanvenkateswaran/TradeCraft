// Ported from TradingView Lightweight Charts, Apache-2.0, src/model/price-scale.ts (startScale,
// scaleTo, startScroll, scrollTo), src/model/price-range-impl.ts (scaleAroundCenter, shift) and
// src/model/time-scale.ts (startScale, scaleTo, restoreDefault).

package scale

import "math"

// PriceDragCoeff is the coefficient of PriceScale.scaleTo for dragging the price axis of a pane h
// tall from startY to y. Below 1 narrows the range, above 1 widens it. Dragging below the axis'
// bottom edge counts as the bottom, and the coefficient never goes under 0.1.
func PriceDragCoeff(h, startY, y float64) float64 {
	const pad = 0.2
	s0 := h - startY
	x := math.Max(0, h-y)
	return math.Max(0.1, (s0+(h-1)*pad)/(x+(h-1)*pad))
}

// PriceWheelCoeff is PriceDragCoeff for a wheel event over the price axis at y, deltaY in CSS pixels: on
// tradingview.com it does what dragging the axis from there by 0.3 of it does.
func PriceWheelCoeff(h, y, deltaY float64) float64 { return PriceDragCoeff(h, y, y+0.3*deltaY) }

// ScaleAroundCenter is the range with its length multiplied by coeff about its middle. A range
// with no length, or no finite one, is returned as it is.
func (r Range) ScaleAroundCenter(coeff float64) Range {
	d := r.Max - r.Min
	if d == 0 || math.IsNaN(d) || math.IsInf(d, 0) {
		return r
	}
	mid := (r.Min + r.Max) / 2
	return Range{mid - d/2*coeff, mid + d/2*coeff}
}

// Shift is the range moved by d.
func (r Range) Shift(d float64) Range { return Range{r.Min + d, r.Max + d} }

// ScrollRange is the range after the plot is dragged from startY to y while the scale is not
// automatic, from start, the range when the drag began. Like the library's scrollTo it moves the
// range in logical units, so the same price stays under the pointer in every mode. Inverted
// scales move the other way.
func (s PriceScale) ScrollRange(start Range, startY, y float64) Range {
	perPx := (start.Max - start.Min) / (s.internal() - 1)
	delta := y - startY
	if s.Inverted {
		delta = -delta
	}
	if math.IsNaN(perPx) || math.IsInf(perPx, 0) {
		return start
	}
	return start.Shift(delta * perPx)
}
