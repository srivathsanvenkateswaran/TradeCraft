package shell

import (
	"image"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// rowKeys is how a flyout's row prints ⌥T in this window: the kit prints by the system the program runs on
// (kit.SetPlatform), "⌥ T" on a Mac and "Alt + T" elsewhere, whatever Config.GOOS says.
func rowKeys() string {
	k := kit.Shortcut{Mods: key.ModAlt, Key: "T"}
	if runtime.GOOS == "darwin" {
		return strings.Join(k.Parts("darwin"), " ")
	}
	return k.Label(runtime.GOOS)
}

// openStrip clicks the strip of the column's button key, at x 46.
func (ts *testShell) openStrip(t *testing.T, key string) {
	t.Helper()
	r := ts.barItem(t, key).rect
	ts.w.Click(float32(r.Min.X)+46*float32(r.Dx())/leftToolbarWidth, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	if !ts.barMenuOpen(key) {
		t.Fatalf("a click on %s's strip opened no menu", key)
	}
}

// menuRows is the column's menu as words: a header in capitals, after a line ("— CHANNELS") but the first; a
// line on its own ("—"); a row's label with the keys as the window prints them, and "(picked)" on the picked
// row.
func (ts *testShell) menuRows() []string {
	var rows []string
	for i, it := range ts.bar.menu.menu.Items {
		switch {
		case it.Header != "" && i > 0:
			rows = append(rows, "— "+strings.ToUpper(it.Header))
		case it.Header != "":
			rows = append(rows, strings.ToUpper(it.Header))
		case it.Label == "" && it.Icon == nil:
			rows = append(rows, "—")
		default:
			row := it.Label
			if !it.Keys.IsZero() {
				row += " " + strings.Join(it.Keys.Parts(ts.cfg.GOOS), " ")
			}
			if it.Picked {
				row += " (picked)"
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func TestTrendFlyoutRows(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	ts.openStrip(t, "group:trend")
	want := []string{"LINES", "Trendline ⌥ T", "Ray", "Extended line", "Horizontal line ⌥ H", "Horizontal ray ⌥ J",
		"Vertical line ⌥ V", "Crossline ⌥ C", "— CHANNELS", "Parallel channel"}
	if got := ts.menuRows(); !slices.Equal(got, want) {
		t.Errorf("the Trend tools flyout is %q, want %q", got, want)
	}
	for _, text := range []string{"LINES", "CHANNELS", rowKeys(), "Parallel channel"} {
		if _, ok := ts.w.Find(text); !ok {
			t.Errorf("the flyout doesn't show %q", text)
		}
	}
	for _, text := range []string{"Info line", "PITCHFORKS"} {
		if _, ok := ts.w.Find(text); ok {
			t.Errorf("the flyout shows %q, which the app doesn't have", text)
		}
	}
}

func TestForecastFlyoutRows(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	ts.openStrip(t, "group:forecast")
	want := []string{"FORECASTING", "Long position", "Short position", "— MEASURERS", "Price range", "Date range", "Date and price range"}
	if got := ts.menuRows(); !slices.Equal(got, want) {
		t.Errorf("the Forecasting and measurement flyout is %q, want %q", got, want)
	}
	if _, ok := ts.w.Find("VOLUME-BASED"); ok {
		t.Error("the flyout has VOLUME-BASED")
	}
}

// A flyout lists only the built tools: one that isn't built has no row, and a section without a built tool
// has no header and no line.
func TestOnlyBuiltRows(t *testing.T) {
	if !drawings.Built("hline") {
		t.Cleanup(drawings.Override("hline", drawings.Behaviour{}))
	}
	ts := barShell(t, nil)
	ts.openStrip(t, "group:trend")
	got := ts.menuRows()
	for _, info := range drawings.Catalogue() {
		if info.Group != drawings.GroupTrend {
			continue
		}
		has := slices.ContainsFunc(got, func(r string) bool { return r == info.Name || strings.HasPrefix(r, info.Name+" ⌥") })
		if has != drawings.Built(info.ID) {
			t.Errorf("%s is built %v and has a row %v: %q", info.Name, drawings.Built(info.ID), has, got)
		}
	}
	if !slices.Contains(got, "Horizontal line ⌥ H") || got[0] != "LINES" {
		t.Errorf("the flyout is %q", got)
	}
	if !drawings.Built("channel") && slices.Contains(got, "— CHANNELS") {
		t.Error("CHANNELS has a header with no channel built")
	}
}

// The card's left edge is 1 dp right of the column and its top 6 dp above the button's, so that its first
// row, the LINES header, is level with it. In a window too low for it, it moves up to end at the window's bottom (24.4).
func TestFlyoutPlace(t *testing.T) {
	for _, scale := range []int{1, 2} {
		buildAll(t)
		ts := openTestShell(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
		ts.w.Frame()
		ts.openStrip(t, "group:trend")
		card, button := ts.bar.menu.menu.Rect(), ts.barItem(t, "group:trend").rect
		if card.Min != image.Pt(53*scale, button.Min.Y-6*scale) {
			t.Errorf("at %d× the flyout is at %v, the button at %v", scale, card, button)
		}
		if row, ok := ts.w.FindButtonIn("Trendline", card); !ok || row.Min.Y != button.Min.Y+24*scale || row.Min.X != card.Min.X+6*scale {
			t.Errorf("at %d× the first row is at %v, the button at %v", scale, row, button)
		}
		ts.w.Resize(image.Pt(1280, 300).Mul(scale))
		ts.openStrip(t, "group:annotation")
		if card := ts.bar.menu.menu.Rect(); card.Max.Y != 300*scale || card.Min.X != 53*scale {
			t.Errorf("at %d× in a low window the last group's flyout is at %v, want it to end at the window's bottom", scale, card)
		}
	}
}

// A tool's row is 40 dp with its icon 4 dp in and its name 4 dp after the icon; the shortcut, in 12 sp with a
// space between the keys, is at the row's right end.
func TestRowMeasures(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	ts.openStrip(t, "group:trend")
	row, ok := ts.w.FindButtonIn("Trendline", ts.bar.menu.menu.Rect())
	if !ok {
		t.Fatal("no Trendline row")
	}
	name, _ := findIn(ts.w, row, "Trendline")
	keys, ok := findIn(ts.w, row, rowKeys())
	if !ok {
		t.Fatalf("the row has no %q", rowKeys())
	}
	if row.Dy() != 40 || name.Min.X != row.Min.X+4+28+4 {
		t.Errorf("the row is %v with its name at %v", row, name)
	}
	if keys.Max.X != row.Max.X-8 || keys.Dy() >= name.Dy() || keys.Min.X-name.Max.X < 24 {
		t.Errorf("the keys are at %v in the row %v, the name at %v", keys, row, name)
	}
}

// A click on a row arms its tool, makes it the group's shown tool and closes the flyout.
func TestARowArmsItsTool(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	ts.openStrip(t, "group:trend")
	press(t, ts.w, "Ray")
	if ts.chart.Tool() != "ray" || ts.barMenuOpen("group:trend") {
		t.Errorf("after a click on Ray the tool is %q and the flyout open %v", ts.chart.Tool(), ts.barMenuOpen("group:trend"))
	}
	if b := ts.barItem(t, "group:trend").b; b.Icon != icons.ToolRay || !b.Active {
		t.Errorf("the Trend button shows %q, active %v", b.Tip.Name, b.Active)
	}
}

// Each row has the toolbar button's tooltip, with the description, right of the flyout.
func TestARowHasTheToolbarsTooltip(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	ts.openStrip(t, "group:trend")
	row, _ := ts.w.FindButtonIn("Ray", ts.bar.menu.menu.Rect())
	ts.w.Move(float32(row.Min.X+20), float32(row.Min.Y+20))
	ts.w.Advance(time.Second)
	info, _ := drawings.InfoOf("ray")
	desc, ok := ts.w.Find(info.Desc)
	if !ok {
		t.Fatal("no tooltip with Ray's description")
	}
	if card := ts.bar.menu.menu.Rect(); desc.Min.X < card.Max.X+4 {
		t.Errorf("the description at %v isn't right of the flyout at %v", desc, card)
	}
}

func TestTheButtonIsOpenWhileTheFlyoutIs(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	ts.openStrip(t, "group:fib")
	if !ts.barItem(t, "group:fib").b.Open || ts.barItem(t, "group:trend").b.Open {
		t.Error("the Fib button isn't the open one")
	}
	// Its strip again closes it; another's moves it there.
	r := ts.barItem(t, "group:fib").rect
	ts.w.Click(float32(r.Min.X+46), float32(r.Min.Y+19))
	ts.w.Frame()
	if ts.barMenuOpen("group:fib") || ts.barItem(t, "group:fib").b.Open {
		t.Error("a second click on the strip left the flyout open")
	}
	ts.openStrip(t, "group:fib")
	ts.openStrip(t, "group:trend")
	if ts.barItem(t, "group:fib").b.Open || !ts.barItem(t, "group:trend").b.Open {
		t.Error("the Trend strip didn't move the flyout to its button")
	}
	// A click on a button's own part closes it and arms.
	ts.clickBar(t, "group:fib")
	if ts.barMenuOpen("group:trend") || ts.chart.Tool() != "fib" {
		t.Errorf("a click on the Fib button left the flyout open %v, armed %q", ts.barMenuOpen("group:trend"), ts.chart.Tool())
	}
}

// Esc closes the flyout, and the tool that was armed stays armed.
func TestEscClosesTheFlyout(t *testing.T) {
	ts := barShell(t, func() { buildAll(t) })
	ts.clickBar(t, "group:trend")
	ts.openStrip(t, "group:fib")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.barMenuOpen("group:fib") {
		t.Error("Esc left the flyout open")
	}
	if ts.chart.Tool() != "trend" {
		t.Errorf("Esc disarmed: %q", ts.chart.Tool())
	}
}

// Hide's and Remove's menus open where a flyout does, with 32 dp text rows (24.4).
func TestTextMenusOpenBesideTheColumn(t *testing.T) {
	ts := barShell(t, nil)
	for _, key := range []string{"hide", "remove"} {
		ts.openStrip(t, key)
		card, button := ts.bar.menu.menu.Rect(), ts.barItem(t, key).rect
		if card.Min.X != 53 || card.Min.Y != min(button.Min.Y-6, 800-card.Dy()) {
			t.Errorf("%s's menu is at %v, its button at %v", key, card, button)
		}
		ts.closeBarMenu()
		ts.w.Frame()
	}
}
