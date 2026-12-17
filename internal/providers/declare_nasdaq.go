package providers

import (
	"time"

	"tradecraft/internal/series"
)

// Nasdaq's website API (nasdaq.go): US bars, the watchlist's batch quotes, the stock and ETF screeners and
// symbol lookup. Its delay waits for stage 4's TM5, as Yahoo's does.

func init() {
	unknown := series.Freshness{Kind: series.UnknownDelay}
	Register(&source{
		id: "nasdaq",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Nasdaq",
				Serves: []Capability{
					// Ten years of daily bars go before Yahoo's, with Yahoo's days before them when a chart wants
					// more (nasdaq_older.go); its intraday bars cover today only, without
					// volume, so they go after.
					{Class: USStock, Kind: Bars, Fresh: unknown, Tf: "daily", Rank: 30},
					{Class: USStock, Kind: Bars, Fresh: unknown, Tf: "intraday", Rank: 50},
					{Class: USStock, Kind: Quotes, Fresh: unknown},
					{Class: USStock, Kind: Screener, Fresh: unknown},
					{Class: USStock, Kind: Catalogue},
					// The panels' (internal/marketinfo): headlines after Finnhub's and Alpaca's, statements after
					// every keyed source's, the earnings and dividend calendars, and dividend history after
					// Yahoo's chart events.
					{Class: USStock, Kind: News, Fresh: unknown},
					{Class: USStock, Kind: Fundamentals, Fresh: unknown, Rank: 45},
					{Class: USStock, Kind: Calendar, Fresh: unknown},
					{Class: USStock, Kind: Actions, Rank: 20},
				},
				Limits:      []Limit{{Per: time.Minute, N: 120}}, // (P): undocumented
				Interactive: true,
				Rank:        30,
				Headers:     NQ,
				Hosts:       []string{"api.nasdaq.com"},
			}
		},
		bars: func(a barsAsk) []link {
			if a.class != USStock {
				return nil
			}
			t := a.s.Ticker
			return []link{{name: "Nasdaq", noEnd: true, fn: func() ([]series.Candle, error) {
				return nasdaqCandlesOlder(a.ctx, t, a.tf, a.limit, func(daily []series.Candle, n int) ([]series.Candle, bool) {
					return nasdaqOlder(a, daily, n)
				})
			}}}
		},
	})
}
