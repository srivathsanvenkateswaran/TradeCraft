package server

import (
	"math"
	"net/http"

	"tradecraft/internal/marketinfo"
)

// Market info (internal/marketinfo): earnings and dividend calendars, news and financials.
// Like the Node app, these answer any method.
func init() {
	register(func(s *Server) {
		s.api("/api/earnings", func(r *http.Request) (any, error) {
			return marketinfo.Earnings(r.Context(), daysQuery(r)), nil
		})
		s.api("/api/dividends", func(r *http.Request) (any, error) {
			return marketinfo.Dividends(r.Context(), daysQuery(r)), nil
		})
		s.api("/api/news", func(r *http.Request) (any, error) {
			return marketinfo.GetNews(r.Context(), lastQuery(r, "symbol"))
		})
		s.api("/api/financials", func(r *http.Request) (any, error) {
			frequency := "annual" // the default when the query leaves it out, not when it's empty
			if v, ok := r.URL.Query()["frequency"]; ok {
				frequency = v[len(v)-1]
			}
			return marketinfo.GetFinancials(r.Context(), lastQuery(r, "symbol"), frequency)
		})
	})
}

// daysQuery is Number(q.days) || 5.
func daysQuery(r *http.Request) float64 {
	d := math.NaN()
	if v, ok := r.URL.Query()["days"]; ok {
		d = marketinfo.Number(v[len(v)-1])
	}
	if d == 0 || math.IsNaN(d) {
		return 5
	}
	return d
}
