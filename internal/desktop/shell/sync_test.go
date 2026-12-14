package shell

import (
	"slices"
	"testing"
)

// layoutSymbols and layoutIntervals are what the open layout's panes have.
func (ts *testShell) layoutSymbols() []string {
	var out []string
	for _, p := range ts.openLayoutNow().Panes {
		out = append(out, *p.Symbol)
	}
	return out
}

func (ts *testShell) layoutIntervals() []string {
	var out []string
	for _, p := range ts.openLayoutNow().Panes {
		out = append(out, *p.TF)
	}
	return out
}

func TestSymbolSyncWritesEveryPane(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("symbol", true)
	ts.w.Frame()
	n := ts.changes(t)
	ts.setSymbol("BINANCE:SOLUSDT")
	if *n != 1 {
		t.Errorf("%d updates", *n)
	}
	for i, sym := range ts.layoutSymbols() {
		if sym != "BINANCE:SOLUSDT" {
			t.Errorf("pane %d has %s", i, sym)
		}
	}
	if got := ts.symbols(); !slices.Equal(got, slices.Repeat([]string{"BINANCE:SOLUSDT"}, 4)) {
		t.Errorf("the charts show %v", got)
	}
}

func TestSymbolSyncOffWritesOne(t *testing.T) {
	ts := gridShell(t, fourCharts)
	n := ts.changes(t)
	ts.setSymbol("BINANCE:SOLUSDT")
	want := []string{"BINANCE:SOLUSDT", "BINANCE:ETHUSDT", "US:AAPL", "FX:EURUSD"}
	if got := ts.layoutSymbols(); !slices.Equal(got, want) || *n != 1 {
		t.Errorf("%v after %d updates", got, *n)
	}
}

func TestIntervalSync(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("interval", true)
	ts.w.Frame()
	n := ts.changes(t)
	ts.setTf("1W")
	if got := ts.layoutIntervals(); !slices.Equal(got, slices.Repeat([]string{"1W"}, 4)) || *n != 1 {
		t.Errorf("%v after %d updates", got, *n)
	}
	if got := ts.layoutSymbols(); got[0] != "BINANCE:BTCUSDT" || got[3] != "FX:EURUSD" {
		t.Errorf("interval sync moved the symbols: %v", got)
	}
}

// Turning a switch on gives the others the active chart's value at once, in the update of the switch.
func TestTurningSymbolSyncOnAppliesIt(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.activate(ts.slots[2])
	n := ts.changes(t)
	ts.setSyncFlag("symbol", true)
	if got := ts.layoutSymbols(); !slices.Equal(got, slices.Repeat([]string{"US:AAPL"}, 4)) || *n != 1 {
		t.Errorf("%v after %d updates", got, *n)
	}
	if !ts.openLayoutNow().Sync.Symbol {
		t.Error("the switch isn't on")
	}
	ts.setSyncFlag("symbol", false)
	if got := ts.layoutSymbols(); got[1] != "US:AAPL" {
		t.Errorf("turning it off changed the symbols: %v", got)
	}
	ts.setSyncFlag("interval", true)
	if got := ts.layoutIntervals(); !slices.Equal(got, slices.Repeat([]string{"1D"}, 4)) {
		t.Errorf("intervals %v", got)
	}
}

// A symbol that another chart compares leaves that chart's compares, and their options, in the same update.
func TestSyncedSymbolLeavesTheCompares(t *testing.T) {
	js := `{"layout":"2h","panes":[{"symbol":"X:A","compare":["X:B","X:C"],"compareOpts":{"X:B":{"scale":"pane"},"X:C":{}}},` +
		`{"symbol":"X:A","compare":["X:B"],"compareOpts":{"X:B":{"scale":"pane"}}}],"settings":{"syncSymbol":true}}`
	ts := gridShell(t, js)
	n := ts.changes(t)
	ts.setSymbol("X:B")
	o := ts.openLayoutNow()
	for i, p := range o.Panes {
		if *p.Symbol != "X:B" || slices.Contains(p.Compare, "X:B") {
			t.Errorf("pane %d: symbol %s, compare %v", i, *p.Symbol, p.Compare)
		}
		if p.CompareOpts != nil {
			if _, ok := p.CompareOpts.Get("X:B"); ok {
				t.Errorf("pane %d keeps X:B's options", i)
			}
		}
	}
	if !slices.Equal(o.Panes[0].Compare, []string{"X:C"}) || *n != 1 {
		t.Errorf("compare %v, %d updates", o.Panes[0].Compare, *n)
	}
}

// A state with only settings.syncSymbol, as today's browser writes it, has symbol sync on.
func TestTheBrowsersSwitchIsTheLayouts(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"X:A"},{"symbol":"X:B"}],"settings":{"syncSymbol":true}}`)
	if !ts.grid.Sync.Symbol {
		t.Fatal("symbol sync is off")
	}
	ts.setSymbol("X:C")
	if got := ts.layoutSymbols(); !slices.Equal(got, []string{"X:C", "X:C"}) {
		t.Errorf("%v", got)
	}
}
