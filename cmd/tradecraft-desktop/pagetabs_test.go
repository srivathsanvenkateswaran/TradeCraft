package main

import (
	"slices"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/macmenu"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/pages/screener"
)

// deskPage is a page that counts its frames.
type deskPage struct {
	env    pages.Env
	addr   string
	frames int
	closed bool
	can    map[pages.EditOp]bool // the Edit commands it takes
	edits  []pages.EditOp
}

func (p *deskPage) CanEdit(op pages.EditOp) bool           { return p.can[op] }
func (p *deskPage) Edit(_ layout.Context, op pages.EditOp) { p.edits = append(p.edits, op) }

func (p *deskPage) Title() string { return "Screener" }
func (p *deskPage) Addr() string  { return p.addr }
func (p *deskPage) Layout(gtx layout.Context) layout.Dimensions {
	p.frames++
	return layout.Dimensions{Size: gtx.Constraints.Max}
}
func (p *deskPage) Close() { p.closed = true }

// tryPages registers a page kind at /screener/ for the test, in the screener's place, and returns the pages
// it made. The screener is back when the test ends.
func tryPages(t *testing.T) *[]*deskPage {
	t.Helper()
	var made []*deskPage
	pages.Unregister("/screener/")
	pages.Register("/screener/", func(env pages.Env, addr string) pages.Page {
		p := &deskPage{env: env, addr: addr}
		made = append(made, p)
		return p
	})
	t.Cleanup(func() {
		pages.Unregister("/screener/")
		pages.Register("/screener/", func(env pages.Env, addr string) pages.Page { return screener.New(env, addr, screener.Options{}) })
	})
	return &made
}

func pagesOf(w *deskWindow) []string {
	var out []string
	for _, t := range w.tabs {
		out = append(out, t.layout+t.page)
	}
	return out
}

// A shell's OpenPage opens a page in a tab of its window, after the tab that asked: shown, with the page's
// title in the strip, no layout and no colour tag. Hidden it is laid out no more; it moves to another
// window, closes and is reopened as a page.
func TestATabHoldsAPage(t *testing.T) {
	made := tryPages(t)
	d, _, screens, changes := twoDesk(t)
	w := d.wins[0]
	d.openPage(w.tabs[0], "/screener/")
	screens[0].Frame()
	screens[0].Frame()
	if got := pagesOf(w); !slices.Equal(got, []string{"A", "/screener/", "B"}) || w.active != 1 {
		t.Fatalf("the tabs are %v, shown %d", got, w.active)
	}
	if len(*made) != 1 || (*made)[0].frames == 0 || (*made)[0].env.Theme == nil || (*made)[0].env.Market == nil {
		t.Fatalf("the page wasn't made or laid out with its environment: %+v", *made)
	}
	pg := (*made)[0]
	tab := w.tabs[1]
	if look := d.tabLook(tab); look.Title != "Screener" || look.Unsaved || look.Symbol != "" || tab.color != "" {
		t.Errorf("the page's tab looks %+v", look)
	}
	if _, ok := screens[0].Find("Screener"); !ok {
		t.Error("the strip doesn't show the page's title")
	}
	if changes.Load() != 0 {
		t.Errorf("opening a page wrote the state %d times", changes.Load())
	}
	// The same page asked for again shows its tab.
	w.show(0)
	screens[0].Frame()
	frames := pg.frames
	screens[0].Frame()
	if pg.frames != frames {
		t.Error("a hidden page is laid out")
	}
	d.openPage(w.tabs[0], "screener")
	screens[0].Frame()
	if len(w.tabs) != 3 || w.active != 1 {
		t.Errorf("asking for the open page again left %v, shown %d", pagesOf(w), w.active)
	}
	// Its menu has no tab linking, and its saved tab has the page.
	if items := w.tabMenuItems(1); len(items) != 6 {
		t.Errorf("the page tab's menu has %d rows, want the six without tab linking", len(items))
	}
	if p := savedPrefs(t, d); len(p.Windows[0].Tabs) != 3 || p.Windows[0].Tabs[1].Page != "/screener/" || p.Windows[0].Tabs[1].Layout != "" {
		t.Errorf("desktop.json has the tabs %+v", p.Windows[0].Tabs)
	}
	// To the other window and back in sight there.
	other := d.wins[1]
	d.send(w.removeTab(1, true), other, 1)
	screens[0].Frame()
	screens[1].Frame()
	screens[1].Frame()
	if got := pagesOf(other); !slices.Equal(got, []string{"B", "/screener/"}) || other.shown() != tab || pg.closed {
		t.Fatalf("moved, the other window's tabs are %v", got)
	}
	// Closed, and reopened as a page.
	other.closeTab(1)
	screens[1].Frame()
	if !pg.closed || len(other.tabs) != 1 {
		t.Fatalf("closing left %v, the page closed %v", pagesOf(other), pg.closed)
	}
	d.menuDo(macmenu.ReopenTab)
	screens[0].Frame() // the command goes through the window that has the keyboard
	screens[1].Frame()
	screens[1].Frame()
	if got := pagesOf(other); !slices.Equal(got, []string{"B", "/screener/"}) || len(*made) != 2 {
		t.Errorf("reopened, the tabs are %v and %d pages were made", got, len(*made))
	}
	// Duplicate tab makes a second tab on the page.
	other.duplicateTab(1)
	screens[1].Frame()
	if got := pagesOf(other); !slices.Equal(got, []string{"B", "/screener/", "/screener/"}) {
		t.Errorf("duplicated, the tabs are %v", got)
	}
}

// A page tab in desktop.json comes back at launch, also as the shown tab, and an address no kind takes
// shows the not-found page.
func TestAPageTabIsRestoredAtLaunch(t *testing.T) {
	made := tryPages(t)
	const prefs = `{"windows":[{"frame":[100,80,1000,700],"mode":"windowed","tabs":[{"layout":"A"},{"page":"/screener/etf/","kept":1},{"page":"/gone/"}],"active":1}]}`
	d, _, _ := deskOn(t, deskLayouts, prefs, offlineData{}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	s.Frame()
	if got := pagesOf(w); !slices.Equal(got, []string{"A", "/screener/etf/", "/gone/"}) || w.active != 1 {
		t.Fatalf("the tabs are %v, shown %d", got, w.active)
	}
	if len(*made) != 1 || (*made)[0].addr != "/screener/etf/" || (*made)[0].frames == 0 {
		t.Fatalf("the shown page wasn't made: %+v", *made)
	}
	// With a page shown in every window, the first chart tab has the launch's shell, hidden.
	if sh := w.tabs[0].sh; sh == nil || !sh.Hidden() || d.shell != sh {
		t.Error("the launch has no hidden shell on the first chart tab")
	}
	w.show(2)
	s.Frame()
	s.Frame()
	if _, ok := w.tabs[2].pt.pg.(*pages.NotFound); !ok {
		t.Errorf("an unknown address shows %T", w.tabs[2].pt.pg)
	}
	w.show(1)
	s.Frame()
	if p := savedPrefs(t, d); p.Windows[0].Tabs[1].Page != "/screener/etf/" || string(p.Windows[0].Tabs[1].Extra["kept"]) != "1" {
		t.Errorf("saved again, the page's tab is %+v", p.Windows[0].Tabs[1])
	}
}

// A symbol clicked on a page shows on the last chart tab used: the window's last shown chart tab, which
// comes into sight with the symbol.
func TestOpenFromAPageShowsTheLastChartTab(t *testing.T) {
	made := tryPages(t)
	d, _, screens, _ := twoDesk(t)
	w := d.wins[0] // tabs A and B, B shown
	d.openPage(w.tabs[1], "/screener/")
	screens[0].Frame()
	screens[0].Frame()
	if w.active != 2 || len(*made) != 1 {
		t.Fatalf("the page isn't shown: %v, %d", pagesOf(w), w.active)
	}
	(*made)[0].env.Open("US:NVDA")
	for range 3 {
		screens[0].Frame()
	}
	if w.active != 1 || w.shown().layout != "B" {
		t.Fatalf("after a symbol's click the shown tab is %d of %v", w.active, pagesOf(w))
	}
	if sym, _, _ := paneOf(d, "B"); sym != "US:NVDA" {
		t.Errorf("layout B's chart is on %s", sym)
	}
	// Go to the chart's address shows the chart tab too, and another address replaces the page in its tab.
	w.show(2)
	screens[0].Frame()
	(*made)[0].env.Go("/screener/etf/")
	screens[0].Frame()
	screens[0].Frame()
	if len(*made) != 2 || w.tabs[2].page != "/screener/etf/" || !(*made)[0].closed || len(w.tabs) != 3 {
		t.Errorf("Go to another page left %v", pagesOf(w))
	}
	(*made)[1].env.Go(pages.ChartAddr)
	screens[0].Frame()
	if w.active != 1 {
		t.Errorf("Go to the chart shows tab %d", w.active)
	}
}

// With a page tab shown, the menu bar's Edit commands go to the page, when it takes them, and to no chart
// tab that is out of sight; Settings… and the themes show the window's last chart tab and act there. ⌘T
// opens a chart tab, and the page's tab asks nothing before it closes.
func TestMenuCommandsOnAPageTab(t *testing.T) {
	made := tryPages(t)
	d, _, screens, _ := twoDesk(t)
	w := d.wins[0]
	d.wins[0].config(modeWindowed, true)
	screens[0].Frame()
	d.openPage(w.tabs[1], "/screener/")
	screens[0].Frame()
	screens[0].Frame()
	pg := (*made)[0]
	if sh := d.focusedShell(); sh != nil {
		t.Fatalf("with a page shown the focused shell is %p, want none: a hidden chart tab takes no command", sh)
	}
	// The page takes Copy and Select all, and nothing else.
	pg.can = map[pages.EditOp]bool{pages.EditCopy: true, pages.EditSelectAll: true}
	screens[0].Frame()
	for c, want := range map[macmenu.Command]bool{macmenu.Copy: true, macmenu.SelectAll: true, macmenu.Paste: false, macmenu.Undo: false, macmenu.Settings: true, macmenu.ThemeDark: true} {
		if got := d.menuEnabled(c); got != want {
			t.Errorf("on a page tab command %v is enabled %v, want %v", c, got, want)
		}
	}
	d.menuDo(macmenu.Copy)
	d.menuDo(macmenu.Undo) // the page doesn't take it: it goes nowhere
	screens[0].Frame()
	screens[0].Frame()
	if !slices.Equal(pg.edits, []pages.EditOp{pages.EditCopy}) || w.active != 2 {
		t.Errorf("the page got %v and the shown tab is %d", pg.edits, w.active)
	}
	if d.unsavedAlone(w.tabs[2]) || d.shownElsewhere(w.tabs[0], "") {
		t.Error("a page tab counts as a layout with unsaved changes, or as a tab on no layout")
	}
	// Settings… shows the last chart tab and opens there.
	d.menuDo(macmenu.Settings)
	for range 3 {
		screens[0].Frame()
	}
	if w.active != 1 || w.shown().isPage() {
		t.Fatalf("after Settings… the shown tab is %d of %v", w.active, pagesOf(w))
	}
	if _, ok := screens[0].Find("Canvas"); !ok {
		t.Error("Settings… didn't open on the chart tab")
	}
	// A page that takes no edits has the Edit menu off.
	plain := (*made)[0]
	plain.can = nil
	w.show(2)
	screens[0].Frame()
	screens[0].Frame()
	if d.menuEnabled(macmenu.Copy) {
		t.Error("Copy is enabled on a page that takes no edits")
	}
	w.newTab()
	screens[0].Frame()
	if len(w.tabs) != 4 || w.shown().page != "" || w.shown().layout == "" {
		t.Errorf("a new tab from a page tab left %v", pagesOf(w))
	}
}

// Quitting ends the pages too, and a symbol's click whose chart tab has gone meanwhile opens a new chart tab.
func TestPagesEndAtTheQuitAndAGoneChartTabIsReplaced(t *testing.T) {
	made := tryPages(t)
	d, _, screens, _ := twoDesk(t)
	w := d.wins[0]
	d.openPage(w.tabs[1], "/screener/")
	screens[0].Frame()
	screens[0].Frame()
	pg := (*made)[0]
	// The last chart tab (B) and the other one are closed behind the page's back.
	last := w.lastChart
	for i := len(w.tabs) - 1; i >= 0; i-- {
		if !w.tabs[i].isPage() {
			w.closeTabNow(i)
		}
	}
	d.wins[1].closeWindow()
	screens[0].Frame()
	if len(w.tabs) != 1 || containsTab(w.tabs, last) {
		t.Fatalf("the tabs are %v", pagesOf(w))
	}
	pg.env.Open("US:NVDA")
	for range 4 {
		screens[0].Frame()
	}
	if len(w.tabs) != 2 || w.shown().isPage() {
		t.Fatalf("after a symbol's click with no chart tab left the tabs are %v, shown %d", pagesOf(w), w.active)
	}
	if sym, _, _ := paneOf(d, w.shown().layout); sym != "US:NVDA" {
		t.Errorf("the new tab's chart is on %s", sym)
	}
	d.close()
	if !pg.closed {
		t.Error("the quit left the page open")
	}
}
