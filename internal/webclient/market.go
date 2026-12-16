package webclient

// Client's market.Source: every panel's data over the server's routes (internal/server/routes_panels.go), so
// that the page's shell reads the same answers the desktop's reads in process.

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/market"
)

// Market is the panels' data of the server the page came from.
func (c *Client) Market() market.Source { return clientMarket{c} }

type clientMarket struct{ c *Client }

var _ market.Source = clientMarket{}

func (m clientMarket) Details(ctx context.Context, symbol string) (market.Details, error) {
	var d market.Details
	err := m.c.get(ctx, "/api/details", url.Values{"symbol": {symbol}}, &d)
	return d, err
}

// stamp is t as the routes take it, "" for a zero time.
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// query is q without its empty values.
func query(kv ...string) url.Values {
	q := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			q.Set(kv[i], kv[i+1])
		}
	}
	return q
}

func number(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (m clientMarket) News(ctx context.Context, q market.NewsQuery) (market.NewsPage, error) {
	var p market.NewsPage
	err := m.c.get(ctx, "/api/news/list", query("symbol", q.Symbol, "category", q.Category, "before", stamp(q.Before), "limit", number(q.Limit)), &p)
	return p, err
}

func (m clientMarket) Calendar(ctx context.Context, q market.CalendarQuery) (market.CalendarPage, error) {
	var p market.CalendarPage
	err := m.c.get(ctx, "/api/calendars/"+url.PathEscape(string(q.Kind)), query("from", stamp(q.From), "to", stamp(q.To),
		"countries", strings.Join(q.Countries, ","), "minImpact", number(q.MinImpact), "symbols", strings.Join(q.Symbols, ",")), &p)
	return p, err
}

func (m clientMarket) Screen(ctx context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	body, err := json.Marshal(q)
	if err != nil {
		return market.ScreenPage{}, err
	}
	var p market.ScreenPage
	err = m.c.post(ctx, "/api/screen", body, &p)
	return p, err
}

func (m clientMarket) Heatmap(ctx context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	var p market.HeatmapPage
	err := m.c.get(ctx, "/api/heatmap", query("market", q.Market, "sizeBy", q.SizeBy, "colorBy", q.ColorBy), &p)
	return p, err
}

func (m clientMarket) Metrics(ctx context.Context, symbol string) ([]market.Metric, error) {
	var out []market.Metric
	err := m.c.get(ctx, "/api/metrics", url.Values{"symbol": {symbol}}, &out)
	return out, err
}

func (m clientMarket) MetricSeries(ctx context.Context, symbol, metric, period string) (market.MetricSeries, error) {
	var s market.MetricSeries
	err := m.c.get(ctx, "/api/metrics/series", query("symbol", symbol, "metric", metric, "period", period), &s)
	return s, err
}

func (m clientMarket) Financials(ctx context.Context, symbol, period string) (market.Financials, error) {
	var f market.Financials
	err := m.c.get(ctx, "/api/financials/v2", query("symbol", symbol, "period", period), &f)
	return f, err
}

func (m clientMarket) Events(ctx context.Context, symbol string, from, to int64, kinds []market.EventKind) ([]market.ChartEvent, error) {
	k := make([]string, len(kinds))
	for i, x := range kinds {
		k[i] = string(x)
	}
	var out []market.ChartEvent
	err := m.c.get(ctx, "/api/chart-events", query("symbol", symbol, "from", strconv.FormatInt(from, 10), "to", strconv.FormatInt(to, 10),
		"kinds", strings.Join(k, ",")), &out)
	return out, err
}

// Dividends is the dividends and splits ADJ adjusts by. They are the source's own, not the chart's marks,
// whose amounts may be as paid.
func (m clientMarket) Dividends(ctx context.Context, symbol string) ([]market.ChartEvent, error) {
	var out []market.ChartEvent
	err := m.c.get(ctx, "/api/chart-dividends", query("symbol", symbol), &out)
	return out, err
}
