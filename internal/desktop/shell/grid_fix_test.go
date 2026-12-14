package shell

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// symbolGates holds each symbol's load until its gate is closed.
type symbolGates struct {
	mu    sync.Mutex
	gates map[string]chan struct{}
}

func (g *symbolGates) of(sym string) chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.gates == nil {
		g.gates = map[string]chan struct{}{}
	}
	if g.gates[sym] == nil {
		g.gates[sym] = make(chan struct{})
	}
	return g.gates[sym]
}

func (g *symbolGates) answer(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
	select {
	case <-g.of(symbol):
		return openBars, false, nil
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
}

// A chart whose old load still runs when it asks for a new one that has to wait its turn: the old result
// never lands on the chart.
func TestAStaleLoadWhileQueuedIsDropped(t *testing.T) {
	g := &symbolGates{}
	ts := openTestShellWith(t, sixteen(), &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.answer = g.answer })
	waitFor(t, ts, "four in flight", func() bool { return ts.queue.inFlight() == maxLoads })
	sb := ts.slots[1]
	if sb.loads.Pending() == "" {
		t.Fatal("the second chart isn't loading")
	}
	ts.within(sb, func() { ts.setSymbol("X:NEWB") })
	ts.within(ts.cur(), func() { ts.setSymbol("X:NEWJ") })
	ts.w.Frame()
	close(g.of("X:SB")) // the second chart's old load ends
	for range 20 {
		ts.w.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if d := sb.chart.Data(); d.Symbol == "X:SB" && len(d.Bars) > 0 {
		t.Errorf("the second chart shows X:SB's bars; it asked for %v", sb.asked)
	}
}

// twoCharts is two charts of BTCUSDT on 1h side by side, each with an RSI of the same uid, as a grid's new pane
// copies the first's indicators.
const twoCharts = `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r","id":"rsi","params":{}}]},` +
	`{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r","id":"rsi","params":{}}]}]}`

// The indicator settings opened on the first chart go on writing to it after the second has become active.
func TestTheSettingsDialogKeepsItsChart(t *testing.T) {
	ts := gridShell(t, twoCharts)
	ts.within(ts.slots[0], func() { settingsOf(t, ts, "r") })
	ts.activate(ts.slots[1])
	ts.w.Frame()
	pressButton(t, ts, "Same as chart (1h)")
	pressText(t, ts, "1D")
	pressButton(t, ts, "Ok")
	o := ts.openLayoutNow()
	if tf := o.Panes[0].Indicators[0].TF; tf == nil || *tf != "1D" {
		t.Errorf("the first chart's RSI has tf %v", tf)
	}
	if tf := o.Panes[1].Indicators[0].TF; tf != nil {
		t.Errorf("the second chart's RSI got tf %v", *tf)
	}
}

// A dialog whose chart leaves the grid closes, and writes nothing to the chart that is left.
func TestADialogOfAGoneChartCloses(t *testing.T) {
	ts := gridShell(t, twoCharts)
	ts.within(ts.slots[1], func() { settingsOf(t, ts, "r") })
	ts.activate(ts.slots[0])
	n := ts.changes(t)
	ts.setGrid("s")
	ts.w.Frame()
	if ts.settings.open || ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatal("the gone chart's settings are open")
	}
	if *n != 1 {
		t.Errorf("%d updates after the grid's change", *n)
	}
}

// Another window that makes another chart active closes the drawing settings of the one that was, and takes
// its preview away.
func TestAnotherWindowsActivationClosesTheDrawingSettings(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:ETHUSDT","tf":"1h"}],`+
		`"drawings":{"BINANCE:BTCUSDT":[`+trendJSON("A", 440, 104, 480, 116)+`]}}`)
	ts.openDrawSettings("A")
	ts.w.Frame()
	if !ts.dset.open {
		t.Fatal("the drawing settings didn't open")
	}
	patch(t, ts, "active", "1")
	ts.w.Frame()
	if ts.active != 1 || ts.dset.open || ts.slots[0].chart.Overriding() {
		t.Errorf("active %d, the dialog open %v, the first chart overriding %v", ts.active, ts.dset.open, ts.slots[0].chart.Overriding())
	}
}

// A range tab's bars and Go to's time that wait for a chart's load don't go to the next active chart.
func TestActivationDropsWhatWaitsForTheOldChart(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.ranges.pending = &rangeTab{}
	ts.goTo.wait = goToWait{bars: 5}
	ts.activate(ts.slots[1])
	if ts.ranges.pending != nil || ts.goTo.wait != (goToWait{}) {
		t.Errorf("after the activation: pending %v, Go to waits %+v", ts.ranges.pending, ts.goTo.wait)
	}
}
