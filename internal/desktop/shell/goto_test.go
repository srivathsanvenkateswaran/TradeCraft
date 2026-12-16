package shell

import (
	"context"
	"errors"
	"image"
	"math"
	"runtime"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// Go to, tried as a user would: through the bar's button, the keyboard and the dialog's fields
// (measurements file, section 9.2).

// daily is a state whose chart is on 1D, and day0 the day of testStart, where dailyBars end.
const daily = `{"panes":[{"tf":"1D"}]}`

var day0 = time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// goToIsOpen is whether the Go to dialog is on screen: its second tab is.
func (ts *testShell) goToIsOpen() bool {
	_, ok := ts.w.Find("Custom range")
	return ok
}

// openGoToByKey opens the dialog with ⌥G.
func (ts *testShell) openGoToByKey(t *testing.T) {
	t.Helper()
	ts.w.Press("G", key.ModAlt)
	ts.w.Frame()
	if !ts.goToIsOpen() {
		t.Fatal("⌥G didn't open Go to")
	}
}

// overtype puts text in the place of what the focused field has.
func (ts *testShell) overtype(text string) {
	ts.w.Press("A", key.ModShortcut)
	ts.w.Type(text)
}

// middle is the time of the bar whose centre is nearest the plot's middle, and how far from it that
// centre is, in bars. The window is at 1×.
func (ts *testShell) middle(t *testing.T) (int64, float64) {
	t.Helper()
	// A bar's centre is at its index less a half (scale.View.FloatIndex).
	at := ts.chart.IndexAt(float32(ts.chart.PlotWidth()/2)) + 0.5
	bars := ts.chart.Data().Bars
	i := int(math.Round(at))
	if i < 0 || i >= len(bars) {
		t.Fatalf("the plot's middle is at bar %v of %d", at, len(bars))
	}
	return bars[i].Time, math.Abs(at - float64(i))
}

// wantMiddle fails unless the bar of want is within half a bar of the plot's middle.
func (ts *testShell) wantMiddle(t *testing.T, what string, want time.Time) {
	t.Helper()
	got, off := ts.middle(t)
	if got != want.Unix() || off > 0.5 {
		t.Errorf("%s: the bar in the plot's middle is %s, %.2f bars off; want %s", what, time.Unix(got, 0).UTC().Format("2006-01-02 15:04"), off, want.UTC().Format("2006-01-02 15:04"))
	}
}

// dailyShell is a shell on a daily chart of bars, in UTC, with the bars on screen.
func dailyShell(t *testing.T, bars []series.Candle) *testShell {
	t.Helper()
	return clockShell(t, daily, time.UTC, bars, image.Pt(1280, 800), 1)
}

// The bar has, after its tabs, a line and the Go to button: 4 dp, the line of 1 dp, 4 dp, and a button of
// 38 dp as high as the bar, with tradingview.com's tooltip over it.
func TestGoToButton(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		ts := clockShell(t, hourly, time.UTC, closedBars, image.Pt(int(1280*scale), int(800*scale)), scale)
		px := func(dp int) int { return int(float32(dp) * scale) }
		bar := ts.regions.bottom
		all := button(t, ts.w, "All")
		got := button(t, ts.w, "Go to")
		if want := image.Rect(all.Max.X+px(9), bar.Min.Y+px(1), all.Max.X+px(9+38), bar.Max.Y); got != want {
			t.Errorf("at %v× Go to is at %v, want %v", scale, got, want)
		}
		ts.w.Move(centre(got))
		ts.w.Advance(time.Second)
		tip, ok := findLast(ts.w, "Go to")
		if !ok || tip.Max.Y > got.Min.Y || tip.Max.Y < got.Min.Y-px(12) {
			t.Errorf("at %v× the tooltip is at %v (%v), want just over the button at %v", scale, tip, ok, got)
		}
		// The keys are printed as the system the tests run on prints them: ⌥ and G on a Mac, Alt and G elsewhere.
		for _, k := range goToKeys.Parts(runtime.GOOS) {
			if r, ok := ts.w.Find(k); !ok || r.Min.X < tip.Max.X || r.Max.Y > got.Min.Y {
				t.Errorf("at %v× the tooltip has no key %s after its name", scale, k)
			}
		}
	}
}

// The tabs give way to the Date Range button when they, the line and Go to don't fit beside the clock: a
// bar that would have room for the tabs alone has the button.
func TestGoToCountsInTheBarsWidth(t *testing.T) {
	ts := clockShell(t, hourly, time.UTC, closedBars, image.Pt(1280, 800), 1)
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	tabs := 0
	for _, tab := range rangeTabs {
		tabs += ts.th.Measure(gtx, tab.Label, kit.Roomy).X + 12
	}
	clock := ts.th.MeasureFigures(gtx, "12:00:00 UTC", kit.Roomy) + 12
	clock += ts.th.Measure(gtx, adjName, kit.Roomy).X + 12 // ADJ, after the clock
	tabs += columnWidth()                                  // the drawing column, left of the bar
	// The tabs and the clock, with 4 dp between them, and half of what the line and Go to take.
	ts.w.Resize(image.Pt(8+tabs+4+clock+4+23, 800))
	if _, ok := ts.w.FindButton(moreRangesName); !ok {
		t.Error("a bar without room for Go to shows the tabs")
	}
	if _, ok := ts.w.FindButton("Go to"); ok {
		t.Error("a bar without room for Go to shows it")
	}
	// With the 47 dp they take, all of it shows.
	ts.w.Resize(image.Pt(8+tabs+47+4+clock+4, 800))
	button(t, ts.w, "5Y")
	button(t, ts.w, "Go to")
	// The narrow bar's menu ends with Go to…, which opens the dialog.
	ts.w.Resize(image.Pt(360, 800))
	press(t, ts.w, moreRangesName)
	ts.w.Frame()
	r, ok := ts.w.Find("Go to…")
	if !ok {
		t.Fatal("the Date Range menu has no Go to… row")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	if !ts.goToIsOpen() {
		t.Error("Go to… in the menu didn't open the dialog")
	}
}

// The button and ⌥G open the dialog; Esc, Cancel and a press beside it close it, and that press reaches
// the chart, as on tradingview.com. Under a modal dialog ⌥G does nothing.
func TestGoToOpensAndCloses(t *testing.T) {
	ts := dailyShell(t, stepBars(400, 24*time.Hour, day0))
	press(t, ts.w, "Go to")
	ts.w.Frame()
	if !ts.goToIsOpen() {
		t.Fatal("a click on Go to didn't open the dialog")
	}
	for _, text := range []string{"Go to", "Date", "Custom range", "January 2026", "Cancel"} {
		if _, ok := ts.w.Find(text); !ok {
			t.Errorf("the dialog doesn't say %q", text)
		}
	}
	if ts.host.Modal() {
		t.Error("the dialog is modal")
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Fatal("Esc left the dialog open")
	}
	ts.openGoToByKey(t)
	press(t, ts.w, "Cancel")
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Fatal("Cancel left the dialog open")
	}
	// A drag on the chart beside the dialog closes it and moves the chart.
	ts.openGoToByKey(t)
	offset := ts.chart.RightOffset()
	ts.w.Drag(100, 400, 200, 400, 4)
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Error("a press beside the dialog left it open")
	}
	if ts.chart.RightOffset() == offset {
		t.Error("the drag beside the dialog didn't reach the chart")
	}
	// ⌥G with the dialog open leaves it open; under symbol search it opens nothing.
	ts.openGoToByKey(t)
	ts.w.Press("G", key.ModAlt)
	ts.w.Frame()
	if !ts.goToIsOpen() {
		t.Error("⌥G closed the open dialog")
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	press(t, ts.w, ticker(ts.shown.Symbol))
	ts.w.Press("G", key.ModAlt)
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Error("⌥G opened Go to under symbol search")
	}
}

// A date typed into the field and Enter: that day's bar is in the plot's middle, with the bar spacing
// the chart had, and the dialog is closed. The main button does the same.
func TestGoToDialog(t *testing.T) {
	ts := dailyShell(t, stepBars(400, 24*time.Hour, day0))
	spacing := ts.chart.Spacing()
	ts.openGoToByKey(t)
	ts.overtype("20250728")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Fatal("Enter left the dialog open")
	}
	ts.wantMiddle(t, "2025-07-28 and Enter", date(2025, 7, 28))
	if got := ts.chart.Spacing(); got != spacing {
		t.Errorf("the bar spacing is %v, was %v", got, spacing)
	}
	if n := len(ts.data.calls()); n != 1 {
		t.Errorf("%d loads, want the first one only: the day's bar was there", n)
	}
	// The digits with their dashes typed, and the button.
	ts.openGoToByKey(t)
	ts.overtype("2025-09-15")
	r, ok := ts.w.FindButtonIn("Go to", image.Rectangle{Max: image.Pt(1280, ts.regions.bottom.Min.Y)})
	if !ok {
		t.Fatal("the dialog has no Go to button")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Fatal("the Go to button left the dialog open")
	}
	ts.wantMiddle(t, "2025-09-15 and the button", date(2025, 9, 15))
	// A marked range tab loses its mark: the chart isn't on the range any more.
	press(t, ts.w, "1Y")
	ts.w.Frame()
	if ts.activeRange() != "1Y" {
		t.Fatalf("1Y isn't marked after its click, %q is", ts.activeRange())
	}
	ts.openGoToByKey(t)
	ts.overtype("20251001")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	ts.wantMiddle(t, "2025-10-01 from a marked range", date(2025, 10, 1))
	if got := ts.activeRange(); got != "" {
		t.Errorf("after Go to %q is still marked", got)
	}
}

// A day picked in the calendar is the date that Go to goes to; a click on it doesn't go by itself.
func TestGoToByTheCalendar(t *testing.T) {
	ts := dailyShell(t, stepBars(400, 24*time.Hour, day0))
	ts.openGoToByKey(t)
	press(t, ts.w, "Previous month")
	ts.w.Frame()
	if _, ok := ts.w.Find("December 2025"); !ok {
		t.Fatal("the step back didn't show December 2025")
	}
	offset := ts.chart.RightOffset()
	press(t, ts.w, "Wednesday 17 December 2025")
	ts.w.Frame()
	if !ts.goToIsOpen() || ts.chart.RightOffset() != offset {
		t.Fatal("a click on a day closed the dialog or moved the chart")
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	ts.wantMiddle(t, "17 December picked and Enter", date(2025, 12, 17))
	// A day after today can't be picked.
	ts.openGoToByKey(t)
	press(t, ts.w, "Next month")
	ts.w.Frame()
	press(t, ts.w, "Thursday 8 January 2026")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	ts.wantMiddle(t, "a click on a day after today, and Enter", date(2025, 12, 17))
}

// A date 400 bars before the first one on screen: the chart loads as many bars as reach it, and then
// the date's bar is in the middle.
func TestGoToLoadsOlderBars(t *testing.T) {
	all := stepBars(5000, 24*time.Hour, day0)
	quiet(t)
	ts := openTestShellWith(t, `{"panes":[{"tf":"1D"}],"settings":{"bars":500,"utc":true}}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = func(_ context.Context, _, _ string, limit int) ([]series.Candle, bool, error) {
			return all[len(all)-min(limit, len(all)):], limit >= len(all), nil
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if n := len(ts.chart.Data().Bars); n != 500 {
		t.Fatalf("the chart has %d bars, want the 500 of the settings", n)
	}
	// The zoom and a price scale set by hand stay through the load, as on tradingview.com.
	ts.chart.ZoomAt(600, 2.5)
	ts.chart.SetAutoScale(false)
	ts.w.Frame()
	spacing := ts.chart.Spacing()
	target := day0.AddDate(0, 0, -899)
	ts.openGoToByKey(t)
	ts.overtype(target.Format("20060102"))
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Fatal("Enter left the dialog open")
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	calls := ts.data.calls()
	if len(calls) != 2 || calls[1].Tf != "1D" || calls[1].Limit < 900 || calls[1].Limit > 5000 {
		t.Fatalf("the loads were %+v, want a second one of the daily chart for 900 bars or some more", calls)
	}
	ts.wantMiddle(t, "a date 400 bars before the first loaded", target)
	if got := ts.chart.Spacing(); got != spacing {
		t.Errorf("after the load the bar spacing is %v, was %v", got, spacing)
	}
	if ts.chart.AutoScale() {
		t.Error("after the load auto scale is back on")
	}
}

// A date before the symbol's first bar goes to the first bar, as on tradingview.com, which says nothing
// about it. No bars are asked for when the source has said these are all; when it hasn't, they are asked
// for once.
func TestGoToBeforeTheData(t *testing.T) {
	all := stepBars(400, 24*time.Hour, day0)
	for _, reached := range []bool{true, false} {
		quiet(t)
		ts := openTestShellWith(t, `{"panes":[{"tf":"1D"}],"settings":{"bars":400,"utc":true}}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
			f.answer = func(_ context.Context, _, _ string, limit int) ([]series.Candle, bool, error) {
				return all, reached, nil
			}
		})
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.openGoToByKey(t)
		ts.overtype("20100105")
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		want := 1
		if !reached {
			want = 2
			waitForLoad(t, ts.Shell, ts.w, ts.data)
		}
		ts.w.Frame()
		if n := len(ts.data.calls()); n != want {
			t.Errorf("reached %v: %d loads, want %d", reached, n, want)
		}
		ts.wantMiddle(t, "a date before the first bar", time.Unix(all[0].Time, 0))
		for _, x := range ts.w.Texts() {
			if len(x.Text) > 30 && x.Bounds.Min.Y > ts.regions.header.Max.Y && x.Bounds.Max.Y < ts.regions.bottom.Min.Y && x.Bounds.Max.X < ts.regions.chart.Max.X {
				t.Errorf("reached %v: the window says %q over the chart", reached, x.Text)
			}
		}
		// The same date again asks for nothing more.
		ts.openGoToByKey(t)
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		ts.w.Frame()
		if n := len(ts.data.calls()); n != want {
			t.Errorf("reached %v: the same date again made %d loads, want %d", reached, n, want)
		}
	}
}

// weekdayBars is n daily bars of Mondays to Fridays, the last one on last.
func weekdayBars(n int, last time.Time) []series.Candle {
	bars := make([]series.Candle, n)
	for i, d := n-1, last; i >= 0; d = d.AddDate(0, 0, -1) {
		if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		p := 100 + float64(i%20)
		bars[i] = series.Candle{Time: d.Unix(), Open: p, High: p + 2, Low: p - 2, Close: p + 1, Volume: 10}
		i--
	}
	return bars
}

// A day the market was closed goes to the next bar; a day after the last bar, today's with the market
// not open yet, to the last one.
func TestGoToAClosedDay(t *testing.T) {
	ts := dailyShell(t, weekdayBars(400, date(2026, 1, 2))) // a Friday
	ts.openGoToByKey(t)
	ts.overtype("20251115") // a Saturday
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	ts.wantMiddle(t, "a Saturday", date(2025, 11, 17))
	ts.openGoToByKey(t)
	ts.overtype("20260105") // today, a Monday without a bar yet
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	ts.wantMiddle(t, "today, after the last bar", date(2026, 1, 2))
	if n := len(ts.data.calls()); n != 1 {
		t.Errorf("%d loads, want the first one only", n)
	}
}

// On bars within the day the time field counts, and both fields are read in the time axis's zone: UTC,
// or the local time. The bar that the time is in goes to the middle.
func TestGoToATimeOfDay(t *testing.T) {
	kolkata := time.FixedZone("IST", 5*3600+1800)
	for _, tc := range []struct {
		name  string
		state string
		zone  *time.Location
		want  time.Time
	}{
		{"UTC", `{"panes":[{"tf":"1h"}],"settings":{"utc":true}}`, time.UTC, time.Date(2026, 1, 3, 14, 0, 0, 0, time.UTC)},
		{"local time", `{"panes":[{"tf":"1h"}],"settings":{"utc":false}}`, kolkata, time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC)},
	} {
		ts := clockShell(t, tc.state, tc.zone, closedBars, image.Pt(1280, 800), 1)
		ts.openGoToByKey(t)
		ts.overtype("20260103")
		ts.w.Press(key.NameTab, 0)
		ts.w.Frame()
		ts.overtype("1445")
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		ts.w.Frame()
		if ts.goToIsOpen() {
			t.Fatalf("%s: Enter in the time field left the dialog open", tc.name)
		}
		ts.wantMiddle(t, "2026-01-03 14:45 in "+tc.name, tc.want)
	}
}

// A text that isn't a date leaves the date the dialog had, as on tradingview.com: Enter goes to that
// one. A date after today goes nowhere, and the dialog stays.
func TestGoToBadDate(t *testing.T) {
	ts := dailyShell(t, stepBars(400, 24*time.Hour, day0))
	for _, text := range []string{"2025-13-45", "2025-07-2", "", "abc"} {
		ts.openGoToByKey(t)
		ts.overtype("20250728")
		if text == "" { // an emptied field
			ts.w.Press("A", key.ModShortcut)
			ts.w.Press(key.NameDeleteBackward, 0)
		}
		ts.overtype(text)
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		ts.w.Frame()
		if ts.goToIsOpen() {
			t.Fatalf("%q: Enter left the dialog open", text)
		}
		ts.wantMiddle(t, "after "+text, date(2025, 7, 28))
		ts.chart.ResetView()
		ts.w.Frame()
	}
	offset := ts.chart.RightOffset()
	ts.openGoToByKey(t)
	ts.overtype("20270305")
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	if !ts.goToIsOpen() || ts.chart.RightOffset() != offset {
		t.Errorf("a date after today: the dialog is open %v, the chart's offset %v, was %v", ts.goToIsOpen(), ts.chart.RightOffset(), offset)
	}
}

// The second tab has two dates, and Go to shows the bars between them.
func TestCustomRange(t *testing.T) {
	ts := dailyShell(t, stepBars(400, 24*time.Hour, day0))
	ts.openGoToByKey(t)
	r, _ := ts.w.Find("Custom range")
	ts.w.Click(centre(r))
	ts.w.Frame()
	ts.w.Frame()
	ts.overtype("20250601")
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	ts.overtype("20250831")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Fatal("Enter left the dialog open")
	}
	from, to, ok := ts.chart.VisibleTimes()
	if !ok || from != date(2025, 6, 1).Unix() || to != date(2025, 8, 31).Unix() {
		t.Errorf("the chart shows %s to %s, want 2025-06-01 to 2025-08-31", time.Unix(from, 0).UTC().Format("2006-01-02"), time.Unix(to, 0).UTC().Format("2006-01-02"))
	}
	if n := ts.chart.VisibleBars(); n != 92 {
		t.Errorf("%d bars in view, want the 92 between", n)
	}
	// Opened again, the tab is the one it had, with the range the chart shows.
	ts.openGoToByKey(t)
	if _, ok := ts.w.Find("June 2025"); !ok {
		t.Error("the dialog didn't open on the range's first month")
	}
	// A range that ends before it starts goes nowhere.
	ts.overtype("20250915")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	if !ts.goToIsOpen() {
		t.Error("a range that ends before it starts closed the dialog")
	}
}

// lastInMiddle is whether the chart's last bar, of whatever type it draws, is in the plot's middle: the
// room after it is half the plot's.
func (ts *testShell) lastInMiddle() bool {
	want := (ts.chart.PlotWidth()/2-1)/ts.chart.Spacing() - 0.5
	return math.Abs(ts.chart.RightOffset()-want) < 0.01
}

// On the types that are drawn from prices alone, whose first and last bricks aren't at the times of the
// first and last bars, a date before the data still goes to the first one drawn and today to the last.
func TestGoToOnBricks(t *testing.T) {
	for _, typ := range []string{"renko", "linebreak", "kagi", "pnf"} {
		ts := clockShell(t, `{"panes":[{"tf":"1D","type":"`+typ+`"}]}`, time.UTC, stepBars(400, 24*time.Hour, day0), image.Pt(1280, 800), 1)
		ts.w.Frame()
		ts.openGoToByKey(t)
		ts.overtype("20100105")
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		ts.w.Frame()
		if at := ts.chart.IndexAt(float32(ts.chart.PlotWidth()/2)) + 0.5; math.Abs(at) > 0.01 {
			t.Errorf("%s: a date before the data leaves bar %.2f in the plot's middle, want the first", typ, at)
		}
		ts.openGoToByKey(t)
		ts.overtype("20260105")
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		ts.w.Frame()
		if !ts.lastInMiddle() {
			t.Errorf("%s: today leaves the chart %.2f bars after its last bar, want that bar in the middle", typ, ts.chart.RightOffset())
		}
	}
}

// monthBars is n monthly bars, each at its month's first day, the last one in last's month.
func monthBars(n int, last time.Time) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		d := time.Date(last.Year(), last.Month()-time.Month(n-1-i), 1, 0, 0, 0, 0, time.UTC)
		p := 100 + float64(i%20)
		bars[i] = series.Candle{Time: d.Unix(), Open: p, High: p + 2, Low: p - 2, Close: p + 1, Volume: 10}
	}
	return bars
}

// A month's last day is in that month's bar, whatever the month's length.
func TestGoToOnMonthlyBars(t *testing.T) {
	ts := clockShell(t, `{"panes":[{"tf":"1M"}]}`, time.UTC, monthBars(300, day0), image.Pt(1280, 800), 1)
	for text, want := range map[string]time.Time{
		"20250131": date(2025, 1, 1), "20250731": date(2025, 7, 1), "20250228": date(2025, 2, 1), "20250301": date(2025, 3, 1),
	} {
		ts.openGoToByKey(t)
		ts.overtype(text)
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		ts.w.Frame()
		ts.wantMiddle(t, text, want)
	}
}

// Go to while the chart is loading goes when the bars are there; the dialog doesn't just close. With a
// chart that failed to load there is nowhere to go: the main button is off and the dialog stays.
func TestGoToWhileLoading(t *testing.T) {
	ts := dailyShell(t, stepBars(400, 24*time.Hour, day0))
	gate := make(chan struct{})
	ts.data.mu.Lock()
	ts.data.tfBars = map[string][]series.Candle{"1h": closedBars}
	ts.data.gates = map[string]chan struct{}{"1h": gate}
	ts.data.mu.Unlock()
	ts.store.Update("test", func(st *state.State) { tf := "1h"; st.Panes[0].TF = &tf })
	ts.w.Frame()
	if ts.loads.Pending() == "" {
		t.Fatal("the hourly chart isn't loading")
	}
	ts.openGoToByKey(t)
	ts.overtype("20260103")
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	ts.overtype("1445")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if ts.goToIsOpen() {
		t.Fatal("Enter left the dialog open")
	}
	close(gate)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	ts.wantMiddle(t, "a time asked for while the hourly bars loaded", time.Date(2026, 1, 3, 14, 0, 0, 0, time.UTC))

	// A chart that failed to load.
	quiet(t)
	failed := openTestShellWith(t, daily, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.err = errors.New("no such symbol") })
	waitForLoad(t, failed.Shell, failed.w, failed.data)
	failed.openGoToByKey(t)
	failed.w.Frame()
	failed.w.Press(key.NameReturn, 0)
	failed.w.Frame()
	failed.w.Frame()
	if !failed.goToIsOpen() {
		t.Error("Enter closed the dialog over a chart with nothing to go to")
	}
}

// On daily bars the time is no field: it says 00:00, and a time gone to on an hourly chart before
// doesn't count.
func TestGoToOnDailyBarsHasNoTime(t *testing.T) {
	ts := clockShell(t, `{"panes":[{"tf":"1h"}],"settings":{"utc":true}}`, time.UTC, closedBars, image.Pt(1280, 800), 1)
	ts.openGoToByKey(t)
	if _, ok := ts.w.Find("00:00"); ok {
		t.Error("on hourly bars the time is drawn as a text, not a field")
	}
	ts.overtype("20260103")
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	ts.overtype("1445")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.data.mu.Lock()
	ts.data.tfBars = map[string][]series.Candle{"1D": stepBars(400, 24*time.Hour, day0)}
	ts.data.mu.Unlock()
	ts.store.Update("test", func(st *state.State) { tf := "1D"; st.Panes[0].TF = &tf })
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openGoToByKey(t)
	ts.w.Frame()
	if _, ok := ts.w.Find("00:00"); !ok {
		t.Error("on daily bars the dialog doesn't show 00:00 in place of the time field")
	}
	// Tab from the date goes by the time to the calendar's head: typing there changes no field.
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	ts.wantMiddle(t, "the date of an hourly Go to, on daily bars", date(2026, 1, 3))
}

// Older bars for Go to on Renko, whose bricks are made again on a goroutine: the date waits for them and
// is in view when they are there, with the bar spacing as it was.
func TestGoToLoadsOlderBarsOnRenko(t *testing.T) {
	all := stepBars(5000, 24*time.Hour, day0)
	quiet(t)
	ts := openTestShellWith(t, `{"panes":[{"tf":"1D","type":"renko"}],"settings":{"bars":500,"utc":true}}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = func(_ context.Context, _, _ string, limit int) ([]series.Candle, bool, error) {
			return all[len(all)-min(limit, len(all)):], limit >= len(all), nil
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	spacing := ts.chart.Spacing()
	target := day0.AddDate(0, 0, -899)
	ts.openGoToByKey(t)
	ts.overtype(target.Format("20060102"))
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	for i := 0; ts.chart.RangePending(); i++ {
		if i == 50 {
			t.Fatal("the date still waits for the new bricks")
		}
		select {
		case <-ts.data.woke:
		case <-time.After(100 * time.Millisecond):
		}
		ts.w.Frame()
	}
	ts.w.Frame()
	if n := len(ts.chart.Data().Bars); n < 900 {
		t.Fatalf("the chart has %d bars, want those that reach the date", n)
	}
	from, to, ok := ts.chart.VisibleTimes()
	if !ok || from > target.Unix() || to < target.Unix() || to >= day0.Unix() {
		t.Errorf("the chart shows %s to %s, want the bricks around %s", time.Unix(from, 0).UTC().Format("2006-01-02"), time.Unix(to, 0).UTC().Format("2006-01-02"), target.Format("2006-01-02"))
	}
	if got := ts.chart.Spacing(); got != spacing {
		t.Errorf("the bar spacing is %v, was %v", got, spacing)
	}
}

// Hourly bars that open at half past, as Yahoo's of a US stock do: a time in a bar's first half hour is
// in that bar, not the next, and a time in its second half too.
func TestGoToOnBarsThatOpenAtHalfPast(t *testing.T) {
	bars := stepBars(500, time.Hour, time.Date(2026, 1, 5, 10, 30, 0, 0, time.UTC))
	ts := clockShell(t, `{"panes":[{"tf":"1h"}],"settings":{"utc":true}}`, time.UTC, bars, image.Pt(1280, 800), 1)
	for text, want := range map[string]time.Time{
		"1010": time.Date(2026, 1, 3, 9, 30, 0, 0, time.UTC),
		"0930": time.Date(2026, 1, 3, 9, 30, 0, 0, time.UTC),
		"1029": time.Date(2026, 1, 3, 9, 30, 0, 0, time.UTC),
		"1030": time.Date(2026, 1, 3, 10, 30, 0, 0, time.UTC),
		"1045": time.Date(2026, 1, 3, 10, 30, 0, 0, time.UTC),
	} {
		ts.openGoToByKey(t)
		ts.overtype("20260103")
		ts.w.Press(key.NameTab, 0)
		ts.w.Frame()
		ts.overtype(text)
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		ts.w.Frame()
		ts.wantMiddle(t, "2026-01-03 "+text, want)
	}
}
