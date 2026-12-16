package shell

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/server"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
	"tradecraft/internal/ta"
)

// wavyBars is n hourly bars whose last opened at last, with a wave in their prices that the examples trade.
func wavyBars(n int, last time.Time) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		t := last.Add(-time.Duration(n-1-i) * time.Hour).Unix()
		p := 100 + 20*math.Sin(float64(i)/9) + 6*math.Sin(float64(i)/2.3) + float64(i)/50
		q := 100 + 20*math.Sin(float64(i+1)/9) + 6*math.Sin(float64(i+1)/2.3) + float64(i+1)/50
		bars[i] = series.Candle{Time: t, Open: p, High: math.Max(p, q) + 1, Low: math.Min(p, q) - 1, Close: q, Volume: 10 + float64(i%7)}
	}
	return bars
}

// withBars has the data serve bars.
func withBars(bars []series.Candle) func(*fakeData, *Config) {
	return func(f *fakeData, _ *Config) { f.bars = bars }
}

// asJSON is v as the server's reply would hold it.
func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A strategy run in the shell gives the trades and the stats POST /api/backtest gives for the same bars and
// rules: each example, and one with the bar magnifier, a stop and a short side.
func TestTheShellsRunIsTheServers(t *testing.T) {
	httpx.Offline = true
	oldDir, oldFixtures := store.DataDir, providers.FixtureDir
	store.DataDir = t.TempDir()
	providers.FixtureDir = filepath.Join("..", "..", "..", "quant-terminal", "test", "fixtures")
	t.Cleanup(func() { httpx.Offline, store.DataDir, providers.FixtureDir = false, oldDir, oldFixtures })
	cases := map[string]string{}
	for _, name := range backtest.ExampleNames() {
		cases[name] = exampleJSON(t, name)
	}
	cases["Magnified"] = `{"indicators":{"fast":{"id":"ema","params":{"length":5}},"slow":{"id":"ema","params":{"length":20}}},` +
		`"entryLong":[{"left":"fast","op":"crossesAbove","right":"slow"}],"exitLong":[{"left":"fast","op":"crossesBelow","right":"slow"}],` +
		`"entryShort":[{"left":"fast","op":"crossesBelow","right":"slow"}],"exitShort":[{"left":"fast","op":"crossesAbove","right":"slow"}],` +
		`"stopLossPct":4,"takeProfitPct":9,"intrabar":"magnifier","feePct":0.2,"positionPct":50}`
	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			pane := strings.Replace(strategyPane(name, params), `"tf":"1h"`, `"tf":"1D"`, 1)
			ts := strategyShell(t, pane, func(f *fakeData, _ *Config) {
				f.answer = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
					ch, err := providers.GetCandles(ctx, symbol, tf, limit)
					return ch.Candles, false, err
				}
			})
			run := ts.slot.strat.run
			if run == nil || run.Err != nil || run.Result == nil {
				t.Fatalf("the shell's run is %+v", run)
			}
			body, err := backtest.Decode([]byte(`{"symbol":"BINANCE:BTCUSDT","tf":"1D","limit":` + asJSON(t, len(run.Bars)) + `,"strategy":` + params + `}`))
			if err != nil {
				t.Fatal(err)
			}
			reply, err := server.Backtest(context.Background(), body.(*backtest.Object))
			if err != nil {
				t.Fatal(err)
			}
			var want struct {
				Bars   int             `json:"bars"`
				Stats  json.RawMessage `json:"stats"`
				Trades json.RawMessage `json:"trades"`
			}
			if err := json.Unmarshal([]byte(asJSON(t, reply)), &want); err != nil {
				t.Fatal(err)
			}
			if want.Bars != len(run.Bars) || want.Bars < 500 {
				t.Fatalf("the server tested %d bars and the shell %d", want.Bars, len(run.Bars))
			}
			if got := asJSON(t, run.Result.Stats); got != string(want.Stats) {
				t.Errorf("the shell's stats are\n%s\nthe server's\n%s", got, want.Stats)
			}
			if got := asJSON(t, run.Result.Trades); got != string(want.Trades) {
				t.Errorf("the shell's %d trades aren't the server's", len(run.Result.Trades))
			}
			if len(run.Result.Trades) == 0 {
				t.Error("the strategy made no trade on the fixture: the comparison says nothing")
			}
		})
	}
}

// On a live chart the report doesn't move while a bar forms, and a bar that closes reruns it once.
func TestALiveChartRerunsAtTheClose(t *testing.T) {
	quiet(t)
	bars := wavyBars(400, testStart.Add(-30*time.Minute))
	ts := strategyShell(t, strategyPane("EMA cross (9/21)", exampleJSON(t, "EMA cross (9/21)")), withBars(bars))
	waitForSources(t, ts)
	feeds := ts.data.liveFeeds()
	if len(feeds) == 0 {
		t.Fatal("the chart has no live feed")
	}
	feed := feeds[len(feeds)-1]
	first := ts.slot.strat.run
	if first == nil || len(first.Bars) != 400 {
		t.Fatalf("the first run is %+v", first)
	}
	// The forming bar moves: no run.
	last := bars[len(bars)-1]
	for i := range 3 {
		last.Close += float64(i + 1)
		last.High = math.Max(last.High, last.Close)
		feed.tick(last)
		ts.w.Frame()
		waitForStrategy(t, ts)
	}
	if ts.slot.strat.run != first || ts.slot.strat.starts != 1 {
		t.Fatalf("ticks of the forming bar started %d runs, want the first only", ts.slot.strat.starts)
	}
	// It closes: the next bar opens, and the report is run again, once, on what closed.
	next := series.Candle{Time: last.Time + 3600, Open: last.Close, High: last.Close + 1, Low: last.Close - 1, Close: last.Close, Volume: 1}
	feed.tick(next)
	ts.w.Frame()
	waitForStrategy(t, ts)
	next.Close++
	next.High++
	feed.tick(next)
	ts.w.Frame()
	waitForStrategy(t, ts)
	second := ts.slot.strat.run
	if ts.slot.strat.starts != 2 || second == first || len(second.Bars) != 401 || second.Bars[399] != last {
		t.Errorf("after the close there were %d runs, the last on %d bars", ts.slot.strat.starts, len(second.Bars))
	}
}

// In replay a strategy runs on the bars up to the cut, and each step runs it again; the step shows without
// waiting for the run.
func TestAStrategyInReplayStopsAtTheCut(t *testing.T) {
	bars := wavyBars(500, testStart.Add(-30*time.Minute))
	ts := strategyShell(t, strategyPane("EMA cross (9/21)", exampleJSON(t, "EMA cross (9/21)")), func(f *fakeData, _ *Config) {
		f.tfBars = map[string][]series.Candle{"1h": bars}
	})
	whole := ts.slot.strat.run
	if whole == nil || len(whole.Bars) != 500 || len(whole.Result.Trades) == 0 {
		t.Fatalf("before the replay the run is %+v", whole)
	}
	ts.startAt(0, 300)
	waitReplay(t, ts)
	waitForStrategy(t, ts)
	cut := ts.slot.strat.run
	if cut == whole || len(cut.Bars) != 301 || cut.Bars[300] != bars[300] {
		t.Fatalf("in replay the run is on %d bars, want the 301 up to the cut", len(cut.Bars))
	}
	for _, tr := range cut.Result.Trades {
		if tr.ExitTime > bars[300].Time {
			t.Errorf("a trade ends at %d, after the cut at %d", tr.ExitTime, bars[300].Time)
		}
	}
	// A step whose run can't end shows all the same.
	gate := make(chan struct{})
	strategyGate = gate
	t.Cleanup(func() { strategyGate = nil })
	ts.forward(t)
	if at, _ := ts.cutOf(0); at != bars[301].Time {
		t.Fatalf("the step didn't show while the strategy ran: the cut is at %d, want %d", at, bars[301].Time)
	}
	if ts.slot.strat.run != cut {
		t.Error("the report changed before its run ended")
	}
	close(gate)
	strategyGate = nil
	waitForStrategy(t, ts)
	if got := ts.slot.strat.run; got == cut || len(got.Bars) != 302 {
		t.Errorf("after the step the run is on %d bars, want 302", len(got.Bars))
	}
	// Out of the replay it is on all the bars again.
	ts.stopReplay()
	waitForAll(t, ts)
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	if got := ts.slot.strat.run; len(got.Bars) != 500 {
		t.Errorf("after the replay the run is on %d bars, want 500", len(got.Bars))
	}
}

const magnified = `{"indicators":{"fast":{"id":"ema","params":{"length":9}},"slow":{"id":"ema","params":{"length":21}}},` +
	`"entryLong":[{"left":"fast","op":"crossesAbove","right":"slow"}],"exitLong":[{"left":"fast","op":"crossesBelow","right":"slow"}],"stopLossPct":5,"intrabar":"magnifier"}`

// The bar magnifier asks for the lower interval's bars over the chart's span, as today's tester does: on 300
// hourly bars, 1m.
func TestTheMagnifierLoadsLowerBars(t *testing.T) {
	bars := wavyBars(300, testStart.Add(-30*time.Minute))
	minutes := make([]series.Candle, 0, 300*60)
	for _, b := range bars {
		for k := range int64(60) {
			minutes = append(minutes, series.Candle{Time: b.Time + 60*k, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: 1})
		}
	}
	ts := strategyShell(t, strategyPane("Magnified", magnified), func(f *fakeData, _ *Config) {
		f.tfBars = map[string][]series.Candle{"1h": bars, "1m": minutes}
	})
	var asked *candleCall
	for _, c := range ts.data.calls() {
		if c.Tf == "1m" {
			asked = &c
		}
	}
	if asked == nil || asked.Symbol != "BINANCE:BTCUSDT" || asked.Limit != 300*60+10 {
		t.Fatalf("the magnifier asked for %+v, want %d bars of 1m", asked, 300*60+10)
	}
	run := ts.slot.strat.run
	if run == nil || run.Err != nil || len(run.Sub) != 300*60 {
		t.Fatalf("the run is %+v", run)
	}
	want, err := backtest.Backtest(bars, mustDecode(t, magnified), backtest.Options{SubBars: minutes, Symbol: "BINANCE:BTCUSDT", Tf: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	if asJSON(t, run.Result.Stats) != asJSON(t, want.Stats) || run.Result.Stats.IntrabarCovered == 0 {
		t.Errorf("the magnified run's stats are %s, want %s", asJSON(t, run.Result.Stats), asJSON(t, want.Stats))
	}
}

func mustDecode(t *testing.T, s string) *backtest.Object {
	t.Helper()
	v, err := backtest.Decode([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*backtest.Object)
}

// A change of the rules while a run is in flight cancels it and starts another; the first one's result
// never lands.
func TestANewerRunCancelsTheOlder(t *testing.T) {
	bars := wavyBars(300, testStart.Add(-30*time.Minute))
	gate := make(chan struct{})
	ended := make(chan error, 4)
	ts := openTestShellWith(t, strategyPane("Magnified", magnified), &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.tfBars = map[string][]series.Candle{"1h": bars, "1m": bars}
		f.gates = map[string]chan struct{}{"1m": gate}
		f.gateEnded = ended
	})
	waitForAll(t, ts)
	waitForStudies(t, ts)
	ts.w.Frame()
	if !ts.slot.strat.runs.Busy() || ts.slot.strat.starts != 1 {
		t.Fatalf("the run isn't in flight: %d starts", ts.slot.strat.starts)
	}
	// Other rules, which need no lower bars.
	ts.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		inds[0].Params = json.RawMessage(exampleJSON(t, "EMA cross (9/21)"))
		return inds
	})
	ts.w.Frame()
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the older run ended with %v, want cancelled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the older run wasn't cancelled")
	}
	waitForStrategy(t, ts)
	run := ts.slot.strat.run
	if ts.slot.strat.starts != 2 || run == nil || run.Err != nil || run.Sub != nil {
		t.Errorf("after the change there were %d runs and the report is %+v", ts.slot.strat.starts, run)
	}
	close(gate)
}

// Two charts with a strategy each: the runs end in the other order and each lands on its own chart. One
// whose chart went is dropped.
func TestARunLandsOnItsOwnChart(t *testing.T) {
	quiet(t)
	one, two := wavyBars(300, testStart.Add(-30*time.Minute)), wavyBars(260, testStart.Add(-30*time.Minute))
	gates := map[string]chan struct{}{"A:ONE": make(chan struct{}), "B:TWO": make(chan struct{})}
	pane := func(symbol, uid string) string {
		return `{"symbol":"` + symbol + `","tf":"1h","indicators":[{"uid":"` + uid + `","id":"strategy:Magnified","params":` + magnified + `}]}`
	}
	ts := openTestShellWith(t, `{"layout":"2v","panes":[`+pane("A:ONE", "s1")+`,`+pane("B:TWO", "s2")+`],"settings":{"volume":false}}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
			bars := one
			if symbol == "B:TWO" {
				bars = two
			}
			if tf != "1m" {
				return bars, false, nil
			}
			select {
			case <-gates[symbol]:
				return bars, false, nil
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
		}
	})
	waitForAll(t, ts)
	ts.w.Frame()
	a, b := ts.slots[0], ts.slots[1]
	if !a.strat.runs.Busy() || !b.strat.runs.Busy() {
		t.Fatal("the two runs aren't in flight")
	}
	close(gates["B:TWO"])
	deadline := time.Now().Add(5 * time.Second)
	for b.strat.run == nil && time.Now().Before(deadline) {
		ts.w.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	if b.strat.run == nil || len(b.strat.run.Bars) != 260 || a.strat.run != nil {
		t.Fatalf("after the second chart's run ended the reports are %v and %v", a.strat.run, b.strat.run)
	}
	close(gates["A:ONE"])
	waitForStrategy(t, ts)
	if a.strat.run == nil || len(a.strat.run.Bars) != 300 || len(b.strat.run.Bars) != 260 {
		t.Fatalf("the first chart's report is %+v", a.strat.run)
	}
	// The second chart starts another run, and goes before it ends.
	gates["B:TWO"] = make(chan struct{})
	ts.within(b, func() {
		ts.changeIndicators(func(inds []state.Indicator) []state.Indicator {
			inds[0].Params = json.RawMessage(strings.Replace(magnified, `"stopLossPct":5`, `"stopLossPct":6`, 1))
			return inds
		})
	})
	ts.w.Frame()
	if !b.strat.runs.Busy() {
		t.Fatal("the second chart's new run isn't in flight")
	}
	was := a.strat.run
	ts.setGrid("s")
	waitForAll(t, ts)
	close(gates["B:TWO"])
	for range 20 {
		ts.w.Frame()
		time.Sleep(time.Millisecond)
	}
	if len(ts.slots) != 1 || ts.slots[0] != a || a.strat.run != was {
		t.Errorf("after the second chart went the window has %d charts and the first's report changed: %v", len(ts.slots), a.strat.run != was)
	}
}

// Rules that name an indicator the strategy doesn't have, and params that are no rules at all, say why in
// the legend row and the report; nothing is drawn and the chart is as it was.
func TestABadRuleSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct{ params, why string }{
		"an indicator nobody defined": {`{"entryLong":[{"left":"nope","op":">","right":1}],"exitLong":[]}`, "nope"},
		"an unknown operator":         {`{"entryLong":[{"left":"close","op":"near","right":1}]}`, "near"},
		"params that are a list":      {`[1,2]`, "rules"},
	} {
		t.Run(name, func(t *testing.T) {
			quiet(t)
			bars := wavyBars(300, testStart.Add(-30*time.Minute))
			ts := strategyShell(t, strategyPane("Broken", tc.params), withBars(bars))
			run := ts.slot.strat.run
			if run == nil || run.Err == nil || !strings.Contains(run.Err.Error(), tc.why) {
				t.Fatalf("the run is %+v, want an error naming %q", run, tc.why)
			}
			if want, err := backtest.Backtest(bars, mustDecodeAny(tc.params), backtest.Options{Symbol: "BINANCE:BTCUSDT", Tf: "1h"}); err != nil && err.Error() != run.Err.Error() {
				t.Errorf("the shell says %q and the engine, as the server's reply has it, %q (%v)", run.Err, err, want)
			}
			st := studyOf(ts, "s1")
			if st == nil || !strings.Contains(st.Err, tc.why) {
				t.Errorf("the legend row is %+v, want the error in it", st)
			}
			if n := len(ts.chart.TradeMarks("strategy:Broken")); n != 0 {
				t.Errorf("%d trade marks are drawn for a strategy that didn't run", n)
			}
			if d := ts.chart.Data(); len(d.Bars) != 300 {
				t.Errorf("the chart has %d bars", len(d.Bars))
			}
		})
	}
}

// mustDecodeAny is s decoded as the engine takes a strategy, nil when it is no object.
func mustDecodeAny(s string) any {
	v, err := backtest.Decode([]byte(s))
	if err != nil {
		return nil
	}
	if o, ok := v.(*backtest.Object); ok {
		return o
	}
	return backtest.NewObject()
}

// An indicator that the page's own engine doesn't have, a custom one or an imported signal's, is asked of
// Data.Compute, which a page's server answers: the strategy runs in the page as it does in the window.
func TestACustomIndicatorIsAskedOfData(t *testing.T) {
	quiet(t)
	bars := wavyBars(300, testStart.Add(-30*time.Minute))
	params := `{"indicators":{"signal":{"id":"custom:signal-mine"}},"entryLong":[{"left":"signal","op":">","right":0}],"exitLong":[{"left":"signal","op":"<=","right":0}]}`
	ts := strategyShell(t, strategyPane("Signal mine", params), func(f *fakeData, _ *Config) {
		f.bars = bars
		f.compute = func(_ context.Context, id string, b []series.Candle, _ map[string]any) (*ta.Result, error) {
			if id != "custom:signal-mine" {
				return ta.Compute(id, b, nil)
			}
			out := make([]float64, len(b))
			for i := range out {
				out[i] = float64(i/25%2)*2 - 1
			}
			return &ta.Result{Series: map[string][]float64{"value": out}}, nil
		}
	})
	run := ts.slot.strat.run
	if run == nil || run.Err != nil || len(run.Result.Trades) < 3 {
		t.Fatalf("the run on a custom indicator is %+v", run)
	}
	asked := 0
	for _, c := range ts.data.computes() {
		if c.ID == "custom:signal-mine" && len(c.Bars) == 300 && c.On.Tf == "1h" {
			asked++
		}
	}
	if asked != 1 {
		t.Errorf("Data.Compute was asked for the custom indicator %d times, want once", asked)
	}
}
