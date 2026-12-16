package providers

import (
	"encoding/json"
	"testing"
)

// While a market is open Yahoo ends a chart of bars within the day with the last price as a row of its own:
// stamped with the last trade's time, the price as open, high, low and close, and no volume. The row before it
// is the forming bar, with the bar's own open, high, low and volume. Seen on 16 Dec 2026 at 15:17 UTC for
// AAPL: the hour's chart ended with 14:30's bar as 325.55 four times and no volume, while the five-minute
// bars of that hour opened at 326.575, went to 327.315 and 323.20 and had 8 million shares (tradingview.com's
// hour: 326.61, 327.31, 323.20). On the bars' grid the last price's row fell on the forming bar and took its
// place. It is that bar's close, and its high or low when it is outside them.
func TestYahooLastPriceRowJoinsTheFormingBar(t *testing.T) {
	const (
		open  = 1797431400 // 16 Dec 2026 09:30 New York, 14:30 UTC
		close = open + 23400
		h1930 = open - 86400 + 5*3600 // the day before's last two hours
		h2030 = open - 86400 + 6*3600
		m1510 = open + 40*60
		m1515 = open + 45*60
	)
	type bar = [6]float64
	cases := []struct {
		name, tf string
		ext      bool
		traded   int64
		rows     []bar
		want     []bar
	}{
		{"the forming hour keeps its open, high, low and volume", "1h", false, open + 47*60 + 20,
			[]bar{{h2030, 329.69, 330.375, 327.63, 327.63, 4713334}, {open, 326.575, 327.315, 323.20, 325.60, 8620000}, {open + 47*60 + 20, 325.55, 325.55, 325.55, 325.55, 0}},
			[]bar{{h2030, 329.69, 330.375, 327.63, 327.63, 4713334}, {open, 326.575, 327.315, 323.20, 325.55, 8620000}}},
		{"the forming five minutes too", "5m", false, m1515 + 110,
			[]bar{{m1510, 326.675, 327.315, 325.925, 326.05, 908993}, {m1515, 326.04, 326.10, 325.40, 325.52, 240000}, {m1515 + 110, 325.49, 325.49, 325.49, 325.49, 0}},
			[]bar{{m1510, 326.675, 327.315, 325.925, 326.05, 908993}, {m1515, 326.04, 326.10, 325.40, 325.49, 240000}}},
		{"a last price under the bar's low is its low", "5m", false, m1515 + 110,
			[]bar{{m1515, 326.04, 326.10, 325.40, 325.52, 240000}, {m1515 + 110, 325.31, 325.31, 325.31, 325.31, 0}},
			[]bar{{m1515, 326.04, 326.10, 325.31, 325.31, 240000}}},
		{"and one over its high the high", "5m", false, m1515 + 110,
			[]bar{{m1515, 326.04, 326.10, 325.40, 325.52, 240000}, {m1515 + 110, 326.20, 326.20, 326.20, 326.20, 0}},
			[]bar{{m1515, 326.04, 326.20, 325.40, 326.20, 240000}}},
		// An index has no volume in any bar: its forming bar still keeps its open, high and low.
		{"an index's forming bar", "5m", false, m1515 + 110,
			[]bar{{m1515, 25900, 25910, 25890, 25905, 0}, {m1515 + 110, 25907, 25907, 25907, 25907, 0}},
			[]bar{{m1515, 25900, 25910, 25890, 25907, 0}}},
		// A bar that has just opened has no row yet but the last price's: that row is the bar.
		{"the first seconds of a bar", "5m", false, m1515 + 4,
			[]bar{{m1510, 326.675, 327.315, 325.925, 326.05, 908993}, {m1515 + 4, 326.04, 326.04, 326.04, 326.04, 0}},
			[]bar{{m1510, 326.675, 327.315, 325.925, 326.05, 908993}, {m1515, 326.04, 326.04, 326.04, 326.04, 0}}},
		// A last row with trades in it is the forming bar itself, as Yahoo sends it for some symbols.
		{"a last row with volume takes the bar's place", "5m", false, m1515 + 110,
			[]bar{{m1515, 326.04, 326.10, 325.40, 325.52, 240000}, {m1515 + 110, 326.04, 326.12, 325.40, 325.49, 250000}},
			[]bar{{m1515, 326.04, 326.12, 325.40, 325.49, 250000}}},
		// A daily chart ends the same way: the day's forming bar, then the last price on the same date. The day
		// keeps its open, high, low and volume.
		{"the forming day", "1D", false, open + 47*60 + 20,
			[]bar{{open - 86400, 332.21, 333.38, 327.63, 327.68, 39915900}, {open, 326.575, 327.315, 323.20, 325.60, 8620000}, {open + 47*60 + 20, 325.55, 325.55, 325.55, 325.55, 0}},
			[]bar{{open - 86400 - 52200, 332.21, 333.38, 327.63, 327.68, 39915900}, {open - 52200, 326.575, 327.315, 323.20, 325.55, 8620000}}},
		// Before the open, with extended trading hours, the pre-market's forming bar is treated the same.
		{"the pre-market's forming bar", "5m", true, open - 3600 + 110,
			[]bar{{open - 3600, 326.90, 327.00, 326.80, 326.95, 1200}, {open - 3600 + 110, 326.85, 326.85, 326.85, 326.85, 0}},
			[]bar{{open - 3600, 326.90, 327.00, 326.80, 326.85, 1200}}},
	}
	for _, c := range cases {
		var j yahooChart
		if err := json.Unmarshal(yahooClosed(open, close, c.traded, c.rows...), &j); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		bars, _, _, err := parseYahooRows(&j, c.tf, c.ext)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(bars) != len(c.want) {
			t.Errorf("%s: %d bars, want %d: %+v", c.name, len(bars), len(c.want), bars)
			continue
		}
		for i, b := range bars {
			if got := (bar{float64(b.Time), b.Open, b.High, b.Low, b.Close, b.Volume}); got != c.want[i] {
				t.Errorf("%s: bar %d is %v, want %v", c.name, i, got, c.want[i])
			}
		}
	}
}
