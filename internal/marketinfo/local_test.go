package marketinfo_test

// marketinfo.Local against recorded answers (testdata/local: each source's shape, made-up figures), on a network
// where every upstream host is a fake and no key is real.

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/market"
	"tradecraft/internal/marketinfo"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// testKeys is a providers.KeySource of made-up values, by "provider/field".
type testKeys map[string]string

func (k testKeys) Get(provider, field string) (string, string, bool) {
	v, ok := k[provider+"/"+field]
	return v, "store", ok
}

const madeUp = "Hx62mTqWz81LcVbNp04RsYdKf93GjEuAo57iQvXt"

var (
	finnhubKey = testKeys{"finnhub/key": madeUp}
	secContact = testKeys{"sec/contact": "someone@example.com"}
)

func both(a, b testKeys) testKeys {
	out := testKeys{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// route is a recorded answer: the request it answers (a host and the start of a path, with a query part it must
// have), and the file in testdata/local, or a status of its own.
type route struct {
	host, path, query, file string
	status                  int
	times                   int           // how many requests it answers before the routes after it do; 0: all
	hold                    chan struct{} // the answer waits until it is closed; nil: none
}

// fakeNet answers the upstream hosts of a test from its routes; whatever else it is asked answers 404. It counts
// the requests by host.
type fakeNet struct {
	t      *testing.T
	mu     sync.Mutex
	routes []route
	used   map[int]int // requests answered, by route
	asked  []string
	prios  []providers.Priority // each request's priority
	next   http.RoundTripper
}

func (f *fakeNet) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme == "http" { // the httptest servers of marketinfo_test.go
		return f.next.RoundTrip(r)
	}
	f.mu.Lock()
	f.asked = append(f.asked, r.URL.Host+r.URL.Path+"?"+r.URL.RawQuery)
	f.prios = append(f.prios, providers.PriorityOf(r.Context()))
	routes := f.routes
	f.mu.Unlock()
	for i, rt := range routes {
		if r.URL.Host == rt.host && strings.HasPrefix(r.URL.Path, rt.path) && strings.Contains(r.URL.RawQuery, rt.query) {
			if rt.times > 0 {
				f.mu.Lock()
				if f.used == nil {
					f.used = map[int]int{}
				}
				spent := f.used[i] >= rt.times
				if !spent {
					f.used[i]++
				}
				f.mu.Unlock()
				if spent {
					continue
				}
			}
			if rt.hold != nil {
				<-rt.hold
			}
			if rt.status != 0 {
				return status(r, rt.status, `{"error":"made up"}`), nil
			}
			b, err := os.ReadFile(filepath.Join("testdata", "local", rt.file))
			if err != nil {
				f.t.Errorf("%s: %v", rt.file, err)
				return status(r, 500, ""), nil
			}
			res := status(r, 200, string(b))
			res.Header.Set("Content-Type", "application/json")
			return res, nil
		}
	}
	return status(r, 404, `{"error":"not recorded"}`), nil
}

func status(r *http.Request, code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

// askedOf is the requests made to host.
func (f *fakeNet) askedOf(host string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, a := range f.asked {
		if strings.HasPrefix(a, host) {
			out = append(out, a)
		}
	}
	return out
}

// recorded is every answer the tests have; each test takes some of them.
var recorded = map[string]route{
	"nasdaq summary":      {host: "api.nasdaq.com", path: "/api/quote/AAPL/summary", file: "nasdaq_summary.json"},
	"nasdaq historical":   {host: "api.nasdaq.com", path: "/api/quote/AAPL/historical", file: "nasdaq_historical.json"},
	"nasdaq info":         {host: "api.nasdaq.com", path: "/api/quote/AAPL/info", file: "nasdaq_info.json"},
	"nasdaq news":         {host: "api.nasdaq.com", path: "/api/news/topic/articlebysymbol", file: "nasdaq_news.json"},
	"nasdaq earnings":     {host: "api.nasdaq.com", path: "/api/calendar/earnings", query: "date=2026-12-14", file: "nasdaq_earnings_2026-12-14.json"},
	"nasdaq dividends":    {host: "api.nasdaq.com", path: "/api/calendar/dividends", query: "date=2026-12-14", file: "nasdaq_dividends_2026-12-14.json"},
	"nasdaq div history":  {host: "api.nasdaq.com", path: "/api/quote/AAPL/dividends", file: "nasdaq_dividend_history.json"},
	"nasdaq surprise":     {host: "api.nasdaq.com", path: "/api/company/AAPL/earnings-surprise", file: "nasdaq_surprise.json"},
	"finnhub profile":     {host: "finnhub.io", path: "/api/v1/stock/profile2", file: "finnhub_profile2.json"},
	"finnhub metric":      {host: "finnhub.io", path: "/api/v1/stock/metric", file: "finnhub_metric.json"},
	"finnhub news":        {host: "finnhub.io", path: "/api/v1/company-news", file: "finnhub_company-news.json"},
	"finnhub earnings":    {host: "finnhub.io", path: "/api/v1/calendar/earnings", file: "finnhub_earnings.json"},
	"forex factory":       {host: "nfs.faireconomy.media", path: "/ff_calendar_thisweek.json", file: "ff_week.json"},
	"fred releases":       {host: "api.stlouisfed.org", path: "/fred/releases/dates", file: "fred_releases.json"},
	"fred unrate":         {host: "api.stlouisfed.org", path: "/fred/series/observations", query: "series_id=UNRATE", file: "fred_unrate.json"},
	"fred cpi":            {host: "api.stlouisfed.org", path: "/fred/series/observations", query: "series_id=CPIAUCSL", file: "fred_cpi.json"},
	"fred unrate vintage": {host: "api.stlouisfed.org", path: "/fred/series/vintagedates", query: "series_id=UNRATE", file: "fred_unrate_vintage.json"},
	"fred cpi vintage":    {host: "api.stlouisfed.org", path: "/fred/series/vintagedates", query: "series_id=CPIAUCSL", file: "fred_cpi_vintage.json"},
	"coingecko sol":       {host: "api.coingecko.com", path: "/api/v3/coins/markets", query: "symbols=sol", file: "coingecko_sol.json"},
	"yahoo actions":       {host: "query1.finance.yahoo.com", path: "/v8/finance/chart/AAPL", query: "events=div", file: "yahoo_actions.json"},
	"tiingo daily":        {host: "api.tiingo.com", path: "/tiingo/daily/AAPL/prices", file: "tiingo_aapl.json"},
	"sec tickers":         {host: "www.sec.gov", path: "/files/company_tickers.json", file: "sec_tickers.json"},
	"sec facts":           {host: "data.sec.gov", path: "/api/xbrl/companyfacts/CIK0000320193.json", file: "sec_facts.json"},
}

// localWith is a Local on a fake network that answers names (keys of recorded), with keys, at 2026-12-09 15:00
// UTC.
func localWith(t *testing.T, keys testKeys, names ...string) (*marketinfo.Local, *fakeNet) {
	t.Helper()
	net := &fakeNet{t: t, next: httpx.Client.Transport}
	if net.next == nil {
		net.next = http.DefaultTransport
	}
	for _, n := range names {
		r, ok := recorded[n]
		if !ok {
			t.Fatalf("no recorded answer %q", n)
		}
		net.routes = append(net.routes, r)
	}
	was, wasDir, wasNasdaq, wasGecko := httpx.Client.Transport, store.DataDir, marketinfo.NasdaqAPI, marketinfo.CoinGeckoAPI
	httpx.Client.Transport = net
	store.DataDir = t.TempDir()
	marketinfo.NasdaqAPI, marketinfo.CoinGeckoAPI = "https://api.nasdaq.com", "https://api.coingecko.com"
	httpx.Shared = httpx.NewCache(400)
	providers.SetKeys(keys)
	wasLimiter := providers.ActiveLimiter()
	providers.SetLimiter(providers.NewLimiter(nil)) // each test its own buckets: Forex Factory's are two requests in five minutes
	t.Cleanup(func() {
		providers.SetLimiter(wasLimiter)
		httpx.Client.Transport, store.DataDir, marketinfo.NasdaqAPI, marketinfo.CoinGeckoAPI = was, wasDir, wasNasdaq, wasGecko
		providers.SetKeys(nil)
		httpx.Shared = httpx.NewCache(400)
		for _, r := range providers.Resting() {
			providers.ActiveLimiter().Rest(r.Source, time.Time{}, "")
		}
	})
	l := marketinfo.NewLocal()
	l.Now = func() time.Time { return time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC) }
	return l, net
}

func statOf(stats []market.Stat, name string) (market.Stat, bool) {
	for _, s := range stats {
		if s.Name == name {
			return s, true
		}
	}
	return market.Stat{}, false
}

func TestDetailsForAStock(t *testing.T) {
	l, _ := localWith(t, nil, "nasdaq summary", "nasdaq info", "nasdaq historical")
	d, err := l.Details(context.Background(), "AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if d.Symbol != "US:AAPL" || d.Name != "Apple Inc." || d.Exchange != "NASDAQ" || d.Sector != "Technology" || d.Type != "stock" || d.Currency != "USD" {
		t.Errorf("%+v", d)
	}
	if s, ok := statOf(d.Stats, "Market cap"); !ok || s.Num != 3_881_519_000_000 {
		t.Errorf("market cap %+v in %+v", s, d.Stats)
	}
	if _, ok := statOf(d.Stats, "Annualized dividend"); ok {
		t.Error("an N/A figure is shown")
	}
	// Wednesday 10:00 in New York.
	if d.Status != market.Open || !d.NextChange.Equal(time.Date(2026, 12, 9, 21, 0, 0, 0, time.UTC)) {
		t.Errorf("status %s until %s", d.Status, d.NextChange)
	}
	// The price and its freshness are the chart's.
	if d.Price != 262.10 || math.Abs(d.Change-2.10) > 1e-9 || d.Volume != 4e7 || d.AvgVolume30 != 5e7 || d.Fresh.Source != "Nasdaq" {
		t.Errorf("price %v %v %v %v, fresh %+v", d.Price, d.Change, d.Volume, d.AvgVolume30, d.Fresh)
	}

	// With a Finnhub key, its profile and figures.
	l, _ = localWith(t, finnhubKey, "finnhub profile", "finnhub metric", "nasdaq summary")
	d, err = l.Details(context.Background(), "US:AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := statOf(d.Stats, "P/E (TTM)"); d.Name != "Apple Inc" || d.Exchange != "NASDAQ" || !ok || s.Num != 35.2 {
		t.Errorf("%+v", d)
	}
}

// Without a price the details say why: the chart's sources rest, and until when.
func TestDetailsWithoutAPriceSayWhy(t *testing.T) {
	l, _ := localWith(t, nil, "nasdaq summary", "nasdaq info")
	until := time.Now().Add(time.Minute).Truncate(time.Second)
	for _, id := range []string{"nasdaq", "yahoo"} {
		providers.ActiveLimiter().Rest(id, until, "made up")
	}
	d, err := l.Details(context.Background(), "US:AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if d.Price != 0 || d.Missing == nil || d.Missing.What != "The price of US:AAPL" || !d.Missing.Until.Equal(until) || !strings.Contains(d.Missing.Why, "resting") {
		t.Errorf("%+v %+v", d, d.Missing)
	}
	// A forex pair with no source answering says so too.
	d, err = l.Details(context.Background(), "FX:EURUSD")
	if err != nil || d.Missing == nil || d.Missing.What != "The price of FX:EURUSD" {
		t.Errorf("%+v, %v", d, err)
	}
}

func TestDetailsForACoin(t *testing.T) {
	l, _ := localWith(t, nil, "coingecko sol")
	d, err := l.Details(context.Background(), "BINANCE:SOLUSDT")
	if err != nil {
		t.Fatal(err)
	}
	// No exchange answers in this test: the price is CoinGecko's, and says so.
	if d.Type != "crypto" || d.Name != "Solana" || d.Attribution != "Data from CoinGecko" || d.Status != market.Open || d.Price != 69.96 || d.Fresh.Source != "CoinGecko" {
		t.Errorf("%+v", d)
	}
	for name, num := range map[string]float64{"Market cap": 41383786864, "Circulating supply": 591573675.7, "All-time high": 293.31} {
		if s, ok := statOf(d.Stats, name); !ok || s.Num != num {
			t.Errorf("%s: %+v", name, s)
		}
	}
	// Written as the pane's other amounts and percents are (measurements 49.7, item 11).
	for name, value := range map[string]string{"Market cap": "41.38\u202fB", "Circulating supply": "591.57\u202fM", "From all-time high": "\u221276.15%"} {
		if s, _ := statOf(d.Stats, name); s.Value != value {
			t.Errorf("%s: %q, want %q", name, s.Value, value)
		}
	}
}

func TestNewsChainUS(t *testing.T) {
	l, _ := localWith(t, finnhubKey, "finnhub news", "nasdaq news")
	p, err := l.News(context.Background(), market.NewsQuery{Symbol: "US:AAPL"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0].Title != "Finnhub's headline" || p.Fresh.Source != "Finnhub" || p.Missing != nil {
		t.Errorf("with a key: %+v", p)
	}
	l, _ = localWith(t, nil, "finnhub news", "nasdaq news")
	p, err = l.News(context.Background(), market.NewsQuery{Symbol: "US:AAPL"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0].Title != "Nasdaq's headline" || p.Items[0].URL != "https://www.nasdaq.com/articles/one" || p.Fresh.Source != "Nasdaq" {
		t.Errorf("without: %+v", p)
	}
}

// Nasdaq answers a symbol it has no news for with its latest headlines of any company. Those tag other
// symbols, so a headline is kept only when it names the one asked for: US:ZZZZ gets nothing, not AAPL's.
func TestNewsDropsHeadlinesOfOtherSymbols(t *testing.T) {
	l, _ := localWith(t, nil, "nasdaq news")
	p, err := l.News(context.Background(), market.NewsQuery{Symbol: "US:ZZZZ"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 0 || p.Missing == nil {
		t.Errorf("headlines of other symbols shown: %+v", p)
	}
	// MSFT is among the symbols the recorded headline tags.
	p, err = l.News(context.Background(), market.NewsQuery{Symbol: "US:MSFT"})
	if err != nil || len(p.Items) != 1 {
		t.Errorf("a tagged symbol: %+v %v", p, err)
	}
}

// A coin the feeds don't mention has no headlines. The classic page's "latest crypto headlines instead" line
// is its own; a symbol's panel shows only what is about the coin.
func TestCryptoNewsIsOnlyAboutTheCoin(t *testing.T) {
	l, _ := localWith(t, nil)
	p, err := l.News(context.Background(), market.NewsQuery{Symbol: "BINANCE:SOLUSDT"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0].Title != "Solana outage" {
		t.Errorf("SOL: %+v", p.Items)
	}
	p, err = l.News(context.Background(), market.NewsQuery{Symbol: "BINANCE:ZZZQUSDT"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 0 || p.Missing == nil {
		t.Errorf("an unmentioned coin shows headlines: %+v", p)
	}
}

func TestNewsForIndiaIsMissing(t *testing.T) {
	l, net := localWith(t, finnhubKey)
	p, err := l.News(context.Background(), market.NewsQuery{Symbol: "YAHOO:RELIANCE.NS"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 0 || p.Items == nil || p.Missing == nil || p.Missing.Why == "" || p.Missing.Provider != "" {
		t.Errorf("%+v", p)
	}
	if a := net.askedOf("finnhub.io"); len(a) != 0 {
		t.Errorf("asked %v", a)
	}
}

func TestAPanelSaysWhenASourceRests(t *testing.T) {
	l, _ := localWith(t, finnhubKey, "finnhub news", "nasdaq news")
	until := time.Now().Add(time.Minute).Truncate(time.Second)
	providers.ActiveLimiter().Rest("finnhub", until, "made up")
	p, err := l.News(context.Background(), market.NewsQuery{Symbol: "US:AAPL"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Fresh.Source != "Nasdaq" {
		t.Errorf("the next source doesn't serve: %+v", p)
	}
	providers.ActiveLimiter().Rest("nasdaq", until, "made up")
	httpx.Shared = httpx.NewCache(400)
	p, err = l.News(context.Background(), market.NewsQuery{Symbol: "US:AAPL"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 0 || p.Missing == nil || !p.Missing.Until.Equal(until) || !strings.Contains(p.Missing.Why, "resting") {
		t.Errorf("nothing left: %+v %+v", p, p.Missing)
	}
}

func TestEconomicCalendarMergesFRED(t *testing.T) {
	q := market.CalendarQuery{Kind: market.EconomicCalendar, From: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)}
	l, _ := localWith(t, testKeys{"fred/key": "abcdefabcdefabcdefabcdefabcdefab"}, "forex factory", "fred releases", "fred unrate", "fred cpi", "fred unrate vintage", "fred cpi vintage")
	p, err := l.Calendar(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	var unrate, cpi *market.CalendarRow
	for i, r := range p.Rows {
		switch r.Title {
		case "Unemployment Rate":
			unrate = &p.Rows[i]
		case "CPI m/m":
			cpi = &p.Rows[i]
		case "Employment Situation", "Consumer Price Index", "A minor release":
			t.Errorf("a FRED release that Forex Factory has, or one nobody follows, is a row of its own: %+v", r)
		}
	}
	if unrate == nil || unrate.Actual != "4.5%" || unrate.Forecast != "4.4%" || unrate.Country != "US" || unrate.Impact != 3 {
		t.Errorf("unemployment: %+v", unrate)
	}
	// FRED's CPI is the index, not the month's change: it doesn't fill "CPI m/m".
	if cpi == nil || cpi.Actual != "" {
		t.Errorf("CPI: %+v", cpi)
	}
	if p.Missing != nil {
		t.Errorf("missing %+v", p.Missing)
	}
	for i := 1; i < len(p.Rows); i++ {
		if p.Rows[i].Time.Before(p.Rows[i-1].Time) {
			t.Errorf("not in order: %v", p.Rows)
		}
	}

	// Without a FRED key the actuals are missing, and say which key fills them.
	l, _ = localWith(t, nil, "forex factory")
	p, err = l.Calendar(context.Background(), market.CalendarQuery{Kind: market.EconomicCalendar, From: q.From, To: q.To, Countries: []string{"IN"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 1 || p.Rows[0].Title != "RBI Rate Decision" || p.Missing == nil || p.Missing.Provider != "fred" {
		t.Errorf("%+v %+v", p, p.Missing)
	}
}

func TestEarningsWithEstimates(t *testing.T) {
	q := market.CalendarQuery{Kind: market.EarningsCalendar, From: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}
	l, _ := localWith(t, finnhubKey, "finnhub earnings", "nasdaq earnings")
	p, err := l.Calendar(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 1 || p.Rows[0].Symbol != "US:ADBE" || p.Rows[0].RevenueEstimate == nil || *p.Rows[0].RevenueEstimate != 6.1e9 || p.Fresh.Source != "Finnhub" || p.Missing != nil {
		t.Errorf("with a key: %+v", p)
	}
	l, _ = localWith(t, nil, "nasdaq earnings")
	p, err = l.Calendar(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 1 || p.Rows[0].Title != "Adobe Inc." || p.Rows[0].EPSEstimate == nil || *p.Rows[0].EPSEstimate != 5.4 || p.Rows[0].RevenueEstimate != nil ||
		p.Missing == nil || p.Missing.Provider != "finnhub" {
		t.Errorf("without: %+v %+v", p, p.Missing)
	}
}

func TestDividendCalendar(t *testing.T) {
	l, _ := localWith(t, nil, "nasdaq dividends")
	p, err := l.Calendar(context.Background(), market.CalendarQuery{Kind: market.DividendCalendar, From: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 1 || p.Rows[0].Symbol != "US:KO" || *p.Rows[0].Amount != 0.51 || !p.Rows[0].PayDate.Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("%+v", p)
	}
}

func TestIPOsWithoutAKeyAreMissing(t *testing.T) {
	l, _ := localWith(t, nil)
	p, err := l.Calendar(context.Background(), market.CalendarQuery{Kind: market.IPOCalendar})
	if err != nil {
		t.Fatal(err)
	}
	if p.Rows == nil || len(p.Rows) != 0 || p.Missing == nil || p.Missing.Provider != "finnhub" {
		t.Errorf("%+v", p)
	}
}

func TestFundamentalsSECFirst(t *testing.T) {
	l, net := localWith(t, both(secContact, finnhubKey), "sec tickers", "sec facts", "finnhub metric", "finnhub profile")
	f, err := l.Financials(context.Background(), "US:AAPL", "FY")
	if err != nil {
		t.Fatal(err)
	}
	// The trailing twelve months first, from SEC EDGAR's quarters, then the years.
	if f.Fresh.Source != "SEC EDGAR" || len(f.Statements) != 3 || !slices.Equal(f.Statements[0].Columns[:2], []string{"TTM", "FY2025"}) {
		t.Fatalf("%+v", f)
	}
	if a := net.askedOf("finnhub.io/api/v1/stock/financials-reported"); len(a) != 0 {
		t.Errorf("Finnhub's statements asked with SEC's there: %v", a)
	}
	// Without a contact, Finnhub's with its key.
	l, net = localWith(t, finnhubKey, "nasdaq summary")
	net.routes = append(net.routes, route{host: "finnhub.io", path: "/api/v1/stock/financials-reported", file: "../../../providers/testdata/finnhub/reported.json"},
		recorded["finnhub metric"], recorded["finnhub profile"])
	f, err = l.Financials(context.Background(), "US:AAPL", "FY")
	if err != nil {
		t.Fatal(err)
	}
	if f.Fresh.Source != "Finnhub" || len(f.Statements) == 0 {
		t.Errorf("Finnhub: %+v", f)
	}
	// Then FMP's with its key.
	l, net = localWith(t, testKeys{"fmp/apiKey": madeUp})
	for _, s := range []string{"income", "balance", "cash"} {
		net.routes = append(net.routes, route{host: "financialmodelingprep.com", path: "/stable/" + s, file: "../../../providers/testdata/fmp/" + s + ".json"})
	}
	f, err = l.Financials(context.Background(), "US:AAPL", "FY")
	if err != nil {
		t.Fatal(err)
	}
	if f.Fresh.Source != "FMP" || len(f.Statements) == 0 {
		t.Errorf("FMP: %+v", f)
	}
	// Else Nasdaq's.
	l, net = localWith(t, nil)
	net.routes = append(net.routes, route{host: "api.nasdaq.com", path: "/api/company/AAPL/financials", file: "nasdaq_financials.json"})
	f, err = l.Financials(context.Background(), "US:AAPL", "FY")
	if err != nil {
		t.Fatal(err)
	}
	if f.Fresh.Source != "Nasdaq" || len(f.Statements) == 0 || f.Statements[0].Columns[0] != "9/27/2025" {
		t.Errorf("Nasdaq: %+v", f)
	}
	// India has none.
	f, err = l.Financials(context.Background(), "YAHOO:RELIANCE.NS", "FY")
	if err != nil || f.Missing == nil || len(f.Statements) != 0 {
		t.Errorf("India: %+v, %v", f, err)
	}
}

// Nasdaq sometimes refuses the statements and answers the next ask: they are asked once more, and an answer
// without them isn't kept. A fund, whose statements come back empty, isn't asked twice.
func TestNasdaqStatementsAskedAgain(t *testing.T) {
	l, net := localWith(t, nil, "nasdaq summary")
	net.routes = append([]route{{host: "api.nasdaq.com", path: "/api/company/AAPL/financials", query: "frequency=1", status: 403, times: 1}}, net.routes...)
	net.routes = append(net.routes, route{host: "api.nasdaq.com", path: "/api/company/AAPL/financials", file: "nasdaq_financials.json"})
	f, err := l.Financials(context.Background(), "US:AAPL", "FY")
	if err != nil {
		t.Fatal(err)
	}
	if f.Fresh.Source != "Nasdaq" || len(f.Statements) == 0 || f.Statements[0].Columns[0] != "9/27/2025" {
		t.Errorf("after a refusal: %+v", f)
	}
	if a := net.askedOf("api.nasdaq.com/api/company/AAPL/financials?frequency=1"); len(a) != 2 {
		t.Errorf("the statements asked %d times: %q", len(a), a)
	}

	// Refused twice: the summary's answer comes, and isn't kept, so the next ask tries the statements again.
	l, net = localWith(t, nil, "nasdaq summary")
	net.routes = append([]route{{host: "api.nasdaq.com", path: "/api/company/AAPL/financials", query: "frequency=1", status: 403, times: 2}}, net.routes...)
	net.routes = append(net.routes, route{host: "api.nasdaq.com", path: "/api/company/AAPL/financials", file: "nasdaq_financials.json"})
	if f, _ := l.Financials(context.Background(), "US:AAPL", "FY"); len(f.Statements) != 0 {
		t.Errorf("statements out of two refusals: %+v", f)
	}
	if f, _ := l.Financials(context.Background(), "US:AAPL", "FY"); len(f.Statements) == 0 {
		t.Errorf("the answer without statements was kept: %+v", f)
	}

	// A fund: the statements' answer is there and empty.
	l, net = localWith(t, nil, "nasdaq summary")
	net.routes = append([]route{{host: "api.nasdaq.com", path: "/api/company/AAPL/financials", file: "nasdaq_financials_fund.json"}}, net.routes...)
	l.Financials(context.Background(), "US:AAPL", "FY")
	if a := net.askedOf("api.nasdaq.com/api/company/AAPL/financials?frequency=1"); len(a) != 1 {
		t.Errorf("a fund's statements asked %d times", len(a))
	}
}

// One who asks while a refused ask is under way gets its error, not nothing: no "funds don't file them" for
// AAPL, and no 200 with null for today's browser version. Refused again on the second ask, the statements'
// source says Nasdaq didn't send them.
func TestARefusalShared(t *testing.T) {
	l, net := localWith(t, nil, "nasdaq summary")
	hold := make(chan struct{})
	net.routes = append([]route{{host: "api.nasdaq.com", path: "/api/company/AAPL/financials", query: "frequency=1", status: 403, hold: hold}}, net.routes...)
	type answer struct {
		f   *marketinfo.Financials
		err error
	}
	first, second := make(chan answer, 1), make(chan answer, 1)
	ask := func(to chan answer) {
		f, err := marketinfo.GetFinancials(context.Background(), "US:AAPL", "annual")
		to <- answer{f, err}
	}
	go ask(first)
	for i := 0; i < 2000 && len(net.askedOf("api.nasdaq.com/api/company/AAPL/financials")) == 0; i++ {
		time.Sleep(time.Millisecond)
	}
	go ask(second)
	time.Sleep(50 * time.Millisecond) // the second waits on the first's ask
	close(hold)
	a, b := <-first, <-second
	if a.err != nil || a.f == nil || a.f.Income != nil || len(a.f.Stats) == 0 {
		t.Errorf("the first: %+v, %v", a.f, a.err)
	}
	var he *httpx.Error
	if b.f != nil || !errors.As(b.err, &he) || he.Status != 502 {
		t.Errorf("the one who joined: %+v, %v", b.f, b.err)
	}
	if n := len(net.askedOf("api.nasdaq.com/api/company/AAPL/financials?frequency=1")); n != 1 {
		t.Errorf("asked %d times: the second didn't join", n)
	}
	// Through the chain, refused twice: Nasdaq's refusal, not a fund's lack.
	f, err := l.Financials(context.Background(), "US:AAPL", "FY")
	if err != nil || f.Missing == nil || !strings.Contains(f.Missing.Why, "didn't send AAPL's financials") {
		t.Errorf("refused twice: %+v, %v", f.Missing, err)
	}
}

// valueOf is a statement row's value in a column.
func valueOf(t *testing.T, f market.Financials, statement, metric, column string) *float64 {
	t.Helper()
	for _, s := range f.Statements {
		if s.Name != statement {
			continue
		}
		c := slices.Index(s.Columns, column)
		for _, r := range s.Rows {
			if r.Metric.ID == metric && c >= 0 {
				return r.Values[c]
			}
		}
	}
	t.Errorf("no %s %s %s in %+v", statement, metric, column, f.Statements)
	return nil
}

func TestRestatedPeriodsTakeTheLatestFiling(t *testing.T) {
	l, _ := localWith(t, secContact, "sec tickers", "sec facts")
	f, err := l.Financials(context.Background(), "US:AAPL", "FY")
	if err != nil {
		t.Fatal(err)
	}
	// FY2018 as restated in the 10-K of 2019, under the label of its own year.
	if v := valueOf(t, f, "Income statement", "total_revenue", "FY2018"); v == nil || *v != 265809e6 {
		t.Errorf("FY2018: %v", v)
	}
	// One revenue figure a period, whichever concept it was filed under.
	s, err := l.MetricSeries(context.Background(), "US:AAPL", "total_revenue", "FY")
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, p := range s.Points {
		labels = append(labels, p.Label)
	}
	if !slices.Equal(labels, []string{"FY2018", "FY2024", "FY2025"}) {
		t.Errorf("%v", labels)
	}
}

func TestMetricSeriesStepsAtReportDates(t *testing.T) {
	l, _ := localWith(t, secContact, "sec tickers", "sec facts")
	s, err := l.MetricSeries(context.Background(), "US:AAPL", "total_revenue", "FQ")
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) int64 { d, _ := time.Parse("2006-01-02", s); return d.Unix() }
	want := []market.MetricPoint{
		{Time: day("2024-02-02"), Value: 119575e6, Label: "Q1 FY2024"},
		{Time: day("2024-05-03"), Value: 90753e6, Label: "Q2 FY2024"},
		{Time: day("2024-08-02"), Value: 85777e6, Label: "Q3 FY2024"},
		{Time: day("2024-11-01"), Value: (391035 - 119575 - 90753 - 85777) * 1e6, Label: "Q4 FY2024", Derived: true}, // the year less its first three quarters
		{Time: day("2025-01-31"), Value: 124300e6, Label: "Q1 FY2025"},
		{Time: day("2025-05-02"), Value: 95359e6, Label: "Q2 FY2025"},
		{Time: day("2025-08-01"), Value: 94036e6, Label: "Q3 FY2025"},
		{Time: day("2025-10-31"), Value: 102466e6, Label: "Q4 FY2025"},
	}
	if !slices.Equal(s.Points, want) {
		t.Errorf("got\n%+v\nwant\n%+v", s.Points, want)
	}
	if s.Metric.Name != "Total revenue" || s.Period != "FQ" || s.Fresh.Source != "SEC EDGAR" {
		t.Errorf("%+v", s)
	}
	ttm, err := l.MetricSeries(context.Background(), "US:AAPL", "total_revenue", "TTM")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(ttm.Points); n != 5 || ttm.Points[n-1].Value != 416161e6 || ttm.Points[0].Label != "Q4 FY2024" {
		t.Errorf("TTM %+v", ttm.Points)
	}
	ms, err := l.Metrics(context.Background(), "US:AAPL")
	if err != nil || len(ms) == 0 || !slices.ContainsFunc(ms, func(m market.Metric) bool { return m.ID == "total_assets" && m.Category == "Balance sheet" }) {
		t.Errorf("metrics %+v, %v", ms, err)
	}
}

func TestEventsMergeKinds(t *testing.T) {
	l, _ := localWith(t, nil, "nasdaq surprise", "yahoo actions", "nasdaq news")
	from, to := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix(), time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC).Unix()
	ev, err := l.Events(context.Background(), "US:AAPL", from, to, nil)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[market.EventKind]int{}
	for i, e := range ev {
		kinds[e.Kind]++
		if i > 0 && e.Time < ev[i-1].Time {
			t.Errorf("not in order at %d: %+v", i, ev)
		}
	}
	if kinds[market.EarningsEvent] != 2 || kinds[market.DividendEvent] != 2 || kinds[market.SplitEvent] != 1 || kinds[market.HeadlineEvent] != 1 {
		t.Errorf("%v: %+v", kinds, ev)
	}
	only, err := l.Events(context.Background(), "US:AAPL", from, to, []market.EventKind{market.SplitEvent})
	if err != nil || len(only) != 1 || only[0].Value != 4 {
		t.Errorf("splits only: %+v, %v", only, err)
	}
}

// ADJ's ratios come only from amounts adjusted for the splits after them, as the bars are: Yahoo's, then
// Tiingo's divided by its later splits. Nasdaq's history has the amounts as paid (AAPL's 2013 dividend is $3.05
// there, 0.108929 at Yahoo) and no splits, so it marks the chart but never adjusts it; with no other source
// answering, the adjustment has nothing to go by and says which sources it asked.
func TestDividendsForAdjustment(t *testing.T) {
	l, _ := localWith(t, nil, "yahoo actions", "nasdaq div history")
	ev, err := l.Dividends(context.Background(), "US:AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 3 || ev[0].Kind != market.SplitEvent || ev[0].Value != 4 || ev[2].Kind != market.DividendEvent || ev[2].Value != 0.26 || ev[2].Time != 1762732800 {
		t.Errorf("Yahoo's: %+v", ev)
	}
	// Yahoo resting: Nasdaq's amounts aren't used, and the error names what was asked in plain words.
	providers.ActiveLimiter().Rest("yahoo", time.Now().Add(time.Minute), "made up")
	httpx.Shared = httpx.NewCache(400)
	ev, err = l.Dividends(context.Background(), "US:AAPL")
	if err == nil {
		t.Fatalf("with Yahoo resting the adjustment had %+v: Nasdaq's amounts as paid", ev)
	}
	tried := series.TriedOf(err)
	if len(tried) != 1 || tried[0].Source != "Yahoo" || tried[0].Why != "resting" {
		t.Errorf("the error %q tried %+v, want Yahoo resting", err, tried)
	}
	// The chart's marks still have Nasdaq's dividends, as paid, as TradingView's marks show them.
	marks, err := l.Events(context.Background(), "US:AAPL", 0, 2e9, []market.EventKind{market.DividendEvent})
	if err != nil || len(marks) != 2 || marks[1].Value != 0.26 || marks[1].Time != time.Date(2025, 11, 10, 0, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("Nasdaq's marks: %+v, %v", marks, err)
	}
}

// Tiingo's divCash is the amount as paid: with a key and Yahoo resting, ADJ has it divided by the splits after
// it, as Yahoo has it (AAPL's $0.82 of 2020-08-07 is 0.205 after the 4:1 split of 2020-08-31).
func TestTiingosDividendsAreSplitAdjusted(t *testing.T) {
	l, _ := localWith(t, testKeys{"tiingo/token": "made-up-token"}, "tiingo daily")
	providers.ActiveLimiter().Rest("yahoo", time.Now().Add(time.Minute), "made up")
	ev, err := l.Dividends(context.Background(), "US:AAPL")
	if err != nil {
		t.Fatal(err)
	}
	var divs []float64
	for _, e := range ev {
		if e.Kind == market.DividendEvent {
			divs = append(divs, e.Value)
		}
	}
	if !slices.Equal(divs, []float64{0.205, 0.205}) {
		t.Errorf("Tiingo's dividends for ADJ are %v, want both 0.205: %+v", divs, ev)
	}
}

// A panel's requests wait behind the charts on screen: at the screener's priority unless the caller says
// otherwise, and the chart's events at the alerts'.
func TestPanelsWaitBehindCharts(t *testing.T) {
	check := func(name string, net *fakeNet, want providers.Priority) {
		t.Helper()
		net.mu.Lock()
		defer net.mu.Unlock()
		if len(net.prios) == 0 {
			t.Fatalf("%s asked nothing", name)
		}
		for i, p := range net.prios {
			if p != want {
				t.Errorf("%s: %s at priority %d, want %d", name, net.asked[i], p, want)
			}
		}
		net.prios, net.asked = nil, nil
	}
	l, net := localWith(t, nil, "nasdaq summary", "nasdaq info", "nasdaq historical", "nasdaq news", "yahoo actions")
	l.Details(context.Background(), "US:AAPL")
	check("details", net, providers.PriorityScreener)
	l.Details(providers.WithPriority(context.Background(), providers.PriorityWatchlist), "US:MSFT")
	check("details asked by the watchlist", net, providers.PriorityWatchlist)
	l.Events(context.Background(), "US:AAPL", 0, 2e9, []market.EventKind{market.SplitEvent, market.HeadlineEvent})
	check("events", net, providers.PriorityAlerts)

	// A caller already gone asks nothing more (refcache_internal_test.go has a fetch shared with one).
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	net.mu.Lock()
	before := len(net.asked)
	net.mu.Unlock()
	l.News(ctx, market.NewsQuery{Symbol: "US:AAPL"})
	l.Details(ctx, "US:AAPL")
	net.mu.Lock()
	after := len(net.asked)
	net.mu.Unlock()
	if after != before {
		t.Errorf("a caller that went away asked %d more", after-before)
	}
}

// Forex Factory's file is this week's: another week says so. Date-only rows are whole days, not midnight UTC.
func TestCalendarsSayWhatTheyCover(t *testing.T) {
	l, _ := localWith(t, nil, "forex factory", "nasdaq earnings")
	p, err := l.Calendar(context.Background(), market.CalendarQuery{Kind: market.EconomicCalendar,
		From: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC), To: time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC)})
	if err != nil || p.Missing == nil || !strings.Contains(p.Missing.Why, "this week only") || p.Missing.Provider != "fred" {
		t.Errorf("another week: %+v, %v", p.Missing, err)
	}
	p, err = l.Calendar(context.Background(), market.CalendarQuery{Kind: market.EarningsCalendar,
		From: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)})
	if err != nil || len(p.Rows) != 1 || !p.Rows[0].AllDay {
		t.Errorf("earnings on a day: %+v, %v", p.Rows, err)
	}
	// Forex Factory's rows have their times.
	p, _ = l.Calendar(context.Background(), market.CalendarQuery{Kind: market.EconomicCalendar,
		From: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)})
	if len(p.Rows) == 0 || p.Rows[0].AllDay {
		t.Errorf("%+v", p.Rows)
	}
	// A date no calendar has is the request's fault.
	for _, from := range []time.Time{time.Date(1066, 10, 14, 0, 0, 0, 0, time.UTC), time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)} {
		if _, err := l.Calendar(context.Background(), market.CalendarQuery{Kind: market.EarningsCalendar, From: from}); err == nil {
			t.Errorf("%v: no error", from)
		}
	}
}

// This week is the user's: early on Monday in India it is already the new week.
func TestTheDefaultWeekIsTheUsers(t *testing.T) {
	l, net := localWith(t, nil, "nasdaq earnings")
	l.Zone, _ = time.LoadLocation("Asia/Kolkata")
	l.Now = func() time.Time { return time.Date(2026, 12, 13, 20, 0, 0, 0, time.UTC) } // Monday 01:30 in India
	l.Calendar(context.Background(), market.CalendarQuery{Kind: market.EarningsCalendar})
	if a := strings.Join(net.askedOf("api.nasdaq.com/api/calendar/earnings"), " "); !strings.Contains(a, "date=2026-12-14") || strings.Contains(a, "date=2026-12-11") {
		t.Errorf("asked %v", a)
	}
}

// The day's change is in the instrument's own steps, the 30-day average is of the last 30 daily bars with
// today's, as tradingview.com's "Avg. volume (30D)" is (AAPL on 16 Dec 2026: 42.96 M at 15:14 UTC and 43.07 M
// at 15:36, rising with the day's volume, where the 30 days before it average 44.87 M and the 29 before it
// with the day so far 43.0 to 43.1 M), and Finnhub's figures are as precise as they are meant.
func TestDetailsFiguresAreTidy(t *testing.T) {
	l, net := localWith(t, finnhubKey, "finnhub profile", "finnhub metric")
	net.routes = append(net.routes, route{host: "api.nasdaq.com", path: "/api/quote/AAPL/historical", file: "nasdaq_historical_noise.json"})
	l.Now = func() time.Time { return time.Date(2026, 12, 9, 18, 0, 0, 0, time.UTC) }
	d, err := l.Details(context.Background(), "US:AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if d.Change != -3.14 || d.ChangePct != -0.94 || d.AvgVolume30 != math.Round((6e7+4e7+1e6)/3) {
		t.Errorf("change %v %v, average %v", d.Change, d.ChangePct, d.AvgVolume30)
	}
	if s, _ := statOf(d.Stats, "Market cap"); s.Num != 3_881_519_100_000 || s.Value != "3.88\u202fT" {
		t.Errorf("%+v", s)
	}
}

// A coin of the same ticker that isn't this one (its price far from the chart's) gives no figures, and a coin
// is open: crypto trades all the time.
func TestACoinsFiguresAreItsOwn(t *testing.T) {
	l, net := localWith(t, nil, "coingecko sol")
	net.routes = append([]route{{host: "api.binance.com", path: "/api/v3/klines", file: "binance_sol.json"}}, net.routes...)
	d, err := l.Details(context.Background(), "BINANCE:SOLUSDT")
	if err != nil {
		t.Fatal(err)
	}
	if d.Price != 140 || d.Name == "Solana" || len(d.Stats) != 0 || d.Missing == nil || d.Status != market.Open {
		t.Errorf("%+v %+v", d, d.Missing)
	}
}

// The desktop and the page get the same answers: a series without a period is the quarters', and a statement
// that no source has says so once.
func TestFundamentalsDefaults(t *testing.T) {
	l, _ := localWith(t, secContact, "sec tickers", "sec facts")
	s, err := l.MetricSeries(context.Background(), "US:AAPL", "total_revenue", "")
	if err != nil || s.Period != "FQ" || len(s.Points) == 0 {
		t.Errorf("%+v, %v", s, err)
	}
	l, _ = localWith(t, secContact)
	f, err := l.Financials(context.Background(), "US:AAPL", "FY")
	if err != nil || f.Missing == nil || strings.Count(f.Missing.Why, "No source answered") != 1 {
		t.Errorf("%+v, %v", f.Missing, err)
	}
}

// The price is in the instrument's steps too, and a change across a step's edge (under a dollar to over) is in
// the finer of the two.
func TestAChangeInTheFinerSteps(t *testing.T) {
	l, net := localWith(t, nil)
	net.routes = append(net.routes, route{host: "api.nasdaq.com", path: "/api/quote/PENNY/historical", file: "nasdaq_historical_penny.json"})
	d, err := l.Details(context.Background(), "US:PENNY")
	if err != nil {
		t.Fatal(err)
	}
	if d.Price != 1.02 || d.Change != 0.0358 {
		t.Errorf("price %v, change %v", d.Price, d.Change)
	}
}

// An earnings event carries its figures as numbers, for the mark's colour and the card's rows: EPS and its
// estimate and the quarter it ends from Nasdaq's surprises; EPS, revenue and their estimates from Finnhub's
// calendar.
func TestEarningsEventsCarryTheirFigures(t *testing.T) {
	from, to := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).Unix(), time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC).Unix()
	is := func(p *float64, v float64) bool { return p != nil && *p == v }
	l, _ := localWith(t, nil, "nasdaq surprise")
	ev, err := l.Events(context.Background(), "US:AAPL", from, to, []market.EventKind{market.EarningsEvent})
	if err != nil || len(ev) != 2 {
		t.Fatalf("Nasdaq's: %+v, %v", ev, err)
	}
	if e := ev[1]; !is(e.EPSActual, 1.85) || !is(e.EPSEstimate, 1.77) || e.Period != "Sep 2025" || e.RevenueActual != nil || e.RevenueEstimate != nil {
		t.Errorf("Nasdaq's report: %+v", e)
	}
	l, _ = localWith(t, finnhubKey, "finnhub earnings")
	from, to = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix(), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix() // the file's report is 2026-10-30
	ev, err = l.Events(context.Background(), "US:AAPL", from, to, []market.EventKind{market.EarningsEvent})
	if err != nil || len(ev) != 1 {
		t.Fatalf("Finnhub's: %+v, %v", ev, err)
	}
	if e := ev[0]; !is(e.EPSActual, 1.85) || !is(e.EPSEstimate, 1.77) || !is(e.RevenueActual, 102470000000) || !is(e.RevenueEstimate, 102230000000) {
		t.Errorf("Finnhub's report: %+v", e)
	}
}

// The earnings calendar says when in the day a company reports, where its source does, and Nasdaq's has the
// company's market cap.
func TestEarningsCalendarHasTheHourAndMarketCap(t *testing.T) {
	q := market.CalendarQuery{Kind: market.EarningsCalendar, From: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}
	l, _ := localWith(t, nil, "nasdaq earnings")
	p, err := l.Calendar(context.Background(), q)
	if err != nil || len(p.Rows) != 1 {
		t.Fatalf("Nasdaq's: %+v, %v", p.Rows, err)
	}
	if r := p.Rows[0]; r.Hour != market.AfterClose || r.MarketCap == nil || *r.MarketCap != 150e9 {
		t.Errorf("Nasdaq's row: %+v", r)
	}
	l, _ = localWith(t, finnhubKey, "finnhub earnings")
	p, err = l.Calendar(context.Background(), q)
	if err != nil || len(p.Rows) != 1 {
		t.Fatalf("Finnhub's: %+v, %v", p.Rows, err)
	}
	if r := p.Rows[0]; r.Hour != market.AfterClose {
		t.Errorf("Finnhub's row: %+v", r)
	}
}

// Finnhub's quarterly view says its quarters are as filed; its years and other sources' quarters don't.
func TestFinnhubQuartersNote(t *testing.T) {
	l, net := localWith(t, finnhubKey, "nasdaq summary", "finnhub metric", "finnhub profile")
	net.routes = append(net.routes, route{host: "finnhub.io", path: "/api/v1/stock/financials-reported", file: "../../../providers/testdata/finnhub/reported.json"})
	f, err := l.Financials(context.Background(), "US:AAPL", "FQ")
	if err != nil || f.Fresh.Source != "Finnhub" || !strings.HasPrefix(f.Note, "Quarters as filed") {
		t.Errorf("quarters: %q from %s, %v", f.Note, f.Fresh.Source, err)
	}
	if f, _ := l.Financials(context.Background(), "US:AAPL", "FY"); f.Note != "" {
		t.Errorf("years: %q", f.Note)
	}
}
