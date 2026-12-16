package webapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// The server serves the page for the addresses of pages under /app, beside the chart's: the page itself
// reads its address and shows the page, or says that there is none. Files and odd paths are as before.
func TestTheServerServesPageAddresses(t *testing.T) {
	h := Handler(fstest.MapFS{"index.html": {Data: []byte("<html>the page</html>")}})
	for path, want := range map[string]int{
		"/app/screener/": 200, "/app/screener": 200, "/app/screener/etf/": 200, "/app/heatmap/stock/": 200, "/app/news-flow/": 200,
		"/app/symbols/NASDAQ-AAPL/financials-overview/": 200, "/app/not-built-yet/": 200,
		"/app/": 200, "/app/chart/abc123/": 200,
		"/app/missing.js": 404, "/app/a/b/c/d/e/f/": 404, "/app/a%20b/": 404, "/app/.env": 404, "/app/x/.git/": 404, "/app//x/": 404, "/app/chart/": 404, "/app/chart/a/b/": 404,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("GET %s is %d, want %d", path, rec.Code, want)
			continue
		}
		if want == 200 && (!strings.Contains(rec.Body.String(), "the page") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html")) {
			t.Errorf("GET %s isn't the page: %s %q", path, rec.Header().Get("Content-Type"), rec.Body.String())
		}
	}
}
