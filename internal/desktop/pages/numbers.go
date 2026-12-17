package pages

import (
	"math"
	"strconv"
	"strings"
)

// How the pages write numbers: the screener's cells and the heatmap's tiles and card.

// Grouped writes the digits before the point with a comma every three: "47,884.32".
func Grouped(s string) string {
	whole, rest := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		whole, rest = s[:i], s[i:]
	}
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String() + rest
}

// Price is a price in the decimals its size asks for (P): a screen's row and a heatmap's tile don't say
// their symbol's decimals, so 2 from 10 up, up to 4 under that and 8 under a cent, as the watchlist's
// prices come out. A minus is U+2212, as tradingview.com's.
func Price(v float64) string {
	a := math.Abs(v)
	var s string
	switch {
	case a >= 10 || a == 0:
		s = strconv.FormatFloat(a, 'f', 2, 64)
	case a >= 1:
		s = strconv.FormatFloat(a, 'f', 4, 64)
		for strings.HasSuffix(s, "0") && len(s)-strings.IndexByte(s, '.') > 3 {
			s = s[:len(s)-1]
		}
	case a >= 0.01:
		s = strconv.FormatFloat(a, 'f', 4, 64)
	default:
		s = strings.TrimRight(strconv.FormatFloat(a, 'f', 8, 64), "0")
	}
	s = Grouped(s)
	if v < 0 {
		s = "−" + s
	}
	return s
}

// Amount is a large number in three figures with its letter: 1.2T, 340B, 56.1M, 12.3K, and 950 as it is. A
// number that rounds to a thousand of its unit is written in the next one: 1M, not 1000K.
func Amount(v float64) string {
	a := math.Abs(v)
	units := [...]float64{1, 1e3, 1e6, 1e9, 1e12}
	i := 0
	for i < len(units)-1 && a >= units[i+1] {
		i++
	}
	var s string
	for {
		x := a / units[i]
		decimals := 2
		switch {
		case x >= 100:
			decimals = 0
		case x >= 10:
			decimals = 1
		}
		s = strconv.FormatFloat(x, 'f', decimals, 64)
		if s != "1000" || i == len(units)-1 {
			break
		}
		i++
	}
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if v < 0 && s != "0" {
		s = "−" + s
	}
	return s + [...]string{"", "K", "M", "B", "T"}[i]
}

// Percent is a change in percent with its sign and two decimals, and which way it went: 1 up, -1 down, 0
// for one that rounds to none. No value (NaN) is "—", as the app's other tables write it.
func Percent(v float64) (text string, dir int) {
	if math.IsNaN(v) {
		return "—", 0
	}
	s := strconv.FormatFloat(math.Abs(v), 'f', 2, 64) + "%"
	switch {
	case s == "0.00%":
		return "0.00%", 0
	case v > 0:
		return "+" + s, 1
	}
	return "−" + s, -1
}

// Ticker is a symbol without its exchange: "AAPL" for "US:AAPL".
func Ticker(symbol string) string {
	if i := strings.IndexByte(symbol, ':'); i >= 0 {
		return symbol[i+1:]
	}
	return symbol
}

// Money is a figure of a statement, a report or a calendar as tradingview.com's legend writes a volume
// (measurements 29.1): from a thousand up to two decimals, without a 0 at the end, and a space before K, M, B or
// T ("416.2 B", "37.18 K", "3.88 T"); under a thousand with two decimals, as an EPS is ("6.08"). A number that
// rounds up to a thousand of its unit is written in the next one. A fall has U+2212, and no value is "—". (P)
// for the statements and the calendars, whose figures weren't measured: Amount is the screener's shorter form.
func Money(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	a := math.Abs(v)
	units := [...]float64{1, 1e3, 1e6, 1e9, 1e12}
	i := 0
	for i < len(units)-1 && a >= units[i+1] {
		i++
	}
	if i < len(units)-1 && math.Round(a/units[i]*100)/100 >= 1000 {
		i++
	}
	var s string
	if i == 0 {
		s = strconv.FormatFloat(a, 'f', 2, 64)
	} else {
		s = strings.TrimRight(strings.TrimRight(strconv.FormatFloat(a/units[i], 'f', 2, 64), "0"), ".")
		s += " " + [...]string{"", "K", "M", "B", "T"}[i]
	}
	if v < 0 && strings.Trim(s, "0. KMBT") != "" {
		s = "−" + s
	}
	return s
}

// Figure is a figure of a statement as tradingview.com's financials write it (measurements 49.4): always two
// decimals, and from a thousand up K, M, B or T after a narrow space ("394.33 B", "97.00 B", "−565.00 M",
// "6.11", "0.00"). A number that rounds up to a thousand of its unit is written in the next one; a fall has
// U+2212 and no value is "—".
func Figure(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	a := math.Abs(v)
	units := [...]float64{1, 1e3, 1e6, 1e9, 1e12}
	i := 0
	for i < len(units)-1 && a >= units[i+1] {
		i++
	}
	if i < len(units)-1 && math.Round(a/units[i]*100)/100 >= 1000 {
		i++
	}
	s := strconv.FormatFloat(a/units[i], 'f', 2, 64)
	if i > 0 {
		s += " " + [...]string{"", "K", "M", "B", "T"}[i]
	}
	if v < 0 && strings.Trim(s, "0. KMBT") != "" {
		s = "−" + s
	}
	return s
}
