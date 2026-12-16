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
				Hosts:       []string{"api.binance.com", "data-api.binance.vision"},
				RestByHost:  true,
			}
		},
		bars: binanceBars,
	})
	// Binance.US, the last of the Binance link's hosts (binanceGet), is a separate exchange with its own
	// prices and its own limit, so it has its own bucket; it is no chain of its own.
	Register(&source{
		id: "binance-us",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:        "Binance.US",
				Serves:      []Capability{{Class: Crypto, Kind: Bars, Fresh: live}},
				Limits:      []Limit{{Per: time.Minute, N: 1200, Weight: true}},
				Interactive: true,
				Rank:        10,
				Hosts:       []string{"api.binance.us"},
				Within:      "binance",
			}
		},
	})
}

func init() {
	// Binance Vision's monthly files (store.go), which fill the store for replay and backtests on the host's
	// own computer. It publishes no limit; this is ours, gentle for a public file host.
	Register(&source{
		id: "binance-vision",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Binance Vision",
				// Deep history for the store, under Binance's link, never a chain of its own.
				Serves: []Capability{{Class: Crypto, Kind: Bars, Fresh: series.Freshness{Kind: series.EndOfDay}}},
				Limits: []Limit{{Per: time.Minute, N: 10}}, // (P)
				Rank:   90,
				Hosts:  []string{"data.binance.vision"},
				Within: "binance",
			}
		},
	})
}

func binanceBars(a barsAsk) []link {
	t := a.s.Ticker
	switch {
	case a.class == Crypto && a.s.Exchange == "BINANCE":
		return []link{{name: "Binance", store: binanceStore(t), fn: func() ([]series.Candle, error) {
			return binanceCandles(a.ctx, t, a.tf, a.limit, false, a.end)
		}}}
	case a.class == Forex && a.s.Exchange == "FX":
		if m, ok := metals[t]; ok && m.token != "" {
			return []link{{name: "Binance", standIn: true, instrument: m.token + "USDT", store: binanceStore(m.token + "USDT"), fn: func() ([]series.Candle, error) {
				return binanceCandles(a.ctx, m.token+"USDT", a.tf, a.limit, false, a.end)
			}}}
		}
	}
	return nil
}

// binanceStore is how Binance's bars of a pair are kept: under binance, and under binance-us for those that
// Binance.US answered.
func binanceStore(pair string) *storeLink {
	return &storeLink{source: "binance", pick: binanceStoreSource, also: []string{"binance-us"}, symbol: pair,
		natives: binanceNative, want: wantPlus, deep: true}
}
