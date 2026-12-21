package indicators

import (
	"context"
	"fmt"
	"math"
	"testing"

	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
)

// session is an exchange's hours in UTC minutes of the day.
type session struct {
	name        string
	open, close int64
}

var sessions = []session{{"US in summer", 13*60 + 30, 20 * 60}, {"US in winter", 14*60 + 30, 21 * 60}, {"NSE", 3*60 + 45, 10 * 60}, {"crypto", 0, 24 * 60}}

// minutes are 5m bars of days of s, of which those that open at or after change have other prices.
func (s session) minutes(days int, change int64) []series.Candle {
	var out []series.Candle
	const monday = 1_704_067_200
	for d := range int64(days) {
		if wd := d % 7; wd > 4 && s.close-s.open < 1440 {
			continue
		}
		for m := s.open; m < s.close; m += 5 {
			b := testBars(1, monday+d*86400+m*60, 300)[0]
			x := float64(b.Time-monday) / 300
			b.Open, b.Close = 100+9*math.Sin(x/17)+math.Sin(x), 100+9*math.Sin((x+1)/17)+math.Sin(x+1)
			if b.Time >= change {
				b.Open, b.Close = b.Open*1.5+math.Sin(3*x), b.Close*1.5+math.Cos(2*x)
			}
			b.High, b.Low = math.Max(b.Open, b.Close)+0.3, math.Min(b.Open, b.Close)-0.3
			out = append(out, b)
		}
	}
	return out
}

// fromOpen are bars of min minutes counted from the session's open, as the sources send a stock's.
func (s session) fromOpen(five []series.Candle, min int64) []series.Candle {
	var out []series.Candle
	for _, b := range five {
		day := b.Time - b.Time%86400 + s.open*60
		at := day + (b.Time-day)/(min*60)*(min*60)
		if n := len(out); n == 0 || out[n-1].Time != at {
			b.Time = at
			out = append(out, b)
			continue
		}
		g := &out[len(out)-1]
		g.High, g.Low, g.Close, g.Volume = math.Max(g.High, b.High), math.Min(g.Low, b.Low), b.Close, g.Volume+b.Volume
	}
	return out
}

// What a chart shows on a bar doesn't change with the prices after the bar's close, where the higher timeframe's bars
// are built from 1h bars that don't open on the hour. The prices after a bar's close are changed, for many bars, and
// no value up to it may move: in the whole history, with the bars there were then, and in a replay.
func TestAStocksHigherTimeframeNeverLooksAhead(t *testing.T) {
	mins := map[string]int64{"5m": 5, "15m": 15, "1h": 60, "2h": 60}
	const days = 12
	for _, s := range sessions {
		all := s.minutes(days, math.MaxInt64)
		for _, tf := range []string{"5m", "15m", "1h", "2h"} {
			// chartOf and higherOf are the chart's bars and the higher ones, built as the sources build them.
			chartOf := func(five []series.Candle) ([]series.Candle, int64) {
				b := s.fromOpen(five, mins[tf])
				if tf != "2h" {
					return b, 0
				}
				return series.Resample(b, series.MustParseTf(tf)), series.Late(b, series.MustParseTf("1h"), series.MustParseTf(tf))
			}
			for _, htf := range []string{"2h", "4h"} {
				if htf == tf {
					continue
				}
				higherOf := func(five []series.Candle) ([]series.Candle, int64) {
					b := s.fromOpen(five, 60)
					return series.Resample(b, series.MustParseTf(htf)), series.Late(b, series.MustParseTf("1h"), series.MustParseTf(htf))
				}
				for _, live := range []bool{false, true} {
					name := fmt.Sprintf("%s, %s on %s, live %v", s.name, htf, tf, live)
					sp := spec("c", "sma", map[string]any{"length": 1.0})
					sp.TF, sp.Live = htf, live
					values := func(cb, hb []series.Candle, when Times) []float64 {
						res, err := RunAsOf(context.Background(), Registry{}, []Spec{sp}, cb, tf,
							func(string) ([]series.Candle, error, bool) { return hb, nil, true }, when, nil)
						if err != nil {
							t.Fatal(err)
						}
						if len(res[0].Lines) == 0 {
							return make([]float64, len(cb))
						}
						return res[0].Lines[0].Values
					}
					late := func(v int64) func(string) int64 { return func(string) int64 { return v } }
					end := all[len(all)-1].Time + 300
					at := func(now int64) func(string) int64 { return func(string) int64 { return now } }
					cb, chartLate := chartOf(all)
					hb, hLate := higherOf(all)
					whole := values(cb, hb, Times{AsOf: at(end + 86400), Late: late(hLate), ChartLate: chartLate})
					some := 0
					for i := len(cb) / 2; i < len(cb)-1; i += 1 + len(cb)/150 {
						close := replay.End(cb[i].Time, tf) + chartLate
						same := func(how string, got []float64, n int) {
							t.Helper()
							for k := range n {
								if !sameFloats(got[k:k+1], whole[k:k+1]) {
									t.Fatalf("%s, %s: with other prices from the close of bar %d on, bar %d has %v, not %v", name, how, i, k, got[k], whole[k])
								}
							}
						}
						// The same history with other prices after the bar's close.
						five := s.minutes(days, close)
						cb2, _ := chartOf(five)
						hb2, _ := higherOf(five)
						same("history", values(cb2, hb2, Times{AsOf: at(end + 86400), Late: late(hLate), ChartLate: chartLate}), i+1)
						// The bars there were at the close: what the bars before had then is what they have now.
						var then []series.Candle
						for _, b := range all {
							if b.Time < close {
								then = append(then, b)
							}
						}
						cb3, _ := chartOf(then)
						hb3, _ := higherOf(then)
						same("then", values(cb3, hb3, Times{AsOf: at(close), Late: late(hLate), ChartLate: chartLate}), len(cb3)-1)
						// A replay cut at the bar has the higher bars that ended by then, out of all of them. Its newest
						// bar may wait for a higher bar whose hours aren't over, and doesn't go by what comes after it.
						if k, ok := replay.CutIndex(hb, "", htf, close-hLate); ok {
							when := Times{AsOf: at(close), Late: late(hLate), ChartLate: chartLate}
							got := values(cb[:i+1], hb[:k+1], when)
							same("replay", got, i)
							if other := values(cb2[:i+1], hb2[:k+1], when); !sameFloats(got, other) {
								t.Fatalf("%s: a replay cut at bar %d shows prices from after it", name, i)
							}
						}
					}
					for _, v := range whole {
						if !math.IsNaN(v) {
							some++
						}
					}
					if some < days {
						t.Errorf("%s: only %d values", name, some)
					}
				}
			}
		}
	}
}
