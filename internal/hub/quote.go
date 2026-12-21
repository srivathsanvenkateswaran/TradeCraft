package hub

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/providers"
)

// Quotes: a symbol's last price and the day's change, as Data.Quotes has them, for the watchlist's rows
// (stage 4, PR 13, T77). A subscription of Kind QuoteKind gets Update.Quote instead of bars.
//
// A BINANCE symbol that Binance serves is its 24-hour ticker stream (<symbol>@ticker), on the hub's combined
// connection with the charts' klines: its "c" is the lastPrice of the REST ticker that providers.GetQuotes
// reads. Its "P" is of the rolling 24 hours, so the change is worked out, as GetQuotes does, from the close
// before today's daily bar (providers.DayCloses, from Options.Candles): a row's numbers are the same either
// way, and those of tradingview.com's change. A ticker that comes before that close is known waits for it. Every other symbol is
// polled: one Options.Quotes request for all such symbols of all subscribers every quoteEvery, so that two
// windows and a page ask once. A ticker stream that is down is polled with them until it is back.
//
// TradeCraft's key providers don't stream through the hub yet: their symbols are polled, and a row that would
// hold one of their slots (Slots, WantRow) is told Polling, as one that lost its slot is.

// QuoteKind is Sub.Kind for a symbol's quote. TF is ignored.
const QuoteKind = "quote"

// quoteEvery is how often the polled quotes are asked for: the watchlist's 5 seconds.
var quoteEvery = 5 * time.Second

// quoteGather is how long the batch waits after a quote joins before it asks: the rows that a list shows come
// together, and are one request (P).
const quoteGather = 100 * time.Millisecond

// quoteTimeout bounds one batch request.
const quoteTimeout = 15 * time.Second

// quoteBatch is the quotes that are polled, every subscriber's, and what each was last given.
type quoteBatch struct {
	entries []*entry
	running bool
	last    map[*entry]providers.Quote
	// kick is told that a quote joined while the batch ran: it is asked for after quoteGather, not at the
	// next round.
	kick chan struct{}
}

// parseTicker is a 24-hour ticker message's price and change.
func parseTicker(data []byte) (providers.Quote, bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal(data, &m) != nil || string(m["e"]) != `"24hrTicker"` {
		return providers.Quote{}, false
	}
	num := func(k string) (float64, bool) {
		var s string
		if json.Unmarshal(m[k], &s) != nil {
			return 0, false
		}
		v, err := strconv.ParseFloat(s, 64)
		return v, err == nil
	}
	price, ok1 := num("c")
	pct, ok2 := num("P")
	if !ok1 || !ok2 {
		return providers.Quote{}, false
	}
	return providers.Quote{Price: price, ChangePct: pct}, true
}

// addQuoteLocked starts what feeds a quote's entry: Binance's ticker stream, or the batch poll.
func (h *Hub) addQuoteLocked(e *entry) {
	plan := live.PlanFor(e.sub.Symbol, e.sub.Provider, "1m")
	if plan.Kind == live.Socket && h.opts.Dial != nil && e.sub.Provider == "Binance" {
		name, _, _ := strings.Cut(plan.Stream, "@")
		if stream := name + "@ticker"; streamable(stream) {
			plan.Stream = stream
			e.plan = plan
			e.fresh = providers.BarsFreshness("binance", providers.Crypto)
			e.pool = h.poolLocked("binance", plan.Hosts)
			e.unstream, e.state, e.epoch = e.pool.join(stream, func(data []byte) { h.quoteMessage(e, data) }, func() { h.streamChanged(e) })
			if e.state == live.Polling {
				h.attachLocked(e)
			}
			return
		}
	}
	e.plan = live.Plan{Kind: live.Poll, Every: quoteEvery}
	e.state = live.Polling
	h.attachLocked(e)
}

// quoteMessage is one ticker message of e's stream.
func (h *Hub) quoteMessage(e *entry, data []byte) {
	q, ok := parseTicker(data)
	if !ok {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if e.dead || e.state != live.Streaming {
		return
	}
	e.heard = h.now()
	if !h.dayChangeLocked(e, &q) {
		return
	}
	h.quotes.lastOf()[e] = q
	for _, sub := range e.subs {
		h.postLocked(sub, Update{State: e.state, Quote: &q})
	}
}

// dayChangeLocked gives q, a ticker of e's stream, the day's change, and is whether it has one to give. Only
// while nothing of today's close is kept (the day's first ticker) does q wait, in e.waiting, for the close to be
// asked for; the newest waiting ticker is handed out once it came (NaN when its bars failed). A close that is
// due to be asked for again, provisional or failed, goes with q at once while it is asked for in the
// background, so a slow or failing REST host never holds the stream's prices.
func (h *Hub) dayChangeLocked(e *entry, q *providers.Quote) bool {
	now := h.now()
	if prev, known := h.closes.Cached(e.sub.Symbol, now); known {
		q.ChangePct, q.PrevClose = providers.ChangeFrom(q.Price, prev), zeroIfNaN(prev)
		return true
	}
	prev, kept := h.closes.Last(e.sub.Symbol, now)
	if kept {
		q.ChangePct, q.PrevClose = providers.ChangeFrom(q.Price, prev), zeroIfNaN(prev)
	} else {
		w := *q
		e.waiting = &w
	}
	if e.asking {
		return kept
	}
	e.asking = true
	sym, ctx := e.sub.Symbol, providers.WithPriority(e.ctx, providers.PriorityWatchlist)
	if !h.tasks.Go(func() {
		defer h.tasks.done()
		prev := h.closes.Fetch(ctx, sym, now)
		h.mu.Lock()
		defer h.mu.Unlock()
		e.asking = false
		w := e.waiting
		e.waiting = nil
		if w == nil || e.dead || e.state != live.Streaming {
			return
		}
		w.ChangePct, w.PrevClose = providers.ChangeFrom(w.Price, prev), zeroIfNaN(prev)
		h.quotes.lastOf()[e] = *w
		for _, sub := range e.subs {
			h.postLocked(sub, Update{State: e.state, Quote: w})
		}
	}) {
		e.asking = false
	}
	return kept
}

func (b *quoteBatch) lastOf() map[*entry]providers.Quote {
	if b.last == nil {
		b.last = map[*entry]providers.Quote{}
	}
	return b.last
}

// quoteJoinedLocked gives a subscriber that has just joined e the last quote there is.
func (h *Hub) quoteJoinedLocked(sub *subscriber) {
	if q, ok := h.quotes.last[sub.e]; ok {
		h.postLocked(sub, Update{State: sub.e.state, Quote: &q, Poll: sub.e.state == live.Polling, Fresh: q.Fresh})
	}
}

// attachQuoteLocked has e polled with the batch, which starts with its first entry.
func (h *Hub) attachQuoteLocked(e *entry) {
	b := &h.quotes
	for _, x := range b.entries {
		if x == e {
			return
		}
	}
	b.entries = append(b.entries, e)
	if b.kick == nil {
		b.kick = make(chan struct{}, 1)
	}
	if b.running {
		select {
		case b.kick <- struct{}{}:
		default:
		}
		return
	}
	if h.opts.Quotes == nil {
		return
	}
	b.running = true
	if !h.tasks.Go(h.pollQuotes) {
		b.running = false
	}
}

// detachQuoteLocked ends e's part in the batch.
func (h *Hub) detachQuoteLocked(e *entry) {
	b := &h.quotes
	for i, x := range b.entries {
		if x == e {
			b.entries = append(b.entries[:i], b.entries[i+1:]...)
			break
		}
	}
	if e.dead {
		delete(b.last, e)
	}
}

// pollQuotes is the batch's goroutine: one request for every polled quote at once, quoteGather after the first
// joined, then one each quoteEvery, at the best priority of their subscribers, until no quote is polled. A
// quote that joins later is asked for quoteGather after it joined, with the others that joined meanwhile and
// have no quote yet, and not with those that have one: a list that scrolls asks for the rows that came into
// view. Joins don't hold back a round that is due. A quote that didn't change is handed to nobody.
func (h *Hub) pollQuotes() {
	defer h.tasks.done()
	h.mu.Lock()
	kick := h.quotes.kick
	h.mu.Unlock()
	round := time.Now().Add(quoteGather) // the first round: the quotes that join together are one request
	var early time.Time                  // a round for the quotes that joined since, zero for none
	for {
		at, onlyNew := round, false
		if !early.IsZero() && early.Before(round) {
			at, onlyNew = early, true
		}
		select {
		case <-h.ctx.Done():
			h.mu.Lock()
			h.quotes.running = false
			h.mu.Unlock()
			return
		case <-kick:
			if early.IsZero() {
				early = time.Now().Add(quoteGather)
			}
			continue
		case <-time.After(time.Until(at)):
		}
		early = time.Time{}
		if !onlyNew {
			round = time.Now().Add(quoteEvery)
		}
		h.mu.Lock()
		var syms []string
		seen := map[string]bool{}
		prio := providers.PriorityBackfill
		for _, e := range h.quotes.entries {
			if _, has := h.quotes.last[e]; onlyNew && has {
				continue
			}
			if !seen[e.sub.Symbol] {
				seen[e.sub.Symbol] = true
				syms = append(syms, e.sub.Symbol)
			}
			for _, sub := range e.subs {
				prio = min(prio, sub.prio)
			}
		}
		if len(h.quotes.entries) == 0 || h.closed {
			h.quotes.running = false
			h.mu.Unlock()
			return
		}
		h.mu.Unlock()
		if len(syms) == 0 {
			continue
		}
		ctx, cancel := context.WithTimeout(providers.WithPriority(h.ctx, prio), quoteTimeout)
		got := h.opts.Quotes(ctx, syms)
		cancel()
		h.mu.Lock()
		last := h.quotes.lastOf()
		for _, e := range h.quotes.entries {
			q, ok := got[e.sub.Symbol]
			if !ok || q.Error != "" || e.dead {
				continue
			}
			if was, ok := last[e]; ok && sameQuote(was, q) {
				continue
			}
			last[e] = q
			for _, sub := range e.subs {
				h.postLocked(sub, Update{State: live.Polling, Quote: &q, Poll: true, Fresh: q.Fresh})
			}
		}
		h.mu.Unlock()
	}
}

// zeroIfNaN is v, 0 for NaN: a Quote's PrevClose without one.
func zeroIfNaN(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return v
}

// sameQuote is whether a and b show the same.
func sameQuote(a, b providers.Quote) bool {
	same := a.ChangePct == b.ChangePct || math.IsNaN(a.ChangePct) && math.IsNaN(b.ChangePct)
	return a.Price == b.Price && same && a.PrevClose == b.PrevClose && a.Fresh == b.Fresh &&
		a.ExtPrice == b.ExtPrice && a.ExtChangePct == b.ExtChangePct && a.Session == b.Session
}
