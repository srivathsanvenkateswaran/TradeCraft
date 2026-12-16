package shell

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
)

// dataWinXShell is treeXShell with the page on its Data window tab.
func dataWinXShell(t *testing.T, stateJSON string) *testShell {
	t.Helper()
	ts, _ := treeXShell(t, stateJSON)
	ts.openObjectTree(1)
	ts.w.Frame()
	ts.w.Frame()
	return ts
}

// dataWinXRows is the data window's rows of the last frame: "# title" for a source's head, "name=value" for
// a value.
func (ts *testShell) dataWinXRows() (out []string) {
	for _, r := range ts.toolsOf().tree.dw.rows {
		if r.head {
			out = append(out, "# "+r.name)
		} else {
			out = append(out, r.name+"="+r.value)
		}
	}
	return out
}

func dataWinXNames(rows []string) (out []string) {
	for _, r := range rows {
		name, _, _ := strings.Cut(r, "=")
		out = append(out, name)
	}
	return out
}

// The rows are the bar's date and time, then under a head for each source its values: the symbol's prices,
// change and volume, the studies on the price, then each indicator pane's (32.3). A study of one plot has its
// short name for it, "EMA", as the export's column has: its plot's own name is the study's long one, which the
// panel cut to "Exponential Moving Avera…".
func TestTheDataWindowsRows(t *testing.T) {
	ts := dataWinXShell(t, treeXState())
	got := dataWinXNames(ts.dataWinXRows())
	want := []string{"Date", "Time", "# BTCUSDT · 1h · BINANCE", "Open", "High", "Low", "Close", "Change", "# Vol", "Volume", "# EMA 21 close", "EMA", "# RSI 14 close 14", "RSI", "RSI-based MA"}
	if !slices.Equal(got, want) {
		t.Fatalf("the rows are\n%q\nwant\n%q", got, want)
	}
	for _, r := range ts.toolsOf().tree.dw.rows {
		if !r.head && r.value == "" {
			t.Errorf("row %s has no value", r.name)
		}
	}
	// The texts are on screen in the panel, a name at the left and its value at the right.
	name, ok := ts.w.Find("Close")
	if !ok || !name.In(ts.regions.side) || name.Min.X != ts.regions.side.Min.X+16 {
		t.Errorf("Close is at %v (%v) in the panel %v", name, ok, ts.regions.side)
	}
	close := ""
	for _, r := range ts.toolsOf().tree.dw.rows {
		if r.name == "Close" {
			close = r.value
		}
	}
	found := false
	for _, x := range ts.w.Texts() {
		if x.Text == close && x.Bounds.In(ts.regions.side) && x.Bounds.Max.X == ts.regions.side.Max.X-16 {
			found = true
		}
	}
	if !found {
		t.Errorf("the close %q isn't drawn at the panel's right", close)
	}
}

// The values are the bar's under the crosshair: a pointer move on the chart changes them, and builds no
// chart body.
func TestItFollowsTheCrosshair(t *testing.T) {
	ts := dataWinXShell(t, treeXState())
	ts.w.Move(ts.inChart(0.3, 0.3))
	ts.w.Frame()
	ts.w.Frame()
	first := ts.dataWinXRows()
	at, ok := ts.chart.BarTime()
	if !ok || ts.toolsOf().tree.dw.at != at {
		t.Fatalf("the window shows the bar at %d, the crosshair is on %d (%v)", ts.toolsOf().tree.dw.at, at, ok)
	}
	builds := ts.chart.BodyBuilds()
	ts.w.Move(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	ts.w.Frame()
	second := ts.dataWinXRows()
	if slices.Equal(first, second) {
		t.Errorf("the rows didn't change with the crosshair: %q", second)
	}
	if now, _ := ts.chart.BarTime(); ts.toolsOf().tree.dw.at != now || now == at {
		t.Errorf("after the move the window shows %d, the crosshair is on %d, before %d", ts.toolsOf().tree.dw.at, now, at)
	}
	if got := ts.chart.BodyBuilds() - builds; got != 0 {
		t.Errorf("following the crosshair built the chart's body %d times", got)
	}
}

// With the crosshair off the chart the window has the last bar's values, as TradingView's (32.3).
func TestOffTheChartShowsTheLastBar(t *testing.T) {
	ts := dataWinXShell(t, treeXState())
	last := ts.chart.Data().Bars[len(ts.chart.Data().Bars)-1].Time
	if dw := &ts.toolsOf().tree.dw; dw.at != last || len(dw.rows) == 0 {
		t.Fatalf("with no pointer the window shows %d, the last bar is %d", dw.at, last)
	}
	ts.w.Move(ts.inChart(0.3, 0.3))
	ts.w.Frame()
	ts.w.Frame()
	if ts.toolsOf().tree.dw.at == last {
		t.Fatal("with the pointer on an older bar the window shows the last one")
	}
	// The pointer leaves for the panel.
	ts.w.Move(float32(ts.regions.side.Min.X+50), float32(ts.regions.side.Max.Y-20))
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.toolsOf().tree.dw.at; got != last {
		t.Errorf("after the pointer left the chart the window shows %d, want the last bar %d", got, last)
	}
}

// While the pointer is on another chart of the layout, the active chart's synced crosshair is its own for
// the window.
func TestItFollowsASyncedCrosshair(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.openObjectTree(1)
	ts.w.Frame()
	ts.movePointer(1, 0.4, 0.5)
	ts.w.Frame()
	bar, _, ok := ts.slots[0].chart.SyncedCrosshair()
	if !ok || ts.cur() != ts.slots[0] {
		t.Fatalf("the active chart has no synced crosshair (%v)", ok)
	}
	want := ts.slots[0].chart.Data().Bars[bar].Time
	last := ts.slots[0].chart.Data().Bars[len(ts.slots[0].chart.Data().Bars)-1].Time
	if got := ts.toolsOf().tree.dw.at; got != want || want == last {
		t.Errorf("the window shows the bar at %d, the synced crosshair is on %d, the last bar is %d", got, want, last)
	}
}

// In a replay the last bar is the one at the cut.
func TestInReplayTheLastBarIsTheCuts(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.openObjectTree(1)
	ts.w.Frame()
	ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.w.Frame()
	cut, ok := ts.cutOf(0)
	if !ok {
		t.Fatal("the chart doesn't replay")
	}
	d := ts.chart.Data()
	if got := ts.toolsOf().tree.dw.at; got != d.Bars[300].Time || got > cut {
		t.Errorf("the window shows the bar at %d, the cut's bar is %d (cut %d)", got, d.Bars[300].Time, cut)
	}
}

// ⌥D opens the page on the data window.
func TestOptionDOpensIt(t *testing.T) {
	ts := openTestShell(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Press("D", key.ModAlt)
	ts.w.Frame()
	ts.w.Frame()
	if ts.sidePage().ID != objectTreeID || ts.toolsOf().tree.tab != 1 || ts.regions.side.Empty() {
		t.Fatalf("after ⌥D the panel shows %q, tab %d", ts.sidePage().ID, ts.toolsOf().tree.tab)
	}
	if _, ok := ts.w.Find("Close"); !ok {
		t.Error("the data window's rows aren't on screen")
	}
}

// Only a study of one plot is named by its short name. A study of several whose others have no values here
// (an output its run left out) keeps its one remaining plot's own name, "Basis", not the study's.
func TestOneRemainingPlotKeepsItsName(t *testing.T) {
	ts := dataWinXShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"b1","id":"bb","params":{}},{"uid":"e1","id":"ema","params":{"length":21}}]}],"active":0}`)
	studies := slices.Clone(ts.chart.Studies())
	i := slices.IndexFunc(studies, func(st chart.Study) bool { return st.ID == "b1" })
	if i < 0 {
		t.Fatalf("no BB study: %+v", studies)
	}
	j := slices.IndexFunc(studies[i].Series, func(sr chart.Series) bool { return sr.Label == "Basis" })
	if j < 0 {
		t.Fatalf("BB has no Basis: %+v", studies[i].Series)
	}
	studies[i].Series = studies[i].Series[j : j+1]
	ts.chart.SetStudies(studies)
	rows, _, ok := ts.dataRows(nil)
	if !ok {
		t.Fatal("no rows")
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.name)
	}
	if !slices.Contains(names, "Basis") || !slices.Contains(names, "EMA") {
		t.Errorf("the rows are %q, want BB's one plot as Basis and the EMA as EMA", names)
	}
}
