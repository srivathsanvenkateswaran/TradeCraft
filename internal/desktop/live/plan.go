// Package live keeps a chart up to date after its load: a Binance kline socket where the browser
// version opens one, polling the data sources everywhere else. The rules are web/js/chart.js's
// startLive, openSocket and poll. The package draws nothing and builds for the browser page as well;
// only dial.go, the socket itself, is left out of a js build.
package live

import (
	"strings"
	"time"

	"tradecraft/internal/series"
)

// Kind says how a chart is kept up to date.
type Kind uint8

const (
	Socket Kind = iota // a Binance kline WebSocket
	Poll               // the last few bars, asked for again and again
)

// Plan is what keeps one chart up to date.
type Plan struct {
	Kind   Kind
	Hosts  []string      // Socket: WebSocket base URLs, tried in order
	Stream string        // Socket: the stream's name, "btcusdt@kline_1h"
	Every  time.Duration // Poll, and the fallback when no socket opens
}

// cryptoExchanges is the program's one list (series.CryptoExchanges, which providers.CryptoExchanges also is).
var cryptoExchanges = series.CryptoExchanges

// binanceIntervals are the timeframes Binance streams, with the interval its stream names use. Not 3D: Binance's
// 3d bars open on other days than TradingView's (series.BucketStart), so a chart of several days streams the
// days (kline_1d) and folds them into its bars (Folder).
var binanceIntervals = map[string]string{
	"1s": "1s", "1m": "1m", "3m": "3m", "5m": "5m", "15m": "15m", "30m": "30m",
	"1h": "1h", "2h": "2h", "4h": "4h", "6h": "6h", "8h": "8h", "12h": "12h",
	"1D": "1d", "1W": "1w", "1M": "1M",
}

const (
	spotHost1 = "wss://stream.binance.com:9443/ws/"
	spotHost2 = "wss://data-stream.binance.vision/ws/"
	// Binance's futures klines come on the market route. The address without it still opens and takes a
	// SUBSCRIBE, and sends nothing (checked on 2026-12-15).
	futuresHost = "wss://fstream.binance.com/market/ws/"
)

// PlanFor says how to keep symbol on tf up to date, given the provider that served its load. A socket
// is opened only when Binance itself served a BINANCE symbol, on a timeframe Binance streams (futures
// don't stream 1s); everything else polls, every 3 s for a crypto exchange's symbol and every 10 s for
// the rest.
func PlanFor(symbol, provider, tf string) Plan {
	ex, _, _ := strings.Cut(symbol, ":")
	every := 10 * time.Second
	for _, c := range cryptoExchanges {
		if ex == c {
			every = 3 * time.Second
		}
	}
	interval, streamed := binanceIntervals[tf]
	if FoldsDays(tf) {
		interval, streamed = "1d", true
	}
	if ex != "BINANCE" || !streamed {
		return Plan{Kind: Poll, Every: every}
	}
	t := strings.ToLower(ticker(symbol))
	switch {
	case provider == "Binance":
		return Plan{Socket, []string{spotHost1, spotHost2}, t + "@kline_" + interval, every}
	case provider == "Binance futures" && interval != "1s":
		t = strings.TrimSuffix(t, ".p")
		return Plan{Socket, []string{futuresHost}, t + "@kline_" + interval, every}
	}
	return Plan{Kind: Poll, Every: every}
}

// ticker is the symbol's part after its last colon, as api.js's ticker has it for a symbol that isn't a
// spread. PlanFor asks only for a BINANCE symbol's.
func ticker(symbol string) string {
	return symbol[strings.LastIndex(symbol, ":")+1:]
}
