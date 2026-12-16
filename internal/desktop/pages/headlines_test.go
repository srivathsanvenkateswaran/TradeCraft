package pages

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/market"
)

// A headline's row has its provider and how old it is on a muted line, and its title under it.
func TestAHeadlineRow(t *testing.T) {
	env, _ := testEnv()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	it := market.NewsItem{Title: "Apple ships a thing", Source: "Reuters", Time: now.Add(-3 * time.Hour), URL: "https://example.com/a"}
	var d layout.Dimensions
	w := kittest.New(t, image.Pt(600, 200), 1, func(gtx layout.Context) { d = HeadlineRow(gtx, env.Theme, it, now) })
	w.Frame()
	for _, text := range []string{"3 hours ago · Reuters", it.Title} {
		if _, ok := w.Find(text); !ok {
			t.Errorf("the row doesn't say %q", text)
		}
	}
	if d.Size != image.Pt(600, HeadlineRowHeight) {
		t.Errorf("the row is %v, want 600 × %d", d.Size, HeadlineRowHeight)
	}
	for d, want := range map[time.Duration]string{20 * time.Second: "just now", 13 * time.Minute: "13 minutes ago", time.Hour: "1 hour ago", 50 * time.Hour: "2 days ago"} {
		if got := HeadlineAge(d); got != want {
			t.Errorf("%v old is %q, want %q", d, got, want)
		}
	}
	if got := HeadlineMeta(market.NewsItem{Source: "AP"}, now); got != "AP" {
		t.Errorf("a headline without a time has %q", got)
	}
}

// A click on a headline opens its publisher's page with the link the feed gave, and nothing else is asked.
func TestAClickOpensThePublisher(t *testing.T) {
	var opened []string
	open := func(u string) { opened = append(opened, u) }
	if !OpenHeadline(open, market.NewsItem{Title: "A", URL: "https://example.com/a?b=1"}) {
		t.Fatal("a headline with a web link didn't open")
	}
	if len(opened) != 1 || opened[0] != "https://example.com/a?b=1" {
		t.Errorf("opened %q", opened)
	}
	if OpenHeadline(nil, market.NewsItem{URL: "https://example.com/a"}) {
		t.Error("a headline opened without anything to open it")
	}
}

// Only a web page is opened from a feed's link.
func TestOnlyHTTPLinksOpen(t *testing.T) {
	var opened []string
	open := func(u string) { opened = append(opened, u) }
	for _, bad := range []string{"javascript:alert(1)", "file:///etc/passwd", "//example.com/a", "/a", "", "https://", "mailto:a@b.c", "https://user:pw@example.com/"} {
		if OpenHeadline(open, market.NewsItem{Title: "X", URL: bad}) || WebURL(bad) != "" {
			t.Errorf("%q opens", bad)
		}
	}
	if len(opened) != 0 {
		t.Errorf("opened %q", opened)
	}
}
