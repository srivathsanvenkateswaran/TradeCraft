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
// symbol that has a stream. Such a symbol leaves the page's subscriptions, so nothing is polled twice, and
// stays on the page's own socket until its last chart is gone.
//
// Lock order: pageLive.mu is a leaf. No callback of a feed is called with it held.

// liveRetry is how long the page waits before it sends its subscriptions again after a request that got
// no answer.
const liveRetry = 3 * time.Second

// liveKey names one stream as the server does.
type liveKey struct{ symbol, provider, tf string }

// pageLive is the page's subscriptions.
type pageLive struct {
	mu      sync.Mutex
	entries map[liveKey]*liveEntry
	open    bool // the event stream is open, and the server knows it by the client's id
	dirty   bool // the server's set may differ from entries
	posting bool // a goroutine is sending the set
	has     bool // the server has subscriptions of this stream
}

// liveEntry is one stream and the charts that follow it.
type liveEntry struct {
	key   liveKey
	feeds []*pageFeed
	state live.State // what the stream said last, for a chart that joins
	// own is the page's own feed, once the hub couldn't reach the stream's source: live.Start's, with the
	// browser's socket. stop ends it.
	own  shell.Feed
	stop context.CancelFunc
}

// pageFeed is one chart's part of a stream, as the shell's Feed.
type pageFeed struct {
	c    *Client
	e    *liveEntry
	out  func(live.Update)
	once sync.Once
	done chan struct{}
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

// join adds a chart to its stream, and asks the server for the stream when it is the first.
func (l *pageLive) join(c *Client, symbol, provider, tf string, out func(live.Update)) shell.Feed {
	key := liveKey{symbol, provider, tf}
	f := &pageFeed{c: c, out: out, done: make(chan struct{})}
	l.mu.Lock()
	if l.entries == nil {
		l.entries = map[liveKey]*liveEntry{}
	}
	e := l.entries[key]
	first := e == nil
	if first {
		e = &liveEntry{key: key}
		l.entries[key] = e
		l.dirty = true
	}
	f.e = e
	e.feeds = append(e.feeds, f)
	state := e.state // Connecting for a new stream, as a feed of the chart's own starts
	l.mu.Unlock()
	// A chart that joins a stream which is under way has just loaded its bars, and hears the stream's state
	// as it is.
	out(live.Update{State: state})
	if first {
		l.kick(c)
	}
	return f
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
		if e.own == nil {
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
		}
		subs := []sub{}
		for key, e := range l.entries {
			if e.own == nil {
				subs = append(subs, sub{key.symbol, key.provider, key.tf})
			}
		}
		if len(subs) == 0 && !l.has {
			l.mu.Unlock()
			continue // the server has nothing of this page's, and nothing is what it wants
		}
		l.mu.Unlock()
		slices.SortFunc(subs, func(a, b sub) int {
			return cmpStrings(a.Symbol, b.Symbol, a.TF, b.TF, a.Provider, b.Provider)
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
			return
		case errors.As(err, &refused) && refused.status >= 400 && refused.status < 500:
			// A server that has no hub (an older one behind the same address) or refuses the set: asking
			// again changes nothing. The charts keep themselves up to date.
			l.mu.Lock()
			keys := make([]liveKey, 0, len(l.entries))
			for key, e := range l.entries {
				if e.own == nil {
					keys = append(keys, key)
				}
			}
			l.mu.Unlock()
			for _, key := range keys {
				l.dial(c, key, true)
			}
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
	for key, e := range l.entries {
		if e.own == nil && liveSource(live.PlanFor(key.symbol, key.provider, key.tf)) == source {
			keys = append(keys, key)
		}
	}
	l.mu.Unlock()
	for _, key := range keys {
		l.dial(c, key, false)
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
	deps := live.Deps{Dial: c.Dial, Candles: c.Candles, After: c.after, Now: c.Now}
	// Under the lock, so that an update of the hub's that comes now finds own set and is dropped. Start
	// only starts a goroutine: its first update waits for the lock in deliver.
	e.own = live.Start(ctx, key.symbol, key.tf, plan, deps, func(u live.Update) { l.deliver(e, true, u) })
	l.dirty = true // the stream leaves the page's subscriptions
	l.mu.Unlock()
	l.kick(c)
}

// deliver hands u to the charts of e: the hub's updates until the page has a feed of its own for the
// stream, and that feed's from then on.
func (l *pageLive) deliver(e *liveEntry, own bool, u live.Update) {
	l.mu.Lock()
	if (e.own != nil) != own || l.entries[e.key] != e {
		l.mu.Unlock()
		return
	}
	e.state = u.State
	feeds := slices.Clone(e.feeds)
	l.mu.Unlock()
	for _, f := range feeds {
		f.out(u)
	}
}

// LiveOpened tells the client that the page's event stream is open: at the start, and after every time it
// broke. The server ended the subscriptions of the stream before, so the page sends them again; each
// stream then begins with its state and its last bars, which fill what the page missed.
func (c *Client) LiveOpened() {
	l := &c.live
	l.mu.Lock()
	l.open, l.has = true, false
	l.dirty = true
	l.mu.Unlock()
	l.kick(c)
}

// LiveClosed tells the client that the page's event stream broke. The charts that the hub keeps up to
// date say Connecting until the next stream is open; those on the page's own socket go on.
func (c *Client) LiveClosed() {
	l := &c.live
	l.mu.Lock()
	l.open = false
	var feeds []*pageFeed
	for _, e := range l.entries {
		if e.own == nil {
			e.state = live.Connecting
			feeds = append(feeds, e.feeds...)
		}
	}
	l.mu.Unlock()
	for _, f := range feeds {
		f.out(live.Update{State: live.Connecting})
	}
}

// LiveEvent takes the data of one "live" event. Events must be given in the order they came, from one
// goroutine.
func (c *Client) LiveEvent(data []byte) {
	var ev struct {
		Symbol   string          `json:"symbol"`
		Provider string          `json:"provider"`
		TF       string          `json:"tf"`
		Kind     string          `json:"kind"`
		State    string          `json:"state"`
		Bars     []series.Candle `json:"bars"`
		Poll     bool            `json:"poll"`
		Source   string          `json:"source"`
		Gap      bool            `json:"gap"`
	}
	if json.Unmarshal(data, &ev) != nil || (ev.Kind != "" && ev.Kind != "bars") {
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
	key := liveKey{ev.Symbol, ev.Provider, ev.TF}
	l := &c.live
	l.mu.Lock()
	e := l.entries[key]
	l.mu.Unlock()
	if e == nil {
		return // of a chart that has gone
	}
	l.deliver(e, false, u)
	// The hub polls a symbol that has a stream: its host can't reach the stream's source. The page can try.
	if u.State == live.Polling {
		l.dial(c, key, false)
	}
}

// LiveSubscriptions is the streams the page has asked the server for or will, as "symbol tf provider",
// sorted; the streams on the page's own feeds aren't among them. For tests and the page's diagnostics.
func (c *Client) LiveSubscriptions() []string {
	l := &c.live
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for key, e := range l.entries {
		if e.own == nil {
			out = append(out, key.symbol+" "+key.tf+" "+key.provider)
		}
	}
	slices.Sort(out)
	return out
}
