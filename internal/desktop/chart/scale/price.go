// Ported from TradingView Lightweight Charts, Apache-2.0, src/model/price-scale.ts,
// src/model/price-tick-mark-builder.ts and src/model/price-tick-span-calculator.ts.

package scale

import "math"

// Lightweight Charts' default right price scale margins, which the constructors below give a scale and
// the library's reference labels in testdata were made with, and the volume scale's: on tradingview.com the
// highest column in view takes a quarter of the pane. The chart sets its own on the scales it makes (chart.Margins).
const (
	MarginTop, MarginBottom       = 0.2, 0.1
	VolMarginTop, VolMarginBottom = 0.75, 0.0
	tickMarkDensity               = 2.5
)

// PriceScale maps prices to y over a pane of height H, with margins as fractions of H. Y is
// linear in Conv's logical values, and Inverted puts the low at the top. MarginTop and
// MarginBot are the pane's top and bottom either way up.
type PriceScale struct {
	H                    float64
	Min, Max             float64 // the range in logical units
	MarginTop, MarginBot float64
	// Above and Below are room in dp that the series' markers ask for at the pane's top and bottom (the
	// price scale's _marginAbove and _marginBelow), on top of MarginTop and MarginBot, either way up.
	Above, Below float64
	Conv         Conv
	Inverted     bool
}

// NewPriceScale fits lo..hi into a pane of height h with the main scale's margins.
// minMove is the series' price step; a range narrower than that is widened by 5 steps each
// side, as Lightweight Charts does for a single-price range, so flat bars sit mid-pane.
func NewPriceScale(h, lo, hi, minMove float64) PriceScale {
	return NewPriceScaleIn(h, lo, hi, minMove, Conv{}, false)
}

// NewPriceScaleIn is NewPriceScale in c's mode. lo and hi are prices. In Log the scale's Conv
// gets the formula for this range, whatever c.Log was; Percent and Indexed measure from c.Base,
// and widen a single-price range by 5 points instead of 5 price steps.
func NewPriceScaleIn(h, lo, hi, minMove float64, c Conv, inverted bool) PriceScale {
	return newScale(h, lo, hi, minMove, MarginTop, MarginBottom, c, inverted)
}

// ManualPriceScale shows exactly r, in c's logical units, with the main scale's margins. Pass
// the Conv of the scale r came from: a log range only means something with its own formula.
func ManualPriceScale(h float64, r Range, c Conv, inverted bool) PriceScale {
	return PriceScale{H: h, Min: r.Min, Max: r.Max, MarginTop: MarginTop, MarginBot: MarginBottom, Conv: c, Inverted: inverted}
}

// NewVolumeScale is the volume histogram's scale: 0..max in the bottom quarter of the pane.
func NewVolumeScale(h, max float64) PriceScale {
	return newScale(h, 0, max, 1, VolMarginTop, VolMarginBottom, Conv{}, false)
}

// newScale is _recalculatePriceRangeImpl for one range of prices.
func newScale(h, lo, hi, minMove, top, bot float64, c Conv, inverted bool) PriceScale {
	if math.IsNaN(lo) || math.IsNaN(hi) || math.IsInf(lo, 0) || math.IsInf(hi, 0) || lo > hi {
		lo, hi = 0, 0
	}
	// Lightweight Charts widens only an exactly flat range. Prices a few ulps apart (flat bars
	// with an EMA that rounds differently) are flat too, so widen anything narrower than a
	// billionth of the price.
	flat := hi-lo <= math.Max(math.Abs(lo), math.Abs(hi))*1e-9
	switch c.mode() {
	case Percent, Indexed:
		lo, hi = c.To(lo), c.To(hi)
		if flat {
			lo, hi = widen(lo, hi, 1)
		}
	case Log:
		if flat {
			lo, hi = widen(lo, hi, minMove)
		}
		c.Log = LogFormulaFor(lo, hi)
		lo, hi = c.To(lo), c.To(hi)
	default:
		if flat {
			lo, hi = widen(lo, hi, minMove)
		}
	}
	return PriceScale{H: h, Min: lo, Max: hi, MarginTop: top, MarginBot: bot, Conv: c, Inverted: inverted}
}

// widen is a flat range's middle with 5 steps of minMove each side. At huge values that is below
// the float spacing, so it takes at least a billionth of the value.
func widen(lo, hi, minMove float64) (float64, float64) {
	mid := lo + (hi-lo)/2
	ext := math.Max(5*minMove, math.Abs(mid)*1e-9)
	if !(ext > 0) {
		ext = 1e-9
	}
	return mid - ext, mid + ext
}

// Range is the scale's range in logical units.
func (s PriceScale) Range() Range { return Range{s.Min, s.Max} }

// lowPx is the margin next to the low: the bottom one, or the top one when inverted.
func (s PriceScale) lowPx() float64 {
	if s.Inverted {
		return s.MarginTop*s.H + s.Above
	}
	return s.MarginBot*s.H + s.Below
}

func (s PriceScale) internal() float64 {
	return s.H - s.MarginTop*s.H - s.MarginBot*s.H - s.Above - s.Below
}

// flip turns a distance from the low's edge of the pane into a y, and back
// (invertedCoordinate).
func (s PriceScale) flip(y float64) float64 {
	if s.Inverted {
		return y
	}
	return s.H - 1 - y
}

// Y is the y of price p (priceToCoordinate).
func (s PriceScale) Y(p float64) float64 { return s.logicalY(s.Conv.To(p)) }

// Price is the price at y (coordinateToPrice).
func (s PriceScale) Price(y float64) float64 { return s.Conv.From(s.logicalAt(y)) }

func (s PriceScale) logicalY(v float64) float64 {
	return s.flip(s.lowPx() + (s.internal()-1)*(v-s.Min)/(s.Max-s.Min))
}

func (s PriceScale) logicalAt(y float64) float64 {
	return s.Min + (s.Max-s.Min)*((s.flip(y)-s.lowPx())/(s.internal()-1))
}

// PriceTick is one horizontal grid line and its label.
type PriceTick struct {
	Price, Logical, Y float64
	Label             string
	// Bold is for the rounder ones: every fifth when they are 1, 2 or 4 apart, or 10, 20 or 40 and so on, and
	// every second when they are 2.5 or 5, as on tradingview.com. A log scale, whose ticks aren't evenly
	// spaced, has none.
	Bold bool
}

// boldEvery is which of the multiples of span are bold.
func boldEvery(span float64) float64 {
	m := span / math.Pow(10, math.Floor(math.Log10(span)+1e-9))
	if math.Abs(m-5) < 1e-6 || math.Abs(m-2.5) < 1e-6 {
		return 2
	}
	return 5
}

// LabelShows is whether the label of a tick at y shows: one that the pane's edge would cut off doesn't, as on
// tradingview.com, which has labels with their middle 6 px from an edge and none with it 5 from one.
func (s PriceScale) LabelShows(y float64) bool {
	return y >= FontSize/2-0.1 && y <= s.H-FontSize/2+0.1
}

// maxTicks bounds the tick loop whatever the range: a pane is never taller than this many
// label rows. A log scale steps several times per label, so it gets maxLogSteps steps.
const (
	maxTicks    = 500
	maxLogSteps = 10000
)

// Ticks are the price scale's tick marks (rebuildTickMarks) from the highest price down, spaced
// at least fontSize·2.5 apart. They sit on round prices no finer than minMove, or, in Percent
// and Indexed, on round percentages or index values no finer than 0.01.
func (s PriceScale) Ticks(fontSize, minMove float64) []PriceTick {
	if !(s.H > 2) || !(s.Max > s.Min) {
		return nil
	}
	markH := math.Ceil(fontSize * tickMarkDensity)
	switch s.Conv.mode() {
	case Log:
		return s.logTicks(markH, minMove)
	case Percent, Indexed:
		minMove = 0.01
	}
	a, b := s.logicalAt(s.H-1), s.logicalAt(0)
	high, low := math.Max(a, b), math.Min(a, b)
	if !(high > low) {
		return nil
	}
	span := TickSpan(high, low, (high-low)*markH/s.H, minMove)
	if !canStep(high, low, span) {
		return nil
	}
	var out []PriceTick
	every := boldEvery(span)
	for k := math.Floor(high / span); ; k-- {
		v := k * span
		if !(v > low) || len(out) > maxTicks {
			break
		}
		y := s.logicalY(v)
		// The span is picked for H pixels but the marks spread over H-1, so they can end up just
		// under markH apart. Then every second one is dropped.
		if y < 0 || y > s.H-1 || len(out) > 0 && math.Abs(y-out[len(out)-1].Y) < markH {
			continue
		}
		out = append(out, PriceTick{s.Conv.From(v), v, y, s.Conv.Label(v), math.Mod(k, every) == 0})
	}
	return out
}

// logTicks are the ticks of a log scale. They sit on round prices, and equal price steps get
// wider on screen going down, so after every mark the step is worked out again for the prices
// below it, and prices too close to the last mark are skipped.
func (s PriceScale) logTicks(markH, minMove float64) []PriceTick {
	a, b := s.Price(s.H-1), s.Price(0)
	high, low := math.Max(a, b), math.Min(a, b)
	if !(high > low) || math.IsInf(high-low, 0) {
		return nil
	}
	span := TickSpan(high, low, (high-low)*markH/s.H, minMove)
	if !canStep(high, low, span) {
		return nil
	}
	mod := math.Mod(high, span)
	if mod < 0 {
		mod += span
	}
	var out []PriceTick
	p := high - mod
	for step := 0; p > low && step < maxLogSteps; step++ {
		v := s.Conv.To(p)
		y := s.logicalY(v)
		farEnough := len(out) == 0 || math.Abs(y-out[len(out)-1].Y) >= markH
		if farEnough && y >= 0 && y <= s.H-1 {
			out = append(out, PriceTick{Price: p, Logical: v, Y: y, Label: s.Conv.price(p)})
			span = TickSpan(p, low, (p-low)*markH/s.H, minMove)
			if !canStep(p, low, span) {
				break
			}
		}
		p -= span
	}
	return out
}

// canStep is whether ticks span apart can be stepped from high down to low: a span below the
// float spacing at these prices never reaches the next tick.
func canStep(high, low, span float64) bool {
	return span > 0 && span >= ulp(math.Max(math.Abs(high), math.Abs(low))) && (high-low)/span <= maxTicks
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
