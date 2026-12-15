package main

import (
	"context"
	"log"
	"maps"
	"slices"
	"time"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
)

// The tabs' prices (measurements 35.5): TradingView Desktop's tabs all show a current price, those in the
// background and those never shown too. The desktop asks for them itself, in one request for the distinct
// symbols of the tabs of every window that can be seen, every tabQuoteEvery and when the symbols change; a tab's
// shell asks for nothing for it. While every window is hidden or minimised nothing is asked and no tab has a
// price. A symbol that can't be quoted has none. A frame is asked for only when a price changed.

// tabQuoteEvery is how often the tabs' symbols are quoted.
const tabQuoteEvery = 5 * time.Second

// tabQuoteGap is the least time between two requests, so that a flurry of pokes (tabs arriving, windows coming
// back) is one request, and tabQuotePoll how often the loop looks whether the symbols to ask for have changed.
const (
	tabQuoteGap  = time.Second
	tabQuotePoll = time.Second
)

// tabQuoteTimeout is how long one request is waited for. A source that ignores its context may take longer: the
// loop leaves it, drops its answer, and asks for nothing more until it has returned, so that at most one request
// is ever under way.
var tabQuoteTimeout = 10 * time.Second

// tabQuoteStuck is how long a request may be under way before the log says so, once: until it returns no tab gets
// a price, and nothing else shows it.
var tabQuoteStuck = time.Minute

// visibleSymbols is the distinct symbols of the tabs of the windows that can be seen, and of the tabs on their way
// from one window to another, in the order of the windows and tabs. Closed windows have left d.wins.
func (d *desktop) visibleSymbols() []string {
	d.mu.Lock()
	var layoutIDs []string
	for _, w := range d.wins {
		if w.minimized || !d.visibleView(w.view.Load()) {
			continue
		}
		for _, t := range w.tabs {
			layoutIDs = append(layoutIDs, t.layout)
		}
	}
	for t := range d.moving { // they arrive in a window at once, and show their price there
		layoutIDs = append(layoutIDs, t.layout)
	}
	d.mu.Unlock()
	var syms []string
	d.state.View(func(st *state.State) {
		for _, id := range layoutIDs {
			if sym := activeSymbol(layouts.OpenOf(st, id)); sym != "" && !slices.Contains(syms, sym) {
				syms = append(syms, sym)
			}
		}
	})
	return syms
}

// askQuotes asks for syms on a goroutine of its own and waits for the answer, for the timeout, or for ctx: the
// app closing never waits for a source. It says whether a request was made; with one still under way, from a wait
// that gave up, it makes none.
func (d *desktop) askQuotes(ctx context.Context, syms []string) (reply map[string]shell.Quote, asked, ok bool) {
	if !d.quoteBusy.CompareAndSwap(false, true) {
		return nil, false, false
	}
	type result struct {
		reply map[string]shell.Quote
		err   error
	}
	rctx, cancel := context.WithTimeout(ctx, tabQuoteTimeout)
	defer cancel()
	ch := make(chan result, 1)
	go func() {
		defer d.quoteBusy.Store(false)
		stuck := time.AfterFunc(tabQuoteStuck, func() {
			log.Printf("a quote request for the tabs' prices has had no answer for %v; no tab gets a price until it returns", tabQuoteStuck)
		})
		defer stuck.Stop()
		r, err := d.data.Quotes(rctx, syms)
		ch <- result{r, err}
	}()
	select {
	case r := <-ch:
		return r.reply, true, r.err == nil && ctx.Err() == nil
	case <-rctx.Done():
		return nil, true, false
	}
}

// refresh asks for syms once and says whether any tab's price changed, and whether it made a request. With no
// symbol to ask for, no window can be seen: nothing is asked and every price is dropped.
func (d *desktop) refresh(ctx context.Context, syms []string) (changed, asked bool) {
	next := map[string]shell.TabTitle{}
	if len(syms) > 0 {
		reply, asked, ok := d.askQuotes(ctx, syms)
		if !ok {
			return false, asked // the prices there are stay until a request answers
		}
		for _, sym := range syms {
			if q, ok := reply[sym]; ok {
				if p, ok := shell.QuoteTab(sym, q); ok {
					next[sym] = p
				}
			}
		}
	}
	if ctx.Err() != nil {
		return false, true
	}
	was := d.tabQuote.Load()
	if was != nil && maps.Equal(*was, next) || was == nil && len(next) == 0 {
		return false, len(syms) > 0
	}
	d.tabQuote.Store(&next)
	return true, len(syms) > 0
}

// refreshQuotes asks for the visible tabs' symbols once, and says whether any tab's price changed.
func (d *desktop) refreshQuotes(ctx context.Context) bool {
	changed, _ := d.refresh(ctx, d.visibleSymbols())
	return changed
}

// startTabQuotes starts the request loop: a request at once, then one every every, and one soon after the symbols
// to ask for change (a tab arrives or changes its symbol, a window comes back into view), never closer than
// tabQuoteGap to the one before. A poke only makes the loop look at once.
func (d *desktop) startTabQuotes(every time.Duration) {
	ctx, cancel := context.WithCancel(context.Background())
	d.quotesStop, d.quotesDone, d.quotePoke = cancel, make(chan struct{}), make(chan struct{}, 1)
	gap, poll := d.quoteGap, tabQuotePoll
	if gap == 0 {
		gap = tabQuoteGap
	}
	poll = min(poll, gap)
	go func() {
		defer close(d.quotesDone)
		var last time.Time
		var lastSyms []string
		started := false
		tick := time.NewTicker(poll)
		defer tick.Stop()
		for {
			now := time.Now()
			syms := d.visibleSymbols()
			due := !started || now.Sub(last) >= every || !slices.Equal(syms, lastSyms)
			if due && (len(syms) == 0 || !started || now.Sub(last) >= gap) {
				changed, asked := d.refresh(ctx, syms)
				if asked || len(syms) == 0 {
					last, lastSyms, started = time.Now(), syms, true
				}
				if changed {
					d.wake() // the strips are drawn again with the new prices
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			case <-d.quotePoke:
			}
		}
	}()
}

// stopTabQuotes ends the request loop and waits for it, which never waits for a source (askQuotes).
func (d *desktop) stopTabQuotes() {
	if d.quotesStop == nil {
		return
	}
	d.quotesStop()
	<-d.quotesDone
}

// pokeQuotes makes the loop look again now: a window came back or a tab's symbol changed. It never blocks.
func (d *desktop) pokeQuotes() {
	select {
	case d.quotePoke <- struct{}{}:
	default:
	}
}
