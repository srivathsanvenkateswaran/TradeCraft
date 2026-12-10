package shell

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// buildAll gives every tool of the catalogue that isn't built a behaviour that draws nothing, for the test:
// the column then has every group's button and every row of the flyouts.
func buildAll(t *testing.T) {
	t.Helper()
	for _, info := range drawings.Catalogue() {
		if !drawings.Built(info.ID) {
			t.Cleanup(drawings.Override(info.ID, drawings.Behaviour{}))
		}
	}
}

// barShell is a 1280 × 800 shell with its bars loaded, after setup, when it isn't nil, has built tools.
func barShell(t *testing.T, setup func()) *testShell {
	t.Helper()
	if setup != nil {
		setup()
	}
	ts := openTestShell(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	return ts
}

// barKeys is the column's buttons, top to bottom.
func (ts *testShell) barKeys() []string { return ts.groupKeys(-1) }

// groupKeys is the buttons of one of the column's groups, or all of them with -1.
func (ts *testShell) groupKeys(group int) []string {
	var keys []string
	for _, it := range ts.bar.items {
		if group < 0 || it.group == group {
			keys = append(keys, it.key)
		}
	}
	return keys
}

// barItem is the column's button for key, which the test fails without.
func (ts *testShell) barItem(t *testing.T, key string) barItem {
	t.Helper()
	it, ok := ts.barItemFor(key)
	if !ok {
		t.Fatalf("the column has no button %q: %v", key, ts.barKeys())
	}
	return it
}

// clickBar clicks the middle of the button's part of the column's button for key, at x 20.
func (ts *testShell) clickBar(t *testing.T, key string) {
	t.Helper()
	r := ts.barItem(t, key).rect
	ts.w.Click(float32(r.Min.X)+20*float32(r.Dx())/leftToolbarWidth, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
}

// The column is at the window's left edge under the header's gap, 52 dp wide, down to the window's bottom,
// with 4 dp of the page colour right of it; the chart and the bottom bar start at 56 (24.1, 13).
func TestRegionsWithTheColumn(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
		r := ts.regions
		if want := image.Rect(0, 42*scale, 52*scale, 800*scale); r.tools != want {
			t.Errorf("at %d× the column is at %v, want %v", scale, r.tools, want)
		}
		if want := image.Rect(52*scale, 42*scale, 56*scale, 800*scale); r.toolsGap != want {
			t.Errorf("at %d× the column's gap is at %v, want %v", scale, r.toolsGap, want)
		}
		if r.chart.Min.X != 56*scale || r.bottom.Min.X != 56*scale {
			t.Errorf("at %d× the chart starts at %d and the bottom bar at %d, want %d", scale, r.chart.Min.X, r.bottom.Min.X, 56*scale)
		}
	}
}

// A narrow window keeps the column, 52 wide with all its buttons, at 600, 480 and 360 dp, where the rail
// has gone; one opened that narrow has it too (30.8, which overturns the overview's decision 22).
func TestTheColumnStaysInANarrowWindow(t *testing.T) {
	wide := barShell(t, nil).barKeys()
	for _, w := range []int{600, 480, 360} {
		ts := openTestShell(t, drawingsState(), &memPrefs{}, image.Pt(w, 800), 1)
		ts.w.Frame()
		if r := ts.regions; r.tools != image.Rect(0, 42, 52, 800) || r.toolsGap != image.Rect(52, 42, 56, 800) ||
			r.chart.Min.X != 56 || r.bottom.Min.X != 56 || !r.rail.Empty() {
			t.Errorf("at %d dp the column is at %v, its gap at %v, the chart at %v and the rail at %v", w, r.tools, r.toolsGap, r.chart, r.rail)
		}
		if got := ts.barKeys(); !slices.Equal(got, wide) {
			t.Errorf("at %d dp the column has %v, want %v", w, got, wide)
		}
	}
}

// A group has a button once one of its tools is built, and none, with no gap, before. With every tool
// built the six buttons are in TradingView's order at the measured heights (24.1; the app has no Patterns
// and no Icons).
func TestTheColumnShowsBuiltGroupsOnly(t *testing.T) {
	ts := barShell(t, nil)
	want := []string{"cursor"}
	for g := drawings.GroupTrend; g < drawings.GroupNone; g++ {
		if tools, _ := ts.groupOf(g); len(tools) > 0 {
			want = append(want, "group:"+groupNames[g])
		}
	}
	if got := ts.groupKeys(barTools); !slices.Equal(got, want) {
		t.Errorf("with the tools this build has, the first group is %v, want %v", got, want)
	}
	if !slices.Contains(want, "group:trend") {
		t.Error("Trendline is built and its group has no button")
	}
	for i, it := range ts.bar.items[:len(want)] {
		if it.rect.Min.Y != 48+38*i {
			t.Errorf("%s is at %v, want at y %d", it.key, it.rect, 48+38*i)
		}
	}

	ts = barShell(t, func() { buildAll(t) })
	want = []string{"cursor", "group:trend", "group:fib", "group:forecast", "group:shapes", "group:annotation"}
	var got []string
	for _, it := range ts.bar.items {
		if it.group == barTools {
			got = append(got, it.key)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("with every tool built the first group is %v, want %v", got, want)
	}
	for i, y := range []int{48, 86, 124, 162, 200, 238} {
		if r := ts.barItem(t, want[i]).rect; r != image.Rect(0, y, 52, y+38) {
			t.Errorf("%s is at %v, want at y %d, 52 × 38", want[i], r, y)
		}
	}
}

// A later group starts with a line 36 × 1 at x 8, 6 dp above its first button; the group before ends 6 dp
// under its last button.
func TestSeparatorsBetweenGroups(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	m := ts.barItem(t, "tool:measure")
	if m.line < 0 {
		t.Fatal("Measure's group has no line")
	}
	if line := ts.regions.tools.Min.Y + m.line; line != 238+38+6 || m.rect.Min.Y != line+1+6 {
		t.Errorf("the line is at y %d and Measure at %v, want the line 6 under the last button (282) and Measure 6 under it", line, m.rect)
	}
	if first := ts.barItem(t, "cursor"); first.line >= 0 {
		t.Error("the first group has a line")
	}
	if z := ts.barItem(t, "tool:zoomin"); z.line >= 0 {
		t.Error("a button that isn't its group's first has a line")
	}
}

// A click on a group's button arms the tool it shows: the button is Active and the cursor's isn't. Once the
// tool has placed its drawing, the cursor's is again (24.2).
func TestAClickArmsTheShownTool(t *testing.T) {
	ts := barShell(t, nil)
	if !ts.barItem(t, "cursor").b.Active {
		t.Error("the cursor's button isn't active at the start")
	}
	ts.clickBar(t, "group:trend")
	if ts.chart.Tool() != "trend" {
		t.Fatalf("the click armed %q", ts.chart.Tool())
	}
	if !ts.barItem(t, "group:trend").b.Active || ts.barItem(t, "cursor").b.Active {
		t.Error("the armed tool's button isn't the active one")
	}
	ts.w.Click(ts.inChart(0.3, 0.3))
	ts.w.Click(ts.inChart(0.5, 0.5))
	ts.w.Frame()
	if ts.chart.Tool() != "" || !ts.barItem(t, "cursor").b.Active || ts.barItem(t, "group:trend").b.Active {
		t.Errorf("after the second press the tool is %q and the cursor's button isn't the active one", ts.chart.Tool())
	}
	// A click on the cursor's button disarms.
	ts.clickBar(t, "group:trend")
	ts.clickBar(t, "cursor")
	if ts.chart.Tool() != "" {
		t.Errorf("a click on the cursor's button left %q armed", ts.chart.Tool())
	}
}

func TestEveryToolHasAnIcon(t *testing.T) {
	for _, info := range drawings.Catalogue() {
		if (info.Saved || info.Group == drawings.GroupNone) && toolIcon(info.ID) == nil {
			t.Errorf("%s has no icon", info.ID)
		}
	}
}

// The second group is the tools without a group, each shown while toolShown says so; a click calls
// useTool. Zoom out shows while its action says so, and moves what is under it down by 38.
func TestTheSecondGroupFollowsToolShown(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	shown, used := false, 0
	ts.draw.toolActs = map[string]toolAction{"tool:zoomout": {Shown: func() bool { return shown }, Use: func() { used++ }}}
	ts.w.Frame()
	if got := ts.groupKeys(barSingles); !slices.Equal(got, []string{"tool:measure", "tool:zoomin"}) {
		t.Errorf("the second group is %v", got)
	}
	// 492 on tradingview.com without Zoom out, less Patterns, Icons and AI range.
	if m := ts.barItem(t, "magnet").rect; m.Min.Y != 492-3*38 {
		t.Errorf("Magnet is at %v, want at y %d", m, 492-3*38)
	}
	// 403 on tradingview.com, less Patterns, Icons and AI range.
	if m := ts.barItem(t, "tool:measure").rect; m.Min.Y != 403-3*38 {
		t.Errorf("Measure is at %v, want at y %d", m, 403-3*38)
	}
	if z := ts.barItem(t, "tool:zoomin").rect; z.Min.Y != 403-2*38 {
		t.Errorf("Zoom in is at %v", z)
	}
	shown = true
	ts.w.Frame()
	if z := ts.barItem(t, "tool:zoomout").rect; z.Min.Y != 403-38 {
		t.Errorf("Zoom out is at %v, want under Zoom in", z)
	}
	if m := ts.barItem(t, "magnet").rect; m.Min.Y != 492-2*38 {
		t.Errorf("with Zoom out Magnet is at %v, want 38 dp lower, at y %d", m, 492-2*38)
	}
	ts.clickBar(t, "tool:zoomout")
	if used != 1 {
		t.Errorf("a click on Zoom out used it %d times", used)
	}
	ts.clickBar(t, "tool:measure")
	if ts.chart.Tool() != "tool:measure" || !ts.barItem(t, "tool:measure").b.Active {
		t.Errorf("a click on Measure armed %q", ts.chart.Tool())
	}
}

// A tool's button has its name, its keys and the catalogue's description, and the tooltip shows right of the
// column. Trendline's keys are ⇧ and a hint of what it does, as on tradingview.com (24.3, and the comparison of
// 2026-12-09); ⌥T is in its flyout row.
func TestTheTooltipHasTheDescription(t *testing.T) {
	ts := barShell(t, nil)
	info, _ := drawings.InfoOf("trend")
	want := kit.Tip{Name: "Trendline", Keys: kit.Shortcut{Key: "⇧"}, Hint: trendHint, Desc: info.Desc}
	b := ts.barItem(t, "group:trend")
	if b.b.Tip != want {
		t.Errorf("Trendline's button has the tip %+v, want %+v", b.b.Tip, want)
	}
	ts.w.Move(20, float32(b.rect.Min.Y+19))
	ts.w.Advance(time.Second)
	name, ok := ts.w.Find("Trendline")
	if !ok {
		t.Fatal("no tooltip")
	}
	if name.Min.X != 56+8 {
		t.Errorf("the tooltip's name is at %v, want 8 dp into a tip at x 56", name)
	}
	if _, ok := ts.w.Find(info.Desc); !ok {
		t.Error("the tooltip has no description")
	}
	if _, ok := ts.w.Find(trendHint); !ok {
		t.Error("the tooltip has no hint")
	}
	// Another tool's button has its own shortcut.
	buildAll(t)
	ts.armTool("fib")
	ts.w.Frame()
	if k := ts.barItem(t, "group:fib").b.Tip.Keys; k != (kit.Shortcut{Mods: key.ModAlt, Key: "F"}) {
		t.Errorf("Fib retracement's button has the keys %+v", k)
	}
}

// A group's button shows the tool last armed from it, also in a new window on the same preferences.
func TestTheGroupRemembersItsLastTool(t *testing.T) {
	buildAll(t)
	ts := barShell(t, nil)
	ts.armTool("ray")
	ts.w.Frame()
	if b := ts.barItem(t, "group:trend").b; b.Icon != icons.ToolRay || b.Tip.Name != "Ray" {
		t.Errorf("after arming Ray the Trend button shows %q", b.Tip.Name)
	}
	ts.Close()
	ts = openTestShell(t, drawingsState(), ts.mem, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if b := ts.barItem(t, "group:trend").b; b.Icon != icons.ToolRay || b.Tip.Name != "Ray" {
		t.Errorf("a new window's Trend button shows %q", b.Tip.Name)
	}
	if ts.chart.Tool() != "" {
		t.Error("a new window starts with a tool armed")
	}
}

// In a window too low for the column, the wheel over it scrolls it, so that its last button can be reached
// without a drag; it goes no further than that.
func TestALowWindowScrollsTheColumn(t *testing.T) {
	buildAll(t)
	ts := openTestShell(t, drawingsState(), &memPrefs{}, image.Pt(1280, 300), 1)
	ts.draw.toolActs = map[string]toolAction{"tool:zoomout": {Shown: func() bool { return false }}}
	ts.w.Frame()
	last := ts.bar.items[len(ts.bar.items)-1]
	if last.rect.Max.Y <= 300 {
		t.Fatalf("in a window 300 high the last button is at %v already", last.rect)
	}
	ts.w.Move(20, 200)
	ts.w.Scroll(20, 200, 0, 1000)
	ts.w.Frame()
	last = ts.bar.items[len(ts.bar.items)-1]
	if last.rect.Max.Y != 300-6 {
		t.Errorf("scrolled to the end, the last button is at %v, want it to end 6 dp over the window's bottom", last.rect)
	}
	ts.clickBar(t, last.key)
	if got := ts.savedDrawings("BINANCE:BTCUSDT"); last.key != "remove" || len(got) != 0 {
		t.Errorf("a click on the last button, %s, left %d drawings", last.key, len(got))
	}
	ts.w.Scroll(20, 200, 0, -1000)
	ts.w.Frame()
	if first := ts.bar.items[0]; first.rect.Min.Y != 48 {
		t.Errorf("scrolled back, the first button is at %v", first.rect)
	}
}

// underTheColumn is a place in the drawing column under its last button, where nothing has a tooltip or asks
// for a frame: where a test rests the pointer. It follows the column as it grows, and fails when the window
// has no room under it.
func (ts *testShell) underTheColumn(t *testing.T) (float32, float32) {
	t.Helper()
	if len(ts.bar.items) == 0 {
		t.Fatal("the column has no buttons")
	}
	last := ts.bar.items[len(ts.bar.items)-1].rect
	y := last.Max.Y + 30
	if y+20 > ts.regions.tools.Max.Y {
		t.Fatalf("no room under the column's last button at %v in %v", last, ts.regions.tools)
	}
	return float32(last.Min.X + 5), float32(y)
}
