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
func FormatPrice(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	a := math.Abs(v)
	if a >= 1e6 {
		return FormatNum(v)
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

// FormatVolume is the legend's volume: under 1,000 as is (up to 2 decimals), then 2 decimals
// and a K, M, B or T suffix after a space.
func FormatVolume(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	a := math.Abs(v)
	for _, u := range []struct {
		div float64
		s   string
	}{{1e12, " T"}, {1e9, " B"}, {1e6, " M"}, {1e3, " K"}} {
		if a >= u.div {
			return strconv.FormatFloat(v/u.div, 'f', 2, 64) + u.s
		}
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// FormatChange is the legend's change from prev to cur: the absolute change in price digits
// with a sign, then the percent in parentheses. It is empty when prev is 0 or NaN.
func FormatChange(prev, cur float64) string {
	if prev == 0 || math.IsNaN(prev) || math.IsNaN(cur) || math.IsInf(prev, 0) || math.IsInf(cur, 0) {
		return ""
	}
	d := cur - prev
	pct := d / math.Abs(prev) * 100
	sign := ""
	switch {
	case d > 0:
		sign = "+"
	case d < 0:
		sign = "−"
	}
	return sign + FormatPrice(math.Abs(d)) + " (" + sign + FormatIndexed(math.Abs(pct)) + "%)"
}

// quoteSuffixes are the quote assets VolumeUnit strips, longest first.
var quoteSuffixes = []string{"FDUSD", "USDT", "USDC", "BUSD", "TUSD", "USD", "EUR", "GBP", "TRY", "BTC", "ETH", "BNB"}

// VolumeUnit is the base asset of symbol, the unit of its volume: the exchange prefix and the
// first matching quote suffix removed. It is empty when no known quote suffix matches.
func VolumeUnit(symbol string) string {
	if i := strings.LastIndexByte(symbol, ':'); i >= 0 {
		symbol = symbol[i+1:]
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
