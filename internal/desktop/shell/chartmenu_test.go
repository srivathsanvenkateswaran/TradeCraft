package shell

import (
	"image"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/chart/scale"
)

// rightClickChart right-clicks the chart's plot a share x across and y down, away from the drawings.
func (ts *testShell) rightClickChart(x, y float32) image.Point {
	px, py := ts.inChart(x, y)
	ts.w.RightClick(px, py)
	ts.w.Frame()
	return image.Pt(int(px), int(py))
}

// chartMenuLabels is the open chart menu's rows, "" for a line.
func (ts *testShell) chartMenuLabels() []string {
	if !ts.cmenu.menu.IsOpen(&ts.host) {
		return nil
	}
	var out []string
	for _, it := range ts.cmenu.menu.Items {
		out = append(out, it.Label)
	}
	return out
}

// noVolume is drawingsState with the volume off: a chart without indicators.
func noVolume() string {
	return strings.Replace(drawingsState(), `"active":0,`, `"active":0,"settings":{"volume":false},`, 1)
}

// With one indicator: Copy price, a line, Remove 1 indicator, a line, Settings…. Without one there is no Remove
// row and one line (measurements 10: the rows that aren't built aren't shown, and leave no line).
func TestChartMenuRows(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	ts.rightClickChart(0.2, 0.1)
	got := ts.chartMenuLabels()
	if len(got) != 5 || !strings.HasPrefix(got[0], "Copy price ") || got[1] != "" || got[2] != "Remove 1 indicator" || got[3] != "" || got[4] != "Settings…" {
		t.Errorf("with RSI the rows are %q", got)
	}
	if price := strings.TrimPrefix(got[0], "Copy price "); price != ts.cmenu.price || price == "" {
		t.Errorf("the price is %q, the menu's %q", price, ts.cmenu.price)
	}
	if !ts.cmenu.menu.Context {
		t.Error("not a context menu")
	}

	ts2 := openTestShell(t, noVolume(), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts2.Shell, ts2.w, ts2.data)
	ts2.w.Frame()
	ts2.rightClickChart(0.2, 0.1)
	if got := ts2.chartMenuLabels(); len(got) != 3 || got[1] != "" || got[2] != "Settings…" {
		t.Errorf("without indicators the rows are %q", got)
	}
	// The volume counts as an indicator, as Remove counts it.
	ts3, _ := drawShell(t)
	ts3.rightClickChart(0.2, 0.1)
	if got := ts3.chartMenuLabels(); !slices.Contains(got, "Remove 1 indicator") {
		t.Errorf("with the volume the rows are %q", got)
	}
}

// The menu is 296 dp wide and opens at the pointer.
func TestChartMenuWidth(t *testing.T) {
	for _, sc := range []int{1, 2} {
		ts := openTestShell(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800).Mul(sc), float32(sc))
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.w.Frame()
		at := ts.rightClickChart(0.2, 0.1)
		r := ts.cmenu.menu.Rect()
		if r.Dx() != 296*sc {
			t.Errorf("at %d×: the menu is %d px wide", sc, r.Dx())
		}
		if d := r.Min.Sub(at); d.X != 0 || d.Y < 0 || d.Y > 4*sc {
			t.Errorf("at %d×: the menu is at %v, the click at %v", sc, r, at)
		}
	}
}

// Copy price puts the price as the axis writes it on the clipboard.
func TestCopyPrice(t *testing.T) {
	if got := (scale.Conv{Fixed: true, Decimals: 2}).PriceLabel(67000.5); got != "67,000.50" {
		t.Errorf("67000.5 is written %q", got)
	}
	ts, _ := drawShell(t)
	ts.w.WriteClipboard() // nothing before
	ts.rightClickChart(0.2, 0.1)
	price := ts.cmenu.price
	ts.clickButton(t, menuCopyPrice+price)
	ts.w.Frame()
	mime, data, ok := ts.w.WriteClipboard()
	if !ok || mime != "application/text" || string(data) != price {
		t.Errorf("the clipboard got %q %q (%v), want %q", mime, data, ok, price)
	}
	if ts.cmenu.menu.IsOpen(&ts.host) {
		t.Error("the menu stayed open")
	}
}

// Remove 1 indicator removes it as the Remove menu does, and one ⌘Z brings it back.
func TestChartMenuRemovesIndicators(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	before := ts.paneIndicators(t)
	ts.rightClickChart(0.2, 0.1)
	ts.clickButton(t, "Remove 1 indicator")
	if got := ts.paneIndicators(t); got != "[]" {
		t.Errorf("after Remove the pane has %s", got)
	}
	if got := ts.undoLabel(); got != "remove all indicators" {
		t.Errorf("the Undo button reads %q", got)
	}
	ts.undo()
	ts.w.Frame()
	if got := ts.paneIndicators(t); got != before {
		t.Errorf("after ⌘Z the pane has %s, before %s", got, before)
	}
}

// Settings… opens the chart's Settings dialog.
func TestChartMenuSettings(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickChart(0.2, 0.1)
	ts.clickButton(t, menuChartSettings)
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Error("Settings… didn't open the chart's Settings")
	}
}

// A second right click elsewhere: one menu, at the new place. A right click on a drawing while the chart's
// menu is open closes it and opens the drawing's; one on the chart again closes the drawing's.
func TestOneMenuAtATime(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickChart(0.2, 0.1)
	first := ts.cmenu.menu.Rect()
	at := ts.rightClickChart(0.7, 0.5)
	if !ts.cmenu.menu.IsOpen(&ts.host) || ts.cmenu.menu.Rect().Min.X != at.X || ts.cmenu.menu.Rect() == first {
		t.Errorf("after a second right click the menu is open %v at %v, the click at %v", ts.cmenu.menu.IsOpen(&ts.host), ts.cmenu.menu.Rect(), at)
	}
	ts.rightClickDrawing(t, "A")
	if ts.cmenu.menu.IsOpen(&ts.host) || !ts.dmenu.menu.IsOpen(&ts.host) {
		t.Errorf("a right click on a drawing: the chart's menu open %v, the drawing's %v", ts.cmenu.menu.IsOpen(&ts.host), ts.dmenu.menu.IsOpen(&ts.host))
	}
	ts.rightClickChart(0.2, 0.1)
	if !ts.cmenu.menu.IsOpen(&ts.host) || ts.dmenu.menu.IsOpen(&ts.host) {
		t.Errorf("a right click on the chart: the chart's menu open %v, the drawing's %v", ts.cmenu.menu.IsOpen(&ts.host), ts.dmenu.menu.IsOpen(&ts.host))
	}
	// On the legend nothing opens.
	ts.cmenu.menu.Close(&ts.host)
	ts.w.Frame()
	ts.w.RightClick(float32(ts.regions.chart.Min.X+30), float32(ts.regions.chart.Min.Y+14))
	ts.w.Frame()
	if ts.cmenu.menu.IsOpen(&ts.host) || ts.dmenu.menu.IsOpen(&ts.host) {
		t.Error("a right click on the legend opened a menu")
	}
}
