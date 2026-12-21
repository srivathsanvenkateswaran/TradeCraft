package providers

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/series"
)

// A US stock's quote outside regular hours. Nasdaq's watchlist then sends the last pre- or post-market trade as
// lastSalePrice, its change from the regular close as netChange, and the close before that as
// previousClosePrice (measured 21 Dec 2026, 07:04 New York: AAPL $337.7979, +0.0379, 328.73, "Pre Market").
// tradingview.com's watchlist, screener, heatmap, symbol details and page title show the regular session's
// close and its change at that moment (AAPL 337.76 +9.03 +2.75%); the details panel has the pre-market trade on
// a line of its own ("337.67 −0.09 −0.03% Pre-market"), and the watchlist marks the row with an orange
// "Pre-market" dot (blue after hours). So a quote's Price and ChangePct are the regular session's, and the
// trade outside it is ExtPrice, with ExtChangePct from the regular close, of Session "pre" or "post".
//
// The change of the regular close is from the chart's own daily bars where they are known, as the 1D legend's
// is: on an ex-dividend day Nasdaq's previous close is less the dividend (SPY's 716.8035 for 719.14 on 18 Dec
// 2026, +1.48% for tradingview.com's +1.15%). The watchlist's quotes (GetQuotes) ask for the bars in the
// background and have no change until they come, as a Binance pair's first quote of the day has none
// (daybasis.go); the screener's and the heatmap's use the bars that are known, and Nasdaq's previous close
// otherwise, since a row there can't go without a change.

// nqSession is what a Nasdaq quote's marketStatus says of its lastSalePrice: "" for the regular session's,
// "pre" or "post" for a trade outside it, and "?" for a closed market, whose figures may be either.
func nqSession(status json.RawMessage) string {
	var s string
	if json.Unmarshal(status, &s) != nil {
		return ""
	}
	s = strings.ToLower(s)
	switch {
	case s == "" || strings.Contains(s, "open"):
		return ""
	case strings.Contains(s, "pre"):
		return "pre"
	case strings.Contains(s, "after") || strings.Contains(s, "post"):
		return "post"
	}
	return "?"
}

// cents is how far apart two prices of a quote may be and still be the same: Nasdaq's are in cents, or in
// hundredths of a cent below a dollar, and a sum of two of them has a float's error.
const cents = 0.0051 + 1e-9

// extendedQuote makes q, Nasdaq's quote of a trade outside the regular session (price, its change net from the
// regular close, and pcp, the close before that, 0 when not sent), the regular session's quote with the trade
// apart. session is nqSession's. ok is false when the figures are the regular session's after all: no net
// change, or a closed market whose net change is from Nasdaq's own previous close. bars says whether the change
// may wait for the daily bars (GetQuotes), which are then asked for.
func extendedQuote(symbol string, q Quote, net, pcp float64, netOK bool, session string, bars bool) (Quote, bool) {
	price := q.Price
	// Nasdaq's prices have at most 4 decimals: the difference of two of them has a float's error otherwise
	// (393.33000000000004).
	regular := math.Round((price-net)*1e4) / 1e4
	if !netOK || !(price > 0) || !(regular > 0) {
		return q, false
	}
	if session == "?" {
		if !(pcp > 0) || math.Abs(regular-pcp) <= cents {
			return q, false
		}
		session = "post"
	}
	q.Price, q.ExtPrice, q.Session = regular, price, session
	q.ExtChangePct = net / regular * 100
	now := quoteNow()
	prev, known := sessCloses.Lookup(symbol, regular, now)
	switch {
	case known && !math.IsNaN(prev):
		q.PrevClose = prev
	case bars && !known:
		sessCloses.Start(symbol, regular, now)
		q.PrevClose, q.ChangePct = 0, math.NaN()
		return q, true
	case pcp > 0:
		q.PrevClose = pcp
	default:
		q.PrevClose, q.ChangePct = 0, math.NaN()
		return q, true
	}
	q.ChangePct = (regular - q.PrevClose) / q.PrevClose * 100
	return q, true
}

// Last is the price of the last trade, in any session: the extended-hours one when there is one. A paper
// order fills at it, as tradingview.com's paper account trades pre-market at the market's bid and ask.
func (q Quote) Last() float64 {
	if q.ExtPrice > 0 {
		return q.ExtPrice
	}
	return q.Price
}

// sessionRetry is how long a symbol whose daily bars failed, or didn't hold its regular close, waits before
// they are asked for again.
const sessionRetry = 30 * time.Second

// SessionCloses keeps each US symbol's last two regular closes, from its daily bars: the close of the session
// that a quote's regular price is of, and the one before, which its change is from. An entry is good for as
// long as its close is the quote's (a new session's close makes it ask again). Its methods may be called from
// any goroutine.
type SessionCloses struct {
	// Load asks for the last daily bars: sessionBars, or a test's.
	Load func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)

	mu       sync.Mutex
	m        map[string]sessionClose
	inflight map[string]bool
	sem      chan struct{}
}

type sessionClose struct {
	bars []series.Candle // nil: they failed
	at   time.Time
}

// Lookup is the close before the session whose close is regular, from symbol's daily bars: known is whether
// they were asked for lately, and prev NaN when they failed or have no such session.
func (c *SessionCloses) Lookup(symbol string, regular float64, now time.Time) (prev float64, known bool) {
	c.mu.Lock()
	e, ok := c.m[symbol]
	c.mu.Unlock()
	if !ok {
		return 0, false
	}
	prev = closeBeforeSession(e.bars, regular)
	if math.IsNaN(prev) && now.Sub(e.at) >= sessionRetry {
		return 0, false
	}
	return prev, true
}

// closeBeforeSession is the close of the bar before the last one whose close is regular, NaN for none.
func closeBeforeSession(bars []series.Candle, regular float64) float64 {
	for i := len(bars) - 1; i > 0; i-- {
		if math.Abs(bars[i].Close-regular) <= cents {
			if p := bars[i-1].Close; p > 0 {
				return p
			}
			break
		}
	}
	return math.NaN()
}

// Start has symbol's daily bars asked for in the background, unless Lookup knows them or they are under way.
func (c *SessionCloses) Start(symbol string, regular float64, now time.Time) {
	if _, ok := c.Lookup(symbol, regular, now); ok {
		return
	}
	c.mu.Lock()
	if c.inflight[symbol] || c.Load == nil {
		c.mu.Unlock()
		return
	}
	if c.inflight == nil {
		c.inflight, c.m = map[string]bool{}, nonNil(c.m)
	}
	if c.sem == nil {
		c.sem = make(chan struct{}, dayCloseAtOnce)
	}
	c.inflight[symbol] = true
	sem, load := c.sem, c.Load
	c.mu.Unlock()
	go func() {
		sem <- struct{}{}
		defer func() { <-sem }()
		ctx, cancel := context.WithTimeout(WithPriority(context.Background(), PriorityWatchlist), dayCloseTimeout)
		ch, err := load(ctx, symbol, "1D", 3)
		cancel()
		var bars []series.Candle
		if err == nil && ch.Freshness.Kind != series.StandIn {
			bars = ch.Candles
		}
		c.mu.Lock()
		c.m = nonNil(c.m)
		c.m[symbol] = sessionClose{bars: bars, at: now}
		delete(c.inflight, symbol)
		c.mu.Unlock()
	}()
}

func nonNil(m map[string]sessionClose) map[string]sessionClose {
	if m == nil {
		return map[string]sessionClose{}
	}
	return m
}

// Busy is how many fetches Start has under way.
func (c *SessionCloses) Busy() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.inflight)
}

// sessionBars is a US symbol's daily bars of the regular session, the chart's own.
func sessionBars(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	return GetCandles(ctx, symbol, tf, limit)
}

// sessCloses is the process's. Its Load is set in init: GetCandles reaches back to the quotes.
var sessCloses = &SessionCloses{}

func init() { sessCloses.Load = sessionBars }
