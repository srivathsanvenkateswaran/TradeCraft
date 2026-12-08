package shell

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// hourly is a state whose chart is on 1h, the interval of openBars and closedBars.
const hourly = `{"panes":[{"tf":"1h"}]}`

// clockShell is a shell whose clock is the window's, in zone, so that Advance moves it; its data answers
// with bars.
func clockShell(t *testing.T, stateJSON string, zone *time.Location, bars []series.Candle, size image.Point, scale float32) *testShell {
	t.Helper()
	quiet(t)
	var ts *testShell
	ts = openTestShellWith(t, stateJSON, &memPrefs{}, size, scale, func(f *fakeData, cfg *Config) {
		f.bars = bars
		cfg.Now = func() time.Time {
			if ts == nil || ts.w == nil {
				return testStart.In(zone)
			}
			return ts.w.Now().In(zone)
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForSources(t, ts)
	return ts
}

// clockText is what the clock's button says in the last frame.
func (ts *testShell) clockText(t *testing.T) string {
	t.Helper()
	r := button(t, ts.w, clockName)
	for _, x := range ts.w.Texts() {
		if x.Bounds.In(r) {
			return x.Text
		}
	}
	t.Fatal("the clock has no text")
	return ""
}

// stateUTC is the state's settings.utc: "true", "false" or "" when it isn't there.
func (ts *testShell) stateUTC() string {
	v := ""
	ts.store.View(func(st *state.State) {
		if st.Settings != nil && st.Settings.UTC != nil {
			v = map[bool]string{true: "true", false: "false"}[*st.Settings.UTC]
		}
	})
	return v
}

// The clock is tradingview.com's "04:07:07 UTC" and "09:43:34 UTC+5:30" (measurements file, section 9.1),
// without the seconds while the chart isn't live.
func TestClockFormat(t *testing.T) {
	ist := time.FixedZone("", 5*3600+1800)
	for _, tc := range []struct {
		now     time.Time
		seconds bool
		want    string
	}{
		{time.Date(2026, 1, 5, 11, 21, 3, 0, ist), true, "11:21:03 UTC+5:30"},
		{time.Date(2026, 1, 5, 11, 21, 3, 0, time.UTC), false, "11:21 UTC"},
		{time.Date(2026, 1, 5, 11, 21, 3, 0, ist), false, "11:21 UTC+5:30"},
		{time.Date(2026, 1, 5, 4, 7, 7, 0, time.UTC), true, "04:07:07 UTC"},
		{time.Date(2026, 1, 5, 0, 0, 0, 0, time.FixedZone("", -8*3600)), true, "00:00:00 UTC-8"},
		{time.Date(2026, 1, 5, 23, 59, 59, 0, time.FixedZone("", 13*3600+45*60)), true, "23:59:59 UTC+13:45"},
		{time.Date(2026, 1, 5, 9, 5, 0, 0, time.FixedZone("", -(3*3600+1800))), false, "09:05 UTC-3:30"},
		{time.Date(2026, 1, 5, 9, 5, 0, 0, time.FixedZone("", 3600)), false, "09:05 UTC+1"},
	} {
		if got := clockText(tc.now, tc.seconds); got != tc.want {
			t.Errorf("the clock at %v says %q, want %q", tc.now, got, tc.want)
		}
	}
}

// While the chart is live the clock shows seconds and the bar asks for a frame at the next whole second.
// Otherwise it shows minutes and asks for one at the next whole minute.
func TestClockFrames(t *testing.T) {
	size := image.Pt(1280, 800)
	// The last bar is open: the chart counts down to its close.
	ts := clockShell(t, hourly, time.UTC, openBars, size, 1)
	ts.w.Advance(1300 * time.Millisecond)
	if got := ts.clockText(t); got != "12:00:01 UTC" {
		t.Errorf("with a countdown the clock says %q, want 12:00:01 UTC", got)
	}
	if at, ok := ts.w.Wakeup(); !ok || !at.Equal(testStart.Add(2*time.Second)) {
		t.Errorf("with a countdown the next frame is at %v (%v), want the next whole second", at, ok)
	}

	// Every bar has closed and no feed streams.
	ts = clockShell(t, hourly, time.UTC, closedBars, size, 1)
	if got := ts.clockText(t); got != "12:00 UTC" {
		t.Errorf("with nothing live the clock says %q, want 12:00 UTC", got)
	}
	if at, ok := ts.w.Wakeup(); !ok || !at.Equal(testStart.Add(time.Minute)) {
		t.Errorf("with nothing live the next frame is at %v (%v), want the next whole minute", at, ok)
	}
	frames := ts.w.Frames()
	ts.w.Advance(90*time.Second + 300*time.Millisecond)
	if n := ts.w.Frames() - frames; n != 1 {
		t.Errorf("%d frames in a minute and a half with nothing live, want the minute's one", n)
	}
	if got := ts.clockText(t); got != "12:01 UTC" {
		t.Errorf("a minute later the clock says %q, want 12:01 UTC", got)
	}
	if at, ok := ts.w.Wakeup(); !ok || !at.Equal(testStart.Add(2*time.Minute)) {
		t.Errorf("the next frame is at %v (%v), want the next whole minute", at, ok)
	}

	// A feed that streams makes it live, also when the last bar has closed.
	feeds := ts.data.liveFeeds()
	feeds[len(feeds)-1].out(live.Update{State: live.Streaming})
	ts.w.Frame()
	now := ts.w.Now()
	if got, want := ts.clockText(t), now.Format("15:04:05")+" UTC"; got != want {
		t.Errorf("with a streaming feed the clock says %q, want %q", got, want)
	}
	if at, ok := ts.w.Wakeup(); !ok || !at.Equal(now.Truncate(time.Second).Add(time.Second)) {
		t.Errorf("with a streaming feed the next frame is at %v (%v), want the next whole second", at, ok)
	}
	// Polling isn't streaming.
	feeds[len(feeds)-1].out(live.Update{State: live.Polling})
	ts.w.Frame()
	if got := ts.clockText(t); strings.Count(got, ":") != 1 {
		t.Errorf("with a polling feed the clock says %q, want no seconds", got)
	}
}

// A click on the clock opens a menu of the two time zones the time axis has, the current one ticked.
// Picking UTC writes settings.utc, the clock says UTC and the chart is loaded with unshifted times.
func TestClockMenu(t *testing.T) {
	ist := time.FixedZone("", 5*3600+1800)
	ts := clockShell(t, hourly, ist, closedBars, image.Pt(1280, 800), 1)
	if got := ts.clockText(t); got != "17:30 UTC+5:30" {
		t.Fatalf("the clock says %q, want 17:30 UTC+5:30", got)
	}
	if shift := ts.chart.Data().Shift; shift != 19800 {
		t.Fatalf("the chart's times are shifted by %d s, want 19800", shift)
	}
	press(t, ts.w, clockName)
	m := &ts.bottom.zoneMenu
	if !m.IsOpen(&ts.host) {
		t.Fatal("a click on the clock didn't open its menu")
	}
	if len(m.Items) != 2 || m.Items[0].Label != "UTC" || m.Items[1].Label != "(UTC+5:30) Local time" {
		t.Fatalf("the menu has %+v", m.Items)
	}
	if m.Items[0].Checked || !m.Items[1].Checked {
		t.Errorf("ticked: UTC %v, local %v; want the local time", m.Items[0].Checked, m.Items[1].Checked)
	}
	// It opens over the bar, its left edge in line with the clock's.
	clock := button(t, ts.w, clockName)
	ts.w.Frame()
	if r := m.Rect(); r.Max.Y > clock.Min.Y || r.Max.Y < clock.Min.Y-4 || r.Min.X != clock.Min.X {
		t.Errorf("the menu is at %v, want just over the clock at %v with its left edge", r, clock)
	}
	if !ts.bottom.clock.Open {
		t.Error("the clock isn't drawn as open")
	}
	r, ok := findIn(ts.w, m.Rect(), "UTC")
	if !ok {
		t.Fatal("the menu has no UTC row")
	}
	ts.w.Click(centre(r))
	if m.IsOpen(&ts.host) {
		t.Error("the menu stayed open after a pick")
	}
	if got := ts.stateUTC(); got != "true" {
		t.Errorf("settings.utc is %q, want true", got)
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.clockText(t); got != "12:00 UTC" {
		t.Errorf("the clock says %q, want 12:00 UTC", got)
	}
	if shift := ts.chart.Data().Shift; shift != 0 {
		t.Errorf("the chart's times are shifted by %d s, want 0", shift)
	}
	// Back to the local time, with the keyboard: Down goes to the ticked row first.
	press(t, ts.w, clockName)
	if !m.Items[0].Checked || m.Items[1].Checked {
		t.Errorf("ticked: UTC %v, local %v; want UTC", m.Items[0].Checked, m.Items[1].Checked)
	}
	r, _ = findIn(ts.w, m.Rect(), "(UTC+5:30) Local time")
	ts.w.Click(centre(r))
	if got := ts.stateUTC(); got != "false" {
		t.Errorf("settings.utc is %q, want false", got)
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.clockText(t); got != "17:30 UTC+5:30" {
		t.Errorf("the clock says %q, want 17:30 UTC+5:30", got)
	}
	// The row that is ticked already writes nothing.
	saves := ts.stateUTC()
	press(t, ts.w, clockName)
	r, _ = findIn(ts.w, m.Rect(), "(UTC+5:30) Local time")
	loads := len(ts.data.calls())
	ts.w.Click(centre(r))
	if ts.stateUTC() != saves || len(ts.data.calls()) != loads {
		t.Error("picking the ticked zone wrote the state or loaded the chart")
	}
	// Esc closes it.
	press(t, ts.w, clockName)
	ts.w.Press(key.NameEscape, 0)
	if m.IsOpen(&ts.host) {
		t.Error("Esc left the menu open")
	}
}

// The bar is under the chart and as wide: 38 dp and a line of 1 dp above them. The side panel and its
// rail run beside both.
func TestBottomBarLayout(t *testing.T) {
	for _, tc := range []struct {
		scale         float32
		size          image.Point
		chart, bottom image.Rectangle
	}{
		{1, image.Pt(1280, 800), image.Rect(0, 42, 930, 761), image.Rect(0, 761, 930, 800)},
		{2, image.Pt(2560, 1600), image.Rect(0, 84, 1860, 1522), image.Rect(0, 1522, 1860, 1600)},
		// A window of 600 has no side panel: the bar is as wide as the window.
		{1, image.Pt(600, 800), image.Rect(0, 42, 600, 761), image.Rect(0, 761, 600, 800)},
	} {
		ts := openTestShell(t, "", &memPrefs{}, tc.size, tc.scale)
		r := ts.regions
		if r.chart != tc.chart || r.bottom != tc.bottom {
			t.Errorf("at %v× in %v: the chart is %v and the bar %v, want %v and %v", tc.scale, tc.size, r.chart, r.bottom, tc.chart, tc.bottom)
		}
		if !r.side.Empty() && (r.side.Max.Y != tc.size.Y || r.rail.Max.Y != tc.size.Y) {
			t.Errorf("at %v×: the side panel %v and the rail %v don't reach the window's bottom", tc.scale, r.side, r.rail)
		}
	}
	// A window too low for the bar keeps its rectangle inside the window, and the chart's empty.
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(400, 60), 1)
	if r := ts.regions; !r.chart.Empty() || r.bottom != image.Rect(0, 42, 400, 60) {
		t.Errorf("in a 400 × 60 window the chart is %v and the bar %v", r.chart, r.bottom)
	}
	ts = openTestShell(t, "", &memPrefs{}, image.Pt(400, 30), 1)
	if r := ts.regions; !r.chart.Empty() || !r.bottom.Empty() {
		t.Errorf("in a 400 × 30 window the chart is %v and the bar %v", r.chart, r.bottom)
	}
}

// The buttons' places, as measured on tradingview.com (measurements file, section 9.1): the tabs from 8 dp
// after the bar's left edge, each as wide as its text and 6 dp at either side, touching, 38 dp high; the
// clock ends 4 dp before the bar's right edge.
func TestBottomBarSizes(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		ts := clockShell(t, hourly, time.UTC, closedBars, image.Pt(int(1280*scale), int(800*scale)), scale)
		px := func(dp int) int { return int(float32(dp) * scale) }
		bar := ts.regions.bottom
		top := bar.Min.Y + px(1)
		x := bar.Min.X + px(8)
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
		for _, tab := range rangeTabs {
			r := button(t, ts.w, tab.Label)
			w := ts.th.Measure(gtx, tab.Label, kit.Roomy).X + px(12)
			if want := image.Rect(x, top, x+w, bar.Max.Y); r != want {
				t.Errorf("at %v× the tab %s is at %v, want %v", scale, tab.Label, r, want)
			}
			if r.Dy() != px(38) {
				t.Errorf("at %v× the tab %s is %d px high, want %d", scale, tab.Label, r.Dy(), px(38))
			}
			label, ok := findIn(ts.w, r, tab.Label)
			if !ok {
				t.Errorf("at %v× the tab %s has no text", scale, tab.Label)
			} else if cx := (label.Min.X + label.Max.X) / 2; cx < (r.Min.X+r.Max.X)/2-1 || cx > (r.Min.X+r.Max.X)/2+1 {
				t.Errorf("at %v× the text of %s at %v isn't in the middle of %v", scale, tab.Label, label, r)
			}
			x += w
		}
		clock := button(t, ts.w, clockName)
		w := ts.th.MeasureFigures(gtx, "12:00 UTC", kit.Roomy) + px(12)
		if want := image.Rect(bar.Max.X-px(4)-w, top, bar.Max.X-px(4), bar.Max.Y); clock != want {
			t.Errorf("at %v× the clock is at %v, want %v", scale, clock, want)
		}
		if got := ts.clockText(t); got != "12:00 UTC" {
			t.Errorf("at %v× the clock says %q", scale, got)
		}
	}
}

// Each tab's tooltip is tradingview.com's sentence, over the bar; the clock's is "Timezone".
func TestRangeTooltips(t *testing.T) {
	ts := clockShell(t, hourly, time.UTC, closedBars, image.Pt(1280, 800), 1)
	tips := map[string]string{clockName: "Timezone"}
	names := []string{clockName}
	for _, tab := range rangeTabs {
		tips[tab.Label] = tab.Words
		names = append(names, tab.Label)
	}
	for _, name := range names {
		r := button(t, ts.w, name)
		ts.w.Move(600, 300)
		ts.w.Advance(time.Second)
		ts.w.Move(centre(r))
		if _, ok := ts.w.Find(tips[name]); ok {
			t.Errorf("%s: the tooltip shows before the pointer has rested", name)
		}
		ts.w.Advance(time.Second)
		tip, ok := ts.w.Find(tips[name])
		if !ok {
			t.Errorf("%s: no tooltip %q", name, tips[name])
			continue
		}
		if tip.Max.Y > r.Min.Y || tip.Max.Y < r.Min.Y-12 {
			t.Errorf("%s: the tooltip at %v isn't just over the button at %v", name, tip, r)
		}
	}
}

// In a bar too narrow for the tabs and the clock, the tabs are one button, "Date Range", whose menu has a
// row for each range in the tooltips' words, as on tradingview.com.
func TestBottomBarCollapses(t *testing.T) {
	weekly := stepBars(400, 7*24*time.Hour, testMonday)
	ts := clockShell(t, "", time.UTC, weekly, image.Pt(360, 800), 1)
	if _, ok := ts.w.FindButton("5Y"); ok {
		t.Fatal("a bar of 360 dp shows the tabs")
	}
	more := button(t, ts.w, moreRangesName)
	bar := ts.regions.bottom
	if more.Min.X != bar.Min.X+8 || more.Min.Y != bar.Min.Y+1 || more.Max.Y != bar.Max.Y {
		t.Errorf("the button is at %v in the bar at %v", more, bar)
	}
	if clock := button(t, ts.w, clockName); clock.Max.X != bar.Max.X-4 || clock.Min.X < more.Max.X {
		t.Errorf("the clock is at %v, the button at %v", clock, more)
	}
	press(t, ts.w, moreRangesName)
	m := &ts.bottom.rangeMenu
	if !m.IsOpen(&ts.host) {
		t.Fatal("a click on Date Range didn't open its menu")
	}
	if len(m.Items) != len(rangeTabs) {
		t.Fatalf("the menu has %d rows, want %d", len(m.Items), len(rangeTabs))
	}
	for i, tab := range rangeTabs {
		if m.Items[i].Label != tab.Words {
			t.Errorf("row %d is %q, want %q", i, m.Items[i].Label, tab.Words)
		}
	}
	ts.w.Frame()
	if r := m.Rect(); r.Max.Y > more.Min.Y {
		t.Errorf("the menu at %v isn't over the button at %v", r, more)
	}
	r, ok := findIn(ts.w, m.Rect(), "5 years in 1 week intervals")
	if !ok {
		t.Fatal("no row for 5 years")
	}
	ts.w.Click(centre(r))
	if tf := ts.stateTf(); tf != "1W" {
		t.Fatalf("the state's interval is %q, want 1W", tf)
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if got := ts.activeRange(); got != "5Y" {
		t.Errorf("the marked range is %q, want 5Y", got)
	}
	// Wide enough again, the tabs are back.
	ts.w.Resize(image.Pt(600, 800))
	if _, ok := ts.w.FindButton(moreRangesName); ok {
		t.Error("a bar of 600 dp still has the Date Range button")
	}
	button(t, ts.w, "5Y")
}

// A dialog over the window leaves the bar drawn, its clock going and its buttons without clicks.
func TestBottomBarUnderADialog(t *testing.T) {
	ts := clockShell(t, hourly, time.UTC, closedBars, image.Pt(1280, 800), 1)
	r := button(t, ts.w, "5Y")
	press(t, ts.w, ticker(ts.shown.Symbol)) // symbol search
	if !ts.host.Modal() {
		t.Fatal("symbol search isn't open")
	}
	loads := len(ts.data.calls())
	ts.w.Click(centre(r))
	ts.w.Frame()
	if got := ts.stateTf(); got == "1W" || len(ts.data.calls()) != loads {
		t.Error("a click on a tab under a dialog chose its range")
	}
	// The field's caret blinks sooner than the minute; a minute on, the clock has gone on.
	ts.w.Advance(time.Minute)
	if got := ts.clockText(t); got != "12:01 UTC" {
		t.Errorf("under a dialog the clock says %q a minute later, want 12:01 UTC", got)
	}
}
