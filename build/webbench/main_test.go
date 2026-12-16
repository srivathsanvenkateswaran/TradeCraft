package main

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// openTest is webbench's server with a page of two files, behind httptest. do sends a request and returns the
// answer with its body.
func openTest(t *testing.T, fresh bool) (do func(method, path, body string, header ...string) (*http.Response, string)) {
	t.Helper()
	oldDir := store.DataDir
	t.Cleanup(func() { store.DataDir = oldDir })
	page := fstest.MapFS{"index.html": {Data: []byte("the page")}, "boot.js": {Data: []byte("// boot")}}
	srv, h, err := open(t.TempDir(), page, fresh)
	if err != nil {
		t.Fatal(err)
	}
	alerts.Default().Stop()
	hs := httptest.NewServer(h)
	t.Cleanup(func() {
		hs.Close()
		if err := srv.State().Close(); err != nil {
			t.Error(err)
		}
	})
	return func(method, path, body string, header ...string) (*http.Response, string) {
		t.Helper()
		r, err := http.NewRequest(method, hs.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("x-qt", "1")
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		res, err := hs.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res, string(b)
	}
}

// What the page needs is there, and nothing that would ask the network.
func TestWhatWebbenchHas(t *testing.T) {
	do := openTest(t, false)
	for path, want := range map[string]int{
		"/app?bench=pan": 200, "/app/boot.js": 200, "/api/health": 200, "/api/state": 200, "/api/indicators/custom": 200,
		"/api/candles?symbol=US:AAPL&tf=1D": 400, "/": 404, "/api/search?q=x": 404, "/api/resolve?symbol=x": 404,
		"/api/probe": 404, "/api/screener": 404, "/api/calendar": 404,
	} {
		if res, body := do("GET", path, ""); res.StatusCode != want {
			t.Errorf("%s: %d %s", path, res.StatusCode, body)
		}
	}
	if _, body := do("GET", "/api/quotes?symbols=BINANCE:BTCUSDT", ""); body != "{}" {
		t.Errorf("quotes: %s", body)
	}
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	for limit, n := range map[string]int{"50000": 50000, "10": 10} {
		var ch series.Chart
		_, body := do("GET", "/api/candles?symbol=ANY:THING&tf=1h&limit="+limit, "")
		if err := json.Unmarshal([]byte(body), &ch); err != nil {
			t.Fatal(err)
		}
		if ch.Symbol != "ANY:THING" || ch.Provider != fixture.Provider || ch.Reached != (n == len(bars)) || len(ch.Candles) != n || ch.Candles[n-1] != bars[len(bars)-1] {
			t.Errorf("limit %s: %s from %s, %d bars, reached %v", limit, ch.Symbol, ch.Provider, len(ch.Candles), ch.Reached)
		}
	}
	// A Binance symbol is answered as Binance's, so that the page opens its live feed and pan-custom
	// gets its live bar.
	var ch series.Chart
	_, body := do("GET", "/api/candles?symbol=BINANCE:BTCUSDT&tf=1h&limit=10", "")
	if err := json.Unmarshal([]byte(body), &ch); err != nil || ch.Provider != "Binance" || len(ch.Candles) != 10 {
		t.Errorf("BINANCE:BTCUSDT: from %q, %d bars, %v", ch.Provider, len(ch.Candles), err)
	}
}

// The custom indicator loads and is computed, under the id that the page's pan-custom has.
func TestTheCustomIndicator(t *testing.T) {
	do := openTest(t, false)
	rows := strings.TrimSuffix(strings.Repeat("[3600,1,2,0.5,1.5,10],", 30), ",")
	res, body := do("POST", "/api/indicators/compute", `{"id":"custom:webbench","params":{},"bars":[`+rows+`]}`)
	var out struct {
		Value []*float64 `json:"value"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	if n := len(out.Value); n != 30 || out.Value[0] != nil || out.Value[29] == nil || math.Abs(*out.Value[29]-1.5) > 1e-9 {
		t.Errorf("the average is %s", body)
	}
}

// A page that measures times is cross-origin isolated, one that measures its load isn't. With -fresh the page
// comes whole every time, also to a browser that has it.
func TestThePagesHeaders(t *testing.T) {
	do := openTest(t, false)
	for path, want := range map[string]string{"/app": "", "/app?bench=load": "", "/app?bench=pan": "same-origin", "/app?bench=state": "same-origin"} {
		res, _ := do("GET", path, "")
		if got := res.Header.Get("Cross-Origin-Opener-Policy"); got != want || (res.Header.Get("Cross-Origin-Embedder-Policy") == "require-corp") != (want != "") {
			t.Errorf("%s: the opener policy is %q", path, got)
		}
	}
	res, _ := do("GET", "/app/boot.js", "")
	tag := res.Header.Get("ETag")
	if res, _ := do("GET", "/app/boot.js", "", "If-None-Match", tag); res.StatusCode != 304 || res.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("a file the browser has: %d, %s", res.StatusCode, res.Header.Get("Cache-Control"))
	}
	do = openTest(t, true)
	if res, body := do("GET", "/app/boot.js", "", "If-None-Match", tag); res.StatusCode != 200 || body != "// boot" || res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("with -fresh: %d %q, %s", res.StatusCode, body, res.Header.Get("Cache-Control"))
	}
}

// The page's grid measurements (pan-grid, load-grid, idle-grid) have a chart per slice of the fixture, as
// the desktop's perf.sh grid has: a symbol with "~k" after it has bars that end k quarters of a chart's 3,000
// bars before the fixture's end, so that no two charts of a grid show the same bars, whatever a request's limit.
func TestTheBenchHasAGridScenario(t *testing.T) {
	do := openTest(t, false)
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	for k := range 16 {
		sym := "BINANCE:BTCUSDT"
		if k > 0 {
			sym += "~" + strconv.Itoa(k)
		}
		var ch series.Chart
		_, body := do("GET", "/api/candles?symbol="+url.QueryEscape(sym)+"&tf=1h&limit=3000", "")
		if err := json.Unmarshal([]byte(body), &ch); err != nil {
			t.Fatal(err)
		}
		end := len(bars) - k*3000/4
		if ch.Symbol != sym || len(ch.Candles) != 3000 || ch.Candles[2999] != bars[end-1] || ch.Reached {
			t.Errorf("%s: %s, %d bars, the last at %d, want %d", sym, ch.Symbol, len(ch.Candles), ch.Candles[len(ch.Candles)-1].Time, bars[end-1].Time)
		}
		// A live poll asks for the last few bars (at least 10, ParseLimit), and gets the slice's, not the fixture's.
		var poll series.Chart
		_, body = do("GET", "/api/candles?symbol="+url.QueryEscape(sym)+"&tf=1h&limit=5", "")
		if err := json.Unmarshal([]byte(body), &poll); err != nil {
			t.Fatal(err)
		}
		if n := len(poll.Candles); n == 0 || n > 10 || poll.Candles[n-1].Time != bars[end-1].Time {
			t.Errorf("%s: a poll's last bar is at %d, want %d", sym, poll.Candles[len(poll.Candles)-1].Time, bars[end-1].Time)
		}
	}
}

// Stage 4's panels (PR 16's T71): the screener's page has 6,000 US rows to page through, sorted as asked, and
// the stock heatmap 500 tiles in 11 sectors, the largest first, so that /app/screener/?bench=screener and
// /app/heatmap/stock/?bench=heatmap measure the page's scroll and draw, as the screener's and the heatmap's
// own perf tests measure them in a window.
func TestTheBenchHasAPanelsScenario(t *testing.T) {
	do := openTest(t, false)
	res, body := do("POST", "/api/screen", `{"market":"us","columns":["close","change","market_cap","sector"],"sort":"change","desc":true,"offset":5950,"limit":100}`)
	var p market.ScreenPage
	if err := json.Unmarshal([]byte(body), &p); err != nil || res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	if p.Total != benchRows || len(p.Rows) != 50 || len(p.Columns) != 4 || p.Columns[3].Kind != "text" {
		t.Fatalf("the screener's last page: %d of %d rows, columns %+v", len(p.Rows), p.Total, p.Columns)
	}
	for i := 1; i < len(p.Rows); i++ {
		if p.Rows[i].Values["change"] > p.Rows[i-1].Values["change"] {
			t.Fatalf("rows %d and %d aren't sorted by change, highest first", i-1, i)
		}
	}
	if p.Rows[0].Texts["sector"] == "" || p.Rows[0].Name == "" || p.Rows[0].Values["market_cap"] <= 0 {
		t.Errorf("a row: %+v", p.Rows[0])
	}
	_, body = do("POST", "/api/screen", `{"market":"us","offset":0,"limit":100}`)
	json.Unmarshal([]byte(body), &p)
	if len(p.Rows) != 100 || len(p.Columns) == 0 {
		t.Errorf("the first page without columns asked: %d rows, %d columns", len(p.Rows), len(p.Columns))
	}

	res, body = do("GET", "/api/heatmap?market=us", "")
	var h market.HeatmapPage
	if err := json.Unmarshal([]byte(body), &h); err != nil || res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	groups := map[string]bool{}
	for i, tl := range h.Tiles {
		groups[tl.Group] = true
		if i > 0 && tl.Size > h.Tiles[i-1].Size || tl.Symbol == "" || tl.Price <= 0 {
			t.Fatalf("tile %d: %+v", i, tl)
		}
	}
	if len(h.Tiles) != benchTiles || len(groups) != 11 {
		t.Errorf("the heatmap has %d tiles in %d sectors", len(h.Tiles), len(groups))
	}
}
