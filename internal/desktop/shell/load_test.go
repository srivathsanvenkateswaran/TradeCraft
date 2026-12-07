package shell

import (
	"errors"
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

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
	if d := ts.chart.Data(); d.Symbol != "US:AAPL" || d.Shift != 0 || len(d.Bars) != len(openBars) {
		t.Errorf("the chart has %s with shift %d and %d bars", d.Symbol, d.Shift, len(d.Bars))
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
	if top, bottom := title.Min.Y-r.Min.Y, r.Max.Y-detail.Max.Y; math.Abs(float64(top-bottom)) > 1 {
		t.Errorf("the message is %d from the chart's top and %d from its bottom", top, bottom)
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
	if texts := ts.w.Texts(); len(texts) != 0 {
		t.Errorf("a message over a chart with bars: %v", texts)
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
	if !ts.chart.Loading || ts.chart.Data().Symbol != "BINANCE:BTCUSDT" || len(ts.w.Texts()) != 0 {
		t.Errorf("while loading: dots %v, chart %s, texts %v", ts.chart.Loading, ts.chart.Data().Symbol, ts.w.Texts())
	}
	if _, due := ts.w.Wakeup(); !due {
		t.Error("no frame is asked for while the dots pulse")
	}
	// Candles reads blocked when it records the call, on the load's goroutine.
	for !slices.Contains(ts.data.calls(), candleCall{"US:SLOW", "1D", 3000}) {
		time.Sleep(time.Millisecond)
	}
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
	if !ts.chart.Loading || ts.chart.Data().Symbol != "US:SLOW" || len(ts.w.Texts()) != 0 {
		t.Errorf("loading from empty: dots %v, chart %s, texts %v", ts.chart.Loading, ts.chart.Data().Symbol, ts.w.Texts())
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
