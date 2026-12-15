package server_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/httpx"
	"tradecraft/internal/market"
	"tradecraft/internal/marketinfo"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// recorded is a network that answers with internal/marketinfo's recorded answers: each key is the start of a
// request's host, path and query.
type recorded map[string]string

func (n recorded) RoundTrip(r *http.Request) (*http.Response, error) {
	asked := r.URL.Host + r.URL.Path + "?" + r.URL.RawQuery
	best := ""
	for k := range n {
		if strings.HasPrefix(asked, k) && len(k) > len(best) {
			best = k
		}
	}
	res := &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":"not recorded"}`)), Request: r}
	if best != "" {
		b, err := os.ReadFile(filepath.Join("..", "marketinfo", "testdata", "local", n[best]))
		if err != nil {
			return nil, err
		}
		res.StatusCode, res.Body = 200, io.NopCloser(strings.NewReader(string(b)))
		res.Header.Set("Content-Type", "application/json")
	}
	return res, nil
}

var panelAnswers = recorded{
	"api.nasdaq.com/api/quote/AAPL/summary":                       "nasdaq_summary.json",
	"api.nasdaq.com/api/quote/AAPL/info":                          "nasdaq_info.json",
	"api.nasdaq.com/api/quote/AAPL/historical":                    "nasdaq_historical.json",
	"api.nasdaq.com/api/company/AAPL/financials":                  "nasdaq_financials.json",
	"nfs.faireconomy.media/ff_calendar_thisweek.json":             "ff_week.json",
	"query1.finance.yahoo.com/v8/finance/chart/AAPL?interval=1mo": "yahoo_actions.json",
}

// panelServer is a server whose panels read the recorded answers, or market when it isn't nil.
func panelServer(t *testing.T, m market.Source) func(method, path, body string) (int, []byte) {
	t.Helper()
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	was := providers.ActiveLimiter()
	providers.SetLimiter(providers.NewLimiter(nil))
	httpx.Shared = httpx.NewCache(400)
	t.Cleanup(func() { store.DataDir = oldDir; providers.SetLimiter(was); httpx.Shared = httpx.NewCache(400) })
	server.Online(t, panelAnswers)
	s := server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}, Market: m})
	alerts.Default().Stop()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	return func(method, path, body string) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if method != "GET" {
			req.Header.Set("x-qt", "1")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, b
	}
}

func decode[T any](t *testing.T, status int, b []byte) T {
	t.Helper()
	var v T
	if status != 200 {
		t.Fatalf("%d %s", status, b)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return v
}

func TestDetailsRoute(t *testing.T) {
	do := panelServer(t, nil)
	st, b := do("GET", "/api/details?symbol=AAPL", "")
	d := decode[market.Details](t, st, b)
	if d.Symbol != "US:AAPL" || d.Name != "Apple Inc." || d.Exchange != "NASDAQ" || d.Price != 262.10 || d.Fresh.Source != "Nasdaq" {
		t.Errorf("%+v", d)
	}
	if st, b := do("GET", "/api/details", ""); st != 400 {
		t.Errorf("no symbol: %d %s", st, b)
	}
}

func TestNewsListRoute(t *testing.T) {
	do := panelServer(t, nil)
	st, b := do("GET", "/api/news/list?symbol=YAHOO:RELIANCE.NS", "")
	p := decode[market.NewsPage](t, st, b)
	if p.Items == nil || len(p.Items) != 0 || p.Missing == nil || p.Missing.What != "News for NSE stocks" || !strings.Contains(string(b), `"items":[]`) {
		t.Errorf("%s", b)
	}
	if st, b := do("GET", "/api/news/list?symbol=AAPL&before=yesterday", ""); st != 400 {
		t.Errorf("a time that isn't one: %d %s", st, b)
	}
}

func TestCalendarsRoute(t *testing.T) {
	do := panelServer(t, nil)
	st, b := do("GET", "/api/calendars/economic?from=2026-12-01&to=2026-12-12&countries=IN,JP&minImpact=2", "")
	p := decode[market.CalendarPage](t, st, b)
	if len(p.Rows) != 1 || p.Rows[0].Title != "RBI Rate Decision" || p.Missing == nil || p.Missing.Provider != "fred" {
		t.Errorf("%+v", p)
	}
	if st, b := do("GET", "/api/calendars/horoscopes", ""); st != 400 {
		t.Errorf("%d %s", st, b)
	}
}

// fakePanels is a Local whose screener and heatmap answer what they were asked.
func fakePanels(asked *[]any) *marketinfo.Local {
	l := marketinfo.NewLocal()
	l.Screener = func(_ context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
		*asked = append(*asked, q)
		return market.ScreenPage{Columns: []market.Column{}, Rows: []market.ScreenRow{{Symbol: "US:AAPL"}}, Total: 1}, nil
	}
	l.Heatmaps = func(_ context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
		*asked = append(*asked, q)
		return market.HeatmapPage{Tiles: []market.HeatTile{{Symbol: "US:AAPL", Size: 1}}}, nil
	}
	return l
}

func TestScreenRoute(t *testing.T) {
	var asked []any
	do := panelServer(t, fakePanels(&asked))
	st, b := do("POST", "/api/screen", `{"market":"us","filters":[{"column":"change","op":"<","value":0}],"sort":"volume","desc":true,"limit":50}`)
	p := decode[market.ScreenPage](t, st, b)
	if p.Total != 1 || len(asked) != 1 {
		t.Fatalf("%+v", p)
	}
	q := asked[0].(market.ScreenQuery)
	if q.Market != "us" || q.Filters[0].Column != "change" || q.Sort != "volume" || !q.Desc || q.Limit != 50 {
		t.Errorf("%+v", q)
	}
	if st, _ := do("POST", "/api/screen", `{"market":"us","sort":"`+strings.Repeat("x", 65<<10)+`"}`); st != 413 {
		t.Errorf("a query over the limit: %d", st)
	}
	if st, _ := do("GET", "/api/screen", ""); st == 200 {
		t.Errorf("GET: %d", st)
	}
}

func TestHeatmapRoute(t *testing.T) {
	var asked []any
	do := panelServer(t, fakePanels(&asked))
	st, b := do("GET", "/api/heatmap?market=crypto&sizeBy=volume", "")
	h := decode[market.HeatmapPage](t, st, b)
	if len(h.Tiles) != 1 || asked[0].(market.HeatmapQuery) != (market.HeatmapQuery{Market: "crypto", SizeBy: "volume"}) {
		t.Errorf("%+v %+v", h, asked)
	}
}

func TestMetricsRoutes(t *testing.T) {
	do := panelServer(t, nil)
	st, b := do("GET", "/api/metrics?symbol=AAPL", "")
	ms := decode[[]market.Metric](t, st, b)
	if len(ms) == 0 || ms[0].ID != "total_revenue" {
		t.Errorf("%+v", ms)
	}
	// Without SEC EDGAR's contact the series says which key fills it.
	st, b = do("GET", "/api/metrics/series?symbol=AAPL&metric=total_revenue", "")
	s := decode[market.MetricSeries](t, st, b)
	if s.Period != "FQ" || s.Points == nil || len(s.Points) != 0 || s.Missing == nil || s.Missing.Provider != "sec" {
		t.Errorf("%+v", s)
	}
	if st, _ := do("GET", "/api/metrics/series?symbol=AAPL&metric=horoscope", ""); st != 404 {
		t.Errorf("an unknown figure: %d", st)
	}
}

func TestFinancialsV2Route(t *testing.T) {
	do := panelServer(t, nil)
	st, b := do("GET", "/api/financials/v2?symbol=AAPL&period=FY", "")
	f := decode[market.Financials](t, st, b)
	if f.Fresh.Source != "Nasdaq" || len(f.Statements) != 3 || f.Statements[0].Columns[0] != "9/27/2025" {
		t.Errorf("%+v", f)
	}
}

func TestChartEventsRoute(t *testing.T) {
	do := panelServer(t, nil)
	st, b := do("GET", "/api/chart-events?symbol=AAPL&from=0&kinds=split", "")
	ev := decode[[]market.ChartEvent](t, st, b)
	if len(ev) != 1 || ev[0].Kind != market.SplitEvent || ev[0].Value != 4 {
		t.Errorf("%+v", ev)
	}
	if st, _ := do("GET", "/api/chart-events?symbol=AAPL&from=soon", ""); st != 400 {
		t.Errorf("a time that isn't one: %d", st)
	}
}

// Today's routes answer as before beside the new ones: the old page reads them until stage 6.
func TestRoutesKeepTheOldOnes(t *testing.T) {
	do := panelServer(t, nil)
	st, b := do("GET", "/api/financials?symbol=AAPL", "")
	var old map[string]json.RawMessage
	if st != 200 || json.Unmarshal(b, &old) != nil || old["income"] == nil || old["frequency"] == nil || old["statements"] != nil {
		t.Errorf("/api/financials: %d %s", st, b)
	}
	st, b = do("GET", "/api/news?symbol=YAHOO:RELIANCE.NS", "")
	if st != 200 || string(b) != `{"items":[],"note":"Headlines are available for crypto and US stocks."}` {
		t.Errorf("/api/news: %d %s", st, b)
	}
}
