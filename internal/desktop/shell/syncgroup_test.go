package shell

import (
	"slices"
	"testing"
	"tradecraft/internal/desktop/chart"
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
	o := ts.openLayoutNow()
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
	if o := ts.openLayoutNow(); o.Panes[0].SyncGroup != nil || o.Panes[2].SyncGroup == nil {
		t.Errorf("tags %v %v", o.Panes[0].SyncGroup, o.Panes[2].SyncGroup)
	}
}

// syncButton moves the pointer along slot i's first legend row until it is on the sync button, and returns
// where that is in the window.
func (ts *testShell) syncButton(t *testing.T, i int) (float32, float32) {
	t.Helper()
	r := ts.slots[i].rect
	y := float32(r.Min.Y + 14)
	for x := float32(r.Min.X + 4); x < float32(r.Max.X-60); x += 3 {
		ts.w.Move(x, y)
		ts.w.Frame()
		if act, _, ok := ts.slots[i].chart.LegendHover(); ok && act == chart.ActSync {
			return x, y
		}
	}
	t.Fatalf("no sync button in chart %d's status line", i)
	return 0, 0
}

// The status line's icon opens the list of tags, and a pick sets the chart's tag in one update; the icon then
// shows the tag's disc.
func TestTheStatusLineSetsATag(t *testing.T) {
	ts := gridShell(t, fourCharts)
	x, y := ts.syncButton(t, 1)
	ts.w.Click(x, y)
	ts.w.Frame()
	n := ts.changes(t)
	if _, ok := ts.w.Find("Blue"); !ok {
		t.Fatal("the list of tags isn't open")
	}
	press(t, ts.w, "Blue")
	ts.w.Frame()
	if o := ts.openLayoutNow(); o.Panes[1].SyncGroup == nil || *o.Panes[1].SyncGroup != "🔵" || *n != 1 {
		t.Errorf("tag %v after %d updates", o.Panes[1].SyncGroup, *n)
	}
	if !ts.slots[1].chart.SyncTag || ts.slots[0].chart.SyncTag {
		t.Errorf("the discs are on %v %v", ts.slots[0].chart.SyncTag, ts.slots[1].chart.SyncTag)
	}
}

func TestOneChartHasNoSyncButton(t *testing.T) {
	ts := gridShell(t, "")
	if ts.chart.SyncIcon {
		t.Error("a window of one chart shows the sync icon")
	}
}
