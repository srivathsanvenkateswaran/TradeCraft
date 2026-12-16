package providers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// yahooClosed is a chart reply for New York's stocks with the regular session's start and end, the time of
// the last trade and the rows (stamp, open, high, low, close, volume).
func yahooClosed(start, end, traded int64, rows ...[6]float64) []byte {
	cols := make([]string, 6)
	for _, r := range rows {
		for i, v := range r {
			cols[i] += fmt.Sprintf("%v,", v)
		}
	}
	for i := range cols {
		cols[i] = "[" + strings.TrimSuffix(cols[i], ",") + "]"
	}
	return []byte(fmt.Sprintf(`{"chart":{"result":[{"meta":{"gmtoffset":-18000,"exchangeTimezoneName":"America/New_York","regularMarketTime":%d,`+
		`"currentTradingPeriod":{"regular":{"start":%d,"end":%d}}},`+
		`"timestamp":%s,"indicators":{"quote":[{"open":%s,"high":%s,"low":%s,"close":%s,"volume":%s}]}}],"error":null}}`,
		traded, start, end, cols[0], cols[1], cols[2], cols[3], cols[4], cols[5]))
}

// After the close Yahoo ends a chart of bars within the day with a row stamped at the close itself: the
// closing price as open, high, low and close, and no volume (seen on 16 Dec 2026 for AAPL: 5m bars to 20:55
// UTC, then 21:00 with 327.68 four times and 0). It is the session's closing price and no bar. On the hour's
// grid it fell on the last hour's bar and took its place, so the chart's last hour of 15 Dec was one flat
// price without volume; on five minutes it was a bar after the session's end. It belongs in the last bar: that
// bar's close, and its high or low when it is outside them.
func TestYahooClosingPriceRowIsNoBar(t *testing.T) {
	const (
		open  = 1797345000 // 15 Dec 2026 09:30 New York, 14:30 UTC
		close = 1797368400 // 16:00 New York, 21:00 UTC
		h1930 = open + 5*3600
		h2030 = open + 6*3600
		m2050 = close - 600
		m2055 = close - 300
	)
	type bar = [6]float64
	cases := []struct {
		name, tf   string
		start, end int64
		traded     int64
		rows       []bar
		want       []bar
	}{
		{"the last hour keeps its prices and volume", "1h", open, close, close,
			[]bar{{h1930, 330.04, 330.30, 329.55, 329.70, 2697610}, {h2030, 329.70, 329.95, 327.63, 327.63, 5900000}, {close, 327.68, 327.68, 327.68, 327.68, 0}},
			[]bar{{h1930, 330.04, 330.30, 329.55, 329.70, 2697610}, {h2030, 329.70, 329.95, 327.63, 327.68, 5900000}}},
		{"no bar opens at the close", "5m", open, close, close,
			[]bar{{m2050, 328.65, 328.89, 328.31, 328.48, 999823}, {m2055, 328.45, 328.53, 327.63, 327.63, 2276886}, {close, 327.68, 327.68, 327.68, 327.68, 0}},
			[]bar{{m2050, 328.65, 328.89, 328.31, 328.48, 999823}, {m2055, 328.45, 328.53, 327.63, 327.68, 2276886}}},
		// A closing price above the last bar's high is its high too.
		{"a closing price over the last bar's high", "5m", open, close, close,
			[]bar{{m2055, 328.45, 328.53, 327.63, 328.50, 2276886}, {close + 1, 328.60, 328.60, 328.60, 328.60, 0}},
			[]bar{{m2055, 328.45, 328.60, 327.63, 328.60, 2276886}}},
		// The day after, before the next open: the trading period Yahoo names is the next day's, the row is
		// still at a session's end.
		{"read the next morning", "5m", open + 86400, close + 86400, close,
			[]bar{{m2055, 328.45, 328.53, 327.63, 327.63, 2276886}, {close, 327.68, 327.68, 327.68, 327.68, 0}},
			[]bar{{m2055, 328.45, 328.53, 327.63, 327.68, 2276886}}},
		// While the market is open the last row is the forming bar, stamped with its last trade: it stays.
		{"the forming bar stays", "5m", open, close, m2055 + 42,
			[]bar{{m2050, 328.65, 328.89, 328.31, 328.48, 999823}, {m2055 + 42, 328.45, 328.45, 328.45, 328.45, 100}},
			[]bar{{m2050, 328.65, 328.89, 328.31, 328.48, 999823}, {m2055, 328.45, 328.45, 328.45, 328.45, 100}}},
		// A symbol without volume (an index): a flat first tick of a bar within the session is a bar.
		{"a flat bar without volume within the session stays", "5m", open, close, m2055 + 3,
			[]bar{{m2050, 25900, 25910, 25890, 25905, 0}, {m2055 + 3, 25906, 25906, 25906, 25906, 0}},
			[]bar{{m2050, 25900, 25910, 25890, 25905, 0}, {m2055, 25906, 25906, 25906, 25906, 0}}},
		// A closing price with nothing before it is left out.
		{"alone", "5m", open, close, close,
			[]bar{{close, 327.68, 327.68, 327.68, 327.68, 0}},
			nil},
	}
	// With extended trading hours the chart goes on after the close, and a flat first bar of the post-market
	// at 16:00 is a bar: Yahoo's bars outside the session often have no volume.
	var j yahooChart
	if err := json.Unmarshal(yahooClosed(open, close, close+20,
		bar{m2055, 328.45, 328.53, 327.63, 327.63, 2276886}, bar{close + 20, 327.70, 327.70, 327.70, 327.70, 0}), &j); err != nil {
		t.Fatal(err)
	}
	if bars, _, _, err := parseYahooRows(&j, "5m", true); err != nil || len(bars) != 2 || bars[1].Time != close || bars[0].Close != 327.63 {
		t.Errorf("with extended hours the bars are %+v (%v), want the post-market's first bar at the close", bars, err)
	}
	for _, c := range cases {
		bars, err := parseYahoo(yahooClosed(c.start, c.end, c.traded, c.rows...), c.tf)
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
