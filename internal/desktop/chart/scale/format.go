package scale

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// FormatPrice is fmtPrice in web/js/api.js (en-US): 1.23M / B / T from a million, otherwise up
// to 2 decimals from 100, 4 from 1, 6 from 0.01 and 8 below that, never fewer than 2, with
// thousands separators. The browser chart formats every price label with it.
func FormatPrice(v float64) string { return formatUpTo(v, Precision(v)) }

// formatUpTo is FormatPrice with at most d decimals.
func formatUpTo(v float64, d int) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	if math.Abs(v) >= 1e6 {
		return FormatNum(v)
	}
	s := strconv.FormatFloat(v, 'f', d, 64)
	// toLocaleString with maximumFractionDigits d and minimum 2: trim zeros past 2 decimals.
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		end := len(s)
		for end > dot+3 && s[end-1] == '0' {
			end--
		}
		s = s[:end]
	}
	return groupThousands(s)
}

// FormatValue is an indicator's value: FormatPrice with the minus sign U+2212 where the browser version has
// a hyphen. tradingview.com prints an indicator's values with it, in the legend and on the axis ("−168.34"),
// as FormatIndexed and FormatChange do. FormatVolume has it too.
func FormatValue(v float64) string { return minus(FormatPrice(v)) }

// FormatValueUpTo is an indicator's value in a symbol's price precision: FormatValue with at most d
// decimals, d being the symbol's (Precision of its last close), and at least 2.
func FormatValueUpTo(v float64, d int) string { return minus(formatUpTo(v, d)) }

// FormatFixed is a price or an indicator's value with exactly d decimals, thousands separators and the minus sign
// U+2212: TradingView's format of a symbol's prices, and of an oscillator with its own precision ("43.48",
// "−500.00").
func FormatFixed(v float64, d int) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	return minus(groupThousands(strconv.FormatFloat(v, 'f', d, 64)))
}

// minus is s with the minus sign U+2212 for a hyphen before a number.
func minus(s string) string {
	if strings.HasPrefix(s, "-") {
		return "−" + s[1:]
	}
	return s
}

// FormatNum is fmtNum in web/js/api.js with its default 2 decimals.
func FormatNum(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	a := math.Abs(v)
	switch {
	case a >= 1e12:
		return strconv.FormatFloat(v/1e12, 'f', 2, 64) + "T"
	case a >= 1e9:
		return strconv.FormatFloat(v/1e9, 'f', 2, 64) + "B"
	case a >= 1e6:
		return strconv.FormatFloat(v/1e6, 'f', 2, 64) + "M"
	case a >= 1e4:
		return strconv.FormatFloat(v/1e3, 'f', 1, 64) + "K"
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// FormatPct is fmtPct in web/js/api.js: a sign, 2 decimals and %.
func FormatPct(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	s := strconv.FormatFloat(v, 'f', 2, 64) + "%"
	if v >= 0 {
		s = "+" + s
	}
	return s
}

func groupThousands(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	intPart, frac := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, frac = s[:dot], s[dot:]
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	b.WriteString(frac)
	return b.String()
}

// CrosshairTime is the time scale's crosshair label: TradingView's weekday, then Lightweight
// Charts' dateFormat "dd MMM 'yy" and, when the time is visible, the time three spaces later. t
// is chart time (see Shift).
func CrosshairTime(t int64, f TimeFormat) string {
	u := time.Unix(t, 0).UTC()
	switch {
	case !f.TimeVisible:
		return u.Format("Mon 02 Jan '06")
	case f.SecondsVisible:
		return u.Format("Mon 02 Jan '06   15:04:05")
	}
	return u.Format("Mon 02 Jan '06   15:04")
}

// FormatPercent is the percent axis' label: FormatIndexed and %.
func FormatPercent(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	return FormatIndexed(v) + "%"
}

// FormatIndexed is the index axis' label, PriceFormatter(100, 1).format: 2 decimals without
// thousands separators, and the minus sign U+2212, which is as wide as a plus.
func FormatIndexed(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	sign := ""
	if v < 0 {
		sign = "−"
	}
	// Round v*100 half up as the library does; %.2f rounds 0.125 to 0.12.
	a := math.Abs(v)
	whole := math.Floor(a)
	frac := math.Round(a*100) - whole*100
	if frac >= 100 {
		whole, frac = whole+1, frac-100
	}
	return fmt.Sprintf("%s%.0f.%02.0f", sign, whole, frac)
}

// FormatVolume is a volume as tradingview.com has it in the legend and on the price axis: a whole number under
// 1,000, then up to 2 decimals and a K, M, B or T suffix after a space ("533", "3.7 K", "31.08 K"). A value that
// rounds up to 1,000 of a unit prints in the next unit; T is the last, so it just grows.
func FormatVolume(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	divs := []float64{1, 1e3, 1e6, 1e9, 1e12}
	suffix := []string{"", " K", " M", " B", " T"}
	a := math.Abs(v)
	i := 0
	for i < len(divs)-1 && a >= divs[i+1] {
		i++
	}
	// Rounding can reach 1,000 of this unit; use the next one then.
	if i == 0 && math.Round(a) >= 1000 || i > 0 && i < len(divs)-1 && math.Round(a/divs[i]*100)/100 >= 1000 {
		i++
	}
	if i == 0 {
		s := strconv.FormatFloat(v, 'f', 0, 64)
		if s == "-0" {
			return "0"
		}
		return minus(s)
	}
	s := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v/divs[i], 'f', 2, 64), "0"), ".")
	return minus(s + suffix[i])
}

// FormatChange is the legend's change from prev to cur: the absolute change in price digits
// with a sign, then the percent in parentheses with the same sign, also when it prints as zero
// ("−0.01 (−0.00%)", as on tradingview.com). A change too small to show has no sign. It is
// empty when prev is 0 or NaN.
func FormatChange(prev, cur float64) string { return formatChange(prev, cur, FormatPrice) }

// FormatChange is the function of that name with the change as the scale writes prices.
func (c Conv) FormatChange(prev, cur float64) string { return formatChange(prev, cur, c.price) }

func formatChange(prev, cur float64, price func(float64) string) string {
	if prev == 0 || math.IsNaN(prev) || math.IsNaN(cur) || math.IsInf(prev, 0) || math.IsInf(cur, 0) {
		return ""
	}
	d := cur - prev
	abs := price(math.Abs(d))
	pct := FormatIndexed(math.Abs(d) / math.Abs(prev) * 100)
	sign := ""
	switch {
	case !strings.ContainsAny(abs+pct, "123456789"): // the sign follows the printed digits
	case d > 0:
		sign = "+"
	case d < 0:
		sign = "−"
	}
	return sign + abs + " (" + sign + pct + "%)"
}

// quoteSuffixes are the quote assets VolumeUnit strips, longest first. TUSD is left out: only
// Binance lists TUSD pairs, and elsewhere stripping it before USD would turn DOTUSD into "DO".
var quoteSuffixes = []string{"FDUSD", "USDT", "USDC", "BUSD", "USD", "EUR", "GBP", "TRY", "BTC", "ETH", "BNB"}

// VolumeUnit is the base asset of symbol, the unit of its volume: the exchange prefix and the
// first matching quote suffix removed. It is empty when no known quote suffix matches.
func VolumeUnit(symbol string) string {
	binance := strings.HasPrefix(symbol, "BINANCE:")
	if i := strings.LastIndexByte(symbol, ':'); i >= 0 {
		symbol = symbol[i+1:]
	}
	if binance && len(symbol) > len("TUSD") && strings.HasSuffix(symbol, "TUSD") {
		return symbol[:len(symbol)-len("TUSD")]
	}
	for _, q := range quoteSuffixes {
		if len(symbol) > len(q) && strings.HasSuffix(symbol, q) {
			return symbol[:len(symbol)-len(q)]
		}
	}
	return ""
}

// Shift is what web/js/chart.js adds to bar times before handing them to the chart: the local
// UTC offset now, for intraday timeframes, so the axis reads local time; zero for D and up.
// The chart then does all calendar maths in UTC on the shifted times, as Lightweight Charts
// does.
func Shift(intraday bool, now time.Time) int64 {
	if !intraday {
		return 0
	}
	_, off := now.Zone()
	return int64(off)
}
