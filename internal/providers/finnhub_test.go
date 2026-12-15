package providers

import (
	"context"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/version"
)

func withFinnhub(t *testing.T) {
	t.Helper()
	withKeys(t, testKeys{"finnhub/key": madeUpKey})
	serve(t, map[string]string{
		"/api/v1/quote":                     "finnhub/quote.json",
		"/api/v1/company-news":              "finnhub/company-news.json",
		"/api/v1/news":                      "finnhub/company-news.json",
		"/api/v1/calendar/earnings":         "finnhub/earnings.json",
		"/api/v1/calendar/ipo":              "finnhub/ipo.json",
		"/api/v1/stock/metric":              "finnhub/metric.json",
		"/api/v1/stock/financials-reported": "finnhub/reported.json",
		"/api/v1/stock/market-holiday":      "finnhub/holiday.json",
	})
}

func ymd(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestFinnhubSendsTheKeyInAHeader(t *testing.T) {
	withFinnhub(t)
	if _, err := finnhubQuote(context.Background(), "AAPL"); err != nil {
		t.Fatal(err)
	}
	c := callList()[0]
	if c.headers.Get("X-Finnhub-Token") != madeUpKey || strings.Contains(c.url, madeUpKey) {
		t.Errorf("asked %s with %v", c.url, c.headers)
	}
	if ua := c.headers.Get("User-Agent"); ua != version.UserAgent() {
		t.Errorf("the User-Agent is %q", ua)
	}
}

func TestFinnhubQuote(t *testing.T) {
	withFinnhub(t)
	q, err := finnhubQuote(context.Background(), "AAPL")
	if err != nil || q.Price != 261.74 || q.ChangePct != 0.3989 {
		t.Errorf("%+v, %v", q, err)
	}
	if u := callList()[0].url; u != "https://finnhub.io/api/v1/quote?symbol=AAPL" {
		t.Errorf("asked %s", u)
	}
}

func TestFinnhubCompanyNews(t *testing.T) {
	withFinnhub(t)
	items, err := finnhubNews(context.Background(), "AAPL", ymd("2025-12-01"), ymd("2025-12-15"))
	if err != nil || len(items) != 2 {
		t.Fatalf("%d items, %v", len(items), err)
	}
	a := items[0]
	if a.Title != "A made-up headline" || a.Source != "Example Wire" || a.URL != "https://news.example/101" || a.Time.Unix() != 1765700000 || a.Symbols[0] != "US:AAPL" {
		t.Errorf("%+v", a)
	}
	if items[1].URL != "" || len(items[1].Symbols) != 2 {
		t.Errorf("a link that isn't http: %+v", items[1])
	}
	if u := callList()[0].url; !strings.Contains(u, "/company-news?from=2025-12-01&symbol=AAPL&to=2025-12-15") {
		t.Errorf("asked %s", u)
	}
	if _, err := finnhubNews(context.Background(), "", time.Time{}, time.Time{}); err != nil || !strings.HasSuffix(callList()[1].url, "/news?category=general") {
		t.Errorf("market news: %v", err)
	}
}

func TestFinnhubEarningsWithEstimates(t *testing.T) {
	withFinnhub(t)
	rows, err := finnhubEarnings(context.Background(), ymd("2025-10-01"), ymd("2026-02-01"))
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	// In the order of their dates.
	if r := rows[0]; r.Symbol != "US:AAPL" || *r.EPSActual != 1.85 || *r.EPSEstimate != 1.77 || *r.RevenueActual != 102470000000 {
		t.Errorf("%+v", r)
	}
	if r := rows[1]; r.EPSActual != nil || *r.RevenueEstimate != 137400000000 || !r.Time.Equal(ymd("2026-01-28")) {
		t.Errorf("%+v", r)
	}
}

func TestFinnhubTheRest(t *testing.T) {
	withFinnhub(t)
	ctx := context.Background()
	if rows, err := finnhubIPOs(ctx, ymd("2026-01-01"), ymd("2026-02-01")); err != nil || rows[0].Title != "Example Robotics Inc" ||
		rows[0].Price != "18.00-20.00" || rows[0].Shares != "12,500,000" {
		t.Errorf("IPOs: %+v, %v", rows, err)
	}
	stats, err := finnhubBasics(ctx, "AAPL")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]float64{}
	for _, s := range stats {
		found[s.Name] = s.Num
	}
	if found["Market cap"] != 3960000.5e6 || found["P/E (TTM)"] != 35.2 {
		t.Errorf("basics: %+v", stats)
	}
	st, err := finnhubReported(ctx, "AAPL", "annual")
	if err != nil || len(st) != 3 {
		t.Fatalf("reported: %+v, %v", st, err)
	}
	inc := st[0]
	if inc.Name != "Income statement" || len(inc.Columns) != 2 || inc.Columns[0] != "FY2025" || inc.Rows[0].Metric.Name != "Net sales" ||
		*inc.Rows[0].Values[1] != 391035000000 || inc.Rows[1].Values[1] != nil {
		t.Errorf("the income statement is %+v", inc)
	}
	// Half days aren't holidays.
	if days, err := finnhubHolidays(ctx); err != nil || len(days) != 1 || !days[0].Equal(ymd("2026-12-25")) {
		t.Errorf("holidays: %v, %v", days, err)
	}
}

// What Finnhub charges for is never asked: a free key's answer would be a 403 each time.
func TestFinnhubPremiumIsNotCalled(t *testing.T) {
	withFinnhub(t)
	ctx := context.Background()
	for _, s := range []string{"1D", "5m"} {
		GetCandles(ctx, "US:AAPL", s, 10)
	}
	finnhubQuote(ctx, "AAPL")
	finnhubNews(ctx, "AAPL", ymd("2025-12-01"), ymd("2025-12-15"))
	finnhubEarnings(ctx, ymd("2025-12-01"), ymd("2025-12-15"))
	finnhubIPOs(ctx, ymd("2025-12-01"), ymd("2025-12-15"))
	finnhubBasics(ctx, "AAPL")
	finnhubReported(ctx, "AAPL", "annual")
	EconomicCalendar(ctx)
	for _, c := range callList() {
		for _, premium := range []string{"/stock/candle", "/calendar/economic", "/stock/dividend", "/stock/split"} {
			if strings.Contains(c.url, "finnhub.io") && strings.Contains(c.url, premium) {
				t.Errorf("asked %s", c.url)
			}
		}
	}
}

func TestNoFinnhubKeyAsksNothing(t *testing.T) {
	withKeys(t, testKeys{})
	if _, err := finnhubQuote(context.Background(), "AAPL"); err == nil || len(callList()) != 0 {
		t.Errorf("%v, %d requests", err, len(callList()))
	}
}
