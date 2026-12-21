package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// Deriv: synthetic indices like Volatility 75, Boom, Crash, Jump, Step, from Deriv's public
// market-data socket. No key or account.

const derivWS = "wss://api.derivws.com/trading/v1/options/ws/public"

var derivNative = map[string]int64{
	"1m": 60, "2m": 120, "3m": 180, "5m": 300, "10m": 600, "15m": 900, "30m": 1800,
	"1h": 3600, "2h": 7200, "4h": 14400, "8h": 28800, "1D": 86400,
}
var derivOrder = []string{"1m", "2m", "3m", "5m", "10m", "15m", "30m", "1h", "2h", "4h", "8h", "1D"}

const derivPage = 2000 // Deriv's most candles per request

// derivConn is one socket for a run of requests (a long chart is several 2,000-bar pages):
// ask sends a message and returns the reply to it.
type derivConn interface {
	ask(ctx context.Context, msg any) ([]byte, error)
	close()
}

// newDerivConn opens Deriv's socket lazily, on the first ask. Tests replace it.
var newDerivConn = func() derivConn { return &wsConn{} }

type wsConn struct {
	mu    sync.Mutex
	conn  *websocket.Conn
	err   error
	tried bool
}

func (w *wsConn) open(ctx context.Context) error {
	if w.tried {
		return w.err
	}
	w.tried = true
	dctx, cancel := context.WithTimeout(ctx, httpx.Timeout)
	defer cancel()
	c, _, err := websocket.Dial(dctx, derivWS, derivDial())
	if err != nil {
		w.err = errors.New("Deriv couldn't be reached")
		if p := httpx.ProxyDown(derivWS, err); p != "" {
			w.err = errors.New("Deriv couldn't be reached: the proxy " + p + " didn't answer")
		}
		return w.err
	}
	c.SetReadLimit(64 << 20)
	w.conn = c
	return nil
}

func (w *wsConn) ask(ctx context.Context, msg any) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.open(ctx); err != nil {
		return nil, err
	}
	actx, cancel := context.WithTimeout(ctx, httpx.Timeout)
	defer cancel()
	payload, _ := json.Marshal(msg)
	if err := w.conn.Write(actx, websocket.MessageText, payload); err != nil {
		return nil, derivDropped(actx)
	}
	_, data, err := w.conn.Read(actx)
	if err != nil {
		return nil, derivDropped(actx)
	}
	return data, nil
}

func derivDropped(ctx context.Context) error {
	if ctx.Err() != nil {
		return errors.New("Deriv timed out")
	}
	return errors.New("Deriv dropped the connection")
}

func (w *wsConn) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.conn != nil {
		w.conn.Close(websocket.StatusNormalClosure, "")
		w.conn = nil
	}
}

// derivRateWait is how long a chart's load first waits after Deriv's rate limit before asking again; each wait
// after is twice the one before, a minute in all for the load (derivBudget). Deriv counts long histories ("You
// have reached the rate limit for ticks_history_expensive": a start or end more than 60 days back, 30 a
// minute) a minute at a time: on 21 Dec 2026 a request asked every 3 seconds beside a run of 23 forex years
// was refused for up to 35 seconds at a time, and answered again from the same second of each minute. A
// chart waits rather than showing Yahoo's forex days, which close where they open.
var derivRateWait = 2 * time.Second

// derivBudget is how long one load may still wait out Deriv's rate limit: a minute for a chart's load, none
// for the rest (derivMayWait).
type derivBudget struct {
	left, next time.Duration
}

// derivMayWait is the budget of a load of limit bars at ctx's priority. Only a chart the user is looking at
// waits, and only a load of more bars than a quote's, a poll's or a paper rate's (10, which clampLimit raises
// them to): a watchlist, the live updates, the paper engine and the alerts go on to the next source at once,
// so that one pair's refusal holds none of the others.
func derivMayWait(ctx context.Context, limit int) *derivBudget {
	if PriorityOf(ctx) != PriorityChart || limit <= 10 {
		return &derivBudget{}
	}
	return &derivBudget{left: 30 * derivRateWait, next: derivRateWait}
}

// derivAsk sends one message and checks the reply for Deriv's own error, waiting out Deriv's rate limit
// within b (nil: not at all).
func derivAsk(ctx context.Context, c derivConn, msg any, b *derivBudget) ([]byte, error) {
	for {
		data, err := derivAskOnce(ctx, c, msg)
		if err == nil || b == nil || b.left <= 0 || !strings.Contains(err.Error(), "rate limit") {
			return data, err
		}
		wait := min(b.next, b.left)
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(wait):
		}
		b.left -= wait
		b.next *= 2
	}
}

func derivAskOnce(ctx context.Context, c derivConn, msg any) ([]byte, error) {
	data, err := c.ask(ctx, msg)
	if err != nil {
		return nil, err
	}
	var j struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &j) != nil {
		return nil, errors.New("Deriv sent something unreadable")
	}
	if j.Error != nil {
		return nil, errors.New(j.Error.Message) // the chain names the source
	}
	return data, nil
}

type derivSymbol struct {
	key, symbol, name, market string
}

// derivList is Deriv's active symbols in its own order; keys are upper case because symbols are
// upper-cased on the way in and Deriv's own are mixed (frxEURUSD, stpRNG).
type derivList struct {
	byKey map[string]derivSymbol
	order []derivSymbol
}

func derivSymbols(ctx context.Context) *derivList {
	l, err := cached("deriv:symbols", sixHours, func() (*derivList, error) {
		c := newDerivConn()
		defer c.close()
		data, err := derivAsk(ctx, c, map[string]string{"active_symbols": "brief"}, nil)
		if err != nil {
			return nil, err
		}
		var j struct {
			ActiveSymbols []struct {
				UnderlyingSymbol     string `json:"underlying_symbol"`
				Symbol               string `json:"symbol"`
				UnderlyingSymbolName string `json:"underlying_symbol_name"`
				DisplayName          string `json:"display_name"`
				Market               string `json:"market"`
			} `json:"active_symbols"`
		}
		if err := json.Unmarshal(data, &j); err != nil {
			return nil, err
		}
		out := &derivList{byKey: map[string]derivSymbol{}}
		for _, s := range j.ActiveSymbols {
			symbol := s.UnderlyingSymbol
			if symbol == "" {
				symbol = s.Symbol
			}
			name := s.UnderlyingSymbolName
			if name == "" {
				name = s.DisplayName
			}
			d := derivSymbol{strings.ToUpper(symbol), symbol, name, s.Market}
			if prev, dup := out.byKey[d.key]; dup {
				// A Map keeps the first position and the last value.
				for i := range out.order {
					if out.order[i] == prev {
						out.order[i] = d
						break
					}
				}
			} else {
				out.order = append(out.order, d)
			}
			out.byKey[d.key] = d
		}
		return out, nil
	})
	if err != nil {
		return &derivList{byKey: map[string]derivSymbol{}}
	}
	return l
}

type derivCandle struct {
	Epoch jnum `json:"epoch"`
	Open  jnum `json:"open"`
	High  jnum `json:"high"`
	Low   jnum `json:"low"`
	Close jnum `json:"close"`
}

func parseDeriv(data []byte) ([]series.Candle, error) {
	var j struct {
		Candles []derivCandle `json:"candles"`
	}
	if err := json.Unmarshal(data, &j); err != nil {
		return nil, err
	}
	out := make([]series.Candle, len(j.Candles))
	for i, c := range j.Candles {
		out[i] = series.Candle{Time: int64(c.Epoch), Open: float64(c.Open), High: float64(c.High), Low: float64(c.Low), Close: float64(c.Close)}
	}
	return out, nil
}

// derivHistory is one ticks_history request; field order matches the Node app's message.
type derivHistory struct {
	TicksHistory string `json:"ticks_history"`
	Style        string `json:"style"`
	Granularity  int64  `json:"granularity"`
	Count        int    `json:"count"`
	End          any    `json:"end"`
}

// derivCandles is up to limit bars of ticker on tf; with end (UTC seconds, 0 for none), the bars that opened
// before it. A forex pair (fx) has its 2h, 4h, daily and longer bars made from hourly ones on New York's day,
// as tradingview.com's are (fxsession.go): Deriv's own daily bars are UTC days.
//
// Deriv answers a request with the bars of min(count, 2,000) steps of its granularity of wall-clock time back
// from its end (21 Dec 2026: 1,389 hourly bars of frxEURUSD for a count of 2,000, the 2,000 hours from 29
// Sep). A stretch that starts on a Saturday or Sunday starts on the Friday before at 5m and longer, not at
// 1m; a stretch inside a closure (a weekend at 1m, the Friday of 25 Dec or 1 Jan, both shut all day) has no
// bars. So a short page isn't the end of the history, nor is an empty one: an empty stretch is stepped over,
// as a whole page's worth, for up to derivGap. Deriv's history is a year back from now at every granularity
// (derivYear), and an end before it is answered with the newest bars, which are left out. A load that gets to
// the year's start has reached Deriv's first bar: a forex pair's charts on New York's sessions (daily, weekly,
// monthly, 2h, 4h and the other whole hours of fxSessionHours) end there (ranOut), its others within the day
// go on from Yahoo.
func derivCandles(ctx context.Context, ticker, tf string, limit int, end int64, fx bool) ([]series.Candle, error) {
	base := series.NativeBase(tf, derivOrder)
	want := series.MustParseTf(tf)
	session := fx && fxSessionHours(want)
	if session {
		base = "1h"
	}
	if base == "" {
		return nil, fmt.Errorf("Deriv can't build a %s chart", tf)
	}
	step := derivNative[base]
	now := derivNow().Unix()
	yearStart := derivYearStart()
	budget := derivMayWait(ctx, limit)
	// reached: the bars go back to Deriv's first, whose New York day, week or month isn't whole.
	reached := false
	if end > 0 && end <= yearStart {
		if session {
			ranOut(ctx)
		}
		return nil, nil // before Deriv's year: nothing to ask
	}
	out, err := func() ([]series.Candle, error) {
		symbol := ticker
		if d, ok := derivSymbols(ctx).byKey[ticker]; ok && d.symbol != "" {
			symbol = d.symbol
		}
		c := newDerivConn()
		defer c.close()
		ask := func(count int, before int64) ([]series.Candle, error) {
			var at any = "latest"
			if before > 0 {
				at = before - 1
			}
			data, err := derivAsk(ctx, c, derivHistory{symbol, "candles", step, count, at}, budget)
			if err != nil {
				return nil, err
			}
			page, err := parseDeriv(data)
			if err != nil {
				return nil, errors.New("Deriv sent something unreadable")
			}
			if before > 0 {
				page = slices.DeleteFunc(page, func(b series.Candle) bool { return b.Time >= before })
			}
			return page, nil
		}
		// A forex pair's year of hours, kept (derivHours): a page before a time is read from it, and a load
		// without one asks only the hours since its last bar.
		if session {
			if kept, ok := derivHoursOf(symbol); ok {
				reached = true
				if end > 0 {
					return slices.DeleteFunc(slices.Clone(kept), func(b series.Candle) bool { return b.Time >= end }), nil
				}
				since := int((now-kept[len(kept)-1].Time)/3600) + 2
				if since <= derivPage {
					page, err := ask(since, 0)
					if err != nil {
						return nil, err
					}
					hours := kept
					if len(page) > 0 {
						older := kept[:0:0]
						for _, b := range kept {
							if b.Time < page[0].Time {
								older = append(older, b)
							}
						}
						hours = derivAligned(append(older, page...), 3600)
						derivHoursKeep(symbol, hours)
					}
					return hours, nil
				}
				reached = false // kept too long ago: asked afresh
			}
		}
		per := 1
		if base != tf {
			per = int(math.Ceil(float64(want.Seconds) / float64(step)))
		}
		total := min(limit*per, series.MaxBars)
		if session && end == 0 && int64(total)*step > derivCheap {
			// A window that starts more than 60 days back is in Deriv's expensive bucket whatever its length,
			// so it asks the whole year, which is then kept: an open weekly chart's poll (1,680 hours) costs a
			// year's pages once every six hours, not an expensive request a minute.
			total = series.MaxBars
		}
		var pages [][]series.Candle
		got := 0
		before := end
		gap := int64(0) // seconds of empty stretches since the last bar
		count := min(derivPage, total)
		for got < total {
			page, err := ask(count, before)
			if err != nil {
				return nil, err
			}
			if len(page) == 0 {
				top := before
				if top == 0 {
					top = now
				}
				before = top - int64(count)*step
				gap += int64(count) * step
				if before <= yearStart {
					reached = true
					break
				}
				if gap > derivGap {
					break
				}
				count = derivPage // the next stretch as long as a page can be
				continue
			}
			pages = append(pages, page)
			got += len(page)
			if page[0].Time%step != 0 {
				got-- // the stretch's beginning, part of a bar (derivAligned)
			}
			before, gap = page[0].Time, 0
			count = min(derivPage, total-got)
		}
		bars := derivAligned(joinPages(pages), step)
		if session && end == 0 && reached && len(bars) > 0 {
			derivHoursKeep(symbol, bars)
		}
		return bars, nil
	}()
	if err != nil {
		mark("deriv", false, err)
		return nil, err
	}
	mark("deriv", true, nil)
	if !session {
		return finishFor(ctx, out, base, tf, limit), nil
	}
	bars := fxResample(out, want)
	if reached && len(bars) > 0 {
		bars = bars[1:] // the first day, week or month without its first hours
	}
	if end > 0 {
		// the bar of end's own day, week or month, which has hours before end
		bars = slices.DeleteFunc(bars, func(b series.Candle) bool { return b.Time >= end })
	}
	if reached {
		ranOut(ctx) // a forex pair's sessions go back to Deriv's first: Yahoo's days close where they open, and its hours are on UTC's grid
	}
	return last(bars, limit), nil
}

// derivYearStart is the first time Deriv's history has, a year back from now (derivYear).
func derivYearStart() int64 { return derivNow().Unix() - derivYear }

// derivCheap is how far back a window may start and stay out of Deriv's "ticks_history_expensive" bucket,
// 30 requests a minute (developers.deriv.com/docs/limits): 60 days.
const derivCheap = 60 * 86400

// derivYear is how far back Deriv's history goes at every granularity: frxEURUSD's from Monday 22 Dec 2025 on
// 21 Dec 2026, the first trading day after a year back. derivGap is the most of empty stretches stepped over
// before a load stops without having reached it: more than the four days from Thursday 24 Dec 2026, 21:00 UTC,
// to Monday's opening.
const (
	derivYear = 365 * 86400
	derivGap  = 4 * 86400
)

// derivNow is the clock derivCandles reckons Deriv's year from. Tests set it.
var derivNow = time.Now

// derivAligned is ascending bars of a page or pages with each bar at the start of its granularity's step.
// The first bar of a Deriv answer is stamped with the start of the stretch it sends, 08:41:18 for a day, and
// has only the prices from then: it is joined to the bar of its step from the page before, or left out when
// there is none, as it lacks the step's beginning.
func derivAligned(bars []series.Candle, step int64) []series.Candle {
	out := make([]series.Candle, 0, len(bars))
	for _, b := range bars {
		start := floorDiv(b.Time, step) * step
		n := len(out)
		switch {
		case n > 0 && out[n-1].Time == start:
			c := &out[n-1]
			c.High = max(c.High, b.High)
			c.Low = min(c.Low, b.Low)
			c.Close = b.Close
			c.Volume += b.Volume
		case n > 0 && out[n-1].Time > start:
			// out of order: a repeat of a bar there is
		case start != b.Time && n == 0:
			// the stretch's beginning, without the start of its step
		default:
			b.Time = start
			out = append(out, b)
		}
	}
	return out
}

// derivHours is each forex pair's hourly bars of Deriv's whole year, kept six hours from when they were all
// asked for, so that a daily, weekly or monthly chart asks only the newest page again (one request, not the
// five a year of hours takes). Deriv refuses a run of long histories ("You have reached the rate limit for
// ticks_history_expensive", 21 Dec 2026), and those charts load again every minute.
var derivHours sync.Map // symbol -> derivKept

type derivKept struct {
	bars  []series.Candle
	since time.Time
}

func derivHoursOf(symbol string) ([]series.Candle, bool) {
	v, ok := derivHours.Load(symbol)
	if !ok {
		return nil, false
	}
	k := v.(derivKept)
	if time.Since(k.since) > sixHours || len(k.bars) == 0 {
		derivHours.Delete(symbol)
		return nil, false
	}
	return k.bars, true
}

// derivHoursKeep keeps bars, the whole year, for symbol: from now when it wasn't kept, else from when it was.
func derivHoursKeep(symbol string, bars []series.Candle) {
	since := time.Now()
	if v, ok := derivHours.Load(symbol); ok {
		since = v.(derivKept).since
	}
	derivHours.Store(symbol, derivKept{bars, since})
}
