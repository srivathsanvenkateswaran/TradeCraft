package shell

import (
	"image"
	"slices"
	"testing"

	"tradecraft/internal/desktop/pages"
)

// newsPageShell is a shell with the details' market, whose pages are collected in opened.
func newsPageShell(t *testing.T) (ts *testShell, opened *[]string) {
	t.Helper()
	var addrs []string
	m := newDetailsMarket()
	ts = openTestShellWith(t, detailsAAPLChart, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.Market = m
		cfg.OpenPage = func(addr string) { addrs = append(addrs, addr) }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleDetails(t)
	return ts, &addrs
}

// The details' "More news" opens News Flow with the chart's symbol's headlines, and the main menu's row the
// page as it is; both addresses are News Flow's.
func TestMoreNewsOpensTheSymbolsNewsFlow(t *testing.T) {
	ts, opened := newsPageShell(t)
	ts.scrollDetailsTo(t, detailsMoreNews)
	ts.w.Click(centre(ts.detailsText(t, detailsMoreNews)))
	ts.w.Frame()
	ts.menuXRow(t, MenuMain, "newsflow", "News Flow")
	if !slices.Equal(*opened, []string{"/news-flow/US-AAPL/", "/news-flow/"}) {
		t.Fatalf("opened %q", *opened)
	}
	for _, addr := range *opened {
		if !pages.Known(addr) {
			t.Errorf("no page takes %q", addr)
		}
	}
}
