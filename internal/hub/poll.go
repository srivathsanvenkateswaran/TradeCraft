package hub

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// pollKey is what a poller asks for: a symbol's last bars on an interval, with the pre- and post-market
// sessions or without, whichever source its subscribers' loads came from. The answer names the source that
// gave it (Update.Source).
type pollKey struct {
	symbol, tf string
	ext        bool
}

// withSessions is ctx for a request for the last bars of a subscription: with extended hours when it has them.
func withSessions(ctx context.Context, ext bool) context.Context {
	if ext {
		return series.WithExtended(ctx)
	}
	return ctx
}

// poller asks for the last bars of one symbol and interval every so often, for every subscription of them
// that is Polling: those that are never streamed, and a stream's while no host opens. Its fields are
// guarded by Hub.mu.
type poller struct {
	key     pollKey
	every   time.Duration
	entries []*entry
	cancel  context.CancelFunc
}

const (
	// pollsFree is how many polled symbols keep their own interval. With more, each is polled at most once in
	// pollCost for every polled symbol there is: 20 polls a second in all, which is under half of the 5,000
	// request weights a minute the limiter lets Binance have (a request for bars costs about 2). The count is
	// of every source's symbols, which errs on the slow side. A symbol that only watchlists follow waits twice
	// as long then, so the charts on screen are the more current.
	pollsFree = 60
	pollCost  = 50 * time.Millisecond
)

// pollEveryLocked is how long p waits for its next poll, when its best subscriber asks at prio.
func (h *Hub) pollEveryLocked(p *poller, prio providers.Priority) time.Duration {
	n := len(h.pollers)
	if n <= pollsFree {
		return p.every
	}
	every := max(p.every, time.Duration(n)*pollCost)
	if prio > providers.PriorityLive {
		every *= 2
	}
	return every
}

// attachLocked has e's subscribers get the polls of its symbol and interval, starting the poller with the
// first entry.
func (h *Hub) attachLocked(e *entry) {
	if e.sub.Kind == QuoteKind {
		h.attachQuoteLocked(e)
		return
	}
	if e.poller != nil || e.dead {
		return
	}
	key := pollKey{e.sub.Symbol, e.sub.TF, e.sub.Extended}
	p := h.pollers[key]
	if p == nil {
		every := e.plan.Every
		if every <= 0 {
			every = 10 * time.Second
		}
		ctx, cancel := context.WithCancel(h.ctx)
		p = &poller{key: key, every: every, cancel: cancel}
		if !h.tasks.Go(func() { h.poll(ctx, p) }) {
			cancel()
			return
		}
		h.pollers[key] = p
	}
	p.entries = append(p.entries, e)
	e.poller = p
}

// detachLocked ends e's part in its poller, and the poller with its last entry.
func (h *Hub) detachLocked(e *entry) {
	if e.sub.Kind == QuoteKind {
		h.detachQuoteLocked(e)
		return
	}
	p := e.poller
	if p == nil {
		return
	}
	e.poller = nil
	p.entries = slices.DeleteFunc(p.entries, func(x *entry) bool { return x == e })
	if len(p.entries) == 0 {
		p.cancel()
		if h.pollers[p.key] == p {
			delete(h.pollers, p.key)
		}
	}
}

// poll is a poller's goroutine. Every p.every, or less often when many symbols are polled (pollEveryLocked), it asks for the last five bars once, at the best priority
// of the subscribers it asks for, and hands them to each subscriber that hasn't had the same bars from the
// poll before: a quiet market costs a chart no frame. The first poll is one wait after the start, as a
// chart's feed has it, since the chart has just been loaded. A poll that fails or has no bars hands out
// nothing, and the next tries again.
func (h *Hub) poll(ctx context.Context, p *poller) {
	defer h.tasks.done()
	t := time.NewTimer(p.every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		h.mu.Lock()
		prio, any := providers.PriorityBackfill, false
		for _, e := range p.entries {
			for _, sub := range e.subs {
				prio, any = min(prio, sub.prio), true
			}
		}
		// A chart's poll waits behind a chart that is loading when its source is short.
		prio = max(prio, providers.PriorityLive)
		every := h.pollEveryLocked(p, prio)
		h.mu.Unlock()
		if any {
			ch, err := h.opts.Candles(withSessions(providers.WithPriority(ctx, prio), p.key.ext), p.key.symbol, p.key.tf, pollBars)
			if ctx.Err() != nil {
				return
			}
			if err == nil && len(ch.Candles) > 0 {
				h.polled(p, ch)
			}
		}
		t.Reset(every)
	}
}

// polled hands a poll's bars to the subscribers of p's entries.
func (h *Hub) polled(p *poller, ch series.Chart) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range p.entries {
		if e.state != live.Polling {
			continue
		}
		for _, sub := range e.subs {
			if slices.Equal(ch.Candles, sub.lastPoll) {
				continue
			}
			sub.lastPoll = slices.Clone(ch.Candles)
			h.postLocked(sub, Update{Bars: slices.Clone(ch.Candles), State: live.Polling, Poll: true, Source: ch.Provider, Fresh: ch.Freshness})
		}
	}
}

// eventTime is the time Binance gave a stream's message, its "E" in milliseconds, or 0 when it has none.
// The message is read into a map: encoding/json matches a struct's fields without regard to case, and a
// kline also has "e", its kind.
func eventTime(data []byte) int64 {
	var m map[string]json.RawMessage
	if json.Unmarshal(data, &m) != nil {
		return 0
	}
	n, err := strconv.ParseInt(string(m["E"]), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
