package providers

import (
	"context"
	"sync"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// TradingView counts the bars of a stock's chart that are longer than the source's from the session's open, not
// from midnight: a US stock's 2h chart has bars at 09:30, 11:30, 13:30 and 15:30 New York (measured on
// tradingview.com, AAPL, 21 Dec 2026: 45m, 2h, 3h and 4h all began at 14:30 UTC), and its last bar of the day
// is the short one; NSE's 4h bars of RELIANCE opened at 03:45 UTC, 09:15 Mumbai. A source's own grid is no help: Yahoo's hourly bars open at :30, but ours were summed on
// the epoch's hours, so the 2h bar of 14:00 held half of one of Yahoo's.

// anchoredExchanges are the exchanges whose intraday bars are counted from the open of the regular session.
var anchoredExchanges = map[string]bool{"US": true, "NSE": true}

// anchorKey is the context's key of the series.Anchor of a request (loadCandles).
type anchorKey struct{}

// anchorFor is the anchor of the bars of symbol id on tf, or nil for the epoch's grid.
func anchorFor(id, tf string) series.Anchor {
	ex := sessions.For(id)
	if !anchoredExchanges[ex.ID()] || !series.IsIntraday(tf) {
		return nil
	}
	var mu sync.Mutex
	var from, to, open int64 // the trading day the last answer was for, as UTC seconds [from, to)
	return func(t int64) (int64, bool) {
		mu.Lock()
		defer mu.Unlock()
		if t >= from && t < to {
			return open, true
		}
		d, ok := ex.DayAt(time.Unix(t, 0))
		if !ok || d.Start.IsZero() || t < d.Start.Unix() || t >= d.End.Unix() {
			return 0, false
		}
		from, to, open = d.Start.Unix(), d.End.Unix(), d.Open.Unix()
		return open, true
	}
}

// anchorOf is the anchor of ctx's request.
func anchorOf(ctx context.Context) series.Anchor {
	a, _ := ctx.Value(anchorKey{}).(series.Anchor)
	return a
}
