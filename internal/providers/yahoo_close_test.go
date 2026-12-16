package providers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// yahooClosed is a chart reply for New York's stocks with the regular session's start and end, the time of
// the last trade and the rows (stamp, open, high, low, close, volume).
func yahooClosed(start, end, traded int64, rows ...[6]float64) []byte {
	return yahooPeriod("America/New_York", -18000, start, end, traded, rows...)
}

// yahooPeriod is yahooClosed for any exchange: its zone, the offset Yahoo sends for the day of the request,
// the regular period's start and end, the time of the last trade and the rows.
func yahooPeriod(zone string, gmtoffset int, start, end, traded int64, rows ...[6]float64) []byte {
	cols := make([]string, 6)
	for _, r := range rows {
		for i, v := range r {
			cols[i] += fmt.Sprintf("%v,", v)
		}
	}
	for i := range cols {
		cols[i] = "[" + strings.TrimSuffix(cols[i], ",") + "]"
	}
	return []byte(fmt.Sprintf(`{"chart":{"result":[{"meta":{"gmtoffset":%d,"exchangeTimezoneName":%q,"regularMarketTime":%d,`+
		`"currentTradingPeriod":{"regular":{"start":%d,"end":%d}}},`+
		`"timestamp":%s,"indicators":{"quote":[{"open":%s,"high":%s,"low":%s,"close":%s,"volume":%s}]}}],"error":null}}`,
		gmtoffset, zone, traded, start, end, cols[0], cols[1], cols[2], cols[3], cols[4], cols[5]))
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

// wallAt is a wall-clock time in a zone, as a Unix time.
func wallAt(t *testing.T, zone string, y int, m time.Month, d, hh, mm, ss int) int64 {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(y, m, d, hh, mm, ss, 0, loc).Unix()
}

// closingBars fails unless bars are want (stamp, open, high, low, close, volume).
func closingBars(t *testing.T, name string, bars []series.Candle, want ...[6]float64) {
	t.Helper()
	if len(bars) != len(want) {
		t.Errorf("%s: %d bars, want %d: %+v", name, len(bars), len(want), bars)
		return
	}
	for i, b := range bars {
		if got := ([6]float64{float64(b.Time), b.Open, b.High, b.Low, b.Close, b.Volume}); got != want[i] {
			t.Errorf("%s: bar %d is %v, want %v", name, i, got, want[i])
		}
	}
}

// Forex and crypto trade around the clock: Yahoo names a regular period of nearly a whole day for them (00:00
// to 23:59 of London for EURUSD=X, of UTC for BTC-USD) and their volume is 0 on every bar. Their last row is
// the forming bar, stamped with its last tick, and while that minute has had one price it is flat: at 23:59
// it is a bar, not a closing price, and it stays. Futures' 23-hour session (18:00 to 17:00 in New York)
// still has a close, so it keeps the check.
func TestYahooNoClosingRowAroundTheClock(t *testing.T) {
	type bar = [6]float64
	for _, c := range []struct{ name, zone string }{{"EURUSD=X", "Europe/London"}, {"BTC-USD", "UTC"}} {
		day := wallAt(t, c.zone, 2026, time.December, 15, 0, 0, 0)
		end := day + 23*3600 + 59*60
		raw := yahooPeriod(c.zone, 0, day, end, end+20,
			bar{float64(end - 60), 1.0501, 1.0503, 1.0500, 1.0502, 0},
			bar{float64(end + 20), 1.0510, 1.0510, 1.0510, 1.0510, 0})
		bars, err := parseYahoo(raw, "1m")
		if err != nil {
			t.Fatal(err)
		}
		closingBars(t, c.name+" 1m at 23:59", bars,
			bar{float64(end - 60), 1.0501, 1.0503, 1.0500, 1.0502, 0},
			bar{float64(end), 1.0510, 1.0510, 1.0510, 1.0510, 0})
		// Read in summer, London's period is an hour off in UTC: still nearly a whole day.
		jul := wallAt(t, c.zone, 2026, time.July, 15, 0, 0, 0)
		raw = yahooPeriod(c.zone, 0, jul, jul+86340, end+20,
			bar{float64(end - 60), 1.0501, 1.0503, 1.0500, 1.0502, 0},
			bar{float64(end + 20), 1.0510, 1.0510, 1.0510, 1.0510, 0})
		if bars, _ = parseYahoo(raw, "1m"); len(bars) != 2 {
			t.Errorf("%s read in July: %d bars, want 2: %+v", c.name, len(bars), bars)
		}
	}
	// NQ=F: 18:00 to 17:00 New York. Its closing row at 17:00 is still the last bar's close.
	start := wallAt(t, "America/New_York", 2026, time.December, 14, 18, 0, 0)
	end := wallAt(t, "America/New_York", 2026, time.December, 15, 17, 0, 0)
	bars, err := parseYahoo(yahooPeriod("America/New_York", -18000, start, end, end,
		bar{float64(end - 300), 25010, 25020, 25000, 25005, 1200}, bar{float64(end), 25008, 25008, 25008, 25008, 0}), "5m")
	if err != nil {
		t.Fatal(err)
	}
	closingBars(t, "NQ=F 5m at 17:00", bars, bar{float64(end - 300), 25010, 25020, 25000, 25008, 1200})
}

// The time of day is the exchange's, each date at its own offset. Yahoo names the period of the day of the
// request; a row of the other half of the year is an hour off it in UTC.
func TestYahooClosingRowAcrossAClockChange(t *testing.T) {
	type bar = [6]float64
	const ny = "America/New_York"
	// An older page (yahooBefore) of an illiquid stock, read in July: the period ends 16:00 EDT, 20:00 UTC.
	// The page's last row is the flat, empty minute of 15:00 EST on a December day, also 20:00 UTC: a bar.
	jul := wallAt(t, ny, 2026, time.July, 16, 16, 0, 0)
	w := wallAt(t, ny, 2026, time.December, 15, 15, 0, 0)
	bars, err := parseYahoo(yahooPeriod(ny, -14400, jul-23400, jul, jul,
		bar{float64(w - 60), 5.10, 5.12, 5.10, 5.11, 300}, bar{float64(w), 5.11, 5.11, 5.11, 5.11, 0}), "1m")
	if err != nil {
		t.Fatal(err)
	}
	closingBars(t, "15:00 EST read in July", bars,
		bar{float64(w - 60), 5.10, 5.12, 5.10, 5.11, 300}, bar{float64(w), 5.11, 5.11, 5.11, 5.11, 0})
	// Friday's closing row at 16:00 EDT, read on Monday after the clocks went back (period ends 16:00 EST).
	fri := wallAt(t, ny, 2026, time.October, 30, 16, 0, 0)
	mon := wallAt(t, ny, 2026, time.November, 2, 16, 0, 0)
	bars, _ = parseYahoo(yahooPeriod(ny, -18000, mon-23400, mon, fri,
		bar{float64(fri - 300), 10, 10.2, 9.9, 10.1, 5000}, bar{float64(fri), 10.15, 10.15, 10.15, 10.15, 0}), "5m")
	closingBars(t, "Friday's close read after the change", bars, bar{float64(fri - 300), 10, 10.2, 9.9, 10.15, 5000})
	// And the other way: November's close read in March after the clocks went forward.
	nov := wallAt(t, ny, 2026, time.November, 20, 16, 0, 0)
	mar := wallAt(t, ny, 2027, time.March, 15, 16, 0, 0)
	bars, _ = parseYahoo(yahooPeriod(ny, -14400, mar-23400, mar, nov,
		bar{float64(nov - 300), 10, 10.2, 9.9, 10.1, 5000}, bar{float64(nov), 10.15, 10.15, 10.15, 10.15, 0}), "5m")
	closingBars(t, "November's close read in March", bars, bar{float64(nov - 300), 10, 10.2, 9.9, 10.15, 5000})
}

// The closing price is the close of the session's last bar only. When that bar had no trade (an illiquid
// symbol: no row, or a row without a price), the closing price is that bar, stamped a second before the end,
// and the bar before it keeps its own close and high.
func TestYahooClosingRowAfterAnEmptyLastBar(t *testing.T) {
	const (
		open  = 1797345000 // 15 Dec 2026 09:30 New York
		close = 1797368400 // 16:00 New York
	)
	raw := []byte(fmt.Sprintf(`{"chart":{"result":[{"meta":{"gmtoffset":-18000,"exchangeTimezoneName":"America/New_York",`+
		`"currentTradingPeriod":{"regular":{"start":%d,"end":%d}}},"timestamp":[%d,%d,%d],`+
		`"indicators":{"quote":[{"open":[5.0,null,5.2],"high":[5.1,null,5.2],"low":[4.9,null,5.2],"close":[5.05,null,5.2],"volume":[100,null,0]}]}}],"error":null}}`,
		open, close, close-600, close-300, close))
	bars, err := parseYahoo(raw, "5m")
	if err != nil {
		t.Fatal(err)
	}
	type bar = [6]float64
	closingBars(t, "5m, a null 15:55 row", bars,
		bar{close - 600, 5.0, 5.1, 4.9, 5.05, 100}, bar{close - 300, 5.2, 5.2, 5.2, 5.2, 0})
	// No row at all for the last bar.
	bars, _ = parseYahoo(yahooClosed(open, close, close,
		bar{close - 600, 5.0, 5.1, 4.9, 5.05, 100}, bar{close, 5.2, 5.2, 5.2, 5.2, 0}), "5m")
	closingBars(t, "5m, no 15:55 row", bars,
		bar{close - 600, 5.0, 5.1, 4.9, 5.05, 100}, bar{close - 300, 5.2, 5.2, 5.2, 5.2, 0})
	// On the hour: 14:30's bar was the last with trades, the 15:30 bar is the closing price.
	bars, _ = parseYahoo(yahooClosed(open, close, close,
		bar{open + 5*3600, 5.0, 5.1, 4.9, 5.05, 100}, bar{close, 5.2, 5.2, 5.2, 5.2, 0}), "1h")
	closingBars(t, "1h, no 15:30 row", bars,
		bar{open + 5*3600, 5.0, 5.1, 4.9, 5.05, 100}, bar{open + 6*3600, 5.2, 5.2, 5.2, 5.2, 0})
}
