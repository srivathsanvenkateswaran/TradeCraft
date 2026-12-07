package shell

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/series"
)

// defaultFavourites are the intervals with a button in the header until the user stars others: today's
// browser version's TF_QUICK. tradingview.com itself starts with none.
var defaultFavourites = []string{"1m", "5m", "15m", "1h", "4h", "1D", "1W"}

// maxMinutes is the largest number that is an interval on its own: tradingview.com's change-interval box
// reads 1440 as 24 hours and says "Not applicable" to 1441.
const maxMinutes = 1440

var typedTf = regexp.MustCompile(`^(\d*)([smhdwSMHDW]?)$`)

// normalizeTf is the interval a person typed, in the form the state has: "4H" is "4h", "1d" is "1D" and
// "D" is "1D". A number alone is minutes, as on tradingview.com: "240" is "4h", "90" is "90m", and over
// 1440 it is nothing. With a letter, m is minutes and M months; h, s, d and w are the same in either case.
// It is also what a page address's interval goes through (stage 1c).
func normalizeTf(s string) (string, error) {
	m := typedTf.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil || m[1] == "" && m[2] == "" {
		return "", fmt.Errorf("%q isn't an interval", s)
	}
	digits, unit := m[1], m[2]
	switch unit {
	case "":
		n, err := strconv.Atoi(digits)
		if err != nil || n < 1 || n > maxMinutes {
			return "", fmt.Errorf("%q isn't a number of minutes from 1 to %d", s, maxMinutes)
		}
		if n%60 == 0 {
			return strconv.Itoa(n/60) + "h", nil
		}
		return digits + "m", nil
	case "d", "D", "w", "W":
		unit = strings.ToUpper(unit)
	case "h", "H", "s", "S":
		unit = strings.ToLower(unit)
	}
	if digits == "" {
		// Only a day, a week and a month have a name of their own.
		if unit != "D" && unit != "W" && unit != "M" {
			return "", fmt.Errorf("%q isn't an interval", s)
		}
		digits = "1"
	}
	tf, err := series.ParseTf(digits + unit)
	if err != nil {
		return "", err
	}
	return tfOf(tf), nil
}

// tfOf is a parsed interval in the form the state has: its number and its unit.
func tfOf(tf series.TF) string { return strconv.FormatInt(tf.N, 10) + tf.Unit }

// ticker is an id without its exchange: "BINANCE:BTCUSDT" is "BTCUSDT", and a spread
// "SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT" is "BTCUSDT/ETHUSDT", as web/js/api.js's ticker has it.
func ticker(id string) string {
	last := func(s string) string { return s[strings.LastIndexByte(s, ':')+1:] }
	if rest, ok := strings.CutPrefix(id, "SPREAD:"); ok {
		var b strings.Builder
		for _, part := range strings.Split(rest, " ") {
			b.WriteString(last(part))
		}
		return b.String()
	}
	return last(id)
}

// tfLabel is an interval as a button of tradingview.com's header says it: "5m", "1h", and "D", "W" and
// "M" for one day, week and month.
func tfLabel(tf string) string {
	if t, err := series.ParseTf(tf); err == nil && t.N == 1 && (t.Unit == "D" || t.Unit == "W" || t.Unit == "M") {
		return t.Unit
	}
	return tf
}

var unitNames = map[string]string{"s": "second", "m": "minute", "h": "hour", "D": "day", "W": "week", "M": "month"}

// tfName is an interval in words, as tradingview.com's interval menu and tooltips say it: "5 minutes".
func tfName(tf string) string {
	t, err := series.ParseTf(tf)
	if err != nil {
		return tf
	}
	name := strconv.FormatInt(t.N, 10) + " " + unitNames[t.Unit]
	if t.N != 1 {
		name += "s"
	}
	return name
}

// sortTfs puts intervals in the order of their length, the shortest first, which is the order of
// tradingview.com's starred intervals. What isn't an interval goes last.
func sortTfs(tfs []string) {
	length := func(tf string) int64 {
		if t, err := series.ParseTf(tf); err == nil {
			return t.Seconds
		}
		return 1 << 62
	}
	slices.SortStableFunc(tfs, func(a, b string) int {
		switch la, lb := length(a), length(b); {
		case la < lb:
			return -1
		case la > lb:
			return 1
		}
		return 0
	})
}
