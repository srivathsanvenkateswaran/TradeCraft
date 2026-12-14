package shell

import (
	"slices"
	"testing"
)

const taggedCharts = `{"layout":"4","panes":[{"symbol":"X:A","tf":"1h","syncGroup":"🍎"},{"symbol":"X:B","tf":"4h"},` +
	`{"symbol":"X:C","tf":"1D","syncGroup":"🍎"},{"symbol":"X:D","tf":"15m","syncGroup":"🍋"}]}`

func TestAGroupFollowsItsSymbol(t *testing.T) {
	ts := gridShell(t, taggedCharts)
	n := ts.changes(t)
	ts.setSymbol("X:Z")
	if got, want := ts.layoutSymbols(), []string{"X:Z", "X:B", "X:Z", "X:D"}; !slices.Equal(got, want) || *n != 1 {
		t.Errorf("%v after %d updates, want %v", got, *n, want)
	}
}

func TestAGroupFollowsItsInterval(t *testing.T) {
	ts := gridShell(t, taggedCharts)
	ts.setTf("1W")
	if got, want := ts.layoutIntervals(), []string{"1W", "4h", "1W", "15m"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// A chart alone in its tag, or without one, changes alone.
func TestALoneTagChangesAlone(t *testing.T) {
	ts := gridShell(t, taggedCharts)
	ts.activate(ts.slots[3])
	ts.setSymbol("X:Z")
	if got, want := ts.layoutSymbols(), []string{"X:A", "X:B", "X:C", "X:Z"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestTheLayoutsSwitchWinsOverGroups(t *testing.T) {
	ts := gridShell(t, taggedCharts)
	ts.setSyncFlag("symbol", true)
	ts.setSymbol("X:Z")
	if got := ts.layoutSymbols(); !slices.Equal(got, slices.Repeat([]string{"X:Z"}, 4)) {
		t.Errorf("%v", got)
	}
}

func TestATagIsSetFromTheStatusLine(t *testing.T) {
	ts := gridShell(t, fourCharts)
	n := ts.changes(t)
	ts.setSyncGroup(ts.slots[1], "🍎")
	if *n != 1 {
		t.Errorf("%d updates", *n)
	}
	o := ts.openLayout()
	if o.Panes[1].SyncGroup == nil || *o.Panes[1].SyncGroup != "🍎" || o.Panes[0].SyncGroup != nil {
		t.Errorf("tags %v %v", o.Panes[0].SyncGroup, o.Panes[1].SyncGroup)
	}
	if ts.grid.Panes[1].SyncGroup != "🍎" || ts.active != 0 {
		t.Errorf("the grid has %q, active %d", ts.grid.Panes[1].SyncGroup, ts.active)
	}
}

func TestClearingATag(t *testing.T) {
	ts := gridShell(t, taggedCharts)
	ts.setSyncGroup(ts.slots[0], "")
	if o := ts.openLayout(); o.Panes[0].SyncGroup != nil || o.Panes[2].SyncGroup == nil {
		t.Errorf("tags %v %v", o.Panes[0].SyncGroup, o.Panes[2].SyncGroup)
	}
}
