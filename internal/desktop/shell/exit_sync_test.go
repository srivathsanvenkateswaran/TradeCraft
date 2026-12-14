package shell

import (
	"slices"
	"testing"
)

// The exit check of stage 3's sync (PR 6): in a four-chart grid each of the five switches is turned on and
// off and does what it says; a tagged pair keeps in step; and a shell opened on the same store has the
// switches and the tags as they were left.
func TestExitSync(t *testing.T) {
	ts := gridShell(t, fourCharts)
	flags := func() [5]bool {
		f := ts.openLayoutNow().Sync
		return [5]bool{f.Symbol, f.Interval, f.Crosshair, f.Time, f.DateRange}
	}
	if got := flags(); got != [5]bool{false, false, true, false, false} {
		t.Fatalf("a new layout's switches are %v", got)
	}

	// Symbol and interval.
	ts.setSyncFlag("symbol", true)
	ts.setSymbol("BINANCE:SOLUSDT")
	if got := ts.layoutSymbols(); !slices.Equal(got, slices.Repeat([]string{"BINANCE:SOLUSDT"}, 4)) {
		t.Errorf("symbol sync on: %v", got)
	}
	ts.setSyncFlag("symbol", false)
	ts.setSymbol("US:AAPL")
	if got := ts.layoutSymbols(); got[0] != "US:AAPL" || got[1] != "BINANCE:SOLUSDT" {
		t.Errorf("symbol sync off: %v", got)
	}
	ts.setSyncFlag("interval", true)
	ts.setTf("1W")
	if got := ts.layoutIntervals(); !slices.Equal(got, slices.Repeat([]string{"1W"}, 4)) {
		t.Errorf("interval sync on: %v", got)
	}
	ts.setSyncFlag("interval", false)
	ts.setTf("1D")
	if got := ts.layoutIntervals(); got[0] != "1D" || got[1] != "1W" {
		t.Errorf("interval sync off: %v", got)
	}
	waitForAll(t, ts)

	// Crosshair: on by default, off when switched off, on again.
	ts.movePointer(1, 0.5, 0.5)
	if on, _ := ts.syncedAt(); !anyOf(on) {
		t.Error("crosshair sync on shows nothing")
	}
	ts.setSyncFlag("crosshair", false)
	ts.movePointer(1, 0.4, 0.5)
	if on, _ := ts.syncedAt(); anyOf(on) {
		t.Errorf("crosshair sync off shows %v", on)
	}
	ts.setSyncFlag("crosshair", true)

	// Time.
	ts.setSyncFlag("time", true)
	ts.scatter(1)
	ts.clickAt(1, 0.5)
	at, _, ok := ts.slots[1].chart.CrosshairAt()
	if !ok {
		t.Fatal("the click left no crosshair")
	}
	if got, want := rightBar(ts.slots[3].chart), float64(barOf(ts.slots[1].chart, at)); got < want-1 || got > want+1 {
		t.Errorf("time sync on: chart 3 has bar %.1f at its edge, want %.0f", got, want)
	}

	// Date range.
	ts.setSyncFlag("dateRange", true)
	press(t, ts.w, "1M")
	waitForAll(t, ts)
	if got := ts.layoutIntervals(); !slices.Equal(got, slices.Repeat([]string{"30m"}, 4)) {
		t.Errorf("date range sync on: %v", got)
	}

	// A tagged pair, with the layout's switches off again.
	for _, f := range []string{"symbol", "interval", "time", "dateRange"} {
		ts.setSyncFlag(f, false)
	}
	ts.setSyncGroup(ts.slots[2], "🔵")
	ts.setSyncGroup(ts.slots[3], "🔵")
	ts.activate(ts.slots[2])
	ts.setSymbol("FX:EURUSD")
	if got := ts.layoutSymbols(); got[2] != "FX:EURUSD" || got[3] != "FX:EURUSD" || got[1] == "FX:EURUSD" {
		t.Errorf("a tagged pair: %v", got)
	}
	ts.setSyncFlag("crosshair", false)
	ts.setSyncFlag("time", true)
	waitForAll(t, ts)

	// A shell on the same store has the switches and the tags as they were left.
	want := flags()
	again := gridShell(t, string(ts.store.Raw()))
	f := again.openLayoutNow().Sync
	if got := [5]bool{f.Symbol, f.Interval, f.Crosshair, f.Time, f.DateRange}; got != want || want != [5]bool{false, false, false, true, false} {
		t.Errorf("reloaded switches %v, were %v", got, want)
	}
	o := again.openLayoutNow()
	for i, tag := range []bool{false, false, true, true} {
		if got := o.Panes[i].SyncGroup != nil && *o.Panes[i].SyncGroup == "🔵"; got != tag {
			t.Errorf("reloaded: chart %d tagged %v, want %v", i, got, tag)
		}
	}
	if !again.slots[3].chart.SyncTag {
		t.Error("the reloaded chart doesn't show its tag")
	}
}
