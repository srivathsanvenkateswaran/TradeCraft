package market

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

func f(v float64) *float64 { return &v }

// roundTrip sends v through encoding/json into a new value of its type, with a field of a later version added.
func roundTrip[T any](t *testing.T, v T) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	later := b
	if len(b) > 1 && b[0] == '{' {
		later = append([]byte(`{"aFieldOfALaterVersion":[1,{"x":2}],`), b[1:]...)
	}
	var back T
	if err := json.Unmarshal(later, &back); err != nil {
		t.Fatalf("%T: %v in %s", v, err, later)
	}
	if !reflect.DeepEqual(v, back) {
		t.Errorf("%T came back as\n%+v\nnot\n%+v\n(%s)", v, back, v, b)
	}
}

func TestTypesRoundTripJSON(t *testing.T) {
	at := time.Date(2026, 12, 9, 14, 30, 0, 0, time.UTC)
	fresh := series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Nasdaq"}
	miss := &Missing{What: "News for NSE stocks", Why: "No free source has news for Indian stocks yet.", Provider: "finnhub", Until: at}
	roundTrip(t, Details{Symbol: "US:AAPL", Name: "Apple Inc.", Exchange: "NASDAQ", Type: "stock", Currency: "USD", Sector: "Technology",
		Industry: "Computers", Price: 261.5, Change: 1.2, ChangePct: 0.46, Volume: 4e7, AvgVolume30: 5e7, Status: Open, NextChange: at,
		Stats: []Stat{{Name: "Market cap", Value: "3.9T", Num: 3.9e12, Unit: "USD"}}, Fresh: fresh, Missing: miss, Attribution: "Data from CoinGecko"})
	roundTrip(t, NewsQuery{Symbol: "US:AAPL", Category: "general", Before: at, Limit: 20})
	roundTrip(t, NewsPage{Items: []NewsItem{{ID: "finnhub:1", Title: "A", Summary: "B", Source: "Wire", URL: "https://x.example/1", Time: at, Symbols: []string{"US:AAPL"}}},
		Fresh: fresh, Missing: miss})
	roundTrip(t, CalendarQuery{Kind: EconomicCalendar, From: at, To: at.Add(time.Hour), Countries: []string{"US"}, MinImpact: 2, Symbols: []string{"US:AAPL"}})
	roundTrip(t, CalendarPage{Rows: []CalendarRow{{Time: at, Country: "US", Title: "CPI", Symbol: "", Impact: 3, Actual: "0.3%", Forecast: "0.2%", Previous: "0.4%",
		EPSEstimate: f(1.2), EPSActual: f(1.3), RevenueEstimate: f(1e9), RevenueActual: f(1.1e9), Amount: f(0.26), ExDate: at, PayDate: at, Price: "$17-19", Shares: "1,000"}},
		Fresh: fresh})
	roundTrip(t, ScreenQuery{Market: "us", Filters: []ScreenFilter{{Column: "market_cap", Op: ">", Value: 1e10, Value2: 2e10, Text: "x", Rules: json.RawMessage(`{"rsi":30}`)}},
		Columns: []string{"close"}, Sort: "volume", Desc: true, Offset: 50, Limit: 50})
	roundTrip(t, ScreenPage{Columns: []Column{{ID: "close", Title: "Price", Unit: "USD", Kind: "price"}},
		Rows: []ScreenRow{{Symbol: "US:AAPL", Name: "Apple", Values: map[string]float64{"close": 1}, Texts: map[string]string{"sector": "Tech"}}}, Total: 1, Fresh: fresh})
	roundTrip(t, HeatmapQuery{Market: "crypto", SizeBy: "market_cap", ColorBy: "change"})
	roundTrip(t, HeatmapPage{Tiles: []HeatTile{{Symbol: "BINANCE:BTCUSDT", Name: "Bitcoin", Group: "", Size: 1e12, Change: -1}}, Fresh: fresh, Attribution: "Data from CoinGecko"})
	roundTrip(t, MetricSeries{Metric: Metric{ID: "total_revenue", Name: "Total revenue", Category: "Income statement", Unit: "USD"}, Period: "FQ",
		Points: []MetricPoint{{Time: 1, Value: 2, Label: "Q3 FY2025"}}, Fresh: fresh})
	roundTrip(t, Financials{Symbol: "US:AAPL", Statements: []Statement{{Name: "Income statement", Period: "FY", Columns: []string{"FY2025"},
		Rows: []StatementRow{{Metric: Metric{ID: "total_revenue"}, Values: []*float64{f(1), nil}}}}}, Stats: []Stat{{Name: "P/E", Num: 30}}, Fresh: fresh, Missing: miss, Attribution: "SEC"})
	roundTrip(t, ChartEvent{Kind: EarningsEvent, Time: 1700000000, Title: "Earnings", Detail: "EPS 1.2", URL: "https://x.example", Impact: 2})
	roundTrip(t, SourceRow{ID: "finnhub", Name: "Finnhub", Group: "us-stock", Adds: "news", Fields: []SourceField{{Name: "key", Label: "API key", Secret: true, Masked: "Hx…tX", Env: "TRADECRAFT_FINNHUB_KEY"}},
		State: "ok", Until: &at, Usage: SourceUsage{Today: 1, Month: 2, Limits: []SourceLimit{{N: 60, Per: 60, What: "requests"}}}, Login: &SourceLogin{Kind: "code", Expires: &at}})
}

func TestMissingIsOmittedWhenNil(t *testing.T) {
	for _, v := range []any{Details{}, NewsPage{}, CalendarPage{}, ScreenPage{}, HeatmapPage{}, Financials{}} {
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), "missing") {
			t.Errorf("%T: %s", v, b)
		}
	}
	b, _ := json.Marshal(NewsPage{Missing: &Missing{What: "News", Why: "none"}})
	if !strings.Contains(string(b), `"missing":{"what":"News","why":"none"}`) {
		t.Errorf("a Missing with only its words: %s", b)
	}
}

func TestMarketImportsOnlySeries(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Fields(string(out)) {
		if strings.HasPrefix(p, "tradecraft/") && p != "tradecraft/internal/market" && p != "tradecraft/internal/series" {
			t.Errorf("internal/market is built from %s", p)
		}
	}
}
