package shell

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/ta"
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
// change and volume, the studies on the price, then each indicator pane's (32.3). A study's head is
// TradingView's, "RSI (14, close)" (49.2). A study of one plot has its
// short name for it, "EMA", as the export's column has: its plot's own name is the study's long one, which the
// panel cut to "Exponential Moving Avera…".
func TestTheDataWindowsRows(t *testing.T) {
	ts := dataWinXShell(t, treeXState())
	got := dataWinXNames(ts.dataWinXRows())
	want := []string{"Date", "Time", "# BTCUSDT · 1h · BINANCE", "Open", "High", "Low", "Close", "Change", "Vol", "# Vol", "Volume", "# EMA (21, close)", "EMA", "# RSI (14, close)", "RSI", "RSI-based MA"}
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

// tradingview.com's words and order (49.2): the head has "1D", Bollinger's rows are Basis, Upper, Lower under
// "BB (20, SMA, close, 2)", MACD's third is "Signal line", and the series' part ends with Vol and, on a daily
// chart without a quote, the last bar's change as Last day change.
func TestTheDataWindowsWordsAreTradingViews(t *testing.T) {
	ts := dataWinXShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","indicators":[{"uid":"b1","id":"bb","params":{}},{"uid":"m1","id":"macd","params":{}}]}],"active":0}`)
	got := dataWinXNames(ts.dataWinXRows())
	want := []string{"Date", "# BTCUSDT · 1D · BINANCE", "Open", "High", "Low", "Close", "Change", "Vol", "Last day change",
		"# Vol", "Volume", "# BB (20, SMA, close, 2)", "Basis", "Upper", "Lower", "# MACD (close, 12, 26, 9)", "Histogram", "MACD", "Signal line"}
	if !slices.Equal(got, want) {
		t.Fatalf("the rows are\n%q\nwant\n%q", got, want)
	}
	rows := ts.toolsOf().tree.dw.rows
	value := func(name string) windowRow {
		return rows[slices.IndexFunc(rows, func(r windowRow) bool { return r.name == name })]
	}
	// With no pointer on the chart the bar is the last one, whose change is the day's.
	if day, bar := value("Last day change"), value("Change"); day.value != bar.value || day.value == "" {
		t.Errorf("Last day change is %q, the last bar's change %q", day.value, bar.value)
	}
	if vol, study := value("Vol"), value("Volume"); vol.value != study.value || vol.col != value("Close").col {
		t.Errorf("Vol is %q in %v, the volume %q and the bar's colour %v", vol.value, vol.col, study.value, value("Close").col)
	}
	// On an older bar the day's change stays the last day's.
	day := value("Last day change").value
	ts.w.Move(ts.inChart(0.3, 0.3))
	ts.w.Frame()
	ts.w.Frame()
	rows = ts.toolsOf().tree.dw.rows
	if got := value("Last day change").value; got != day {
		t.Errorf("with the crosshair on an older bar Last day change is %q, was %q", got, day)
	}
}

// The window's lengths are tradingview.com's (49.10): the date's middle 15 under the list's top, a line 40
// under it, a head's title 26 under its line, the first value 36 under that and the values 26 apart.
func TestTheDataWindowsLengths(t *testing.T) {
	ts := dataWinXShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","indicators":[]}],"active":0}`)
	mid := func(name string) int {
		r, ok := ts.w.Find(name)
		if !ok {
			t.Fatalf("no %q on screen", name)
		}
		return (r.Min.Y + r.Max.Y) / 2
	}
	date, head, open, high := mid("Date"), mid("BTCUSDT · 1D · BINANCE"), mid("Open"), mid("High")
	if head-date != 51 || open-head != 36 || high-open != 26 {
		t.Errorf("Date at %d, the head %d under it, Open %d under that, High %d under Open; want 51, 36 and 26", date, head-date, open-head, high-open)
	}
	if r, _ := ts.w.Find("BTCUSDT · 1D · BINANCE"); r.Min.X != ts.regions.side.Min.X+52 {
		t.Errorf("the head's title starts %d in, want 52", r.Min.X-ts.regions.side.Min.X)
	}
	// The next head is 26 under its line, which is 23 under the middle of the last value.
	last, vol := mid("Last day change"), mid("Volume")
	if vol-last != 23+26+36 {
		t.Errorf("the volume's value is %d under the series' last row, want %d", vol-last, 23+26+36)
	}
}

// On an intraday chart Last day change is the quote's, the one the title has: the day's change, not the
// bar's. Without a quote the row isn't there.
func TestLastDayChangeIsTheQuotes(t *testing.T) {
	ts := dataWinXShell(t, treeXState())
	sym := ts.shown.Symbol
	if slices.Contains(dataWinXNames(ts.dataWinXRows()), "Last day change") {
		t.Fatal("an hourly chart without a quote has a Last day change")
	}
	for pct, want := range map[float64]struct {
		text string
		up   bool
	}{25: {"+25" + fmtNum(0, ts.chart.Decimals())[1:] + " (+25.00%)", true}, -20: {"−20" + fmtNum(0, ts.chart.Decimals())[1:] + " (−20.00%)", false}} {
		price := 100 * (1 + pct/100) // from a close of 100 the day before
		ts.titleQuote.quotes = map[string]*wlQuote{sym: newWlQuote(sym, Quote{Price: price, ChangePct: pct}, nil)}
		rows, _, _ := ts.dataRows(nil)
		i := slices.IndexFunc(rows, func(r windowRow) bool { return r.name == "Last day change" })
		if i < 0 {
			t.Fatalf("with a quote of %v %% there is no Last day change", pct)
		}
		col := ts.th.Down
		if want.up {
			col = ts.th.Up
		}
		if rows[i].value != want.text || rows[i].col != col {
			t.Errorf("a quote of %v at %v %% reads %q in %v, want %q in %v", price, pct, rows[i].value, rows[i].col, want.text, col)
		}
		if rows[i-1].name != "Vol" || rows[i+1].name != "Vol" || !rows[i+1].head {
			t.Errorf("it is between %q and %q, want after Vol and last of the series' part", rows[i-1].name, rows[i+1].name)
		}
	}
}

// The definitions the shell keeps are the library's, in its order: a strategy's rule that names no output of
// Bollinger Bands means the one the engine takes, the first. What the chart shows is in TradingView's order,
// and an alert from the study starts on the first of those, as TradingView's.
func TestTheShellsDefinitionsKeepTheLibrarysOrder(t *testing.T) {
	ts := dataWinXShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"b1","id":"bb","params":{}}]}],"active":0}`)
	lib, _ := ta.Get("bb")
	def, ok := ts.indicatorDef("bb")
	if !ok || def.Outputs[0].Key != lib.Outputs[0].Key || lib.Outputs[0].Key != "upper" {
		t.Fatalf("the shell's Bollinger Bands start with %q, the library's with %q", def.Outputs[0].Key, lib.Outputs[0].Key)
	}
	inds := backtest.NewObject()
	spec := backtest.NewObject()
	spec.Set("id", "bb")
	inds.Set("band", spec)
	if o := toOperand("band", inds, ts.settingsLib().defs); o.Kind != operandIndicator || o.Output != "upper" {
		t.Errorf("a rule on \"band\" reads the output %q, the engine's is upper", o.Output)
	}
	// tradingview.com's alert on BB starts on Basis (49.11), the first plot as the chart shows them.
	if sd := ts.seedFromStudy(ts.cur(), "b1"); !strings.Contains(string(sd.Left), "basis") {
		t.Errorf("an alert from the study starts on %s", sd.Left)
	}
	if got := dataWinXNames(ts.dataWinXRows()); !inOrder(got, []string{"# BB (20, SMA, close, 2)", "Basis", "Upper", "Lower"}) {
		t.Errorf("the window's rows are %q", got)
	}
}

// The settings' Style tab lists the plots as the chart shows them, Basis, Upper, Lower and MACD's "Signal
// line", each row still its own key's.
func TestTheStyleTabListsThePlotsAsShown(t *testing.T) {
	ts := dataWinXShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"b1","id":"bb","params":{},"colors":{"upper":"#112233"}},{"uid":"m1","id":"macd","params":{}}]}],"active":0}`)
	rows := func(uid string) (keys, labels []string) {
		ts.openSettings(uid)
		ts.w.Frame()
		for _, o := range ts.settings.outputs {
			keys, labels = append(keys, o.out.Key), append(labels, o.out.Label)
		}
		return keys, labels
	}
	keys, labels := rows("b1")
	if !slices.Equal(keys, []string{"basis", "upper", "lower"}) || !slices.Equal(labels, []string{"Basis", "Upper", "Lower"}) {
		t.Errorf("Bollinger's rows are %q %q", keys, labels)
	}
	if o := ts.settings.outputs[1]; o.saved != "#112233" {
		t.Errorf("Upper's row has the saved colour %q, want the one saved for upper", o.saved)
	}
	ts.resetForm()
	if keys := []string{ts.settings.outputs[0].out.Key, ts.settings.outputs[1].out.Key, ts.settings.outputs[2].out.Key}; !slices.Equal(keys, []string{"basis", "upper", "lower"}) {
		t.Errorf("after a reset the rows are %q", keys)
	}
	if _, labels := rows("m1"); !slices.Equal(labels, []string{"Histogram", "MACD", "Signal line"}) {
		t.Errorf("MACD's rows are %q", labels)
	}
}
