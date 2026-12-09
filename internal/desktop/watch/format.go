package watch

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// none is what a price or change without a value shows.
const none = "—"

// FormatPrice is api.js fmtPrice: a dash for NaN and the infinities; from a million up a short form
// (1.23M, 4.56B, 7.89T); otherwise at most 2 decimals from 100 up, 4 from 1, 6 from 0.01 and 8 below, and
// at least 2, with a comma between thousands and a point before the decimals, as the chart's axis has
// them. The rounding is the browser's too: toLocaleString rounds the number's shortest decimal form, so
// 100.005 is 100.01, and fmtNum's toFixed rounds the exact binary value, so 1,005,000 is 1.00M.
func FormatPrice(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return none
	}
	a := math.Abs(v)
	if a >= 1e6 {
		return short(v)
	}
	d := 8
	switch {
	case a >= 100:
		d = 2
	case a >= 1:
		d = 4
	case a >= 0.01:
		d = 6
	}
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(a, 'g', -1, 64))
	s := round(r, d)
	s = strings.TrimRight(s, "0")
	if dot := strings.IndexByte(s, '.'); len(s)-dot < 3 {
		s += strings.Repeat("0", 3-(len(s)-dot))
	}
	whole, frac, _ := strings.Cut(s, ".")
	s = group(whole) + "." + frac
	if math.Signbit(v) {
		return "-" + s
	}
	return s
}

// FormatChange is a price's change with FormatPrice's decimals and a sign: "+12.50", "-0.0031". Zero has
// a plus, as FormatPct's has.
func FormatChange(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return none
	}
	if v >= 0 {
		return "+" + FormatPrice(math.Abs(v))
	}
	return "-" + FormatPrice(-v)
}

// FormatChangeAs is a price's change written as the price is: with as many decimals as last, which is the
// price's FormatPrice, and FormatChange's sign. tradingview.com's watchlist shows a change so: 7,222.54
// and −74.53, 1.08645 and −0.00063. For a price in the short form, or without a value, it is FormatChange.
func FormatChangeAs(v float64, last string) string {
	whole, frac, point := strings.Cut(last, ".")
	if math.IsNaN(v) || math.IsInf(v, 0) || !point && strings.TrimLeft(whole, "-−,0123456789") != "" || strings.Trim(frac, "0123456789") != "" {
		return FormatChange(v)
	}
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(math.Abs(v), 'g', -1, 64))
	whole, frac, _ = strings.Cut(round(r, len(frac)), ".")
	sign := "+"
	if v < 0 {
		sign = "-"
	}
	if !point {
		return sign + group(whole)
	}
	return sign + group(whole) + "." + frac
}

// FormatPct is api.js fmtPct: "+1.23%", "-0.50%", "+0.00%".
func FormatPct(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return none
	}
	sign := ""
	if v >= 0 {
		sign = "+"
	}
	return sign + toFixed(v, 2) + "%"
}

// short is api.js fmtNum for numbers from a million up.
func short(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e12:
		return toFixed(v/1e12, 2) + "T"
	case a >= 1e9:
		return toFixed(v/1e9, 2) + "B"
	}
	return toFixed(v/1e6, 2) + "M"
}

// toFixed is JavaScript's Number.prototype.toFixed for numbers under 1e21: v's exact value with d
// decimals, a tie rounded away from zero, and a minus for a negative v even when it rounds to zero.
func toFixed(v float64, d int) string {
	s := round(new(big.Rat).SetFloat64(math.Abs(v)), d)
	if v < 0 {
		return "-" + s
	}
	return s
}

// round writes r, which isn't negative, with d decimals, a tie rounded up.
func round(r *big.Rat, d int) string {
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d)), nil)))
	scaled.Add(scaled, big.NewRat(1, 2))
	digits := new(big.Int).Quo(scaled.Num(), scaled.Denom()).String()
	if len(digits) <= d {
		digits = strings.Repeat("0", d+1-len(digits)) + digits
	}
	return digits[:len(digits)-d] + "." + digits[len(digits)-d:]
}

// group puts a comma between each three digits of an integer, from the right.
func group(digits string) string {
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}
