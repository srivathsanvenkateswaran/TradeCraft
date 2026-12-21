package providers

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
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

// dayCloseTimeout bounds a fetch that Start begins, and dayCloseAtOnce is how many run at once.
const (
	dayCloseTimeout = 15 * time.Second
	dayCloseAtOnce  = 8
)

// DayCloses keeps each symbol's close of the day before, by UTC day, as Load's daily bars have it. Its methods
// may be called from any goroutine. Bars of a stand-in (another instrument, Freshness.Kind StandIn) are no
// close of the symbol's: they count as failed, so the change is unknown rather than another market's.
type DayCloses struct {
	// Load asks for the last daily bars: BinanceDailyBars, or the hub's Options.Candles in its tests.
	Load func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)

	mu       sync.Mutex
	m        map[string]dayClose
	inflight map[string]bool // what Start has under way
	sem      chan struct{}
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

// Last is what is kept of symbol's close for now's UTC day, also when it is due to be asked for again: a close
// that is provisional, or NaN for bars that failed. ok is false when nothing of today is kept. A caller that
// mustn't hold a price for the bars (the hub's ticker stream) shows this meanwhile.
func (d *DayCloses) Last(symbol string, now time.Time) (prev float64, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c, ok := d.m[symbol]
	if !ok || c.day != utcDay(now) {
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
		if ch, err := d.Load(ctx, symbol, "1D", 3); err == nil && ch.Freshness.Kind != series.StandIn {
			prev, provisional = closeBefore(ch.Candles, utcDay(now))
		}
	}
	if ctx.Err() != nil { // given up, not failed: the next caller asks again
		return math.NaN()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.m == nil {
		d.m = map[string]dayClose{}
	}
	d.m[symbol] = dayClose{day: utcDay(now), prev: prev, provisional: provisional, at: now}
	return prev
}

// Start has the close of symbol fetched in the background when it isn't known and isn't under way, at most
// dayCloseAtOnce at a time: a caller that mustn't wait for the bars, such as the quotes' first request of the
// day for a long list, shows the price at once and the change at its next request.
func (d *DayCloses) Start(symbol string, now time.Time) {
	if _, ok := d.Cached(symbol, now); ok {
		return
	}
	d.mu.Lock()
	if d.inflight[symbol] {
		d.mu.Unlock()
		return
	}
	if d.inflight == nil {
		d.inflight = map[string]bool{}
	}
	if d.sem == nil {
		d.sem = make(chan struct{}, dayCloseAtOnce)
	}
	d.inflight[symbol] = true
	sem := d.sem
	d.mu.Unlock()
	go func() {
		sem <- struct{}{}
		defer func() { <-sem }()
		ctx, cancel := context.WithTimeout(WithPriority(context.Background(), PriorityWatchlist), dayCloseTimeout)
		d.Fetch(ctx, symbol, now)
		cancel()
		d.mu.Lock()
		delete(d.inflight, symbol)
		d.mu.Unlock()
	}()
}

// Busy is how many fetches Start has under way.
func (d *DayCloses) Busy() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.inflight)
}

// BinanceDailyBars is the last limit daily bars of a BINANCE: spot pair from Binance itself: its main host,
// then its market-data mirror, never Binance.US, another exchange with its own prices, nor another source of
// the chain. The day's change of a Binance quote is from them (SharedDayCloses). It asks the two hosts itself,
// main first, and neither reads nor moves the host the other Binance requests start at (binanceHostIdx): a
// moment when only Binance.US answered them doesn't keep the closes from Binance afterwards.
func BinanceDailyBars(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	pair, ok := strings.CutPrefix(symbol, "BINANCE:")
	if !ok || tf != "1D" || pair == "" || strings.HasSuffix(pair, ".P") {
		return series.Chart{}, fmt.Errorf("%s has no Binance spot daily bars", symbol)
	}
	path := "/api/v3/klines?symbol=" + url.QueryEscape(pair) + "&interval=1d&limit=" + strconv.Itoa(max(1, limit))
	raw, err := binanceOwnGet(ctx, path)
	if err != nil {
		return series.Chart{}, fmt.Errorf("Binance's daily bars of %s: %w", symbol, err)
	}
	bars, err := scanCandles(raw, path, 1000, 5, nil)
	if err != nil {
		return series.Chart{}, err
	}
	return series.Chart{Symbol: symbol, Tf: tf, Provider: "Binance", Candles: bars}, nil
}

// binanceOwnGet asks Binance's own hosts for p, the main one first and then its mirror, and stops at a 400 (a
// bad symbol, which the mirror wouldn't know either).
func binanceOwnGet(ctx context.Context, p string) ([]byte, error) {
	var lastErr error
	for i, host := range binanceHosts {
		if binanceUS(i) {
			break
		}
		b, err := getRaw(ctx, host+p, nil)
		if err == nil {
			return b, nil
		}
		lastErr = err
		if errStatus(err) == 400 || ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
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

// dayCloses is the process's: the quotes' (binanceQuotes) and the hub's, which the server gives it.
var dayCloses = &DayCloses{Load: BinanceDailyBars}

// SharedDayCloses is the closes binanceQuotes uses, for the hub to share: one fetch of a pair's close a day.
func SharedDayCloses() *DayCloses { return dayCloses }
