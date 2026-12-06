// Ported from TradingView Lightweight Charts, Apache-2.0, src/model/price-scale.ts,
// src/model/price-tick-mark-builder.ts and src/model/price-tick-span-calculator.ts.

package scale

import "math"

// Lightweight Charts' default right price scale margins, and the volume scale's from
// web/js/chart.js (scaleMargins top 0.82, bottom 0).
const (
	MarginTop, MarginBottom       = 0.2, 0.1
	VolMarginTop, VolMarginBottom = 0.82, 0.0
	tickMarkDensity               = 2.5
)

// PriceScale maps prices to y over a pane of height H, with margins as fractions of H.
type PriceScale struct {
	H                    float64
	Min, Max             float64 // the autoscaled price range
	MarginTop, MarginBot float64
}

// NewPriceScale fits lo..hi into a pane of height h with the main scale's margins.
// minMove is the series' price step; a range narrower than that is widened by 5 steps each
// side, as Lightweight Charts does for a single-price range, so flat bars sit mid-pane.
func NewPriceScale(h, lo, hi, minMove float64) PriceScale {
	return newScale(h, lo, hi, minMove, MarginTop, MarginBottom)
}

// NewVolumeScale is the volume histogram's scale: 0..max in the bottom 18% of the pane.
func NewVolumeScale(h, max float64) PriceScale {
	return newScale(h, 0, max, 1, VolMarginTop, VolMarginBottom)
}

func newScale(h, lo, hi, minMove, top, bot float64) PriceScale {
	if math.IsNaN(lo) || math.IsNaN(hi) || math.IsInf(lo, 0) || math.IsInf(hi, 0) || lo > hi {
		lo, hi = 0, 0
	}
	// Lightweight Charts widens only an exactly flat range. Prices a few ulps apart (flat bars
	// with an EMA that rounds differently) are flat too, so widen anything narrower than a
	// billionth of the price.
	if hi-lo <= math.Max(math.Abs(lo), math.Abs(hi))*1e-9 {
		mid := lo + (hi-lo)/2
		// Lightweight Charts widens by 5 price steps; at huge prices that is below the float
		// spacing, so take at least a billionth of the price.
		ext := math.Max(5*minMove, math.Abs(mid)*1e-9)
		if !(ext > 0) {
			ext = 1e-9
		}
		lo, hi = mid-ext, mid+ext
	}
	return PriceScale{H: h, Min: lo, Max: hi, MarginTop: top, MarginBot: bot}
}

func (s PriceScale) topPx() float64    { return s.MarginTop * s.H }
func (s PriceScale) botPx() float64    { return s.MarginBot * s.H }
func (s PriceScale) internal() float64 { return s.H - s.topPx() - s.botPx() }

// Y is the y of price p (priceToCoordinate).
func (s PriceScale) Y(p float64) float64 {
	inv := s.botPx() + (s.internal()-1)*(p-s.Min)/(s.Max-s.Min)
	return s.H - 1 - inv
}

// Price is the price at y (coordinateToPrice).
func (s PriceScale) Price(y float64) float64 {
	inv := s.H - 1 - y
	return s.Min + (s.Max-s.Min)*((inv-s.botPx())/(s.internal()-1))
}

// PriceTick is one horizontal grid line and its label.
type PriceTick struct {
	Price, Y float64
}

// maxTicks bounds the tick loop whatever the range: a pane is never taller than this many
// label rows.
const maxTicks = 500

// Ticks are the price scale's tick marks (rebuildTickMarks): round prices from the top of the
// pane down, spaced at least fontSize·2.5 apart, never finer than minMove.
func (s PriceScale) Ticks(fontSize, minMove float64) []PriceTick {
	if !(s.H > 2) || !(s.Max > s.Min) {
		return nil
	}
	a, b := s.Price(s.H-1), s.Price(0)
	high, low := math.Max(a, b), math.Min(a, b)
	if !(high > low) {
		return nil
	}
	markH := math.Ceil(fontSize * tickMarkDensity)
	span := TickSpan(high, low, (high-low)*markH/s.H, minMove)
	// A span below the float spacing at these prices can't step from one tick to the next.
	if !(span > 0) || span < ulp(math.Max(math.Abs(high), math.Abs(low))) || (high-low)/span > maxTicks {
		return nil
	}
	var out []PriceTick
	for k := math.Floor(high / span); ; k-- {
		p := k * span
		if !(p > low) || len(out) > maxTicks {
			break
		}
		y := s.Y(p)
		if y < 0 || y > s.H-1 {
			continue
		}
		out = append(out, PriceTick{p, y})
	}
	return out
}

func ulp(x float64) float64 { return math.Nextafter(x, math.Inf(1)) - x }

// TickSpan is PriceTickMarkBuilder.tickSpan: the smallest of three PriceTickSpanCalculator
// chains (integral dividers 2-2.5-2, 2-2-2.5 and 2.5-2-2) that keeps ticks at least
// maxTickSpan apart. minMove is 1/base, the series' price step.
func TickSpan(high, low, maxTickSpan, minMove float64) float64 {
	best := math.Inf(1)
	for _, div := range [][]float64{{2, 2.5, 2}, {2, 2, 2.5}, {2.5, 2, 2}} {
		best = math.Min(best, tickSpan(high, low, maxTickSpan, minMove, div))
	}
	return best
}

const tickSpanEps = 1e-14

func geq(x1, x2, eps float64) bool { return x2-x1 <= eps }

func tickSpan(high, low, maxTickSpan, minMove float64, integral []float64) float64 {
	res := math.Pow(10, math.Max(0, math.Ceil(math.Log10(high-low))))
	i := 0
	c := integral[0]
	for geq(res, minMove, tickSpanEps) && res > minMove+tickSpanEps &&
		geq(res, maxTickSpan*c, tickSpanEps) && geq(res, 1, tickSpanEps) {
		res /= c
		i++
		c = integral[i%len(integral)]
	}
	if res <= minMove+tickSpanEps {
		res = minMove
	}
	res = math.Max(1, res)
	// Below one, a decimal base steps 1, 0.5, 0.2, 0.1, 0.05 ...
	if math.Abs(res-1) < tickSpanEps {
		frac := []float64{2, 2.5, 2}
		i = 0
		c = frac[0]
		for geq(res, maxTickSpan*c, tickSpanEps) && res > minMove+tickSpanEps {
			res /= c
			i++
			c = frac[i%len(frac)]
		}
	}
	return res
}

// Precision is the decimals web/js/chart.js gives the main series from its last close; its
// minMove is 10^-precision.
func Precision(lastClose float64) int {
	a := math.Abs(lastClose)
	switch {
	case a >= 100:
		return 2
	case a >= 1:
		return 4
	case a >= 0.01:
		return 6
	}
	return 8
}

// MinMove is 10^-precision.
func MinMove(precision int) float64 { return math.Pow(10, -float64(precision)) }
