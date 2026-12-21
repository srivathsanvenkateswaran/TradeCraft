// Package hub holds every upstream live stream once for the process that owns the data folder, and hands
// its updates to whoever subscribes: the desktop's charts, every open page, and later alerts and paper
// fills. A Binance symbol that Binance served is a stream on a combined connection (binance.go); everything
// else is polled once per symbol and interval, whatever the number of subscribers (poll.go).
//
// # Goroutines
//
// Each is counted in Hub.tasks, and all of them end after Close, or earlier when what they serve is gone:
//
//   - a pool's manager (binancePool.manage): from the pool's first stream until idleFor after its last. It dials.
//   - a connection's writer (binanceConn.run) and reader (binanceConn.read): while the connection is open.
//     The reader hands messages to the hub; the writer sends SUBSCRIBE, UNSUBSCRIBE and pings, paced.
//   - a poller (poller.run): while a subscription of its symbol and interval is Polling.
//   - a repair (Hub.repair): one request for the last bars after a stream opened, at most one per
//     subscription at a time.
//   - a subscriber's delivery (subscriber.drain): only while updates wait for it. It is the only goroutine
//     that calls a subscriber's function, so a subscriber that blocks holds up nobody but itself.
//
// # Locks, in the order they are taken
//
//	Hub.mu → binancePool.mu → (nothing)
//	Hub.mu → subscriber.mu → (nothing)
//	tasks.mu and dialBudget.mu are taken alone, under any of the above.
//
// None of them is held while the hub dials, reads or writes a socket, asks for bars, or calls a
// subscriber. A pool tells the hub of a change without its lock (poolSub.changed), and the hub then asks
// the pool what the state is, with Hub.mu held: so a pool never calls into the hub with binancePool.mu held.
package hub

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// Sub names one live stream as a subscriber wants it.
type Sub struct {
	Symbol, TF string
	// Provider is the source that served the subscriber's load (series.Chart.Provider), which live.PlanFor
	// goes by: a BINANCE symbol that another source served is polled, not streamed, so bars that stand in
	// for Binance's never get Binance's stream. Charts pass theirs; alerts and paper pass that of their own
	// load.
	Provider string
	Kind     string // "bars" (klines or polled bars), also when empty; "trades" (stage 8) has no upstream yet
	// Extended is for a chart loaded with the pre- and post-market sessions (series.WithExtended): its last
	// bars are asked for with them, apart from those of a chart of the same symbol and interval without.
	Extended bool
}

// Update is what a subscriber gets.
type Update struct {
	Sub   Sub
	Bars  []series.Candle // one for a stream's message, up to five for a poll; nil for a change of State only
	State live.State
	// Poll is whether Bars are the last bars a source answered with rather than a stream's message: every
	// poll while Polling, and the one made each time a stream opens.
	Poll bool
	// Source is the provider that answered a poll (series.Chart.Provider). It can be another than
	// Sub.Provider when the first source stopped answering: such bars are another source's, and may be
	// another instrument's.
	Source string
	Fresh  series.Freshness
	// Gap is set on the first update after the stream was down or the subscriber fell too far behind: what
	// it has from before may be missing bars, and the newest price it knows may be old.
	Gap bool
	// Quote is a "quote" subscription's price and the day's change (quote.go); nil for bars.
	Quote *providers.Quote
}

// Options is what a hub uses of the world outside it.
type Options struct {
	// Dial opens a socket; h has the headers of a source that wants its key there. nil: nothing is
	// streamed, and what would be is polled.
	Dial func(ctx context.Context, url string, h http.Header) (Conn, error)
	// Candles asks for the last bars, for a poll and for the repair after a stream opened. The hub puts the
	// priority of the subscribers it asks for on ctx (providers.WithPriority). nil: every request fails.
	Candles func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)
	Now     func() time.Time // time.Now when nil; a jump of it says the machine slept
	// Quotes is the last price and the day's change of symbols, for the quotes that aren't streamed
	// (providers.GetQuotes). nil: they are never polled.
	Quotes func(ctx context.Context, symbols []string) map[string]providers.Quote
	// Closes is where a streamed Binance quote's close before today comes from, shared with the polled
	// quotes' (providers.SharedDayCloses), so that a pair's close is asked for once a day. nil: a cache of the
	// hub's own over Candles, as the tests have it.
	Closes *providers.DayCloses
}

const (
	pollBars = 5 // the bars a poll asks for
	// mailbox is how many updates wait for a subscriber that doesn't return. More than that, and it is
	// taken for behind: what waits is dropped, and it gets the last bars again when it comes back.
	mailbox = 32
	// heldBars is how many bar times of a stream are kept for a subscriber while the request for the last
	// bars, which goes out before them, is under way.
	heldBars = 8
	// repairTries is how often the last bars are asked for after a stream opened, repairRetry apart, before
	// the subscribers are told Gap without them.
	repairTries = 3
	repairRetry = 2 * time.Second
	// seedRetry is how long a folder that has no days waits before they are asked for again (seedLocked).
	seedRetry = 5 * time.Second
	// silentAfter is how long an open stream may say nothing before its last bars are asked for, to see
	// whether the source traded meanwhile. It is longer than a minute, in which a 1m stream sends its closing
	// bar even without a trade, a little late at times. A symbol that didn't is asked again after twice as long each
	// time, up to silentMost. watchEvery is how often a stream's silence is looked at.
	silentAfter = 90 * time.Second
	silentMost  = 32 * time.Minute
	watchEvery  = 15 * time.Second
)

// Hub is the process's live streams. Its methods may be called from any goroutine.
type Hub struct {
	opts  Options
	ctx   context.Context
	stop  context.CancelFunc
	tasks tasks
	dials dialBudget

	mu      sync.Mutex
	closed  bool
	entries map[Sub]*entry
	pollers map[pollKey]*poller
	pools   map[string]*binancePool // by the hosts they dial
	seq     uint64
	quotes  quoteBatch // the quotes that are polled (quote.go)
	// closes is the close before today of each streamed quote, which its day's change is from (quote.go).
	closes *providers.DayCloses
}

// entry is one Sub with its subscribers and what feeds it.
type entry struct {
	sub    Sub
	plan   live.Plan
	fresh  series.Freshness // a stream's
	subs   []*subscriber
	state  live.State
	epoch  uint64 // the pool's, of the stream's last start
	lastE  int64  // the event time of the stream's last message that was handed out
	dead   bool
	ctx    context.Context // done when the entry goes
	cancel context.CancelFunc

	pool      *binancePool
	unstream  func() // ends the pool's subscription
	poller    *poller
	repairing bool // a request for the last bars is under way
	// folder makes a chart of several days' bars of the stream's days (live.FoldsDays), seeded by each repair;
	// nil for another chart. Guarded by Hub.mu.
	folder *live.Folder
	// seeding is that seedLocked's request is under way, seededAt when it was last made.
	seeding  bool
	seededAt time.Time

	// The watch for a stream that is open and says nothing (watch). heard is when it last spoke or started,
	// looked when its last bars were last asked for because of its silence, and quiet how long it may be
	// silent before they are. last is the newest bar its subscribers were given. silent is that the source
	// showed trades the stream didn't report: the symbol is polled until the stream speaks twice within
	// silentAfter.
	heard, looked time.Time
	quiet         time.Duration
	last          series.Candle
	silent        bool

	// A quote's ticker that waits for the close before today (quote.go), and whether that is asked for.
	waiting *providers.Quote
	asking  bool
}

// subscriber is one Subscribe. Everything but the mailbox is guarded by Hub.mu.
type subscriber struct {
	h    *Hub
	e    *entry
	prio providers.Priority
	fn   func(Update)

	// repair is where the subscriber is with the last bars it gets each time its stream opens: none wanted,
	// wanted, or asked for by the request under way.
	repair   uint8
	held     []series.Candle // the stream's bars that came meanwhile, the newest of each time
	lastPoll []series.Candle // what the last poll handed it
	gap      bool            // its next update says Gap

	mu      sync.Mutex // the mailbox
	queue   []Update
	running bool // a goroutine is handing the queue out
	stopped bool
}

const (
	repairNone uint8 = iota
	repairWanted
	repairAsked
)

// New makes a hub. Nothing runs until the first Subscribe.
func New(o Options) *Hub {
	if o.Candles == nil {
		o.Candles = func(context.Context, string, string, int) (series.Chart, error) {
			return series.Chart{}, errors.New("the hub was given no source of bars")
		}
	}
	h := &Hub{opts: o, entries: map[Sub]*entry{}, pollers: map[pollKey]*poller{}, pools: map[string]*binancePool{}}
	h.closes = o.Closes
	if h.closes == nil {
		h.closes = &providers.DayCloses{Load: o.Candles}
	}
	h.ctx, h.stop = context.WithCancel(context.Background())
	h.tasks.idle = make(chan struct{})
	return h
}

func (h *Hub) now() time.Time {
	if h.opts.Now != nil {
		return h.opts.Now()
	}
	return time.Now()
}

// Subscription is one subscriber's hold on a stream.
type Subscription struct {
	s    *subscriber
	once sync.Once
}

// Subscribe has fn called with each update of s, at priority p when the source is short of requests, until
// Cancel. The first update says how the bars come: Connecting, then Streaming, for a stream; Polling for
// the rest. Each time a stream opens, the last five bars are asked for once and handed out as a poll before
// the stream's own, as a chart's feed does (live.Start).
//
// fn is called on a goroutine of the subscriber's own, one update at a time and in order. It may block: the
// hub and the other subscribers go on, and a subscriber that falls mailbox updates behind loses what waits
// and gets the last bars again, with Gap set.
func (h *Hub) Subscribe(s Sub, p providers.Priority, fn func(Update)) *Subscription {
	if s.Kind == "" {
		s.Kind = "bars"
	}
	sub := &subscriber{h: h, prio: p, fn: fn}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		sub.stopped = true
		return &Subscription{s: sub}
	}
	e := h.entries[s]
	if e == nil {
		e = h.addEntryLocked(s)
	}
	sub.e = e
	e.subs = append(e.subs, sub)
	h.postLocked(sub, Update{State: e.state})
	if s.Kind == QuoteKind {
		h.quoteJoinedLocked(sub)
		h.mu.Unlock()
		return &Subscription{s: sub}
	}
	switch e.state {
	case live.Streaming:
		sub.repair = repairWanted
		h.repairLocked(e)
	}
	h.mu.Unlock()
	return &Subscription{s: sub}
}

// Cancel ends the subscription and returns at once. A call of the subscriber's function that is under way
// may still finish; none is started later. With the last subscriber of a stream its upstream goes too: the
// stream is unsubscribed, the poller stops, and a connection that has carried nothing for idleFor is closed.
func (s *Subscription) Cancel() {
	s.once.Do(func() {
		sub := s.s
		h := sub.h
		sub.mu.Lock()
		sub.stopped, sub.queue = true, nil
		sub.mu.Unlock()
		e := sub.e
		if e == nil {
			return
		}
		h.mu.Lock()
		e.subs = slices.DeleteFunc(e.subs, func(x *subscriber) bool { return x == sub })
		if len(e.subs) == 0 && !e.dead {
			h.dropEntryLocked(e)
		}
		h.mu.Unlock()
	})
}

// SetPriority has the subscriber's requests made at p from now on.
func (s *Subscription) SetPriority(p providers.Priority) {
	h := s.s.h
	h.mu.Lock()
	s.s.prio = p
	h.mu.Unlock()
}

// Resync has the subscriber get the last bars again, with Gap set, as after a stream that was down: for a
// subscriber that dropped updates on its own side.
func (s *Subscription) Resync() {
	sub := s.s
	e := sub.e
	if e == nil {
		return
	}
	h := sub.h
	h.mu.Lock()
	defer h.mu.Unlock()
	if e.dead || !slices.Contains(e.subs, sub) {
		return
	}
	h.behindLocked(sub)
	h.repairLocked(e)
}

// Again has the subscriber get the last bars again, as one that has just joined does: it missed nothing, so
// no Gap is said, also when they don't come. A page asks it for a second chart of its own on a stream.
func (s *Subscription) Again() {
	sub := s.s
	e := sub.e
	if e == nil {
		return
	}
	h := sub.h
	h.mu.Lock()
	defer h.mu.Unlock()
	if e.dead || !slices.Contains(e.subs, sub) {
		return
	}
	sub.lastPoll = nil // a polled symbol: the next poll's bars, whatever the last one handed it
	if e.state == live.Streaming && sub.repair == repairNone {
		sub.repair = repairWanted
	}
	h.repairLocked(e)
}

// behindLocked marks a subscriber that missed updates: its next one says Gap, and brings the last bars (a
// stream's repair, or the next poll, which it gets whatever the last one handed it).
func (h *Hub) behindLocked(sub *subscriber) {
	sub.gap, sub.lastPoll = true, nil
	if sub.e.state == live.Streaming && sub.repair == repairNone {
		sub.repair = repairWanted
	}
}

// addEntryLocked makes the entry for s and starts what feeds it.
func (h *Hub) addEntryLocked(s Sub) *entry {
	e := &entry{sub: s, plan: live.PlanFor(s.Symbol, s.Provider, s.TF)}
	e.ctx, e.cancel = context.WithCancel(h.ctx)
	h.entries[s] = e
	if s.Kind == QuoteKind {
		h.addQuoteLocked(e)
		return e
	}
	if s.Kind != "bars" {
		// Trades are declared and carried, but nothing upstream sends them until stage 8.
		e.state = live.Connecting
		return e
	}
	if e.plan.Kind != live.Socket || h.opts.Dial == nil || !streamable(e.plan.Stream) {
		e.state = live.Polling
		h.attachLocked(e)
		return e
	}
	id, class := "binance", providers.Crypto
	if s.Provider == "Binance futures" {
		id, class = "binance-futures", providers.CryptoPerp
	}
	e.fresh = providers.BarsFreshness(id, class)
	if live.FoldsDays(s.TF) {
		e.folder = live.NewFolder(s.TF)
	}
	e.pool = h.poolLocked(id, e.plan.Hosts)
	stream := e.plan.Stream
	e.unstream, e.state, e.epoch = e.pool.join(stream, func(data []byte) { h.message(e, data) }, func() { h.streamChanged(e) })
	if e.state == live.Polling {
		h.attachLocked(e)
	}
	e.heard, e.quiet = h.now(), silentAfter
	if !h.tasks.Go(func() { h.watch(e) }) {
		return e // the hub is closing
	}
	return e
}

// watch looks every watchEvery at how long e's stream has been silent. A stream sends a bar when it traded
// and when the bar closes, so a symbol nobody trades is silent for most of an interval above 1m, and silence
// alone says nothing: after e.quiet of it the last bars are asked for once, at the lowest priority. When
// they show a trade the stream didn't report, the stream is taken for dead though its connection lives,
// and the symbol is polled (message ends that). When they don't, the symbol is a quiet one, and is asked
// about again after twice as long, up to silentMost.
func (h *Hub) watch(e *entry) {
	defer h.tasks.done()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-time.After(watchEvery):
		}
		h.mu.Lock()
		now := h.now()
		since := e.heard
		if e.looked.After(since) {
			since = e.looked
		}
		due := !e.dead && e.state == live.Streaming && !e.silent && !e.repairing && e.last.Time != 0 && now.Sub(since) >= e.quiet
		last, epoch := e.last, e.epoch
		h.mu.Unlock()
		if !due {
			continue
		}
		ctx, cancel := context.WithTimeout(providers.Fresh(providers.WithPriority(e.ctx, providers.PriorityBackfill)), pingWait)
		ch, err := h.opts.Candles(withSessions(ctx, e.sub.Extended), e.sub.Symbol, e.sub.TF, pollBars)
		cancel()
		h.mu.Lock()
		if e.dead || e.state != live.Streaming || e.epoch != epoch || e.last != last {
			h.mu.Unlock()
			continue // it spoke or started again meanwhile
		}
		e.looked = h.now()
		// Another source's bars, a stand-in's when this one doesn't answer, say nothing about the stream.
		own := err == nil && (e.sub.Provider == "" || ch.Provider == e.sub.Provider)
		if own && tradedSince(ch.Candles, last) {
			e.silent = true
			h.setStateLocked(e, live.Polling)
		} else {
			e.quiet = min(2*e.quiet, silentMost)
		}
		h.mu.Unlock()
	}
}

// tradedSince is whether bars show a trade after last, the newest bar a stream reported: a later bar with
// volume, or more volume in last's own. Bars without volume are what a source makes up for time without
// trades.
func tradedSince(bars []series.Candle, last series.Candle) bool {
	for _, b := range bars {
		if b.Time > last.Time && b.Volume > 0 || b.Time == last.Time && b.Volume > last.Volume {
			return true
		}
	}
	return false
}

// streamable is whether Binance takes a stream's name: its part before the "@" has letters, digits and "_"
// only, and isn't empty. Binance's own symbols with Chinese names or a date ("btcusdt_261225") are such.
// Any other name makes Binance refuse the whole SUBSCRIBE it is in and close the connection 5 s later, so
// a symbol that a page or a script made up is polled, and never reaches the connection the charts share.
func streamable(stream string) bool {
	name, _, ok := strings.Cut(stream, "@")
	if !ok || name == "" {
		return false
	}
	for _, r := range name {
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// poolLocked is the pool for hosts, made at its first stream.
func (h *Hub) poolLocked(name string, hosts []string) *binancePool {
	key := strings.Join(hosts, " ")
	p := h.pools[key]
	if p == nil {
		urls := make([]string, len(hosts))
		for i, host := range hosts {
			urls[i] = combined(host)
		}
		p = newBinancePool(h.ctx, name, urls, h)
		h.pools[key] = p
	}
	return p
}

// dropEntryLocked ends what feeds an entry without subscribers.
func (h *Hub) dropEntryLocked(e *entry) {
	e.dead = true
	e.cancel()
	if h.entries[e.sub] == e {
		delete(h.entries, e.sub)
	}
	if e.unstream != nil {
		e.unstream()
	}
	h.detachLocked(e)
}

// streamChanged is a pool's word that e's stream may have another state.
func (h *Hub) streamChanged(e *entry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e.dead {
		return
	}
	st, epoch := e.pool.state(e.plan.Stream)
	if st == e.state && epoch == e.epoch {
		return
	}
	if e.silent && st == live.Streaming && epoch == e.epoch {
		return // nothing changed: the stream is open, and polled for its silence
	}
	e.silent = false // a stream that starts again is trusted again
	// A stream that dropped and opened again between two looks is told as both.
	if st == live.Streaming && e.state == live.Streaming {
		h.setStateLocked(e, live.Connecting)
	}
	e.epoch = epoch
	h.setStateLocked(e, st)
}

// setStateLocked gives e a state and tells its subscribers.
func (h *Hub) setStateLocked(e *entry, st live.State) {
	if st == e.state {
		return
	}
	was := e.state
	e.state = st
	if st == live.Polling {
		h.attachLocked(e)
	} else {
		h.detachLocked(e)
	}
	for _, sub := range e.subs {
		// What waited for the stream's last bars is dropped with the stream: the next start, or the polls,
		// bring newer ones.
		sub.repair, sub.held, sub.lastPoll = repairNone, nil, nil
		if was == live.Streaming {
			sub.gap = true
		}
		if st == live.Streaming {
			sub.repair = repairWanted
		}
		h.postLocked(sub, Update{State: st})
	}
	if st == live.Streaming {
		e.lastE = 0
		e.heard = h.now()
		h.repairLocked(e)
	}
}

// message is one message of e's stream, on the goroutine that reads its connection.
func (h *Hub) message(e *entry, data []byte) {
	bar, ok := live.ParseKline(data)
	if !ok {
		return
	}
	at := eventTime(data)
	h.mu.Lock()
	defer h.mu.Unlock()
	if !e.dead {
		now := h.now()
		flows := now.Sub(e.heard) < silentAfter
		e.heard = now
		switch {
		case e.silent && flows:
			// Twice within a minute: the stream is back, and starts with its last bars as any start does.
			e.silent, e.quiet = false, silentAfter
			h.setStateLocked(e, live.Streaming)
		case flows:
			e.quiet = silentAfter
		}
	}
	if e.dead || e.state != live.Streaming {
		// Before the SUBSCRIBE's answer, or after the stream's end: the state says what the subscribers get.
		return
	}
	// While one connection takes over from another both send the stream: the older message is left out, before
	// it can reach the folder.
	if at != 0 {
		if at < e.lastE {
			return
		}
		e.lastE = at
	}
	if e.folder != nil {
		// A day of a chart of several days: the bar it is in. Before the folder has the bar's days it is left
		// out, the repair's bars being newer, and the days are asked for again.
		if bar, ok = e.folder.Fold(bar); !ok {
			h.seedLocked(e)
			return
		}
	}
	if bar.Time >= e.last.Time {
		e.last = bar
	}
	for _, sub := range e.subs {
		if sub.repair != repairNone {
			sub.held = hold(sub.held, bar)
			continue
		}
		h.postLocked(sub, Update{Bars: []series.Candle{bar}, State: live.Streaming})
	}
}

// hold keeps bar in held, in place of one of its time, and no more than heldBars times.
func hold(held []series.Candle, bar series.Candle) []series.Candle {
	for i := range held {
		if held[i].Time == bar.Time {
			held[i] = bar
			return held
		}
	}
	held = append(held, bar)
	if len(held) > heldBars {
		held = held[len(held)-heldBars:]
	}
	return held
}

// repairLocked starts the request for the last bars that the subscribers of a stream that has just opened
// wait for, unless one is under way: that one's answer may be from before they joined, so they get the next.
func (h *Hub) repairLocked(e *entry) {
	if e.sub.Kind == QuoteKind {
		return // a quote has no last bars: its next message or poll is the newest
	}
	if e.repairing || e.dead || e.state != live.Streaming {
		return
	}
	prio, any := providers.PriorityBackfill, false
	for _, sub := range e.subs {
		if sub.repair == repairWanted {
			sub.repair, any = repairAsked, true
			prio = min(prio, sub.prio)
		}
	}
	if !any {
		return
	}
	e.repairing = true
	// A subscriber with a chart on screen asks at the live polls' priority, as its feed did.
	prio = max(prio, providers.PriorityLive)
	if !h.tasks.Go(func() { h.repair(e, prio) }) {
		e.repairing = false
	}
}

// repair asks for the last bars and hands them to the subscribers that waited, before the stream's bars
// that came meanwhile: the bar that was forming when the stream dropped gets its close, and bars missed
// meanwhile show as a gap. The request goes past the providers' cache, whose answer may be from before
// the drop. One that fails or has no bars is tried again, repairTries times in all; then the subscribers
// that missed something are told Gap without bars, and load their charts again.
func (h *Hub) repair(e *entry, prio providers.Priority) {
	defer h.tasks.done()
	var ch series.Chart
	var err error
	for try := 1; ; try++ {
		ctx, cancel := context.WithTimeout(providers.Fresh(providers.WithPriority(e.ctx, prio)), pingWait)
		ch, err = h.opts.Candles(withSessions(ctx, e.sub.Extended), e.sub.Symbol, e.sub.TF, pollBars)
		cancel()
		if err == nil && len(ch.Candles) > 0 || try >= repairTries {
			break
		}
		select {
		case <-e.ctx.Done():
		case <-time.After(repairRetry):
		}
		h.mu.Lock()
		over := e.dead || e.state != live.Streaming
		h.mu.Unlock()
		if over {
			break // the stream dropped meanwhile: its next start asks again
		}
	}
	var days series.Chart
	var daysErr error = errNoFolder
	if e.folder != nil {
		ctx, cancel := context.WithTimeout(providers.Fresh(providers.WithPriority(e.ctx, prio)), pingWait)
		days, daysErr = h.opts.Candles(withSessions(ctx, e.sub.Extended), e.sub.Symbol, "1D", live.SeedDays(e.sub.TF))
		cancel()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	e.repairing = false
	if e.dead {
		return
	}
	if e.folder != nil {
		e.folder = live.NewFolder(e.sub.TF)
		if daysErr == nil {
			e.folder.Seed(days.Candles)
		}
	}
	if n := len(ch.Candles); err == nil && n > 0 && ch.Candles[n-1].Time >= e.last.Time && e.state == live.Streaming {
		e.last = ch.Candles[n-1]
	}
	for _, sub := range e.subs {
		if sub.repair != repairAsked {
			continue
		}
		sub.repair = repairNone
		held := sub.held
		sub.held = nil
		if e.state != live.Streaming {
			continue
		}
		switch {
		case err == nil && len(ch.Candles) > 0:
			h.postLocked(sub, Update{Bars: slices.Clone(ch.Candles), State: live.Streaming, Poll: true, Source: ch.Provider, Fresh: ch.Freshness})
		case sub.gap:
			h.postLocked(sub, Update{State: live.Streaming})
		}
		slices.SortFunc(held, func(a, b series.Candle) int { return int(a.Time - b.Time) })
		for _, bar := range held {
			h.postLocked(sub, Update{Bars: []series.Candle{bar}, State: live.Streaming})
		}
	}
	h.repairLocked(e)
}

// seedLocked asks again for the days of e's folder, which a repair couldn't have: at most once every seedRetry,
// and not while a repair or another ask is under way, so a failed seed doesn't leave the bar still until the
// stream reconnects.
func (h *Hub) seedLocked(e *entry) {
	if e.seeding || e.repairing || h.now().Sub(e.seededAt) < seedRetry {
		return
	}
	e.seeding, e.seededAt = true, h.now()
	folder := e.folder
	go func() {
		ctx, cancel := context.WithTimeout(providers.Fresh(providers.WithPriority(e.ctx, providers.PriorityLive)), pingWait)
		days, err := h.opts.Candles(withSessions(ctx, e.sub.Extended), e.sub.Symbol, "1D", live.SeedDays(e.sub.TF))
		cancel()
		h.mu.Lock()
		defer h.mu.Unlock()
		e.seeding = false
		if err == nil && !e.dead && e.folder == folder && !folder.Seeded() {
			folder.Seed(days.Candles)
		}
	}()
}

// errNoFolder is the days' error of a repair for a chart that doesn't fold them.
var errNoFolder = errors.New("no folder")

// postLocked puts u in sub's mailbox and starts its delivery unless it runs. The update's Sub, a stream's
// freshness and the subscriber's Gap are filled in here.
func (h *Hub) postLocked(sub *subscriber, u Update) {
	e := sub.e
	u.Sub = e.sub
	if !u.Poll && u.State == live.Streaming {
		u.Fresh = e.fresh
	}
	if sub.gap && (len(u.Bars) > 0 || u.State == live.Streaming && sub.repair == repairNone) {
		u.Gap, sub.gap = true, false
	}
	sub.mu.Lock()
	if sub.stopped {
		sub.mu.Unlock()
		return
	}
	if len(sub.queue) >= mailbox {
		// It doesn't return: what waits is dropped but the state, and it gets the last bars again.
		sub.queue = append(sub.queue[:0], Update{Sub: e.sub, State: e.state})
		sub.mu.Unlock()
		h.behindLocked(sub)
		h.repairLocked(e)
		return
	}
	sub.queue = coalesce(sub.queue, u)
	start := !sub.running
	if start {
		sub.running = true
	}
	sub.mu.Unlock()
	if start && !h.tasks.Go(sub.drain) {
		sub.mu.Lock()
		sub.running = false
		sub.mu.Unlock()
	}
}

// coalesce appends u to q, or puts it in place of the last one when that has the same bars in the same
// state: both a stream's bar of one time, or both polls that start at the same bar, the later with no fewer
// (the shell's addUpdate). Only the newest price of a bar counts. An update that says Gap keeps saying it.
func coalesce(q []Update, u Update) []Update { return Coalesce(q, u) }

// Coalesce is how a queue of one stream's updates takes the next: see coalesce. The server's queue for a
// page that reads slowly uses it too.
func Coalesce(q []Update, u Update) []Update {
	if n := len(q); n > 0 {
		last := q[n-1]
		if last.Quote != nil && u.Quote != nil && last.State == u.State { // only the newest quote counts
			u.Gap = u.Gap || last.Gap
			q[n-1] = u
			return q
		}
		same := last.Poll == u.Poll && last.State == u.State && len(last.Bars) > 0 && len(u.Bars) > 0 && last.Bars[0].Time == u.Bars[0].Time
		if same && (u.Poll && len(u.Bars) >= len(last.Bars) || !u.Poll && len(last.Bars) == 1 && len(u.Bars) == 1) {
			u.Gap = u.Gap || last.Gap
			q[n-1] = u
			return q
		}
	}
	return append(q, u)
}

// drain hands the subscriber's mailbox out and ends when it is empty.
func (s *subscriber) drain() {
	defer s.h.tasks.done()
	for {
		s.mu.Lock()
		if s.stopped || len(s.queue) == 0 {
			s.running = false
			s.mu.Unlock()
			return
		}
		u := s.queue[0]
		s.queue = s.queue[1:]
		if len(s.queue) == 0 {
			s.queue = nil
		}
		s.mu.Unlock()
		s.fn(u)
	}
}

// Reachable is false while a source's upstream can't be reached from this host: "binance" while no host
// of its spot streams opens (binance.com from a US address), "binance-futures" likewise. A source the hub
// doesn't stream, or hasn't tried, is reachable.
func (h *Hub) Reachable(source string) bool {
	h.mu.Lock()
	pools := make([]*binancePool, 0, len(h.pools))
	for _, p := range h.pools {
		if p.name == source {
			pools = append(pools, p)
		}
	}
	h.mu.Unlock()
	for _, p := range pools {
		if !p.reachable() {
			return false
		}
	}
	return true
}

// Stats is what the hub holds, for /api/health and the tests.
type Stats struct {
	Subscribers int                  `json:"subscribers"`
	Streams     int                  `json:"streams"` // upstream streams and pollers together: one per symbol, interval and source
	Polled      int                  `json:"polled"`  // symbols and intervals that are polled
	Sockets     map[string]poolStats `json:"sockets"` // by source
}

// Stats counts the hub's subscribers and upstreams.
func (h *Hub) Stats() Stats {
	h.mu.Lock()
	st := Stats{Streams: len(h.entries), Polled: len(h.pollers), Sockets: map[string]poolStats{}}
	for _, e := range h.entries {
		st.Subscribers += len(e.subs)
	}
	pools := make([]*binancePool, 0, len(h.pools))
	for _, p := range h.pools {
		pools = append(pools, p)
	}
	h.mu.Unlock()
	for _, p := range pools {
		ps := p.stats()
		st.Sockets[p.name] = ps
	}
	return st
}

// Close ends every subscription, stream, poller and connection, and returns at once: it waits for no
// socket and no request. Done says when the hub's goroutines have ended. A Subscribe after it gets nothing.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	entries := h.entries
	h.entries = map[Sub]*entry{}
	for _, e := range entries {
		for _, sub := range e.subs {
			sub.mu.Lock()
			sub.stopped, sub.queue = true, nil
			sub.mu.Unlock()
		}
		e.subs = nil
		h.dropEntryLocked(e)
	}
	pools := make([]*binancePool, 0, len(h.pools))
	for _, p := range h.pools {
		pools = append(pools, p)
	}
	h.mu.Unlock()
	h.stop()
	for _, p := range pools {
		p.closeNow()
	}
	h.tasks.close()
}

// Done is closed once Close was called and every goroutine of the hub has ended.
func (h *Hub) Done() <-chan struct{} { return h.tasks.idle }

// Tasks is how many goroutines the hub has now.
func (h *Hub) Tasks() int {
	h.tasks.mu.Lock()
	defer h.tasks.mu.Unlock()
	return h.tasks.n
}

// tasks counts the hub's goroutines, so that Done can say when the last has ended and none starts after
// Close.
type tasks struct {
	mu     sync.Mutex
	n      int
	closed bool
	idle   chan struct{}
}

// Go runs f on a goroutine unless the hub is closed. f calls done when it ends.
func (t *tasks) Go(f func()) bool {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return false
	}
	t.n++
	t.mu.Unlock()
	go f()
	return true
}

func (t *tasks) done() {
	t.mu.Lock()
	t.n--
	end := t.closed && t.n == 0
	t.mu.Unlock()
	if end {
		close(t.idle)
	}
}

func (t *tasks) close() {
	t.mu.Lock()
	was := t.closed
	t.closed = true
	end := !was && t.n == 0
	t.mu.Unlock()
	if end {
		close(t.idle)
	}
}
