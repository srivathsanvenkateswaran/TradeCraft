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

// Amount is a large number in three figures with its letter: 1.2T, 340B, 56.1M, 12.3K, and 950 as it is.
func Amount(v float64) string {
	a := math.Abs(v)
	unit, suffix := 1.0, ""
	switch {
	case a >= 1e12:
		unit, suffix = 1e12, "T"
	case a >= 1e9:
		unit, suffix = 1e9, "B"
	case a >= 1e6:
		unit, suffix = 1e6, "M"
	case a >= 1e3:
		unit, suffix = 1e3, "K"
	}
	x := a / unit
	decimals := 2
	switch {
	case x >= 100:
		decimals = 0
	case x >= 10:
		decimals = 1
	}
	s := strconv.FormatFloat(x, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if v < 0 && s != "0" {
		s = "−" + s
	}
	return s + suffix
}

// Percent is a change in percent with its sign and two decimals, and which way it went: 1 up, -1 down, 0
// for one that rounds to none.
func Percent(v float64) (text string, dir int) {
	s := strconv.FormatFloat(math.Abs(v), 'f', 2, 64) + "%"
	switch {
	case s == "0.00%" || math.IsNaN(v):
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
