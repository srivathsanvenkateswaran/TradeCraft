package shell

import (
	"errors"
	"image"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// stepBars is n bars step apart whose last one opened at last.
func stepBars(n int, step time.Duration, last time.Time) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		t := last.Add(-time.Duration(n-1-i) * step).Unix()
		p := 100 + float64(i%20)
		bars[i] = series.Candle{Time: t, Open: p, High: p + 2, Low: p - 2, Close: p + 1, Volume: 10}
	}
	return bars
}

// The Monday on or before testStart, where a weekly bar opens.
var testMonday = time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC)

// activeRange is the label of the tab that is marked, or "".
func (ts *testShell) activeRange() string {
	if t := ts.ranges.active; t != nil {
		return t.Label
	}
	return ""
}

// tradingview.com's tabs, in its order, with the interval each one switches to (measurements file,
// section 9.1).
func TestRangeTabsTable(t *testing.T) {
	want := []struct{ label, tf, words string }{
		{"1D", "1m", "1 day in 1 minute intervals"},
		{"5D", "5m", "5 days in 5 minutes intervals"},
		{"1M", "30m", "1 month in 30 minutes intervals"},
		{"3M", "1h", "3 months in 1 hour intervals"},
		{"6M", "2h", "6 months in 2 hours intervals"},
		{"YTD", "1D", "Year to day in 1 day intervals"},
		{"1Y", "1D", "1 year in 1 day intervals"},
		{"5Y", "1W", "5 years in 1 week intervals"},
		{"All", "1M", "All data in 1 month intervals"},
	}
	if len(rangeTabs) != len(want) {
		t.Fatalf("%d tabs, want %d", len(rangeTabs), len(want))
	}
	for i, w := range want {
		tab := rangeTabs[i]
		if tab.Label != w.label || tab.Tf != w.tf || tab.Words != w.words {
			t.Errorf("tab %d is %q on %q, %q; want %q on %q, %q", i, tab.Label, tab.Tf, tab.Words, w.label, w.tf, w.words)
		}
		if tf, err := series.ParseTf(tab.Tf); err != nil || tfOf(tf) != tab.Tf {
			t.Errorf("%s: %q isn't an interval as the state has it: %v", tab.Label, tab.Tf, err)
		}
		if tab.From == nil {
			t.Errorf("%s has no From", tab.Label)
		}
	}
}

func tabOf(t *testing.T, label string) *rangeTab {
	t.Helper()
	for i := range rangeTabs {
		if rangeTabs[i].Label == label {
			return &rangeTabs[i]
		}
	}
	t.Fatalf("there is no tab %q", label)
	return nil
}

// A range starts at midnight of its first day in the clock's time zone, as tradingview.com's do.
func TestRangeFrom(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, ist) }
	for _, tc := range []struct {
		now   time.Time
		label string
		want  time.Time
	}{
		{time.Date(2026, time.December, 8, 9, 37, 12, 0, ist), "1D", at(2026, time.December, 8)},
		{time.Date(2026, time.December, 8, 9, 37, 12, 0, ist), "5D", at(2026, time.December, 4)},
		{time.Date(2026, time.December, 8, 9, 37, 12, 0, ist), "1M", at(2026, time.November, 8)},
		{time.Date(2026, time.December, 8, 9, 37, 12, 0, ist), "3M", at(2026, time.September, 8)},
		{time.Date(2026, time.December, 8, 9, 37, 12, 0, ist), "6M", at(2026, time.June, 8)},
		{time.Date(2026, time.December, 8, 9, 37, 12, 0, ist), "YTD", at(2026, time.January, 1)},
		{time.Date(2026, time.December, 8, 9, 37, 12, 0, ist), "1Y", at(2025, time.December, 8)},
		{time.Date(2026, time.December, 8, 9, 37, 12, 0, ist), "5Y", at(2021, time.December, 8)},
		// A month that is shorter than the day of the month ends the range's first day at its last day.
		{time.Date(2026, time.March, 31, 23, 59, 0, 0, ist), "1M", at(2026, time.February, 28)},
		{time.Date(2024, time.February, 29, 0, 0, 0, 0, ist), "1Y", at(2023, time.February, 28)},
		{time.Date(2026, time.January, 15, 12, 0, 0, 0, ist), "3M", at(2025, time.October, 15)},
		// Just after midnight in the zone, which is still the day before in UTC.
		{time.Date(2026, time.January, 1, 0, 30, 0, 0, ist), "YTD", at(2026, time.January, 1)},
	} {
		if got := tabOf(t, tc.label).From(tc.now); !got.Equal(tc.want) || got.Location() != ist {
			t.Errorf("%s at %v starts %v, want %v", tc.label, tc.now, got, tc.want)
		}
	}
	if got := tabOf(t, "All").From(time.Now()); !got.IsZero() {
		t.Errorf("All starts %v, want the zero time: from the first bar", got)
	}
}

// How many bars a range asks for: the range divided by the interval and a tenth more, the settings' count
// at least and series.MaxBars at most. All asks for as many as there can be.
func TestRangeBars(t *testing.T) {
	now := testStart
	for _, tc := range []struct {
		label       string
		least, want int
	}{
		{"5Y", 200, 288}, // 1,826.5 days of weeks, and a tenth
		{"5Y", 3000, 3000},
		{"1Y", 200, 403},  // 365.5 days
		{"1D", 200, 1584}, // a day of minutes: a market that never closes has that many
		{"5D", 200, 1584},
		{"All", 200, series.MaxBars},
		{"3M", 60000, series.MaxBars},
	} {
		if got := tabOf(t, tc.label).bars(now, tc.least); got != tc.want {
			t.Errorf("%s with %d bars in the settings asks for %d, want %d", tc.label, tc.least, got, tc.want)
		}
	}
}

// Where a range starts among the bars there are.
func TestRangeStart(t *testing.T) {
	utc := func(y int, m time.Month, d, h, min int) int64 {
		return time.Date(y, m, d, h, min, 0, 0, time.UTC).Unix()
	}
	firstShown := func(d *chart.Data, start int64) int64 {
		for _, b := range d.Bars {
			if b.Time >= start {
				return b.Time
			}
		}
		return -1
	}
	now := time.Date(2026, time.December, 8, 4, 7, 0, 0, time.UTC)

	// Weekly bars open on Mondays: five years back from Tuesday 8 December 2026 is Wednesday 8 December
	// 2021, and the range starts with the bar of that week, as tradingview.com's does.
	weekly := &chart.Data{Tf: "1W", Bars: stepBars(400, 7*24*time.Hour, time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC))}
	if got, want := firstShown(weekly, rangeStart(tabOf(t, "5Y"), now, weekly)), utc(2021, time.December, 6, 0, 0); got != want {
		t.Errorf("5Y starts at the bar of %v, want %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	// Daily bars: the bar of the day itself.
	daily := &chart.Data{Tf: "1D", Bars: stepBars(800, 24*time.Hour, time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC))}
	if got, want := firstShown(daily, rangeStart(tabOf(t, "1Y"), now, daily)), utc(2025, time.December, 8, 0, 0); got != want {
		t.Errorf("1Y starts at the bar of %v, want %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	if got, want := firstShown(daily, rangeStart(tabOf(t, "YTD"), now, daily)), utc(2026, time.January, 1, 0, 0); got != want {
		t.Errorf("YTD starts at the bar of %v, want %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	// Daily bars are named by their date whatever the clock's zone is: at 02:00 on 1 January in a zone
	// five and a half hours ahead, the year starts with the bar of 1 January, not with 31 December's.
	ist := time.FixedZone("IST", 5*3600+1800)
	early := time.Date(2026, time.December, 8, 2, 0, 0, 0, ist)
	if got, want := firstShown(daily, rangeStart(tabOf(t, "YTD"), early, daily)), utc(2026, time.January, 1, 0, 0); got != want {
		t.Errorf("YTD in a zone ahead of UTC starts at the bar of %v, want %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	// Intraday bars: from midnight in the clock's zone.
	half := &chart.Data{Tf: "30m", Bars: stepBars(3000, 30*time.Minute, time.Date(2026, time.December, 8, 4, 0, 0, 0, time.UTC))}
	if got, want := firstShown(half, rangeStart(tabOf(t, "1M"), now, half)), utc(2026, time.November, 8, 0, 0); got != want {
		t.Errorf("1M starts at the bar of %v, want %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	shifted := &chart.Data{Tf: "30m", Bars: half.Bars, Shift: scale.Shift(true, early)}
	if got, want := firstShown(shifted, rangeStart(tabOf(t, "1M"), early, shifted)), time.Date(2026, time.November, 8, 0, 0, 0, 0, ist).Unix(); got != want {
		t.Errorf("1M in a zone ahead of UTC starts at the bar of %v, want %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	// All starts at the first bar.
	if got := firstShown(weekly, rangeStart(tabOf(t, "All"), now, weekly)); got != weekly.Bars[0].Time {
		t.Errorf("All starts at %v, not at the first bar", time.Unix(got, 0).UTC())
	}

	// 1D and 5D count days that have bars, as tradingview.com counts trading days. A market open from
	// 14:30 to 21:00 UTC on weekdays, seen on Tuesday morning before it opens: 1D is all of Monday, and 5D
	// starts a week before on Tuesday.
	var session []series.Candle
	for day := time.Date(2026, time.November, 23, 0, 0, 0, 0, time.UTC); !day.After(time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)); day = day.AddDate(0, 0, 1) {
		if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		for m := 14*60 + 30; m < 21*60; m += 5 {
			session = append(session, series.Candle{Time: day.Add(time.Duration(m) * time.Minute).Unix(), Open: 1, High: 1, Low: 1, Close: 1})
		}
	}
	stock := &chart.Data{Tf: "5m", Bars: session}
	if got, want := firstShown(stock, rangeStart(tabOf(t, "1D"), now, stock)), utc(2026, time.December, 7, 14, 30); got != want {
		t.Errorf("1D on a closed market starts at %v, want Monday's open %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	if got, want := firstShown(stock, rangeStart(tabOf(t, "5D"), now, stock)), utc(2026, time.December, 1, 14, 30); got != want {
		t.Errorf("5D starts at %v, want the fifth trading day back, %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	// A market that never closes: 1D is today from midnight.
	always := &chart.Data{Tf: "1m", Bars: stepBars(3000, time.Minute, now)}
	if got, want := firstShown(always, rangeStart(tabOf(t, "1D"), now, always)), utc(2026, time.December, 8, 0, 0); got != want {
		t.Errorf("1D starts at %v, want midnight %v", time.Unix(got, 0).UTC(), time.Unix(want, 0).UTC())
	}
	// Fewer days than the range has: from the first bar.
	short := &chart.Data{Tf: "5m", Bars: session[len(session)-100:]}
	if got := firstShown(short, rangeStart(tabOf(t, "5D"), now, short)); got != short.Bars[0].Time {
		t.Errorf("5D on two days of bars starts at %v, not at the first bar", time.Unix(got, 0).UTC())
	}
}

// rangeShell is a shell on stateJSON whose data answers with bars, with its first chart on screen.
func rangeShell(t *testing.T, stateJSON string, bars []series.Candle) *testShell {
	t.Helper()
	quiet(t)
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.bars = bars })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts
}

// A click on 5Y: the chart goes to weekly bars, loads as many as five years need, and shows the bars since
// five years ago with the tab marked.
func TestClickingARange(t *testing.T) {
	weekly := stepBars(400, 7*24*time.Hour, testMonday)
	ts := rangeShell(t, `{"settings":{"bars":200}}`, weekly)
	press(t, ts.w, "5Y")
	if tf := ts.stateTf(); tf != "1W" {
		t.Fatalf("the state's interval is %q, want 1W", tf)
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	calls := ts.data.calls()
	if last := calls[len(calls)-1]; last.Tf != "1W" || last.Limit < 287 || last.Limit > 300 {
		t.Errorf("the load asked for %d bars on %s, want a few more than 287 on 1W", last.Limit, last.Tf)
	}
	// Five years before Monday 5 January 2026 is Tuesday 5 January 2021, in the week of the 4th.
	first := 0
	for weekly[first].Time < time.Date(2021, time.January, 4, 0, 0, 0, 0, time.UTC).Unix() {
		first++
	}
	if got, want := ts.chart.VisibleBars(), len(weekly)-first; got != want || want < 255 || want > 265 {
		t.Errorf("%d bars in view, want the %d since five years ago", got, want)
	}
	if got, want := ts.chart.RightOffset(), float64(scale.DefaultRightOffset); got != want {
		t.Errorf("the last bar is %v bars from the right edge, want %v", got, want)
	}
	if got := ts.activeRange(); got != "5Y" {
		t.Errorf("the marked tab is %q, want 5Y", got)
	}
	if !ts.bottom.tabs[7].On {
		t.Error("5Y's button isn't drawn as on")
	}
}

// 5Y on a symbol with one year of weekly bars: the chart shows the bars there are, from the first one, and
// says nothing.
func TestARangeLongerThanTheData(t *testing.T) {
	ts := rangeShell(t, "", stepBars(52, 7*24*time.Hour, testMonday))
	press(t, ts.w, "5Y")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.chart.VisibleBars(); got != 52 {
		t.Errorf("%d bars in view, want all 52", got)
	}
	// The first bar is the first thing in the plot: its middle is half a bar from the left edge.
	if lo := ts.chart.IndexAt(0); lo > 0 || lo < -1 {
		t.Errorf("the plot's left edge is at bar %v, want just before the first bar", lo)
	}
	if texts := ts.chartTexts(); len(texts) != 0 {
		t.Errorf("the chart area says %v", texts)
	}
	if title, _, _ := ts.message(); title != "" || ts.loadErr != nil {
		t.Errorf("message %q, error %v", title, ts.loadErr)
	}
	if got := ts.activeRange(); got != "5Y" {
		t.Errorf("the marked tab is %q, want 5Y", got)
	}
}

// 1D while the market is closed today: the last day that has bars, and no message.
func TestOneDayOnAClosedMarket(t *testing.T) {
	// Minute bars of Friday 2 January 2026, 14:30 to 21:00 UTC, and the day before; testStart is Monday noon.
	var bars []series.Candle
	for _, day := range []time.Time{time.Date(2025, time.December, 31, 0, 0, 0, 0, time.UTC), time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)} {
		for m := 14*60 + 30; m < 21*60; m++ {
			bars = append(bars, series.Candle{Time: day.Add(time.Duration(m) * time.Minute).Unix(), Open: 5, High: 6, Low: 4, Close: 5, Volume: 1})
		}
	}
	ts := rangeShell(t, "", bars)
	press(t, ts.w, "1D")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if tf := ts.stateTf(); tf != "1m" {
		t.Fatalf("the state's interval is %q, want 1m", tf)
	}
	if got := ts.chart.VisibleBars(); got != 390 {
		t.Errorf("%d bars in view, want the 390 of the last day with bars", got)
	}
	if texts := ts.chartTexts(); len(texts) != 0 {
		t.Errorf("the chart area says %v", texts)
	}
}

// A tab whose interval the chart has, with enough bars loaded, shows its range without loading again.
func TestARangeOnTheIntervalOnScreen(t *testing.T) {
	daily := stepBars(3000, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	ts := rangeShell(t, "", daily) // the default chart is on 1D with 3,000 bars
	loads := len(ts.data.calls())
	press(t, ts.w, "1Y")
	if n := len(ts.data.calls()); n != loads || ts.loads.Pending() != "" {
		t.Errorf("1Y on a daily chart loaded again: %d loads, was %d", n, loads)
	}
	if got := ts.chart.VisibleBars(); got != 366 { // 5 January 2025 to 5 January 2026, both days
		t.Errorf("1Y shows %d bars, want 366", got)
	}
	if got := ts.activeRange(); got != "1Y" {
		t.Errorf("the marked tab is %q, want 1Y", got)
	}
	press(t, ts.w, "YTD")
	if got := ts.chart.VisibleBars(); got != 5 {
		t.Errorf("YTD shows %d bars, want the year's 5", got)
	}
	if got := ts.activeRange(); got != "YTD" {
		t.Errorf("the marked tab is %q, want YTD", got)
	}
	if n := len(ts.data.calls()); n != loads {
		t.Errorf("YTD loaded again: %d loads, was %d", n, loads)
	}
	// With fewer bars loaded than the range needs, the same interval is loaded again with enough.
	ts = rangeShell(t, `{"settings":{"bars":200}}`, daily)
	press(t, ts.w, "1Y")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	calls := ts.data.calls()
	if last := calls[len(calls)-1]; last.Tf != "1D" || last.Limit != 403 {
		t.Errorf("1Y with 200 bars loaded asked for %d bars on %s, want 403 on 1D", last.Limit, last.Tf)
	}
	if got := ts.chart.VisibleBars(); got != 366 {
		t.Errorf("1Y shows %d bars, want 366", got)
	}
}

// The mark goes when the user moves the chart, picks another interval or another symbol, as on
// tradingview.com. New live bars leave it.
func TestTheRangesMarkGoes(t *testing.T) {
	daily := stepBars(3000, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	marked := func(t *testing.T) *testShell {
		t.Helper()
		ts := rangeShell(t, "", daily)
		press(t, ts.w, "1Y")
		ts.w.Frame()
		if got := ts.activeRange(); got != "1Y" {
			t.Fatalf("the marked tab is %q, want 1Y", got)
		}
		return ts
	}
	x, y := float32(400), float32(300)

	ts := marked(t)
	ts.w.Drag(x, y, x+80, y, 4)
	if got := ts.activeRange(); got != "" {
		t.Errorf("after a pan %q is still marked", got)
	}

	ts = marked(t)
	ts.w.Scroll(x, y, 0, -120)
	if got := ts.activeRange(); got != "" {
		t.Errorf("after a zoom %q is still marked", got)
	}

	ts = marked(t)
	ts.setTf("1h")
	ts.w.Frame()
	if got := ts.activeRange(); got != "" {
		t.Errorf("after another interval %q is still marked", got)
	}

	ts = marked(t)
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.activeRange(); got != "" {
		t.Errorf("after another symbol %q is still marked", got)
	}

	// A new bar from the feed moves the view along with it and leaves the mark.
	ts = marked(t)
	feeds := ts.data.liveFeeds()
	last := daily[len(daily)-1]
	next := last
	next.Time += 86400
	feeds[len(feeds)-1].tick(next)
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.activeRange(); got != "1Y" {
		t.Errorf("after a live bar the marked tab is %q, want 1Y", got)
	}
}

// A range that was clicked and whose bars haven't come yet is dropped when the chart is put on something
// else meanwhile: the bars that then arrive are shown as any others.
func TestAnotherLoadDropsTheWaitingRange(t *testing.T) {
	ts := rangeShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[]}]}`, stepBars(3000, time.Hour, testStart.Add(-30*time.Minute)))
	spacing, offset := ts.chart.Spacing(), ts.chart.RightOffset()
	press(t, ts.w, "5Y")
	ts.setTf("4h")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.activeRange(); got != "" || ts.ranges.pending != nil {
		t.Errorf("after another interval was chosen the tab %q is marked, waiting %v", got, ts.ranges.pending)
	}
	if ts.chart.Spacing() != spacing || ts.chart.RightOffset() != offset {
		t.Errorf("the view has a spacing of %v and an offset of %v, want the %v and %v it had", ts.chart.Spacing(), ts.chart.RightOffset(), spacing, offset)
	}
	// A load that fails drops it too.
	ts = rangeShell(t, "", stepBars(3000, time.Hour, testStart.Add(-30*time.Minute)))
	ts.data.mu.Lock()
	ts.data.err = errors.New("no route to host")
	ts.data.mu.Unlock()
	press(t, ts.w, "5Y")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.activeRange(); got != "" || ts.ranges.pending != nil {
		t.Errorf("after a failed load the tab %q is marked, waiting %v", got, ts.ranges.pending)
	}
}

// A range with none of the bars in it moves nothing and marks nothing: YTD on a symbol whose last bar is
// from last year.
func TestARangeWithoutBarsMarksNothing(t *testing.T) {
	daily := stepBars(3000, 24*time.Hour, time.Date(2025, time.December, 20, 0, 0, 0, 0, time.UTC))
	ts := rangeShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","indicators":[]}]}`, daily)
	spacing, offset := ts.chart.Spacing(), ts.chart.RightOffset()
	press(t, ts.w, "YTD")
	ts.w.Frame()
	if got := ts.activeRange(); got != "" {
		t.Errorf("%q is marked though the chart didn't move", got)
	}
	if ts.chart.Spacing() != spacing || ts.chart.RightOffset() != offset {
		t.Errorf("the view has a spacing of %v and an offset of %v, want the %v and %v it had", ts.chart.Spacing(), ts.chart.RightOffset(), spacing, offset)
	}
	// 1Y has bars and is marked.
	press(t, ts.w, "1Y")
	ts.w.Frame()
	if got := ts.activeRange(); got != "1Y" {
		t.Errorf("the marked tab is %q, want 1Y", got)
	}
}

// The mark goes when the chart gets another size, which the range no longer fills: the window is resized
// or the side panel closed. A range chosen while the window is too small for a plot keeps its mark and is
// shown when there is one.
func TestTheMarkAndTheChartsSize(t *testing.T) {
	daily := stepBars(3000, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	ts := rangeShell(t, "", daily)
	press(t, ts.w, "1Y")
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.activeRange(); got != "1Y" {
		t.Fatalf("the marked tab is %q, want 1Y", got)
	}
	ts.w.Resize(image.Pt(1000, 800))
	if got := ts.activeRange(); got != "" {
		t.Errorf("after the window got narrower %q is still marked", got)
	}
	press(t, ts.w, "1Y")
	ts.w.Frame()
	press(t, ts.w, railName) // closes the side panel: the chart gets wider
	ts.w.Frame()
	if got := ts.activeRange(); got != "" {
		t.Errorf("after the side panel closed %q is still marked", got)
	}

	// Too low for a plot: the range waits, marked, and fills the plot when the window is higher.
	ts = rangeShell(t, "", daily)
	ts.w.Resize(image.Pt(1280, 88))
	if st := ts.chart.Status(); st != chart.TooSmall {
		t.Fatalf("in a window 88 high the chart's status is %v", st)
	}
	ts.showRange(tabOf(t, "1Y"))
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.activeRange(); got != "1Y" {
		t.Errorf("in a window too low for a plot the marked tab is %q, want 1Y", got)
	}
	ts.w.Resize(image.Pt(1280, 800))
	ts.w.Frame()
	if got := ts.activeRange(); got != "1Y" || ts.chart.VisibleBars() != 366 {
		t.Errorf("in the higher window %q is marked with %d bars in view, want 1Y with 366", got, ts.chart.VisibleBars())
	}
}

// A range's first day starts at the time axis's 00:00 also across a change of daylight saving time: the
// axis shows every bar with today's offset, and so the range's midnight is taken with it.
func TestARangeAcrossDaylightSaving(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no time zone data:", err)
	}
	// 20 March 2026 is in daylight time (UTC-4); a month before was standard time (UTC-5).
	now := time.Date(2026, time.March, 20, 10, 0, 0, 0, ny)
	ts := openTestShellWith(t, hourly1h, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.Now = func() time.Time { return now }
	})
	got := tabOf(t, "1M").From(ts.rangeNow())
	if want := time.Date(2026, time.February, 20, 4, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("1M starts %v, want %v: 00:00 on the axis, which has today's offset of four hours", got.UTC(), want)
	}
	// In UTC it is UTC's midnight.
	ts.setUTC(true)
	if got, want := tabOf(t, "1M").From(ts.rangeNow()), time.Date(2026, time.February, 20, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("in UTC 1M starts %v, want %v", got, want)
	}
}

// A change of the chart's height leaves the mark: the range still fills the plot from side to side.
func TestTheMarkAndTheChartsHeight(t *testing.T) {
	daily := stepBars(3000, 24*time.Hour, time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC))
	ts := rangeShell(t, "", daily)
	press(t, ts.w, "1Y")
	ts.w.Frame()
	ts.w.Frame()
	ts.w.Resize(image.Pt(1280, 600))
	ts.w.Frame()
	if got := ts.activeRange(); got != "1Y" || ts.chart.VisibleBars() != 366 {
		t.Errorf("in a lower window %q is marked with %d bars in view, want 1Y with 366", got, ts.chart.VisibleBars())
	}
}
