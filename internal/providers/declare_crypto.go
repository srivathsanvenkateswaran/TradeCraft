package providers

import (
	"strings"
	"time"

	"tradecraft/internal/series"
)

// The other crypto exchanges (crypto.go): Binance USD-M futures, Bybit, BloFin, Coinbase and Kraken. A limit
// marked (P) isn't published; it is ours, set to keep well clear of a ban.

func init() {
	Register(&source{
		id: "binance-futures",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:        "Binance futures",
				Serves:      []Capability{{Class: CryptoPerp, Kind: Bars, Fresh: live}, {Class: CryptoPerp, Kind: Catalogue}},
				Limits:      []Limit{{Per: time.Minute, N: 2000, Weight: true}}, // 2,400 a minute published
				Interactive: true,
				Rank:        10,
				Hosts:       []string{"fapi.binance.com"},
			}
		},
		bars: func(a barsAsk) []link {
			if a.s.Exchange != "BINANCE" {
				return nil
			}
			pair := strings.TrimSuffix(a.s.Ticker, ".P")
			return []link{{name: "Binance futures", store: &storeLink{source: "binance-futures", symbol: pair, natives: binanceNative[1:], want: wantPlus}, fn: func() ([]series.Candle, error) {
				return binanceCandles(a.ctx, pair, a.tf, a.limit, true, a.end)
			}}}
		},
	})
	Register(&source{
		id: "bybit",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:        "Bybit",
				Serves:      []Capability{{Class: CryptoPerp, Kind: Bars, Fresh: live}},
				Limits:      []Limit{{Per: 5 * time.Second, N: 500}}, // 600 per 5 s per IP
				Interactive: true,
				Rank:        20,
				Hosts:       []string{"api.bybit.com"},
			}
		},
		bars: func(a barsAsk) []link {
			pair := strings.TrimSuffix(a.s.Ticker, ".P")
			fn := func() ([]series.Candle, error) { return bybitCandles(a.ctx, pair, a.tf, a.limit, a.end) }
			kept := &storeLink{source: "bybit", symbol: pair, natives: bybitOrder, want: wantPlus}
			switch a.s.Exchange {
			case "BINANCE":
				// Another exchange's perpetual: its own prices and history.
				return []link{{name: "Bybit", fn: fn, standIn: true, instrument: pair + " perpetual", store: kept}}
			case "BYBIT":
				return []link{{name: "Bybit", fn: fn, store: kept}}
			}
			return nil
		},
	})
	Register(&source{
		id: "blofin",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:        "BloFin",
				Serves:      []Capability{{Class: CryptoPerp, Kind: Bars, Fresh: live}},
				Limits:      []Limit{{Per: time.Second, N: 10}}, // (P)
				Interactive: true,
				Rank:        30,
				Hosts:       []string{"openapi.blofin.com"},
			}
		},
		bars: func(a barsAsk) []link {
			if a.s.Exchange != "BLOFIN" {
				return nil
			}
			pair := strings.TrimSuffix(a.s.Ticker, ".P")
			return []link{{name: "BloFin", noEnd: true, fn: func() ([]series.Candle, error) {
				return blofinCandles(a.ctx, pair, a.tf, a.limit)
			}}}
		},
	})
	Register(&source{
		id: "coinbase",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Coinbase",
				Serves: []Capability{
					{Class: Crypto, Kind: Bars, Fresh: live},
					{Class: Crypto, Kind: Catalogue},
					{Class: Forex, Kind: Bars, Fresh: live, Rank: 61}, // PAXG-USD for gold
				},
				Limits:      []Limit{{Per: time.Second, N: 8}}, // 10 a second per IP, bursts to 15
				Interactive: true,
				Rank:        20,
				Hosts:       []string{"api.exchange.coinbase.com"},
			}
		},
		bars: coinbaseBars,
	})
	Register(&source{
		id: "kraken",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Kraken",
				Serves: []Capability{
					{Class: Crypto, Kind: Bars, Fresh: live},
					{Class: Crypto, Kind: Screener, Fresh: live},
					{Class: Forex, Kind: Bars, Fresh: live, Rank: 62},
				},
				Limits:      []Limit{{Per: 10 * time.Second, N: 10}}, // (P): one documented counter, no public number
				Interactive: true,
				Rank:        30,
				Hosts:       []string{"api.kraken.com"},
			}
		},
		bars: krakenBars,
	})
}

// usdQuoted: a pair Coinbase's and Kraken's -USD markets stand in for.
func usdQuoted(quote string) bool {
	return quote == "USDT" || quote == "USDC" || quote == "FDUSD" || quote == "USD"
}

func coinbaseBars(a barsAsk) []link {
	t := a.s.Ticker
	switch {
	case a.class == Crypto && a.s.Exchange == "COINBASE":
		return []link{{name: "Coinbase", store: coinbaseStore(t), fn: func() ([]series.Candle, error) {
			return coinbaseCandles(a.ctx, t, a.tf, a.limit, a.end)
		}}}
	case a.class == Crypto && a.s.Exchange == "BINANCE":
		base, quote := cryptoParts(t)
		if !usdQuoted(quote) {
			return nil
		}
		return []link{{name: "Coinbase", standIn: true, instrument: base + "-USD", store: coinbaseStore(base + "-USD"), fn: func() ([]series.Candle, error) {
			return coinbaseCandles(a.ctx, base+"-USD", a.tf, a.limit, a.end)
		}}}
	case a.class == Forex && a.s.Exchange == "FX":
		if m, ok := metals[t]; ok && m.token != "" {
			return []link{{name: "Coinbase", standIn: true, instrument: m.token + "-USD", store: coinbaseStore(m.token + "-USD"), fn: func() ([]series.Candle, error) {
				return coinbaseCandles(a.ctx, m.token+"-USD", a.tf, a.limit, a.end)
			}}}
		}
	}
	return nil
}

func krakenBars(a barsAsk) []link {
	t := a.s.Ticker
	switch {
	case a.class == Crypto && a.s.Exchange == "KRAKEN":
		return []link{{name: "Kraken", noEnd: true, fn: func() ([]series.Candle, error) {
			return krakenCandles(a.ctx, t, a.tf, a.limit)
		}}}
	case a.class == Crypto && a.s.Exchange == "BINANCE":
		base, quote := cryptoParts(t)
		if !usdQuoted(quote) {
			return nil
		}
		pair := krakenAsset(base) + "USD"
		return []link{{name: "Kraken", standIn: true, noEnd: true, instrument: pair, fn: func() ([]series.Candle, error) {
			return krakenCandles(a.ctx, pair, a.tf, a.limit)
		}}}
	case a.class == Forex && a.s.Exchange == "FX":
		if _, metal := metals[t]; metal {
			return nil
		}
		return []link{{name: "Kraken", standIn: true, noEnd: true, instrument: t + " market", fn: func() ([]series.Candle, error) {
			return krakenCandles(a.ctx, t, a.tf, a.limit)
		}}}
	}
	return nil
}
