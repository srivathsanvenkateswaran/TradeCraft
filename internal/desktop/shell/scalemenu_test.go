package shell

import (
	"encoding/json"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
)

// rightClickPriceAxis right-clicks the price pane's part of the price axis.
func (ts *testShell) rightClickPriceAxis() image.Point {
	r := ts.regions.chart
	at := image.Pt(r.Max.X-20, r.Min.Y+200)
	ts.w.RightClick(float32(at.X), float32(at.Y))
	ts.w.Frame()
	return at
}

// menuItem is the open chart menu's row with that label.
func (ts *testShell) menuItem(t *testing.T, label string) kit.MenuItem {
	t.Helper()
	for _, it := range ts.cmenu.menu.Items {
		if it.Label == label {
			return it
		}
	}
	t.Fatalf("the menu has no %q: %q", label, ts.chartMenuLabels())
	return kit.MenuItem{}
}

// The rows that are built, with a line between the groups (measurements 10 and 30.9: Move scale to left, Labels
// and Lines aren't built, and leave no line), 255 dp wide, with ⌥ I, ⌥ P and ⌥ L.
func TestScaleMenuRows(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickPriceAxis()
	want := []string{"Auto (fits data to screen)", "Lock price to bar ratio", "Scale price chart only", "Invert scale", "",
		"Regular", "Percent", "Indexed to 100", "Logarithmic", "", "Move scale to left", "", "Labels", "Lines", "Plus button", "",
		"More settings…"}
	if got := ts.chartMenuLabels(); !slices.Equal(got, want) {
		t.Fatalf("the rows are %q", got)
	}
	for _, label := range []string{"Lock price to bar ratio", "Scale price chart only", "Move scale to left", "Labels", "Lines"} {
		if !ts.menuItem(t, label).Disabled {
			t.Errorf("%s isn't disabled", label)
		}
	}
	if len(ts.menuItem(t, "Labels").Sub) == 0 {
		t.Error("Labels has no chevron")
	}
	if w := ts.cmenu.menu.Rect().Dx(); w != 278 {
		t.Errorf("the menu is %d px wide", w)
	}
	for label, k := range map[string]string{"Invert scale": "I", "Percent": "P", "Logarithmic": "L"} {
		if got := ts.menuItem(t, label).Keys; got != (kit.Shortcut{Mods: key.ModAlt, Key: k}) {
			t.Errorf("%s has the keys %+v", label, got)
		}
	}
	for _, label := range []string{"Regular", "Percent", "Indexed to 100", "Logarithmic"} {
		if !ts.menuItem(t, label).Radio {
			t.Errorf("%s isn't in the pick-one group", label)
		}
	}
	for label, on := range map[string]bool{"Auto (fits data to screen)": true, "Invert scale": false, "Regular": true, "Percent": false, "Plus button": true} {
		if got := ts.menuItem(t, label).Checked; got != on {
			t.Errorf("%s is ticked %v", label, got)
		}
	}
	if ts.menuItem(t, "More settings…").Icon == nil {
		t.Error("More settings… has no gear")
	}
}

// The ticks follow the chart: ⌥L puts the mark on Logarithmic, and a drag of the axis takes Auto's away.
func TestScaleMenuFollowsTheChart(t *testing.T) {
	ts, _ := drawShell(t)
	ts.w.Press("L", key.ModAlt)
	ts.rightClickPriceAxis()
	if !ts.menuItem(t, "Logarithmic").Checked || ts.menuItem(t, "Regular").Checked {
		t.Errorf("after ⌥L: Logarithmic %v, Regular %v", ts.menuItem(t, "Logarithmic").Checked, ts.menuItem(t, "Regular").Checked)
	}
	ts.w.Press(key.NameEscape, 0)
	r := ts.regions.chart
	ts.w.Drag(float32(r.Max.X-20), float32(r.Min.Y+200), float32(r.Max.X-20), float32(r.Min.Y+260), 6)
	ts.rightClickPriceAxis()
	if ts.menuItem(t, "Auto (fits data to screen)").Checked {
		t.Error("after a drag of the axis Auto is ticked")
	}
}

// Indexed to 100: the chart is indexed, the pane's scale is "indexed", and a new shell on that state starts
// indexed.
func TestPickingIndexed(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickPriceAxis()
	ts.clickButton(t, "Indexed to 100")
	if ts.chart.Mode() != scale.Indexed || ts.pane(t)["scale"] != "indexed" {
		t.Fatalf("the chart is in mode %v, the pane %v", ts.chart.Mode(), ts.pane(t))
	}
	b, err := json.Marshal(written(t, ts))
	if err != nil {
		t.Fatal(err)
	}
	ts2 := openTestShell(t, string(b), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts2.Shell, ts2.w, ts2.data)
	if ts2.chart.Mode() != scale.Indexed {
		t.Errorf("a new shell starts in mode %v", ts2.chart.Mode())
	}
}

// Regular after percent and after log leaves neither key set.
func TestPickingRegularClearsTheKeys(t *testing.T) {
	ts, _ := drawShell(t)
	for _, mode := range []string{"Percent", "Logarithmic", "Indexed to 100"} {
		ts.rightClickPriceAxis()
		ts.clickButton(t, mode)
		ts.rightClickPriceAxis()
		ts.clickButton(t, "Regular")
		p := ts.pane(t)
		if ts.chart.Mode() != scale.Normal || p["scale"] != nil || p["log"] == true {
			t.Errorf("Regular after %s: mode %v, the pane %v", mode, ts.chart.Mode(), p)
		}
	}
}

// Invert scale is ⌥I.
func TestInvertFromTheMenu(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickPriceAxis()
	ts.clickButton(t, "Invert scale")
	if !ts.chart.Inverted() || ts.pane(t)["inverted"] != true {
		t.Fatalf("inverted %v, the pane %v", ts.chart.Inverted(), ts.pane(t))
	}
	ts.rightClickPriceAxis()
	if !ts.menuItem(t, "Invert scale").Checked {
		t.Error("Invert scale isn't ticked")
	}
	ts.clickButton(t, "Invert scale")
	if ts.chart.Inverted() {
		t.Error("a second click left the scale inverted")
	}
}

// Auto toggles the fit, as the axis's A does.
func TestAutoFromTheMenu(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickPriceAxis()
	ts.clickButton(t, "Auto (fits data to screen)")
	if ts.chart.AutoScale() {
		t.Fatal("auto scale is still on")
	}
	ts.rightClickPriceAxis()
	ts.clickButton(t, "Auto (fits data to screen)")
	if !ts.chart.AutoScale() {
		t.Error("auto scale is off")
	}
}

// Plus button is a tick kept in the window's preferences, on until it is turned off.
func TestPlusButtonTickIsKept(t *testing.T) {
	prefs := &memPrefs{}
	ts := openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if !ts.plusButtonOn() {
		t.Fatal("the plus button is off at first")
	}
	ts.rightClickPriceAxis()
	ts.clickButton(t, "Plus button")
	if ts.plusButtonOn() {
		t.Fatal("a click left the plus button on")
	}
	ts.Close()
	if b, _ := prefs.saved(); !strings.Contains(string(b), `"plusButton":false`) {
		t.Errorf("the preferences are %s", b)
	}
	ts2 := openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	waitForLoad(t, ts2.Shell, ts2.w, ts2.data)
	ts2.w.Frame()
	ts2.rightClickPriceAxis()
	if ts2.plusButtonOn() || ts2.menuItem(t, "Plus button").Checked {
		t.Error("a new window has the plus button on")
	}
}

// More settings… opens the chart's Settings dialog.
func TestMoreSettingsOpensSettings(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickPriceAxis()
	ts.clickButton(t, "More settings…")
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Error("More settings… didn't open the chart's Settings")
	}
}

// On a Mac, in the window and in the page, a Ctrl-click on the price axis or the time axis opens its menu, and
// moves nothing (the shell's tests run with GOOS darwin, natively and in Node).
func TestACtrlClickOpensTheScaleMenus(t *testing.T) {
	ts, _ := drawShell(t)
	r := ts.regions.chart
	n := ts.undos.Len()
	ts.w.ClickWith(float32(r.Max.X-20), float32(r.Min.Y+200), key.ModCtrl)
	ts.w.Frame()
	if got := ts.chartMenuLabels(); len(got) == 0 || got[0] != menuAuto || !ts.chart.AutoScale() || ts.undos.Len() != n {
		t.Errorf("a Ctrl-click on the price axis: the menu %q, auto %v, %d entries", got, ts.chart.AutoScale(), ts.undos.Len()-n)
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.ClickWith(float32(r.Min.X+300), float32(r.Max.Y-10), key.ModCtrl)
	ts.w.Frame()
	if got := ts.chartMenuLabels(); len(got) == 0 || got[0] != menuTimeZone {
		t.Errorf("a Ctrl-click on the time axis: the menu %q", got)
	}
}

// A right click on an indicator pane's part of the axis opens that pane's scale menu: Auto, Regular and
// Logarithmic, More settings…. Its rows change that pane's scale alone, each an undo entry (P).
func TestAPanesScaleMenu(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	waitForStudies(t, ts)
	r := ts.regions.chart
	ts.w.RightClick(float32(r.Max.X-20), float32(r.Max.Y-60))
	ts.w.Frame()
	want := []string{menuAuto, "", menuRegular, menuLog, "", menuMoreSets}
	if got := ts.chartMenuLabels(); !slices.Equal(got, want) {
		t.Fatalf("the rows are %q", got)
	}
	n := ts.undos.Len()
	ts.clickButton(t, menuLog)
	if !ts.chart.ScaleOn(1, chart.ScaleLog) || ts.chart.Mode() != scale.Normal || ts.undos.Len() != n+1 {
		t.Errorf("Logarithmic: the pane's log %v, the price pane's mode %v, %d entries", ts.chart.ScaleOn(1, chart.ScaleLog), ts.chart.Mode(), ts.undos.Len()-n)
	}
	ts.undo()
	ts.w.Frame()
	if ts.chart.ScaleOn(1, chart.ScaleLog) {
		t.Error("⌘Z left the pane's log on")
	}
	ts.w.ClickWith(float32(r.Max.X-20), float32(r.Max.Y-60), key.ModCtrl)
	ts.w.Frame()
	if got := ts.chartMenuLabels(); !slices.Equal(got, want) {
		t.Errorf("a Ctrl-click on the pane's axis: the rows are %q", got)
	}
}
