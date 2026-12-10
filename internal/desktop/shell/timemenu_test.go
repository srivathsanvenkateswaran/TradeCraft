package shell

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
)

// rightClickTimeAxis right-clicks the time axis.
func (ts *testShell) rightClickTimeAxis() image.Point {
	r := ts.regions.chart
	at := image.Pt(r.Min.X+300, r.Max.Y-10)
	ts.w.RightClick(float32(at.X), float32(at.Y))
	ts.w.Frame()
	return at
}

// zoneShell is a 1h chart of BTCUSDT with Trendlines A and B, whose clock is in IST, on the local time.
func zoneShell(t *testing.T) *testShell {
	t.Helper()
	ist := time.FixedZone("IST", 5*3600+1800)
	local := strings.Replace(drawingsState(), `"active":0,`, `"active":0,"settings":{"utc":false},`, 1)
	ts := clockShell(t, local, ist, openBars, image.Pt(1280, 800), 1)
	ts.w.Frame()
	return ts
}

// Time zone with a chevron, a line, More settings… with its gear; 162 dp wide (measurements 10 and 30.9).
// Session breaks isn't built and isn't shown.
func TestTimeMenuRows(t *testing.T) {
	ts := zoneShell(t)
	ts.rightClickTimeAxis()
	if got := ts.chartMenuLabels(); !slices.Equal(got, []string{"Time zone", "Session breaks", "", "More settings…"}) {
		t.Fatalf("the rows are %q", got)
	}
	if !ts.menuItem(t, "Session breaks").Disabled {
		t.Error("Session breaks isn't disabled")
	}
	if w := ts.cmenu.menu.Rect().Dx(); w != 161 {
		t.Errorf("the menu is %d px wide", w)
	}
	if len(ts.menuItem(t, "Time zone").Sub) == 0 || ts.menuItem(t, "More settings…").Icon == nil {
		t.Error("Time zone has no submenu, or More settings… no gear")
	}
	// It opens upward from the pointer, as there is no room under it.
	if r := ts.cmenu.menu.Rect(); r.Max.Y > 800 || r.Min.Y >= ts.regions.chart.Max.Y-10 {
		t.Errorf("the menu is at %v", r)
	}
	ts.clickButton(t, "More settings…")
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Error("More settings… didn't open the chart's Settings")
	}
}

// The submenu lists the zones of the clock's menu in its order, the current one ticked, 258 dp wide (30.12).
func TestTheZoneSubmenuIsTheClocks(t *testing.T) {
	ts := zoneShell(t)
	ts.rightClickTimeAxis()
	ts.hoverButton(t, "Time zone")
	sub := ts.menuItem(t, "Time zone").Sub
	ts.markZones()
	clock := ts.bottom.zoneMenu.Items
	if len(sub) != len(clock) {
		t.Fatalf("the submenu has %d rows, the clock's menu %d", len(sub), len(clock))
	}
	for i := range sub {
		if sub[i].Label != clock[i].Label || sub[i].Checked != clock[i].Checked || !sub[i].Radio {
			t.Errorf("row %d is %q ticked %v, the clock's %q ticked %v", i, sub[i].Label, sub[i].Checked, clock[i].Label, clock[i].Checked)
		}
	}
	if !strings.HasSuffix(sub[1].Label, localZoneName) || !sub[1].Checked {
		t.Errorf("the local zone's row is %+v", sub[1])
	}
	if r, ok := ts.w.FindButton("UTC"); !ok || r.Min.X != ts.cmenu.menu.Rect().Max.X {
		t.Errorf("the submenu's UTC row is at %v, the menu at %v", r, ts.cmenu.menu.Rect())
	} else if ts.cmenu.menu.Items[0].SubWidth != 258 {
		t.Errorf("the submenu is %v wide", ts.cmenu.menu.Items[0].SubWidth)
	}
}

// hoverButton puts the pointer on the button with that name.
func (ts *testShell) hoverButton(t *testing.T, name string) {
	t.Helper()
	r, ok := ts.w.FindButton(name)
	if !ok {
		t.Fatalf("no button %q", name)
	}
	ts.w.Move(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	ts.w.Frame()
}

// Picking UTC writes what the clock's menu writes, and the clock shows it.
func TestPickingAZone(t *testing.T) {
	ts := zoneShell(t)
	if ts.stateUTC() == "true" || !strings.Contains(ts.clockText(t), "UTC+5:30") {
		t.Fatalf("at first the state's utc is %q, the clock %q", ts.stateUTC(), ts.clockText(t))
	}
	ts.rightClickTimeAxis()
	ts.hoverButton(t, "Time zone")
	ts.clickButton(t, "UTC")
	ts.w.Frame()
	if ts.stateUTC() != "true" || strings.Contains(ts.clockText(t), "+5:30") || ts.cmenu.menu.IsOpen(&ts.host) {
		t.Errorf("after UTC the state's utc is %q, the clock %q, the menu open %v", ts.stateUTC(), ts.clockText(t), ts.cmenu.menu.IsOpen(&ts.host))
	}
}

// A drawing's points are UTC: a change of zone moves it nowhere on the bars, and the state's points stay.
func TestAZoneChangeMovesNoDrawing(t *testing.T) {
	ts := zoneShell(t)
	before := ts.savedJSON(btc)
	box, ok := ts.chart.DrawingBox("A")
	shift := ts.chart.Data().Shift
	if !ok || shift == 0 {
		t.Fatalf("A is drawn %v, the bars' shift %d", ok, shift)
	}
	ts.rightClickTimeAxis()
	ts.hoverButton(t, "Time zone")
	ts.clickButton(t, "UTC")
	ts.w.Frame()
	if ts.chart.Data().Shift == shift {
		t.Fatal("the chart's times didn't change zone")
	}
	if got, _ := ts.chart.DrawingBox("A"); got != box {
		t.Errorf("A moved from %v to %v", box, got)
	}
	if got := ts.savedJSON(btc); got != before {
		t.Errorf("the drawings changed: %s", got)
	}
}

// A brand-new state, nothing saved, starts in UTC, as a new chart on TradingView (30.12); the zone goes into the
// state at the first save, so that today's browser version, which reads an absent key as the local time, agrees
// from then on. A zone picked stays.
func TestANewStateStartsInUTC(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	ts := clockShell(t, "", ist, openBars, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if !ts.shown.UTC || strings.Contains(ts.clockText(t), "+5:30") || ts.chart.Data().Shift != 0 {
		t.Fatalf("a new state: UTC %v, the clock %q, the bars' shift %d", ts.shown.UTC, ts.clockText(t), ts.chart.Data().Shift)
	}
	if ts.stateUTC() != "" {
		t.Errorf("reading the state wrote its zone: %q", ts.stateUTC())
	}
	ts.w.Press("I", key.ModAlt) // the first save
	if ts.stateUTC() != "true" {
		t.Errorf("after the first save the state's utc is %q", ts.stateUTC())
	}
	ts.rightClickTimeAxis()
	ts.hoverButton(t, "Time zone")
	ts.clickButton(t, "(UTC+5:30) "+localZoneName)
	ts.w.Frame()
	if ts.stateUTC() != "false" || !strings.Contains(ts.clockText(t), "+5:30") {
		t.Errorf("after the local time: the state's utc %q, the clock %q", ts.stateUTC(), ts.clockText(t))
	}
}

// A state that has charts and no zone keeps showing the local time, as before and as today's browser version
// reads it (re-review, Important 2), and writes utc false at its first save.
func TestAStateWithChartsKeepsTheLocalTime(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	ts := clockShell(t, drawingsState(), ist, openBars, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if ts.shown.UTC || !strings.Contains(ts.clockText(t), "+5:30") || ts.chart.Data().Shift != 19800 {
		t.Fatalf("a state with charts: UTC %v, the clock %q, the bars' shift %d", ts.shown.UTC, ts.clockText(t), ts.chart.Data().Shift)
	}
	ts.w.Press("I", key.ModAlt)
	if ts.stateUTC() != "false" {
		t.Errorf("after the first save the state's utc is %q", ts.stateUTC())
	}
}
