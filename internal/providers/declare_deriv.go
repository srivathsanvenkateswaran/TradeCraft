package providers

import (
	"time"

	"tradecraft/internal/series"
)

// Deriv's public socket (deriv.go): synthetic indices and Deriv's own forex, metals and OTC indices. Its
// dial stays in deriv.go; this file only declares it.

func init() {
	Register(&source{
		id: "deriv",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Deriv",
				Serves: []Capability{
					{Class: Synthetic, Kind: Bars, Fresh: live},
					{Class: Synthetic, Kind: Catalogue},
					// Forex pairs: after your OANDA token, before Yahoo, whose forex is wrong (derivForex).
					{Class: Forex, Kind: Bars, Fresh: live, Rank: 30},
				},
				Limits:      []Limit{{Per: time.Second, N: 5}}, // (P): not checked
				Interactive: true,
				Rank:        10,
			}
		},
		bars: func(a barsAsk) []link {
			t := a.s.Ticker
			switch a.class {
			case Synthetic:
				return []link{{name: "Deriv", noEnd: true, fn: func() ([]series.Candle, error) {
					return derivCandles(a.ctx, t, a.tf, a.limit, 0, false)
				}}}
			case Forex:
				if a.s.Exchange != "FX" || !derivForex[t] {
					return nil
				}
				return []link{{name: "Deriv", fn: func() ([]series.Candle, error) {
					return derivCandles(a.ctx, "frx"+t, a.tf, a.limit, a.end, true)
				}}}
			}
			return nil
		},
	})
}

// derivForex is the pairs of Deriv's forex market (active_symbols, 21 Dec 2026), as FX: tickers, and four that
// ticks_history answers though active_symbols doesn't list them: CADJPY, CHFJPY, CADCHF and NZDCHF, whose 15m
// and 1h bars were within a pip of tradingview.com's at the median that day (NZDCAD is "Invalid symbol"). Yahoo's forex
// is wrong where Deriv's matches tradingview.com's FX: feed, measured that day:
//
//   - Yahoo's daily bars close where they open, every pair and every year back to 2016 (EURUSD=X: a median of
//     0.0001 between open and close, against tradingview.com's 0.0025), and their highs and lows aren't the
//     day's.
//   - Its prices within the day are a four-decimal quote of the other way round, turned over: EURUSD=X moves
//     in steps of about 0.000114, GBPUSD=X 0.000016, AUDUSD=X 0.000042, NZDUSD=X 0.000029, and its 15-minute
//     bars were 3 to 5 pips from tradingview.com's.
//
// Deriv's 15-minute EURUSD bars were within 3 hundred-thousandths of tradingview.com's, and its hourly ones
// made into New York days (fxsession.go) within a pip at the median over 259 days, but for Monday's open
// and Friday's close: Deriv trades from 00:00 UTC on Monday to 20:55 UTC on Friday, tradingview.com's
// forex from 22:00 on Sunday to 22:00 on Friday.
var derivForex = map[string]bool{
	"AUDCAD": true, "AUDCHF": true, "AUDJPY": true, "AUDNZD": true, "AUDUSD": true,
	"EURAUD": true, "EURCAD": true, "EURCHF": true, "EURGBP": true, "EURJPY": true, "EURNZD": true, "EURUSD": true,
	"GBPAUD": true, "GBPCAD": true, "GBPCHF": true, "GBPJPY": true, "GBPNZD": true, "GBPUSD": true,
	"NZDCHF": true, "NZDJPY": true, "NZDUSD": true,
	"CADCHF": true, "CADJPY": true, "CHFJPY": true,
	"USDCAD": true, "USDCHF": true, "USDJPY": true, "USDMXN": true, "USDPLN": true,
}
