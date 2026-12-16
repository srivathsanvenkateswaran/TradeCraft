package shell

import (
	"image"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// hourly is a state whose chart is on 1h, the interval of openBars and closedBars.
const hourly = `{"panes":[{"tf":"1h"}],"settings":{"utc":false}}` // the local time, not the default UTC

// clockShell is a shell whose clock is the window's, in zone, so that Advance moves it; its data answers
// with bars. The clock is asked on the loads' goroutines too, the first one's while the window is still
// being made, so it finds the window through an atomic pointer, and kittest.Window.Now is safe to call
// from any goroutine.
func clockShell(t *testing.T, stateJSON string, zone *time.Location, bars []series.Candle, size image.Point, scale float32) *testShell {
	t.Helper()
	quiet(t)
	var win atomic.Pointer[kittest.Window]
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, size, scale, func(f *fakeData, cfg *Config) {
		f.bars = bars
		cfg.Now = func() time.Time {
			if w := win.Load(); w != nil {
				return w.Now().In(zone)
			}
			return testStart.In(zone)
		}
	})
	win.Store(ts.w)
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

// stateUTC is the zone the state has for the first chart: its own look's utc over settings.utc (H4), "true",
// "false" or "" when neither is there.
func (ts *testShell) stateUTC() string {
	v := ""
	name := map[bool]string{true: "true", false: "false"}
	ts.store.View(func(st *state.State) {
		if st.Settings != nil && st.Settings.UTC != nil {
			v = name[*st.Settings.UTC]
		}
		if ps := layouts.OpenOf(st, "").Panes; len(ps) > 0 && ps[0].Look != nil && ps[0].Look.UTC != nil {
			v = name[*ps[0].Look.UTC]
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
	loads := len(ts.data.calls())
	ts.w.Click(centre(r))
	if m.IsOpen(&ts.host) {
		t.Error("the menu stayed open after a pick")
	}
	if got := ts.stateUTC(); got != "true" {
		t.Errorf("settings.utc is %q, want true", got)
	}
	// The bars on screen move to the zone: nothing is loaded.
	if n := len(ts.data.calls()); n != loads || ts.loads.Pending() != "" {
		t.Errorf("the pick loaded the chart again (%d loads, was %d)", n, loads)
	}
	if got := ts.clockText(t); got != "12:00 UTC" {
		t.Errorf("the clock says %q, want 12:00 UTC", got)
	}
	if shift := ts.chart.Data().Shift; shift != 0 {
		t.Errorf("the chart's times are shifted by %d s, want 0", shift)
	}
	// Back to the local time.
	press(t, ts.w, clockName)
	if !m.Items[0].Checked || m.Items[1].Checked {
		t.Errorf("ticked: UTC %v, local %v; want UTC", m.Items[0].Checked, m.Items[1].Checked)
	}
	r, _ = findIn(ts.w, m.Rect(), "(UTC+5:30) Local time")
	ts.w.Click(centre(r))
	if got := ts.stateUTC(); got != "false" {
		t.Errorf("settings.utc is %q, want false", got)
	}
	if got := ts.clockText(t); got != "17:30 UTC+5:30" {
		t.Errorf("the clock says %q, want 17:30 UTC+5:30", got)
	}
	if shift := ts.chart.Data().Shift; shift != 19800 || len(ts.data.calls()) != loads {
		t.Errorf("back in the local time the shift is %d s after %d more loads, want 19800 and none", shift, len(ts.data.calls())-loads)
	}
	// The row that is ticked already writes nothing.
	saves := ts.stateUTC()
	press(t, ts.w, clockName)
	r, _ = findIn(ts.w, m.Rect(), "(UTC+5:30) Local time")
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

// The bar is under the chart and as wide: 38 dp and a line of 1 dp above them. The drawing column and its
// gap run beside both at the left, the side panel and its rail at the right.
func TestBottomBarLayout(t *testing.T) {
	for _, tc := range []struct {
		scale         float32
		size          image.Point
		chart, bottom image.Rectangle
	}{
		{1, image.Pt(1280, 800), image.Rect(56, 42, 930, 761), image.Rect(56, 761, 930, 800)},
		{2, image.Pt(2560, 1600), image.Rect(112, 84, 1860, 1522), image.Rect(112, 1522, 1860, 1600)},
		// A window of 600 has no side panel: the bar goes to the window's right edge. The column stays (30.8).
		{1, image.Pt(600, 800), image.Rect(56, 42, 600, 761), image.Rect(56, 761, 600, 800)},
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
	if r := ts.regions; !r.chart.Empty() || r.bottom != image.Rect(56, 42, 400, 60) {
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
		// ADJ is the last thing in the bar, its text and 6 dp at each side, and the clock ends where it starts.
		adj := button(t, ts.w, adjName)
		aw := ts.th.Measure(gtx, adjName, kit.Roomy).X + px(12)
		if want := image.Rect(bar.Max.X-px(4)-aw, top, bar.Max.X-px(4), bar.Max.Y); adj != want {
			t.Errorf("at %v× ADJ is at %v, want %v", scale, adj, want)
		}
		clock := button(t, ts.w, clockName)
		w := ts.th.MeasureFigures(gtx, "12:00 UTC", kit.Roomy) + px(12)
		if want := image.Rect(adj.Min.X-w, top, adj.Min.X, bar.Max.Y); clock != want {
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

// In a bar too narrow for the tabs, Go to and the clock, the tabs are one button, "Date Range", whose menu
// has a row for each range in the tooltips' words, a line and "Go to…", as on tradingview.com.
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
	if clock := button(t, ts.w, clockName); clock.Max.X != button(t, ts.w, adjName).Min.X || clock.Min.X < more.Max.X {
		t.Errorf("the clock is at %v, the button at %v", clock, more)
	}
	press(t, ts.w, moreRangesName)
	m := &ts.bottom.rangeMenu
	if !m.IsOpen(&ts.host) {
		t.Fatal("a click on Date Range didn't open its menu")
	}
	if len(m.Items) != len(rangeTabs)+2 {
		t.Fatalf("the menu has %d rows, want %d, a line and Go to", len(m.Items), len(rangeTabs))
	}
	if line, last := m.Items[len(rangeTabs)], m.Items[len(rangeTabs)+1]; !reflect.DeepEqual(line, kit.MenuItem{}) || last.Label != "Go to…" {
		t.Errorf("after the ranges the menu has %+v and %+v, want a line and Go to…", line, last)
	}
	if _, ok := ts.w.FindButton("Go to"); ok {
		t.Error("the narrow bar has the Go to button")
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

// The zone menu by the keyboard: Tab reaches the clock, Enter opens its menu, Down and Enter pick a row,
// and the clock has the focus again.
func TestClockMenuByKeyboard(t *testing.T) {
	ist := time.FixedZone("", 5*3600+1800)
	ts := clockShell(t, hourly, ist, closedBars, image.Pt(300, 800), 1)
	for i := 0; i < 60 && !ts.bottom.clock.Focused(); i++ {
		ts.w.Press(key.NameTab, 0)
	}
	if !ts.bottom.clock.Focused() {
		t.Fatal("Tab didn't reach the clock")
	}
	ts.w.Press(key.NameReturn, 0)
	m := &ts.bottom.zoneMenu
	if !m.IsOpen(&ts.host) {
		t.Fatal("Enter on the clock didn't open its menu")
	}
	ts.w.Press(key.NameDownArrow, 0) // UTC, the first row
	ts.w.Press(key.NameReturn, 0)
	if m.IsOpen(&ts.host) || ts.stateUTC() != "true" {
		t.Errorf("after Down and Enter the menu is open: %v, settings.utc is %q", m.IsOpen(&ts.host), ts.stateUTC())
	}
	ts.w.Frame()
	if !ts.bottom.clock.Focused() {
		t.Error("the clock lost the focus when its menu closed")
	}
	if got := ts.clockText(t); got != "12:00 UTC" {
		t.Errorf("the clock says %q, want 12:00 UTC", got)
	}
	// Down twice is the local time's row; Esc instead leaves the zone.
	ts.w.Press(key.NameReturn, 0)
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Press(key.NameEscape, 0)
	if m.IsOpen(&ts.host) || ts.stateUTC() != "true" {
		t.Error("Esc picked a row or left the menu open")
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Press(key.NameReturn, 0)
	if ts.stateUTC() != "false" {
		t.Errorf("after the second row settings.utc is %q, want false", ts.stateUTC())
	}
}

// A pick in the zone menu moves the bars' times and leaves the chart where the user put it: the view, a
// price scale kept by hand and a range's mark, as on tradingview.com.
func TestAZonePickKeepsTheView(t *testing.T) {
	ist := time.FixedZone("", 5*3600+1800)
	pick := func(ts *testShell, row string) {
		t.Helper()
		press(t, ts.w, clockName)
		r, ok := findIn(ts.w, ts.bottom.zoneMenu.Rect(), row)
		if !ok {
			t.Fatalf("the zone menu has no row %q", row)
		}
		ts.w.Click(centre(r))
		ts.w.Frame()
	}
	ts := clockShell(t, hourly, ist, closedBars, image.Pt(1280, 800), 1)
	ts.w.Drag(400, 300, 520, 300, 4)
	ts.w.Scroll(400, 300, 0, -120)
	ts.chart.SetAutoScale(false)
	ts.w.Frame()
	spacing, offset, loads := ts.chart.Spacing(), ts.chart.RightOffset(), len(ts.data.calls())
	pick(ts, "UTC")
	if ts.chart.Spacing() != spacing || ts.chart.RightOffset() != offset {
		t.Errorf("the view moved: spacing %v and offset %v, were %v and %v", ts.chart.Spacing(), ts.chart.RightOffset(), spacing, offset)
	}
	if ts.chart.AutoScale() {
		t.Error("auto scale came back on")
	}
	if n := len(ts.data.calls()); n != loads || ts.chart.Data().Shift != 0 {
		t.Errorf("%d more loads, shift %d; want none and 0", n-loads, ts.chart.Data().Shift)
	}

	// A marked range stays marked, on the bars it showed.
	ts = clockShell(t, hourly, ist, stepBars(3000, time.Hour, testStart.Add(-2*time.Hour)), image.Pt(1280, 800), 1)
	press(t, ts.w, "3M")
	ts.w.Frame()
	if got := ts.activeRange(); got != "3M" {
		t.Fatalf("the marked tab is %q, want 3M", got)
	}
	bars := ts.chart.VisibleBars()
	pick(ts, "UTC")
	if got := ts.activeRange(); got != "3M" || ts.chart.VisibleBars() != bars {
		t.Errorf("after the pick %q is marked with %d bars in view, want 3M with %d", got, ts.chart.VisibleBars(), bars)
	}
}

// The tabs give way to the Date Range button by the clock's width with seconds, whether it shows them or
// not: a bar where the tabs and Go to fit beside 12:00 UTC and not beside 12:00:00 UTC has the button in
// both states. The width they need is the tabs', the line's with 4 dp at each side and Go to's 38 dp.
func TestTheBarKeepsItsFormWhenTheChartGoesLive(t *testing.T) {
	ts := clockShell(t, hourly, time.UTC, closedBars, image.Pt(1280, 800), 1)
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	width := 8 + (4 + 1 + 4 + 38) + 4 + 4 + ts.th.MeasureFigures(gtx, "12:00:00 UTC", kit.Roomy) + 12
	for _, tab := range rangeTabs {
		width += ts.th.Measure(gtx, tab.Label, kit.Roomy).X + 12
	}
	if short := ts.th.MeasureFigures(gtx, "12:00 UTC", kit.Roomy); ts.th.MeasureFigures(gtx, "12:00:00 UTC", kit.Roomy)-short < 8 {
		t.Fatal("the clock with seconds is hardly wider: the test shows nothing")
	}
	// Three dp too narrow for the tabs beside the clock with seconds and ADJ. Under 601 dp the window has no
	// rail; the drawing column is left of the bar.
	width += columnWidth() + ts.th.Measure(gtx, adjName, kit.Roomy).X + 12
	ts.w.Resize(image.Pt(width-3, 800))
	if _, ok := ts.w.FindButton(moreRangesName); !ok {
		t.Error("with the clock in minutes the tabs show, in a bar that is too narrow for them with seconds")
	}
	feeds := ts.data.liveFeeds()
	feeds[len(feeds)-1].out(live.Update{State: live.Streaming})
	ts.w.Frame()
	if got := ts.clockText(t); strings.Count(got, ":") != 2 {
		t.Fatalf("the clock says %q, want seconds", got)
	}
	if _, ok := ts.w.FindButton(moreRangesName); !ok {
		t.Error("with the clock in seconds the tabs show")
	}
	// One dp more than they need, and the tabs show in both states.
	ts.w.Resize(image.Pt(width+1, 800))
	if _, ok := ts.w.FindButton("5Y"); !ok {
		t.Error("the tabs don't show in a bar that has room for them beside the clock with seconds")
	}
	feeds[len(feeds)-1].out(live.Update{State: live.Polling})
	ts.w.Frame()
	if _, ok := ts.w.FindButton("5Y"); !ok {
		t.Error("the tabs don't show with the clock in minutes")
	}
}

// In a narrow bar the menu's row of the marked range is the picked one.
func TestTheRangesMenuShowsTheMark(t *testing.T) {
	weekly := stepBars(400, 7*24*time.Hour, testMonday)
	ts := clockShell(t, "", time.UTC, weekly, image.Pt(360, 800), 1)
	press(t, ts.w, moreRangesName)
	m := &ts.bottom.rangeMenu
	for i, it := range m.Items {
		if it.Picked {
			t.Errorf("row %d is picked before any range was chosen", i)
		}
	}
	r, _ := findIn(ts.w, m.Rect(), "5 years in 1 week intervals")
	ts.w.Click(centre(r))
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, moreRangesName)
	for i, it := range m.Items {
		if want := it.Label == "5 years in 1 week intervals"; it.Picked != want {
			t.Errorf("row %d (%s) picked: %v, want %v", i, it.Label, it.Picked, want)
		}
	}
	// The mark goes with a pan, and the row with it.
	ts.w.Press(key.NameEscape, 0)
	ts.w.Drag(100, 300, 160, 300, 4)
	press(t, ts.w, moreRangesName)
	for i, it := range m.Items {
		if it.Picked {
			t.Errorf("row %d is still picked after a pan", i)
		}
	}
}

// The indicators are computed on the bars' own times (UTC), so another zone, from the clock's menu or a
// daylight saving change, moves the shown times only: no load, no new run of the indicators, and their
// lines, markers and session profile stay on the chart as they were.
func TestTheIndicatorsFollowTheZone(t *testing.T) {
	quiet(t)
	zone := time.FixedZone("", -5*3600)
	ts := openTestShellWith(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"f1","id":"fractals","params":{}},`+
		`{"uid":"v1","id":"svp","params":{}}]}],"settings":{"volume":false,"utc":false}}`,
		&memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
			cfg.Now = func() time.Time { return testStart.In(zone) }
		})
	waitForStudies(t, ts)
	if shift := ts.chart.Data().Shift; shift != -5*3600 {
		t.Fatalf("the chart's shift is %d, want -18000", shift)
	}
	before := func() (gen uint64, loads, runs int, studies []chart.Study) {
		return ts.chart.Generation(), len(ts.data.calls()), len(ts.data.computes()), ts.chart.Studies()
	}
	check := func(how string, gen uint64, loads, runs int, studies []chart.Study) {
		t.Helper()
		waitForStudies(t, ts)
		if g := ts.chart.Generation(); g != gen {
			t.Errorf("%s: the chart's Generation went from %d to %d", how, gen, g)
		}
		if n := len(ts.data.calls()); n != loads {
			t.Errorf("%s: %d more loads", how, n-loads)
		}
		if n := len(ts.data.computes()); n != runs {
			t.Errorf("%s: the indicators were computed %d more times", how, n-runs)
		}
		now := ts.chart.Studies()
		if len(now) != len(studies) {
			t.Fatalf("%s: %d studies, were %d", how, len(now), len(studies))
		}
		for i := range now {
			s, was := now[i], studies[i]
			if s.Pending || len(s.Markers) != len(was.Markers) || (s.Profile == nil) != (was.Profile == nil) ||
				len(s.Series) != len(was.Series) || (len(s.Series) > 0 && &s.Series[0].Values[0] != &was.Series[0].Values[0]) {
				t.Errorf("%s: %s is pending %v with %d markers, was %d", how, s.ID, s.Pending, len(s.Markers), len(was.Markers))
			}
		}
	}
	if s := ts.chart.Studies(); len(s) != 3 || len(s[1].Markers) == 0 || s[2].Profile == nil {
		t.Fatalf("the studies are %v; want an EMA, fractals with markers and a session profile", studyNames(ts.chart))
	}

	// The clock's menu: UTC.
	gen, loads, runs, studies := before()
	ts.setUTC(true)
	ts.w.Frame()
	if shift := ts.chart.Data().Shift; shift != 0 {
		t.Errorf("in UTC the chart's shift is %d", shift)
	}
	check("UTC", gen, loads, runs, studies)

	// Back to the local time, and then daylight saving moves the local offset.
	gen, loads, runs, studies = before()
	ts.setUTC(false)
	ts.w.Frame()
	zone = time.FixedZone("", -4*3600)
	ts.w.Frame()
	if shift := ts.chart.Data().Shift; shift != -4*3600 {
		t.Errorf("after the change the chart's shift is %d, want -14400", shift)
	}
	check("daylight saving", gen, loads, runs, studies)
}
