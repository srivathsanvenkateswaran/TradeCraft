package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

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
func historyShell(t *testing.T, stateJSON string, size image.Point, answer func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, string, error)) *testShell {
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

// A daily load that brings fewer bars than it asked for has reached the symbol's first bar: the tabs for
// more history go, All goes to the interval of the shortest range that covers it all, and nothing more is
// asked of the data.
func TestAShortDailyLoadTeachesTheHistory(t *testing.T) {
	// 300 daily bars to 5 January 2026: from 12 March 2025.
	daily := stepBars(300, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	ts := historyShell(t, "", image.Pt(1280, 800), func(context.Context, string, string, int) ([]series.Candle, string, error) {
		return daily, "Binance", nil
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

// A load that brings all it asked for hasn't reached the first bar unless it reaches back five years, and
// one within the day says how deep the source is, not how old the symbol. Then one request for 288 weekly
// bars tells, once for a symbol; until it has answered, all nine tabs show.
func TestAProbeFindsTheFirstBar(t *testing.T) {
	gate := make(chan struct{})
	hourly := stepBars(3000, time.Hour, testStart.Add(-30*time.Minute))
	weekly := stepBars(100, 7*24*time.Hour, testMonday) // from February 2024
	old := stepBars(288, 7*24*time.Hour, testMonday)    // all that was asked for: five and a half years
	answer := func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, string, error) {
		if tf != probeTf || limit != probeBars {
			return hourly, "Binance", nil
		}
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, "", ctx.Err()
		}
		if symbol == "BINANCE:OLDUSDT" {
			return old, "Binance", nil
		}
		return weekly, "Binance", nil
	}
	ts := historyShell(t, hourly1h, image.Pt(1280, 800), answer)
	ts.w.Frame()
	if got := ts.shownTabs(); got != allNine {
		t.Errorf("before the probe has answered the tabs are %q, want all nine", got)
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
const hourly1h = `{"panes":[{"tf":"1h"}]}`

// Another symbol ends the probe under way: its answer is for a chart that is gone.
func TestAnotherSymbolEndsTheProbe(t *testing.T) {
	ended := make(chan error, 4)
	hourly := stepBars(3000, time.Hour, testStart.Add(-30*time.Minute))
	answer := func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, string, error) {
		if tf != probeTf || limit != probeBars {
			return hourly, "Binance", nil
		}
		<-ctx.Done()
		ended <- ctx.Err()
		return nil, "", ctx.Err()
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

// Coinbase and Kraken answer with at most 1,500 and 720 daily bars however old the symbol is: a short
// answer of theirs is no first bar, and all nine tabs stay.
func TestASourceWithLittleDepthTeachesNothing(t *testing.T) {
	for _, provider := range []string{"Coinbase", "Kraken"} {
		daily := stepBars(720, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
		weekly := stepBars(103, 7*24*time.Hour, testMonday)
		ts := historyShell(t, "", image.Pt(1280, 800), func(_ context.Context, _, tf string, _ int) ([]series.Candle, string, error) {
			if tf == probeTf {
				return weekly, provider, nil
			}
			return daily, provider, nil
		})
		ts.awaitProbe(t)
		if got := ts.shownTabs(); got != allNine {
			t.Errorf("%s: the tabs are %q, want all nine", provider, got)
		}
		// The symbol isn't asked about again.
		ts.setTf("1h")
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.w.Frame()
		if n := ts.probes(); n != 1 {
			t.Errorf("%s: %d probes, want 1", provider, n)
		}
	}
}

// With the history unknown, All is on 1M and asks for as many bars as a chart can have. The monthly
// load's short answer then tells the history.
func TestAllTeachesTheHistory(t *testing.T) {
	monthly := make([]series.Candle, 20) // from June 2024
	for i := range monthly {
		at := time.Date(2026, time.January-time.Month(len(monthly)-1-i), 1, 0, 0, 0, 0, time.UTC).Unix()
		monthly[i] = series.Candle{Time: at, Open: 5, High: 6, Low: 4, Close: 5, Volume: 1}
	}
	failing := true
	ts := historyShell(t, hourly1h, image.Pt(1280, 800), func(_ context.Context, _, tf string, limit int) ([]series.Candle, string, error) {
		switch {
		case tf == probeTf && limit == probeBars && failing:
			return nil, "", context.DeadlineExceeded // the probe fails: nothing is known
		case tf == "1M":
			return monthly, "Yahoo", nil
		}
		return stepBars(3000, time.Hour, testStart.Add(-30*time.Minute)), "Yahoo", nil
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
	ts.w.Frame()
	if got := ts.shownTabs(); got != "1D 5D 1M 3M 6M YTD 1Y All" {
		t.Errorf("after All's 20 monthly bars the tabs are %q, want all but 5Y", got)
	}
	if got := ts.chart.VisibleBars(); got != 20 {
		t.Errorf("All shows %d bars, want 20", got)
	}
}

// In a narrow bar the menu has the rows of the tabs the history reaches, and All's row says its interval.
func TestTheRangesMenuFollowsTheHistory(t *testing.T) {
	daily := stepBars(300, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	ts := historyShell(t, "", image.Pt(300, 800), func(context.Context, string, string, int) ([]series.Candle, string, error) {
		return daily, "Binance", nil
	})
	press(t, ts.w, moreRangesName)
	var rows []string
	for _, it := range ts.bottom.rangeMenu.Items {
		rows = append(rows, it.Label)
	}
	want := []string{
		"1 day in 1 minute intervals", "5 days in 5 minutes intervals", "1 month in 30 minutes intervals",
		"3 months in 1 hour intervals", "6 months in 2 hours intervals", "Year to day in 1 day intervals",
		"All data in 1 day intervals",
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
