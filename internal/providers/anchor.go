package providers

import (
	"context"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// TradingView counts the bars of a stock's chart that are longer than the source's from the session's open, not
// from midnight: a US stock's 2h chart has bars at 09:30, 11:30, 13:30 and 15:30 New York (measured on
// tradingview.com, AAPL, 21 Dec 2026: 45m, 2h, 3h and 4h all began at 14:30 UTC), and its last bar of the day
// is the short one; NSE's 4h bars of RELIANCE opened at 03:45 UTC, 09:15 Mumbai. With extended hours on they
// count from the pre-market's start: AAPL's 2h bars at 09:00, 11:00, ... 23:00 UTC (04:00 New York), its 4h
// bars at 09:00, 13:00, 17:00 and 21:00. A source's own grid is no help: Yahoo's hourly bars open at :30, but
// ours were summed on the epoch's hours, so the 2h bar of 14:00 held half of one of Yahoo's.
//
// A stock's bars of several days are counted in sessions from the year's first (series.Grid.Trades): AAPL's 3D
// bars of 2026 open 2 Jan (2, 5 and 6 Jan), 7 Jan, 12 Jan, ..., 11 Dec (11, 14 and 15 Dec), 16 Dec.

// anchoredExchanges are the exchanges whose bars are counted in their sessions.
var anchoredExchanges = map[string]bool{"US": true, "NSE": true}

// usIndices are Yahoo's US indices, which keep New York's regular hours (TradingView's SPX bars start at 09:30
// too) though sessions.For gives them none.
var usIndices = map[string]bool{"^GSPC": true, "^NDX": true, "^DJI": true, "^RUT": true, "^VIX": true, "^IXIC": true}

// gridExchange is the exchange whose sessions count the bars of symbol id, or the zero Exchange for the plain grid.
func gridExchange(id string) sessions.Exchange {
	if ex, tick, ok := strings.Cut(strings.ToUpper(strings.TrimSpace(id)), ":"); ok && ex == "YAHOO" && usIndices[tick] {
		return sessions.For("US:SPY")
	}
	if ex := sessions.For(id); anchoredExchanges[ex.ID()] {
		return ex
	}
	return sessions.Exchange{}
}

// gridKey is the context's key of the series.Grid of a request (loadCandles).
type gridKey struct{}

// plainGridKey is the context's key of a request whose bars are put on the plain grid whatever the symbol's
// (a spread's legs when their grids differ).
type plainGridKey struct{}

// gridID names the grid of symbol id: its exchange's, or "" for the plain one.
func gridID(id string) string { return gridExchange(id).ID() }

// gridFor is the grid of the bars of symbol id on tf; ext counts intraday bars from the extended session's start.
func gridFor(id, tf string, ext bool) series.Grid {
	ex := gridExchange(id)
	if !ex.HasHours() {
		return series.Grid{}
	}
	t, err := series.ParseTf(tf)
	switch {
	case err != nil:
		return series.Grid{}
	case t.Unit == "D" && t.N > 1:
		return series.Grid{Trades: ex.TradesOn}
	case !series.IsIntraday(tf):
		return series.Grid{}
	}
	var mu sync.Mutex
	var from, to, open int64 // the trading day the last answer was for, as UTC seconds [from, to)
	return series.Grid{Open: func(t int64) (int64, bool) {
		mu.Lock()
		defer mu.Unlock()
		if t >= from && t < to {
			return open, true
		}
		// The day that began last: a time after the close (the last second of the session's last bar) counts
		// from the open of the day it ends.
		d, ok := ex.DayAt(time.Unix(t, 0))
		if !ok || d.Start.IsZero() {
			return 0, false
		}
		from, to, open = d.Start.Unix(), d.End.Unix(), d.Open.Unix()
		if ext {
			open = from
		}
		if t < from || t >= to {
			from, to = 0, 0 // outside the day: answered, but not kept
		}
		return open, true
	}}
}

// gridOf is the grid of ctx's request.
func gridOf(ctx context.Context) series.Grid {
	g, _ := ctx.Value(gridKey{}).(series.Grid)
	return g
}

// requestGrid is the grid loadCandles puts s's bars on for ctx's request.
func requestGrid(ctx context.Context, s Symbol, tf string) series.Grid {
	if plain, _ := ctx.Value(plainGridKey{}).(bool); plain {
		return series.Grid{}
	}
	return gridFor(s.ID, tf, extendedFor(ctx, s, tf))
}
