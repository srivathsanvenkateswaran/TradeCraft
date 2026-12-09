package providers

import (
	"context"
	"errors"
	"slices"
	"time"

	"tradecraft/internal/imports"
	"tradecraft/internal/series"
)

// History before the loaded bars, for replay and compare: the sources that take an end time are asked for
// the bars before it. docs/data-sources.md, "History before the loaded bars", has how far back each goes.

// ErrNoHistory is CandlesBefore's answer for a symbol whose sources can't give bars before a time.
var ErrNoHistory = errors.New("this data source can't give older bars")

// CandlesBefore is up to limit bars of rawSymbol on tf that opened before end (UTC seconds), the latest
// last, from the symbol's own sources in GetCandles' order that take an end time, never from a stand-in for
// another instrument (see historyChain): Binance spot and futures, Bybit,
// Coinbase, Yahoo within the depth it keeps, the user's Alpaca and OANDA keys, and CSV imports, which are
// sliced. Kraken, BloFin, Nasdaq, Deriv and Polygon (Massive) don't: Polygon's free plan allows 5 requests
// a minute, which pages of replay would use up, so it never serves an interactive load. A symbol with none
// of those is ErrNoHistory. end <= 0 or after now is now. A spread asks both sides with the same end. Reached
// is true when the source ran out before limit, so that an empty chart with Reached is an end before the
// symbol's first bar.
//
// Like LoadCandles it stops the upstream requests when ctx ends, and fetches again when a fetch it shared
// with another caller ended by that caller's cancel. The server passes the request's context.
func CandlesBefore(ctx context.Context, rawSymbol, tf string, end int64, limit int) (series.Chart, error) {
	if now := time.Now().Unix(); end <= 0 || end > now {
		end = now
	}
	for try := 0; ; try++ {
		ch, err := getCandles(ctx, rawSymbol, tf, limit, end)
		// A shared fetch that the caller who started it cancelled, as LoadCandles retries it.
		if err != nil && isCancel(err) && ctx.Err() == nil && try < 2 {
			continue
		}
		if err == nil && ch.Candles == nil {
			ch.Candles = []series.Candle{}
		}
		return ch, err
	}
}

// csvBefore is an import's bars of tf before end: all of them are on this computer.
func csvBefore(name, tf string, end int64, limit int) (series.Chart, error) {
	ch, err := imports.CSVCandles(name, tf, 0)
	if err != nil {
		return series.Chart{}, err
	}
	all := ch.Candles[:barsBefore(ch.Candles, end)]
	ch.Candles, ch.Reached = last(all, clampLimit(limit)), len(all) <= clampLimit(limit)
	return ch, nil
}

// barsBefore is how many of bars, ascending, opened before end.
func barsBefore(bars []series.Candle, end int64) int {
	i, _ := slices.BinarySearchFunc(bars, end, func(c series.Candle, t int64) int {
		switch {
		case c.Time < t:
			return -1
		case c.Time > t:
			return 1
		}
		return 0
	})
	return i
}

// fixtureBefore is the offline fixture's bars of tf before end: a slice of what the fixture has.
func fixtureBefore(s Symbol, bars []series.Candle, tf string, end int64, limit int) series.Chart {
	all := finishTf(bars[:barsBefore(bars, end)], "1D", tf, series.MaxBars)
	return series.Chart{Symbol: s.ID, Tf: tf, Provider: "fixture", Candles: last(all, clampLimit(limit)), Notes: []string{},
		Reached: len(all) <= clampLimit(limit)}
}
