package webclient

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/desktop/shell"
)

// The watchlist's quotes in a page come from the app's hub, as the desktop's do (stage 4, PR 13, T77): each
// symbol on screen is a "quote" subscription at the watchlist's priority, sent with the charts' streams in the
// page's one set (POST /api/live/subscribe), and its prices come as "live" events with a "quote". A BINANCE id
// is Binance's 24-hour ticker at the hub, every other symbol the hub's one request every 5 s, which every tab,
// window and page share.
//
// While the page's event stream has been down for liveDown, or when the server has no hub, the page asks
// /api/quotes itself every quotePollEvery for the symbols, as the watchlist did before, until the stream is
// open again.

// quotePollEvery is how often the page asks for its quotes itself: the watchlist's 5 seconds.
const quotePollEvery = 5 * time.Second

// quoteEntry is one symbol's quote subscription and the feeds that follow it.
type quoteEntry struct {
	provider string
	feeds    []*quoteFeed
	last     *shell.Quote // what came last, for a feed that joins
}

// quoteFeed is one LiveQuotes call's symbols, as the shell's Feed.
type quoteFeed struct {
	c    *Client
	syms []string
	out  func(map[string]shell.Quote)
	once sync.Once
	done chan struct{}
	mu   sync.Mutex // keeps out's calls in order, and none after Stop
	shut bool
}

// emit hands m to the feed, unless it was stopped.
func (f *quoteFeed) emit(m map[string]shell.Quote) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.shut {
		f.out(m)
	}
}

// Stop takes the feed's symbols off the page's subscriptions and returns once nothing more is handed to it.
func (f *quoteFeed) Stop() {
	f.once.Do(func() {
		f.mu.Lock()
		f.shut = true
		f.mu.Unlock()
		f.c.live.leaveQuotes(f.c, f)
		close(f.done)
	})
}

// Done is closed once the feed was stopped.
func (f *quoteFeed) Done() <-chan struct{} { return f.done }

// LiveQuotes has the watchlist's rows take their quotes from the hub (shell.LiveQuoter). A page without an
// event stream (no ClientID) has none: nil, and the watchlist polls /api/quotes.
func (c *Client) LiveQuotes(symbols []string, out func(map[string]shell.Quote)) shell.Feed {
	if c.ClientID == "" {
		return nil
	}
	f := &quoteFeed{c: c, syms: slices.Clone(symbols), out: out, done: make(chan struct{})}
	l := &c.live
	l.mu.Lock()
	if l.quotes == nil {
		l.quotes = map[string]*quoteEntry{}
	}
	have := map[string]shell.Quote{}
	for _, sym := range f.syms {
		e := l.quotes[sym]
		if e == nil {
			provider := ""
			if strings.HasPrefix(sym, "BINANCE:") {
				provider = "Binance"
			}
			e = &quoteEntry{provider: provider}
			l.quotes[sym] = e
			l.dirty = true
		}
		e.feeds = append(e.feeds, f)
		if e.last != nil {
			have[sym] = *e.last
		}
	}
	down, poll := !l.open, l.quotePoll
	l.mu.Unlock()
	if len(have) > 0 {
		f.emit(have)
	}
	l.kick(c)
	if down {
		l.waitDown(c)
	}
	if poll {
		l.pollQuotesNow(c)
	}
	return f
}

// leaveQuotes takes f off its symbols; a symbol without a feed leaves the page's subscriptions.
func (l *pageLive) leaveQuotes(c *Client, f *quoteFeed) {
	l.mu.Lock()
	changed := false
	for _, sym := range f.syms {
		e := l.quotes[sym]
		if e == nil {
			continue
		}
		e.feeds = slices.DeleteFunc(e.feeds, func(g *quoteFeed) bool { return g == f })
		if len(e.feeds) == 0 {
			delete(l.quotes, sym)
			changed = true
		}
	}
	if changed {
		l.dirty = true
	}
	l.mu.Unlock()
	if changed {
		l.kick(c)
	}
}

// quoteEvent takes a "live" event of a quote subscription.
func (l *pageLive) quoteEvent(symbol string, q shell.Quote) {
	l.mu.Lock()
	e := l.quotes[symbol]
	if e == nil {
		l.mu.Unlock()
		return // of a row that has gone
	}
	e.last = &q
	feeds := slices.Clone(e.feeds)
	l.mu.Unlock()
	for _, f := range feeds {
		f.emit(map[string]shell.Quote{symbol: q})
	}
}

// pollQuotesNow has the page ask for its quotes itself, from now until the event stream is open again
// (LiveOpened ends it).
func (l *pageLive) pollQuotesNow(c *Client) {
	l.mu.Lock()
	l.quotePoll = true
	start := !l.quotePolling && len(l.quotes) > 0
	if start {
		l.quotePolling = true
	}
	l.mu.Unlock()
	if start {
		go l.quotePollLoop(c)
	}
}

// quotePollLoop asks /api/quotes for every quote of the page each quotePollEvery, while the page polls them
// and has any.
func (l *pageLive) quotePollLoop(c *Client) {
	for {
		l.mu.Lock()
		if !l.quotePoll || len(l.quotes) == 0 {
			l.quotePolling = false
			l.mu.Unlock()
			return
		}
		syms := make([]string, 0, len(l.quotes))
		for sym := range l.quotes {
			syms = append(syms, sym)
		}
		l.mu.Unlock()
		slices.Sort(syms)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		got, _ := c.Quotes(ctx, syms)
		cancel()
		for sym, q := range got {
			if q.Err == "" {
				l.mu.Lock()
				polled := l.quotePoll
				l.mu.Unlock()
				if polled {
					l.quoteEvent(sym, q)
				}
			}
		}
		<-c.after(quotePollEvery)
	}
}
