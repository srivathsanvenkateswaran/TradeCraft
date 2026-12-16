package webclient

import (
	"context"
	"net/http/httptest"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// echoSource is a market.Source that answers each method with a value made from what it was asked.
type echoSource struct{ asked []any }

var at = time.Date(2026, 12, 9, 14, 30, 0, 0, time.UTC)

func f64(v float64) *float64 { return &v }

var fresh = series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Nasdaq"}

func (e *echoSource) Details(_ context.Context, symbol string) (market.Details, error) {
	e.asked = append(e.asked, symbol)
	return market.Details{Symbol: symbol, Name: "Apple", Price: 262.1, Status: market.Open, NextChange: at, Stats: []market.Stat{{Name: "P/E", Num: 35}}, Fresh: fresh}, nil
}

func (e *echoSource) News(_ context.Context, q market.NewsQuery) (market.NewsPage, error) {
	e.asked = append(e.asked, q)
	return market.NewsPage{Items: []market.NewsItem{{Title: q.Symbol, Time: at}}, Missing: &market.Missing{What: "x", Why: "y", Until: at}}, nil
}

func (e *echoSource) Calendar(_ context.Context, q market.CalendarQuery) (market.CalendarPage, error) {
	e.asked = append(e.asked, q)
	return market.CalendarPage{Rows: []market.CalendarRow{{Time: q.From, Title: string(q.Kind), EPSEstimate: f64(1.5)}}, Fresh: fresh}, nil
}

func (e *echoSource) Screen(_ context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	e.asked = append(e.asked, q)
	return market.ScreenPage{Columns: []market.Column{{ID: "close", Title: "Price", Kind: "price"}},
		Rows: []market.ScreenRow{{Symbol: "US:AAPL", Values: map[string]float64{"close": 1}}}, Total: 7}, nil
}

func (e *echoSource) Heatmap(_ context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	e.asked = append(e.asked, q)
	return market.HeatmapPage{Tiles: []market.HeatTile{{Symbol: q.Market, Size: 2, Change: -1}}, Attribution: "Data from CoinGecko"}, nil
}

func (e *echoSource) Metrics(_ context.Context, symbol string) ([]market.Metric, error) {
	e.asked = append(e.asked, symbol)
	return []market.Metric{{ID: "total_revenue", Name: "Total revenue"}}, nil
}

func (e *echoSource) MetricSeries(_ context.Context, symbol, metric, period string) (market.MetricSeries, error) {
	e.asked = append(e.asked, []string{symbol, metric, period})
	return market.MetricSeries{Metric: market.Metric{ID: metric}, Period: period, Points: []market.MetricPoint{{Time: 1, Value: 2, Label: "Q1 FY2025"}}}, nil
}

func (e *echoSource) Financials(_ context.Context, symbol, period string) (market.Financials, error) {
	e.asked = append(e.asked, []string{symbol, period})
	return market.Financials{Symbol: symbol, Statements: []market.Statement{{Name: "Income statement", Period: period, Columns: []string{"FY2025"},
		Rows: []market.StatementRow{{Metric: market.Metric{ID: "r"}, Values: []*float64{f64(3), nil}}}}}}, nil
}

func (e *echoSource) Events(_ context.Context, symbol string, from, to int64, kinds []market.EventKind) ([]market.ChartEvent, error) {
	e.asked = append(e.asked, []any{symbol, from, to, kinds})
	return []market.ChartEvent{{Kind: market.SplitEvent, Time: from, Value: 4}}, nil
}

func (e *echoSource) Dividends(_ context.Context, symbol string) ([]market.ChartEvent, error) {
	e.asked = append(e.asked, "dividends of "+symbol)
	return []market.ChartEvent{{Kind: market.DividendEvent, Time: 7, Value: 0.25}}, nil
}

func TestMarketOverHTTP(t *testing.T) {
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	src := &echoSource{}
	s := server.New(server.Config{Web: fstest.MapFS{}, Market: src})
	alerts.Default().Stop()
	srv := httptest.NewServer(s)
	t.Cleanup(func() { srv.Close(); s.State().Close() })
	m := (&Client{Fetch: httpFetcher{base: srv.URL}}).Market()
	ctx := context.Background()
	same := func(what string, got, want any, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", what, err)
		} else if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got\n%+v\nwant\n%+v", what, got, want)
		}
	}
	asked := func(what string, want any) {
		t.Helper()
		if len(src.asked) == 0 || !reflect.DeepEqual(src.asked[len(src.asked)-1], want) {
			t.Errorf("%s asked %#v, want %#v", what, src.asked, want)
		}
	}

	d, err := m.Details(ctx, "US:AAPL")
	want, _ := src.Details(ctx, "US:AAPL")
	same("details", d, want, err)

	nq := market.NewsQuery{Symbol: "US:AAPL", Category: "general", Before: at.Add(123456789), Limit: 20} // to the nanosecond, as the desktop pages
	n, err := m.News(ctx, nq)
	asked("news", nq)
	wantN, _ := src.News(ctx, nq)
	same("news", n, wantN, err)

	cq := market.CalendarQuery{Kind: market.EarningsCalendar, From: at, To: at.Add(48 * time.Hour), Countries: []string{"US", "IN"}, MinImpact: 2, Symbols: []string{"US:AAPL"}}
	c, err := m.Calendar(ctx, cq)
	asked("calendar", cq)
	wantC, _ := src.Calendar(ctx, cq)
	same("calendar", c, wantC, err)

	sq := market.ScreenQuery{Market: "us", Filters: []market.ScreenFilter{{Column: "change", Op: "<", Value: -1}}, Columns: []string{"close"}, Sort: "volume", Desc: true, Offset: 10, Limit: 5}
	sp, err := m.Screen(ctx, sq)
	asked("screen", sq)
	wantS, _ := src.Screen(ctx, sq)
	same("screen", sp, wantS, err)

	hq := market.HeatmapQuery{Market: "crypto", SizeBy: "volume", ColorBy: "change"}
	h, err := m.Heatmap(ctx, hq)
	asked("heatmap", hq)
	wantH, _ := src.Heatmap(ctx, hq)
	same("heatmap", h, wantH, err)

	ms, err := m.Metrics(ctx, "US:AAPL")
	wantM, _ := src.Metrics(ctx, "US:AAPL")
	same("metrics", ms, wantM, err)

	ser, err := m.MetricSeries(ctx, "US:AAPL", "total_revenue", "TTM")
	asked("series", []string{"US:AAPL", "total_revenue", "TTM"})
	wantSer, _ := src.MetricSeries(ctx, "US:AAPL", "total_revenue", "TTM")
	same("series", ser, wantSer, err)

	fin, err := m.Financials(ctx, "US:AAPL", "FQ")
	wantF, _ := src.Financials(ctx, "US:AAPL", "FQ")
	same("financials", fin, wantF, err)

	kinds := []market.EventKind{market.EarningsEvent, market.HeadlineEvent}
	ev, err := m.Events(ctx, "US:AAPL", 100, 200, kinds)
	asked("events", []any{"US:AAPL", int64(100), int64(200), kinds})
	wantE, _ := src.Events(ctx, "US:AAPL", 100, 200, kinds)
	same("events", ev, wantE, err)

	// ADJ's dividends are the source's own (split-adjusted amounts only), not the chart's marks, which have
	// amounts as paid too.
	divs, err := m.Dividends(ctx, "US:AAPL")
	asked("dividends", "dividends of US:AAPL")
	wantD, _ := src.Dividends(ctx, "US:AAPL")
	same("dividends", divs, wantD, err)
}
