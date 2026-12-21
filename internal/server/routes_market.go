package server

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Market data: symbol lookup, charts, quotes, spreads, screeners and the economic calendar.
func init() {
	register(func(s *Server) {
		if s.cfg.Root != "" {
			providers.FixtureDir = filepath.Join(s.cfg.Root, "quant-terminal", "test", "fixtures")
		}
		providers.SetLimiter(providers.NewLimiter(s.cfg.Usage))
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
			// Several symbols at once (symbols=a,b,c) are one answer keyed by symbol, each with its error;
			// Binance's go to the exchange as one request. Answers are shared for 2 s.
			if list := lastQuery(r, "symbols"); list != "" {
				return providers.GetSpreads(r.Context(), strings.Split(list, ",")), nil
			}
			return providers.GetSpreadShared(r.Context(), lastQuery(r, "symbol"))
		})
		s.api("GET /api/candles", func(r *http.Request) (any, error) {
			ch, err := candles(r)
			if errors.Is(err, providers.ErrNoHistory) {
				return noHistory(err), nil
			}
			if err != nil {
				return nil, err
			}
			sent := sendableBars(ch.Candles)
			if len(sent) == 0 && len(ch.Candles) > 0 {
				return nil, Errorf(502, "%d bars had no price", len(ch.Candles)) // as the desktop's chart says
			}
			ch.Candles = sent
			providers.Want(r.Context(), ch.Symbol, "chart") // its daily history, filled in the background
			if lastQuery(r, "days") == "1" {
				on := ta.On{Symbol: ch.Symbol, Tf: ch.Tf}
				return datedChart{ch, ta.TradeDays(sent, on), ta.Closes(sent, on)}, nil
			}
			return ch, nil
		})
		s.api("GET /api/quotes", func(r *http.Request) (any, error) {
			var symbols []string
			for _, s := range strings.Split(lastQuery(r, "symbols"), ",") {
				if s != "" {
					symbols = append(symbols, s)
				}
			}
			qs := providers.GetQuotes(r.Context(), symbols[:min(200, len(symbols))])
			if s.paper != nil {
				// The paper account's session, which decides what an order does (the classic page's ticket).
				for sym, q := range qs {
					if q.Error == "" {
						q.Market = s.paper.Market(sym)
						qs[sym] = q
					}
				}
			}
			return qs, nil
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

// datedChart is a chart with its exchange's days, which the classic page's JavaScript computes VWAP and the rest
// with: the tables of hours and holidays are Go's alone. /api/candles sends it when asked with days=1.
type datedChart struct {
	series.Chart
	Days   []ta.TradeDay `json:"days,omitempty"`
	Closes []int64       `json:"closes,omitempty"`
}

// candles answers /api/candles: the latest bars, or with end= (UTC seconds) the bars that opened before it.
// With eth=1 the pre- and post-market bars come too, where the symbol's exchange has them (series.WithExtended).
func candles(r *http.Request) (series.Chart, error) {
	symbol, tf, limit := lastQuery(r, "symbol"), lastQuery(r, "tf"), providers.ParseLimit(lastQuery(r, "limit"))
	ctx := r.Context()
	if lastQuery(r, "eth") == "1" {
		ctx = series.WithExtended(ctx)
	}
	e := lastQuery(r, "end")
	if e == "" {
		return providers.GetCandles(ctx, symbol, tf, limit)
	}
	end, err := strconv.ParseInt(e, 10, 64)
	if err != nil || end < 0 {
		return series.Chart{}, Errorf(400, "end is a time in seconds since 1970, not %q", e)
	}
	// With the request's cancel, unlike GetCandles: a page before a time is one chart's, seldom shared, and a
	// replay that moves on leaves the fetch for the page before behind. CandlesBefore fetches again for a
	// caller whose shared fetch another's cancel ended.
	return providers.CandlesBefore(ctx, symbol, tf, end, limit)
}

// noHistory is the 422 of a symbol whose sources can't give bars before a time.
func noHistory(err error) Raw {
	b, _ := json.Marshal(map[string]any{"error": err.Error(), "noHistory": true})
	return Raw{Status: 422, Body: b}
}

// lastQuery is a query parameter, the last one when repeated (Object.fromEntries in the Node app).
func lastQuery(r *http.Request, key string) string {
	v := r.URL.Query()[key]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}
