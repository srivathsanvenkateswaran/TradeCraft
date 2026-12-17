package backtest_test

import (
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Ported from quant-terminal/test/backtest.test.js.

func TestFillsOnTheNextBarOpen(t *testing.T) {
	bars := btc(t)
	r := mustBacktest(t, bars, with(t, backtest.Example("EMA cross (9/21)"), `{"slippagePct":0.05}`), backtest.Options{})
	if len(r.Trades) <= 5 {
		t.Fatalf("%d trades", len(r.Trades))
	}
	for _, tr := range r.Trades {
		i := -1
		for k, b := range bars {
			if b.Time == tr.EntryTime {
				i = k
				break
			}
		}
		if i <= 0 {
			t.Fatalf("entry at bar %d", i)
		}
		if math.Abs(tr.EntryPrice-bars[i].Open*1.0005) >= 1e-6 {
			t.Errorf("entry %v, want open x (1 + slippage) = %v", tr.EntryPrice, bars[i].Open*1.0005)
		}
	}
}

func TestEquityAccountsForEveryTrade(t *testing.T) {
	s := with(t, backtest.Example("RSI mean reversion (30/55)"), `{"initialCapital":10000}`)
	r := mustBacktest(t, btc(t), s, backtest.Options{})
	sum := 0.0
	for _, tr := range r.Trades {
		sum += tr.PnL
	}
	if math.Abs(10000+sum-r.Equity[len(r.Equity)-1].Value) >= 1e-6 {
		t.Errorf("10000 + %v != %v", sum, r.Equity[len(r.Equity)-1].Value)
	}
	if r.Stats.TotalTrades != len(r.Trades) {
		t.Errorf("totalTrades %d, %d trades", r.Stats.TotalTrades, len(r.Trades))
	}
}

func TestStopsCapTheLoss(t *testing.T) {
	s := with(t, backtest.Example("EMA cross (9/21)"), `{"stopLossPct":2,"feePct":0,"slippagePct":0}`)
	r := mustBacktest(t, btc(t), s, backtest.Options{})
	n := 0
	for _, tr := range r.Trades {
		if tr.ExitReason == "Stop" {
			n++
			if tr.PnLPct < -2-15 {
				t.Errorf("a stopped trade lost %v%%: a gap through the stop is the only way past -2%%", tr.PnLPct)
			}
		}
	}
	if n == 0 {
		t.Error("no trade was stopped")
	}
}

func TestShortsMakeMoneyWhenPriceFalls(t *testing.T) {
	down := make([]series.Candle, 60)
	for i := range down {
		f := float64(i)
		down[i] = series.Candle{Time: int64(i) * 86400, Open: 100 - f, High: 101 - f, Low: 99 - f, Close: 100 - f, Volume: 1}
	}
	s := obj(t, `{"indicators":{},"entryShort":[{"left":"close","op":"<","right":95}],"exitShort":[{"left":"close","op":"<","right":50}],"feePct":0,"slippagePct":0}`)
	r := mustBacktest(t, down, s, backtest.Options{})
	if r.Trades[0].Side != "short" || !(r.Trades[0].PnL > 0) {
		t.Errorf("%+v", r.Trades[0])
	}
}

func TestEveryExampleRunsAndExportsCSV(t *testing.T) {
	bars := btc(t)
	for _, name := range backtest.ExampleNames() {
		r := mustBacktest(t, bars, backtest.Example(name), backtest.Options{})
		if len(r.Equity) != len(bars) {
			t.Errorf("%s: %d equity points", name, len(r.Equity))
		}
		if !strings.HasPrefix(backtest.TradesCSV(r.Trades), "side,") {
			t.Errorf("%s: CSV", name)
		}
	}
	if n := len(backtest.ExampleNames()); n != 5 {
		t.Errorf("%d examples", n)
	}
}

func TestLinePrice(t *testing.T) {
	line := func(extend string) func(float64) float64 {
		return backtest.LinePrice(obj(t, `{"t1":100,"p1":10,"t2":200,"p2":20,"extend":"`+extend+`"}`))
	}
	trend := line("none")
	if trend(150) != 15 {
		t.Errorf("trend(150) = %v", trend(150))
	}
	if !math.IsNaN(trend(250)) {
		t.Error("a trend line stops at its second point")
	}
	ray := line("right")
	if ray(300) != 30 {
		t.Errorf("ray(300) = %v", ray(300))
	}
	if !math.IsNaN(ray(50)) {
		t.Error("a ray has nothing behind its start")
	}
	if ext := line("both"); ext(0) != 0 {
		t.Errorf("ext(0) = %v", ext(0))
	}
	// extend defaults to none
	if !math.IsNaN(backtest.LinePrice(obj(t, `{"t1":100,"p1":10,"t2":200,"p2":20}`))(250)) {
		t.Error("extend defaults to none")
	}
}

func TestPriceCrossingADrawnLine(t *testing.T) {
	closes := []float64{5, 6, 7, 12, 13}
	bars := make([]series.Candle, len(closes))
	for i, c := range closes {
		bars[i] = series.Candle{Time: int64(i) * 10, Open: c, High: c, Low: c, Close: c, Volume: 1}
	}
	rising := obj(t, `{"line":{"t1":0,"p1":8,"t2":40,"p2":12,"extend":"right"}}`) // 8, 9, 10, 11, 12
	rule := backtest.NewObject("left", "close", "op", "crossesAbove", "right", rising)
	test, err := backtest.ConditionFn(bars, nil, nil)(rule)
	if err != nil {
		t.Fatal(err)
	}
	var got []bool
	for i := range bars {
		ok, _ := test(i)
		got = append(got, ok)
	}
	if want := []bool{false, false, false, true, false}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Jeff's asks: exit on whichever rule fires first, and a time exit when nothing else has.
func flat(closes ...float64) []series.Candle {
	out := make([]series.Candle, len(closes))
	for i, c := range closes {
		out[i] = series.Candle{Time: 1700000000 + int64(i)*86400, Open: c, High: c, Low: c, Close: c, Volume: 1}
	}
	return out
}

const noCosts = `"feePct":0,"slippagePct":0`

func TestExitMatchAny(t *testing.T) {
	b := flat(100, 100, 120, 130, 125, 90, 80, 80)
	s := obj(t, `{`+noCosts+`,"entryLong":[{"left":"close","op":">","right":110}],
		"exitLong":[{"left":"close","op":"<","right":128},{"left":"close","op":"<","right":100}]}`)
	// Long from bar 3's open (signal on bar 2). Bar 4 closes at 125: only the first rule is true; bar 5 at 90: both.
	anyR := mustBacktest(t, b, with(t, s, `{"exitMatch":"any"}`), backtest.Options{})
	if anyR.Trades[0].ExitTime != b[5].Time || anyR.Trades[0].ExitReason != "Exit long" {
		t.Errorf("any: %+v", anyR.Trades[0])
	}
	if r := mustBacktest(t, b, s, backtest.Options{}); r.Trades[0].ExitTime != b[6].Time {
		t.Errorf("all: %+v", r.Trades[0])
	}
}

func TestMaxBarsInTrade(t *testing.T) {
	closes := make([]float64, 30)
	for i := range closes {
		closes[i] = 100 + float64(i)
	}
	b := flat(closes...)
	s := obj(t, `{`+noCosts+`,"entryLong":[{"left":"close","op":">","right":0}],"maxBarsInTrade":5}`)
	r := mustBacktest(t, b, s, backtest.Options{})
	if len(r.Trades) <= 2 {
		t.Fatalf("%d trades", len(r.Trades))
	}
	for _, tr := range r.Trades[:len(r.Trades)-1] {
		if tr.Bars != 5 || tr.ExitReason != "Time exit" {
			t.Errorf("%+v", tr)
		}
	}
	early := mustBacktest(t, b, with(t, s, `{"exitLong":[{"left":"close","op":">=","right":103}]}`), backtest.Options{}).Trades[0]
	if early.ExitReason != "Exit long" || early.Bars >= 5 {
		t.Errorf("early: %+v", early)
	}
	if r := mustBacktest(t, b, with(t, s, `{"maxBarsInTrade":0}`), backtest.Options{}); len(r.Trades) != 0 || r.Open == nil {
		t.Errorf("0 turns it off: %d trades, open %v", len(r.Trades), r.Open)
	}
}

// @mats8038: real tick and spread simulation.
func day(i int, o, h, l, c float64) series.Candle {
	return series.Candle{Time: 1700000000 + int64(i)*86400, Open: o, High: h, Low: l, Close: c, Volume: 1}
}

func TestSpreadFillsAtAskAndBid(t *testing.T) {
	b := []series.Candle{day(0, 100, 100, 100, 100), day(1, 100, 100, 100, 100), day(2, 100, 100, 100, 100), day(3, 100, 100, 100, 100)}
	s := obj(t, `{`+noCosts+`,"spreadPct":0.2,"entryLong":[{"left":"close","op":">","right":0}],"exitLong":[{"left":"close","op":">","right":0}]}`)
	r := mustBacktest(t, b, s, backtest.Options{})
	tr := r.Trades[0]
	if math.Abs(tr.EntryPrice-100.1) >= 1e-9 || math.Abs(tr.ExitPrice-99.9) >= 1e-9 {
		t.Errorf("%+v", tr)
	}
	if !regexp.MustCompile(`0.2% spread`).MatchString(r.Stats.FeesAndSlippage) {
		t.Errorf("feesAndSlippage %q", r.Stats.FeesAndSlippage)
	}
}

func TestLongStopTriggersOnTheBid(t *testing.T) {
	b := []series.Candle{day(0, 100, 100, 100, 100), day(1, 100, 100, 98.15, 99), day(2, 99, 99, 99, 99)}
	s := obj(t, `{`+noCosts+`,"stopLossPct":2,"entryLong":[{"left":"close","op":">","right":0}]}`)
	if r := mustBacktest(t, b, s, backtest.Options{}); len(r.Trades) != 0 || r.Open == nil {
		t.Errorf("mid: the position stays open: %+v, open %v", r.Trades, r.Open)
	}
	if r := mustBacktest(t, b, with(t, s, `{"spreadPct":0.2}`), backtest.Options{}); r.Trades[0].ExitReason != "Stop" {
		t.Errorf("bid 98.05 < stop 98.098: %s", r.Trades[0].ExitReason)
	}
}

func TestFillsInsideABar(t *testing.T) {
	// Bar 1 touches both the 2% stop (98) and the 2% target (102); its high is nearer the open than its low.
	b := []series.Candle{day(0, 100, 100, 100, 100), day(1, 100, 102.5, 97, 100), day(2, 100, 100, 100, 100)}
	s := obj(t, `{`+noCosts+`,"stopLossPct":2,"takeProfitPct":2,"entryLong":[{"left":"close","op":">","right":0}]}`)
	if r := mustBacktest(t, b, s, backtest.Options{}); r.Trades[0].ExitReason != "Stop" {
		t.Errorf("worst: %s", r.Trades[0].ExitReason)
	}
	if r := mustBacktest(t, b, with(t, s, `{"intrabar":"ohlc"}`), backtest.Options{}); r.Trades[0].ExitReason != "Target" {
		t.Errorf("ohlc: %s", r.Trades[0].ExitReason)
	}
	// The real lower-timeframe bars show it fell first.
	sub := []series.Candle{
		{Time: b[1].Time, Open: 100, High: 100, Low: 97, Close: 97.5},
		{Time: b[1].Time + 43200, Open: 97.5, High: 102.5, Low: 97.5, Close: 100},
	}
	mag := with(t, s, `{"intrabar":"magnifier"}`)
	m := mustBacktest(t, b, mag, backtest.Options{SubBars: sub})
	if m.Trades[0].ExitReason != "Stop" || m.Trades[0].ExitPrice != 98 {
		t.Errorf("magnifier: %+v", m.Trades[0])
	}
	if m.Stats.IntrabarCovered != 1 {
		t.Errorf("covered %d", m.Stats.IntrabarCovered)
	}
	if !strings.Contains(m.Stats.Fills, "inside 1 of 3 bars, the rest on the OHLC path") {
		t.Errorf("fills %q", m.Stats.Fills)
	}
	// Rising first inside the bar: the target fills.
	up := []series.Candle{
		{Time: b[1].Time, Open: 100, High: 102.5, Low: 100, Close: 101},
		{Time: b[1].Time + 43200, Open: 101, High: 101, Low: 97, Close: 100},
	}
	if r := mustBacktest(t, b, mag, backtest.Options{SubBars: up}); r.Trades[0].ExitReason != "Target" {
		t.Errorf("rising first: %s", r.Trades[0].ExitReason)
	}
}

func TestBarOpeningPastTheStopFillsAtTheOpen(t *testing.T) {
	b := []series.Candle{day(0, 100, 100, 100, 100), day(1, 100, 100, 99, 99), day(2, 95, 96, 94, 95), day(3, 95, 95, 95, 95)}
	s := obj(t, `{`+noCosts+`,"stopLossPct":2,"entryLong":[{"left":"close","op":">","right":0}]}`)
	for _, ib := range backtest.Intrabar {
		tr := mustBacktest(t, b, with(t, s, `{"intrabar":"`+ib+`"}`), backtest.Options{}).Trades[0]
		if tr.ExitReason != "Stop" || tr.ExitPrice != 95 {
			t.Errorf("%s: %+v", ib, tr)
		}
	}
}

func TestMagnifierTf(t *testing.T) {
	for _, c := range []struct {
		tf, span int64
		want     string
	}{{14400, 1000 * 14400, "15m"}, {86400, 1000 * 86400, "4h"}, {3600, 300 * 3600, "1m"}, {3600, 500 * 3600, "5m"}, {60, 1000 * 60, ""}} {
		m, ok := backtest.MagnifierTf(c.tf, c.span, 0)
		if m.Tf != c.want || ok != (c.want != "") {
			t.Errorf("MagnifierTf(%d, %d) = %v %v, want %q", c.tf, c.span, m, ok, c.want)
		}
	}
}

// ---------- conditionFn ----------

// The assertion indicators.test.js makes on docs/alert-example.js that the ta port left out: an
// alert on the indicator's output ("sig.buy > 0") fires on exactly its signal bars. The indicator is
// the Go translation in internal/ta's tests (alertExampleSpec), mirrored here.
func TestAlertExampleConditionFiresOnItsSignalBars(t *testing.T) {
	bars := btc(t)
	spec := ta.Spec{
		"id":      "custom:alert-example",
		"name":    "EMA cross with RSI filter (alerts)",
		"overlay": false,
		"inputs": []any{
			map[string]any{"key": "fast", "label": "Fast EMA", "type": "int", "default": 9, "min": 1},
			map[string]any{"key": "slow", "label": "Slow EMA", "type": "int", "default": 21, "min": 1},
			map[string]any{"key": "rsiLength", "label": "RSI length", "type": "int", "default": 14, "min": 1},
		},
		"outputs": []any{
			map[string]any{"key": "buy", "label": "Buy signal", "kind": "histogram", "color": "#26a69a"},
			map[string]any{"key": "sell", "label": "Sell signal", "kind": "histogram", "color": "#ef5350"},
		},
		"calc": ta.RawCalcFunc(func(bars []series.Candle, p ta.Params) (any, error) {
			c := ta.Source(bars, "close")
			fast, slow := ta.EMA(c, p.Int("fast")), ta.EMA(c, p.Int("slow"))
			rsi := ta.RSI(c, p.Int("rsiLength"))
			up, down := ta.Crossover(fast, slow), ta.Crossunder(fast, slow)
			buy, sell, markers := make([]any, len(bars)), make([]any, len(bars)), []any{}
			for i, bar := range bars {
				buy[i], sell[i] = 0, 0
				if up[i] && rsi[i] < 70 {
					buy[i] = 1
				}
				if down[i] && rsi[i] > 30 {
					sell[i] = 1
				}
				if buy[i] == 1 {
					markers = append(markers, map[string]any{"time": bar.Time, "position": "belowBar", "shape": "arrowUp", "color": "#26a69a", "text": "Buy"})
				} else if sell[i] == 1 {
					markers = append(markers, map[string]any{"time": bar.Time, "position": "aboveBar", "shape": "arrowDown", "color": "#ef5350", "text": "Sell"})
				}
			}
			return map[string]any{"buy": buy, "sell": sell, "markers": markers}, nil
		}),
	}
	if p := ta.Problems(spec, true); len(p) != 0 {
		t.Fatalf("problems: %v", p)
	}
	if _, err := ta.RegisterSpec(spec); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ta.Unregister("custom:alert-example") })
	out, err := ta.Compute("custom:alert-example", bars, nil)
	if err != nil {
		t.Fatal(err)
	}
	inds := obj(t, `{"sig":{"id":"custom:alert-example","params":{}}}`)
	fired, err := backtest.ConditionFn(bars, inds, nil)(obj(t, `{"left":"sig.buy","op":">","right":0}`))
	if err != nil {
		t.Fatal(err)
	}
	var signalBars, firedBars []int
	for i, v := range out.Get("buy") {
		if v == 1 {
			signalBars = append(signalBars, i)
		}
	}
	for i := range bars {
		if ok, _ := fired(i); ok {
			firedBars = append(firedBars, i)
		}
	}
	if len(signalBars) == 0 {
		t.Fatal("the fixture has at least one buy signal")
	}
	if !reflect.DeepEqual(firedBars, signalBars) {
		t.Errorf("fired on %v, signals on %v", firedBars, signalBars)
	}
}

func TestConditionErrors(t *testing.T) {
	bars := btc(t)
	inds := obj(t, `{"fast":{"id":"ema","params":{"length":9}},"bad":{"id":"nope"},"st":{"id":"supertrend"}}`)
	build := func(rule string) (backtest.Test, error) {
		return backtest.ConditionFn(bars, inds, nil)(obj(t, rule))
	}
	for rule, want := range map[string]string{
		`{"left":"nope","op":">","right":1}`:      `Unknown operand "nope". Define it under indicators or use a price field or number.`,
		`{"left":{"x":1},"op":">","right":1}`:     `Unknown operand "[object Object]". Define it under indicators or use a price field or number.`,
		`{"left":"bad","op":">","right":1}`:       `Unknown indicator: nope`,
		`{"left":"fast.nope","op":">","right":1}`: `Indicator "fast" (ema) has no output "nope"`,
		`{"op":">","right":1}`:                    `Unknown operand "undefined". Define it under indicators or use a price field or number.`,
	} {
		if _, err := build(rule); err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", rule, err, want)
		}
	}
	// An unknown operator only fails on a bar where both sides have values, as the JS throws there.
	test, err := build(`{"left":"fast","op":"bogus","right":"close"}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := test(0); err != nil {
		t.Errorf("bar 0 has no EMA yet: %v", err)
	}
	if _, err := test(100); err == nil || err.Error() != `Unknown operator "bogus"` {
		t.Errorf("bar 100: %v", err)
	}
	// Numbers as strings, price fields, an output that isn't the first.
	for rule, want := range map[string]bool{
		`{"left":"close","op":">","right":"1e3"}`:       true,
		`{"left":" 5 ","op":"<","right":6}`:             true,
		`{"left":"st.direction","op":"<=","right":"1"}`: true,
		`{"left":"hl2","op":">","right":"high"}`:        false,
	} {
		test, err := build(rule)
		if err != nil {
			t.Fatalf("%s: %v", rule, err)
		}
		if ok, _ := test(500); ok != want {
			t.Errorf("%s at bar 500 = %v", rule, ok)
		}
	}
	if _, err := backtest.Backtest(bars, obj(t, `{"entryLong":[{"left":"close","op":"bogus","right":1}]}`), backtest.Options{}); err == nil || err.Error() != `Unknown operator "bogus"` {
		t.Errorf("backtest with a bad operator: %v", err)
	}
	if _, err := backtest.Backtest(bars, obj(t, `{"exitLong":null}`), backtest.Options{}); err == nil || err.Error() != "Cannot read properties of null (reading 'map')" {
		t.Errorf("null rules: %v", err)
	}
}

func TestSettingsAsStringsAndTruthiness(t *testing.T) {
	bars := btc(t)
	base := backtest.Example("EMA cross (9/21)")
	a := mustBacktest(t, bars, with(t, base, `{"feePct":0.2,"stopLossPct":3,"positionPct":50}`), backtest.Options{})
	b := mustBacktest(t, bars, with(t, base, `{"feePct":"0.2","stopLossPct":"3","positionPct":"50"}`), backtest.Options{})
	if !reflect.DeepEqual(a.Trades, b.Trades) {
		t.Error("numbers as strings should test the same")
	}
	if b.Stats.FeesAndSlippage != "0.2% fee + 0% slippage per side" {
		t.Errorf("%q", b.Stats.FeesAndSlippage)
	}
	// "0" is truthy in JS: a stop at the entry price.
	z := mustBacktest(t, bars, with(t, base, `{"stopLossPct":"0","feePct":0,"slippagePct":0}`), backtest.Options{})
	for _, tr := range z.Trades {
		if tr.ExitReason != "Stop" {
			t.Errorf("stopLossPct \"0\" puts the stop at the entry: %+v", tr)
			break
		}
	}
	if s := mustBacktest(t, bars, with(t, base, `{"spreadPct":"0"}`), backtest.Options{}).Stats.FeesAndSlippage; s != "0% fee + 0% slippage per side + 0% spread" {
		t.Errorf("%q", s)
	}
}

func TestStatsJSON(t *testing.T) {
	r := mustBacktest(t, flat(100, 100, 100), obj(t, `{}`), backtest.Options{})
	b, err := backtest.Marshal(r.Stats)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"netProfit":0,"netProfitPct":0,"openPnl":0,"totalPnl":0,"totalPnlPct":0,"buyHoldPct":0,"cagrPct":0,"totalTrades":0,"winRatePct":null,"profitFactor":null,"maxDrawdownPct":0,"avgTradePct":null,"avgWinPct":null,"avgLossPct":null,"largestWin":null,"largestLoss":null,"sharpe":null,"sortino":null,"exposurePct":0,"feesAndSlippage":"0% fee + 0% slippage per side","fills":"Stop first when a bar touches both","intrabarCovered":0}`
	if string(b) != want {
		t.Errorf("\n got %s\nwant %s", b, want)
	}
}

// ---------- JSON values and JS coercions ----------

func TestToFixedRoundsHalvesAwayFromZero(t *testing.T) {
	for _, c := range []struct {
		x    float64
		d    int
		want string
	}{
		{0.125, 2, "0.13"}, {2.5, 0, "3"}, {-2.5, 0, "-3"}, {62.5, 0, "63"}, {1.005, 2, "1.00"},
		{-0.001, 2, "-0.00"}, {0, 2, "0.00"}, {123.456, 1, "123.5"}, {1e21, 2, "1e+21"},
		{math.NaN(), 2, "NaN"}, {math.Inf(1), 2, "Infinity"}, {0.000001, 3, "0.000"}, {5e-7, 7, "0.0000005"},
	} {
		if got := backtest.ToFixed(c.x, c.d); got != c.want {
			t.Errorf("ToFixed(%v, %d) = %s, want %s", c.x, c.d, got, c.want)
		}
	}
	if r := backtest.Round(-0.001, 2); r != 0 || math.Signbit(r) {
		t.Errorf("Round(-0.001) = %v, want 0", r)
	}
}

func TestDecodeKeepsKeyOrderAndMarshalMatchesJSONStringify(t *testing.T) {
	src := `{"b":1,"a":{"z":[1,2.50,"x<y&z"],"y":null},"2":true,"1":"\u0001\u2028","b":3}`
	v, err := backtest.Decode([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := backtest.Marshal(v)
	want := "{\"1\":\"\\u0001\u2028\",\"2\":true,\"b\":3,\"a\":{\"z\":[1,2.5,\"x<y&z\"],\"y\":null}}"
	if string(got) != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	o := v.(*backtest.Object)
	o.Set("u", backtest.Undefined)
	if got, _ := backtest.Marshal(o); string(got) != want {
		t.Errorf("undefined keys are left out: %s", got)
	}
	ind, _ := backtest.MarshalIndent([]any{backtest.NewObject("a", []any{}, "b", backtest.NewObject())})
	if string(ind) != "[\n  {\n    \"a\": [],\n    \"b\": {}\n  }\n]" {
		t.Errorf("indent: %s", ind)
	}
	for _, bad := range []string{"", "{", "{} {}", "nul"} {
		if _, err := backtest.Decode([]byte(bad)); err == nil {
			t.Errorf("%q decoded", bad)
		}
	}
}

func TestJSCoercions(t *testing.T) {
	for v, want := range map[any]float64{"": 0, " 12 ": 12, "0x1f": 31, "1e3": 1000, "abc": math.NaN(), true: 1, nil: 0} {
		if got := backtest.Num(v); got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("Num(%#v) = %v", v, got)
		}
	}
	if !math.IsNaN(backtest.Num(backtest.Undefined)) {
		t.Error("Number(undefined) is NaN")
	}
	for v, want := range map[any]string{nil: "null", 1e21: "1e+21", 1.5e-7: "1.5e-7", math.Copysign(0, -1): "0", true: "true"} {
		if got := backtest.String(v); got != want {
			t.Errorf("String(%#v) = %s", v, got)
		}
	}
	if backtest.String([]any{1.0, nil, "a"}) != "1,,a" {
		t.Error("String([1, null, 'a'])")
	}
	for v, want := range map[any]bool{"0": true, 0.0: false, "": false, nil: false, math.NaN(): false} {
		if backtest.Truthy(v) != want {
			t.Errorf("Truthy(%#v)", v)
		}
	}
	if !backtest.Truthy(backtest.NewObject()) || backtest.Truthy(backtest.Undefined) {
		t.Error("objects are truthy, undefined isn't")
	}
}
