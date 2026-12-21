package ta

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

func utcSec(t *testing.T, s string) int64 {
	t.Helper()
	x, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		t.Fatal(err)
	}
	return x.Unix()
}

// tradeDay is a day's bars, from and to in UTC as a clock on the wall there would give them, and the trade date
// they belong to. All of it is written down by hand.
type tradeDay struct{ date, from, to string }

// daysCases are the sessions of each exchange. first is whether the first bar opens its day.
var daysCases = []struct {
	name, symbol, tf string
	first            bool
	days             []tradeDay
}{
	{"New York in summer (EDT, UTC-4)", "US:AAPL", "30m", true, []tradeDay{
		{"2026-07-14", "2026-07-14 13:30", "2026-07-14 20:00"}, {"2026-07-15", "2026-07-15 13:30", "2026-07-15 20:00"}, {"2026-07-16", "2026-07-16 13:30", "2026-07-16 20:00"}}},
	{"New York in winter (EST), with pre- and post-market past midnight UTC", "US:AAPL", "30m", true, []tradeDay{
		{"2026-12-15", "2026-12-15 09:00", "2026-12-16 01:00"}, {"2026-12-16", "2026-12-16 09:00", "2026-12-17 01:00"}, {"2026-12-17", "2026-12-17 09:00", "2026-12-18 01:00"}}},
	{"New York from a morning", "US:AAPL", "1m", false, []tradeDay{
		{"2026-12-15", "2026-12-15 16:00", "2026-12-15 21:00"}, {"2026-12-16", "2026-12-16 14:30", "2026-12-16 21:00"}, {"2026-12-17", "2026-12-17 14:30", "2026-12-17 21:00"}}},
	{"New York, the clocks go forward on 8 March", "US:AAPL", "1h", true, []tradeDay{
		{"2026-03-06", "2026-03-06 09:00", "2026-03-07 01:00"}, {"2026-03-09", "2026-03-09 08:00", "2026-03-10 00:00"}, {"2026-03-10", "2026-03-10 08:00", "2026-03-11 00:00"}}},
	{"New York, the clocks go back on 1 November", "US:AAPL", "1h", true, []tradeDay{
		{"2026-10-30", "2026-10-30 08:00", "2026-10-31 00:00"}, {"2026-11-02", "2026-11-02 09:00", "2026-11-03 01:00"}, {"2026-11-03", "2026-11-03 09:00", "2026-11-04 01:00"}}},
	{"New York, Thanksgiving and the half day after it", "US:AAPL", "30m", true, []tradeDay{
		{"2026-11-25", "2026-11-25 09:00", "2026-11-26 01:00"}, {"2026-11-27", "2026-11-27 09:00", "2026-11-27 22:00"}, {"2026-11-30", "2026-11-30 09:00", "2026-12-01 01:00"}}},
	{"New York in a year without a table", "US:AAPL", "1h", true, []tradeDay{
		{"2019-12-17", "2019-12-17 09:00", "2019-12-18 01:00"}, {"2019-12-18", "2019-12-18 09:00", "2019-12-19 01:00"}}},
	{"NSE", "NSE:TCS", "15m", true, []tradeDay{
		{"2026-12-14", "2026-12-14 03:45", "2026-12-14 10:00"}, {"2026-12-15", "2026-12-15 03:45", "2026-12-15 10:00"}, {"2026-12-16", "2026-12-16 03:45", "2026-12-16 10:00"}}},
	{"NSE's 4h bars, the first of which opens at 05:30 there", "YAHOO:TCS.NS", "4h", true, []tradeDay{
		{"2026-12-14", "2026-12-14 00:00", "2026-12-14 12:00"}, {"2026-12-15", "2026-12-15 00:00", "2026-12-15 12:00"}, {"2026-12-16", "2026-12-16 00:00", "2026-12-16 12:00"}}},
	{"NSE, a Saturday no table has", "NSE:TCS", "15m", true, []tradeDay{
		{"2024-03-01", "2024-03-01 03:45", "2024-03-01 10:00"}, {"2024-03-02", "2024-03-02 03:45", "2024-03-02 07:00"}, {"2024-03-04", "2024-03-04 03:45", "2024-03-04 10:00"}}},
	{"Tokyo's morning", "YAHOO:7203.T", "15m", true, []tradeDay{
		{"2026-12-14", "2026-12-14 00:00", "2026-12-14 06:30"}, {"2026-12-15", "2026-12-15 00:00", "2026-12-15 06:30"}}},
	{"Sydney in summer (UTC+11), whose day spans midnight UTC", "YAHOO:BHP.AX", "15m", true, []tradeDay{
		{"2026-12-14", "2026-12-13 23:00", "2026-12-14 05:00"}, {"2026-12-15", "2026-12-14 23:00", "2026-12-15 05:00"}, {"2026-12-16", "2026-12-15 23:00", "2026-12-16 05:00"}}},
	{"Sydney's 4h bars", "YAHOO:BHP.AX", "4h", true, []tradeDay{
		{"2026-12-14", "2026-12-13 20:00", "2026-12-14 08:00"}, {"2026-12-15", "2026-12-14 20:00", "2026-12-15 08:00"}, {"2026-12-16", "2026-12-15 20:00", "2026-12-16 08:00"}}},
	{"Nasdaq futures, a Sunday evening in winter (CST, UTC-6)", "CME:NQ1!", "1h", true, []tradeDay{
		{"2026-12-11", "2026-12-10 23:00", "2026-12-11 22:00"}, {"2026-12-14", "2026-12-13 23:00", "2026-12-14 22:00"}, {"2026-12-15", "2026-12-14 23:00", "2026-12-15 22:00"}}},
	{"Nasdaq futures, the clocks go forward", "CME:NQ1!", "1h", true, []tradeDay{
		{"2026-03-06", "2026-03-05 23:00", "2026-03-06 22:00"}, {"2026-03-09", "2026-03-08 22:00", "2026-03-09 21:00"}, {"2026-03-10", "2026-03-09 22:00", "2026-03-10 21:00"}}},
	{"Nasdaq futures, the clocks go back", "CME:NQ1!", "1h", true, []tradeDay{
		{"2026-10-30", "2026-10-29 22:00", "2026-10-30 21:00"}, {"2026-11-02", "2026-11-01 23:00", "2026-11-02 22:00"}, {"2026-11-03", "2026-11-02 23:00", "2026-11-03 22:00"}}},
	{"Nasdaq futures' 4h bars, the Sunday one from before the open", "CME:NQ1!", "4h", true, []tradeDay{
		{"2026-12-14", "2026-12-13 20:00", "2026-12-15 00:00"}, {"2026-12-15", "2026-12-15 00:00", "2026-12-16 00:00"}}},
	{"forex in winter, from Sunday 17:00 New York", "FX:EURUSD", "15m", true, []tradeDay{
		{"2026-12-14", "2026-12-13 22:00", "2026-12-14 22:00"}, {"2026-12-15", "2026-12-14 22:00", "2026-12-15 22:00"}, {"2026-12-16", "2026-12-15 22:00", "2026-12-16 22:00"}}},
	{"forex into a month", "FX:EURUSD", "1h", true, []tradeDay{
		{"2026-11-27", "2026-11-26 22:00", "2026-11-27 22:00"}, {"2026-11-30", "2026-11-29 22:00", "2026-11-30 22:00"}, {"2026-12-01", "2026-11-30 22:00", "2026-12-01 22:00"}}},
	{"forex, bars from after Friday's close", "FX:EURUSD", "1h", true, []tradeDay{
		{"2026-12-11", "2026-12-10 22:00", "2026-12-12 01:00"}, {"2026-12-14", "2026-12-13 22:00", "2026-12-14 22:00"}, {"2026-12-15", "2026-12-14 22:00", "2026-12-15 22:00"}}},
	{"Nasdaq futures, bars from after Friday's close", "CME:NQ1!", "15m", true, []tradeDay{
		{"2026-12-11", "2026-12-10 23:00", "2026-12-12 01:00"}, {"2026-12-14", "2026-12-13 23:00", "2026-12-14 22:00"}}},
	{"crypto", "BINANCE:BTCUSDT", "1h", true, []tradeDay{
		{"2026-12-14", "2026-12-14 00:00", "2026-12-15 00:00"}, {"2026-12-15", "2026-12-15 00:00", "2026-12-16 00:00"}}},
	{"a feed of one's own", "MINE:NQ", "1h", false, []tradeDay{
		{"2026-12-13", "2026-12-13 23:00", "2026-12-14 00:00"}, {"2026-12-14", "2026-12-14 00:00", "2026-12-15 00:00"}}},
	{"a stock's daily bars", "US:AAPL", "1D", true, []tradeDay{
		{"2026-12-14", "2026-12-14 00:00", "2026-12-15 00:00"}, {"2026-12-15", "2026-12-15 00:00", "2026-12-16 00:00"}, {"2026-12-16", "2026-12-16 00:00", "2026-12-17 00:00"}}},
	{"a future's daily bars", "CME:NQ1!", "1D", true, []tradeDay{
		{"2026-12-11", "2026-12-11 00:00", "2026-12-12 00:00"}, {"2026-12-14", "2026-12-14 00:00", "2026-12-15 00:00"}}},
}

// wholeBar are bars in whole numbers that don't repeat, every seventh one missing (never a day's first).
func wholeBars(t *testing.T, days []tradeDay, tf string) (bars []series.Candle, dates []string) {
	step := series.MustParseTf(tf).Seconds
	k := 0
	for _, d := range days {
		from := utcSec(t, d.from)
		for at := from; at < utcSec(t, d.to); at += step {
			k++
			if k%7 == 0 && at != from {
				continue
			}
			p := float64(100 + k*k%37)
			bars = append(bars, series.Candle{Time: at, Open: p, High: p + float64(3+k%5), Low: p - float64(2+k%3), Close: p + float64(k%3), Volume: float64(1 + k*k%11)})
			dates = append(dates, d.date)
		}
	}
	return bars, dates
}

func periodOfDate(t *testing.T, date, per string) string {
	x, err := time.Parse(time.DateOnly, date)
	if err != nil {
		t.Fatal(err)
	}
	switch per {
	case "day":
		return date
	case "week":
		y, w := x.ISOWeek()
		return fmt.Sprint(y, "W", w)
	case "month":
		return date[:7]
	}
	return date[:4]
}

func TestIndicatorsBeginWithTheExchangesDay(t *testing.T) {
	for _, c := range daysCases {
		bars, dates := wholeBars(t, c.days, c.tf)
		on := On{Symbol: c.symbol, Tf: c.tf}
		compute := func(id string, params map[string]any) *Result {
			r, err := ComputeOn(id, bars, params, on)
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		for _, per := range []string{"day", "week", "month"} {
			vwap, twap := compute("vwap", map[string]any{"anchor": per}), compute("twap", map[string]any{"anchor": per})
			pdhl, spans := compute("pdhl", map[string]any{"period": per}), ProfileSessions(bars, per, on)
			bad := 0
			check := func(what string, i int, got, want float64) {
				if !same(got, want, 1e-12) && bad < 3 {
					t.Errorf("%s: %s by the %s at %s: %v, want %v", c.name, what, per, time.Unix(bars[i].Time, 0).UTC().Format("01-02 15:04"), got, want)
					bad++
				}
			}
			start, ends := 0, 0
			hi, lo := math.NaN(), math.NaN() // the period's before
			for i := range bars {
				if i > 0 && periodOfDate(t, dates[i], per) != periodOfDate(t, dates[i-1], per) {
					hi, lo = math.Inf(-1), math.Inf(1)
					for _, b := range bars[start:i] {
						hi, lo = math.Max(hi, b.High), math.Min(lo, b.Low)
					}
					start, ends = i, ends+1
				}
				pv, v, sum := 0.0, 0.0, 0.0
				for _, b := range bars[start : i+1] {
					pv += (b.High + b.Low + b.Close) / 3 * b.Volume
					v += b.Volume
					sum += (b.Open + b.High + b.Low + b.Close) / 4
				}
				check("VWAP", i, vwap.Get("value")[i], pv/v)
				check("TWAP", i, twap.Get("value")[i], sum/float64(i+1-start))
				check("the high before", i, pdhl.Get("high")[i], hi)
				check("the low before", i, pdhl.Get("low")[i], lo)
				if ends >= len(spans) || spans[ends].From != start || spans[ends].To < i {
					t.Fatalf("%s: profiles by the %s are %v, bar %d is in the one from %d", c.name, per, spans, i, start)
				}
			}
		}
	}
}

// The pivots come from the regular session alone, and from a first day only when the bars have all of it.
func TestDailyPivotsByTheExchangesDay(t *testing.T) {
	for _, c := range daysCases {
		if c.tf == "1D" {
			continue
		}
		bars, dates := wholeBars(t, c.days, c.tf)
		step := series.MustParseTf(c.tf).Seconds
		r, err := ComputeOn("pivots", bars, map[string]any{"period": "day", "type": "Traditional"}, On{Symbol: c.symbol, Tf: c.tf})
		if err != nil {
			t.Fatal(err)
		}
		// New York's 09:30 to 16:00 in UTC: an hour later in winter; the half day ends at 13:00.
		regular := func(i int) bool {
			if !strings.HasPrefix(c.symbol, "US:") {
				return true
			}
			open, close := "13:30", "20:00"
			if d := dates[i]; d > "2026-11-01" || d < "2026-03-08" {
				open, close = "14:30", "21:00"
			}
			if dates[i] == "2026-11-27" {
				close = "18:00"
			}
			return bars[i].Time+step > utcSec(t, dates[i]+" "+open) && bars[i].Time < utcSec(t, dates[i]+" "+close)
		}
		want := math.NaN()
		for i := range bars {
			if i > 0 && dates[i] != dates[i-1] {
				before := dates[i-1]
				want = math.NaN()
				if before != dates[0] || c.first {
					h, l, cl := math.Inf(-1), math.Inf(1), 0.0
					for j := range i {
						if dates[j] == before && regular(j) {
							h, l, cl = math.Max(h, bars[j].High), math.Min(l, bars[j].Low), bars[j].Close
						}
					}
					want = (h + l + cl) / 3
				}
			}
			if got := r.Get("p")[i]; !same(got, want, 1e-12) {
				t.Errorf("%s at %s: P %v, want %v", c.name, time.Unix(bars[i].Time, 0).UTC().Format("01-02 15:04"), got, want)
				break
			}
		}
	}
}

// A week's pivots count from its first session, which after a Monday holiday is Tuesday's.
func TestWeeklyPivotsAfterAMondayHoliday(t *testing.T) {
	days := []tradeDay{
		{"2026-09-08", "2026-09-08 13:30", "2026-09-08 20:00"}, // Labor Day was the 7th
		{"2026-09-11", "2026-09-11 13:30", "2026-09-11 20:00"},
		{"2026-09-14", "2026-09-14 13:30", "2026-09-14 20:00"},
	}
	p := func(days []tradeDay) float64 {
		bars, _ := wholeBars(t, days, "30m")
		r, err := ComputeOn("pivots", bars, map[string]any{"period": "week"}, On{Symbol: "US:AAPL", Tf: "30m"})
		if err != nil {
			t.Fatal(err)
		}
		return r.Get("p")[len(bars)-1]
	}
	if v := p(days); math.IsNaN(v) {
		t.Error("the week that began on Tuesday has no levels for the next")
	}
	if v := p(days[1:]); !math.IsNaN(v) {
		t.Errorf("a week without its first days gives %v", v)
	}
}

// sessionGrid is bars of symbol on the interval's UTC grid where its market trades, with pre- and post-market.
func sessionGrid(symbol string, from time.Time, days int, tf string, seed uint64) []series.Candle {
	ex, step := sessions.For(symbol), series.MustParseTf(tf).Seconds
	trades := func(at int64) bool {
		for x := at; x < at+step; x += min(step, 900) {
			if st := ex.RegularStatusAt(time.Unix(x, 0)).State; st == sessions.Open || st == sessions.PreMarket || st == sessions.PostMarket {
				return true
			}
		}
		return false
	}
	var at []int64
	for x := from.Unix(); x < from.AddDate(0, 0, days).Unix(); x += step {
		if step >= 86400 || trades(x) {
			at = append(at, x)
		}
	}
	out := synthBars(len(at), 0, 1, seed, 11, 13)
	for i := range out {
		out[i].Time = at[i]
	}
	return out
}

type market struct{ symbol string }

// markets are for TestParityWithJS, around a clock change or a holiday.
var markets = []market{{"US:AAPL"}, {"NSE:TCS"}, {"YAHOO:7203.T"}, {"YAHOO:BHP.AX"}, {"CME:NQ1!"}, {"FX:EURUSD"}, {"BINANCE:BTCUSDT"}, {"MINE:X"}}

func (m market) bars(t *testing.T, tf string) []series.Candle {
	days := map[string]int{"1m": 5, "15m": 14, "1h": 45, "4h": 60, "1D": 500}[tf]
	if m.symbol == "MINE:X" {
		return synthBars(days*int(86400/series.MustParseTf(tf).Seconds), time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC).Unix(), series.MustParseTf(tf).Seconds, 5, 11, 13)
	}
	return sessionGrid(m.symbol, time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC), days, tf, 5)
}

// No value on a bar changes with the bars after it.
func TestDaysDontLookAhead(t *testing.T) {
	for _, m := range markets {
		for _, tf := range []string{"15m", "4h"} {
			bars, on := m.bars(t, tf), On{Symbol: m.symbol, Tf: tf}
			for _, id := range []string{"vwap", "twap", "pdhl", "pivots"} {
				full, err := ComputeOn(id, bars, nil, on)
				if err != nil {
					t.Fatal(err)
				}
				for n := 1; n < len(bars); n += 1 + len(bars)/60 {
					part, _ := ComputeOn(id, bars[:n], nil, on)
					for k, v := range part.Series {
						for i := range v {
							if !same(v[i], full.Series[k][i], 0) {
								t.Fatalf("%s %s %s.%s: bar %d is %v when it is one of %d, and %v later", m.symbol, tf, id, k, i, v[i], n, full.Series[k][i])
							}
						}
					}
				}
			}
		}
	}
}

// What the classic page is sent has the bars to come as well: each new bar has the date that Go gives it, without a
// new list. A week of bars that the list was not made from.
func TestTradeDaysReachBarsToCome(t *testing.T) {
	for _, m := range markets[:6] {
		for _, tf := range []string{"15m", "1h", "4h"} {
			bars, on := sessionGrid(m.symbol, time.Date(2027, 2, 24, 0, 0, 0, 0, time.UTC), 40, tf, 3), On{Symbol: m.symbol, Tf: tf}
			list := TradeDays(bars[:len(bars)/4], on)
			d := daysOf(bars, on)
			for _, b := range bars {
				i, ok := slices.BinarySearchFunc(list, b.Time, func(e TradeDay, at int64) int { return int(e.From - at) })
				if !ok {
					i--
				}
				holiday := sessions.For(m.symbol).StatusAt(time.Unix(b.Time, 0)).State == sessions.Holiday
				if want := dateText(d.at(b.Time).n); !holiday && list[i].Date != want {
					t.Fatalf("%s %s: the bar of %s is in %s, want %s", m.symbol, tf, time.Unix(b.Time, 0).UTC(), list[i].Date, want)
				}
			}
		}
	}
	for _, c := range []On{{Symbol: "BINANCE:BTCUSDT", Tf: "1h"}, {Symbol: "MINE:X", Tf: "1h"}} {
		if l := TradeDays(synthBars(50, 1_700_000_000, 3600, 1, 0, 0), c); l != nil {
			t.Errorf("%v has days: %v", c, l)
		}
	}
	if l := TradeDays(synthBars(50, 1_700_006_400, 86400, 1, 0, 0), On{Symbol: "US:AAPL", Tf: "1D"}); l != nil {
		t.Errorf("daily bars have days: %v", l)
	}
}

func BenchmarkDays50k(b *testing.B) {
	for _, c := range []struct {
		symbol, tf string
		days       int
	}{{"US:AAPL", "1m", 90}, {"US:AAPL", "1h", 6000}, {"CME:NQ1!", "1h", 3400}, {"BINANCE:BTCUSDT", "1h", 2100}, {"", "1h", 2100}} {
		grid := c.symbol
		if grid == "" {
			grid = "BINANCE:BTCUSDT"
		}
		bars := sessionGrid(grid, time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC), c.days, c.tf, 1)
		bars = bars[:min(len(bars), 50000)]
		b.Run(fmt.Sprintf("%s-%s-%d", c.symbol, c.tf, len(bars)), func(b *testing.B) {
			for range b.N {
				ComputeOn("vwap", bars, nil, On{Symbol: c.symbol, Tf: c.tf})
			}
		})
	}
}

// The closes the classic page is sent with daily and longer bars.
func TestCloses(t *testing.T) {
	for _, c := range []struct {
		symbol, tf string
		bars       []string // their dates
		want       []string // "" where it isn't known, nil for no list
	}{
		{"US:AAPL", "1D", []string{"2024-12-31", "2026-11-25", "2026-11-27", "2026-12-15"}, []string{"", "2026-11-25 21:00", "2026-11-27 18:00", "2026-12-15 21:00"}},
		{"US:AAPL", "1W", []string{"2026-03-30", "2026-04-06"}, []string{"2026-04-02 20:00", "2026-04-10 20:00"}},
		{"US:AAPL", "1M", []string{"2026-04-01", "2026-05-01"}, []string{"2026-04-30 20:00", "2026-05-29 20:00"}},
		{"NSE:TCS", "1D", []string{"2026-12-15"}, []string{"2026-12-15 10:10"}},
		{"YAHOO:BHP.AX", "1D", []string{"2026-12-15"}, []string{"2026-12-15 05:11"}},
		{"US:AAPL", "4h", []string{"2026-12-15"}, nil},
		{"CME:NQ1!", "1D", []string{"2026-12-15"}, nil},
		{"BINANCE:BTCUSDT", "1D", []string{"2026-12-15"}, nil},
		{"MINE:X", "1D", []string{"2026-12-15"}, nil},
	} {
		var bars []series.Candle
		for _, d := range c.bars {
			bars = append(bars, series.Candle{Time: utcSec(t, d+" 00:00")})
		}
		var want []int64
		for _, w := range c.want {
			at := int64(0)
			if w != "" {
				at = utcSec(t, w)
			}
			want = append(want, at)
		}
		if got := Closes(bars, On{Symbol: c.symbol, Tf: c.tf}); !slices.Equal(got, want) || (got == nil) != (c.want == nil) {
			t.Errorf("%s %s: %v, want %v", c.symbol, c.tf, got, want)
		}
	}
}

// The exchange is asked once for a day, whichever calculation and however many ask.
func TestADayIsAskedForOnce(t *testing.T) {
	asked := 0
	old := askDay
	askDay = func(ex sessions.Exchange, at time.Time) (sessions.Day, bool) { asked++; return old(ex, at) }
	t.Cleanup(func() { askDay = old })
	bars, _ := wholeBars(t, []tradeDay{{"2033-03-01", "2033-03-01 14:30", "2033-03-01 21:00"}, {"2033-03-02", "2033-03-02 14:30", "2033-03-02 21:00"}, {"2033-03-03", "2033-03-03 14:30", "2033-03-03 21:00"}}, "30m")
	for _, id := range []string{"vwap", "twap", "pdhl", "vwap"} {
		if _, err := ComputeOn(id, bars, nil, On{Symbol: "US:AAPL", Tf: "30m"}); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 3 {
		t.Errorf("asked %d times for 3 days", asked)
	}
}

// Before 2025 the table can't say when AAPL's 3D bars close, so Closes sends each bar's end: the next bar's start,
// and for the newest a bound after its last session. The classic page never falls back to start + 3 days.
func TestClosesOfSessionDaysBeforeTheTable(t *testing.T) {
	d := func(s string) int64 {
		at, _ := time.Parse(time.DateOnly, s)
		return at.Unix()
	}
	// 12 Jan 2024 holds 12, 16 and 17 Jan (15 Jan was Martin Luther King Day); 18 Jan holds 18, 19 and 22 Jan.
	bars := []series.Candle{{Time: d("2024-01-12")}, {Time: d("2024-01-18")}}
	got := Closes(bars, On{Symbol: "NASDAQ:AAPL", Tf: "3D"})
	if len(got) != 2 || got[0] != d("2024-01-18") {
		t.Fatalf("closes %v, want the first at 2024-01-18", got)
	}
	if got[1] < d("2024-01-23") {
		t.Errorf("the newest bar closes at %s, before the end of its third session", time.Unix(got[1], 0).UTC())
	}
	if e := EarliestEndOf("NASDAQ:AAPL", d("2024-01-12"), "3D"); e != d("2024-01-17") {
		t.Errorf("EarliestEndOf = %s, want 2024-01-17, every weekday counted", time.Unix(e, 0).UTC())
	}
	// Crypto keeps no closes.
	if c := Closes(bars, On{Symbol: "BINANCE:BTCUSDT", Tf: "3D"}); c != nil {
		t.Errorf("BTCUSDT closes %v, want none", c)
	}
}
