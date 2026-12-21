package providers

import (
	"context"
	"math"
	"sync"
	"time"

	"tradecraft/internal/series"
)

// A day's change is measured from the close of the daily bar before today's, as tradingview.com's is: its
// scanner's "change" for BINANCE:BTCUSDT is close − close[1] in the exchange's Etc/UTC days, and the rolling
// 24 hours are a field of their own ("24h_close_change"), measured 21 Dec 2026. Binance's 24-hour ticker
// (REST and stream) has the rolling figure only, so the quotes of a Binance pair take the price from it and
// the change from the pair's daily bars, the chart's own: the watchlist, the details and a 1D chart's legend
// say the same change.

// dayCloseRetry is how long a symbol whose daily bars failed waits before they are asked for again. Its change
// is unknown meanwhile, not the rolling one.
const dayCloseRetry = 30 * time.Second

// DayCloses keeps each symbol's close of the day before, by UTC day, as Load's daily bars have it. Its methods
// may be called from any goroutine.
type DayCloses struct {
	// Load asks for the last daily bars: GetCandles, or the hub's Options.Candles.
	Load func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)

	mu sync.Mutex
	m  map[string]dayClose
}

type dayClose struct {
	day  int64   // the UTC day it is of, in days since 1970
	prev float64 // NaN: the bars failed
	// provisional is that the bars had none of today yet, so prev is yesterday's bar's close as it was when
	// they were asked for: just after midnight it may still change. Both it and a failure are asked for again
	// dayCloseRetry after at.
	provisional bool
	at          time.Time
}

// utcDay is the UTC day that holds t, in days since 1970.
func utcDay(t time.Time) int64 { return t.Unix() / 86400 }

// Cached is the close before today's bar of symbol at now, when it is known: known without a close (NaN) is
// that the bars failed a moment ago, and aren't asked for again yet.
func (d *DayCloses) Cached(symbol string, now time.Time) (prev float64, known bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c, ok := d.m[symbol]
	switch {
	case !ok || c.day != utcDay(now):
		return 0, false
	case (math.IsNaN(c.prev) || c.provisional) && now.Sub(c.at) >= dayCloseRetry:
		return 0, false
	}
	return c.prev, true
}

// Fetch is Cached, asking for the daily bars when it isn't known. A close it can't have is NaN.
func (d *DayCloses) Fetch(ctx context.Context, symbol string, now time.Time) float64 {
	if p, ok := d.Cached(symbol, now); ok {
		return p
	}
	prev, provisional := math.NaN(), false
	if d.Load != nil {
		if ch, err := d.Load(ctx, symbol, "1D", 3); err == nil {
			prev, provisional = closeBefore(ch.Candles, utcDay(now))
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.m == nil {
		d.m = map[string]dayClose{}
	}
	d.m[symbol] = dayClose{day: utcDay(now), prev: prev, provisional: provisional, at: now}
	return prev
}

// closeBefore is the close of the last of bars before day: the bar before the last when the last is day's,
// and the last itself when the source has no bar of day yet (just after midnight), which is provisional.
func closeBefore(bars []series.Candle, day int64) (prev float64, provisional bool) {
	n := len(bars)
	switch {
	case n == 0:
		return math.NaN(), false
	case bars[n-1].Time/86400 < day:
		return bars[n-1].Close, true
	case n >= 2:
		return bars[n-2].Close, false
	}
	return math.NaN(), false
}

// ChangeFrom is price's change in percent from prev, NaN without a prev.
func ChangeFrom(price, prev float64) float64 {
	if math.IsNaN(prev) || prev == 0 {
		return math.NaN()
	}
	return (price - prev) / prev * 100
}

// dayCloses is the quotes' (binanceQuotes).
var dayCloses = &DayCloses{Load: GetCandles}
