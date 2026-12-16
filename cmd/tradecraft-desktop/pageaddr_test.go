package main

import "testing"

// A page whose own address changes, a symbol's page that learned its exchange, is kept at the new address:
// its tab has it, desktop.json has it, and no tab is added. An address no page takes is ignored.
func TestAPagesOwnAddressIsKept(t *testing.T) {
	made := tryPages(t)
	d, _, screens, _ := twoDesk(t)
	w := d.wins[0]
	d.openPage(w.tabs[0], "/screener/us-aapl/")
	screens[0].Frame()
	screens[0].Frame()
	if len(*made) != 1 {
		t.Fatalf("%d pages were made", len(*made))
	}
	pg := (*made)[0]
	pg.addr = "/screener/nasdaq-aapl/"
	screens[0].Frame()
	if got := w.tabs[1].page; got != "/screener/nasdaq-aapl/" || len(w.tabs) != 3 || len(*made) != 1 {
		t.Fatalf("the tab is at %q among %d tabs, %d pages made", got, len(w.tabs), len(*made))
	}
	if p := savedPrefs(t, d); p.Windows[0].Tabs[1].Page != "/screener/nasdaq-aapl/" {
		t.Errorf("desktop.json has the page at %q", p.Windows[0].Tabs[1].Page)
	}
	pg.addr = "/nowhere/"
	screens[0].Frame()
	if got := w.tabs[1].page; got != "/screener/nasdaq-aapl/" {
		t.Errorf("an address no page takes moved the tab to %q", got)
	}
}
