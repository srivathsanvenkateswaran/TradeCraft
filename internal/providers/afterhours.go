package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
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
// background, and a symbol whose bars were never asked for has no change until they come, as a Binance pair's
// first quote of the day has none (daybasis.go); bars that are asked for again keep the change they gave.
// The screener's and the heatmap's use the bars that are known, and Nasdaq's previous close otherwise, since a
// row there can't go without a change.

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
// change, or a closed market whose net change is from the close before. bars says whether the daily bars may be
// asked for (GetQuotes); a symbol whose bars were never asked for then has no change until they come.
func extendedQuote(symbol string, q Quote, net, pcp float64, netOK bool, session string, bars bool) (Quote, bool) {
	price := q.Price
	// Nasdaq's prices have at most 4 decimals: the difference of two of them has a float's error otherwise
	// (393.33000000000004).
	regular := math.Round((price-net)*1e4) / 1e4
	if !netOK || !(price > 0) || !(regular > 0) {
		return q, false
	}
	now := quoteNow()
	if session == "?" {
		// A closed market: the figures are the post-market trade's when the net change is from the session's
		// close, and the session's own when it is from the close before. The session's close in the daily bars
		// says which, where they are kept; Nasdaq's previous close otherwise.
		if last, ok := sessCloses.SessionClose(symbol, now); ok {
			if math.Abs(regular-last) > cents {
				return q, false
			}
		} else if !(pcp > 0) || math.Abs(regular-pcp) <= cents {
			return q, false
		}
		session = "post"
	}
	q.Price, q.ExtPrice, q.Session = regular, price, session
	q.ExtChangePct = net / regular * 100
	prev, state := sessCloses.Lookup(symbol, regular, now)
	if bars && state != closesFresh {
		sessCloses.Start(symbol, regular, now)
	}
	switch {
	case state == closesFresh && !math.IsNaN(prev):
		q.PrevClose = prev
	case bars && state == closesNever:
		// Never asked for: no change until the bars come, rather than one that may be off by a dividend.
		q.PrevClose, q.ChangePct = 0, math.NaN()
		return q, true
	case state == closesStale && !math.IsNaN(prev):
		// Asked for again (another session, or bars that failed): the change the kept bars give meanwhile.
		q.PrevClose = prev
	case pcp > 0:
		q.PrevClose = pcp
	default:
		q.PrevClose, q.ChangePct = 0, math.NaN()
		return q, true
	}
	q.ChangePct = (regular - q.PrevClose) / q.PrevClose * 100
	return q, true
}

// Last is the price of the last trade, in any session: the extended-hours one when there is one. It is what the
// details' second line shows.
func (q Quote) Last() float64 {
	if q.ExtPrice > 0 {
		return q.ExtPrice
	}
	return q.Price
}

// SessionTrade is symbol's last trade in the session st that the session tables say the market is in, from
// Nasdaq's quote: the price a paper market order on a US stock fills at when the engine's 1m bars don't have
// it (the pre- and post-market, and the regular session before its first bar). A quote counts only when
// Nasdaq's own status names that session ("Pre Market" for sessions.PreMarket, "After Hours" for PostMarket,
// "Market Open" for Open): a status that lags the tables ("Closed" at 04:00) or that isn't known says nothing,
// and its last trade may be days old. In the first seconds of the regular session Nasdaq can still say "Pre
// Market": its pre-market trade is then the last trade there is. An error is no such trade.
func SessionTrade(ctx context.Context, symbol string, st sessions.State) (float64, error) {
	var q Quote
	for _, v := range GetQuotes(ctx, []string{symbol}) { // keyed by the resolved id, the only one
		q = v
	}
	var status string
	json.Unmarshal(q.Status, &status)
	said := nqSession(q.Status)
	switch {
	case st == sessions.PreMarket && said == "pre", st == sessions.PostMarket && said == "post", st == sessions.Open && said == "pre":
		if q.ExtPrice > 0 {
			return q.ExtPrice, nil
		}
	case st == sessions.Open && said == "" && strings.Contains(strings.ToLower(status), "open"):
		if q.Price > 0 && !math.IsNaN(q.Price) {
			return q.Price, nil
		}
	}
	return 0, fmt.Errorf("Nasdaq has no trade of %s in this session yet (its status: %q)", symbol, status)
}

// sessionRetry is how long a symbol whose daily bars failed waits before they are asked for again.
const sessionRetry = 30 * time.Second

// SessionCloses keeps each US symbol's last daily bars, the chart's own, with the New York session whose close
// was the newest when they were asked for: a quote's regular price is that session's close, and its change is
// from the bar before. An entry is good for its session; once another session has closed, it is asked for
// again. Its methods may be called from any goroutine.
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
	// session is the stamp (UTC midnight, as a daily bar's) of the New York session whose close was the newest
	// at, 0 when the tables don't know it.
	session int64
}

// The states of a symbol's closes, as Lookup finds them.
const (
	closesNever = iota // never asked for
	closesStale        // of another session, or failed and due to be asked for again
	closesFresh
)

// lastSession is the stamp of the newest New York session of symbol's exchange that has closed by now, 0 when its
// tables don't say.
func lastSession(symbol string, now time.Time) int64 {
	ex := sessions.For(symbol)
	ny := newYork
	if !ex.HasHours() {
		return 0
	}
	l := now.In(ny)
	day := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	for range 14 {
		if at, ok := ex.LastClose(day, day.AddDate(0, 0, 1)); ok && !at.After(now) {
			return day.Unix()
		}
		day = day.AddDate(0, 0, -1)
	}
	return 0
}

// todayStamp is the stamp of now's date in New York.
func todayStamp(now time.Time) int64 {
	l := now.In(newYork)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC).Unix()
}

// Lookup is the close the change of regular, symbol's regular close at now, is from, by its daily bars, and the
// state they are in. prev is NaN when the bars failed or there are none.
func (c *SessionCloses) Lookup(symbol string, regular float64, now time.Time) (prev float64, state int) {
	c.mu.Lock()
	e, ok := c.m[symbol]
	c.mu.Unlock()
	if !ok {
		return math.NaN(), closesNever
	}
	session := lastSession(symbol, now)
	prev = closeBeforeSession(e.bars, regular, session, todayStamp(now))
	switch {
	case e.session != session:
		return prev, closesStale
	case e.bars == nil && now.Sub(e.at) >= sessionRetry:
		return prev, closesStale
	}
	return prev, closesFresh
}

// SessionClose is the close of the session that symbol's kept bars were asked for at, when they are of the
// session that is the newest at now and hold its bar.
func (c *SessionCloses) SessionClose(symbol string, now time.Time) (float64, bool) {
	c.mu.Lock()
	e, ok := c.m[symbol]
	c.mu.Unlock()
	if !ok || e.session == 0 || e.session != lastSession(symbol, now) {
		return 0, false
	}
	for _, b := range e.bars {
		if b.Time == e.session && b.Close > 0 {
			return b.Close, true
		}
	}
	return 0, false
}

// closeBeforeSession is the close the regular close's change is from: the bar before the one of session (the
// session whose close regular is, 0 for unknown, which takes the newest bar that has that close) when that bar
// has it. Otherwise the regular close isn't any bar's: a stock that goes ex-dividend today, whose close
// Nasdaq takes the dividend off (QQQ's 676.7188 for 677.90 on 21 Dec 2026), or a session whose bar hasn't come
// yet. Its change is then from the last bar before today in New York, as tradingview.com's is (QQQ −0.17%). NaN
// without bars.
func closeBeforeSession(bars []series.Candle, regular float64, session, today int64) float64 {
	for i := len(bars) - 1; i > 0; i-- {
		if session != 0 && bars[i].Time != session {
			continue
		}
		if math.Abs(bars[i].Close-regular) <= cents && bars[i-1].Close > 0 {
			return bars[i-1].Close
		}
		break
	}
	for i := len(bars) - 1; i >= 0; i-- {
		if bars[i].Time < today && bars[i].Close > 0 {
			return bars[i].Close
		}
	}
	return math.NaN()
}

// Start has symbol's daily bars asked for in the background, unless Lookup has them fresh or they are under
// way.
func (c *SessionCloses) Start(symbol string, regular float64, now time.Time) {
	if _, st := c.Lookup(symbol, regular, now); st == closesFresh {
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
		ch, err := load(ctx, symbol, "1D", 5)
		cancel()
		var bars []series.Candle
		if err == nil && ch.Freshness.Kind != series.StandIn {
			bars = ch.Candles
		}
		c.mu.Lock()
		c.m = nonNil(c.m)
		c.m[symbol] = sessionClose{bars: bars, at: now, session: lastSession(symbol, now)}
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
