// Ported from TradingView Lightweight Charts, Apache-2.0, src/model/price-scale-conversions.ts,
// src/model/price-scale.ts, src/formatters/price-formatter.ts and
// src/formatters/percentage-formatter.ts.

package scale

import (
	"math"
)

// Mode is what the price axis measures.
type Mode uint8

const (
	Normal  Mode = iota // prices
	Log                 // prices, on a logarithmic axis
	Percent             // change from a base price, in percent
	Indexed             // price relative to a base price, which reads 100
)

// LogFormula holds the offsets of toLog. CoordOffset keeps the logarithm of prices near zero
// finite, and LogicalOffset keeps the logical value of every positive price positive, so negative
// prices can mirror them below zero.
type LogFormula struct{ LogicalOffset, CoordOffset float64 }

// DefaultLogFormula suits ranges at least 1 wide.
var DefaultLogFormula = LogFormula{4, 0.0001}

// LogFormulaFor is logFormulaForPriceRange: narrower price ranges need smaller offsets.
func LogFormulaFor(lo, hi float64) LogFormula {
	diff := math.Abs(hi - lo)
	if !(diff < 1) || diff < 1e-15 {
		return DefaultLogFormula
	}
	offset := DefaultLogFormula.LogicalOffset + math.Ceil(math.Abs(math.Log10(diff)))
	return LogFormula{offset, 1 / math.Pow10(int(offset))}
}

// ToLog is the logical value of price p on a log scale. Zero maps to zero and negative prices
// mirror positive ones.
func ToLog(p float64, f LogFormula) float64 {
	m := math.Abs(p)
	if m < 1e-15 {
		return 0
	}
	return math.Copysign(1, p) * (math.Log10(m+f.CoordOffset) + f.LogicalOffset)
}

// FromLog is the price at logical value v on a log scale.
func FromLog(v float64, f LogFormula) float64 {
	m := math.Abs(v)
	if m < 1e-15 {
		return 0
	}
	return math.Copysign(1, v) * (math.Pow(10, m-f.LogicalOffset) - f.CoordOffset)
}

// ToPercent is the change from base to p in percent, positive when p is above base even when
// base is negative.
func ToPercent(p, base float64) float64 {
	v := 100 * (p - base) / base
	if base < 0 {
		return -v
	}
	return v
}

// FromPercent is the price v percent away from base.
func FromPercent(v, base float64) float64 {
	if base < 0 {
		v = -v
	}
	return v/100*base + base
}

// ToIndexed is ToPercent plus 100, so base reads 100.
//
// This departs from Lightweight Charts when base is negative. Its toIndexedTo100 negates the
// whole sum, so the base reads -100, and its fromIndexedTo100 turns that into three times the base
// instead of the base. Here only the percentage is negated: the base reads 100 whatever its
// sign, and FromIndexed gives the price back, which Price(Y(p)) relies on.
func ToIndexed(p, base float64) float64 { return ToPercent(p, base) + 100 }

// FromIndexed is the price at index value v.
func FromIndexed(v, base float64) float64 { return FromPercent(v-100, base) }

// Conv converts between prices and the logical values a price scale is linear in. The zero Conv
// is Normal, where they are the same.
type Conv struct {
	Mode Mode
	Base float64    // the price Percent and Indexed measure from
	Log  LogFormula // for Log; the zero value means DefaultLogFormula
	// Fixed writes prices with that many Decimals, as tradingview.com writes a symbol's, and not by their size.
	Fixed    bool
	Decimals int
}

// price is p as the scale writes prices. From a billion on it has FormatPrice's short form in any case: such a
// price is where somebody has stretched the axis to.
func (c Conv) price(p float64) string {
	if c.Fixed && math.Abs(p) < 1e9 {
		return FormatFixed(p, c.Decimals)
	}
	return FormatPrice(p)
}

// mode is Mode, or Normal when there is no usable base to measure from.
func (c Conv) mode() Mode {
	if (c.Mode == Percent || c.Mode == Indexed) && (c.Base == 0 || math.IsNaN(c.Base) || math.IsInf(c.Base, 0)) {
		return Normal
	}
	return c.Mode
}

func (c Conv) logFormula() LogFormula {
	if c.Log == (LogFormula{}) {
		return DefaultLogFormula
	}
	return c.Log
}

// To is the logical value of price p.
func (c Conv) To(p float64) float64 {
	switch c.mode() {
	case Log:
		return ToLog(p, c.logFormula())
	case Percent:
		return ToPercent(p, c.Base)
	case Indexed:
		return ToIndexed(p, c.Base)
	}
	return p
}

// From is the price at logical value v.
func (c Conv) From(v float64) float64 {
	switch c.mode() {
	case Log:
		return FromLog(v, c.logFormula())
	case Percent:
		return FromPercent(v, c.Base)
	case Indexed:
		return FromIndexed(v, c.Base)
	}
	return v
}

// Label is logical value v as the axis prints it (formatLogical): a percentage, an index value,
// or in Normal and Log the price.
func (c Conv) Label(v float64) string {
	switch c.mode() {
	case Percent:
		return FormatPercent(v)
	case Indexed:
		return FormatIndexed(v)
	}
	return c.price(c.From(v))
}

// PriceLabel is Label for the price p (formatPrice). In Log it doesn't go through the logical value,
// which rounds: 1,000,000 would come back just below a million and read "1,000,000.00" instead of
// "1.00M".
func (c Conv) PriceLabel(p float64) string {
	switch c.mode() {
	case Percent, Indexed:
		return c.Label(c.To(p))
	}
	return c.price(p)
}

// ValueLabel is PriceLabel for an indicator's value on the price pane: with FormatValue's minus sign.
func (c Conv) ValueLabel(p float64) string { return minus(c.PriceLabel(p)) }

// Range is a price scale's range in logical units.
type Range struct{ Min, Max float64 }
