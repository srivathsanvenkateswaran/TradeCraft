package alerts

import (
	"cmp"
	"context"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/hub"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
	"tradecraft/internal/state"
)

// Feed is what the alerts subscribe their symbols with: the hub (UseHub), or a test's stand-in. fn is called
// with one update at a time for each subscription; cancel ends it.
type Feed interface {
	Subscribe(s hub.Sub, p providers.Priority, fn func(hub.Update)) (cancel func())
}

type hubFeed struct{ h *hub.Hub }

func (f hubFeed) Subscribe(s hub.Sub, p providers.Priority, fn func(hub.Update)) func() {
	return f.h.Subscribe(s, p, fn).Cancel
}

// UseHub subscribes every active alert's symbols and interval to h and checks a symbol's alerts on each
// update for it. Adding, changing, pausing or removing an alert, or a watchlist edit, moves the
// subscriptions. The app uses it instead of Start; Start and POST /api/alerts/check stay (public API, docs/api.md).
func (m *Manager) UseHub(h *hub.Hub) { m.UseFeed(hubFeed{h}) }

// UseFeed is UseHub on any feed. A feed given before is let go of first. Stop ends it.
func (m *Manager) UseFeed(f Feed) {
	m.stopFeed()
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.feed, m.feedCtx, m.feedCancel, m.stopped = f, ctx, cancel, false
	m.mu.Unlock()
	m.watchState()
	m.moved()
	m.loops.Add(1)
	go m.earningsLoop(ctx)
}

// streamState is what the checks as prices arrive keep in the Manager.
type streamState struct {
	feed       Feed // nil when no feed is in use
	feedCtx    context.Context
	feedCancel context.CancelFunc
	stopped    bool               // with m.mu: Stop was called, and no check starts
	streams    map[string]*stream // by symbol|tf, with m.mu
	index      map[string][]member
	unwatch    func() // the state's subscription, for watchlist edits
	watching   *state.Store
	moveMu     sync.Mutex     // one moved at a time
	opening    sync.WaitGroup // streams being loaded and subscribed
	busy       sync.WaitGroup // checks under way; Add only with m.mu held and stopped false
	loops      sync.WaitGroup // the earnings loop
	judged     atomic.Int64   // how often an alert's conditions were worked out on a stream, for the tests
	dirty      bool           // with m.mu: a check changed an alert that isn't written yet
	flushAt    *time.Timer
	gen        uint64           // with m.mu: one more at each Stop and Load, so that what was under way writes nothing
	afterJudge func(key string) // the tests'
	loadSlots  chan struct{}    // the windows being loaded as streams open, maxLoads at most
	capped     map[string]bool  // with m.mu: the watchlist alerts whose list was cut to MaxListSymbols, logged
	hookCtx    context.Context
	hookCancel context.CancelFunc
	refs       map[string]priceRef // with m.mu: the last price each ticked alert saw, by refKey
}

// member is an alert that checks a stream's symbol: list is the watchlist it does so for, "" for none.
type member struct {
	a     *backtest.Object
	list  string
	needs Needs
}

// stream is one symbol and interval that alerts check: its subscription and the window of its last bars.
type stream struct {
	key, symbol, tf string
	mu              sync.Mutex                      // one check of the stream at a time; taken before m.mu
	win             *window                         // with mu; nil until the first load answered
	provider        string                          // with mu: the source the window was loaded from
	companion       atomic.Bool                     // an alert of another symbol compares with this one
	snap            atomic.Pointer[[]series.Candle] // a copy of the window for those alerts, after each update

	// With m.mu:
	cancel func()
	dead   bool
	want   int  // the bars its alerts need
	reload bool // the next update loads the window again: an alert that needs more bars joined
}

// window is the last bars of one symbol and interval, fetched once at subscribe, after a Gap and at the
// engine's start, and advanced from each update, so an update asks nothing upstream.
type window struct {
	k     kept
	fresh series.Freshness
	ver   uint64 // one more for each update applied
}

// apply adds u's bars to w and gives the bars to check on. reload says that w can't be advanced from u (a Gap,
// or bars from another source) and needs loading again, after which u is applied once more.
func (w *window) apply(u hub.Update) (bars []series.Candle, reload bool) {
	if u.Gap || len(w.k.bars) == 0 {
		return nil, true
	}
	for _, b := range u.Bars {
		last := w.k.bars[len(w.k.bars)-1]
		switch {
		case b.Time == last.Time:
			w.k.bars[len(w.k.bars)-1] = b
		case b.Time > last.Time:
			w.k.bars = append(w.k.bars, b)
		default:
			if j, found := slices.BinarySearchFunc(w.k.bars, b.Time, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) }); found {
				w.k.bars[j] = b
			}
		}
	}
	w.ver++
	return w.k.bars, false
}

// maxMissedAge is how old a bar missed while the app was down or the alert unchecked can be and still fire.
const maxMissedAge = 24 * time.Hour

// maxLoads is how many streams load their windows at once when they open.
const maxLoads = 4

// MaxListSymbols is how many of a watchlist's symbols a watchlist alert checks.
const MaxListSymbols = 500

// flushEvery is how long a check's change that fired nothing (the bar an alert was checked to, its error) waits
// to be written: what fires is written at once. A crash loses no fire by it, only some checking already done.
const flushEvery = 5 * time.Second

// watchState has a watchlist edit move the subscriptions.
func (m *Manager) watchState() {
	m.mu.Lock()
	st, feed := m.state, m.feed
	if st == m.watching && m.unwatch != nil || feed == nil || st == nil {
		m.mu.Unlock()
		return
	}
	old := m.unwatch
	m.watching = st
	m.mu.Unlock()
	if old != nil {
		old()
	}
	un := st.Subscribe(func(c state.Change) {
		if slices.Contains(c.Keys, "watchlists") {
			m.moved()
		}
	})
	m.mu.Lock()
	m.unwatch = un
	m.mu.Unlock()
}

// lists is the watchlists as they are now, by name.
func (m *Manager) lists() map[string][]string {
	out := map[string][]string{}
	v := m.watchlists()
	o, ok := v.(*backtest.Object)
	if !ok {
		return out
	}
	for _, name := range o.Keys() {
		list, _ := backtest.Prop(o, name).([]any)
		var syms []string
		for _, s := range list {
			if str, ok := s.(string); ok {
				syms = append(syms, str)
			}
		}
		out[name] = state.Symbols(syms)
	}
	return out
}

// moved subscribes the symbols and intervals that the active alerts check and cancels those they no longer
// do. Call it without m.mu, after an alert or a watchlist changed.
func (m *Manager) moved() {
	m.moveMu.Lock()
	defer m.moveMu.Unlock()
	m.mu.Lock()
	has := m.feed != nil
	m.mu.Unlock()
	if !has {
		return
	}
	lists := m.lists()
	now := m.now()
	m.mu.Lock()
	if m.feed == nil {
		m.mu.Unlock()
		return
	}
	index := map[string][]member{}
	want := map[string]int{}
	companions := map[string]bool{}
	for _, a := range m.alerts {
		if !backtest.Truthy(backtest.Prop(a, "active")) || isEarnings(a) {
			continue // checkEarnings has an earnings alert, on the reports and not on bars
		}
		tf := backtest.String(backtest.Prop(a, "tf"))
		if tf == "" {
			continue
		}
		for _, sym := range compareSymbols(a) {
			k := sym + "|" + tf
			companions[k] = true
			want[k] = max(want[k], MinBars)
		}
		list := ""
		symbols := []string{backtest.String(backtest.Prop(a, "symbol"))}
		if w := backtest.Prop(a, "watchlist"); backtest.Truthy(w) {
			list = backtest.String(w)
			symbols = lists[list]
			if len(symbols) > MaxListSymbols {
				symbols = symbols[:MaxListSymbols]
				if id := backtest.String(backtest.Prop(a, "id")); !m.capped[id] {
					if m.capped == nil {
						m.capped = map[string]bool{}
					}
					m.capped[id] = true
					log.Printf("an alert on the watchlist %q checks its first %d symbols: each is a live stream or a poll of the app's", list, MaxListSymbols)
				}
			}
			if by, ok := backtest.Prop(a, "checkedToBySymbol").(*backtest.Object); ok && m.state != nil { // a symbol out of the list is checked from when it comes back
				for _, s := range by.Keys() {
					if !slices.Contains(symbols, s) {
						by.Delete(s)
						m.dirtyLocked()
					}
				}
			}
		}
		for _, symbol := range symbols {
			if symbol == "" {
				continue
			}
			k := symbol + "|" + tf
			n := NeedsOf(backtest.Prop(a, "indicators"), ConditionsOf(a), symbol, tf)
			index[k] = append(index[k], member{a: a, list: list, needs: n})
			want[k] = max(want[k], n.Load(now), MinBars)
		}
	}
	if m.streams == nil {
		m.streams = map[string]*stream{}
	}
	var gone []func()
	for k, st := range m.streams {
		if index[k] == nil && !companions[k] {
			st.dead = true
			delete(m.streams, k)
			if st.cancel != nil {
				gone = append(gone, st.cancel)
			}
		}
	}
	feed, ctx := m.feed, m.feedCtx
	keys := make([]string, 0, len(index)+len(companions))
	for k := range index {
		keys = append(keys, k)
	}
	for k := range companions {
		if index[k] == nil {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		st := m.streams[k]
		if st == nil {
			symbol, tf, _ := cutKey(k)
			st = &stream{key: k, symbol: symbol, tf: tf, want: want[k]}
			st.companion.Store(companions[k])
			m.streams[k] = st
			m.opening.Add(1)
			go m.open(ctx, feed, st)
			continue
		}
		if want[k] > st.want {
			st.want, st.reload = want[k], true
		}
		st.companion.Store(companions[k])
	}
	m.index = index
	keep := map[string]bool{}
	for k, members := range index {
		symbol, _, _ := cutKey(k)
		for _, mb := range members {
			keep[refKey(mb.a, symbol)] = true
		}
	}
	m.forgetRefs(keep)
	m.mu.Unlock()
	for _, cancel := range gone {
		cancel()
	}
}

func cutKey(k string) (symbol, tf string, ok bool) {
	for i := len(k) - 1; i >= 0; i-- {
		if k[i] == '|' {
			return k[:i], k[i+1:], true
		}
	}
	return k, "", false
}

// open loads st's window, subscribes it, and checks its alerts on the bars after what each was checked to: at
// the engine's start, those are the bars that closed while it was down.
func (m *Manager) open(ctx context.Context, feed Feed, st *stream) {
	defer m.opening.Done()
	st.mu.Lock()
	defer st.mu.Unlock()
	m.mu.Lock()
	want := st.want
	m.mu.Unlock()
	// A few loads at a time, so that a long watchlist doesn't ask its source for every symbol at once.
	select {
	case m.loadSlots <- struct{}{}:
	case <-ctx.Done():
		return
	}
	if ctx.Err() != nil {
		<-m.loadSlots
		return // stopped before it began: a cancelled request would mark its source as unreachable
	}
	provider := m.load(ctx, st, want)
	<-m.loadSlots
	m.mu.Lock()
	if st.dead {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	cancel := feed.Subscribe(hub.Sub{Symbol: st.symbol, TF: st.tf, Provider: provider}, providers.PriorityAlerts, func(u hub.Update) { m.onUpdate(st, u) })
	m.mu.Lock()
	if st.dead {
		m.mu.Unlock()
		cancel()
		return
	}
	st.cancel = cancel
	m.mu.Unlock()
	if st.win != nil {
		m.checkStream(st, true) // the bars that closed while the app was down, or since the alert was made
	}
}

// load fetches st's window, and gives the source that answered. The caller holds st.mu.
func (m *Manager) load(ctx context.Context, st *stream, want int) (provider string) {
	c, err := m.candles(ctx, st.symbol, st.tf, want)
	if err != nil || len(c.Candles) < 3 {
		st.win = nil
		return ""
	}
	fresh := series.Freshness{}
	if st.win != nil {
		fresh = st.win.fresh
	}
	st.win = &window{k: kept{id: c.Symbol, bars: c.Candles, first: c.Reached, loaded: m.now()}, fresh: fresh}
	st.provider = c.Provider
	return c.Provider
}

// onUpdate advances st's window by u and checks st's alerts on it.
func (m *Manager) onUpdate(st *stream, u hub.Update) {
	if len(u.Bars) == 0 && !u.Gap {
		return // a change of state only
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	m.mu.Lock()
	if st.dead || m.stopped {
		m.mu.Unlock()
		return
	}
	m.busy.Add(1)
	defer m.busy.Done()
	reload, want, ctx := st.reload, st.want, m.feedCtx
	st.reload = false
	m.mu.Unlock()
	if len(u.Bars) == 0 {
		if st.win != nil {
			st.win.k.bars = nil // the next update with bars loads them
		}
		return
	}
	foreign := u.Poll && u.Source != "" && u.Source != st.provider // another source's bars, maybe another instrument's: load the window again
	catchUp := u.Gap || st.win == nil                              // the bars after a gap are ones missed
	if st.win == nil || foreign {
		reload = true
	} else if _, again := st.win.apply(u); again {
		reload = true
	}
	if foreign {
		m.mu.Lock()
		for _, mb := range m.index[st.key] {
			delete(m.refs, refKey(mb.a, st.symbol)) // another source's prices: the last one seen isn't compared with them
		}
		m.mu.Unlock()
	}
	if reload {
		m.load(ctx, st, want)
		if st.win == nil {
			return
		}
		u.Gap = false
		if !foreign || u.Source == st.provider {
			st.win.apply(u)
		}
	}
	st.win.fresh = u.Fresh
	st.win.k.trim(want)
	m.checkStream(st, catchUp)
}

// pick is the bar an alert fires on in a check, if any.
type pick struct {
	bar   series.Candle
	at    int // in the bars it was judged on; -1 for none
	short error
	err   error
}

// checkedTo is the time of the last closed bar that a was checked on for symbol, and whether there is one.
func checkedTo(a *backtest.Object, list bool, symbol string) (float64, bool) {
	var v any
	if list {
		v = backtest.Prop(backtest.Prop(a, "checkedToBySymbol"), symbol)
	} else {
		v = backtest.Prop(a, "checkedTo")
	}
	f, ok := v.(float64)
	return f, ok
}

// lastFired is the time of the bar a last fired on for symbol, and whether there is one.
func lastFired(a *backtest.Object, list bool, symbol string) (float64, bool) {
	var v any
	if list {
		v = backtest.Prop(backtest.Prop(a, "lastBars"), symbol)
	} else {
		v = backtest.Prop(a, "lastBar")
	}
	f, ok := v.(float64)
	return f, ok
}

// pickBar is the bar that a fires on among j's: the first after the one it was checked to (or the last alone,
// for an alert that has never been checked) that its conditions hold on and its trigger lets it fire on. The last
// bar is forming, and Once Per Bar Close doesn't look at it. A bar it has fired on before is passed over, so
// that bars checked again after a crash or a gap fire nothing twice. It only reads a.
func pickBar(a *backtest.Object, j *judging, list bool, symbol string, now time.Time, catchUp bool) (p pick) {
	p.at = -1
	if j.err != nil {
		p.err = j.err
		return p
	}
	trigger := backtest.String(backtest.Prop(a, "trigger"))
	bars := j.bars
	last := len(bars) - 1
	hi := last
	if trigger == "oncePerBarClose" {
		hi = last - 1
	}
	if hi < 0 {
		return p
	}
	if list {
		if trigger == "once" && backtest.IsObject(backtest.Prop(a, "lastBars")) && backtest.Prop(a, "lastBars").(*backtest.Object).Has(symbol) {
			return p
		}
	} else if !backtest.Truthy(backtest.Prop(a, "active")) {
		return p
	}
	if trigger == TriggerOncePerMinute && minuteHeld(a, now) {
		return p
	}
	lo := hi
	if to, ok := checkedTo(a, list, symbol); ok {
		lo, _ = slices.BinarySearchFunc(bars, int64(to)+1, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
	}
	// Bars checked again after the app was down, or a stream was, count only when they closed within
	// maxMissedAge, as TradingView fires nothing older. The last closed bar always counts: Once Per Bar Close
	// fires on it, however late the next bar's first trade comes (a holiday Monday, a month whose 1st is a
	// weekend). In normal running nothing is cut.
	if catchUp {
		cutoff := now.Add(-maxMissedAge)
		for lo >= 0 && lo < last-1 && closedAt(symbol, j.tf, bars, lo).Before(cutoff) {
			lo++
		}
	}
	floor, fired := lastFired(a, list, symbol)
	for i := max(lo, 0); i <= hi; i++ {
		t := float64(bars[i].Time)
		if fired && trigger != "once" && (t < floor || t == floor && !(trigger == TriggerOncePerMinute && i == last)) {
			continue
		}
		ok, short, err := j.at(i)
		if err != nil {
			p.err = err
			return p
		}
		if short != nil && p.short == nil {
			p.short = short
		}
		if ok {
			p.at, p.bar = i, bars[i]
			return p
		}
	}
	return p
}

// checkStream checks st's alerts on its window: each on the bars after what it was checked to. The conditions
// are worked out on copies without m.mu, and again with it for an alert that was edited meanwhile. The caller
// holds st.mu.
func (m *Manager) checkStream(st *stream, catchUp bool) {
	w := st.win
	if w == nil || len(w.k.bars) < 2 {
		return
	}
	if st.companion.Load() {
		c := slices.Clone(w.k.bars)
		st.snap.Store(&c)
	}
	now := m.now()
	m.mu.Lock()
	members, ctx := m.index[st.key], m.feedCtx
	retired := false
	for _, mb := range members {
		if !stillOn(mb.a, mb.list, st) {
			continue
		}
		if m.retireLocked(mb.a, now) {
			retired = true
		} else if mb.list == "" && m.followDrawingsLocked(mb.a) {
			m.dirtyLocked()
		}
	}
	if retired {
		m.save()
	}
	edits := m.edits
	copies := make([]*backtest.Object, len(members))
	ticks := make([]bool, len(members))
	for i, mb := range members {
		if ticks[i] = ticked(mb.a); !ticks[i] { // a ticked alert is worked out price by price, with m.mu, below
			copies[i] = mb.a.Clone()
		}
	}
	m.mu.Unlock()
	if retired {
		go m.moved()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	e := m.checkEnv(ctx, st.symbol, st.tf, m.companionBars(st.tf))
	picks := make([]pick, len(members))
	for i, a := range copies {
		m.judged.Add(1)
		if ticks[i] {
			continue
		}
		picks[i] = pickBar(a, prepare(a, &w.k, members[i].needs.Of(w.k.id), now, e.env()), members[i].list != "", st.symbol, now, catchUp)
	}
	e.offline = true
	if m.afterJudge != nil {
		m.afterJudge(st.key)
	}
	closed := float64(w.k.bars[len(w.k.bars)-2].Time)
	m.mu.Lock()
	released := false
	for i, mb := range members {
		a := mb.a
		if st.dead || !stillOn(a, mb.list, st) {
			continue
		}
		p := picks[i]
		switch {
		case ticked(a):
			p = m.tickPick(a, mb.list != "", st.symbol, st.tf, st.provider, w.k.bars, now, catchUp)
		case ticks[i] || m.edits != edits: // an edit came in, or fire let go of m.mu while a webhook was sent
			p = pickBar(a, prepare(a, &w.k, mb.needs.Of(w.k.id), now, e.env()), mb.list != "", st.symbol, now, catchUp)
		}
		changed := setCheckedTo(a, mb.list != "", st.symbol, closed)
		if p.at >= 0 && backtest.Prop(a, "trigger") == TriggerOncePerMinute && minuteHeld(a, m.now()) {
			p.at = -1 // another stream of the alert fired it while this one checked
		}
		var err error
		if p.at >= 0 {
			if mb.list != "" {
				last, ok := backtest.Prop(a, "lastBars").(*backtest.Object)
				if !ok {
					last = backtest.NewObject()
					a.Set("lastBars", last)
				}
				last.Set(st.symbol, float64(p.bar.Time))
				err = m.fireFresh(a, p.bar, st.symbol, w.fresh)
			} else {
				a.Set("lastBar", float64(p.bar.Time))
				err = m.fireFresh(a, p.bar, backtest.Prop(a, "symbol"), w.fresh)
				released = released || !backtest.Truthy(backtest.Prop(a, "active"))
			}
		}
		for _, e := range []error{p.err, err, p.short} {
			if e != nil && err == nil {
				err = e
			}
		}
		if setError(a, err) {
			changed = true
		}
		if changed {
			m.dirtyLocked()
		}
	}
	m.mu.Unlock()
	if released {
		go m.moved() // an Only Once alert that fired lets go of its symbol
	}
}

// stillOn is whether a still checks st's symbol and interval for list. Call with m.mu held.
func stillOn(a *backtest.Object, list string, st *stream) bool {
	l := ""
	if w := backtest.Prop(a, "watchlist"); backtest.Truthy(w) {
		l = backtest.String(w)
	}
	return backtest.Truthy(backtest.Prop(a, "active")) && backtest.String(backtest.Prop(a, "tf")) == st.tf &&
		l == list && (l != "" || backtest.String(backtest.Prop(a, "symbol")) == st.symbol)
}

// setCheckedTo records that a was checked to the bar at t for symbol, and reports whether that changed it.
func setCheckedTo(a *backtest.Object, list bool, symbol string, t float64) bool {
	if was, ok := checkedTo(a, list, symbol); ok && was == t {
		return false
	}
	if !list {
		a.Set("checkedTo", t)
		return true
	}
	by, ok := backtest.Prop(a, "checkedToBySymbol").(*backtest.Object)
	if !ok {
		by = backtest.NewObject()
		a.Set("checkedToBySymbol", by)
	}
	by.Set(symbol, t)
	return true
}

// setError gives a its error, or takes it off for nil, and reports whether that changed it.
func setError(a *backtest.Object, err error) bool {
	if err == nil {
		if !a.Has("error") {
			return false
		}
		a.Delete("error")
		return true
	}
	if backtest.Prop(a, "error") == err.Error() {
		return false
	}
	a.Set("error", err.Error())
	return true
}

// dirtyLocked has the alerts written soon. Call with m.mu held.
func (m *Manager) dirtyLocked() {
	m.dirty = true
	if m.flushAt == nil {
		m.flushAt = time.AfterFunc(flushEvery, m.flush)
	}
}

// flush writes what the checks changed and left for later.
func (m *Manager) flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flushAt = nil
	if m.dirty {
		m.save()
	}
}

// stopFeed ends the subscriptions and the checks, and writes what they left. In-flight webhooks are cancelled:
// their log entries stay pending, and the next start says they weren't sent.
func (m *Manager) stopFeed() {
	m.mu.Lock()
	m.gen++
	if m.hookCancel != nil {
		m.hookCancel()
	}
	m.hookCtx, m.hookCancel = context.WithCancel(context.Background())
	m.stopped = true
	cancelFeed := m.feedCancel
	m.feed, m.feedCancel = nil, nil
	var gone []func()
	for _, st := range m.streams {
		st.dead = true
		if st.cancel != nil {
			gone = append(gone, st.cancel)
		}
	}
	m.streams, m.index = nil, nil
	un := m.unwatch
	m.unwatch, m.watching = nil, nil
	if m.flushAt != nil {
		m.flushAt.Stop()
		m.flushAt = nil
	}
	m.mu.Unlock()
	if cancelFeed != nil {
		cancelFeed()
	}
	for _, c := range gone {
		c()
	}
	if un != nil {
		un()
	}
	m.busy.Wait()
	m.opening.Wait()
	m.loops.Wait()
	m.mu.Lock()
	if m.dirty {
		m.save()
	}
	m.mu.Unlock()
}

// checkSymbol checks the alerts of one symbol and interval on bars, the last of them forming, as an update of
// a stream does: each on the bars after its checkedTo, or the last bar alone when it has none.
func (m *Manager) checkSymbol(symbol, tf string, bars []series.Candle, fresh series.Freshness) error {
	m.mu.Lock()
	st := m.streams[symbol+"|"+tf]
	m.mu.Unlock()
	if st == nil {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.win = &window{k: kept{id: symbol, bars: slices.Clone(bars)}, fresh: fresh}
	m.checkStream(st, false)
	return nil
}

// companionBars gives the bars of a compare symbol on tf that its stream holds, nil when it holds none.
func (m *Manager) companionBars(tf string) func(symbol string) []series.Candle {
	return func(symbol string) []series.Candle {
		m.mu.Lock()
		st := m.streams[symbol+"|"+tf]
		m.mu.Unlock()
		if st == nil {
			return nil
		}
		if p := st.snap.Load(); p != nil {
			return *p
		}
		return nil
	}
}

// compareSymbols is the symbols a's operands compare with.
func compareSymbols(a *backtest.Object) []string {
	var out []string
	for _, c := range ConditionsOf(a) {
		if backtest.IsNullish(c) {
			continue
		}
		for _, side := range []string{"left", "right", "right2"} {
			v := backtest.Prop(c, side)
			if kind(v) == "compare" {
				if s := backtest.String(backtest.Prop(v, "symbol")); !slices.Contains(out, s) {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// earningsEvery is how often the earnings alerts look for a report, when alerts are checked as prices arrive.
const earningsEvery = 10 * time.Minute

// earningsLoop checks the earnings alerts now and every earningsEvery, until ctx is done.
func (m *Manager) earningsLoop(ctx context.Context) {
	defer m.loops.Done()
	t := time.NewTicker(earningsEvery)
	defer t.Stop()
	for {
		m.checkEarnings(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// closedAt is when bar i of bars closed: for a daily or longer bar, the exchange's last close in its period by
// the trading calendar, when that is known; otherwise when the next bar opened.
func closedAt(symbol, tf string, bars []series.Candle, i int) time.Time {
	next := time.Unix(bars[i+1].Time, 0)
	if t, _ := series.ParseTf(tf); t.Seconds >= 86400 {
		if at, ok := sessions.For(symbol).LastClose(time.Unix(bars[i].Time, 0), next); ok {
			return at
		}
	}
	return next
}
