package shell

import (
	"testing"
)

// A hidden tab stops its compares' feeds with its charts', and shown again each starts a feed and loads its
// bars again, under what the chart shows.
func TestAHiddenTabStopsItsComparesFeeds(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	old := ts.feedOf("X:B")
	if old == nil || old.stopped() {
		t.Fatal("no live feed for the compare")
	}
	loads := 0
	for _, c := range ts.data.calls() {
		if c.Symbol == "X:B" {
			loads++
		}
	}
	ts.SetHidden(true)
	if !old.stopped() {
		t.Error("the compare's feed runs on under a hidden tab")
	}
	ts.SetHidden(false)
	ts.w.Frame()
	waitCompares(t, ts)
	f := ts.feedOf("X:B")
	if f == old || f == nil || f.stopped() {
		t.Errorf("shown again the compare has feed %+v", f)
	}
	after := 0
	for _, c := range ts.data.calls() {
		if c.Symbol == "X:B" {
			after++
		}
	}
	if after != loads+1 {
		t.Errorf("the compare loaded %d times, want %d: its bars are as old as the tab was hidden long", after, loads+1)
	}
	if c := compareOf(t, ts, "X:B"); len(c.Bars) == 0 || c.Err != "" {
		t.Errorf("the compare has %d bars, error %q", len(c.Bars), c.Err)
	}
}

// A shell that closes stops its compares' loads and feeds.
func TestAClosedTabStopsItsCompares(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	f := ts.feedOf("X:B")
	ts.Close()
	if !f.stopped() {
		t.Error("the compare's feed runs on after the tab closed")
	}
}
