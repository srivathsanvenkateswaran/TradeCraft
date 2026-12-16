package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/market"
)

// Every panel's data (market.Source, served by Config.Market: in process, marketinfo.Local). Each answer has
// its freshness and, when it is empty or partial, what is missing and why. They read only, and a paired
// browser may use them all.
//
//	GET  /api/details?symbol=                                          market.Details
//	GET  /api/news/list?symbol=&category=&before=&limit=               market.NewsPage
//	GET  /api/calendars/{kind}?from=&to=&countries=&minImpact=&symbols= market.CalendarPage
//	POST /api/screen                                                   market.ScreenQuery → market.ScreenPage
//	GET  /api/heatmap?market=&sizeBy=&colorBy=                         market.HeatmapPage
//	GET  /api/metrics?symbol=                                          []market.Metric
//	GET  /api/metrics/series?symbol=&metric=&period=                   market.MetricSeries
//	GET  /api/financials/v2?symbol=&period=                            market.Financials
//	GET  /api/chart-events?symbol=&from=&to=&kinds=                    []market.ChartEvent
//	GET  /api/chart-dividends?symbol=                                  []market.ChartEvent, for ADJ
//
// Times are RFC 3339 or YYYY-MM-DD, and UTC seconds for the chart's events. Lists are comma-separated.
// Today's /api/news, /api/financials, /api/earnings, /api/dividends, /api/calendar and /api/screener answer
// as they did: today's page reads them.
func init() {
	register(func(s *Server) {
		s.api("GET /api/details", func(r *http.Request) (any, error) {
			return s.Market().Details(r.Context(), lastQuery(r, "symbol"))
		})
		s.api("GET /api/news/list", func(r *http.Request) (any, error) {
			before, err := timeQuery(r, "before")
			if err != nil {
				return nil, err
			}
			limit, err := intQuery(r, "limit")
			if err != nil {
				return nil, err
			}
			return s.Market().News(r.Context(), market.NewsQuery{Symbol: lastQuery(r, "symbol"), Category: lastQuery(r, "category"), Before: before, Limit: limit})
		})
		s.api("GET /api/calendars/{kind}", func(r *http.Request) (any, error) {
			from, err := timeQuery(r, "from")
			if err != nil {
				return nil, err
			}
			to, err := timeQuery(r, "to")
			if err != nil {
				return nil, err
			}
			impact, err := intQuery(r, "minImpact")
			if err != nil {
				return nil, err
			}
			return s.Market().Calendar(r.Context(), market.CalendarQuery{Kind: market.CalendarKind(r.PathValue("kind")), From: from, To: to,
				Countries: listQuery(r, "countries"), MinImpact: impact, Symbols: listQuery(r, "symbols")})
		})
		s.api("POST /api/screen", func(r *http.Request) (any, error) {
			var q market.ScreenQuery
			if err := ReadBody(r, screenBody, &q); err != nil {
				return nil, err
			}
			// A custom condition runs on every row's bars, as a scan does, and waits for room as one.
			for _, f := range q.Filters {
				if len(f.Rules) > 0 {
					return heavyRun(r, func(ctx context.Context) (any, error) { return s.Market().Screen(ctx, q) })
				}
			}
			return s.Market().Screen(r.Context(), q)
		})
		s.api("GET /api/heatmap", func(r *http.Request) (any, error) {
			return s.Market().Heatmap(r.Context(), market.HeatmapQuery{Market: lastQuery(r, "market"), SizeBy: lastQuery(r, "sizeBy"), ColorBy: lastQuery(r, "colorBy")})
		})
		s.api("GET /api/metrics", func(r *http.Request) (any, error) {
			return s.Market().Metrics(r.Context(), lastQuery(r, "symbol"))
		})
		s.api("GET /api/metrics/series", func(r *http.Request) (any, error) {
			return s.Market().MetricSeries(r.Context(), lastQuery(r, "symbol"), lastQuery(r, "metric"), lastQuery(r, "period"))
		})
		s.api("GET /api/financials/v2", func(r *http.Request) (any, error) {
			return s.Market().Financials(r.Context(), lastQuery(r, "symbol"), lastQuery(r, "period"))
		})
		s.api("GET /api/chart-dividends", func(r *http.Request) (any, error) {
			// ADJ's: amounts adjusted for later splits only, which the chart's marks (above) aren't all.
			return s.Market().Dividends(r.Context(), lastQuery(r, "symbol"))
		})
		s.api("GET /api/chart-events", func(r *http.Request) (any, error) {
			from, err := int64Query(r, "from", 0)
			if err != nil {
				return nil, err
			}
			to, err := int64Query(r, "to", time.Now().Unix()+366*86400)
			if err != nil {
				return nil, err
			}
			var kinds []market.EventKind
			for _, k := range listQuery(r, "kinds") {
				kinds = append(kinds, market.EventKind(k))
			}
			return s.Market().Events(r.Context(), lastQuery(r, "symbol"), from, to, kinds)
		})
	})
}

// screenBody is the most a screener's query may be: its filters, a custom condition among them.
const screenBody = 64 << 10

// Market is the panels' data this server serves: the one Source of the process, which the desktop's shells
// read too.
func (s *Server) Market() market.Source { return s.market }

// timeQuery is the query's name as a time: RFC 3339, YYYY-MM-DD (UTC midnight) or UTC seconds; zero when it
// isn't there.
func timeQuery(r *http.Request, name string) (time.Time, error) {
	v := lastQuery(r, name)
	if v == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t, nil
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		return time.Unix(n, 0).UTC(), nil
	}
	return time.Time{}, Errorf(400, "%s is a date (2026-12-09), a time (2026-12-09T14:30:00Z) or UTC seconds", name)
}

func intQuery(r *http.Request, name string) (int, error) {
	v := lastQuery(r, name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, Errorf(400, "%s is a whole number", name)
	}
	return n, nil
}

func int64Query(r *http.Request, name string, or int64) (int64, error) {
	v := lastQuery(r, name)
	if v == "" {
		return or, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, Errorf(400, "%s is a time in UTC seconds", name)
	}
	return n, nil
}

// listQuery is the query's name split at its commas, without empty items.
func listQuery(r *http.Request, name string) []string {
	var out []string
	for _, v := range strings.Split(lastQuery(r, name), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
