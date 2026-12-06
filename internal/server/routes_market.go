package server

import (
	"net/http"
	"path/filepath"
	"strings"

	"tradecraft/internal/providers"
)

// Market data: symbol lookup, charts, quotes, spreads, screeners and the economic calendar.
func init() {
	register(func(s *Server) {
		if s.cfg.Root != "" {
			providers.FixtureDir = filepath.Join(s.cfg.Root, "quant-terminal", "test", "fixtures")
		}
		s.OnHealth(func(h map[string]any) {
			h["providers"] = providers.Health()
			h["feeds"] = providers.FeedsConfigured()
			if providers.YahooAvailable() {
				h["yahoo"] = "available"
			} else {
				h["yahoo"] = "rate limited"
			}
		})

		s.api("GET /api/probe", func(r *http.Request) (any, error) {
			return providers.ProbeAll(r.Context()), nil
		})
		s.api("GET /api/resolve", func(r *http.Request) (any, error) {
			return providers.Resolve(r.Context(), lastQuery(r, "symbol"))
		})
		s.api("GET /api/search", func(r *http.Request) (any, error) {
			return providers.Search(r.Context(), lastQuery(r, "q")), nil
		})
		s.api("GET /api/spread", func(r *http.Request) (any, error) {
			return providers.GetSpread(r.Context(), lastQuery(r, "symbol"))
		})
		s.api("GET /api/candles", func(r *http.Request) (any, error) {
			return providers.GetCandles(r.Context(), lastQuery(r, "symbol"), lastQuery(r, "tf"), providers.ParseLimit(lastQuery(r, "limit")))
		})
		s.api("GET /api/quotes", func(r *http.Request) (any, error) {
			var symbols []string
			for _, s := range strings.Split(lastQuery(r, "symbols"), ",") {
				if s != "" {
					symbols = append(symbols, s)
				}
			}
			return providers.GetQuotes(r.Context(), symbols[:min(200, len(symbols))]), nil
		})
		s.api("GET /api/calendar", func(r *http.Request) (any, error) {
			return providers.EconomicCalendar(r.Context())
		})
		s.api("GET /api/screener", func(r *http.Request) (any, error) {
			switch u := lastQuery(r, "universe"); u {
			case "", "crypto":
				return providers.CryptoScreener(r.Context())
			case "india":
				return providers.IndiaScreener(r.Context())
			case "etf":
				return providers.StockScreener(r.Context(), "etf")
			default:
				return providers.StockScreener(r.Context(), "stocks")
			}
		})
	})
}

// lastQuery is a query parameter, the last one when repeated (Object.fromEntries in the Node app).
func lastQuery(r *http.Request, key string) string {
	v := r.URL.Query()[key]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}
