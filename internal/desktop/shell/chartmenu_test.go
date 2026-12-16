package shell

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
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
	price := strings.TrimPrefix(got[0], "Copy price ")
	if price != ts.cmenu.price || price == "" {
		t.Errorf("the price is %q, the menu's %q", price, ts.cmenu.price)
	}
	// TradingView's 16 rows (30.12); those of what isn't built are there, disabled (P). Above the last close Sell
	// is the limit order and Buy the stop; below it the other way round.
	sym := "BTCUSDT"
	limit, stop, key := "Sell", "Buy", "S"
	if ts.cmenu.value < ts.lastClose() {
		limit, stop, key = "Buy", "Sell", "B"
	}
	want := []string{"Copy price " + price, "Paste", "", "Add alert on " + sym + " at " + price + "…", limit + " 1 " + sym + " @ " + price + " limit",
		stop + " 1 " + sym + " @ " + price + " stop", "Add order on " + sym + " at " + price + "…", "", "Lock vertical cursor line by time", "",
		"Table view", "Object tree", "", "Remove 1 indicator", "", "Settings…"}
	if !slices.Equal(got, want) {
		t.Errorf("with RSI the rows are\n%q\nwant\n%q", got, want)
	}
	for i, it := range ts.cmenu.menu.Items {
		built := i == 0 || it.Label == "Object tree" || it.Label == "Remove 1 indicator" || it.Label == "Settings…" || it.Label == ""
		if it.Disabled == built {
			t.Errorf("%q is disabled %v", it.Label, it.Disabled)
		}
	}
	if ts.menuItem(t, "Settings…").Icon == nil || ts.cmenu.menu.Items[1].Keys.Key != "V" || ts.cmenu.menu.Items[4].Keys.Key != key {
		t.Error("Settings… has no gear, or Paste and Sell no keys")
	}
	if !ts.cmenu.menu.Context {
		t.Error("not a context menu")
	}

	ts2 := openTestShell(t, noVolume(), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts2.Shell, ts2.w, ts2.data)
	ts2.w.Frame()
	ts2.rightClickChart(0.2, 0.1)
	if got := ts2.chartMenuLabels(); len(got) != 14 || got[12] != "" || got[13] != "Settings…" || slices.Contains(got, "Remove 1 indicator") {
		t.Errorf("without indicators the rows are %q", got)
	}
	// Each side of the last close has its own limit order: Sell above it, Buy below it.
	for _, y := range []float32{0.25, 0.95} {
		ts2.cmenu.menu.Close(&ts2.host)
		ts2.w.Frame()
		ts2.rightClickChart(0.2, y)
		want := "Sell 1 "
		if ts2.cmenu.value < ts2.lastClose() {
			want = "Buy 1 "
		}
		if got := ts2.chartMenuLabels()[4]; !strings.HasPrefix(got, want) || !strings.HasSuffix(got, " limit") {
			t.Errorf("at %v of the height (%v against %v) the limit row is %q", y, ts2.cmenu.value, ts2.lastClose(), got)
		}
	}
	// The volume counts as an indicator, as Remove counts it.
	ts3, _ := drawShell(t)
	ts3.rightClickChart(0.2, 0.1)
	if got := ts3.chartMenuLabels(); !slices.Contains(got, "Remove 1 indicator") {
		t.Errorf("with the volume the rows are %q", got)
	}
}

// The menu is 355 dp wide and opens at the pointer (30.12).
func TestChartMenuWidth(t *testing.T) {
	for _, sc := range []int{1, 2} {
		ts := openTestShell(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800).Mul(sc), float32(sc))
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.w.Frame()
		at := ts.rightClickChart(0.2, 0.1)
		r := ts.cmenu.menu.Rect()
		if r.Dx() != 355*sc {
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

// In an indicator's pane the chart's menu copies that pane's value and has no alert or order rows, which are about
// the symbol's price (P).
func TestTheChartMenuInAnIndicatorPane(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	waitForStudies(t, ts)
	r := ts.regions.chart
	ts.w.RightClick(float32(r.Min.X+300), float32(r.Max.Y-60))
	ts.w.Frame()
	got := ts.chartMenuLabels()
	if len(got) == 0 || !strings.HasPrefix(got[0], "Copy price ") || slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "Add alert") || strings.Contains(s, " @ ") }) {
		t.Errorf("the rows are %q", got)
	}
}

// A page with no navigator.clipboard (one from a LAN address) copies by its own hook: Copy price calls it
// with the price and leaves the window's clipboard alone.
func TestCopyPriceUsesThePagesOwnCopy(t *testing.T) {
	var copied []string
	ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.CopyText = func(text string) bool { copied = append(copied, text); return true }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	ts.w.WriteClipboard()
	ts.rightClickChart(0.2, 0.1)
	price := ts.cmenu.price
	ts.clickButton(t, menuCopyPrice+price)
	ts.w.Frame()
	if len(copied) != 1 || copied[0] != price {
		t.Errorf("the page's copy got %q, want %q", copied, price)
	}
	if _, _, ok := ts.w.WriteClipboard(); ok {
		t.Error("the window's clipboard was written too")
	}
}

// In a replay the order rows of the right-click and + menus go by the last price the chart shows, not by one from
// after the moment: with the replay's close at 100 and the last bar's at 900, 500 is above the price.
func TestTheMenusGoByTheReplaysPrice(t *testing.T) {
	bars := slices.Clone(openBars)
	for i := range bars {
		p := 100.0
		if i > 400 {
			p = 900
		}
		bars[i].Open, bars[i].High, bars[i].Low, bars[i].Close = p, p, p, p
	}
	ts := replayShell(t, oneHourly, func(f *fakeData) { f.tfBars["1h"] = bars })
	order := func(open func(chart.DrawingEvent)) string {
		open(chart.DrawingEvent{Label: "500", Price: 500})
		defer ts.cmenu.menu.Close(&ts.host)
		for _, l := range ts.chartMenuLabels() {
			if strings.HasSuffix(l, " limit") {
				return l
			}
		}
		return ""
	}
	menus := map[string]func(chart.DrawingEvent){"right click": ts.openChartMenu, "+": ts.openPlusMenu}
	check := func(when, want string) {
		t.Helper()
		for name, open := range menus {
			if got := order(open); !strings.HasPrefix(got, want) {
				t.Errorf("%s, the %s menu has %q, want a %s limit order", when, name, got, want)
			}
		}
	}
	check("live", "Buy")
	ts.startAt(0, 300)
	waitReplay(t, ts)
	if _, ok := ts.cutOf(0); !ok {
		t.Fatal("the chart doesn't replay")
	}
	check("in the replay", "Sell")
	ts.stopReplay()
	waitForAll(t, ts)
	check("after it", "Buy")
}

// In a replay that steps inside a bar, the menus go by the bar that is forming, not by the last whole one.
func TestTheMenusGoByTheFormingBar(t *testing.T) {
	day := testStart.Truncate(24 * time.Hour)
	daily := barsOf("1D", 300, day.Add(-24*time.Hour))
	hourly := barsOf("1h", 24*300, testStart.Truncate(time.Hour).Add(-time.Hour))
	ts := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}]}`, func(f *fakeData) {
		f.tfBars["1D"] = daily
		f.older = olderFrom(map[string][]series.Candle{"1D": daily, "1h": hourly})
	})
	ts.startAt(0, 250)
	ts.setReplayStep("1h")
	waitReplay(t, ts)
	for i := range 3 {
		ts.forward(t)
		r, ok := ts.slots[0].chart.Replay()
		if !ok || r.Forming == nil {
			t.Fatalf("step %d: no bar is forming: %+v", i, r)
		}
		if r.Forming.Close == daily[250].Close {
			t.Fatalf("step %d: the forming bar closes as the whole one before it, which proves nothing", i)
		}
		if got := ts.lastClose(); got != r.Forming.Close {
			t.Errorf("step %d: the last close is %v, the forming bar's is %v", i, got, r.Forming.Close)
		}
	}
}
