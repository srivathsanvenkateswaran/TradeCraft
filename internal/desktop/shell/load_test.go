package shell

import (
	"encoding/json"
	"errors"
	"fmt"
	"gioui.org/io/key"
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// waitForCall waits until Candles has been asked for c, which the load's goroutine does.
func waitForCall(t *testing.T, ts *testShell, c candleCall) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(ts.data.calls(), c) {
		if time.Now().After(deadline) {
			t.Fatalf("Candles wasn't asked for %v: %v", c, ts.data.calls())
		}
		time.Sleep(time.Millisecond)
	}
}

// patch is a change from a browser tab: the server's PATCH of the state.
//
// It is today's browser version's PATCH, which names the layout it loaded, the open one, in its header.
func patch(t *testing.T, ts *testShell, key, js string) {
	t.Helper()
	var open string
	ts.store.View(func(st *state.State) { open, _ = st.OpenLayoutID() })
	if err := ts.store.PatchFrom("http", open, map[string]json.RawMessage{key: json.RawMessage(js)}); err != nil {
		t.Fatal(err)
	}
}

// drainWakes forgets the wakes so far.
func drainWakes(ts *testShell) {
	for len(ts.data.woke) > 0 {
		<-ts.data.woke
	}
}

// paneSymbol is the symbol of the state's first pane.
func paneSymbol(ts *testShell) (sym string) {
	ts.store.View(func(st *state.State) {
		if len(st.Panes) > 0 && st.Panes[0].Symbol != nil {
			sym = *st.Panes[0].Symbol
		}
	})
	return sym
}

// The first load is the state's chart, in the state's type and theme.
func TestStartLoadsTheStatesChart(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"1h","type":"line","log":true}],`+
		`"settings":{"bars":500,"theme":"light","volume":false,"utc":true}}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.data.calls(); len(got) != 1 || got[0] != (candleCall{"US:AAPL", "1h", 500}) {
		t.Errorf("asked for %v", got)
	}
	if ts.chart.Type() != chart.Line || ts.chart.ShowVolume || ts.th.Tokens.Name != "light" {
		t.Errorf("type %v, volume %v, theme %q", ts.chart.Type(), ts.chart.ShowVolume, ts.th.Tokens.Name)
	}
	if d := ts.chart.Data(); d.Symbol != "US:AAPL" || len(d.Bars) != len(openBars) {
		t.Errorf("the chart has %s with %d bars", d.Symbol, len(d.Bars))
	}
	// Opening the state wrote nothing to it.
	if got := written(t, ts); !isJSON(t, got, `{"panes":[{"symbol":"US:AAPL","tf":"1h","type":"line","log":true}],`+
		`"settings":{"bars":500,"theme":"light","volume":false,"utc":true}}`) {
		t.Errorf("the state is now %v", got)
	}
}

// A load that fails, or brings no bars, empties the chart but for its title, and the chart area says why.
// The header keeps working and the state keeps what the user asked for.
func TestFailedLoadSaysWhy(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if _, ok := ts.w.Find("No data for this symbol and timeframe."); ok {
		t.Fatal("a message over a chart with bars")
	}
	ts.data.mu.Lock()
	ts.data.err = errors.New("dial tcp: no route to host")
	ts.data.mu.Unlock()
	ts.setSymbol("US:NOPE")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	title, ok := ts.w.Find("Couldn't load US:NOPE on 1D.")
	detail, ok2 := ts.w.Find("dial tcp: no route to host")
	if !ok || !ok2 {
		t.Fatalf("no message: %v", ts.w.Texts())
	}
	// In the middle of the chart, the title above the error.
	r := ts.regions.chart
	mid := (r.Min.X + r.Max.X) / 2
	if c := (title.Min.X + title.Max.X) / 2; math.Abs(float64(c-mid)) > 1 || title.Max.Y > detail.Min.Y {
		t.Errorf("the title is at %v and the error at %v in the chart %v", title, detail, r)
	}
	change := button(t, ts.w, "Change symbol")
	if top, bottom := title.Min.Y-r.Min.Y, r.Max.Y-change.Max.Y; math.Abs(float64(top-bottom)) > 1 {
		t.Errorf("the message is %d from the chart's top and its button %d from the chart's bottom", top, bottom)
	}
	if d := ts.chart.Data(); d.Symbol != "US:NOPE" || len(d.Bars) != 0 || ts.chart.Status() != chart.NoBars {
		t.Errorf("the chart has %q with %d bars, status %v", d.Symbol, len(d.Bars), ts.chart.Status())
	}
	if sym := paneSymbol(ts); sym != "US:NOPE" {
		t.Errorf("the state's symbol is %q", sym)
	}

	// A later change loads again, and a load without bars says so.
	ts.data.mu.Lock()
	ts.data.err, ts.data.bars = nil, nil
	ts.data.mu.Unlock()
	ts.setSymbol("US:EMPTY")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if calls := ts.data.calls(); calls[len(calls)-1] != (candleCall{"US:EMPTY", "1D", 3000}) {
		t.Errorf("asked for %v", calls)
	}
	if _, ok := ts.w.Find("No data for this symbol and timeframe."); !ok {
		t.Errorf("no message without bars: %v", ts.w.Texts())
	}
	if _, ok := ts.w.Find("Couldn't load US:NOPE on 1D."); ok {
		t.Error("the old error stays")
	}

	// Bars again: no message.
	ts.data.mu.Lock()
	ts.data.bars = openBars
	ts.data.mu.Unlock()
	ts.setTf("4h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if texts := ts.chartTexts(); len(texts) != 0 {
		t.Errorf("a message over a chart with bars: %v", texts)
	}
}

// Under the message of a load that failed or brought no bars is a button that opens symbol search, as under
// tradingview.com's message for a symbol that doesn't exist: 20 dp under the text, 34 dp high, in the
// middle. A chart type that has nothing to draw of bars that are there has no such button.
func TestTheMessageOffersAnotherSymbol(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		if _, ok := ts.w.FindButton("Change symbol"); ok {
			t.Fatal("the button shows over a chart with bars")
		}
		ts.data.mu.Lock()
		ts.data.err = errors.New("no route to host")
		ts.data.mu.Unlock()
		ts.setSymbol("US:NOPE")
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		detail, _ := ts.w.Find("no route to host")
		b := button(t, ts.w, "Change symbol")
		r := ts.regions.chart
		if b.Min.Y != detail.Max.Y+20*scale || b.Dy() != 34*scale || math.Abs(float64(b.Min.X+b.Max.X-r.Min.X-r.Max.X)) > 2 {
			t.Errorf("at %d× the button is at %v, the text at %v, the chart at %v", scale, b, detail, r)
		}
		ts.w.Click(centre(b))
		if !ts.searchOpen() {
			t.Errorf("at %d× a click on the button didn't open symbol search", scale)
		}
		ts.w.Press(key.NameEscape, 0)

		// No bars: the button is under the one line.
		ts.data.mu.Lock()
		ts.data.err, ts.data.bars = nil, nil
		ts.data.mu.Unlock()
		ts.setSymbol("US:EMPTY")
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		line, _ := ts.w.Find("No data for this symbol and timeframe.")
		if b := button(t, ts.w, "Change symbol"); b.Min.Y != line.Max.Y+20*scale {
			t.Errorf("at %d× the button is at %v, the line at %v", scale, b, line)
		}

		// While the next load runs there is neither message nor button.
		blocked := make(chan error, 1)
		ts.data.mu.Lock()
		ts.data.blocked = blocked
		ts.data.mu.Unlock()
		ts.setSymbol("US:SLOW")
		ts.w.Frame()
		if _, ok := ts.w.FindButton("Change symbol"); ok {
			t.Errorf("at %d× the button shows while loading", scale)
		}
	}
}

// While a load is in flight the chart shows what it has, with the loading dots, and no message.
func TestLoadingShowsTheDots(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if ts.chart.Loading {
		t.Fatal("loading after the load")
	}
	blocked := make(chan error, 1)
	ts.data.mu.Lock()
	ts.data.blocked = blocked
	ts.data.mu.Unlock()
	ts.setSymbol("US:SLOW")
	ts.w.Frame()
	if !ts.chart.Loading || ts.chart.Data().Symbol != "BINANCE:BTCUSDT" || len(ts.chartTexts()) != 0 {
		t.Errorf("while loading: dots %v, chart %s, texts %v", ts.chart.Loading, ts.chart.Data().Symbol, ts.chartTexts())
	}
	if _, due := ts.w.Wakeup(); !due {
		t.Error("no frame is asked for while the dots pulse")
	}
	// Candles reads blocked when it records the call, on the load's goroutine.
	waitForCall(t, ts, candleCall{"US:SLOW", "1D", 3000})
	ts.data.mu.Lock()
	ts.data.blocked, ts.data.bars = nil, nil
	ts.data.mu.Unlock()
	ts.setSymbol("US:EMPTY") // cancels the slow one
	<-blocked
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if ts.chart.Loading || ts.chart.Data().Symbol != "US:EMPTY" {
		t.Errorf("after the load: dots %v, chart %s", ts.chart.Loading, ts.chart.Data().Symbol)
	}
	if _, ok := ts.w.Find("No data for this symbol and timeframe."); !ok {
		t.Fatalf("no message without bars: %v", ts.w.Texts())
	}

	// From a chart without bars, the next symbol's title shows while it loads, and no message.
	ts.data.mu.Lock()
	ts.data.blocked = blocked
	ts.data.mu.Unlock()
	ts.setSymbol("US:SLOW")
	ts.w.Frame()
	if !ts.chart.Loading || ts.chart.Data().Symbol != "US:SLOW" || len(ts.chartTexts()) != 0 {
		t.Errorf("loading from empty: dots %v, chart %s, texts %v", ts.chart.Loading, ts.chart.Data().Symbol, ts.chartTexts())
	}
}

func TestCleanBars(t *testing.T) {
	bars := []series.Candle{
		{Time: 1, Open: 1, High: 2, Low: 0, Close: 1},
		{Time: 2, Open: 1, High: 2, Low: 0, Close: math.NaN()},
		{Time: 3, Open: 1, High: 2, Low: 0, Close: 1.5},
		{Time: 4, Open: 1, High: math.Inf(1), Low: 0, Close: 1},
		{Time: 5, Open: 1, High: 2, Low: 0, Close: 1, Volume: math.NaN()},
	}
	kept, dropped := cleanBars(slices.Clone(bars))
	if dropped != 2 {
		t.Errorf("dropped %d", dropped)
	}
	var times []int64
	for _, b := range kept {
		times = append(times, b.Time)
	}
	// A volume that isn't a number leaves the prices: the chart draws no column for it.
	if !slices.Equal(times, []int64{1, 3, 5}) {
		t.Errorf("kept %v", times)
	}
	if kept, dropped := cleanBars(nil); len(kept) != 0 || dropped != 0 {
		t.Errorf("of none: %v, %d", kept, dropped)
	}
}

// When Data resolves the asked symbol to another id, the state gets that id, and the chart isn't loaded
// again for it.
func TestResolvedSymbolIsWritten(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.data.mu.Lock()
	ts.data.symbolAs = "BINANCE:ETHUSDT"
	ts.data.mu.Unlock()
	ts.setSymbol("ethusdt")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	for range 3 {
		ts.w.Frame()
	}
	if sym := paneSymbol(ts); sym != "BINANCE:ETHUSDT" {
		t.Errorf("the state's symbol is %q", sym)
	}
	if d := ts.chart.Data(); d.Symbol != "BINANCE:ETHUSDT" || len(d.Bars) == 0 {
		t.Errorf("the chart has %q", d.Symbol)
	}
	if calls := ts.data.calls(); len(calls) != 2 || calls[1].Symbol != "ethusdt" {
		t.Errorf("asked for %v", calls)
	}
}

// A symbol that another window put in the state is resolved there too, and only that window writes the resolved id:
// this one writing it would send the whole pane as it knows it, over a change the other window made meanwhile. Its
// own next change takes the resolved id along, and nothing loads the chart again for it.
func TestAWindowWritesOnlyTheSymbolsItChose(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.data.mu.Lock()
	ts.data.symbolAs = "BINANCE:ETHUSDT"
	ts.data.mu.Unlock()
	var mine []string
	ts.store.Subscribe(func(c state.Change) {
		if c.Origin == Origin {
			mine = append(mine, strings.Join(c.Keys, " "))
		}
	})
	patch(t, ts, "panes", `[{"symbol":"ethusdt","tf":"1h"}]`)
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if len(mine) != 0 || paneSymbol(ts) != "ethusdt" {
		t.Errorf("for another window's symbol this one wrote %q, and the state has %q", mine, paneSymbol(ts))
	}
	if d := ts.chart.Data(); d.Symbol != "BINANCE:ETHUSDT" || ts.shown.Symbol != "BINANCE:ETHUSDT" {
		t.Errorf("the chart has %q and the window shows %q", d.Symbol, ts.shown.Symbol)
	}
	// The other window's next change, with the raw symbol still, loads nothing.
	patch(t, ts, "panes", `[{"symbol":"ethusdt","tf":"1h","type":"line"}]`)
	ts.w.Frame()
	ts.w.Frame()
	if calls := ts.data.calls(); len(calls) != 2 {
		t.Errorf("asked for %v", calls)
	}
	ts.setTf("4h")
	waitForLoad(t, ts.Shell, ts.w, ts.data) // the load asks the data on a goroutine of its own
	if sym := paneSymbol(ts); sym != "BINANCE:ETHUSDT" {
		t.Errorf("this window's own change left the symbol %q", sym)
	}
	if calls := ts.data.calls(); len(calls) != 3 || calls[2] != (candleCall{"BINANCE:ETHUSDT", "4h", 3000}) {
		t.Errorf("asked for %v", calls)
	}
}

// A page whose server was away loads the chart again once its server is back, when the load failed meanwhile, and
// asks how the data sources are; a chart that loaded is left alone.
func TestReconnectedLoadsAFailedChartAgain(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.Reconnected()
	ts.w.Frame()
	if calls := ts.data.calls(); len(calls) != 1 {
		t.Fatalf("a chart with bars was loaded again: %v", calls)
	}
	ts.data.mu.Lock()
	ts.data.err = errors.New("Failed to fetch")
	ts.data.mu.Unlock()
	ts.setTf("3h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if title, _, _ := ts.message(); title == "" {
		t.Fatal("no message for the failed load")
	}
	ts.data.mu.Lock()
	ts.data.err = nil
	ts.data.mu.Unlock()
	ts.Reconnected()
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if calls := ts.data.calls(); len(calls) != 3 || calls[2].Tf != "3h" {
		t.Errorf("asked for %v", calls)
	}
	if title, _, _ := ts.message(); title != "" || len(ts.chart.Data().Bars) == 0 {
		t.Errorf("after the server came back the chart says %q", title)
	}
}

// Times are shifted to the local zone for intraday charts unless the state says UTC. A change of the
// number of bars loads the chart again (Ruling 1b-R's review, item 3); a change of UTC moves the times of
// the bars on screen and loads nothing, as a pick in tradingview.com's time zone menu does.
func TestUTCAndBarsReload(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"1h"}],"settings":{"utc":false}}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	cet := time.FixedZone("CET", 3600)
	ts.cfg.Now = func() time.Time { return testStart.In(cet) } // read by the next load
	for _, tc := range []struct {
		key, js string
		call    candleCall // the zero value: no load
		shift   int64
	}{
		{"settings", `{"utc":true}`, candleCall{}, 0},
		{"settings", `{"utc":false}`, candleCall{}, 3600},
		{"settings", `{"bars":500,"utc":false}`, candleCall{"US:AAPL", "1h", 500}, 3600},   // no utc is UTC
		{"panes", `[{"symbol":"US:AAPL","tf":"1D"}]`, candleCall{"US:AAPL", "1D", 500}, 0}, // D and up aren't shifted
		{"settings", `{"bars":500,"utc":true}`, candleCall{}, 0},
	} {
		n := len(ts.data.calls())
		patch(t, ts, tc.key, tc.js)
		ts.w.Frame()
		if tc.call == (candleCall{}) {
			if calls := ts.data.calls(); len(calls) != n || ts.loads.Pending() != "" {
				t.Errorf("%s: asked for %v, want no load", tc.js, calls[n:])
			}
		} else {
			waitForLoad(t, ts.Shell, ts.w, ts.data)
			calls := ts.data.calls()
			if len(calls) != n+1 || calls[n] != tc.call {
				t.Errorf("%s: asked for %v", tc.js, calls[n:])
			}
		}
		if d := ts.chart.Data(); d.Shift != tc.shift {
			t.Errorf("%s: shift %d, want %d", tc.js, d.Shift, tc.shift)
		}
	}
}

// After a load that failed or brought no bars, choosing the same symbol or timeframe loads it again; after
// one that worked, it does nothing, as on TradingView (Ruling 1b-R).
func TestTheSameChoiceRetriesAFailedLoad(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	n := len(ts.data.calls())
	ts.setSymbol("BINANCE:BTCUSDT")
	ts.setTf("1D")
	ts.w.Frame()
	if len(ts.data.calls()) != n || ts.loads.Pending() != "" {
		t.Fatalf("the chart on screen was loaded again: %v", ts.data.calls()[n:])
	}

	ts.data.mu.Lock()
	ts.data.err = errors.New("offline")
	ts.data.mu.Unlock()
	ts.setSymbol("US:NOPE")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.data.mu.Lock()
	ts.data.err = nil
	ts.data.mu.Unlock()
	ts.setSymbol("US:NOPE")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if calls := ts.data.calls(); len(calls) != n+2 || calls[n+1] != (candleCall{"US:NOPE", "1D", 3000}) {
		t.Fatalf("the retry asked for %v", calls[n:])
	}
	if _, ok := ts.w.Find("Couldn't load US:NOPE on 1D."); ok || len(ts.chart.Data().Bars) == 0 {
		t.Error("the retry didn't show the bars")
	}

	// No bars, then the same timeframe again.
	ts.data.mu.Lock()
	ts.data.bars = nil
	ts.data.mu.Unlock()
	ts.setTf("4h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.data.mu.Lock()
	ts.data.bars = openBars
	ts.data.mu.Unlock()
	ts.setTf("4h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if calls := ts.data.calls(); len(calls) != n+4 || calls[n+3] != (candleCall{"US:NOPE", "4h", 3000}) {
		t.Fatalf("the retry asked for %v", calls[n:])
	}
	if ts.chart.Status() != chart.Ready {
		t.Errorf("after the retry the chart is %v", ts.chart.Status())
	}
	// That worked: the same timeframe again does nothing.
	ts.setTf("4h")
	ts.w.Frame()
	if len(ts.data.calls()) != n+4 {
		t.Errorf("a third 4h load: %v", ts.data.calls()[n:])
	}
}

// Bars came but none has a price: that is the data's fault, and the chart area says so as an error.
func TestBarsWithoutPricesAreAnError(t *testing.T) {
	logged := quiet(t)
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	nan := math.NaN()
	ts.data.mu.Lock()
	ts.data.bars = []series.Candle{{Time: 1, Open: nan, High: nan, Low: nan, Close: nan}, {Time: 2, Close: nan}, {Time: 3, Open: math.Inf(1)}}
	ts.data.mu.Unlock()
	ts.setSymbol("US:BROKEN")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if _, ok := ts.w.Find("Couldn't load US:BROKEN on 1D."); !ok {
		t.Errorf("no error: %v", ts.w.Texts())
	}
	if _, ok := ts.w.Find("3 bars had no price"); !ok {
		t.Errorf("no reason: %v", ts.w.Texts())
	}
	if _, ok := ts.w.Find("No data for this symbol and timeframe."); ok {
		t.Error("it says there is no data")
	}
	_ = logged
}

// The resolved id is written only to a pane that still has the id that was asked for: a browser tab that
// changed it meanwhile keeps its change.
func TestResolvedSymbolLeavesANewerChoice(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT"}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.data.mu.Lock()
	ts.data.symbolAs = "BINANCE:ETHUSDT"
	ts.data.mu.Unlock()
	ts.setSymbol("ethusdt")
	deadline := time.Now().Add(5 * time.Second)
	for ts.loads.Pending() != "" { // done, its result not yet taken
		if time.Now().After(deadline) {
			t.Fatal("the load didn't end")
		}
		time.Sleep(time.Millisecond)
	}
	patch(t, ts, "panes", `[{"symbol":"US:AAPL"}]`)
	ts.applyLoad() // as a frame does before it syncs the browser's change, when the change came after the sync
	if sym := paneSymbol(ts); sym != "US:AAPL" {
		t.Errorf("the state's symbol is %q", sym)
	}
}

// From a chart without bars, no frame shows a message for the next load: not even one whose result
// arrives while the frame is being laid out. The fake answers at once, which makes that likely to happen
// in some of the rounds if the message went by the loader's state at the time it is drawn.
func TestNoMessageWhileLoadingFromEmpty(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	for i := range 100 {
		ts.data.mu.Lock()
		ts.data.err = errors.New("offline")
		ts.data.mu.Unlock()
		ts.setSymbol(fmt.Sprintf("X:FAIL%d", i))
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.data.mu.Lock()
		ts.data.err = nil
		ts.data.mu.Unlock()
		ts.setSymbol(fmt.Sprintf("X:OK%d", i))
		for range 50 {
			ts.w.Frame()
			if texts := ts.chartTexts(); len(texts) != 0 {
				t.Fatalf("round %d: %v while loading", i, texts)
			}
			if len(ts.chart.Data().Bars) > 0 {
				break
			}
		}
	}
}

// Under a modal popup the chart is laid out without events and can't ask for frames: the shell asks for
// the dots' next one.
func TestTheDotsPulseUnderAModal(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	dialog := &kit.Popup{Place: kit.Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(200), gtx.Dp(100))}
	}}
	ts.host.Open(dialog)
	ts.w.Frame()
	ts.data.mu.Lock()
	ts.data.blocked = make(chan error, 1)
	ts.data.mu.Unlock()
	ts.setSymbol("US:SLOW")
	ts.w.Frame()
	ts.w.Frame()
	if at, due := ts.w.Wakeup(); !ts.host.Modal() || !due || !at.Equal(ts.w.Now().Add(chart.LoadingFrame)) {
		t.Errorf("modal %v; the next frame is due %v at %v", ts.host.Modal(), due, at)
	}
}

// In a chart area too low for the whole card the message keeps its title: the button goes first, then the line
// under the title (P until measurements [P], a chart in a 4 × 4 grid). Whatever is drawn is inside the chart.
func TestTheMessageFitsASmallChart(t *testing.T) {
	for _, h := range []int{800, 190, 160, 130} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, h), 1)
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.data.mu.Lock()
		ts.data.err = errors.New("no route to host")
		ts.data.mu.Unlock()
		ts.setSymbol("US:NOPE")
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		r := ts.regions.chart
		title, ok := ts.w.Find("Couldn't load US:NOPE on 1D.")
		if !ok {
			t.Fatalf("height %d: no title in a chart %v high", h, r.Dy())
		}
		detail, hasDetail := ts.w.Find("no route to host")
		b, hasButton := ts.w.FindButton("Change symbol")
		full := 24 + 12 + 24 + 20 + 34 // the title, the gap, the line, the gap and the button, in dp at 1×
		if r.Dy() >= full+2*12 && (!hasDetail || !hasButton) {
			t.Errorf("height %d: the card is cut in a chart %d high", h, r.Dy())
		}
		if r.Dy() < full && hasButton {
			t.Errorf("height %d: the button is drawn in a chart %d high", h, r.Dy())
		}
		for _, x := range []struct {
			on bool
			r  image.Rectangle
		}{{true, title}, {hasDetail, detail}, {hasButton, b}} {
			if x.on && !x.r.In(r) {
				t.Errorf("height %d: %v is outside the chart %v", h, x.r, r)
			}
		}
	}
}
