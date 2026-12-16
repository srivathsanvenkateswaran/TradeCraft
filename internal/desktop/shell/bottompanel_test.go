package shell

import (
	"image"
	"testing"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
)

// tab is a bottom-panel tab that counts its frames, as page is a rail page.
func (p *testPage) tab(id, name string, order int) bottomTab {
	return bottomTab{
		ID: id, Name: name, Order: order,
		Layout: func(s *Shell, gtx layout.Context) layout.Dimensions {
			p.frames++
			p.size = gtx.Constraints.Max
			return s.th.Label(gtx, "body of "+id, kit.Roomy, s.th.Text)
		},
		Hidden: func(_ *Shell, hidden bool) { p.hidden = append(p.hidden, hidden) },
	}
}

// dragPanelEdge presses the strip on the bottom panel's top edge, moves it by dp (down is positive) and
// lets go unless hold is set.
func (ts *testShell) dragPanelEdge(dp float32, steps int, hold bool) {
	x, from := float32(ts.regions.panel.Min.X+200), float32(ts.regions.panel.Min.Y)-0.5
	to := from + dp
	ts.w.Move(x, from)
	ts.w.Send(mouseAt(pointer.Press, x, from, pointer.ButtonPrimary))
	for i := 1; i <= steps; i++ {
		ts.w.Send(mouseAt(pointer.Move, x, from+(to-from)*float32(i)/float32(steps), pointer.ButtonPrimary))
	}
	if !hold {
		ts.w.Send(mouseAt(pointer.Release, x, to, 0))
	}
}

// With nothing opened there is no bottom panel: the regions are stage 3's, with a tab registered or not
// (measurements 9: "Bottom panel tabs: none").
func TestTheBottomPanelIsClosedAtFirst(t *testing.T) {
	plain := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1).regions
	var p testPage
	tryBottomTab(t, p.tab("tab", "Test tab", 10))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if !ts.regions.panel.Empty() || !ts.regions.panelGap.Empty() || ts.bottomOpen() != "" {
		t.Fatalf("a new window has a bottom panel at %v on %q", ts.regions.panel, ts.bottomOpen())
	}
	if ts.regions != plain || ts.regions.chart != image.Rect(56, 42, 930, 761) || ts.regions.bottom != image.Rect(56, 761, 930, 800) {
		t.Errorf("the regions with a tab registered are %+v, without %+v", ts.regions, plain)
	}
	if _, ok := ts.w.FindButton("Test tab"); ok || p.frames != 0 {
		t.Error("a closed panel's tab is drawn")
	}
}

// openBottom opens the panel on a tab: 300 dp high at the window's foot under the chart and the bottom bar,
// as wide as they are, with a gap of 4 over it; a strip of tabs 38 high and the tab's body in the rest. The
// button at the strip's right closes it, and so does closeBottom.
func TestOpenBottomShowsTheTab(t *testing.T) {
	var p testPage
	tryBottomTab(t, p.tab("tab", "Test tab", 10))
	for _, scale := range []int{1, 2} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
		ts.openBottom("tab")
		ts.w.Frame()
		r := ts.regions
		px := func(x0, y0, x1, y1 int) image.Rectangle { return image.Rect(x0*scale, y0*scale, x1*scale, y1*scale) }
		if r.panel != px(56, 500, 930, 800) || r.panelGap != px(56, 496, 930, 500) || r.bottom != px(56, 457, 930, 496) || r.chart != px(56, 42, 930, 457) {
			t.Fatalf("at %d×: the chart is at %v, the bottom bar at %v, the gap at %v and the panel at %v", scale, r.chart, r.bottom, r.panelGap, r.panel)
		}
		if r.side.Max.Y != 800*scale || r.rail.Max.Y != 800*scale || r.tools.Max.Y != 800*scale {
			t.Errorf("at %d×: the side panel, the rail or the drawing column don't reach the window's foot: %v, %v, %v", scale, r.side, r.rail, r.tools)
		}
		if want := image.Pt(874, 300-38).Mul(scale); p.size != want {
			t.Errorf("at %d×: the tab's body has %v, want %v", scale, p.size, want)
		}
		tab := button(t, ts.w, "Test tab")
		if tab.Min.Y != 500*scale || tab.Dy() != 38*scale || tab.Min.X != (56+8)*scale {
			t.Errorf("at %d×: the tab's button is at %v", scale, tab)
		}
		if body, ok := ts.w.Find("body of tab"); !ok || body.Min.Y != 538*scale || body.Min.X != 56*scale {
			t.Errorf("at %d×: the body's text is at %v", scale, body)
		}
		if b := ts.bottomPanel.tabs["tab"]; b == nil || !b.On {
			t.Errorf("at %d×: the open tab's button isn't on", scale)
		}
		if got := ts.panelsPrefs(); got.BottomTab != "tab" || got.BottomH != 0 {
			t.Errorf("at %d×: the preferences have %+v", scale, got)
		}
		press(t, ts.w, collapseName)
		if !ts.regions.panel.Empty() || ts.bottomOpen() != "" || ts.regions.chart != px(56, 42, 930, 761) {
			t.Errorf("at %d×: after the collapse button the panel is at %v", scale, ts.regions.panel)
		}
		if got := ts.panelsPrefs(); got.BottomTab != "" {
			t.Errorf("at %d×: closed, the preferences have the tab %q", scale, got.BottomTab)
		}
		ts.openBottom("tab")
		ts.w.Frame()
		ts.closeBottom()
		ts.w.Frame()
		if !ts.regions.panel.Empty() {
			t.Errorf("at %d×: closeBottom left the panel at %v", scale, ts.regions.panel)
		}
		ts.openBottom("nothing")
		ts.w.Frame()
		if !ts.regions.panel.Empty() {
			t.Errorf("at %d×: a tab that isn't registered opened the panel", scale)
		}
	}
}

// A tab is in the strip while its Shown says so. One that isn't shown can't be opened, and when the open
// tab stops being shown the panel goes to the first that is, or closes with none.
func TestATabShownOnlyWhenItSays(t *testing.T) {
	var p, q testPage
	shown := false
	second := q.tab("second", "Second tab", 20)
	second.Shown = func(*Shell) bool { return shown }
	tryBottomTab(t, second)
	tryBottomTab(t, p.tab("first", "First tab", 10))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.openBottom("second")
	ts.w.Frame()
	if ts.bottomOpen() != "" {
		t.Fatal("a tab that isn't shown was opened")
	}
	ts.openBottom("first")
	ts.w.Frame()
	if _, ok := ts.w.FindButton("Second tab"); ok {
		t.Error("the strip has a tab whose Shown says no")
	}
	shown = true
	ts.w.Frame()
	first, second2 := button(t, ts.w, "First tab"), button(t, ts.w, "Second tab")
	if second2.Min.X != first.Max.X {
		t.Errorf("the tabs are at %v and %v, want one after the other in their order", first, second2)
	}
	press(t, ts.w, "Second tab")
	ts.w.Frame()
	if ts.bottomOpen() != "second" || q.frames == 0 {
		t.Fatalf("a click on the second tab left the panel on %q", ts.bottomOpen())
	}
	shown = false
	ts.w.Frame()
	ts.w.Frame()
	if ts.bottomOpen() != "first" {
		t.Errorf("when its tab went the panel is on %q, want the first shown", ts.bottomOpen())
	}
	if got := ts.panelsPrefs().BottomTab; got != "second" {
		t.Errorf("a tab that went by itself changed the preferences to %q", got)
	}
}

// The panel's top edge is a strip that drags its height: 1 px for 1 px, 100 dp at least, and written to the
// preferences when the button comes up (the side panel's strip, turned: measurements 6.3).
func TestDraggingTheBottomEdge(t *testing.T) {
	var p testPage
	tryBottomTab(t, p.tab("tab", "Test tab", 10))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.openBottom("tab")
	ts.w.Frame()
	ts.w.Move(300, float32(ts.regions.panel.Min.Y)-0.5)
	if got := ts.w.Cursor(); got != pointer.CursorNorthSouthResize {
		t.Errorf("the cursor on the panel's edge is %v", got)
	}
	ts.dragPanelEdge(-60, 6, true)
	if got := ts.regions.panel.Dy(); got != 360 {
		t.Fatalf("dragged 60 up the panel is %d high", got)
	}
	if got := ts.panelsPrefs().BottomH; got != 0 {
		t.Errorf("the height %d is in the preferences before the button is up", got)
	}
	ts.w.Send(mouseAt(pointer.Release, 256, float32(ts.regions.panel.Min.Y), 0))
	if got := ts.panelsPrefs().BottomH; got != 360 {
		t.Errorf("after the release the preferences have the height %d", got)
	}
	// Dragged far down it stops at 100.
	ts.dragPanelEdge(400, 8, false)
	if got := ts.regions.panel.Dy(); got != 100 {
		t.Errorf("dragged far down the panel is %d high, want 100", got)
	}
	if got := ts.panelsPrefs().BottomH; got != 100 {
		t.Errorf("the preferences have the height %d, want 100", got)
	}
	// A new window has the height.
	ts.Close()
	ts = openTestShell(t, "", ts.mem, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if got := ts.regions.panel.Dy(); got != 100 || ts.bottomOpen() != "tab" {
		t.Errorf("a new window has the panel %d high on %q", got, ts.bottomOpen())
	}
}

// The chart keeps 120 dp of height: the panel is no higher than leaves it that, gives way as the window
// gets lower, and closes when it can't have its 100, staying closed in a higher window until it is opened
// again. The width is the side panel's rule: the chart keeps 296.
func TestTheBottomPanelGivesWayToTheChart(t *testing.T) {
	var p testPage
	tryBottomTab(t, p.tab("tab", "Test tab", 10))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.openBottom("tab")
	ts.w.Frame()
	// Dragged to the window's top: 800 less the header's 42, the chart's 120, the bottom bar's 39 and the gap's 4.
	ts.dragPanelEdge(-700, 10, false)
	if got, chart := ts.regions.panel.Dy(), ts.regions.chart.Dy(); got != 595 || chart != 120 {
		t.Fatalf("dragged to the top the panel is %d high and the chart %d", got, chart)
	}
	if got := ts.panelsPrefs().BottomH; got != 595 {
		t.Errorf("the preferences have the height %d", got)
	}
	for _, c := range []struct{ window, panel, chart int }{{600, 395, 120}, {306, 101, 120}, {305, 100, 120}} {
		ts.w.Resize(image.Pt(1280, c.window))
		ts.w.Frame()
		if got, chart := ts.regions.panel.Dy(), ts.regions.chart.Dy(); got != c.panel || chart != c.chart {
			t.Errorf("in a window %d high the panel is %d and the chart %d, want %d and %d", c.window, got, chart, c.panel, c.chart)
		}
	}
	ts.w.Resize(image.Pt(1280, 304))
	ts.w.Frame()
	if !ts.regions.panel.Empty() || ts.regions.chart.Dy() != 304-42-39 {
		t.Fatalf("in a window too low for both the panel is at %v and the chart %d high", ts.regions.panel, ts.regions.chart.Dy())
	}
	ts.w.Resize(image.Pt(1280, 800))
	ts.w.Frame()
	if !ts.regions.panel.Empty() {
		t.Error("the panel came back by itself in a higher window")
	}
	if got := ts.panelsPrefs(); got.BottomH != 595 || got.BottomTab != "tab" {
		t.Errorf("the squeeze changed the preferences: %+v", got)
	}
	ts.openBottom("tab")
	ts.w.Frame()
	if got := ts.regions.panel.Dy(); got != 595 {
		t.Errorf("opened again the panel is %d high", got)
	}
	// A narrow window: the side panel gives way to the chart's 296 with the bottom panel open, as without.
	ts.w.Resize(image.Pt(700, 800))
	ts.w.Frame()
	if got := ts.regions.chart.Dx(); got != 296 || ts.regions.panel.Dx() != 296 {
		t.Errorf("in a window 700 wide the chart is %d wide and the panel %d", got, ts.regions.panel.Dx())
	}
}

// In a replay the toolbar's row stays right under the charts, then the bottom bar, then the panel, and the
// chart keeps its least height over the toolbar.
func TestThePanelUnderAReplay(t *testing.T) {
	var p testPage
	tryBottomTab(t, p.tab("tab", "Test tab", 10))
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	ts.openBottom("tab")
	ts.w.Frame()
	r, bar := ts.regions, ts.rp.bar.rect
	if r.panel.Min.Y != 500 || r.bottom != image.Rect(56, 457, 930, 496) || bar != image.Rect(56, 408, 930, 457) || r.chart.Max.Y != 408 {
		t.Fatalf("the chart ends at %d, the replay's toolbar is at %v, the bottom bar at %v and the panel at %v", r.chart.Max.Y, bar, r.bottom, r.panel)
	}
	ts.dragPanelEdge(-700, 10, false)
	if got, chart := ts.regions.panel.Dy(), ts.regions.chart.Dy(); chart != 120 || got != 595-49 {
		t.Errorf("dragged to the top during a replay the panel is %d high and the chart %d", got, chart)
	}
}

// The overlay panel (measurements 32.4): a page that opens in it covers the window's right half, the header
// and the rail too, over a window that is laid out as before. Its first button moves it to a split view,
// in which the window's own layout has the left part; Collapse hides it and the rail's button brings it
// back as it was; Close shuts it.
func TestTheOverlayPanelModes(t *testing.T) {
	var p testPage
	pg := p.page("over", "Overlay page", 50)
	pg.Overlay = true
	tryRailPage(t, pg)
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	plain := ts.regions
	press(t, ts.w, "Overlay page")
	ts.w.Frame()
	ov := &ts.over
	if ov.rect != image.Rect(640, 0, 1280, 800) || ts.regions != plain {
		t.Fatalf("the overlay is at %v, and the window's regions changed: %v", ov.rect, ts.regions != plain)
	}
	if want := image.Pt(640, 800-overlayHead); p.size != want {
		t.Errorf("the page has %v, want %v", p.size, want)
	}
	if _, ok := ts.w.Find("Overlay page"); !ok {
		t.Error("the overlay's head doesn't name the page")
	}
	if b := button(t, ts.w, splitName); b != image.Rect(676, 16, 710, 50) {
		t.Errorf("the split-view button is at %v", b)
	}
	if b := button(t, ts.w, overlayCloseName); b != image.Rect(1226, 16, 1260, 50) {
		t.Errorf("Close is at %v", b)
	}
	if b := button(t, ts.w, overlayCollapseName); b != image.Rect(1184, 16, 1218, 50) {
		t.Errorf("Collapse panel is at %v", b)
	}
	// What is under the overlay gets no click: a row of the watchlist is under its body.
	sym := ts.cur().shown.Symbol
	ts.w.Click(1000, 200)
	ts.w.Frame()
	if ts.host.Any() || ts.cur().shown.Symbol != sym {
		t.Errorf("a click on the overlay reached the window under it: the chart is on %s", ts.cur().shown.Symbol)
	}
	if got := ts.panelsPrefs().Overlay; got.Page != "over" || got.Mode != "" {
		t.Errorf("the preferences have %+v", got)
	}

	// Split view: the window's own layout takes 0 to 638 with its rail, and the panel 642 to 1280.
	press(t, ts.w, splitName)
	ts.w.Frame()
	if ov.rect != image.Rect(642, 0, 1280, 800) || ts.regions.rail != image.Rect(593, 42, 638, 800) || ts.regions.header.Max.X != 638 {
		t.Fatalf("split: the panel is at %v, the rail at %v and the header ends at %d", ov.rect, ts.regions.rail, ts.regions.header.Max.X)
	}
	if !ts.regions.side.Empty() {
		t.Errorf("split: the side panel is at %v, want closed as tradingview.com's is", ts.regions.side)
	}
	if _, ok := ts.w.FindButton(unsplitName); !ok {
		t.Error("split: the head's first button isn't Move split-view to overlay")
	}
	ts.w.Move(640, 400)
	if got := ts.w.Cursor(); got != pointer.CursorEastWestResize {
		t.Errorf("split: the cursor on the edge is %v", got)
	}
	// The edge drags the split, and the release remembers it.
	ts.w.Send(mouseAt(pointer.Press, 640, 400, pointer.ButtonPrimary), mouseAt(pointer.Move, 610, 400, pointer.ButtonPrimary), mouseAt(pointer.Release, 610, 400, 0))
	ts.w.Frame()
	if ov.rect.Min.X != 612 || ts.regions.rail.Max.X != 608 {
		t.Errorf("dragged 30 left the panel starts at %d and the rail ends at %d", ov.rect.Min.X, ts.regions.rail.Max.X)
	}
	// It stops where the window's own layout would lose its rail (6.3: under 601).
	ts.w.Send(mouseAt(pointer.Press, 610, 400, pointer.ButtonPrimary), mouseAt(pointer.Move, 300, 400, pointer.ButtonPrimary))
	if ov.rect.Min.X != 605 || ts.regions.rail.Max.X != 601 {
		t.Errorf("dragged far left the panel starts at %d and the rail ends at %d", ov.rect.Min.X, ts.regions.rail.Max.X)
	}
	ts.w.Send(mouseAt(pointer.Move, 610, 400, pointer.ButtonPrimary), mouseAt(pointer.Release, 610, 400, 0))
	ts.w.Frame()
	if got := ts.panelsPrefs().Overlay; got.Mode != "split" || got.Split != 668 {
		t.Errorf("split: the preferences have %+v", got)
	}

	// Collapsed: the window has its width back, the rail's button is marked and brings the panel back as it was.
	press(t, ts.w, overlayCollapseName)
	ts.w.Frame()
	if !ov.rect.Empty() || ts.regions.rail.Max.X != 1280 || !ov.collapsed {
		t.Fatalf("collapsed: the panel is at %v and the rail ends at %d", ov.rect, ts.regions.rail.Max.X)
	}
	frames := p.frames
	ts.w.Frame()
	if p.frames != frames {
		t.Error("a collapsed page is laid out")
	}
	press(t, ts.w, "Overlay page")
	ts.w.Frame()
	if ov.rect.Min.X != 612 || ov.collapsed || ov.mode != overlaySplit {
		t.Errorf("reopened from the rail the panel is at %v, collapsed %v", ov.rect, ov.collapsed)
	}

	// Back to the overlay, then closed.
	press(t, ts.w, unsplitName)
	ts.w.Frame()
	if ov.rect != image.Rect(640, 0, 1280, 800) || ts.regions.rail.Max.X != 1280 {
		t.Errorf("back in overlay mode the panel is at %v", ov.rect)
	}
	press(t, ts.w, overlayCloseName)
	ts.w.Frame()
	if !ov.rect.Empty() || ov.page != "" || ts.regions != plain {
		t.Errorf("closed: the panel is at %v on %q", ov.rect, ov.page)
	}
	if got := ts.panelsPrefs().Overlay; got.Page != "" || got.Mode != "" || got.Split != 668 {
		t.Errorf("closed: the preferences have %+v", got)
	}
}

// Under a dialog the overlay's page is laid out disabled, as the window under it is.
func TestTheOverlayUnderADialog(t *testing.T) {
	enabled := true
	tryRailPage(t, railPage{ID: "over", Name: "Overlay page", Order: 50, Overlay: true,
		Layout: func(_ *Shell, gtx layout.Context) layout.Dimensions {
			enabled = gtx.Enabled()
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}})
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openRailPage("over")
	ts.w.Frame()
	if !enabled {
		t.Fatal("the overlay's page is disabled with no dialog open")
	}
	press(t, ts.w, ticker(ts.shown.Symbol)) // symbol search, a modal dialog
	ts.w.Frame()
	if !ts.host.Modal() {
		t.Fatal("symbol search isn't open")
	}
	if enabled {
		t.Error("the overlay's page is enabled under a modal dialog")
	}
}
