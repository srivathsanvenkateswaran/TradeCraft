package shell

import (
	"context"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// A live bar of a compare that comes during a replay is kept: nothing after the moment shows meanwhile, and the
// bar is there when the replay ends.
func TestACompareKeepsItsLiveBarsDuringAReplay(t *testing.T) {
	cmpBars := testBars(500, testStart.Add(-30*time.Minute))
	ts := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","compare":["X:B"]}]}`, func(f *fakeData) {
		f.answer = func(_ context.Context, sym, tf string, limit int) ([]series.Candle, bool, error) {
			if sym == "X:B" {
				return slices.Clone(cmpBars), false, nil
			}
			return slices.Clone(openBars), false, nil
		}
	})
	waitCompares(t, ts)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	next := cmpBars[len(cmpBars)-1]
	next.Time += 3600
	next.Close = 4242
	ts.feedOf("X:B").tick(next)
	ts.w.Frame()
	ch := ts.slots[0].chart
	if _, ok := ch.CompareValue("X:B", 301); ok {
		t.Error("a live bar showed during the replay")
	}
	ts.stopReplay()
	waitReplay(t, ts)
	waitCompares(t, ts)
	got := compareOf(t, ts, "X:B").Bars
	if got[len(got)-1].Time != next.Time || got[len(got)-1].Close != 4242 {
		t.Errorf("after the replay the last bar is at %d closing at %v, the live bar was at %d", got[len(got)-1].Time, got[len(got)-1].Close, next.Time)
	}
}

// Every failed compare is loaded again, also while the queue is held, as it is during a sync.
func TestEveryFailedCompareIsRetried(t *testing.T) {
	ts := compareShell(t, `{"panes":[{"symbol":"X:A","tf":"1h","compare":["X:B","X:C"]}]}`, nil, nil, "X:B", "X:C")
	ts.data.mu.Lock()
	ts.data.answer = bySymbol(nil)
	ts.data.mu.Unlock()
	ts.queue.hold()
	ts.retryCompares()
	ts.queue.release(ts.Shell)
	waitCompares(t, ts)
	for _, sym := range []string{"X:B", "X:C"} {
		if c := compareOf(t, ts, sym); c.Err != "" || len(c.Bars) == 0 {
			t.Errorf("%s wasn't retried: %q, %d bars", sym, c.Err, len(c.Bars))
		}
	}
}

// Esc on the compare's settings keeps the changes, as it does on an indicator's: Cancel is what drops them.
func TestEscOnTheCompareSettingsKeepsTheChanges(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: "X:B"})
	ts.w.Frame()
	pressCompareSettings(t, ts, "2")
	pressCompareSettings(t, ts, "3")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.cmpSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("Esc left the dialog open")
	}
	if o := optOf(t, ts.paneNow(0), "X:B"); o.Width == nil || *o.Width != 3 {
		t.Errorf("after Esc the options are %+v", o)
	}
}

// A live bar more than a step after the compare's last one says bars are missing: the compare loads again.
func TestALiveGapReloadsTheCompare(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	before := 0
	for _, c := range ts.data.calls() {
		if c.Symbol == "X:B" {
			before++
		}
	}
	last := compareOf(t, ts, "X:B").Bars
	b := last[len(last)-1]
	b.Time += 5 * 3600 // four bars are missing
	ts.feedOf("X:B").tick(b)
	ts.w.Frame()
	waitCompares(t, ts)
	after := 0
	for _, c := range ts.data.calls() {
		if c.Symbol == "X:B" {
			after++
		}
	}
	if after != before+1 {
		t.Errorf("the compare was asked for %d times, want %d", after, before+1)
	}
}

// A live tick of one compare gives the chart that compare's bars again and leaves the others' alone.
func TestALiveTickRegivesOnlyItsCompare(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	cs := ts.chart.Compares()
	other := &cs[2].Bars[0]
	own := &cs[0].Bars[0]
	last := cs[0].Bars[len(cs[0].Bars)-1]
	ts.feedOf("X:B").tick(moved(last, 77))
	ts.w.Frame()
	cs = ts.chart.Compares()
	if &cs[2].Bars[0] != other {
		t.Error("another compare's bars were cloned for a tick of X:B")
	}
	if &cs[0].Bars[0] == own || cs[0].Bars[len(cs[0].Bars)-1].Close != 77 {
		t.Error("the compare that ticked wasn't given again")
	}
}

// A compare that the browser took out of compare leaves no options behind when the desktop next writes the pane.
func TestABrowsersRemovalDropsItsOptions(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	ts.store.Update("browser", func(st *state.State) {
		layouts.Edit(st, ts.layoutID, testStart, func(l *state.Layout) {
			l.Panes[0].Compare = slices.DeleteFunc(l.Panes[0].Compare, func(s string) bool { return s == "X:C" })
		})
	})
	ts.w.Frame()
	ts.removeCompare(ts.cur(), "X:D")
	p := ts.paneNow(0)
	if _, ok := p.CompareOpts.Get("X:C"); ok {
		t.Errorf("stale options of X:C: compare %v", p.Compare)
	}
}

// A positional list of heights from the browser is read by place with a compare's pane among the panes.
func TestAPositionalHeightListIgnoresTheComparePane(t *testing.T) {
	h := &paneHeights{list: []float64{3, 1}}
	if !h.ready([]string{"", "e1", "\x00compare:X:D"}, nil) {
		t.Error("the positional list waits for a pane the compare takes")
	}
}

// The heading over the empty field is in capitals, 11 sp, #8c8c8c (measurements 31.4).
func TestTheRecentHeadingIsInCapitals(t *testing.T) {
	ts := compareDialogShell(t)
	ts.openCompareTyped(t, "")
	if _, ok := ts.w.Find("RECENT SYMBOLS"); !ok {
		t.Error("the heading isn't in capitals")
	}
}
