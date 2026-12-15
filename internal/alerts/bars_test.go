package alerts_test

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// source is a data source with bars of every symbol: it gives the latest limit of them, at most most at once,
// and remembers what it was asked for.
type source struct {
	bars  []series.Candle
	most  int
	asked []ask
}

type ask struct {
	symbol string
	limit  int
}

func (s *source) candles(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
	s.asked = append(s.asked, ask{symbol, limit})
	if s.most > 0 {
		limit = min(limit, s.most)
	}
	return append([]series.Candle(nil), s.bars[max(0, len(s.bars)-limit):]...), nil
}

// limits is what s was asked for since the last call.
func (s *source) limits() []int {
	var out []int
	for _, a := range s.asked {
		out = append(out, a.limit)
	}
	s.asked = nil
	return out
}

// walk is n bars of step seconds, the last one opening at end, whose prices and volumes wander.
func walk(n int, step int64, end time.Time) []series.Candle {
	seed, price := uint64(11), 100.0
	next := func() float64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return float64(seed>>11) / (1 << 53)
	}
	out := make([]series.Candle, n)
	for i := range out {
		open := price
		price *= 1 + (next()-0.5)*0.01
		out[i] = series.Candle{Time: end.Unix() - int64(n-1-i)*step, Open: open, High: math.Max(open, price) * (1 + next()*0.003),
			Low: math.Min(open, price) * (1 - next()*0.003), Close: price, Volume: math.Round(100 + next()*900)}
	}
	return out
}

// thursday is in the middle of a day, a week, a month and a year.
var thursday = time.Date(2026, 8, 20, 17, 37, 0, 0, time.UTC)

// sourced is a manager whose bars are src's.
func sourced(t *testing.T, src *source) *alerts.Manager {
	m := setup(t)
	m.Candles = src.candles
	m.Now = func() time.Time { return time.Unix(src.bars[len(src.bars)-1].Time, 0).Add(30 * time.Second) }
	return m
}

// isValue is an alert that fires when out of the indicator spec is v on the newest bar, within a hair.
func isValue(tf, spec, out string, v float64, more string) string {
	hair := math.Abs(v)*1e-6 + 1e-9
	return fmt.Sprintf(`{"symbol":"BTCUSDT","tf":%q,"indicators":{"x":%s},"conditions":[{"left":"x.%s","op":">","right":%v},{"left":"x.%s","op":"<","right":%v}]%s}`,
		tf, spec, out, v-hair, out, v+hair, more)
}

func errorOn(m *alerts.Manager, a *backtest.Object) string {
	for _, x := range m.List() {
		if id(x) == id(a) {
			if e := backtest.Prop(x, "error"); e != backtest.Undefined {
				return backtest.String(e)
			}
		}
	}
	return ""
}

// What a chart with all its bars shows on the newest one is what the alert goes by.
func TestAnAlertHasTheChartsValue(t *testing.T) {
	for _, c := range []struct{ name, tf, id, params, out string }{
		{"a day's VWAP on minutes", "1m", "vwap", `{}`, "value"},
		{"a week's VWAP on minutes", "1m", "vwap", `{"anchor":"week"}`, "value"},
		{"a month's VWAP on 5 minutes", "5m", "vwap", `{"anchor":"month"}`, "value"},
		{"a year's VWAP on hours", "1h", "vwap", `{"anchor":"year"}`, "value"},
		{"a week's TWAP on minutes", "1m", "twap", `{"anchor":"week"}`, "value"},
		{"daily pivots on minutes", "1m", "pivots", `{}`, "p"},
		{"daily pivots on 5 minutes", "5m", "pivots", `{"period":"day"}`, "r1"},
		{"weekly pivots on 5 minutes", "5m", "pivots", `{"period":"week"}`, "s3"},
		{"monthly pivots on hours", "1h", "pivots", `{"period":"month"}`, "p"},
		{"yesterday's high on minutes", "1m", "pdhl", `{}`, "high"},
		{"last month's low on 15 minutes", "15m", "pdhl", `{"period":"month"}`, "low"},
		{"a VWAP from a bar 2,000 bars ago", "1m", "avwap", fmt.Sprintf(`{"anchor":%d}`, thursday.Add(-2000*time.Minute).Unix()), "value"},
		{"a long average", "1h", "sma", `{"length":900}`, "value"},
		{"a long exponential average", "1h", "ema", `{"length":200}`, "value"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := &source{bars: walk(50000, series.MustParseTf(c.tf).Seconds, thursday)}
			m := sourced(t, src)
			p, _ := backtest.Plain(obj(t, c.params)).(map[string]any)
			r, err := ta.Compute(c.id, src.bars, p)
			if err != nil {
				t.Fatal(err)
			}
			line := r.Get(c.out)
			a := add(t, m, isValue(c.tf, fmt.Sprintf(`{"id":%q,"params":%s}`, c.id, c.params), c.out, line[len(line)-1], ""))
			evaluate(t, m)
			if len(firedFor(m, a)) != 1 {
				t.Errorf("the alert hasn't the chart's %v (asked for %v bars; %q)", line[len(line)-1], src.limits(), errorOn(m, a))
			}
			// The bar that closed before it has its value too.
			b := add(t, m, isValue(c.tf, fmt.Sprintf(`{"id":%q,"params":%s}`, c.id, c.params), c.out, line[len(line)-2], `,"trigger":"oncePerBarClose"`))
			evaluate(t, m)
			if len(firedFor(m, b)) != 1 {
				t.Errorf("the closed bar hasn't the chart's %v (%q)", line[len(line)-2], errorOn(m, b))
			}
		})
	}
}

// A source without the period's start gives no value to go by: the alert says so, until there are enough bars.
func TestAnAlertSaysWhenTheSourceHasTooFewBars(t *testing.T) {
	src := &source{bars: walk(50000, 60, thursday), most: 720}
	m := sourced(t, src)
	a := add(t, m, `{"symbol":"BTCUSDT","tf":"1m","indicators":{"v":{"id":"vwap"}},"conditions":[{"left":"v","op":">","right":1}],"trigger":"oncePerBar"}`)
	pivots := add(t, m, `{"symbol":"BTCUSDT","tf":"1m","indicators":{"v":{"id":"pivots"}},"conditions":[{"left":"v.p","op":">","right":1}]}`)
	long := add(t, m, `{"symbol":"BTCUSDT","tf":"1m","indicators":{"v":{"id":"sma","params":{"length":2000}}},"conditions":[{"left":"v","op":">","right":1}]}`)
	either := add(t, m, `{"symbol":"BTCUSDT","tf":"1m","match":"any","indicators":{"v":{"id":"vwap"}},"conditions":[{"left":"v","op":">","right":1},{"left":"close","op":">","right":1}]}`)
	plain := add(t, m, `{"symbol":"BTCUSDT","tf":"1m","conditions":[{"left":"close","op":">","right":1}]}`)
	evaluate(t, m)
	for name, x := range map[string]*backtest.Object{"VWAP": a, "pivots": pivots, "a long average": long} {
		if len(firedFor(m, x)) != 0 {
			t.Errorf("%s: fired on a value that the bars can't give", name)
		}
		if e := errorOn(m, x); !strings.Contains(e, "bars") {
			t.Errorf("%s: the alert says %q", name, e)
		}
	}
	if len(firedFor(m, either)) != 1 || len(firedFor(m, plain)) != 1 {
		t.Error("a condition that has its bars didn't fire")
	}
	if e := errorOn(m, plain); e != "" {
		t.Errorf("an alert with enough bars says %q", e)
	}
	src.limits()
	evaluate(t, m)
	if got := src.limits(); len(got) != 1 || got[0] > 100 {
		t.Errorf("asked for %v bars again of a source that had no more", got)
	}

	// Six hours and 23 minutes on, midnight has passed, and the bars have the day's start.
	src.bars = walk(50383, 60, thursday.Add(383*time.Minute))
	evaluate(t, m)
	if len(firedFor(m, a)) != 1 || errorOn(m, a) != "" {
		t.Errorf("with the day's start: fired %d, says %q", len(firedFor(m, a)), errorOn(m, a))
	}
}

// The alerts of one symbol share a load, and after it each check asks for the newest bars only.
func TestAChecksRequests(t *testing.T) {
	all := walk(50010, 60, thursday)
	src := &source{bars: all[:50000]}
	m := sourced(t, src)
	for range 20 {
		add(t, m, `{"symbol":"BTCUSDT","tf":"1m","indicators":{"v":{"id":"vwap","params":{"anchor":"week"}}},"conditions":[{"left":"v","op":"<","right":0}]}`)
	}
	evaluate(t, m)
	if got := src.limits(); len(got) != 1 || got[0] < 3*7*1440 {
		t.Fatalf("the first check asked for %v bars, want one load with three weeks", got)
	}
	for k := 1; k <= 10; k++ {
		src.bars = all[:50000+k]
		r, _ := ta.Compute("vwap", src.bars, map[string]any{"anchor": "week"})
		line := r.Get("value")
		a := add(t, m, isValue("1m", `{"id":"vwap","params":{"anchor":"week"}}`, "value", line[len(line)-1], ""))
		evaluate(t, m)
		if got := src.limits(); len(got) != 1 || got[0] > 100 {
			t.Errorf("check %d asked for %v bars", k, got)
		}
		if len(firedFor(m, a)) != 1 {
			t.Errorf("check %d hasn't the chart's value", k)
		}
	}
}

// Bars are loaded again when the newest don't join on to those kept, and when the source has changed the old
// ones, as it does after a share split.
func TestKeptBarsAreLoadedAgain(t *testing.T) {
	src := &source{bars: walk(10000, 60, thursday)}
	m := sourced(t, src)
	add(t, m, `{"symbol":"BTCUSDT","tf":"1m","indicators":{"v":{"id":"vwap"}},"conditions":[{"left":"v","op":"<","right":0}]}`)
	evaluate(t, m)
	value := func(name string) {
		t.Helper()
		r, _ := ta.Compute("vwap", src.bars, nil)
		line := r.Get("value")
		a := add(t, m, isValue("1m", `{"id":"vwap"}`, "value", line[len(line)-1], ""))
		src.limits()
		evaluate(t, m)
		if len(firedFor(m, a)) != 1 {
			t.Errorf("%s: not the chart's value (asked for %v)", name, src.limits())
		}
	}
	clock := time.Duration(0)
	m.Now = func() time.Time { return thursday.Add(clock) }
	clock = 5 * time.Hour
	src.bars = walk(10300, 60, thursday.Add(5*time.Hour))
	value("after the computer slept")
	clock += 2 * time.Minute
	half := append([]series.Candle(nil), src.bars...)
	for i := range half {
		half[i].Open, half[i].High, half[i].Low, half[i].Close = half[i].Open/2, half[i].High/2, half[i].Low/2, half[i].Close/2
	}
	src.bars = half
	value("after a split")
}

// A long load doesn't hold back the alerts that need few bars.
func TestShortLoadsGoFirst(t *testing.T) {
	src := &source{bars: walk(50000, 60, thursday)}
	m := sourced(t, src)
	add(t, m, `{"symbol":"LONG","tf":"1m","indicators":{"v":{"id":"vwap","params":{"anchor":"week"}}},"conditions":[{"left":"v","op":"<","right":0}]}`)
	add(t, m, `{"symbol":"SHORT","tf":"1m","conditions":[{"left":"close","op":"<","right":0}]}`)
	evaluate(t, m)
	if len(src.asked) != 2 || src.asked[0] != (ask{"SHORT", 400}) || src.asked[1].symbol != "LONG" {
		t.Errorf("asked %v", src.asked)
	}
}

// A deleted alert's bars aren't loaded or kept any more, and an edited alert has those it needs now.
func TestAnEditedAlertHasItsBars(t *testing.T) {
	src := &source{bars: walk(50000, 60, thursday)}
	m := sourced(t, src)
	a := add(t, m, `{"symbol":"BTCUSDT","tf":"1m","indicators":{"v":{"id":"sma","params":{"length":20}}},"conditions":[{"left":"v","op":"<","right":0}]}`)
	evaluate(t, m)
	r, _ := ta.Compute("vwap", src.bars, map[string]any{"anchor": "week"})
	line := r.Get("value")
	if _, err := m.Update(id(a), obj(t, isValue("1m", `{"id":"vwap","params":{"anchor":"week"}}`, "value", line[len(line)-1], ""))); err != nil {
		t.Fatal(err)
	}
	evaluate(t, m)
	if len(firedFor(m, a)) != 1 {
		t.Errorf("after the edit: asked for %v, %q", src.limits(), errorOn(m, a))
	}
}

// While the market is shut, the newest bar stays where it is, and the checks go on asking for the few that may
// have come since the last one.
func TestAShutMarketIsntLoadedAgain(t *testing.T) {
	src := &source{bars: walk(10000, 60, thursday)}
	m := sourced(t, src)
	add(t, m, `{"symbol":"AAPL","tf":"1m","indicators":{"v":{"id":"vwap"}},"conditions":[{"left":"v","op":"<","right":0}]}`)
	evaluate(t, m)
	src.limits()
	clock := thursday
	m.Now = func() time.Time { return clock }
	for range 2 * 24 * 4 {
		clock = clock.Add(15 * time.Minute)
		evaluate(t, m)
		if got := src.limits(); len(got) != 1 || got[0] > 100 {
			t.Fatalf("%v after the last bar, asked for %v bars", clock.Sub(thursday), got)
		}
	}
}

// A source that adds late trades to the volume of a recent bar, or has a bar without a price, still has its
// newest bars joined on to those kept.
func TestLateVolumeAndNaNsJoinOn(t *testing.T) {
	all := walk(50100, 60, thursday)
	all[49997].High = math.NaN()
	src := &source{bars: all[:50000]}
	m := sourced(t, src)
	calls := 0
	m.Candles = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
		calls++
		b, _ := src.candles(ctx, symbol, tf, limit)
		if len(b) >= 4 {
			b[len(b)-4].Volume += float64(calls)
		}
		return b, nil
	}
	add(t, m, `{"symbol":"BTCUSDT","tf":"1m","indicators":{"v":{"id":"vwap","params":{"anchor":"week"}}},"conditions":[{"left":"v","op":"<","right":0}]}`)
	evaluate(t, m)
	src.limits()
	clock := time.Unix(all[49999].Time, 0).Add(30 * time.Second)
	m.Now = func() time.Time { return clock }
	for k := 1; k <= 8; k++ {
		clock = clock.Add(15 * time.Second)
		src.bars = all[:50000+k/4]
		evaluate(t, m)
		if got := src.limits(); len(got) != 1 || got[0] > 100 {
			t.Errorf("check %d asked for %v bars", k, got)
		}
	}
}

// An alert goes by the bars that its own indicators need, and not by the most that another alert on its symbol
// needs: On Balance Volume, which counts from the first bar, has the same value beside a weekly VWAP as alone.
func TestAnAlertGoesByItsOwnBars(t *testing.T) {
	src := &source{bars: walk(50000, 60, thursday)}
	m := sourced(t, src)
	add(t, m, `{"symbol":"BTCUSDT","tf":"1m","indicators":{"v":{"id":"vwap","params":{"anchor":"week"}}},"conditions":[{"left":"v","op":"<","right":0}]}`)
	spec := `{"id":"obv"}`
	inds := obj(t, `{"x":`+spec+`}`)
	own := alerts.NeedsOf(inds, []any{obj(t, `{"left":"x","op":">","right":0}`)}, "BTCUSDT", "1m").Load(m.Now())
	r, err := ta.Compute("obv", src.bars[len(src.bars)-own:], nil)
	if err != nil {
		t.Fatal(err)
	}
	line := r.Get("value")
	a := add(t, m, isValue("1m", spec, "value", line[len(line)-1], ""))
	evaluate(t, m)
	if len(firedFor(m, a)) != 1 {
		t.Errorf("OBV beside a weekly VWAP isn't the one of its own %d bars (%q)", own, errorOn(m, a))
	}
}
