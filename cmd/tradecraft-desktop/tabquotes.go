package main

import (
	"context"
	"maps"
	"slices"
	"time"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/visible"
	"tradecraft/internal/state"
)

// The tabs' prices (measurements 35.5): TradingView Desktop's tabs all show a current price, those in the
// background and those never shown too. The desktop asks for them itself, in one request for the distinct
// symbols of the tabs of every window that can be seen, every tabQuoteEvery and when the symbols change; a tab's
// shell asks for nothing for it. While every window is hidden or minimised nothing is asked and no tab has a
// price. A symbol that can't be quoted has none. A frame is asked for only when a price changed.

// tabQuoteEvery is how often the tabs' symbols are quoted.
const tabQuoteEvery = 5 * time.Second

// tabQuoteTimeout is how long one request may take.
const tabQuoteTimeout = 10 * time.Second

// visibleSymbols is the distinct symbols of the tabs of the windows that can be seen, in the order of the
// windows and tabs.
func (d *desktop) visibleSymbols() []string {
	d.mu.Lock()
	var layoutIDs []string
	for _, w := range d.wins {
		if w.gone || w.minimized || !visible.Visible(w.view.Load()) {
			continue
		}
		for _, t := range w.tabs {
			layoutIDs = append(layoutIDs, t.layout)
		}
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

// refreshQuotes asks for the visible tabs' symbols once, and says whether any tab's price changed. With no
// window to be seen it asks for nothing and drops every price.
func (d *desktop) refreshQuotes(ctx context.Context) bool {
	syms := d.visibleSymbols()
	next := map[string]shell.TabTitle{}
	if len(syms) > 0 {
		rctx, cancel := context.WithTimeout(ctx, tabQuoteTimeout)
		reply, err := d.data.Quotes(rctx, syms)
		cancel()
		if err != nil || ctx.Err() != nil {
			return false // the prices there are stay until the next request answers
		}
		for _, sym := range syms {
			if q, ok := reply[sym]; ok {
				if p, ok := shell.QuoteTab(sym, q); ok {
					next[sym] = p
				}
			}
		}
	}
	was := d.tabQuote.Load()
	if was != nil && maps.Equal(*was, next) || was == nil && len(next) == 0 {
		return false
	}
	d.tabQuote.Store(&next)
	return true
}

// startTabQuotes starts the request loop. It asks at once, then every every, and when pokeQuotes says the
// symbols or the windows changed.
func (d *desktop) startTabQuotes(every time.Duration) {
	ctx, cancel := context.WithCancel(context.Background())
	d.quotesStop, d.quotesDone, d.quotePoke = cancel, make(chan struct{}), make(chan struct{}, 1)
	go func() {
		defer close(d.quotesDone)
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			if d.refreshQuotes(ctx) {
				d.wake() // the strips are drawn again with the new prices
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

// stopTabQuotes ends the request loop and waits for it.
func (d *desktop) stopTabQuotes() {
	if d.quotesStop == nil {
		return
	}
	d.quotesStop()
	<-d.quotesDone
}

// pokeQuotes asks the loop to ask again soon: a window came back or a tab's symbol changed. It never blocks.
func (d *desktop) pokeQuotes() {
	select {
	case d.quotePoke <- struct{}{}:
	default:
	}
}
