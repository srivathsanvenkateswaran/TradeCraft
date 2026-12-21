package webclient

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
)

// Live prices in a page come from the app's hub (internal/hub), which holds each upstream stream once for
// the desktop's tabs and every open page. The page tells the server which streams its charts want
// (POST /api/live/subscribe) and gets their updates as "live" events on its event stream.
//
// The page that runs the client hands it three things, in the order they happen: LiveOpened when its
// event stream is open, LiveEvent for each "live" event, and LiveClosed when the stream broke.
//
// The page dials Binance itself, as it did before there was a hub, for a symbol whose stream the app's
// host can't reach: the answer to a subscribe names the source as unreachable, or the hub says it polls a
// symbol that has a stream. Such a symbol leaves the page's subscriptions, so nothing is polled twice. Every
// 45 s the page asks the hub for it again, and returns to the hub when the hub streams it.
//
// A page whose event stream has been down for liveDown feeds every chart itself, a socket where the
// symbol has one and polls through the server otherwise, until the stream is open again.
//
// Lock order: pageLive.mu, then a pageFeed's mu. No callback of a feed is called with pageLive.mu held.

// liveRetry is how long the page waits before it sends its subscriptions again after a request that got
// no answer.
const liveRetry = 3 * time.Second

const (
	// liveDown is how long the page's event stream may be down before its charts keep themselves up to
	// date, as they did before there was a hub.
	liveDown = 15 * time.Second
	// liveProbe is how often the page asks the hub again for a stream it feeds itself.
	liveProbe = 45 * time.Second
)

// liveKey names one stream as the server does. eth is for a chart loaded with the pre- and post-market
// sessions, whose last bars are other bars than those of the same symbol and interval without them.
type liveKey struct {
	symbol, provider, tf string
	eth                  bool
}

// candles is c's request for the stream's last bars: with extended hours when the stream has them.
func (k liveKey) candles(c *Client) func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	if !k.eth {
		return c.pollCandles
	}
	return func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		return c.pollCandles(series.WithExtended(ctx), symbol, tf, limit)
	}
}

// pageLive is the page's subscriptions.
type pageLive struct {
	mu      sync.Mutex
	entries map[liveKey]*liveEntry
	open    bool // the event stream is open, and the server knows it by the client's id
	dirty   bool // the server's set may differ from entries
	posting bool // a goroutine is sending the set
	has     bool // the server has subscriptions of this stream
	joins   int  // counts the charts that joined a stream, for liveEntry.join
	downs   int  // counts the times the event stream broke
	waiting bool // a goroutine waits liveDown for the event stream
	probing bool // a goroutine asks the hub again for the streams the page feeds itself
	// quotes is the watchlist's quote subscriptions, by symbol (quotes_live.go). quotePoll is that the page
	// asks /api/quotes for them itself, and quotePolling that a goroutine does.
	quotes       map[string]*quoteEntry
	quotePoll    bool
	quotePolling bool
}

// liveEntry is one stream and the charts that follow it.
type liveEntry struct {
	key   liveKey
	feeds []*pageFeed
	state live.State // what the stream said last, for a chart that joins
	// join is another number each time a chart joins: the server sends the stream's last bars again when
	// it changes, as the hub does for every chart that joins a stream in the desktop app.
	join int
	// own is the page's own feed, once the hub couldn't reach the stream's source or the page its event
	// stream: live.Start's, with the browser's socket. stop ends it, and ownGen counts them, so that a late
	// update of one that was stopped isn't taken for the next one's.
	own    shell.Feed
	stop   context.CancelFunc
	ownGen int
	// probe is that the hub is asked for the stream again while the page feeds it: the stream is in the
	// page's subscriptions, and what the hub says of its state decides whether the chart returns.
	probe bool
}

// pageFeed is one chart's part of a stream, as the shell's Feed.
type pageFeed struct {
	c    *Client
	e    *liveEntry
	out  func(live.Update)
	once sync.Once
	done chan struct{}
	// A chart that joined a stream of the page's own socket waits for the last bars it asked for: the
	// socket's bars are held meanwhile and come after them. mu also keeps out's calls in order.
	mu        sync.Mutex
	waiting   bool
	held      []series.Candle
	heldState live.State
}

// heldBars is how many of a socket's bars are kept for a chart that waits for its last bars.
const heldBars = 8

// emit hands u to the chart, or keeps a socket's bar for after the last bars the chart waits for.
func (f *pageFeed) emit(u live.Update) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.waiting && len(u.Bars) > 0 && !u.Poll {
		for _, b := range u.Bars {
			if i := slices.IndexFunc(f.held, func(h series.Candle) bool { return h.Time == b.Time }); i >= 0 {
				f.held[i] = b
			} else if f.held = append(f.held, b); len(f.held) > heldBars {
				f.held = f.held[1:]
			}
		}
		f.heldState = u.State
		return
	}
	f.out(u)
}

// Stop takes the chart off its stream and returns at once. An update that is on its way may still come:
// the shell drops what a stopped feed brings.
func (f *pageFeed) Stop() {
	f.once.Do(func() {
		f.c.live.leave(f.c, f)
		close(f.done)
	})
}

// Done is closed once the feed was stopped.
func (f *pageFeed) Done() <-chan struct{} { return f.done }

// liveSource is the hub's name of the source whose socket plan p is, or "" for a plan that polls.
func liveSource(p live.Plan) string {
	if p.Kind != live.Socket || len(p.Hosts) == 0 {
		return ""
	}
	if len(p.Hosts) == 1 {
		return "binance-futures"
	}
	return "binance"
}

// join adds a chart to its stream. The chart has just loaded its bars, and a bar may have closed since:
// the stream's last bars are asked for, of the server with a new join number, or with a request of the
// chart's own when the page feeds the stream itself.
func (l *pageLive) join(c *Client, key liveKey, out func(live.Update)) shell.Feed {
	f := &pageFeed{c: c, out: out, done: make(chan struct{})}
	l.mu.Lock()
	if l.entries == nil {
		l.entries = map[liveKey]*liveEntry{}
	}
	e := l.entries[key]
	if e == nil {
		e = &liveEntry{key: key}
		l.entries[key] = e
	}
	own := e.own != nil
	if !own || e.probe {
		l.joins++
		e.join, l.dirty = l.joins, true
	}
	f.e, f.waiting = e, own
	e.feeds = append(e.feeds, f)
	state := e.state // Connecting for a new stream, as a feed of the chart's own starts
	down := !l.open
	f.mu.Lock() // the state first, whatever the stream brings now
	l.mu.Unlock()
	out(live.Update{State: state})
	f.mu.Unlock()
	if own {
		go l.lastBars(c, f)
	}
	l.kick(c)
	if down {
		l.waitDown(c)
	}
	return f
}

// lastBars asks for the last bars once for a chart that joined a stream the page feeds itself, and hands
// them to that chart before the socket's bars that came meanwhile.
func (l *pageLive) lastBars(c *Client, f *pageFeed) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	go func() {
		select {
		case <-f.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	ch, err := f.e.key.candles(c)(ctx, f.e.key.symbol, f.e.key.tf, 5)
	cancel()
	l.mu.Lock()
	state := f.e.state
	l.mu.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	held := f.held
	f.waiting, f.held = false, nil
	select {
	case <-f.done:
		return
	default:
	}
	if err == nil && len(ch.Candles) > 0 {
		f.out(live.Update{Bars: ch.Candles, State: state, Poll: true, Source: ch.Provider})
	}
	for _, b := range held {
		f.out(live.Update{Bars: []series.Candle{b}, State: f.heldState})
	}
}

// leave takes f off its stream. With the last chart the stream leaves the page's subscriptions, and a
// feed of the page's own for it stops.
func (l *pageLive) leave(c *Client, f *pageFeed) {
	l.mu.Lock()
	e := f.e
	e.feeds = slices.DeleteFunc(e.feeds, func(g *pageFeed) bool { return g == f })
	var stop context.CancelFunc
	last := len(e.feeds) == 0 && l.entries[e.key] == e
	if last {
		delete(l.entries, e.key)
		stop, e.stop = e.stop, nil
		if e.own == nil || e.probe {
			l.dirty = true
		}
	}
	l.mu.Unlock()
	if stop != nil {
		stop()
	}
	if last {
		l.kick(c)
	}
}

// kick starts sending the subscriptions when they changed, the stream is open and nobody is sending.
func (l *pageLive) kick(c *Client) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.open || !l.dirty || l.posting {
		return
	}
	l.posting = true
	go l.post(c)
}

// post sends the page's subscriptions until the server has what the page wants.
func (l *pageLive) post(c *Client) {
	for {
		l.mu.Lock()
		if !l.open || !l.dirty {
			l.posting = false
			l.mu.Unlock()
			return
		}
		l.dirty = false
		type sub struct {
			Symbol   string `json:"symbol"`
			Provider string `json:"provider"`
			TF       string `json:"tf"`
			Join     int    `json:"join"`
			Eth      bool   `json:"eth,omitempty"`
			Kind     string `json:"kind,omitempty"`
			Priority string `json:"priority,omitempty"`
		}
		subs := []sub{}
		for key, e := range l.entries {
			if e.own == nil || e.probe {
				subs = append(subs, sub{Symbol: key.symbol, Provider: key.provider, TF: key.tf, Join: e.join, Eth: key.eth})
			}
		}
		for sym, e := range l.quotes {
			subs = append(subs, sub{Symbol: sym, Provider: e.provider, Kind: "quote", Priority: "watchlist"})
		}
		if len(subs) == 0 && !l.has {
			l.mu.Unlock()
			continue // the server has nothing of this page's, and nothing is what it wants
		}
		l.mu.Unlock()
		slices.SortFunc(subs, func(a, b sub) int {
			if c := cmpStrings(a.Symbol, b.Symbol, a.Kind, b.Kind, a.TF, b.TF, a.Provider, b.Provider); c != 0 || a.Eth == b.Eth {
				return c
			}
			if b.Eth {
				return -1 // the regular session's stream first
			}
			return 1
		})
		body, _ := json.Marshal(map[string]any{"client": c.ClientID, "subs": subs})
		var answer struct {
			Unreachable []string `json:"unreachable"`
		}
		err := c.post(context.Background(), "/api/live/subscribe", body, &answer)
		var refused statusError
		switch {
		case err == nil:
			l.mu.Lock()
			l.has = len(subs) > 0
			l.mu.Unlock()
			for _, source := range answer.Unreachable {
				l.unreachable(c, source)
			}
		case errors.As(err, &refused) && refused.status == 409:
			// The server doesn't know the page's stream: it broke. The subscriptions go out again when the
			// next one is open.
			l.mu.Lock()
			l.open, l.dirty, l.posting = false, true, false
			l.mu.Unlock()
			// The page may never hear that its stream broke (a proxy that holds it open): the 15 s count
			// from here as well.
			l.waitDown(c)
			return
		case errors.As(err, &refused) && refused.status >= 400 && refused.status < 500:
			// A server that has no hub (an older one behind the same address) or refuses the set: asking
			// again changes nothing. The charts keep themselves up to date.
			l.mu.Lock()
			keys := make([]liveKey, 0, len(l.entries))
			for key, e := range l.entries {
				if e.probe = false; e.own == nil {
					keys = append(keys, key)
				}
			}
			l.mu.Unlock()
			for _, key := range keys {
				l.dial(c, key, true)
			}
			l.pollQuotesNow(c) // and the watchlist asks for its quotes
		default:
			l.mu.Lock()
			l.dirty = true
			l.mu.Unlock()
			<-c.after(liveRetry)
		}
	}
}

func cmpStrings(pairs ...string) int {
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i] != pairs[i+1] {
			if pairs[i] < pairs[i+1] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func (c *Client) after(d time.Duration) <-chan time.Time {
	if c.After != nil {
		return c.After(d)
	}
	return time.After(d)
}

// unreachable gives every stream of source a feed of the page's own.
func (l *pageLive) unreachable(c *Client, source string) {
	if c.Dial == nil {
		return // the page has no socket either: the hub's polls are what there is
	}
	l.mu.Lock()
	var keys []liveKey
	ended := false
	for key, e := range l.entries {
		if liveSource(live.PlanFor(key.symbol, key.provider, key.tf)) != source {
			continue
		}
		if e.own == nil {
			keys = append(keys, key)
		} else if e.probe {
			// Asked for again, and the hub still can't reach it: the page's own feed stays.
			e.probe, l.dirty, ended = false, true, true
		}
	}
	l.mu.Unlock()
	for _, key := range keys {
		l.dial(c, key, false)
	}
	if ended {
		l.kick(c)
	}
}

// dial starts the page's own feed for key, as stage 1c's page had one for every chart: Binance's socket
// from the browser where there is one, polls through the server otherwise. always is for a server
// without a hub, where a stream that only polls needs a feed of its own as well.
func (l *pageLive) dial(c *Client, key liveKey, always bool) {
	plan := live.PlanFor(key.symbol, key.provider, key.tf)
	if !always && (plan.Kind != live.Socket || c.Dial == nil) {
		return
	}
	l.mu.Lock()
	e := l.entries[key]
	if e == nil || e.own != nil {
		l.mu.Unlock()
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	e.stop = stop
	deps := live.Deps{Dial: c.Dial, Candles: key.candles(c), Repair: c.Candles, After: c.after, Now: c.Now}
	// Under the lock, so that an update of the hub's that comes now finds own set and is dropped. Start
	// only starts a goroutine: its first update waits for the lock in deliver.
	e.ownGen++
	gen := e.ownGen
	e.own = live.Start(ctx, key.symbol, key.tf, plan, deps, func(u live.Update) { l.deliver(e, gen, u) })
	l.dirty = true // the stream leaves the page's subscriptions
	probe := !l.probing
	l.probing = true
	l.mu.Unlock()
	l.kick(c)
	if probe {
		go l.probeLoop(c)
	}
}

// probeLoop asks the hub every liveProbe for the streams the page feeds itself, while there are any: each
// goes into the page's subscriptions again, and LiveEvent sees what the hub says of it.
func (l *pageLive) probeLoop(c *Client) {
	for {
		<-c.after(liveProbe)
		l.mu.Lock()
		own := false
		for _, e := range l.entries {
			if e.own != nil {
				own, e.probe, l.dirty = true, true, true
			}
		}
		if !own {
			l.probing = false
			l.mu.Unlock()
			return
		}
		l.mu.Unlock()
		l.kick(c)
	}
}

// waitDown has every chart fed by the page itself when the event stream is still down liveDown after it
// broke, or after a chart came that found none.
func (l *pageLive) waitDown(c *Client) {
	l.mu.Lock()
	if l.open || l.waiting {
		l.mu.Unlock()
		return
	}
	l.waiting = true
	downs := l.downs
	l.mu.Unlock()
	go func() {
		<-c.after(liveDown)
		l.mu.Lock()
		l.waiting = false
		if l.open {
			l.mu.Unlock()
			return
		}
		if l.downs != downs {
			l.mu.Unlock()
			l.waitDown(c) // it was open in between: the 15 s count from its last end
			return
		}
		var keys []liveKey
		for key, e := range l.entries {
			if e.own == nil {
				keys = append(keys, key)
			}
		}
		l.mu.Unlock()
		for _, key := range keys {
			l.dial(c, key, true)
		}
		l.pollQuotesNow(c)
	}()
}

// deliver hands u to the charts of e: the hub's updates (gen 0) until the page has a feed of its own for
// the stream, and from then on those of that feed, which is the entry's gen-th.
func (l *pageLive) deliver(e *liveEntry, gen int, u live.Update) {
	l.mu.Lock()
	mine := e.own == nil && gen == 0 || e.own != nil && gen == e.ownGen
	if !mine || l.entries[e.key] != e {
		l.mu.Unlock()
		return
	}
	e.state = u.State
	feeds := slices.Clone(e.feeds)
	l.mu.Unlock()
	for _, f := range feeds {
		f.emit(u)
	}
}

// LiveOpened tells the client that the page's event stream is open: at the start, and after every time it
// broke. The server ended the subscriptions of the stream before, so the page sends them again; each
// stream then begins with its state and its last bars, which fill what the page missed. The streams the
// page feeds itself are asked for as well: those the hub has return to it (LiveEvent).
func (c *Client) LiveOpened() {
	l := &c.live
	l.mu.Lock()
	l.open, l.has = true, false
	l.dirty = true
	l.quotePoll = false // the hub has the quotes again: the page's own polls end at their next turn
	for _, e := range l.entries {
		e.probe = e.own != nil
	}
	l.mu.Unlock()
	l.kick(c)
}

// LiveClosed tells the client that the page's event stream broke. The charts that the hub keeps up to
// date say Connecting until the next stream is open, or until the page feeds them itself when none is open
// liveDown later; those on the page's own socket go on.
func (c *Client) LiveClosed() {
	l := &c.live
	l.mu.Lock()
	l.open = false
	l.downs++
	var feeds []*pageFeed
	for _, e := range l.entries {
		if e.own == nil {
			e.state = live.Connecting
			feeds = append(feeds, e.feeds...)
		}
	}
	l.mu.Unlock()
	for _, f := range feeds {
		f.emit(live.Update{State: live.Connecting})
	}
	l.waitDown(c)
}

// LiveEvent takes the data of one "live" event. Events must be given in the order they came, from one
// goroutine.
func (c *Client) LiveEvent(data []byte) {
	var ev struct {
		Symbol   string          `json:"symbol"`
		Provider string          `json:"provider"`
		TF       string          `json:"tf"`
		Eth      bool            `json:"eth"`
		Kind     string          `json:"kind"`
		State    string          `json:"state"`
		Bars     []series.Candle `json:"bars"`
		Poll     bool            `json:"poll"`
		Source   string          `json:"source"`
		Gap      bool            `json:"gap"`
		Quote    *struct {
			Price     float64  `json:"price"`
			ChangePct *float64 `json:"changePct"` // null: the change isn't known
			PrevClose float64  `json:"prevClose"`
			// The trade outside the regular session, when there is one.
			ExtPrice     float64 `json:"extPrice"`
			ExtChangePct float64 `json:"extChangePct"`
			Session      string  `json:"session"`
		} `json:"quote"`
		Fresh series.Freshness `json:"fresh"`
	}
	if json.Unmarshal(data, &ev) != nil {
		return
	}
	if ev.Kind == "quote" {
		if ev.Quote != nil {
			c.live.quoteEvent(ev.Symbol, shell.Quote{Price: ev.Quote.Price, ChangePct: orNaN(ev.Quote.ChangePct), PrevClose: ev.Quote.PrevClose, Fresh: ev.Fresh,
				ExtPrice: ev.Quote.ExtPrice, ExtChangePct: ev.Quote.ExtChangePct, Session: ev.Quote.Session})
		}
		return
	}
	if ev.Kind != "" && ev.Kind != "bars" {
		return
	}
	u := live.Update{Bars: ev.Bars, Poll: ev.Poll, Source: ev.Source, Gap: ev.Gap}
	switch ev.State {
	case "streaming":
		u.State = live.Streaming
	case "polling":
		u.State = live.Polling
	default:
		u.State = live.Connecting
	}
	if len(u.Bars) == 0 {
		u.Bars, u.Poll, u.Source = nil, false, ""
	} else if ev.Gap {
		// Bars after a gap are the stream's last few: the chart takes them as a poll's, which fills up to
		// four bars it missed and loads the chart again when more are missing.
		u.Poll = true
	}
	key := liveKey{ev.Symbol, ev.Provider, ev.TF, ev.Eth}
	l := &c.live
	l.mu.Lock()
	e := l.entries[key]
	if e == nil {
		l.mu.Unlock()
		return // of a chart that has gone
	}
	if e.own != nil {
		// The page feeds the stream itself. When it has asked the hub for it again, the hub's state decides:
		// a hub that streams it, or polls what the page could only poll as well, has the chart back.
		plan := live.PlanFor(key.symbol, key.provider, key.tf)
		back := u.State == live.Streaming || u.State == live.Polling && (plan.Kind != live.Socket || c.Dial == nil)
		switch {
		case !e.probe:
		case back:
			stop := e.stop
			e.own, e.stop, e.probe = nil, nil, false
			l.mu.Unlock()
			stop()
			l.deliver(e, 0, u)
			return
		case u.State == live.Polling:
			e.probe, l.dirty = false, true
			l.mu.Unlock()
			l.kick(c)
			return
		}
		l.mu.Unlock()
		return
	}
	l.mu.Unlock()
	l.deliver(e, 0, u)
	// The hub polls a symbol that has a stream: its host can't reach the stream's source. The page can try.
	if u.State == live.Polling {
		l.dial(c, key, false)
	}
}

// LiveSubscriptions is the streams the page has asked the server for or will, as "symbol tf provider",
// sorted; the streams on the page's own feeds aren't among them, unless the hub is asked for one again. For tests and the page's diagnostics.
func (c *Client) LiveSubscriptions() []string {
	l := &c.live
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for key, e := range l.entries {
		if e.own == nil || e.probe {
			out = append(out, key.symbol+" "+key.tf+" "+key.provider)
		}
	}
	slices.Sort(out)
	return out
}
