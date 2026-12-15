package providers

import (
	"strings"
	"time"

	"tradecraft/internal/series"
)

// Yahoo's unofficial chart, spark and search endpoints (yahoo.go).
//
// Its delay for stocks and forex hasn't been measured yet (stage 4's TM5), so until it is they say
// UnknownDelay, as the data design asks. CME futures are about 10 minutes behind.

// yahooUnknown is Yahoo's freshness until TM5 measures it.
var yahooUnknown = series.Freshness{Kind: series.UnknownDelay}

// cmeDelayed is Yahoo's CME futures: CME charges for live data, and a Massive futures key makes it live.
var cmeDelayed = series.Freshness{Kind: series.Delayed, DelayMin: 10, Reason: "CME charges for live futures data", Fix: "massive"}

func init() {
	Register(&source{
		id: "yahoo",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Yahoo",
				Serves: []Capability{
					{Class: USStock, Kind: Bars, Fresh: yahooUnknown},
					{Class: USStock, Kind: Catalogue},
					{Class: USIndex, Kind: Bars, Fresh: yahooUnknown},
					{Class: INStock, Kind: Bars, Fresh: yahooUnknown},
					{Class: Forex, Kind: Bars, Fresh: yahooUnknown},
					{Class: CMEFutures, Kind: Bars, Fresh: cmeDelayed},
					{Class: Global, Kind: Bars, Fresh: yahooUnknown},
					// Dividends and splits from its chart events, first of the sources that have them.
					{Class: USStock, Kind: Actions, Rank: 10},
					{Class: INStock, Kind: Actions, Rank: 10},
					{Class: INStock, Kind: Screener, Fresh: yahooUnknown}, // the Nifty 100's spark quotes
				},
				// (P): undocumented. A 429 rests it ten minutes (yahoo.go), as before the limiter.
				Limits:      []Limit{{Per: time.Minute, N: 120}},
				Terms:       Terms{PersonalOnly: true},
				Interactive: true,
				Rank:        40,
				Headers:     yahooHeaders,
				Hosts:       []string{"query1.finance.yahoo.com", "query2.finance.yahoo.com"},
			}
		},
		bars: yahooBars,
	})
}

func yahooBars(a barsAsk) []link {
	t := a.s.Ticker
	ask := func(symbol string, fresh bool) func() ([]series.Candle, error) {
		return func() ([]series.Candle, error) { return yahooCandles(a.ctx, symbol, a.tf, a.limit, fresh, a.end) }
	}
	switch a.class {
	case Forex:
		if a.s.Exchange != "FX" {
			return nil
		}
		if m, ok := metals[t]; ok {
			return []link{{name: "Yahoo", standIn: true, instrument: m.yahoo, fn: ask(m.yahoo, true)}}
		}
		return []link{{name: "Yahoo", fn: ask(t+"=X", false)}}
	case CMEFutures:
		// Yahoo's continuous series isn't TradingView's back-adjusted 1!, so it is a stand-in for history; its
		// freshness is the futures' own (delayed), not a stand-in's.
		return []link{{name: "Yahoo (delayed)", standIn: true, fn: ask(Futures[strings.TrimSuffix(t, "1!")].Yahoo, false)}}
	case INStock:
		return []link{{name: "Yahoo", fn: ask(yahooIndia(a.s), false)}}
	case USStock, Global:
		return []link{{name: "Yahoo", fn: ask(t, false)}}
	}
	return nil
}
