package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/series"
)

// shownTabs is the labels of the range tabs in the last frame, in the table's order.
func (ts *testShell) shownTabs() string {
	var labels []string
	for _, tab := range rangeTabs {
		if _, ok := ts.w.FindButton(tab.Label); ok {
			labels = append(labels, tab.Label)
		}
	}
	return strings.Join(labels, " ")
}

const allNine = "1D 5D 1M 3M 6M YTD 1Y 5Y All"

// The tabs tradingview.com showed on 8 December 2026 for symbols of every age, and the interval its All
// went to (measurements file, section 9.1).
func TestTabsByHistory(t *testing.T) {
	now := time.Date(2026, time.December, 8, 5, 0, 0, 0, time.UTC)
	day := func(y int, m time.Month, d int) int64 { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() }
	for _, tc := range []struct {
		name  string
		first int64
		known bool
		tabs  string
		allTf string
	}{
		{"VXN2027", day(2026, time.October, 29), true, "1D 5D 1M All", "1h"},
		{"BTCUSDH2027", day(2026, time.October, 9), true, "1D 5D 1M All", "1h"},
		{"VXM2027, 77 days", day(2026, time.September, 22), true, "1D 5D 1M All", "1h"},
		{"MBTF2027, 90 days: a day short of 3M and shown", day(2026, time.September, 9), true, "1D 5D 1M 3M All", "2h"},
		{"VXK2027", day(2026, time.August, 27), true, "1D 5D 1M 3M All", "2h"},
		{"VXH2027", day(2026, time.June, 29), true, "1D 5D 1M 3M All", "2h"},
		{"VXG2027: 6M and no YTD", day(2026, time.May, 26), true, "1D 5D 1M 3M 6M All", "1D"},
		{"VXF2027", day(2026, time.April, 20), true, "1D 5D 1M 3M 6M All", "1D"},
		{"INITUSDT", day(2025, time.April, 24), true, "1D 5D 1M 3M 6M YTD 1Y All", "1W"},
		{"WIFUSDT", day(2024, time.March, 5), true, "1D 5D 1M 3M 6M YTD 1Y All", "1W"},
		{"BTCUSDT", day(2017, time.August, 17), true, allNine, "1M"},
		{"AAPL", day(1980, time.December, 12), true, allNine, "1M"},
		{"not known yet", 0, false, allNine, "1M"},
	} {
		h := history{first: tc.first, known: tc.known}
		var labels []string
		for i := range rangeTabs {
			if h.shows(&rangeTabs[i], now) {
				labels = append(labels, rangeTabs[i].Label)
			}
		}
		if got := strings.Join(labels, " "); got != tc.tabs {
			t.Errorf("%s: the tabs are %q, want %q", tc.name, got, tc.tabs)
		}
		if got := h.allTf(now); got != tc.allTf {
			t.Errorf("%s: All is on %s, want %s", tc.name, got, tc.allTf)
		}
	}
}

// historyShell is a shell that learns its symbols' histories, on stateJSON, whose data answers through
// answer. Its first chart is on screen.
func historyShell(t *testing.T, stateJSON string, size image.Point, answer func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error)) *testShell {
	t.Helper()
	quiet(t)
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, size, 1, func(f *fakeData, cfg *Config) {
		f.answer = answer
		cfg.noHistory = false
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts
}

// probes is how many requests for the history's weekly bars the data got.
func (ts *testShell) probes() int {
	n := 0
	for _, c := range ts.data.calls() {
		if c.Tf == probeTf && c.Limit == probeBars {
			n++
		}
	}
	return n
}

// awaitProbe waits until the probe under way has ended and lays out the frame that takes its answer.
func (ts *testShell) awaitProbe(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ts.ranges.hist.probe.Pending() != ""; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the probe didn't end")
		}
	}
	ts.w.Frame()
}

// A load whose source says it reached the symbol's first bar (series.Chart.Reached) tells the history: the
// tabs for more history go, All goes to the interval of the shortest range that covers it all, and nothing more is
// asked of the data.
func TestAShortDailyLoadTeachesTheHistory(t *testing.T) {
	// 300 daily bars to 5 January 2026: from 12 March 2025.
	daily := stepBars(300, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	ts := historyShell(t, "", image.Pt(1280, 800), func(context.Context, string, string, int) ([]series.Candle, bool, error) {
		return daily, true, nil
	})
	if got := ts.shownTabs(); got != "1D 5D 1M 3M 6M YTD All" {
		t.Errorf("the tabs are %q, want those 300 days reach", got)
	}
	if n := ts.probes(); n != 0 || ts.ranges.hist.probe.Pending() != "" {
		t.Errorf("%d probes were sent for a history the load had told", n)
	}
	// All is 1Y's interval, the first range the history doesn't reach, and says so.
	all := button(t, ts.w, "All")
	ts.w.Move(centre(all))
	ts.w.Advance(time.Second)
	if _, ok := ts.w.Find("All data in 1 day intervals"); !ok {
		t.Error("All's tooltip doesn't say 1 day intervals")
	}
	loads := len(ts.data.calls())
	ts.w.Click(centre(all))
	if tf := ts.stateTf(); tf != "" && tf != "1D" {
		t.Errorf("after All the state's interval is %q, want 1D", tf)
	}
	if n := len(ts.data.calls()); n != loads {
		t.Errorf("All on the daily chart that has every bar loaded again (%d loads, was %d)", n, loads)
	}
	if got := ts.chart.VisibleBars(); got != 300 {
		t.Errorf("All shows %d bars, want all 300", got)
	}
	if got := ts.activeRange(); got != "All" {
		t.Errorf("the marked tab is %q, want All", got)
	}
	// The tabs sit side by side without a gap where the hidden ones were.
	ytd, allAt := button(t, ts.w, "YTD"), button(t, ts.w, "All")
	if allAt.Min.X != ytd.Max.X {
		t.Errorf("All at %v doesn't follow YTD at %v", allAt, ytd)
	}
}

// A load that didn't reach the first bar says only that the history is at least as long, which settles it
// when that is five years. Otherwise one request for 288 weekly bars tells, once for a symbol; until it
// has answered, all nine tabs show.
func TestAProbeFindsTheFirstBar(t *testing.T) {
	gate := make(chan struct{})
	hourly := stepBars(3000, time.Hour, testStart.Add(-30*time.Minute))
	weekly := stepBars(100, 7*24*time.Hour, testMonday) // from February 2024
	old := stepBars(288, 7*24*time.Hour, testMonday)    // all that was asked for: five and a half years
	answer := func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
		if tf != probeTf || limit != probeBars {
			return hourly, false, nil
		}
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
		if symbol == "BINANCE:OLDUSDT" {
			return old, false, nil
		}
		return weekly, true, nil
	}
	ts := historyShell(t, hourly1h, image.Pt(1280, 800), answer)
	ts.w.Frame()
	if got := ts.shownTabs(); got != allNine {
		t.Errorf("before the probe has answered the tabs are %q, want all nine", got)
	}
	// The probe asks the data on its own goroutine: wait for the request to arrive.
	for end := time.Now().Add(5 * time.Second); ts.probes() == 0 && time.Now().Before(end); time.Sleep(time.Millisecond) {
	}
	if n := ts.probes(); n != 1 {
		t.Fatalf("%d probes after the first load, want 1", n)
	}
	close(gate)
	ts.awaitProbe(t)
	if got := ts.shownTabs(); got != "1D 5D 1M 3M 6M YTD 1Y All" {
		t.Errorf("after the probe the tabs are %q, want all but 5Y", got)
	}
	// All goes to 5Y's interval and loads the bars since the first one.
	press(t, ts.w, "All")
	if tf := ts.stateTf(); tf != "1W" {
		t.Fatalf("after All the state's interval is %q, want 1W", tf)
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	// Another interval of the same symbol asks nothing more about its history.
	ts.setTf("4h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if n := ts.probes(); n != 1 {
		t.Errorf("%d probes for one symbol, want 1", n)
	}
	if got := ts.shownTabs(); got != "1D 5D 1M 3M 6M YTD 1Y All" {
		t.Errorf("on another interval the tabs are %q", got)
	}
	// A symbol whose probe brings all 288 weeks has every tab.
	ts.setSymbol("BINANCE:OLDUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.awaitProbe(t)
	if got := ts.shownTabs(); got != allNine {
		t.Errorf("for a symbol with five and a half years of weeks the tabs are %q, want all nine", got)
	}
	if n := ts.probes(); n != 2 {
		t.Errorf("%d probes for two symbols, want 2", n)
	}
	// Back on the first symbol, what was learned is still known.
	ts.setSymbol(defaultSymbol)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if got := ts.shownTabs(); got != "1D 5D 1M 3M 6M YTD 1Y All" || ts.probes() != 2 {
		t.Errorf("back on the first symbol the tabs are %q after %d probes", got, ts.probes())
	}
}

// hourly1h is a state whose chart is on 1h.
const hourly1h = `{"panes":[{"tf":"1h"}],"settings":{"utc":false}}` // the local time, not the default UTC

// Another symbol ends the probe under way: its answer is for a chart that is gone.
func TestAnotherSymbolEndsTheProbe(t *testing.T) {
	ended := make(chan error, 4)
	hourly := stepBars(3000, time.Hour, testStart.Add(-30*time.Minute))
	answer := func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
		if tf != probeTf || limit != probeBars {
			return hourly, false, nil
		}
		<-ctx.Done()
		ended <- ctx.Err()
		return nil, false, ctx.Err()
	}
	ts := historyShell(t, hourly1h, image.Pt(1280, 800), answer)
	ts.w.Frame()
	if ts.ranges.hist.probe.Pending() == "" {
		t.Fatal("no probe is under way")
	}
	ts.setSymbol("BINANCE:ETHUSDT")
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the first symbol's probe went on after another symbol was chosen")
	}
	// Closing the shell ends the second symbol's.
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	ts.Close()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the probe went on after the shell was closed")
	}
}

// A source that sends a fixed number of bars at most, as Coinbase's 1,500 and Kraken's 720 daily bars,
// doesn't say that it reached the first bar: its short answers teach nothing, and all nine tabs stay.
func TestAnAnswerThatDidntReachTeachesNothing(t *testing.T) {
	daily := stepBars(720, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	weekly := stepBars(103, 7*24*time.Hour, testMonday)
	ts := historyShell(t, "", image.Pt(1280, 800), func(_ context.Context, _, tf string, _ int) ([]series.Candle, bool, error) {
		if tf == probeTf {
			return weekly, false, nil
		}
		return daily, false, nil
	})
	ts.awaitProbe(t)
	if got := ts.shownTabs(); got != allNine {
		t.Errorf("the tabs are %q, want all nine", got)
	}
	// The symbol isn't asked about again.
	ts.setTf("1h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if n := ts.probes(); n != 1 {
		t.Errorf("%d probes, want 1", n)
	}
}

// Bars within the day tell the history too when their source reached the first bar, and then no probe is
// sent.
func TestAnHourlyLoadThatReachedTeaches(t *testing.T) {
	hourly := stepBars(500, time.Hour, testStart.Add(-30*time.Minute)) // three weeks
	ts := historyShell(t, hourly1h, image.Pt(1280, 800), func(context.Context, string, string, int) ([]series.Candle, bool, error) {
		return hourly, true, nil
	})
	ts.w.Frame()
	// Three weeks reach the year's start, which was four days ago.
	if got := ts.shownTabs(); got != "1D 5D 1M YTD All" {
		t.Errorf("the tabs are %q, want 1D 5D 1M YTD All", got)
	}
	if n := ts.probes(); n != 0 {
		t.Errorf("%d probes for a history the load had told", n)
	}
}

// What is known of a first bar is as fine as the bars it came from: a weekly bar opened up to six days
// before the symbol's first trade and a monthly one up to thirty. The finer knowledge is kept, and a tab
// isn't shown on the strength of a coarse bar's early date.
func TestTheFinerFirstBarIsKept(t *testing.T) {
	ts := historyShell(t, "", image.Pt(1280, 800), func(context.Context, string, string, int) ([]series.Candle, bool, error) {
		return stepBars(3000, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC)), false, nil
	})
	day := func(y int, m time.Month, d int) int64 { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() }
	const sym = "TEST:NEW"
	ts.learn(sym, day(2025, time.October, 6), "1W", true) // the week of the first trade
	ts.learn(sym, day(2025, time.October, 1), "1M", true) // its month: earlier, and coarser
	if h := ts.ranges.hist.of[sym]; h.first != day(2025, time.October, 6) {
		t.Errorf("after a monthly bar the first bar is %v, want the weekly bar's 6 October", time.Unix(h.first, 0).UTC())
	}
	ts.learn(sym, day(2025, time.October, 9), "1D", true) // the day itself: later, and finer
	if h := ts.ranges.hist.of[sym]; h.first != day(2025, time.October, 9) {
		t.Errorf("after a daily bar the first bar is %v, want its 9 October", time.Unix(h.first, 0).UTC())
	}
	ts.learn(sym, day(2025, time.October, 6), "1W", true)
	ts.learn(sym, day(2020, time.January, 1), "1D", false) // a bar the history reaches at least: no first bar
	if h := ts.ranges.hist.of[sym]; h.first != day(2025, time.October, 9) || !h.exact {
		t.Errorf("coarser or weaker knowledge replaced the daily first bar: %+v", h)
	}

	// A finer first bar that is later than the coarser one's bar is a shallower answer (another source,
	// a stand-in, a source that keeps less): the earlier, coarser first bar stays.
	const old = "TEST:OLD"
	ts.learn(old, day(2020, time.March, 2), "1W", true)
	ts.learn(old, day(2024, time.June, 3), "1D", true)
	if h := ts.ranges.hist.of[old]; h.first != day(2020, time.March, 2) {
		t.Errorf("a daily first bar four years after the weekly one replaced it: %v", time.Unix(h.first, 0).UTC())
	}
	ts.learn(old, day(2020, time.March, 4), "1D", true) // within the weekly bar: finer, and kept
	if h := ts.ranges.hist.of[old]; h.first != day(2020, time.March, 4) {
		t.Errorf("a daily first bar within the weekly one's week wasn't kept: %v", time.Unix(h.first, 0).UTC())
	}
	ts.learn(old, day(2023, time.January, 2), "1h", true) // finer again, but years later
	if h := ts.ranges.hist.of[old]; h.first != day(2020, time.March, 4) {
		t.Errorf("an hourly first bar years after the daily one replaced it: %v", time.Unix(h.first, 0).UTC())
	}

	// 3M's start is 5 October for a clock at 5 January. A daily first bar five days after it has the tab,
	// as tradingview.com's edge allows; a weekly bar five days after it may be a first trade eleven days
	// after, and hasn't; a weekly bar on the day after it has.
	now := testStart
	threeM := tabOf(t, "3M")
	for _, tc := range []struct {
		first int64
		tf    string
		shown bool
	}{
		{day(2025, time.October, 10), "1D", true},
		{day(2025, time.October, 10), "1W", false},
		{day(2025, time.October, 6), "1W", true},
		{day(2025, time.October, 5), "1M", true},
		{day(2025, time.October, 6), "1M", false},
	} {
		h := history{first: tc.first, known: true, exact: true, grain: series.MustParseTf(tc.tf).Seconds}
		if got := h.shows(threeM, now); got != tc.shown {
			t.Errorf("a first %s bar of %v shows 3M: %v, want %v", tc.tf, time.Unix(tc.first, 0).UTC().Format("2 Jan"), got, tc.shown)
		}
	}
}

// A bar that the history reaches back to at least, five years or more ago, isn't the first bar: All then
// asks for as many monthly bars as a chart can have, whatever the settings' count is.
func TestAllOnAnOldSymbolAsksForEverything(t *testing.T) {
	old := stepBars(288, 7*24*time.Hour, testMonday)
	ts := historyShell(t, `{"settings":{"bars":200}}`, image.Pt(1280, 800), func(_ context.Context, _, tf string, limit int) ([]series.Candle, bool, error) {
		if tf == probeTf && limit == probeBars {
			return old, false, nil
		}
		return stepBars(200, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC)), false, nil
	})
	ts.awaitProbe(t)
	if h := ts.historyOf(); !h.known || h.exact {
		t.Fatalf("the history is %+v, want known and not exact", h)
	}
	press(t, ts.w, "All")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	calls := ts.data.calls()
	if last := calls[len(calls)-1]; last.Tf != "1M" || last.Limit != series.MaxBars {
		t.Errorf("All asked for %d bars on %s, want %d on 1M", last.Limit, last.Tf, series.MaxBars)
	}
}

// The probe's answer changes the tabs once the narrow bar's menu has closed, not under the pointer.
func TestTheOpenRangesMenuKeepsItsRows(t *testing.T) {
	gate := make(chan struct{})
	hourly := stepBars(3000, time.Hour, testStart.Add(-30*time.Minute))
	weekly := stepBars(100, 7*24*time.Hour, testMonday)
	ts := historyShell(t, hourly1h, image.Pt(300, 800), func(ctx context.Context, _, tf string, limit int) ([]series.Candle, bool, error) {
		if tf != probeTf || limit != probeBars {
			return hourly, false, nil
		}
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
		return weekly, true, nil
	})
	press(t, ts.w, moreRangesName)
	m := &ts.bottom.rangeMenu
	// Nine ranges, a line and Go to.
	if !m.IsOpen(&ts.host) || len(m.Items) != 11 {
		t.Fatalf("the menu is open: %v, with %d rows", m.IsOpen(&ts.host), len(m.Items))
	}
	close(gate)
	ts.awaitProbe(t)
	ts.w.Frame()
	if len(m.Items) != 11 || !m.IsOpen(&ts.host) {
		t.Errorf("the open menu has %d rows after the probe's answer, want its 11", len(m.Items))
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if len(m.Items) != 10 {
		t.Errorf("the closed menu has %d rows, want 10: no 5Y", len(m.Items))
	}
}

// With the history unknown, All is on 1M and asks for as many bars as a chart can have. The monthly
// load reaches the first bar and so tells the history; All then goes on to the interval that fits it, as
// a click on tradingview.com's All would have at once.
func TestAllTeachesTheHistory(t *testing.T) {
	monthly := make([]series.Candle, 20) // from June 2024
	for i := range monthly {
		at := time.Date(2026, time.January-time.Month(len(monthly)-1-i), 1, 0, 0, 0, 0, time.UTC).Unix()
		monthly[i] = series.Candle{Time: at, Open: 5, High: 6, Low: 4, Close: 5, Volume: 1}
	}
	weekly := stepBars(84, 7*24*time.Hour, testMonday)
	ts := historyShell(t, hourly1h, image.Pt(1280, 800), func(_ context.Context, _, tf string, limit int) ([]series.Candle, bool, error) {
		switch {
		case tf == probeTf && limit == probeBars:
			return nil, false, context.DeadlineExceeded // the probe fails: nothing is known
		case tf == "1M":
			return monthly, true, nil
		case tf == "1W":
			return weekly, true, nil
		}
		return stepBars(3000, time.Hour, testStart.Add(-30*time.Minute)), false, nil
	})
	ts.awaitProbe(t)
	if got := ts.shownTabs(); got != allNine {
		t.Fatalf("the tabs are %q, want all nine", got)
	}
	press(t, ts.w, "All")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	calls := ts.data.calls()
	i := slices.IndexFunc(calls, func(c candleCall) bool { return c.Tf == "1M" })
	if i < 0 || calls[i].Limit != series.MaxBars {
		t.Fatalf("All asked %+v, want %d monthly bars", calls, series.MaxBars)
	}
	// 20 months don't reach 5Y: All is 5Y's 1W, and the chart goes there.
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if tf := ts.stateTf(); tf != "1W" {
		t.Errorf("after All the state's interval is %q, want 1W", tf)
	}
	if got := ts.shownTabs(); got != "1D 5D 1M 3M 6M YTD 1Y All" {
		t.Errorf("the tabs are %q, want all but 5Y", got)
	}
	if got := ts.chart.VisibleBars(); got != 84 || ts.activeRange() != "All" {
		t.Errorf("All shows %d bars with %q marked, want 84 weekly bars and All", got, ts.activeRange())
	}
	monthlies, weeklies := 0, 0
	for _, c := range ts.data.calls() {
		switch {
		case c.Tf == "1M":
			monthlies++
		case c.Tf == "1W" && c.Limit != probeBars:
			weeklies++
		}
	}
	if monthlies != 1 || weeklies != 1 {
		t.Errorf("%d monthly and %d weekly loads, want one of each", monthlies, weeklies)
	}
}

// In a narrow bar the menu has the rows of the tabs the history reaches, and All's row says its interval.
func TestTheRangesMenuFollowsTheHistory(t *testing.T) {
	daily := stepBars(300, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	ts := historyShell(t, "", image.Pt(300, 800), func(context.Context, string, string, int) ([]series.Candle, bool, error) {
		return daily, true, nil
	})
	press(t, ts.w, moreRangesName)
	var rows []string
	for _, it := range ts.bottom.rangeMenu.Items {
		rows = append(rows, it.Label)
	}
	want := []string{
		"1 day in 1 minute intervals", "5 days in 5 minutes intervals", "1 month in 30 minutes intervals",
		"3 months in 1 hour intervals", "6 months in 2 hours intervals", "Year to day in 1 day intervals",
		"All data in 1 day intervals", "", "Go to…",
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("the menu's rows are %q, want %q", rows, want)
	}
	r, _ := findIn(ts.w, ts.bottom.rangeMenu.Rect(), "All data in 1 day intervals")
	ts.w.Click(centre(r))
	if got := ts.activeRange(); got != "All" {
		t.Errorf("the marked range is %q, want All", got)
	}
}
