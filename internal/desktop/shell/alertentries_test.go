package shell

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
)

// entryShell is drawShell's chart, with its Trendlines A and B on screen, an EMA, a compare and a Text, and
// alerts wired.
func entryShell(t *testing.T) (*testShell, *alertsFake) {
	t.Helper()
	text := `{"id":"X","type":"text","points":[{"time":` + jsNum(float64(openBarTime(460))) + `,"price":118}],"text":"note"}`
	js := strings.Replace(drawingsState(text), `"tf":"1h"}`, `"tf":"1h","indicators":[{"id":"ema","params":{"length":21},"uid":"u1"}],"compare":["NASDAQ:MSFT"]}`, 1)
	js = strings.Replace(js, `"active":0,`, `"active":0,"watchlists":{"Main":["BINANCE:BTCUSDT","BINANCE:ETHUSDT"]},"activeWatchlist":"Main",`, 1)
	fa := &alertsFake{}
	ts := openTestShellWith(t, js, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts = fa })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	waitForStudies(t, ts)
	return ts, fa
}

// opened is the dialog an entry opened, which the test closes again.
func (ts *testShell) opened(t *testing.T, what string) *alertDialog {
	t.Helper()
	ts.w.Frame()
	d := ts.alertDialog()
	if !d.open {
		t.Fatalf("%s opened no dialog", what)
	}
	t.Cleanup(func() {})
	return d
}

func (ts *testShell) rowStarting(t *testing.T, items []kit.MenuItem, prefix string) int {
	t.Helper()
	i := slices.IndexFunc(items, func(it kit.MenuItem) bool { return strings.HasPrefix(it.Label, prefix) })
	if i < 0 {
		t.Fatalf("no row %q among %q", prefix, labelsOf(items))
	}
	return i
}

// Measurements 2: Create alert at 475.6, 77.8 × 38, an icon and "Alert", after the Indicators chevron's
// separator and with none before Replay.
func TestTheAlertButtonIsInItsPlace(t *testing.T) {
	ts, _ := entryShell(t)
	r, chevron, replay := ts.headerItemRect("alert"), ts.headerItemRect("indtemplates"), ts.headerItemRect("replay")
	if r.Empty() || r.Dy() != 38 || math.Abs(float64(r.Dx())-77.8) > 3 {
		t.Fatalf("the Alert button is at %v, want about 77.8 × 38", r)
	}
	if r.Min.X != chevron.Max.X+9 || replay.Min.X != r.Max.X {
		t.Errorf("the chevron ends at %d, Alert is %d to %d and Replay starts at %d: want one separator of 9, before Alert", chevron.Max.X, r.Min.X, r.Max.X, replay.Min.X)
	}
	if got, ok := ts.w.Find("Alert"); !ok || !got.In(r) {
		t.Errorf("its label is at %v", got)
	}
	ts.w.Move(float32(r.Min.X+r.Dx()/2), 19)
	ts.w.Advance(time.Second)
	if _, ok := ts.w.Find("Create alert"); !ok {
		t.Error("its tooltip isn't Create alert")
	}
	ts.w.Click(float32(r.Min.X+r.Dx()/2), 19)
	d := ts.opened(t, "the button")
	if want := roundTo(ts.lastClose(), ts.chart.Decimals()); d.conds[0].value.Text() != fmtNum(want, ts.chart.Decimals()) {
		t.Errorf("the button's alert is at %q, want the last price %v", d.conds[0].value.Text(), want)
	}
}

// Measurements 2.2: a button with a label loses it first.
func TestTheAlertButtonLosesItsLabelWhenNarrow(t *testing.T) {
	ts, _ := entryShell(t)
	ts.w.Resize(image.Pt(700, 800))
	ts.w.Frame()
	r := ts.headerItemRect("alert")
	if r.Dx() != 38 {
		t.Errorf("in a narrow header the Alert button is %d wide, want 38", r.Dx())
	}
	if got, ok := ts.w.Find("Alert"); ok && got.In(r) {
		t.Error("it still has its label")
	}
}

func TestOneSeparatorBeforeAlert(t *testing.T) {
	ts, _ := entryShell(t)
	for _, it := range ts.header.items {
		if it.ID == "alert" && !it.Separated || it.ID == "replay" && it.Separated {
			t.Errorf("%s: separated %v", it.ID, it.Separated)
		}
	}
	// A shell without alerts has no Alert button, and Replay keeps its separator.
	plain := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	plain.w.Frame()
	if !plain.headerItemRect("alert").Empty() {
		t.Error("a shell without alerts has the button")
	}
	for _, it := range plain.header.items {
		if it.ID == "replay" && !it.Separated {
			t.Error("without Alert, Replay lost its separator")
		}
	}
}

func TestOptionAOpensTheDialog(t *testing.T) {
	ts, fa := entryShell(t)
	ts.w.Press("A", key.ModAlt)
	d := ts.opened(t, "⌥A")
	dec := ts.chart.Decimals()
	if d.symbol != "BINANCE:BTCUSDT" || d.conds[0].value.Text() != fmtNum(roundTo(ts.lastClose(), dec), dec) || d.slot != ts.cur() {
		t.Errorf("⌥A's alert is on %s at %q", d.symbol, d.conds[0].value.Text())
	}
	if len(fa.said()) != 0 {
		t.Error("opening the dialog wrote something")
	}
}

func TestOptionADoesNothingInATextField(t *testing.T) {
	ts, _ := entryShell(t)
	ts.w.Press("B", 0) // symbol search, with the cursor in its field
	ts.w.Frame()
	if !ts.search.dialog.IsOpen(&ts.host) {
		t.Fatal("symbol search didn't open")
	}
	ts.w.Press("A", key.ModAlt)
	ts.w.Frame()
	if ts.alertDialog().open {
		t.Error("⌥A opened the dialog from a text field")
	}
}

func TestPageHasTheAddedAltKeys(t *testing.T) {
	if !PageHasAlt("A") {
		t.Error("a page doesn't take ⌥A from the browser")
	}
	if !PageHasAlt("D") { // the data window's (datawindow.go), also where it is the browser's address bar
		t.Error("a page doesn't take ⌥D from the browser")
	}
	if PageHasAlt("E") { // the browser's menu on Windows: nobody's shortcut
		t.Error("a page takes ⌥E")
	}
}

// Stage 2's disabled row, enabled: its text has the price under the pointer and its key.
func TestTheChartMenusAlertRowIsEnabled(t *testing.T) {
	ts, _ := entryShell(t)
	ts.rightClickChart(0.2, 0.1)
	items := ts.cmenu.menu.Items
	i := ts.rowStarting(t, items, "Add alert on BTCUSDT at ")
	if items[i].Disabled || items[i].Label != "Add alert on BTCUSDT at "+ts.cmenu.price+"…" || items[i].Keys.Key != "A" || items[i].Keys.Mods != key.ModAlt {
		t.Fatalf("the row is %+v", items[i])
	}
	label := ts.cmenu.price
	ts.cmenu.pick(i)
	d := ts.opened(t, "the chart menu's row")
	if got := d.conds[0].value.Text(); strings.ReplaceAll(label, ",", "") != got {
		t.Errorf("the alert is at %q, the row said %q", got, label)
	}
}

func TestThePlusButtonsAlertRowIsEnabled(t *testing.T) {
	ts, _ := entryShell(t)
	ts.openPlusMenu(chart.DrawingEvent{Label: "101.50", Price: 101.5})
	items := ts.cmenu.menu.Items
	if items[0].Disabled || items[0].Label != "Add alert on BTCUSDT at 101.50…" {
		t.Fatalf("the plus button's first row is %+v", items[0])
	}
	ts.cmenu.pick(0)
	if d := ts.opened(t, "the plus button's row"); d.conds[0].value.Text() != fmtNum(101.5, ts.chart.Decimals()) {
		t.Errorf("the alert is at %q", d.conds[0].value.Text())
	}
}

func TestTheDrawingMenusRow(t *testing.T) {
	ts, _ := entryShell(t)
	ts.rightClickDrawing(t, "A")
	labels := ts.drawMenuLabels()
	i := slices.Index(labels, "Add alert…")
	if i < 0 {
		t.Fatalf("a Trendline's menu is %q", labels)
	}
	ts.dmenu.menu.Close(&ts.host) // as a pick closes it
	ts.dmenu.woven.pick(i)
	d := ts.opened(t, "the drawing menu's row")
	c := &d.conds[0]
	if c.rights[c.right.Value].Kind != "drawing" || parseObj(c.rights[c.right.Value].Side).str("drawing") != "A" {
		t.Errorf("the alert's right side is %+v", c.rights[c.right.Value])
	}
	ts.closeAlertDialog()
	ts.w.Frame()
	// Not on a Text.
	x, y := ts.onText(t, "X")
	ts.w.RightClick(x, y)
	ts.w.Frame()
	if got := ts.drawMenuLabels(); len(got) == 0 || slices.Contains(got, "Add alert…") {
		t.Errorf("a Text's menu is %q", got)
	}
}

func TestTheDrawingToolbarHasAddAlert(t *testing.T) {
	ts, _ := entryShell(t)
	ts.selectDrawing(t, "A")
	ts.w.Frame()
	names := ts.toolbarNames()
	if i := slices.Index(names, "Add alert"); i < 0 || names[i-1] != tbSettings || names[i+1] != tbLock {
		t.Fatalf("a Trendline's toolbar is %q", names)
	}
	ts.clickToolbar(t, "Add alert")
	if d := ts.opened(t, "the toolbar's button"); d.conds[0].rights[d.conds[0].right.Value].Kind != "drawing" {
		t.Errorf("the alert's right side is %+v", d.conds[0].rights[d.conds[0].right.Value])
	}
	ts.closeAlertDialog()
	ts.w.Frame()
	x, y := ts.onText(t, "X")
	ts.w.Click(x, y)
	ts.w.Frame()
	if names := ts.toolbarNames(); len(names) == 0 || slices.Contains(names, "Add alert") {
		t.Errorf("a Text's toolbar is %q", names)
	}
	// Without alerts no drawing has it.
	plain, _ := drawShell(t)
	plain.selectDrawing(t, "A")
	plain.w.Frame()
	if names := plain.toolbarNames(); slices.Contains(names, "Add alert") {
		t.Errorf("without alerts the toolbar is %q", names)
	}
}

func TestTheStudyMenusRow(t *testing.T) {
	ts, _ := entryShell(t)
	ts.openIndicatorMore("u1")
	items := ts.cmenu.menu.Items
	i := ts.rowStarting(t, items, "Add alert on EMA")
	if !strings.HasSuffix(items[i].Label, "…") {
		t.Errorf("the row is %q", items[i].Label)
	}
	ts.cmenu.pick(i)
	d := ts.opened(t, "the study menu's row")
	if c := &d.conds[0]; c.lefts[c.left.Value].Kind != "study" || len(d.triggers()) != 4 {
		t.Errorf("the alert's left side is %+v", c.lefts[c.left.Value])
	}
}

func TestTheCompareRowsMore(t *testing.T) {
	ts, _ := entryShell(t)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActMore, Compare: "NASDAQ:MSFT"})
	ts.w.Frame()
	if !ts.cmenu.menu.IsOpen(&ts.host) {
		t.Fatal("a compare's More opens no menu")
	}
	i := ts.rowStarting(t, ts.cmenu.menu.Items, "Add alert on MSFT…")
	ts.cmenu.pick(i)
	d := ts.opened(t, "the compare's row")
	if c := &d.conds[0]; c.lefts[c.left.Value].Kind != "compare" || d.symbol != "BINANCE:BTCUSDT" {
		t.Errorf("the alert is on %s with the left side %+v", d.symbol, c.lefts[c.left.Value])
	}
}

// The row is registered; the menu it shows in is the watchlist pull request's.
func TestTheWatchlistRowsRow(t *testing.T) {
	ts, _ := entryShell(t)
	var b menuBuild
	w := ts.weave(MenuWatchlistRow, menuCtx{Slot: ts.cur(), Symbol: "BINANCE:ETHUSDT", List: "Main", Rows: []string{"BINANCE:ETHUSDT"}}, &b, false)
	i := ts.rowStarting(t, w.items, "Add alert on ETHUSDT…")
	w.pick(i)
	d := ts.opened(t, "the watchlist row's row")
	if d.symbol != "BINANCE:ETHUSDT" || d.slot != nil || d.watchlist != "" {
		t.Errorf("the alert is on %q, list %q, with a chart: %v", d.symbol, d.watchlist, d.slot != nil)
	}
	// A symbol no chart shows has no studies to offer.
	if left := sourceNames(d.conds[0].lefts); !slices.Equal(left, []string{"ETHUSDT"}) {
		t.Errorf("its left side offers %q", left)
	}
}

func TestTheListMenusRow(t *testing.T) {
	ts, _ := entryShell(t)
	var b menuBuild
	w := ts.weave(MenuWatchlistList, menuCtx{Slot: ts.cur(), List: "Main"}, &b, false)
	i := ts.rowStarting(t, w.items, "Add alert on the list…")
	w.pick(i)
	if d := ts.opened(t, "the list menu's row"); d.watchlist != "Main" || d.symbol != "" {
		t.Errorf("the alert is on list %q, symbol %q", d.watchlist, d.symbol)
	}
}
