package indicators

import (
	"context"
	"math"
	"testing"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// A stock's daily, weekly or monthly value is on the chart's bar that its last session closes with, and counts from
// that close on. Where the close isn't known for a fact, it waits for midnight UTC as before.
func TestAStocksDayEndsWithItsSession(t *testing.T) {
	utc := func(s string) int64 {
		x, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return x.Unix()
	}
	type day struct{ date, from, to, on string } // its bars, and the bar that has its value, "" for none
	for _, c := range []struct {
		name, symbol, tf, htf string
		days                  []day
		close                 string // the newest day's value is there at this moment, and not a second before
	}{
		{"New York in winter", "US:AAPL", "5m", "1D", []day{
			{"2026-12-14", "2026-12-14 14:30", "2026-12-14 21:00", "2026-12-14 20:55"}, {"2026-12-15", "2026-12-15 14:30", "2026-12-15 21:00", "2026-12-15 20:55"}}, "2026-12-15 21:00"},
		{"New York in summer", "US:AAPL", "30m", "1D", []day{
			{"2026-07-14", "2026-07-14 13:30", "2026-07-14 20:00", "2026-07-14 19:30"}, {"2026-07-15", "2026-07-15 13:30", "2026-07-15 20:00", "2026-07-15 19:30"}}, "2026-07-15 20:00"},
		{"with post-market bars", "US:AAPL", "30m", "1D", []day{
			{"2026-12-14", "2026-12-14 09:00", "2026-12-15 01:00", "2026-12-14 20:30"}, {"2026-12-15", "2026-12-15 09:00", "2026-12-15 22:00", "2026-12-15 20:30"}}, "2026-12-15 21:00"},
		{"the half day after Thanksgiving", "US:AAPL", "15m", "1D", []day{
			{"2026-11-25", "2026-11-25 14:30", "2026-11-25 21:00", "2026-11-25 20:45"}, {"2026-11-27", "2026-11-27 14:30", "2026-11-27 18:00", "2026-11-27 17:45"}}, "2026-11-27 18:00"},
		{"NSE", "NSE:TCS", "5m", "1D", []day{
			{"2026-12-14", "2026-12-14 03:45", "2026-12-14 10:00", "2026-12-14 09:55"}, {"2026-12-15", "2026-12-15 03:45", "2026-12-15 10:00", "2026-12-15 09:55"}}, "2026-12-15 10:10"},
		// By midnight UTC the 14th's value came on a bar of the 15th.
		{"Sydney", "YAHOO:BHP.AX", "15m", "1D", []day{
			{"2026-12-14", "2026-12-13 23:00", "2026-12-14 05:00", "2026-12-14 04:45"}, {"2026-12-15", "2026-12-14 23:00", "2026-12-15 05:00", "2026-12-15 04:45"}}, "2026-12-15 05:11"},
		{"London, with the auction's bar", "YAHOO:VOD.L", "5m", "1D", []day{
			{"2026-12-14", "2026-12-14 08:00", "2026-12-14 16:40", "2026-12-14 16:35"}, {"2026-12-15", "2026-12-15 08:00", "2026-12-15 16:40", "2026-12-15 16:35"}}, "2026-12-15 16:36"},
		{"London's half day, without one", "YAHOO:VOD.L", "5m", "1D", []day{
			{"2026-12-23", "2026-12-23 08:00", "2026-12-23 16:30", "2026-12-23 16:25"}, {"2026-12-24", "2026-12-24 08:00", "2026-12-24 12:30", "2026-12-24 12:25"}}, "2026-12-24 12:36"},
		{"Xetra", "YAHOO:SAP.DE", "15m", "1D", []day{
			{"2026-12-14", "2026-12-14 08:00", "2026-12-14 16:30", "2026-12-14 16:15"}, {"2026-12-15", "2026-12-15 08:00", "2026-12-15 16:30", "2026-12-15 16:15"}}, "2026-12-15 16:36"},
		{"a week whose Friday is shut", "US:AAPL", "1h", "1W", []day{
			{"2026-03-30", "2026-03-30 13:30", "2026-03-30 20:30", ""}, {"", "2026-04-02 13:30", "2026-04-02 20:30", "2026-04-02 19:30"}}, "2026-04-02 20:00"},
		{"a year without a list", "NSE:TCS", "5m", "1D", []day{
			{"2027-03-01", "2027-03-01 03:45", "2027-03-01 10:00", "2027-03-01 09:55"}, {"2027-03-02", "2027-03-02 03:45", "2027-03-02 10:00", "2027-03-02 09:55"}}, "2027-03-03 00:00"},
		{"a future, whose daily bars have other hours", "CME:NQ1!", "1h", "1D", []day{
			{"2026-12-15", "2026-12-14 23:00", "2026-12-15 22:00", "2026-12-15 21:00"}}, "2026-12-16 00:00"},
		{"crypto", "BINANCE:BTCUSDT", "1h", "1D", []day{
			{"2026-12-15", "2026-12-15 00:00", "2026-12-16 00:00", "2026-12-15 23:00"}}, "2026-12-16 00:00"},
	} {
		step := series.MustParseTf(c.tf).Seconds
		var cb, hb []series.Candle
		var want []float64
		for _, d := range c.days {
			if d.date != "" {
				hb = append(hb, series.Candle{Time: utc(d.date + " 00:00"), Close: float64(len(hb) + 1)})
			}
			for at := utc(d.from); at < utc(d.to); at += step {
				v := math.NaN()
				if d.on != "" && at == utc(d.on) {
					v = float64(len(hb))
				}
				cb, want = append(cb, series.Candle{Time: at}), append(want, v)
			}
		}
		sp := spec("c", "sma", map[string]any{"length": 1.0})
		sp.TF = c.htf
		values := func(hb []series.Candle, now int64) []float64 {
			res, err := RunAsOf(context.Background(), Registry{}, []Spec{sp}, cb, c.tf, func(string) ([]series.Candle, error, bool) { return hb, nil, true },
				Times{Symbol: c.symbol, AsOf: func(string) int64 { return now }}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return res[0].Lines[0].Values
		}
		close := utc(c.close)
		if got := values(hb, close); !sameFloats(got, want) {
			t.Errorf("%s: %v, want %v", c.name, got, want)
		}
		before := append([]float64(nil), want...)
		for i := len(before) - 1; i >= 0; i-- {
			if before[i] == float64(len(hb)) {
				before[i] = math.NaN()
				break
			}
		}
		if got := values(hb, close-1); !sameFloats(got, before) {
			t.Errorf("%s, a second before the close: %v, want %v", c.name, got, before)
		}
		b := Bars{List: hb, Tf: c.htf, Symbol: c.symbol}
		if n, m := Closed(b, close), Closed(b, close-1); n != len(hb) || m != len(hb)-1 {
			t.Errorf("%s: %d bars have closed at the close and %d before it, of %d", c.name, n, m, len(hb))
		}
	}
}

func BenchmarkMapDailyToChart(b *testing.B) {
	day := time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	var hb, cb []series.Candle
	for d := range int64(2000) {
		hb = append(hb, series.Candle{Time: day + d*86400, Close: 1})
		for h := range int64(24) {
			cb = append(cb, series.Candle{Time: day + d*86400 + h*3600})
		}
	}
	res := ta.NewResult().Set("value", make([]float64, len(hb)))
	for _, symbol := range []string{"", "US:AAPL"} {
		b.Run(symbol, func(b *testing.B) {
			for range b.N {
				MapToChart(res, Bars{List: hb, Tf: "1D", Symbol: symbol}, Bars{List: cb, Tf: "1h"}, true, day)
			}
		})
	}
}
