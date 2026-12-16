package shell

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// treeXState is a 1h chart of BTCUSDT with an EMA on the price and an RSI in a pane of its own, Trendlines A
// and B, a horizontal line P in the RSI's pane, and one drawing on ETHUSDT.
func treeXState(more ...string) string {
	btc := append([]string{trendJSON("A", 440, 104, 480, 116), trendJSON("B", 430, 118, 470, 103),
		`{"id":"P","type":"hline","points":[{"time":1,"price":50}],"pane":"r1"}`}, more...)
	return `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"r1","id":"rsi","params":{}}]}],"active":0,` +
		`"drawings":{"BINANCE:BTCUSDT":[` + strings.Join(btc, ",") + `],"BINANCE:ETHUSDT":[` + trendJSON("E", 450, 105, 490, 110) + `]}}`
}

// treeXShell is a shell on stateJSON with its studies computed and the object tree open.
func treeXShell(t *testing.T, stateJSON string) (*testShell, *int) {
	t.Helper()
	ts := openTestShell(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)
	ts.openRailPage(objectTreeID)
	ts.w.Frame()
	ts.w.Frame()
	updates := new(int)
	cancel := ts.store.Subscribe(func(c state.Change) {
		if c.Origin == Origin {
			*updates++
		}
	})
	t.Cleanup(cancel)
	return ts, updates
}

// treeXRows is the tree's rows of the last frame, each as "depth id name".
func (ts *testShell) treeXRows() (out []string) {
	for _, r := range ts.toolsOf().tree.rows {
		out = append(out, fmt.Sprintf("%d %s %s", r.Depth, r.ID, r.Text))
	}
	return out
}

// treeXRow is the row with the id, and where it is in the window.
func (ts *testShell) treeXRow(t *testing.T, id string) (kit.TreeRow, image.Rectangle) {
	t.Helper()
	p := &ts.toolsOf().tree
	for i, r := range p.rows {
		if r.ID == id {
			top := p.body.Min.Y + i*kit.TreeRowHeight
			return r, image.Rect(p.body.Min.X, top, p.body.Max.X, top+kit.TreeRowHeight)
		}
	}
	t.Fatalf("the tree has no row %s among %q", id, ts.treeXRows())
	return kit.TreeRow{}, image.Rectangle{}
}

// treeXButton clicks the button of a row, with the pointer on the row first.
func (ts *testShell) treeXButton(t *testing.T, id, name string) {
	t.Helper()
	_, r := ts.treeXRow(t, id)
	ts.w.Move(float32(r.Min.X+100), float32(r.Min.Y+19))
	ts.w.Frame()
	b, ok := ts.w.FindButtonIn(name, r)
	if !ok {
		t.Fatalf("row %s has no button %q under the pointer", id, name)
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.w.Frame()
	ts.w.Frame()
}

func treeXOn(r kit.TreeRow, id string) bool {
	return slices.ContainsFunc(r.Buttons, func(b kit.TreeButton) bool { return b.ID == id && b.On })
}

// The rail's third button is "Object tree and data window", 46 dp under the second's place (6.3).
func TestTheRailHasTheObjectTreeThird(t *testing.T) {
	ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts = &fakeAlerts{} })
	var ids []string
	for _, p := range railPages.list() {
		if p.Order < railFoot {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) < 3 || ids[2] != objectTreeID {
		t.Fatalf("the rail's upper pages are %v", ids)
	}
	if b, want := button(t, ts.w, objectTreeName), image.Rect(1235, 136, 1279, 180); b != want {
		t.Errorf("the button is at %v, want %v", b, want)
	}
	press(t, ts.w, objectTreeName)
	ts.w.Frame()
	if ts.sidePage().ID != objectTreeID || ts.regions.side.Empty() {
		t.Fatalf("a click on the button shows page %q", ts.sidePage().ID)
	}
	for _, name := range []string{"Object tree", "Data window"} {
		if _, ok := ts.w.Find(name); !ok {
			t.Errorf("the head has no tab %q", name)
		}
	}
}

// With an indicator pane the tree has a row for each pane and under it what the pane holds: the series, the
// studies on the price and the volume, then the drawings, in the order the state has them (32.3: the series,
// then the studies). A chart of one pane has no pane rows, and everything at the left.
func TestTheTreeListsPanesSeriesStudiesAndDrawings(t *testing.T) {
	ts, _ := treeXShell(t, treeXState())
	want := []string{
		"0 pane:0 Main pane",
		"1 series BTCUSDT · BINANCE, 1h",
		"1 study:e1 EMA",
		"1 volume Vol",
		"1 drawing:A Trendline",
		"1 drawing:B Trendline",
		"0 pane:1 Pane 2",
		"1 study:r1 RSI",
		"1 drawing:P Horizontal line",
	}
	if got := ts.treeXRows(); !slices.Equal(got, want) {
		t.Fatalf("the rows are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The series is semi-bold, and the EMA's inputs follow its name.
	if r, _ := ts.treeXRow(t, "series"); !r.Bold {
		t.Error("the series' name isn't semi-bold")
	}
	if r, _ := ts.treeXRow(t, "study:e1"); !strings.Contains(r.Hint, "21") {
		t.Errorf("the EMA's row has the hint %q", r.Hint)
	}

	one, _ := treeXShell(t, drawingsState())
	if got, want := one.treeXRows(), []string{"0 series BTCUSDT · BINANCE, 1h", "0 volume Vol", "0 drawing:A Trendline", "0 drawing:B Trendline"}; !slices.Equal(got, want) {
		t.Errorf("a chart of one pane has the rows %q, want %q", got, want)
	}
}

// A drawing with a pane key sits under that indicator's pane, one without under the main pane.
func TestTheTreeListsDrawingsUnderTheirPane(t *testing.T) {
	ts, _ := treeXShell(t, treeXState())
	rows := ts.treeXRows()
	pane2 := slices.Index(rows, "0 pane:1 Pane 2")
	if p := slices.Index(rows, "1 drawing:P Horizontal line"); pane2 < 0 || p < pane2 {
		t.Errorf("the pane's drawing is at %d, its pane's row at %d", p, pane2)
	}
	if a := slices.Index(rows, "1 drawing:A Trendline"); a < 0 || a > pane2 {
		t.Errorf("the main pane's drawing is at %d, the second pane's row at %d", a, pane2)
	}
}

// Drawings are kept by symbol: another symbol on the chart has its own in the tree.
func TestTheTreeListsOnlyThisSymbolsDrawings(t *testing.T) {
	ts, _ := treeXShell(t, drawingsState())
	if got := strings.Join(ts.treeXRows(), "\n"); strings.Contains(got, "drawing:E") {
		t.Fatalf("BTCUSDT's tree has ETHUSDT's drawing:\n%s", got)
	}
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	got := strings.Join(ts.treeXRows(), "\n")
	if !strings.Contains(got, "drawing:E") || strings.Contains(got, "drawing:A") || !strings.Contains(got, "ETHUSDT · BINANCE") {
		t.Errorf("after the switch the tree is:\n%s", got)
	}
}

// The drawing column's Hide and Lock modes show in the rows without standing in for a row's own state: with
// Hide all drawings every drawing's row is dimmed and its eye says so, but the eye is the drawing's own, so
// a click on it hides that drawing, as its look says; the same for Hide indicators and the studies, and for
// Lock and every drawing's lock.
func TestTheTreeFollowsHideAndLockModes(t *testing.T) {
	ts, _ := treeXShell(t, treeXState())
	a, _ := ts.treeXRow(t, "drawing:A")
	e1, _ := ts.treeXRow(t, "study:e1")
	if treeXOn(a, "hide") || treeXOn(a, "lock") || treeXOn(e1, "hide") || a.Dim {
		t.Fatalf("without a mode the rows are %+v and %+v", a, e1)
	}
	tips := func(r kit.TreeRow) []string {
		var out []string
		for _, b := range r.Buttons {
			out = append(out, b.Tip)
		}
		return out
	}
	ts.prefs.change(func(p *Prefs) bool { p.Draw.HideAll, p.Draw.LockAll = true, true; return true })
	ts.w.Frame()
	a, _ = ts.treeXRow(t, "drawing:A")
	e1, _ = ts.treeXRow(t, "study:e1")
	if treeXOn(a, "hide") || treeXOn(a, "lock") || !a.Dim || treeXOn(e1, "hide") || e1.Dim {
		t.Errorf("with Hide drawings and Lock the rows are %+v and %+v", a, e1)
	}
	if got, want := tips(a), []string{"Hide (all drawings are hidden)", "Lock (all drawings are locked)", "Remove"}; !slices.Equal(got, want) {
		t.Errorf("with Hide drawings and Lock the drawing's tips are %q, want %q", got, want)
	}
	ts.treeXButton(t, "drawing:A", "Hide (all drawings are hidden)")
	if a, _ = ts.treeXRow(t, "drawing:A"); !treeXOn(a, "hide") || tips(a)[0] != "Show" {
		t.Errorf("a click on the eye under Hide drawings didn't hide the drawing itself: %+v", a)
	}
	ts.prefs.change(func(p *Prefs) bool { p.Draw.HideMode, p.Draw.LockAll = "indicators", false; return true })
	ts.w.Frame()
	e1, _ = ts.treeXRow(t, "study:e1")
	if treeXOn(e1, "hide") || !e1.Dim || tips(e1)[0] != "Hide (indicators are hidden)" {
		t.Errorf("with Hide indicators the study's row is %+v", e1)
	}
}

// A click on a drawing's row selects the drawing on the chart, and the row is the selected one; a drawing
// selected on the chart has its row selected.
func TestSelectingADrawingSelectsItOnTheChart(t *testing.T) {
	ts, updates := treeXShell(t, drawingsState())
	_, r := ts.treeXRow(t, "drawing:B")
	ts.w.Click(float32(r.Min.X+100), float32(r.Min.Y+19))
	ts.w.Frame()
	ts.w.Frame()
	if sel, _ := ts.chart.Selected(); sel != "B" {
		t.Fatalf("the chart's selection is %q", sel)
	}
	if row, _ := ts.treeXRow(t, "drawing:B"); !row.Selected {
		t.Error("the row isn't selected")
	}
	if *updates != 0 {
		t.Errorf("selecting wrote the state %d times", *updates)
	}
	ts.selectDrawing(t, "A")
	ts.w.Frame()
	if row, _ := ts.treeXRow(t, "drawing:A"); !row.Selected {
		t.Error("a drawing selected on the chart isn't the tree's selected row")
	}
	if row, _ := ts.treeXRow(t, "drawing:B"); row.Selected {
		t.Error("two rows are selected")
	}
}

// A drawing selected from the tree is the chart's selected drawing, which the chart draws over the candles
// with its handles (stage 2, drawlayer.go: isOver): the tree selects through
// Chart.Select and keeps no selection of its own for a drawing.
func TestASelectedRowDrawsItsDrawingOverTheCandles(t *testing.T) {
	ts, _ := treeXShell(t, drawingsState())
	_, r := ts.treeXRow(t, "drawing:A")
	ts.w.Click(float32(r.Min.X+100), float32(r.Min.Y+19))
	ts.w.Frame()
	ts.w.Frame()
	if sel, ok := ts.chart.Selected(); !ok || sel != "A" || ts.toolsOf().tree.selected != "" {
		t.Fatalf("the chart's selection is %q, the tree's own %q", sel, ts.toolsOf().tree.selected)
	}
	if !ts.tbar.shown {
		t.Error("the selected drawing's toolbar isn't shown, as it is for one selected on the chart")
	}
	// A study's row is the tree's own selection, and takes the chart's away.
	_, r = ts.treeXRow(t, "volume")
	ts.w.Click(float32(r.Min.X+100), float32(r.Min.Y+19))
	ts.w.Frame()
	ts.w.Frame()
	if sel, ok := ts.chart.Selected(); ok || ts.toolsOf().tree.selected != "volume" {
		t.Errorf("after a click on the volume's row the chart's selection is %q, the tree's %q", sel, ts.toolsOf().tree.selected)
	}
}

// The eye of a drawing's row hides that drawing alone: one update, "hidden": true, the chart doesn't draw
// it, and undo shows it again.
func TestHidingOneDrawing(t *testing.T) {
	ts, updates := treeXShell(t, drawingsState())
	ts.treeXButton(t, "drawing:A", "Hide")
	if *updates != 1 {
		t.Fatalf("hiding wrote the state %d times", *updates)
	}
	a := ts.saved(t, "A")
	if a.Hidden == nil || !*a.Hidden {
		t.Fatalf("the drawing's hidden is %v", a.Hidden)
	}
	if _, ok := ts.chart.DrawingBox("A"); ok {
		t.Error("the chart still draws it")
	}
	if _, ok := ts.chart.DrawingBox("B"); !ok {
		t.Error("the other drawing went too")
	}
	row, _ := ts.treeXRow(t, "drawing:A")
	if !treeXOn(row, "hide") || !row.Dim {
		t.Errorf("the hidden drawing's row is %+v", row)
	}
	if got := ts.undoLabel(); got != "hide trendline" {
		t.Errorf("the undo entry is %q", got)
	}
	ts.undo()
	ts.w.Frame()
	if a := ts.saved(t, "A"); a.Hidden != nil && *a.Hidden {
		t.Error("undo left it hidden")
	}
	// The eye again shows it, and takes the key away.
	ts.treeXButton(t, "drawing:A", "Hide")
	ts.treeXButton(t, "drawing:A", "Show")
	if a := ts.saved(t, "A"); a.Hidden != nil {
		t.Errorf("shown again, the drawing has hidden %v", *a.Hidden)
	}
}

// A drawing kept in the layout's list or the global one is hidden wherever it is drawn: the second chart of
// the same symbol stops drawing it too. One kept in its own chart's list hides there alone.
func TestHidingASyncedDrawingHidesItEverywhere(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	ts.openRailPage(objectTreeID)
	ts.w.Frame()
	ts.setDrawingHidden(ts.slots[0], "l1", true)
	ts.w.Frame()
	ts.w.Frame()
	hidden := func(i int, id string) bool {
		for _, d := range ts.slots[i].shown.Drawings {
			if *d.ID == id {
				return d.Hidden != nil && *d.Hidden
			}
		}
		t.Fatalf("chart %d has no drawing %s", i, id)
		return false
	}
	if !hidden(0, "l1") || !hidden(1, "l1") {
		t.Fatalf("the layout's drawing is hidden %v on the first chart and %v on the second", hidden(0, "l1"), hidden(1, "l1"))
	}
	if sc, _ := ts.scopeOfIn(0, "l1"); sc != scopeLayout {
		t.Errorf("hiding moved the drawing to list %d", sc)
	}
	ts.setDrawingHidden(ts.slots[1], "g1", true)
	ts.w.Frame()
	ts.w.Frame()
	if !hidden(0, "g1") || !hidden(1, "g1") {
		t.Errorf("the global drawing is hidden %v and %v", hidden(0, "g1"), hidden(1, "g1"))
	}
}

func TestAChartsOwnDrawingHidesThereAlone(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	ts.setDrawingHidden(ts.slots[0], "c1", true)
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.shownIDs(1); slices.Contains(got, "c1") {
		t.Fatalf("the second chart shows the first one's own drawing: %v", got)
	}
	for _, d := range ts.slots[0].shown.Drawings {
		if h := d.Hidden != nil && *d.Hidden; h != (*d.ID == "c1") {
			t.Errorf("on the first chart %s is hidden %v", *d.ID, h)
		}
	}
	if sc, _ := ts.scopeOfIn(0, "c1"); sc != scopeChart {
		t.Errorf("hiding moved the drawing to list %d", sc)
	}
}

// A compare has a row after the series, with Hide and Remove.
func TestTheTreeListsCompares(t *testing.T) {
	st := strings.Replace(drawingsState(), `"tf":"1h"`, `"tf":"1h","compare":["BINANCE:ETHUSDT"]`, 1)
	ts, updates := treeXShell(t, st)
	waitForAll(t, ts)
	rows := ts.treeXRows()
	if len(rows) < 2 || rows[1] != "0 compare:BINANCE:ETHUSDT ETHUSDT" {
		t.Fatalf("the rows are %q", rows)
	}
	*updates = 0
	ts.treeXButton(t, "compare:BINANCE:ETHUSDT", "Hide")
	if o := ts.paneNow(0).CompareOpts; o == nil || *updates != 1 {
		t.Fatalf("hiding the compare wrote %d times, options %v", *updates, o)
	} else if opt, _ := o.Get("BINANCE:ETHUSDT"); opt.Hidden == nil || !*opt.Hidden {
		t.Fatalf("the compare's hidden is %v", opt.Hidden)
	}
	ts.treeXButton(t, "compare:BINANCE:ETHUSDT", "Remove")
	if got := ts.paneNow(0).Compare; len(got) != 0 {
		t.Errorf("after Remove the pane compares %v", got)
	}
}

// Under the pointer a study has Hide and Remove and the series nothing that the app can't do; a drawing has
// Hide, Lock and Remove (32.3; the lock is a proposal). Lock and Remove are one update and one undo entry
// each, as from the drawing's toolbar.
func TestLockAndRemoveFromTheTree(t *testing.T) {
	ts, updates := treeXShell(t, treeXState())
	names := func(id string) (out []string) {
		r, _ := ts.treeXRow(t, id)
		for _, b := range r.Buttons {
			out = append(out, b.Tip)
		}
		return out
	}
	if got := names("study:e1"); !slices.Equal(got, []string{"Hide", "Remove"}) {
		t.Errorf("a study's buttons are %q", got)
	}
	if got := names("drawing:A"); !slices.Equal(got, []string{"Hide", "Lock", "Remove"}) {
		t.Errorf("a drawing's buttons are %q", got)
	}
	if got := names("series"); len(got) != 0 {
		t.Errorf("the series' buttons are %q", got)
	}
	_, r := ts.treeXRow(t, "drawing:A")
	if r.Dy() != 38 || r.Dx() != ts.regions.side.Dx() {
		t.Errorf("a row is %v, want 38 high and as wide as the panel", r)
	}

	ts.treeXButton(t, "drawing:A", "Lock")
	if a := ts.saved(t, "A"); a.Locked == nil || !*a.Locked || *updates != 1 || ts.undoLabel() != "lock trendline" {
		t.Fatalf("after Lock: locked %v, %d updates, undo %q", a.Locked, *updates, ts.undoLabel())
	}
	if row, _ := ts.treeXRow(t, "drawing:A"); !treeXOn(row, "lock") {
		t.Error("the locked drawing's lock isn't on")
	}
	ts.treeXButton(t, "drawing:B", "Remove")
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); slices.Contains(got, "B") || *updates != 2 || ts.undoLabel() != "remove trendline" {
		t.Fatalf("after Remove: drawings %v, %d updates, undo %q", got, *updates, ts.undoLabel())
	}
	ts.treeXButton(t, "study:r1", "Remove")
	if got := ts.paneUIDs(); slices.Contains(got, "r1") || *updates != 3 || ts.undoLabel() != "remove indicator" {
		t.Fatalf("after a study's Remove: indicators %v, %d updates, undo %q", got, *updates, ts.undoLabel())
	}
	// Delete with a study's row selected removes it, as its button does.
	_, r = ts.treeXRow(t, "study:e1")
	ts.w.Click(float32(r.Min.X+100), float32(r.Min.Y+19))
	ts.w.Frame()
	ts.w.Frame()
	if row, _ := ts.treeXRow(t, "study:e1"); !row.Selected {
		t.Fatal("a click on a study's row doesn't select it")
	}
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.paneUIDs(); slices.Contains(got, "e1") {
		t.Errorf("after Delete the indicators are %v", got)
	}
}

// The eye of a study hides it, in one update and with no undo entry, as the legend's does.
func TestHidingAStudy(t *testing.T) {
	ts, updates := treeXShell(t, treeXState())
	before := ts.undoLabel()
	ts.treeXButton(t, "study:e1", "Hide")
	if *updates != 1 {
		t.Fatalf("hiding a study wrote %d times", *updates)
	}
	if !strings.Contains(ts.paneIndicators(t), `"Hidden":true`) {
		t.Errorf("the pane's indicators are %s", ts.paneIndicators(t))
	}
	if row, _ := ts.treeXRow(t, "study:e1"); !treeXOn(row, "hide") || !row.Dim {
		t.Errorf("the hidden study's row is %+v", row)
	}
	if ts.undoLabel() != before {
		t.Errorf("hiding a study pushed the undo entry %q", ts.undoLabel())
	}
	// The volume's eye hides the volume and keeps its row.
	ts.treeXButton(t, "volume", "Hide")
	if v := ts.shownVolume(); v == nil || *v {
		t.Errorf("after the volume's eye settings.volume is %v", v)
	}
	if row, _ := ts.treeXRow(t, "volume"); !treeXOn(row, "hide") {
		t.Errorf("the hidden volume's row is %+v", row)
	}
}

// The chart's menu has "Object tree" enabled, and it opens the page on its tree.
func TestTheChartMenusObjectTreeRowIsEnabledAndOpensIt(t *testing.T) {
	ts, _ := drawShell(t)
	ts.toolsOf().tree.tab = 1
	ts.rightClickChart(0.2, 0.1)
	items := ts.cmenu.menu.Items
	i := slices.IndexFunc(items, func(it kit.MenuItem) bool { return it.Label == "Object tree" })
	if i < 0 || items[i].Disabled {
		t.Fatalf("the menu's rows are %q", labelsOf(items))
	}
	ts.cmenu.pick(i)
	ts.w.Frame()
	if ts.sidePage().ID != objectTreeID || ts.regions.side.Empty() || ts.toolsOf().tree.tab != 0 {
		t.Errorf("after the row the panel shows %q, tab %d", ts.sidePage().ID, ts.toolsOf().tree.tab)
	}
}

// The tree is the active chart's: a click on the layout's other chart shows that one's.
func TestTheTreeFollowsTheActiveChart(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	ts.openRailPage(objectTreeID)
	ts.w.Frame()
	ts.w.Frame()
	if got := strings.Join(ts.treeXRows(), "\n"); !strings.Contains(got, "drawing:c1") {
		t.Fatalf("the first chart's tree is:\n%s", got)
	}
	ts.activate(ts.slots[1])
	ts.w.Frame()
	ts.w.Frame()
	got := strings.Join(ts.treeXRows(), "\n")
	if strings.Contains(got, "drawing:c1") || !strings.Contains(got, "drawing:l1") {
		t.Errorf("the second chart's tree is:\n%s", got)
	}
}
