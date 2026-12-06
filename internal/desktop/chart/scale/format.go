package scale

import (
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

// CrosshairTime is the time scale's crosshair label: dateFormat "dd MMM 'yy", then, when the
// time is visible, the time three spaces later. t is chart time (see Shift).
func CrosshairTime(t int64, f TimeFormat) string {
	u := time.Unix(t, 0).UTC()
	switch {
	case !f.TimeVisible:
		return u.Format("02 Jan '06")
	case f.SecondsVisible:
		return u.Format("02 Jan '06   15:04:05")
	}
	return u.Format("02 Jan '06   15:04")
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
