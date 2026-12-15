package ta

import (
	"math"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// The bars that a Need loads give the value that all the bars give, for every indicator, whatever its lengths
// and options.
func TestTheNeedOfEveryIndicator(t *testing.T) {
	fromTheFirst := setOf("obv", "ad", "pvt", "markov") // another value with every other first bar
	for _, step := range []int64{60, 3600, 86400} {
		all := synthBars(20000, 1700000000-1700000000%step, step, 5, 0, 0)
		for _, d := range All() {
			if fromTheFirst[d.ID] {
				continue
			}
			settings := []map[string]any{nil}
			longer := map[string]any{}
			for _, in := range d.Inputs {
				if in.CountsBars() {
					longer[in.Key] = in.Default.(float64)*3 + 1
				}
				for _, o := range in.Options {
					settings = append(settings, map[string]any{in.Key: o})
				}
			}
			if len(longer) > 0 {
				settings = append(settings, longer)
			}
			for _, p := range settings {
				n, _ := NeedOf(d.ID, p, step)
				for _, end := range []int{20000, 17777, 15001} {
					bars := all[:end]
					w := min(n.Load(step, bars[end-1].Time), end)
					whole, part := mustCompute(t, d.ID, bars, p), mustCompute(t, d.ID, bars[end-w:], p)
					for key, a := range whole.Series {
						b := part.Series[key]
						for j := 1; j <= 3; j++ {
							x, y := a[end-j], b[w-j]
							if math.IsNaN(x) != math.IsNaN(y) || math.Abs(x-y) > 1e-6*math.Max(math.Abs(x), 0.01) {
								t.Errorf("%s.%s %v on %d s: %v with %d bars, %v with all", d.ID, key, p, step, y, w, x)
								break
							}
						}
					}
				}
			}
		}
	}
}

// "auto" pivots and NeedOf go by the same period: when this fails, autoPivots isn't what pivotsOf has any more.
func TestTheNeedOfAutoPivots(t *testing.T) {
	for _, tf := range []string{"1m", "5m", "15m", "16m", "1h", "4h", "1D", "3D", "1W"} {
		step := series.MustParseTf(tf).Seconds
		bars := synthBars(1500, 1699920000, step, 3, 0, 0)
		n, _ := NeedOf("pivots", nil, step)
		auto, named := mustCompute(t, "pivots", bars, nil), mustCompute(t, "pivots", bars, map[string]any{"period": n.Period})
		for i := range bars {
			if auto.Breaks[i] != named.Breaks[i] {
				t.Errorf("%s: auto isn't %q", tf, n.Period)
				break
			}
		}
	}
}

func TestWhatANeedCovers(t *testing.T) {
	at := func(s string) int64 {
		v, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v.Unix()
	}
	hours := func(from, to string) []series.Candle {
		var out []series.Candle
		for x := at(from); x <= at(to); x += 3600 {
			out = append(out, series.Candle{Time: x, Open: 1, High: 1, Low: 1, Close: 1})
		}
		return out
	}
	day, week, pivots := Need{Period: "day"}, Need{Period: "week"}, Need{Period: "day", Before: 1}
	for _, c := range []struct {
		name  string
		n     Need
		bars  []series.Candle
		back  int // the bar, from the newest
		first bool
		want  bool
	}{
		{"nothing to begin with", Need{}, hours("2026-12-15 09:00", "2026-12-15 11:00"), 0, false, true},
		{"the middle of a day", day, hours("2026-12-15 09:00", "2026-12-15 11:00"), 0, false, false},
		{"the symbol's first day", day, hours("2026-12-15 09:00", "2026-12-15 11:00"), 0, true, true},
		{"from midnight", day, hours("2026-12-15 00:00", "2026-12-15 11:00"), 0, false, true},
		{"from the day before", day, hours("2026-12-14 23:00", "2026-12-15 11:00"), 0, false, true},
		{"a bar of the day before", day, hours("2026-12-14 22:00", "2026-12-15 00:00"), 1, false, false},
		{"a week from its Monday", week, hours("2026-12-14 00:00", "2026-12-15 11:00"), 0, false, true},
		{"a week from its Tuesday", week, hours("2026-12-15 00:00", "2026-12-15 11:00"), 0, false, false},
		{"the day before from its middle", pivots, hours("2026-12-14 09:00", "2026-12-15 11:00"), 0, false, false},
		{"the day before from midnight", pivots, hours("2026-12-14 00:00", "2026-12-15 11:00"), 0, false, true},
		{"the day before and an hour", pivots, hours("2026-12-13 23:00", "2026-12-15 11:00"), 0, false, true},
		{"no day before", pivots, hours("2026-12-15 00:00", "2026-12-15 11:00"), 0, false, false},
		{"an anchor before the bars", Need{From: at("2026-12-01 00:00")}, hours("2026-12-14 00:00", "2026-12-15 11:00"), 0, false, false},
		{"an anchor among the bars", Need{From: at("2026-12-14 05:00")}, hours("2026-12-14 00:00", "2026-12-15 11:00"), 0, false, true},
	} {
		if got := c.n.Covers(c.bars, len(c.bars)-1-c.back, c.first); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// A length that nobody would type, or that isn't a number, asks for no more than a chart can load.
func TestANeedHasALimit(t *testing.T) {
	for _, v := range []any{1e300, "1e300", math.Inf(1), math.NaN(), -5.0, "x", true} {
		for _, id := range []string{"sma", "ema", "macd", "avwap"} {
			n, _ := NeedOf(id, map[string]any{"length": v, "fast": v, "slow": v, "signal": v, "anchor": v}, 60)
			if l := n.Load(60, 1700000000); l < 0 || l > series.MaxBars {
				t.Errorf("%s with %v: %d bars", id, v, l)
			}
		}
	}
	if _, ok := NeedOf("nope", nil, 60); ok {
		t.Error("an unknown indicator has a need")
	}
}

// Whether bars reach back to a day's start goes by the exchange's trading day: a stock's begins with its
// regular session when there are no bars before it, and a future's the evening before.
func TestANeedGoesByTheExchangesDay(t *testing.T) {
	at := func(s string) int64 {
		v, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v.Unix()
	}
	bars := func(from, to string, step int64) []series.Candle {
		var out []series.Candle
		for x := at(from); x <= at(to); x += step {
			out = append(out, series.Candle{Time: x, Open: 1, High: 1, Low: 1, Close: 1})
		}
		return out
	}
	for _, c := range []struct {
		name, symbol, from, to string
		step                   int64
		want                   bool
	}{
		{"a stock from its regular session's open", "US:AAPL", "2026-12-15 14:30", "2026-12-15 20:30", 1800, true},
		{"a stock from its morning", "US:AAPL", "2026-12-15 16:00", "2026-12-15 20:30", 1800, false},
		{"a future from its evening open", "CME:NQ1!", "2026-12-14 23:00", "2026-12-15 10:00", 3600, true},
		{"a future from midnight UTC", "CME:NQ1!", "2026-12-15 00:00", "2026-12-15 10:00", 3600, false},
		{"crypto from midnight UTC", "BINANCE:BTCUSDT", "2026-12-15 00:00", "2026-12-15 10:00", 3600, true},
	} {
		n, _ := NeedOf("vwap", nil, c.step)
		n.Symbol = c.symbol
		b := bars(c.from, c.to, c.step)
		if got := n.Covers(b, len(b)-1, false); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
