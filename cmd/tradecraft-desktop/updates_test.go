package main

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/update"
)

// Two windows with two tabs each: the process asks GitHub once, and one tab, the focused window's shown
// one, shows the notice.
func TestOneNoticeForAllTabs(t *testing.T) {
	var asked atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"https://example.test/r","draft":false,"prerelease":false}`))
	}))
	defer gh.Close()
	d, _, screens, _ := twoDesk(t)
	for _, w := range d.wins {
		w.newTab()
	}
	for _, s := range screens {
		s.Frame()
	}
	d.setFocus(d.wins[1])
	d.startUpdates(updateSetup{current: "0.1.0", api: gh.URL, client: gh.Client(), first: time.Millisecond, retry: 5 * time.Millisecond})
	deadline := time.Now().Add(5 * time.Second)
	shown := func(i int) bool { _, ok := screens[i].Find("TradeCraft 0.2.0 is available."); return ok }
	for !shown(1) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		for _, s := range screens {
			s.Frame()
		}
	}
	if !shown(1) {
		t.Fatal("the focused window shows no notice")
	}
	if shown(0) {
		t.Error("the other window shows the notice too")
	}
	// The other tab of the focused window has none either.
	w := d.wins[1]
	other := 0
	if w.active == 0 {
		other = 1
	}
	w.show(other)
	screens[1].Frame()
	screens[1].Frame()
	if shown(1) {
		t.Error("another tab of the window shows the notice")
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("GitHub was asked %d times", n)
	}
	if got := d.shell.DesktopPrefs().Updates.Announced; got != "0.2.0" {
		t.Errorf("desktop.updates.announced is %q", got)
	}
	d.stopUpdates()
}

func TestTheSiteIsTheUpdatePackages(t *testing.T) {
	if update.Site != "https://srivathsanvenkateswaran.github.io/TradeCraft/" {
		t.Errorf("update.Site is %s", update.Site)
	}
}
