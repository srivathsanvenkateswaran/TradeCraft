// Package engine is the live paper account. It holds the account that the state keeps under "paper",
// subscribes the symbols of its working orders and positions to the hub, and fills the orders as prices
// arrive, with every window closed. It is the only writer of "paper": each change is made on a copy of the
// account, written with state.Store.Patch, and only then taken into memory and announced, so a fill is never
// shown before it is on disk (overview decision 7a).
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"sync"
	"time"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// Feed is what the engine subscribes with: the hub, or a test's stand-in.
type Feed interface {
	Subscribe(s hub.Sub, p providers.Priority, fn func(hub.Update)) (cancel func())
}

// HubFeed is h as a Feed.
func HubFeed(h *hub.Hub) Feed { return hubFeed{h} }

type hubFeed struct{ h *hub.Hub }

func (f hubFeed) Subscribe(s hub.Sub, p providers.Priority, fn func(hub.Update)) func() {
	return f.h.Subscribe(s, p, fn).Cancel
}

// Options is what an engine uses of the world outside it.
type Options struct {
	Feed Feed
	// Candles asks for the last bars: a price for a symbol the hub has none of yet, and the bars missed
	// in a gap or while the app was stopped. providers.LoadCandles in the app.
	Candles func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)
	Now     func() time.Time // time.Now when nil
}

// TF is the interval the engine follows a symbol on: its bars are the path that the price took.
const TF = "1m"

// Origin is the state.Change.Origin of the engine's writes.
const Origin = "paper"

// checkedKey is the account's field with the time of the engine's last write, in Unix ms. At start the bars
// after it are the ones the engine didn't see.
const checkedKey = "checkedTo"

// giveUp is how long the bars missed are asked for before the engine goes on from the live bars without them,
// and retryFirst and retryMost how long it waits between two of those requests, doubling.
const (
	giveUp     = 5 * time.Minute
	retryFirst = 30 * time.Second
	retryMost  = 2 * time.Minute
)

// maxMissed is how many 1m bars are asked for after a gap or a stop, at most: a day.
const maxMissed = 1440

// Engine is the live paper account. Its methods may be called from any goroutine.
type Engine struct {
	st   *state.Store
	opts Options

	mu        sync.Mutex
	acct      *paper.Account
	bad       error // the stored account couldn't be read: nothing is changed or written
	subs      map[string]*sub
	listeners []func(paper.Execution)
	watchers  map[int]func(paper.Account, []paper.Execution)
	watchSeq  int
	stopped   bool
	seen      bool // an update came since the account was last written
}

// sub is one symbol's subscription.
type sub struct {
	cancel  func()
	last    series.Candle    // the forming bar as the last update had it; zero before the first
	price   float64          // the last price, 0 before the first update
	fresh   series.Freshness // how current that is
	missed  int64            // at start: the time (Unix ms) since which the bars weren't seen; 0 after
	gapNext bool             // an update without bars said Gap: the next one with bars is one
	failing int64            // when the bars missed first couldn't be had (Unix ms); 0 when they could
	tries   int              // how often they were asked for in vain since then
	retryAt int64            // when they are asked for again (Unix ms)
}

// New is the engine of the app: st's account, on h, asking providers.LoadCandles for prices it lacks.
func New(st *state.Store, h *hub.Hub, now func() time.Time) *Engine {
	return NewWith(st, Options{Feed: HubFeed(h), Candles: providers.LoadCandles, Now: now})
}

// NewWith reads st's account and subscribes its symbols. The first update of each counts as a gap: the
// bars since the account was last written are filled by their path.
func NewWith(st *state.Store, o Options) *Engine {
	e := &Engine{st: st, opts: o, subs: map[string]*sub{}}
	e.acct = paper.Fresh(0)
	if raw := st.Get("paper"); len(raw) > 0 && string(raw) != "null" {
		var a paper.Account
		if err := json.Unmarshal(raw, &a); err != nil {
			e.bad = fmt.Errorf("the paper account in state.json can't be read, so it is left as it is: %w", err)
			log.Print(e.bad)
		} else {
			e.acct = &a
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bad == nil {
		since := checkedTo(e.acct)
		e.resync(func(s *sub) { s.missed = since })
	}
	return e
}

func (e *Engine) now() time.Time {
	if e.opts.Now != nil {
		return e.opts.Now()
	}
	return time.Now()
}

func checkedTo(a *paper.Account) int64 {
	var ms int64
	if raw, ok := a.Extra[checkedKey]; ok {
		json.Unmarshal(raw, &ms)
	}
	return ms
}

// OnExecution has fn called with each fill, after it is on disk.
func (e *Engine) OnExecution(fn func(paper.Execution)) {
	e.mu.Lock()
	e.listeners = append(e.listeners, fn)
	e.mu.Unlock()
}

// OnChange has fn called after every change of the account, once it is on disk, with a copy of the account
// and the fills that made the change: none for an order placed, moved or cancelled, a reset or a commission.
// fn is called while the engine is held, so it must not call the engine back; it hands the change on. The
// returned function stops it.
func (e *Engine) OnChange(fn func(paper.Account, []paper.Execution)) (stop func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.watchers == nil {
		e.watchers = map[int]func(paper.Account, []paper.Execution){}
	}
	e.watchSeq++
	n := e.watchSeq
	e.watchers[n] = fn
	return func() {
		e.mu.Lock()
		delete(e.watchers, n)
		e.mu.Unlock()
	}
}

// Account is a copy of the account.
func (e *Engine) Account() paper.Account {
	e.mu.Lock()
	defer e.mu.Unlock()
	return *e.acct.Clone()
}

// symbols is what the engine follows: the symbols of the working orders that it fills, and of the positions.
func symbols(a *paper.Account) []string {
	var out []string
	for _, o := range a.Orders {
		if (o.Side == paper.Buy || o.Side == paper.Sell) && (o.Type == paper.Limit || o.Type == paper.Stop || o.Type == paper.StopLimit) && o.Symbol != "" {
			out = append(out, o.Symbol)
		}
	}
	for s, p := range a.Positions {
		if p.Qty != 0 {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// resync subscribes the symbols the account needs and cancels the rest. made is applied to each new one.
// The caller holds mu.
func (e *Engine) resync(made func(*sub)) {
	if e.stopped || e.opts.Feed == nil {
		return
	}
	want := symbols(e.acct)
	for sym, s := range e.subs {
		if !slices.Contains(want, sym) {
			s.cancel()
			delete(e.subs, sym)
		}
	}
	for _, sym := range want {
		if e.subs[sym] != nil {
			continue
		}
		s := &sub{}
		if made != nil {
			made(s)
		}
		e.subs[sym] = s
		s.cancel = e.opts.Feed.Subscribe(hub.Sub{Symbol: sym, TF: TF}, providers.PriorityLive, func(u hub.Update) { e.update(sym, s, u) })
	}
}

// bars asks for symbol's 1m bars that opened at or after since (Unix ms), the newest last. An error is a
// source that didn't answer: the bars are asked for again with the next update.
func (e *Engine) bars(symbol string, since int64) ([]series.Candle, error) {
	if e.opts.Candles == nil {
		return nil, nil
	}
	n := int((e.now().UnixMilli()-since)/60000) + 2
	if n > maxMissed {
		log.Printf("paper trading didn't see %s for longer than a day, since %s: its orders were checked on the last day's bars only, and the bars before %s weren't checked",
			symbol, time.UnixMilli(since).UTC().Format(time.RFC3339), e.now().Add(-maxMissed*time.Minute).UTC().Format(time.RFC3339))
	}
	n = min(max(n, 2), maxMissed)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c, err := e.opts.Candles(providers.WithPriority(ctx, providers.PriorityLive), symbol, TF, n)
	if err != nil {
		log.Printf("paper trading couldn't load the bars of %s it missed, and asks again with the next price: %v", symbol, err)
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(c.Candles), func(b series.Candle) bool { return b.Time*1000 < since }), nil
}

// with is bars with now in its place: the newer of the two for the same time, or added at the end.
func with(bars []series.Candle, now series.Candle) []series.Candle {
	if n := len(bars); n > 0 && bars[n-1].Time == now.Time {
		bars[n-1] = now
		return bars
	}
	if n := len(bars); n > 0 && bars[n-1].Time > now.Time {
		return bars
	}
	return append(bars, now)
}

// update fills what an update of symbol's stream reaches. The bars missed in a gap or while the app was
// stopped are asked for without mu, so that the routes and Stop don't wait for the source.
func (e *Engine) update(symbol string, s *sub, u hub.Update) {
	e.mu.Lock()
	if e.stopped || e.subs[symbol] != s {
		e.mu.Unlock()
		return
	}
	if len(u.Bars) == 0 {
		// A change of the stream's state: the price held may be old by the next order, which asks the
		// source for one instead.
		s.gapNext = s.gapNext || u.Gap
		s.price = 0
		e.mu.Unlock()
		return
	}
	since := int64(-1)
	switch {
	case s.missed > 0:
		since = s.missed
	case (u.Gap || s.gapNext) && s.last.Time != 0:
		since = s.last.Time * 1000
	}
	nowMs := e.now().UnixMilli()
	wait := since >= 0 && nowMs < s.retryAt // the source failed a moment ago: it isn't asked with every update
	s.gapNext = s.gapNext || u.Gap          // a Stop during the load below still knows the gap is unchecked
	e.mu.Unlock()
	var loaded []series.Candle
	var failed error
	if since >= 0 && !wait {
		loaded, failed = e.bars(symbol, since)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped || e.subs[symbol] != s {
		return
	}
	now := u.Bars[len(u.Bars)-1]
	if failed != nil || wait {
		if failed != nil {
			if s.failing == 0 {
				s.failing = nowMs
			}
			s.retryAt = nowMs + min(retryFirst<<s.tries, retryMost).Milliseconds()
			s.tries++
		}
		if nowMs-s.failing < giveUp.Milliseconds() {
			// Nothing fills until the bars missed are had, which are asked for again later. Meanwhile a
			// market order takes the stream's price.
			s.gapNext = s.gapNext || u.Gap
			s.price, s.fresh = now.Close, u.Fresh
			return
		}
		log.Printf("paper trading goes on with %s's live prices without the bars it missed: the source didn't give them for %v", symbol, giveUp)
		s.missed, s.gapNext, u.Gap = 0, false, false
	}
	s.failing, s.tries, s.retryAt = 0, 0, 0
	at := e.now().UnixMilli()
	work := e.acct.Clone()
	var ex []paper.Execution
	switch {
	case s.missed > 0:
		// The first update since the engine started: the bars it didn't see, by their path.
		ex = work.OnBars(symbol, with(loaded, now), u.Fresh, true)
	case (u.Gap || s.gapNext) && s.last.Time != 0:
		// The stream was down: the rest of the bar last seen, from where it was, then the bars after it,
		// each by its path. None of it fills at the price from before the gap.
		missed := with(loaded, now)
		if len(missed) > 0 && missed[0].Time == s.last.Time {
			ex = work.OnForming(symbol, s.last, missed[0], missed[0].Time*1000, u.Fresh)
			for i := range ex {
				ex[i].AfterGap = true
				work.History[len(ex)-1-i].AfterGap = true
			}
			missed = missed[1:]
		}
		ex = append(ex, work.OnBars(symbol, missed, u.Fresh, true)...)
	case s.last.Time == 0:
		// A new subscription: the price now. What came before the order is no path of it.
		ex = work.OnPrice(symbol, now.Close, at, u.Fresh)
	default:
		// A poll has the bars since the last one: the rest of the bar last seen, then the newer ones.
		prev := s.last
		for _, b := range u.Bars {
			if b.Time >= prev.Time {
				ex = append(ex, work.OnForming(symbol, prev, b, at, u.Fresh)...)
				prev = b
			}
		}
	}
	if len(ex) > 0 {
		if err := e.write(work); err != nil {
			log.Printf("paper trading couldn't save a fill of %s, so it isn't made: %v", symbol, err)
			return // the same path is tried again with the next update
		}
		e.acct = work
	}
	s.missed, s.gapNext = 0, false
	if now.Time >= s.last.Time {
		s.last = now
	}
	s.price, s.fresh = now.Close, u.Fresh
	e.seen = true
	if len(ex) > 0 {
		e.announce(ex)
		e.resync(nil)
	}
}

// write saves work as the account: the file has it when write returns nil. The caller holds mu.
func (e *Engine) write(work *paper.Account) error {
	if work.Extra == nil {
		work.Extra = map[string]json.RawMessage{}
	}
	// The bars up to now were seen, but for a symbol whose missed bars are still to be checked: its own
	// time counts, so that the next start checks them.
	checked := e.now().UnixMilli()
	for _, s := range e.subs {
		switch {
		case s.missed > 0:
			checked = min(checked, s.missed)
		case (s.gapNext || s.failing > 0) && s.last.Time != 0:
			checked = min(checked, s.last.Time*1000)
		}
	}
	work.Extra[checkedKey] = json.RawMessage(fmt.Sprint(checked))
	// Each write is the account's next revision, which every copy of it carries (paper.Account.Rev).
	work.Extra[paper.RevKey] = json.RawMessage(fmt.Sprint(e.acct.Rev() + 1))
	b, err := json.Marshal(work)
	if err != nil {
		return err
	}
	if err := e.st.Patch(Origin, map[string]json.RawMessage{"paper": b}); err != nil {
		return err
	}
	e.seen = false
	return nil
}

func (e *Engine) announce(ex []paper.Execution) {
	for _, x := range ex {
		for _, fn := range e.listeners {
			fn(x)
		}
	}
	for _, fn := range e.watchers {
		fn(*e.acct.Clone(), slices.Clone(ex))
	}
}

// ErrStopped is a change asked of an engine that has stopped.
var ErrStopped = errors.New("paper trading has stopped: TradeCraft is closing")

// last is symbol's last price and its freshness: the hub's, or the source's last close when the engine
// holds none. It is called without mu.
func (e *Engine) last(symbol string) (float64, series.Freshness, error) {
	e.mu.Lock()
	if s := e.subs[symbol]; s != nil && s.price > 0 {
		defer e.mu.Unlock()
		return s.price, s.fresh, nil
	}
	e.mu.Unlock()
	if e.opts.Candles == nil {
		return 0, series.Freshness{}, fmt.Errorf("there is no price for %s", symbol)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c, err := e.opts.Candles(providers.WithPriority(ctx, providers.PriorityLive), symbol, TF, 2)
	if err != nil {
		return 0, series.Freshness{}, fmt.Errorf("couldn't get a price for %s: %w", symbol, err)
	}
	if len(c.Candles) == 0 {
		return 0, series.Freshness{}, fmt.Errorf("there is no price for %s", symbol)
	}
	return c.Candles[len(c.Candles)-1].Close, c.Freshness, nil
}

// change makes fn's change on a copy of the account, writes it, and then takes it and announces its fills.
func (e *Engine) change(fn func(a *paper.Account, at int64) ([]paper.Execution, error)) (paper.Account, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return *e.acct.Clone(), ErrStopped
	}
	if e.bad != nil {
		return *e.acct.Clone(), e.bad
	}
	work := e.acct.Clone()
	before, _ := json.Marshal(work)
	ex, err := fn(work, e.now().UnixMilli())
	if err != nil {
		return *e.acct.Clone(), err
	}
	if after, _ := json.Marshal(work); string(after) == string(before) {
		return *e.acct.Clone(), nil // a retry, or nothing to do: nothing to write
	}
	if err := e.write(work); err != nil {
		return *e.acct.Clone(), fmt.Errorf("couldn't save the paper account, so nothing changed: %w", err)
	}
	e.acct = work
	e.announce(ex)
	e.resync(nil)
	return *e.acct.Clone(), nil
}

// Place places an order: a market order at the last price, the others to wait for theirs.
func (e *Engine) Place(o paper.Order) (paper.Account, error) {
	e.mu.Lock()
	full := e.acct.CanFollow(o.Symbol)
	e.mu.Unlock()
	if full != nil {
		return e.Account(), full // refused before a source is asked for its price
	}
	px, f, err := e.last(o.Symbol)
	if err != nil && o.Type == paper.Market {
		return e.Account(), fmt.Errorf("%w: %v", paper.ErrInvalid, err)
	}
	return e.change(func(a *paper.Account, at int64) ([]paper.Execution, error) { return a.Place(o, px, at, f) })
}

// Modify changes a working order's prices, quantity or note.
func (e *Engine) Modify(id string, o paper.Order) (paper.Account, error) {
	// A limit moved through the price fills at the price, as Place fills a marketable order.
	var px float64
	var f series.Freshness
	for _, w := range e.Account().Orders {
		if w.ID == id {
			px, f, _ = e.last(w.Symbol)
		}
	}
	return e.change(func(a *paper.Account, at int64) ([]paper.Execution, error) {
		if err := a.Modify(id, o); err != nil {
			return nil, err
		}
		return a.Marketable(id, px, at, f), nil
	})
}

// Cancel cancels a working order and the brackets that wait for it.
func (e *Engine) Cancel(id string) (paper.Account, error) {
	return e.change(func(a *paper.Account, _ int64) ([]paper.Execution, error) { return nil, a.Cancel(id) })
}

// Close closes qty of symbol's position at the last price, all of it for 0.
func (e *Engine) Close(symbol string, qty float64) (paper.Account, error) {
	px, f, err := e.last(symbol)
	if err != nil {
		return e.Account(), fmt.Errorf("%w: %v", paper.ErrInvalid, err)
	}
	return e.change(func(a *paper.Account, at int64) ([]paper.Execution, error) {
		return a.ClosePosition(symbol, qty, px, at, f)
	})
}

// Reverse turns symbol's position the other way at the last price.
func (e *Engine) Reverse(symbol string) (paper.Account, error) {
	px, f, err := e.last(symbol)
	if err != nil {
		return e.Account(), fmt.Errorf("%w: %v", paper.ErrInvalid, err)
	}
	return e.change(func(a *paper.Account, at int64) ([]paper.Execution, error) { return a.Reverse(symbol, px, at, f) })
}

// Reset empties the account with initial in cash (paper.DefaultInitial for 0), keeping its commission.
func (e *Engine) Reset(initial float64) (paper.Account, error) {
	return e.change(func(a *paper.Account, _ int64) ([]paper.Execution, error) { a.Reset(initial); return nil, nil })
}

// SetCommission sets the account's commission (paper.Commission: "percent", "fixed" or "perContract"), or
// with nil takes it away, which leaves the account's own fee. It counts for the fills from now on.
func (e *Engine) SetCommission(c *paper.Commission) (paper.Account, error) {
	if c != nil {
		switch {
		case c.Kind != "percent" && c.Kind != "fixed" && c.Kind != "perContract":
			return e.Account(), fmt.Errorf("%w: a commission is percent, fixed or perContract, not %q", paper.ErrInvalid, c.Kind)
		case !(c.Value >= 0) || math.IsInf(c.Value, 0) || c.Kind == "percent" && c.Value > 100:
			return e.Account(), fmt.Errorf("%w: a commission can't be %v", paper.ErrInvalid, c.Value)
		}
	}
	return e.change(func(a *paper.Account, _ int64) ([]paper.Execution, error) {
		a.Commission = nil
		if c != nil {
			a.Commission = &paper.Commission{Kind: c.Kind, Value: c.Value}
		}
		return nil, nil
	})
}

// Stop cancels the subscriptions. The engine changes nothing after it.
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopped = true
	if e.seen && e.bad == nil {
		// The bars up to now were seen: the next start checks those after them, not those since the last fill.
		if work := e.acct.Clone(); e.write(work) == nil {
			e.acct = work
		}
	}
	for sym, s := range e.subs {
		s.cancel()
		delete(e.subs, sym)
	}
}
