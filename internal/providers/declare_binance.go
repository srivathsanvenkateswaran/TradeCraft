package providers

import (
	"time"

	"tradecraft/internal/series"
)

// Binance spot, through its main host, its market-data mirror and Binance.US (crypto.go).

var live = series.Freshness{Kind: series.Live}

func init() {
	Register(&source{
		id: "binance",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Binance",
				Serves: []Capability{
					{Class: Crypto, Kind: Bars, Fresh: live},
					{Class: Crypto, Kind: Quotes, Fresh: live},
					{Class: Crypto, Kind: Screener, Fresh: live},
					{Class: Crypto, Kind: Catalogue},
					// PAXG, a token backed by gold, stands in for spot gold.
					{Class: Forex, Kind: Bars, Fresh: live, Rank: 60},
				},
				// 6,000 request weight a minute per IP, read from exchangeInfo; X-MBX-USED-WEIGHT-1M corrects
				// the count (limit.go).
				Limits:      []Limit{{Per: time.Minute, N: 5000, Weight: true}},
				Interactive: true,
				Rank:        10,
				Hosts:       []string{"api.binance.com", "data-api.binance.vision", "api.binance.us"},
			}
		},
		bars: binanceBars,
	})
}

func binanceBars(a barsAsk) []link {
	t := a.s.Ticker
	switch {
	case a.class == Crypto && a.s.Exchange == "BINANCE":
		return []link{{name: "Binance", fn: func() ([]series.Candle, error) {
			return binanceCandles(a.ctx, t, a.tf, a.limit, false, a.end)
		}}}
	case a.class == Forex && a.s.Exchange == "FX":
		if m, ok := metals[t]; ok && m.token != "" {
			return []link{{name: "Binance", standIn: true, instrument: m.token + "USDT", fn: func() ([]series.Candle, error) {
				return binanceCandles(a.ctx, m.token+"USDT", a.tf, a.limit, false, a.end)
			}}}
		}
	}
	return nil
}
