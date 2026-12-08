package server

import (
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"tradecraft/internal/providers"
	"tradecraft/internal/series"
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
			ch, err := providers.GetCandles(r.Context(), lastQuery(r, "symbol"), lastQuery(r, "tf"), providers.ParseLimit(lastQuery(r, "limit")))
			if err != nil {
				return nil, err
			}
			sent := sendableBars(ch.Candles)
			if len(sent) == 0 && len(ch.Candles) > 0 {
				return nil, Errorf(502, "%d bars had no price", len(ch.Candles)) // as the desktop's chart says
			}
			ch.Candles = sent
			return ch, nil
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

// sendableBars is bars as JSON can hold them, which has no NaN and no infinity. A bar of which a price isn't
// a number is left out, as the desktop's chart leaves it out (shell's cleanBars). A volume that isn't one is
// 0: today's browser version takes a missing volume for 0, and null would decode to 0 in the web page. bars
// is the cache's, which others read: it isn't changed, and it is the answer when there is nothing to clean.
func sendableBars(bars []series.Candle) []series.Candle {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	priced := func(b series.Candle) bool {
		return finite(b.Open) && finite(b.High) && finite(b.Low) && finite(b.Close)
	}
	if !slices.ContainsFunc(bars, func(b series.Candle) bool { return !priced(b) || !finite(b.Volume) }) {
		return bars
	}
	out := make([]series.Candle, 0, len(bars))
	for _, b := range bars {
		if !priced(b) {
			continue
		}
		if !finite(b.Volume) {
			b.Volume = 0
		}
		out = append(out, b)
	}
	return out
}

// lastQuery is a query parameter, the last one when repeated (Object.fromEntries in the Node app).
func lastQuery(r *http.Request, key string) string {
	v := r.URL.Query()[key]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}
