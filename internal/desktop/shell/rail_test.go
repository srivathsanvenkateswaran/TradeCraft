package shell

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
)

// testPage is a rail page that counts its frames and says what it was laid out in.
type testPage struct {
	frames int
	size   image.Point
	hidden []bool // what Hidden was told, in order
	icons  int
}

func (p *testPage) page(id, name string, order int) railPage {
	return railPage{
		ID: id, Name: name, Order: order,
		Icon: func(layout.Context, color.NRGBA) { p.icons++ },
		Layout: func(s *Shell, gtx layout.Context) layout.Dimensions {
			p.frames++
			p.size = gtx.Constraints.Max
			return s.th.Label(gtx, "body of "+id, kit.Roomy, s.th.Text)
		},
		Hidden: func(_ *Shell, hidden bool) { p.hidden = append(p.hidden, hidden) },
	}
}

// panelsPrefs is the preferences' panels object.
func (ts *testShell) panelsPrefs() (p PanelsPrefs) {
	ts.prefs.view(func(pr *Prefs) { p = pr.Panels })
	return p
}

// The rail has the registered pages' buttons in their order: Watchlist, which registers itself at 10, then
// a page at 20, 46 dp lower (measurements 6.3). A page from 40 on is under the room left, at the rail's foot (P).
func TestTheRailListsRegisteredPagesInOrder(t *testing.T) {
	var foot, second testPage
	tryRailPage(t, foot.page("late", "Late page", 50))
	tryRailPage(t, second.page("test", "Test page", 20))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if b, want := button(t, ts.w, railName), image.Rect(1235, 44, 1279, 88); b != want {
		t.Errorf("Watchlist's button is at %v, want %v", b, want)
	}
	if b, want := button(t, ts.w, "Test page"), image.Rect(1235, 90, 1279, 134); b != want {
		t.Errorf("the page at 20 has its button at %v, want %v", b, want)
	}
	if b, want := button(t, ts.w, "Late page"), image.Rect(1235, 754, 1279, 798); b != want {
		t.Errorf("the page at 50 has its button at %v, want %v at the rail's foot", b, want)
	}
	if second.icons == 0 || foot.icons == 0 {
		t.Error("a page's icon wasn't drawn")
	}
	// The registry's own order doesn't depend on who registered first.
	var ids []string
	for _, p := range railPages.list() {
		if p.ID == "watchlist" || p.ID == "test" || p.ID == "late" { // the app's own pages are between them
			ids = append(ids, p.ID)
		}
	}
	if len(ids) != 3 || ids[0] != "watchlist" || ids[1] != "test" || ids[2] != "late" {
		t.Errorf("the pages are %v", ids)
	}
}

// A page that isn't shown has no button.
func TestARailPageThatIsntShownHasNoButton(t *testing.T) {
	var p testPage
	pg := p.page("test", "Test page", 20)
	shown := false
	pg.Shown = func(*Shell) bool { return shown }
	tryRailPage(t, pg)
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if _, ok := ts.w.FindButton("Test page"); ok {
		t.Fatal("a page whose Shown says no has a button")
	}
	shown = true
	ts.w.Frame()
	button(t, ts.w, "Test page")
}

// A button with a menu opens the menu under the pointer's button and no page: the panel stays as it was.
func TestARailMenuButtonOpensAMenu(t *testing.T) {
	tryRailPage(t, railPage{ID: "menu", Name: "Menu page", Order: 20, Icon: func(layout.Context, color.NRGBA) {},
		Menu: func(*Shell) []kit.MenuItem { return []kit.MenuItem{{Label: "First row"}, {Label: "Second row"}} }})
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	before := ts.regions
	press(t, ts.w, "Menu page")
	ts.w.Frame()
	if _, ok := ts.w.Find("Second row"); !ok || !ts.side.menu.IsOpen(&ts.host) {
		t.Fatal("the button's menu isn't open")
	}
	if ts.regions != before || ts.side.page != "watchlist" {
		t.Errorf("the menu's button changed the panel: page %q, regions %v", ts.side.page, ts.regions)
	}
}

// A click on a page's button shows the page in the panel in the watchlist's place, as wide as the panel
// was; the watchlist asks for no more quotes. A click on the open page's button closes the panel, and
// Watchlist's button brings the watchlist back.
func TestOpeningAPageReplacesTheWatchlist(t *testing.T) {
	var p testPage
	tryRailPage(t, p.page("test", "Test page", 20))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if p.frames != 0 || !ts.watchShown() {
		t.Fatalf("before the click the page had %d frames and the watchlist shows %v", p.frames, ts.watchShown())
	}
	press(t, ts.w, "Test page")
	ts.w.Frame()
	if p.frames == 0 || p.size != ts.regions.side.Size() || ts.regions.side.Dx() != 300 {
		t.Fatalf("the page was laid out %d times in %v, the panel is %v", p.frames, p.size, ts.regions.side)
	}
	if _, ok := ts.w.Find("body of test"); !ok {
		t.Error("the page's text isn't on screen")
	}
	if ts.watchShown() || ts.watchlist.feed.running {
		t.Error("the watchlist still shows or still asks for quotes under the page")
	}
	if _, ok := ts.w.FindButton("Add symbol"); ok {
		t.Error("the watchlist's head is drawn under the page")
	}
	if b := ts.side.buttons["test"]; b == nil || !b.On || ts.side.buttons["watchlist"].On {
		t.Error("the open page's button isn't the one that is on")
	}
	press(t, ts.w, "Test page")
	if !ts.regions.side.Empty() {
		t.Fatalf("a click on the open page's button left the panel at %v", ts.regions.side)
	}
	press(t, ts.w, railName)
	if ts.regions.side.Dx() != 300 || !ts.watchShown() {
		t.Errorf("Watchlist's button shows the panel at %v with the watchlist %v", ts.regions.side, ts.watchShown())
	}
	// openRailPage is what a menu row or a key calls.
	ts.openRailPage("test")
	ts.w.Frame()
	if ts.side.page != "test" || ts.regions.side.Empty() {
		t.Errorf("openRailPage left the page %q and the panel %v", ts.side.page, ts.regions.side)
	}
}

// A page's head is drawn over its body, which has the rest of the panel.
func TestARailPagesHead(t *testing.T) {
	var p testPage
	pg := p.page("test", "Test page", 20)
	pg.Head = func(s *Shell, gtx layout.Context) layout.Dimensions {
		s.th.Label(gtx, "the head", kit.Roomy, s.th.Text)
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(48))}
	}
	tryRailPage(t, pg)
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.openRailPage("test")
	ts.w.Frame()
	side := ts.regions.side
	if want := image.Pt(side.Dx(), side.Dy()-48); p.size != want {
		t.Errorf("under a head of 48 the body has %v, want %v", p.size, want)
	}
	head, _ := ts.w.Find("the head")
	body, _ := ts.w.Find("body of test")
	if head.Min.Y != side.Min.Y || body.Min.Y != side.Min.Y+48 {
		t.Errorf("the head is at %v and the body at %v in a panel at %v", head, body, side)
	}
}

// The open page is in the preferences, and the next window opens on it. A page the build doesn't have, or
// one that isn't shown, is the watchlist.
func TestTheOpenPageIsRemembered(t *testing.T) {
	var p testPage
	tryRailPage(t, p.page("test", "Test page", 20))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	press(t, ts.w, "Test page")
	if got := ts.panelsPrefs().SidePage; got != "test" {
		t.Fatalf("the preferences have the page %q", got)
	}
	ts.Close()
	b, _ := ts.mem.saved()
	if !sameJSON(t, b, `{"sideOpen":true,"panels":{"sidePage":"test"}}`) {
		t.Errorf("saved %s", b)
	}
	ts = openTestShell(t, "", ts.mem, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if ts.side.page != "test" || p.frames == 0 {
		t.Errorf("the next window is on %q", ts.side.page)
	}
	press(t, ts.w, railName)
	if got := ts.panelsPrefs().SidePage; got != "" {
		t.Errorf("back on the watchlist the preferences have %q", got)
	}
	for _, js := range []string{`{"panels":{"sidePage":"gone"}}`, `{"panels":{"sidePage":7,"kept":1}}`} {
		ts = openTestShell(t, "", &memPrefs{b: []byte(js)}, image.Pt(1280, 800), 1)
		if ts.side.page != "watchlist" || !ts.watchShown() {
			t.Errorf("on %s the window is on %q", js, ts.side.page)
		}
	}
	// What the build doesn't know of the panels object is kept.
	ts.setSideWidth(250)
	ts.Close()
	if b, _ := ts.mem.saved(); !sameJSON(t, b, `{"sideW":250,"panels":{"sidePage":7,"kept":1}}`) {
		t.Errorf("an unknown key of panels wasn't kept: %s", b)
	}
}

// Two tabs on one set of preferences: a page opened in one leaves the other on its own, and a third tab
// opens on the page that was opened last.
func TestTwoTabsKeepTheirOwnPages(t *testing.T) {
	var p, q testPage
	tryRailPage(t, p.page("test", "Test page", 20))
	tryRailPage(t, q.page("other", "Other page", 30))
	var bt testPage
	tryBottomTab(t, bt.tab("tab", "Test tab", 10))
	mem := &memPrefs{}
	shared := OpenSharedPrefs(mem)
	t.Cleanup(shared.Close)
	a := openTestShellWith(t, "", nil, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Prefs, c.SharedPrefs = nil, shared })
	open := func() *testShell {
		return openShellOn(t, a.store, nil, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Prefs, c.SharedPrefs = nil, shared })
	}
	b := open()
	press(t, a.w, "Test page")
	b.w.Frame()
	if a.side.page != "test" || b.side.page != "watchlist" {
		t.Fatalf("after a click in the first tab the tabs are on %q and %q", a.side.page, b.side.page)
	}
	press(t, b.w, "Other page")
	b.openBottom("tab")
	b.w.Frame()
	a.w.Frame()
	if a.side.page != "test" || b.side.page != "other" || a.bottomOpen() != "" || b.bottomOpen() != "tab" {
		t.Fatalf("the tabs are on %q and %q, their bottom panels on %q and %q", a.side.page, b.side.page, a.bottomOpen(), b.bottomOpen())
	}
	c := open()
	c.w.Frame()
	if c.side.page != "other" || c.bottomOpen() != "tab" {
		t.Errorf("a third tab opens on %q with the bottom panel on %q, want the last ones", c.side.page, c.bottomOpen())
	}
}

// A hidden tab's page is told so and is laid out no more; shown again it is told, and drawn.
func TestAHiddenTabsPanelAsksForNothing(t *testing.T) {
	var p, bt testPage
	tryRailPage(t, p.page("test", "Test page", 20))
	tryBottomTab(t, bt.tab("tab", "Test tab", 10))
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openRailPage("test")
	ts.openBottom("tab")
	ts.w.Frame()
	ts.SetHidden(true)
	if len(p.hidden) != 1 || !p.hidden[0] || len(bt.hidden) != 1 || !bt.hidden[0] {
		t.Fatalf("hidden, the page was told %v and the tab %v", p.hidden, bt.hidden)
	}
	woke := len(ts.data.woke)
	ts.cfg.Wake() // what a panel's goroutine does when its answer came
	if len(ts.data.woke) != woke {
		t.Error("a hidden tab's panel woke the window")
	}
	ts.SetHidden(false)
	frames := p.frames
	ts.w.Frame()
	if len(p.hidden) != 2 || p.hidden[1] || len(bt.hidden) != 2 || bt.hidden[1] || p.frames == frames {
		t.Errorf("shown again, the page was told %v and the tab %v, and the page drew %d more frames", p.hidden, bt.hidden, p.frames-frames)
	}
	// A page or a tab opened while the shell's tab is hidden is told that it is hidden, and the one it
	// replaces that it isn't the one any more.
	var q, bt2 testPage
	tryRailPage(t, q.page("other", "Other page", 30))
	tryBottomTab(t, bt2.tab("tab2", "Second tab", 20))
	ts.openRailPage("test")
	ts.openBottom("tab")
	ts.w.Frame()
	p.hidden, bt.hidden = nil, nil
	ts.SetHidden(true)
	ts.openRailPage("other")
	ts.openBottom("tab2")
	if len(q.hidden) != 1 || !q.hidden[0] || len(bt2.hidden) != 1 || !bt2.hidden[0] {
		t.Errorf("opened while hidden, the page was told %v and the tab %v, want hidden", q.hidden, bt2.hidden)
	}
	if len(p.hidden) != 2 || p.hidden[1] || len(bt.hidden) != 2 || bt.hidden[1] {
		t.Errorf("replaced while hidden, the page was told %v and the tab %v, want hidden and then not", p.hidden, bt.hidden)
	}
	ts.SetHidden(false)
	ts.w.Frame()
	p.hidden, bt.hidden = []bool{true, false}, []bool{true, false}
	// A page that isn't open is told nothing.
	ts.openRailPage("watchlist")
	ts.closeBottom()
	ts.w.Frame()
	ts.SetHidden(true)
	ts.SetHidden(false)
	if len(p.hidden) != 2 || len(bt.hidden) != 2 {
		t.Errorf("a closed page was told %v and a closed tab %v", p.hidden, bt.hidden)
	}
}
