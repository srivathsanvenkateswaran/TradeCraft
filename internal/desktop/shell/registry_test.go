package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// tryMenuRow registers r in menu m for the test.
func tryMenuRow(t testing.TB, m MenuID, r menuRow) {
	t.Helper()
	tryRow(t, menuRowsOf(m), r.ID, r.Order, r)
}

func labelsOf(items []kit.MenuItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Label)
	}
	return out
}

// labelled is a registered row that only has a label.
func labelled(id string, order, group int, picked *[]string) menuRow {
	return menuRow{ID: id, Order: order, Group: group,
		Row: func(*Shell, menuCtx) (kit.MenuItem, bool) { return kit.MenuItem{Label: "row " + id}, true },
		Act: func(_ *Shell, c menuCtx) {
			if picked != nil {
				*picked = append(*picked, id+" "+c.Symbol+" "+c.PriceLabel+c.Drawing+c.Study)
			}
		}}
}

// Rows registered out of order sit in their order among the menu's own, with a line between two groups, and
// a pick runs the row's Act with what the menu was opened on.
func TestMenuRowsInTheirOrder(t *testing.T) {
	var picked []string
	const m MenuID = "test"
	tryMenuRow(t, m, labelled("late", 25, 2, &picked))
	tryMenuRow(t, m, labelled("early", 15, 1, &picked))
	tryMenuRow(t, m, labelled("last", 90, 9, &picked))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	var b menuBuild
	own := 0
	a := b.add("a", 10, 1, kit.MenuItem{Label: "a"}, func() { own++ })
	bb := b.add("b", 20, 1, kit.MenuItem{Label: "b"}, nil)
	c := b.add("c", 30, 2, kit.MenuItem{Label: "c"}, nil)
	w := ts.weave(m, menuCtx{Symbol: "X:Y"}, &b, false)
	if got, want := labelsOf(w.items), []string{"a", "row early", "b", "", "row late", "c", "", "row last"}; !slices.Equal(got, want) {
		t.Fatalf("the rows are %q, want %q", got, want)
	}
	if w.at[a] != 0 || w.at[bb] != 2 || w.at[c] != 5 {
		t.Errorf("the menu's own rows are at %v", w.at)
	}
	w.pick(0)
	w.pick(1)
	w.pick(3) // the line
	w.pick(4)
	if own != 1 || !slices.Equal(picked, []string{"early X:Y ", "late X:Y "}) {
		t.Errorf("the menu's own row ran %d times, the registered ones %q", own, picked)
	}

	// In the chart's menu: a row at 65 in the orders' group comes after "Add order…", and its pick has the
	// symbol and the price under the pointer.
	tryMenuRow(t, MenuChart, labelled("mine", 65, 2, &picked))
	rs, _ := rsiShell(t, &memPrefs{})
	rs.rightClickChart(0.2, 0.1)
	got := rs.chartMenuLabels()
	i := slices.Index(got, "row mine")
	if i != 7 || !strings.HasPrefix(got[6], "Add order on") || got[8] != "" {
		t.Fatalf("the chart's menu is %q", got)
	}
	picked = nil
	r := rs.cmenu.menu.Rect()
	rs.w.Click(float32(r.Min.X+40), float32(r.Min.Y)+32*6.5+6*2+1+7) // the eighth row: seven rows, a line with its margins
	rs.w.Frame()
	if len(picked) != 1 || picked[0] != "mine BINANCE:BTCUSDT "+rs.cmenu.price {
		t.Errorf("the pick ran %q", picked)
	}
}

// A row whose Row says false isn't in the menu, and leaves no line.
func TestARowCanHideItself(t *testing.T) {
	shown := false
	const m MenuID = "test"
	tryMenuRow(t, m, menuRow{ID: "shy", Order: 50, Group: 5, Row: func(*Shell, menuCtx) (kit.MenuItem, bool) {
		return kit.MenuItem{Label: "shy"}, shown
	}})
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	var b menuBuild
	b.add("a", 10, 1, kit.MenuItem{Label: "a"}, nil)
	if got := labelsOf(ts.weave(m, menuCtx{}, &b, false).items); !slices.Equal(got, []string{"a"}) {
		t.Errorf("with the row hidden the menu is %q", got)
	}
	shown = true
	if got := labelsOf(ts.weave(m, menuCtx{}, &b, false).items); !slices.Equal(got, []string{"a", "", "shy"}) {
		t.Errorf("with the row shown the menu is %q", got)
	}
}

// A row registered under the id of one of stage 2's disabled rows takes its place, enabled, in the chart's
// menu and in the plus button's; a row with another id isn't in the plus button's.
func TestARowTakesThePlaceOfStage2sDisabledRow(t *testing.T) {
	var picked []string
	for i, id := range []string{"alert", "limit", "objecttree"} {
		tryMenuRow(t, MenuChart, labelled(id, 1000+i, 77, &picked)) // its own order and group don't count: the row's it replaces do
	}
	tryMenuRow(t, MenuChart, labelled("other", 65, 2, nil))
	ts, _ := rsiShell(t, &memPrefs{})
	ts.rightClickChart(0.2, 0.1)
	items := ts.cmenu.menu.Items
	got := labelsOf(items)
	if got[3] != "row alert" || got[4] != "row limit" || got[12] != "row objecttree" || got[7] != "row other" || items[3].Disabled || items[12].Disabled {
		t.Fatalf("the chart's menu is %q", got)
	}
	if !strings.Contains(got[5], " stop") || !items[5].Disabled || !strings.HasPrefix(got[6], "Add order") || !items[6].Disabled {
		t.Errorf("the rows nobody registered changed: %q", got[5:7])
	}
	ts.cmenu.menu.Close(&ts.host)
	ts.w.Frame()
	ts.openPlusMenu(chart.DrawingEvent{Label: "101.50", Price: 101.5})
	items = ts.cmenu.menu.Items
	got = labelsOf(items)
	if len(got) != 7 || got[0] != "row alert" || got[2] != "row limit" || items[0].Disabled || !items[3].Disabled || !strings.HasPrefix(got[6], "Draw horizontal line") {
		t.Fatalf("the plus button's menu is %q", got)
	}
	ts.cmenu.pick(0)
	if len(picked) != 1 || picked[0] != "alert BINANCE:BTCUSDT 101.50" {
		t.Errorf("the pick ran %q", picked)
	}
}

const watchRowsState = `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"watchlists":{"Main":["BINANCE:BTCUSDT","US:AAPL","US:NVDA"]},"activeWatchlist":"Main"}`

// rightClickWatchRow right-clicks row i of the watchlist.
func (ts *testShell) rightClickWatchRow(i int) {
	side := ts.regions.side
	y := side.Min.Y + wlHeadHeight + wlTitlesHeight + i*wlRowHeight + wlRowHeight/2
	ts.w.RightClick(float32(side.Min.X+60), float32(y))
	ts.w.Frame()
}

// A menu nobody has registered a row for doesn't open: a watchlist row's right-click menu. With a row it
// opens at the pointer, 252 wide, and the row's Act has the row's symbol and its list (measurements 6.2).
func TestAMenuWithoutRowsDoesntOpen(t *testing.T) {
	ts := openTestShell(t, watchRowsState, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.rightClickWatchRow(1)
	if ts.host.Any() {
		t.Fatal("a right click on a watchlist row opened something with no row registered")
	}
	var got menuCtx
	tryMenuRow(t, MenuWatchlistRow, menuRow{ID: "flag", Order: 10, Group: 1,
		Row: func(_ *Shell, c menuCtx) (kit.MenuItem, bool) {
			return kit.MenuItem{Label: "Flag " + ticker(c.Symbol)}, true
		},
		Act: func(_ *Shell, c menuCtx) { got = c }})
	ts.rightClickWatchRow(1)
	m := &ts.watchlist.rowMenu
	if !m.menu.IsOpen(&ts.host) || !m.menu.Context || m.menu.MinWidth != 252 || !slices.Equal(labelsOf(m.menu.Items), []string{"Flag AAPL"}) {
		t.Fatalf("the row's menu is open %v with %q", m.menu.IsOpen(&ts.host), labelsOf(m.menu.Items))
	}
	if r := m.menu.Rect(); r.Min.X != ts.regions.side.Min.X+60 {
		t.Errorf("the menu is at %v, want at the pointer", r)
	}
	r := m.menu.Rect()
	ts.w.Click(float32(r.Min.X+50), float32(r.Min.Y+16))
	ts.w.Frame()
	if got.Symbol != "US:AAPL" || got.List != "Main" || !slices.Equal(got.Rows, []string{"US:AAPL"}) {
		t.Errorf("the pick had %+v", got)
	}
	// The symbol on the chart is as it was: a right click picks no row.
	if ts.cur().shown.Symbol != "BINANCE:BTCUSDT" {
		t.Errorf("the right click changed the chart to %s", ts.cur().shown.Symbol)
	}
}

// The right-click menus are in the kit's context look with a registered row among their own, and the main
// menu and Manage layouts in the other.
func TestRightClickMenusUseTheContextLook(t *testing.T) {
	for _, m := range []MenuID{MenuChart, MenuPriceScale, MenuDrawing, MenuLegendStudy, MenuMain, MenuLayouts, MenuWatchlistList, MenuPositionTool} {
		tryMenuRow(t, m, labelled("new-"+string(m), 5, 99, nil))
	}
	ts := openTestShell(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	has := func(m *kit.Menu, id MenuID, context bool) {
		t.Helper()
		if !m.IsOpen(&ts.host) {
			t.Errorf("the %s menu isn't open", id)
			return
		}
		if got := labelsOf(m.Items); !slices.Contains(got, "row new-"+string(id)) {
			t.Errorf("the %s menu has no registered row: %q", id, got)
		}
		if m.Context != context {
			t.Errorf("the %s menu's context look is %v", id, m.Context)
		}
		m.Close(&ts.host)
		ts.w.Frame()
	}
	ts.rightClickChart(0.2, 0.1)
	has(&ts.cmenu.menu, MenuChart, true)
	ts.rightClickPriceAxis()
	has(&ts.cmenu.menu, MenuPriceScale, true)
	ts.openIndicatorMore("x")
	ts.w.Frame()
	has(&ts.cmenu.menu, MenuLegendStudy, true)
	id := *ts.shown.Drawings[0].ID
	ts.openDrawingMenu(id, image.Pt(100, 100))
	ts.w.Frame()
	if got := labelsOf(ts.dmenu.menu.Items); slices.Contains(got, "row new-"+string(MenuPositionTool)) {
		t.Errorf("a drawing that is no position has the position tool's rows: %q", got)
	}
	has(&ts.dmenu.menu, MenuDrawing, true)
	ts.toggleMainMenu()
	ts.w.Frame()
	has(&ts.mainMenu.menu, MenuMain, false)
	ts.toggleWatchMenu()
	ts.w.Frame()
	has(&ts.watchlist.menu, MenuWatchlistList, false)
	press(t, ts.w, "Manage layouts")
	ts.w.Frame()
	has(&ts.book.button.menu, MenuLayouts, false)
}

// Two rows of one table with one id or one order are a mistake of two files: the second isn't added and
// the conflict names both files. No table of the package has one.
func TestRegistriesRefuseDuplicates(t *testing.T) {
	if len(registryConflicts) != 0 {
		t.Fatalf("registered twice:\n%s", strings.Join(registryConflicts, "\n"))
	}
	r := registry[string]{what: "test row"}
	before := len(registryConflicts)
	t.Cleanup(func() { registryConflicts = registryConflicts[:before] })
	r.add("a", 10, "first", 0)
	r.add("a", 20, "same id", 0)
	r.add("b", 10, "same order", 0)
	r.add("c", 30, "fine", 0)
	if got := r.list(); !slices.Equal(got, []string{"first", "fine"}) {
		t.Errorf("the table has %q", got)
	}
	got := registryConflicts[before:]
	if len(got) != 2 {
		t.Fatalf("the conflicts are %q", got)
	}
	for _, c := range got {
		if strings.Count(c, "registry_test.go:") != 2 || !strings.Contains(c, "test row") {
			t.Errorf("a conflict doesn't name both files: %s", c)
		}
	}
}

// A registered section of the Settings dialog comes after the measured ones in its order, is drawn when it
// is selected, and Ok has it write in the dialog's one update. A section whose Shown says no isn't listed.
func TestSettingsSectionsAfterTheMeasuredOnes(t *testing.T) {
	var opened, drawn, applied int
	dirty := false
	sec := func(id, name string, order int, shown bool) settingsSection {
		return settingsSection{ID: id, Name: name, Order: order,
			Shown: func(*Shell) bool { return shown },
			Open:  func(*Shell) { opened++ },
			Layout: func(s *Shell, gtx layout.Context, _ *chartSettingsDialog) layout.Dimensions {
				drawn++
				return s.th.Label(gtx, "rows of "+id, kit.Roomy, s.th.Text)
			},
			Dirty: func(*Shell) bool { return dirty },
			Apply: func(_ *Shell, st *state.State) {
				applied++
				if st.Settings == nil {
					st.Settings = &state.Settings{}
				}
				on := true
				st.Settings.ExtendedHours = &on
			},
		}
	}
	tryRow(t, &settingsSections, "probe", 95, sec("probe", "Probe", 95, true)) // after Data, which the data settings register at 90
	tryRow(t, &settingsSections, "trading", 60, sec("trading", "Trading", 60, true))
	tryRow(t, &settingsSections, "gone", 70, sec("gone", "Gone", 70, false))
	ts := settingsShell(t, "")
	if got, want := ts.chartSettings.tabs.Labels, []string{"Symbol", "Status line", "Canvas", "Trading", "Probe"}; !slices.Equal(got, want) {
		t.Fatalf("the sections are %q, want %q", got, want)
	}
	if opened != 2 || drawn != 0 {
		t.Errorf("opening the dialog opened %d sections and drew %d", opened, drawn)
	}
	ts.section(t, "Probe")
	ts.w.Frame()
	if _, ok := ts.w.Find("rows of probe"); !ok || drawn == 0 {
		t.Fatal("the selected section's rows aren't drawn")
	}
	writes := 0
	cancel := ts.store.Subscribe(func(c state.Change) { writes++ })
	defer cancel()
	dirty = true
	press(t, ts.w, "Ok")
	ts.w.Frame()
	var on *bool
	ts.store.View(func(st *state.State) {
		if st.Settings != nil {
			on = st.Settings.ExtendedHours
		}
	})
	if applied != 2 || writes != 1 || on == nil || !*on {
		t.Errorf("Ok applied %d sections in %d writes, and the state has %v", applied, writes, on)
	}
	// openSettingsOn opens the dialog on a section by its id.
	ts.openSettingsOn("trading")
	ts.w.Frame()
	if _, ok := ts.w.Find("rows of trading"); !ok {
		t.Error("openSettingsOn didn't show the section")
	}
}

// The Indicators dialog's left column is the registered sources: My scripts under PERSONAL and Technicals
// under BUILT-IN, which register themselves, then a test source in its group. Its items are the list while
// it is selected, and a click on one is the source's Add.
func TestPickerSourcesInOrder(t *testing.T) {
	var added []string
	tryRow(t, &pickerSources, "tests", 30, pickerSource{ID: "tests", Name: "Test source", Group: "BUILT-IN", Order: 30,
		Items: func(*Shell) []pickerItem {
			return []pickerItem{{ID: "one", Name: "First item"}, {ID: "two", Name: "Second item"}}
		},
		Add: func(_ *Shell, it pickerItem) { added = append(added, it.ID) }})
	var ids []string
	for _, p := range pickerSources.list() {
		ids = append(ids, p.Group+"/"+p.Name)
	}
	if want := []string{"PERSONAL/My scripts", "PERSONAL/Strategies", "BUILT-IN/Technicals", "BUILT-IN/Test source"}; !slices.Equal(ids, want) {
		t.Fatalf("the sources are %q, want %q", ids, want)
	}
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	scripts, tech, mine := button(t, ts.w, "My scripts"), button(t, ts.w, "Technicals"), button(t, ts.w, "Test source")
	if !(scripts.Min.Y < tech.Min.Y && tech.Max.Y == mine.Min.Y && tech.Min.X == mine.Min.X) {
		t.Errorf("the sources are at %v, %v and %v", scripts, tech, mine)
	}
	press(t, ts.w, "Test source")
	ts.w.Frame()
	if _, ok := ts.w.FindButton("Indicators"); !ok {
		t.Fatal("the header's button is gone")
	}
	row, ok := ts.w.Find("Second item")
	if !ok {
		t.Fatal("the source's items aren't listed")
	}
	if _, ok := ts.w.Find("Profiles"); ok {
		t.Error("the technicals' chips show over another source's list")
	}
	ts.w.Click(float32(row.Min.X+5), float32(row.Min.Y+5))
	ts.w.Frame()
	if !slices.Equal(added, []string{"two"}) {
		t.Errorf("the click added %q", added)
	}
	// A text in the field finds the source's items too, under its name.
	ts.w.Type("first")
	ts.w.Frame()
	if _, ok := ts.w.Find("TEST SOURCE"); !ok {
		t.Error("the search doesn't list the source's match under its name")
	}
	press(t, ts.w, "Technicals")
	ts.w.Frame()
	if _, ok := ts.w.Find("Second item"); ok {
		t.Error("back on Technicals the source's items are still listed")
	}
}

const testStudy = `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[` +
	`{"uid":"k1","id":"test:mine","params":{"n":3}},{"uid":"u1","id":"nokind:x","params":{"a":1}}]}],"active":0,"settings":{"volume":false}}`

// A study whose id starts with a registered prefix is run by its kind on the chart's bars, and never by
// Data.Compute; one with a prefix nobody registered stays an unknown indicator, and stays in the state.
func TestAStudyKindRunsItsStudies(t *testing.T) {
	type call struct {
		id, symbol, tf string
		params         string
		bars           int
		cfg            bool
	}
	calls := make(chan call, 16)
	tryRow(t, &studyKinds, "test:", 990, studyKind{Prefix: "test:",
		Run: func(_ context.Context, cfg *Config, ind state.Indicator, symbol, tf string, bars []series.Candle) (*ta.Result, error) {
			calls <- call{*ind.ID, symbol, tf, string(ind.Params), len(bars), cfg != nil && cfg.Data != nil}
			out := make([]float64, len(bars))
			for i, b := range bars {
				out[i] = b.Close
			}
			return &ta.Result{Series: map[string][]float64{"v": out}}, nil
		},
		Def: func(ind state.Indicator) *ta.Def {
			return &ta.Def{ID: *ind.ID, Name: "Mine", Overlay: true, Outputs: []ta.Output{{Key: "v", Kind: "line", Color: "#ff0000"}}}
		}})
	ts := openTestShell(t, testStudy, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)
	var got call
	select {
	case got = <-calls:
	default:
		t.Fatal("the kind wasn't run")
	}
	if got.id != "test:mine" || got.symbol != "BINANCE:BTCUSDT" || got.tf != "1h" || got.params != `{"n":3}` || got.bars != len(ts.chart.Data().Bars) || !got.cfg {
		t.Errorf("the kind was run with %+v", got)
	}
	for _, c := range ts.data.computes() {
		if strings.Contains(c.ID, ":") {
			t.Errorf("Data.Compute was asked for %s", c.ID)
		}
	}
	var mine, unknown *chart.Study
	for i, st := range ts.chart.Studies() {
		switch st.ID {
		case "k1":
			mine = &ts.chart.Studies()[i]
		case "u1":
			unknown = &ts.chart.Studies()[i]
		}
	}
	if mine == nil || mine.Err != "" || mine.Name != "Mine" {
		t.Errorf("the kind's study on the chart is %+v", mine)
	}
	if unknown != nil && unknown.Err == "" {
		t.Errorf("the study of a prefix nobody registered is %+v, want an unknown indicator", unknown)
	}
	if len(ts.shown.Indicators) != 2 {
		t.Errorf("the state has %d indicators, want both kept", len(ts.shown.Indicators))
	}
	// The kind's own dialog opens in the indicator settings' place when it says so.
	dialogs := 0
	studyKinds.rows[len(studyKinds.rows)-1].v.Dialog = func(_ *Shell, sl *slot, key string) bool {
		dialogs++
		return sl == ts.slot && key == "k1"
	}
	ts.openSettings("k1")
	if dialogs != 1 || ts.settings.open {
		t.Errorf("the kind's dialog was asked %d times and the indicator settings are open %v", dialogs, ts.settings.open)
	}
	if k, ok := studyKindOf("test:other"); !ok || k.Prefix != "test:" {
		t.Error("studyKindOf doesn't find the kind by its prefix")
	}
}

type stepCall struct {
	slot uint64
	bar  series.Candle
}

// tryStepHook registers a replay step hook for the test.
func tryStepHook(t *testing.T, fn func(s *Shell, sl *slot, bar series.Candle)) {
	was := replayStepHooks
	replayStepHooks = append(slices.Clone(was), fn)
	t.Cleanup(func() { replayStepHooks = was })
}

// Each hook is called once for every step and every chart that replays, with the last bar the chart shows:
// in one-chart mode and with all charts, and with an update interval of 15m on a 1h chart four times for
// one bar, its values growing.
func TestReplayStepHooksRun(t *testing.T) {
	var first, second []stepCall
	tryStepHook(t, func(s *Shell, sl *slot, bar series.Candle) {
		if s.slot != sl {
			t.Error("a hook isn't run within its slot")
		}
		first = append(first, stepCall{sl.id, bar})
	})
	tryStepHook(t, func(_ *Shell, sl *slot, bar series.Candle) { second = append(second, stepCall{sl.id, bar}) })
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	if len(first) != 0 {
		t.Fatalf("the start called the hooks %d times", len(first))
	}
	bars := ts.slots[0].chart.Data().Bars
	ts.forward(t)
	if len(first) != 1 || len(second) != 1 || first[0].bar != bars[301] || first[0].slot != ts.slots[0].id {
		t.Fatalf("a step called the hooks %d and %d times with %+v, want once with bar %+v", len(first), len(second), first, bars[301])
	}
	// An update interval shorter than the chart's, 1h steps on a daily chart: the same bar at every step,
	// growing (15m on a 1h chart is the same with other bars).
	day := testStart.Truncate(24 * time.Hour)
	daily := barsOf("1D", 300, day.Add(-24*time.Hour))
	hourly := barsOf("1h", 24*300, testStart.Truncate(time.Hour).Add(-time.Hour))
	ds := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}]}`, func(f *fakeData) {
		f.tfBars["1D"] = daily
		f.older = olderFrom(map[string][]series.Candle{"1D": daily, "1h": hourly})
	})
	ds.startAt(0, 250)
	ds.setReplayStep("1h")
	waitReplay(t, ds)
	first = nil
	for range 4 {
		ds.forward(t)
	}
	if len(first) != 4 {
		t.Fatalf("four 1h steps on the daily chart called the hook %d times", len(first))
	}
	for i, c := range first {
		if c.bar.Time != daily[251].Time {
			t.Errorf("step %d has the bar at %d, want the forming bar at %d", i, c.bar.Time, daily[251].Time)
		}
		if i > 0 && c.bar.Volume <= first[i-1].bar.Volume {
			t.Errorf("step %d: the forming bar's volume went from %v to %v", i, first[i-1].bar.Volume, c.bar.Volume)
		}
	}
	if r, ok := ds.slots[0].chart.Replay(); !ok || r.Forming == nil || *r.Forming != first[3].bar {
		t.Errorf("the fourth step's bar isn't the one the chart shows forming")
	}

	// With all charts replaying, one step calls the hook for each.
	first = nil
	g := replayShell(t, threeCharts, nil)
	g.startAtMoment(t, replayBars()["1h"][300].Time+3600, 0)
	if len(first) != 0 {
		t.Fatalf("the start of all charts called the hook %d times", len(first))
	}
	// Auto steps by the charts' common interval, so a step may end no chart's bar: such a step calls nothing.
	for range 4 {
		if g.forward(t); len(first) > 0 {
			break
		}
	}
	var slots []uint64
	for _, c := range first {
		slots = append(slots, c.slot)
	}
	slices.Sort(slots)
	if len(slots) == 0 || len(slots) > 3 || len(slices.Compact(slices.Clone(slots))) != len(slots) {
		t.Errorf("a step of all charts called the hook for %v", slots)
	}
	if !slices.Contains(slots, g.slots[0].id) {
		t.Errorf("the hourly chart, whose bar the step ended, wasn't told: %v", slots)
	}
}

// A start, a restart, an interval change and a resumed replay are no steps.
func TestAStartIsNoStep(t *testing.T) {
	n := 0
	tryStepHook(t, func(*Shell, *slot, series.Candle) { n++ })
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.startAt(0, 200) // a restart at an earlier moment
	waitReplay(t, ts)
	ts.setTf("4h")
	waitForAll(t, ts)
	waitReplay(t, ts)
	if n != 0 {
		t.Errorf("a start, a restart and an interval change called the hook %d times", n)
	}
	// Hidden and shown again, the replay resumes where it was.
	ts.SetHidden(true)
	ts.SetHidden(false)
	ts.w.Frame()
	waitReplay(t, ts)
	if n != 0 {
		t.Errorf("a resumed replay called the hook %d times", n)
	}
	ts.forward(t)
	if n != 1 {
		t.Errorf("the step after them called the hook %d times", n)
	}
}

// An item in the group right of Settings sits between the Settings button and the sources' dot, and the
// header counts its width: narrower than its content it sheds labels and scrolls by that much more.
// Without one the header is as before.
func TestTheGroupRightOfSettings(t *testing.T) {
	plain := headerShell(t, "")
	settings, most := button(t, plain.w, settingsName), plain.header.most
	plainDot := plain.header.dotRect
	drawn := 0
	tryShellInit(t, "test-trade", func(s *Shell) {
		s.addHeaderItem(headerItem{ID: "trade", Group: afterSettings, Order: 20,
			Width: func(gtx layout.Context, narrow bool) int {
				if narrow {
					return gtx.Dp(40)
				}
				return gtx.Dp(90)
			},
			Layout: func(layout.Context, image.Rectangle, bool) { drawn++ }})
	})
	ts := headerShell(t, "")
	r := ts.headerItemRect("trade")
	if got := button(t, ts.w, settingsName); got != settings.Sub(image.Pt(90, 0)) || r.Min.X != got.Max.X || r.Dx() != 90 || r.Max.X != ts.header.dotRect.Min.X || ts.header.dotRect != plainDot {
		t.Errorf("Settings is at %v (was %v), the item at %v and the dot at %v", got, settings, r, ts.header.dotRect)
	}
	if drawn == 0 {
		t.Error("the item wasn't drawn")
	}
	// A window as wide as the plain header's content: the item's 90 make it narrow, and it scrolls by its 40.
	ts.w.Resize(image.Pt(700, 800))
	ts.w.Frame()
	plain.w.Resize(image.Pt(700, 800))
	plain.w.Frame()
	if got, want := ts.header.most-plain.header.most, 40; got != want && ts.headerItemRect("trade").Dx() != 40 {
		t.Errorf("at 700 the header scrolls %d more than without the item (%d before), want %d; the item is %v", got, most, want, ts.headerItemRect("trade"))
	}
}

// tryShellInit registers a shell init for the test.
func tryShellInit(t testing.TB, id string, fn func(s *Shell)) {
	t.Helper()
	was := slices.Clone(shellInits)
	addShellInit(id, fn)
	t.Cleanup(func() { shellInits = was })
}

// A registered init runs for every shell, after the shell's own and in the order of the ids: each shell
// has the header item and the key.
func TestShellInitsRunPerShell(t *testing.T) {
	var order []string
	keyed := map[*Shell]int{}
	tryShellInit(t, "b-second", func(s *Shell) { order = append(order, "b") })
	tryShellInit(t, "a-first", func(s *Shell) {
		order = append(order, "a")
		if s.picker.dialog.Body == nil {
			t.Error("the init ran before the shell's own")
		}
		s.addHeaderItem(headerItem{ID: "mine", Group: afterSettings, Order: 10,
			Width:  func(gtx layout.Context, _ bool) int { return gtx.Dp(38) },
			Layout: func(layout.Context, image.Rectangle, bool) {}})
		s.addBinding(binding{Name: "J", Mods: key.ModAlt, Do: func() { keyed[s]++ }})
	})
	a := headerShell(t, "")
	b := openShellOn(t, a.store, &memPrefs{}, image.Pt(1280, 800), 1, nil)
	waitForAll(t, b)
	if !slices.Equal(order, []string{"a", "b", "a", "b"}) {
		t.Fatalf("the inits ran as %v", order)
	}
	for _, ts := range []*testShell{a, b} {
		ts.w.Frame()
		if ts.headerItemRect("mine").Empty() {
			t.Error("a shell has no header item")
		}
		ts.w.Press("J", key.ModAlt)
	}
	// What an init started for a shell stops when that shell closes.
	stops := 0
	a.onClose(func() { stops++ })
	a.Close()
	a.Close()
	if stops != 1 {
		t.Errorf("a closer ran %d times", stops)
	}
	if keyed[a.Shell] != 1 || keyed[b.Shell] != 1 {
		t.Errorf("the key ran %d and %d times", keyed[a.Shell], keyed[b.Shell])
	}
}

// A chart that goes with a smaller grid stops what stage 4 keeps for it, its dialogs are closed, and a
// result that comes for it later finds no slot.
func TestASlotThatGoesStopsItsParts(t *testing.T) {
	var closed, dialogs []uint64
	wasC, wasD := slotClosers, slotDialogClosers
	onSlotClose(func(_ *Shell, sl *slot) { closed = append(closed, sl.id) })
	onSlotDialogsClose(func(_ *Shell, sl *slot) { dialogs = append(dialogs, sl.id) })
	t.Cleanup(func() { slotClosers, slotDialogClosers = wasC, wasD })
	ts := gridShell(t, fourCharts)
	last := ts.slots[3]
	stopped := map[string]int{}
	last.alertLines.stop = func() { stopped["alerts"]++ }
	last.orders.stop = func() { stopped["orders"]++ }
	last.strategies.stop = func() { stopped["strategies"]++ }
	last.events.stop = func() { stopped["events"]++ }
	id := last.id
	ts.setGrid("2h")
	waitForAll(t, ts)
	if len(stopped) != 4 || stopped["alerts"] != 1 || stopped["events"] != 1 {
		t.Errorf("the parts stopped: %v", stopped)
	}
	if !slices.Contains(closed, id) || !slices.Contains(dialogs, id) {
		t.Errorf("the closers were told %v and %v, want the slot %d", closed, dialogs, id)
	}
	if ts.slotByID(id) != nil {
		t.Error("a late result still finds the slot")
	}
}

// A feature the binary doesn't wire shows nothing: with Config.Alerts nil a page and a header item that
// ask for alerts aren't there, and with it set they are.
func TestANilFeatureShowsNothing(t *testing.T) {
	var p testPage
	pg := p.page("alerts-test", "Alerts test", 20)
	pg.Shown = (*Shell).hasAlerts
	tryRailPage(t, pg)
	tryShellInit(t, "alerts-test", func(s *Shell) {
		s.addHeaderItem(headerItem{ID: "alert", Group: afterIndicators, Order: 5, Shown: func() bool { return s.hasAlerts() },
			Width:  func(gtx layout.Context, _ bool) int { return gtx.Dp(38) },
			Layout: func(layout.Context, image.Rectangle, bool) {}})
	})
	ts := headerShell(t, "")
	if _, ok := ts.w.FindButton("Alerts test"); ok || !ts.headerItemRect("alert").Empty() {
		t.Error("without Config.Alerts the rail has the button or the header the item")
	}
	if ts.hasTrading() || ts.hasMarket() || ts.hasSources() || ts.hasPTQ() || ts.hasFiles() || ts.hasCustom() || ts.hasImports() {
		t.Error("a feature nobody wired says it is there")
	}
	on := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts = &fakeAlerts{} })
	waitForLoad(t, on.Shell, on.w, on.data)
	on.w.Frame()
	if _, ok := on.w.FindButton("Alerts test"); !ok || on.headerItemRect("alert").Empty() {
		t.Error("with Config.Alerts the rail has no button or the header no item")
	}
}

// In an indicator's pane the chart's menu leaves the alert and order rows out, as the price there is the
// indicator's value: a row registered under one of their ids doesn't bring them back, in whatever order it
// was registered at.
func TestNoTradeRowsInAnIndicatorsPane(t *testing.T) {
	tryMenuRow(t, MenuChart, labelled("alert", 1000, 77, nil))
	tryMenuRow(t, MenuChart, labelled("order", 1001, 77, nil))
	tryMenuRow(t, MenuChart, labelled("mine", 65, 2, nil))
	ts, _ := rsiShell(t, &memPrefs{})
	ts.openChartMenu(chart.DrawingEvent{Label: "55.00", Price: 55, Pane: 1})
	got := ts.chartMenuLabels()
	if slices.Contains(got, "row alert") || slices.Contains(got, "row order") {
		t.Errorf("an indicator pane's menu has the alert or the order row: %q", got)
	}
	if !slices.Contains(got, "row mine") {
		t.Errorf("a row of another id isn't in an indicator pane's menu: %q", got)
	}
}

// A registered row takes the place of one of the menu's placeholder rows only: the ids the menu marks as
// waiting for their pull request. A row with the id of one of the menu's working rows is a conflict, and
// the working row stays.
func TestARowReplacesOnlyAPlaceholder(t *testing.T) {
	before := len(registryConflicts)
	t.Cleanup(func() { registryConflicts = registryConflicts[:before] })
	tryMenuRow(t, MenuChart, labelled("settings", 1000, 77, nil))
	tryMenuRow(t, MenuChart, labelled("copy", 1001, 77, nil))
	ts, _ := rsiShell(t, &memPrefs{})
	ts.rightClickChart(0.2, 0.1)
	got := ts.chartMenuLabels()
	if slices.Contains(got, "row settings") || slices.Contains(got, "row copy") || got[len(got)-1] != "Settings…" || !strings.HasPrefix(got[0], "Copy price") {
		t.Errorf("a registered row replaced a working row: %q", got)
	}
	said := strings.Join(registryConflicts[before:], "\n")
	if !strings.Contains(said, `"settings"`) || !strings.Contains(said, `"copy"`) {
		t.Errorf("the conflicts are %q", said)
	}
}

// A registered row with a switch is toggled like the menu's own: the main menu and Manage layouts tell its
// Act, and the menu stays open.
func TestARegisteredSwitchRowToggles(t *testing.T) {
	on, toggles := false, 0
	sw := func(id string) menuRow {
		return menuRow{ID: id, Order: 65, Group: 2,
			Row: func(*Shell, menuCtx) (kit.MenuItem, bool) {
				return kit.MenuItem{Label: "Switch " + id, Trailing: kit.TrailingSwitch, On: on}, true
			},
			Act: func(*Shell, menuCtx) { on = !on; toggles++ }}
	}
	tryMenuRow(t, MenuMain, sw("main"))
	tryMenuRow(t, MenuLayouts, sw("layouts"))
	ts := headerShell(t, "")
	click := func(m *kit.Menu, label string) {
		t.Helper()
		r, ok := ts.w.Find(label)
		if !ok {
			t.Fatalf("no row %q", label)
		}
		ts.w.Click(float32(r.Min.X+5), float32(r.Min.Y+5))
		ts.w.Frame()
		if !m.IsOpen(&ts.host) {
			t.Errorf("the menu closed at the click on %q", label)
		}
	}
	ts.toggleMainMenu()
	ts.w.Frame()
	click(&ts.mainMenu.menu, "Switch main")
	if toggles != 1 || !on {
		t.Fatalf("the main menu's switch row ran %d times", toggles)
	}
	ts.mainMenu.menu.Close(&ts.host)
	ts.w.Frame()
	press(t, ts.w, "Manage layouts")
	ts.w.Frame()
	click(&ts.book.button.menu, "Switch layouts")
	if toggles != 2 {
		t.Errorf("Manage layouts' switch row ran %d times in all", toggles)
	}
}

// A position's menu has the position tool's rows at their own orders among the drawing's: a row another
// file registers for every drawing doesn't move where they land.
func TestPositionRowsKeepTheirPlace(t *testing.T) {
	tryMenuRow(t, MenuPositionTool, labelled("limit", 25, 1, nil))
	at := func() int {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
		w := ts.drawingMenuRows("x", false, 0, "long")
		if got := labelsOf(ts.drawingMenuRows("x", false, 0, "trend").items); slices.Contains(got, "row limit") {
			t.Errorf("a Trendline's menu has the position tool's row: %q", got)
		}
		return slices.Index(labelsOf(w.items), "row limit")
	}
	first := at()
	tryMenuRow(t, MenuDrawing, labelled("early", 5, 1, nil))
	if second := at(); first != 2 || second != 3 {
		t.Errorf("the position's row is at %d, and at %d with another drawing row before it, want 2 and 3: right after Remove", first, second)
	}
}

// Of two kinds whose prefixes both fit an id, the one with the longer prefix runs the study, whichever was
// registered first.
func TestTheLongestStudyPrefixWins(t *testing.T) {
	tryRow(t, &studyKinds, "fin:", 970, studyKind{Prefix: "fin:"}) // past the kinds that are registered
	tryRow(t, &studyKinds, "fin:est:", 980, studyKind{Prefix: "fin:est:"})
	if k, ok := studyKindOf("fin:est:eps"); !ok || k.Prefix != "fin:est:" {
		t.Errorf("fin:est:eps goes to %+v", k)
	}
	if k, ok := studyKindOf("fin:revenue"); !ok || k.Prefix != "fin:" {
		t.Errorf("fin:revenue goes to %+v", k)
	}
}
