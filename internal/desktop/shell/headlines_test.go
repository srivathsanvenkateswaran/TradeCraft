package shell

import (
	"testing"
	"time"

	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
)

// A headline's row has its title, its source and how old it is, and where a click goes.
func TestHeadlineRows(t *testing.T) {
	s := &Shell{cfg: Config{Now: func() time.Time { return testStart }}}
	rows := s.headlineRows([]market.NewsItem{
		{Title: "A", Source: "Reuters", URL: "https://example.com/a", Time: testStart.Add(-13 * time.Minute)},
		{Title: "B", Time: testStart.Add(-25 * time.Hour)},
		{Title: "C", Source: "AP"},
	})
	want := []headlineRow{{"A", "Reuters · 13 minutes ago", "https://example.com/a"}, {"B", "1 day ago", ""}, {"C", "AP", ""}}
	for i, r := range rows {
		if r != want[i] {
			t.Errorf("row %d is %+v, want %+v", i, r, want[i])
		}
	}
	// Only a web page is opened from a feed's link: an absolute http or https URL with a host and no user.
	for _, bad := range []string{"file:///Applications/Calculator.app", "javascript:alert(1)", "/api/state", "//elsewhere.example/x",
		"-a Calculator", "ms-settings:", "https://user@elsewhere.example/", "https:///nohost", "ftp://elsewhere.example/", " https://elsewhere.example/"} {
		if r := s.headlineRows([]market.NewsItem{{Title: "X", URL: bad}}); r[0].URL != "" {
			t.Errorf("%q is opened as %q", bad, r[0].URL)
		}
	}
	for _, good := range []string{"https://example.com/a?x=1&y=2", "HTTP://example.com/b"} {
		if r := s.headlineRows([]market.NewsItem{{Title: "X", URL: good}}); r[0].URL == "" {
			t.Errorf("%q isn't opened", good)
		}
	}
	for d, w := range map[time.Duration]string{30 * time.Second: "just now", time.Minute: "1 minute ago", 2 * time.Hour: "2 hours ago", 72 * time.Hour: "3 days ago"} {
		if got := pages.HeadlineAge(d); got != w {
			t.Errorf("%v is %q, want %q", d, got, w)
		}
	}
}
