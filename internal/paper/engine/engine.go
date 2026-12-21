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
	"tradecraft/internal/sessions"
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
	// Terms is how each symbol trades on the account (paper.TermsOf in the app): its currency and its
	// market's leverage. Nil keeps every symbol in the account's currency at 1x.
	Terms func(symbol string) paper.Terms
	// Rate asks for what one of a currency is worth in dollars (LoadRate in the app). Nil asks for none.
	Rate func(ctx context.Context, currency string) (paper.Rate, error)
	// Quote asks for a symbol's bid and ask (providers.GetSpread in the app); an error is no quote, and
	// the order fills at the last price. Nil asks for none.
	Quote func(ctx context.Context, symbol string) (bid, ask float64, err error)
	// Extended asks for a US stock's last trade in the session st that the tables say its market is in
	// (providers.SessionTrade in the app, Nasdaq's): what a market order fills at in the pre- and post-market,
	// as on TradingView's paper account, and in the regular session before its first 1m bar. An error is
	// none, and the order waits for the next price. Nil asks for none.
	Extended func(ctx context.Context, symbol string, st sessions.State) (float64, error)
}

// rateEvery is how old a currency's rate may be before it is asked for again: while the account holds or
// waits in that currency (rateIdle), and before an order on it (rateOrder).
const (
	rateIdle  = 5 * time.Minute
	rateOrder = time.Minute
	// rateRetryFirst is how long after a failed rate it is asked for again, doubling each time; rateLogEvery
	// how often a currency's failures are logged at most.
	rateRetryFirst = 30 * time.Second
	rateLogEvery   = 10 * time.Minute
)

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
	seen      bool            // an update came since the account was last written
	seenAt    int64           // when the last update's bars were applied (Unix ms); write records no later time
	rating    map[string]bool // the currencies whose rate is being asked for
	// rateFails is, by currency, how often in a row its rate couldn't be had, rateRetry when it is asked for
	// again (Unix ms), and rateLogged when a failure was last logged.
	rateFails  map[string]int
	rateRetry  map[string]int64
	rateLogged map[string]int64
}

// sub is one symbol's subscription.
type sub struct {
	cancel  func()
	last    series.Candle    // the forming bar as the last update had it; zero before the first
	price   float64          // the last price, 0 before the first update
	priceAt int64            // the time of its bar (Unix seconds)
	fresh   series.Freshness // how current that is
	missed  int64            // at start: the time (Unix ms) since which the bars weren't seen; 0 after
	gapNext bool             // an update without bars said Gap: the next one with bars is one
	failing int64            // when the bars missed first couldn't be had (Unix ms); 0 when they could
	tries   int              // how often they were asked for in vain since then
	retryAt int64            // when they are asked for again (Unix ms)
}

// New is the engine of the app: st's account, on h, asking providers.LoadCandles for prices it lacks, the
// exchanges for bids and asks, and LoadRate for the currencies' rates.
func New(st *state.Store, h *hub.Hub, now func() time.Time) *Engine {
	return NewWith(st, Options{Feed: HubFeed(h), Candles: providers.LoadCandles, Now: now,
		Terms: paper.TermsOf, Rate: LoadRate, Quote: spreadQuote, Extended: providers.SessionTrade})
}

// spreadQuote is providers.GetSpread's bid and ask.
func spreadQuote(ctx context.Context, symbol string) (float64, float64, error) {
	sp, err := providers.GetSpread(ctx, symbol)
	return sp.Bid, sp.Ask, err
}

// NewWith reads st's account and subscribes its symbols. The first update of each counts as a gap: the
// bars since the account was last written are filled by their path.
func NewWith(st *state.Store, o Options) *Engine {
	e := &Engine{st: st, opts: o, subs: map[string]*sub{}, rating: map[string]bool{},
		rateFails: map[string]int{}, rateRetry: map[string]int64{}, rateLogged: map[string]int64{}}
	e.acct = paper.Fresh(0)
	migrated, synced := false, false
	if raw := st.Get("paper"); len(raw) > 0 && string(raw) != "null" {
		var a paper.Account
		if err := json.Unmarshal(raw, &a); err != nil {
			e.bad = fmt.Errorf("the paper account in state.json can't be read, so it is left as it is: %w", err)
			log.Print(e.bad)
		} else {
			e.acct = &a
			migrated = migrate(&a, raw, o.Terms)
			// Exits saved before they followed the position's size cover all of it before any bar is
			// checked: a stop for part of the position would leave the rest open when it fills.
			synced = a.SyncAllBrackets()
		}
	}
	e.acct.Market = o.Terms
	e.acct.Tradable = paper.Tradable // the live account: TradingView's paper account refuses what it doesn't trade
	e.acct.Marks = e.marks
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bad == nil {
		since := checkedTo(e.acct)
		e.resync(func(s *sub) { s.missed = since })
		if migrated || synced {
			// An account from before currencies, or with exits made the position's size: written at once in
			// its new form, its money unchanged. It is
			// written after the subscriptions are made, so that its checkedTo stays the time since which the
			// bars are still to be checked, and a stop the price went through while the app was closed fills.
			if work := e.acct.Clone(); e.write(work) == nil {
				e.acct = work
			} else {
				log.Print("paper trading couldn't write the account in its new form; it is read again at the next start")
			}
		}
		e.refreshRates()
	}
	return e
}

// migrate brings an account written before currencies to this version's form: in dollars, its balance
// read from its cash (paper.Account.UnmarshalJSON), and each position with the terms of its symbol. It says
// whether anything changed.
func migrate(a *paper.Account, raw []byte, terms func(string) paper.Terms) bool {
	var keys map[string]json.RawMessage
	json.Unmarshal(raw, &keys)
	if _, hasBalance := keys["balance"]; hasBalance {
		return false // in this form already: "" is the account's currency, and its positions have their terms
	}
	if a.Currency == "" {
		a.Currency = paper.AccountCurrency
	}
	// A position opened before keeps the terms it was opened on until it is closed: 1x and a point value of
	// 1. Only the currency its prices are in, a fact of its symbol, is written to it.
	for sym, p := range a.Positions {
		if terms == nil || p.Currency != "" || p.Qty == 0 {
			continue
		}
		if c := terms(sym).Currency; c != "" && c != paper.AccountCurrency {
			p.Currency = c
			a.Positions[sym] = p
		}
	}
	return true
}

// marks is what the account values a position at for its buying power: the stream's last price of its
// symbol, its average price without one. It is called with mu held, from a change of the account.
func (e *Engine) marks(symbol string, _ float64) (float64, bool) {
	if s := e.subs[symbol]; s != nil && s.price > 0 {
		return s.price, true
	}
	return 0, false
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
	return e.copyOut()
}

// symbols is what the engine follows: the symbols of the working orders that it fills, and of the positions.
func symbols(a *paper.Account) []string {
	var out []string
	for _, o := range a.Orders {
		if (o.Side == paper.Buy || o.Side == paper.Sell) && (o.Type == paper.Limit || o.Type == paper.Stop || o.Type == paper.StopLimit || o.Type == paper.Market) && o.Symbol != "" {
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
	e.apply(symbol, s, u)
	// After the bars: an order that waited fills at the first price the engine can know of after it, and
	// after a restart or a gap that is in the bars missed (a regular session's first bar), not the trade now.
	e.opened(symbol, s, u)
}

// ended is, for a US stock, when b ended (Unix ms) and whether that was by at: a poll between the sessions
// repeats the regular session's last bar, whose prices are from before an order placed since.
func (e *Engine) ended(symbol string, b series.Candle, at int64) (int64, bool) {
	if !sessions.For(symbol).ExtendedHours() {
		return 0, false
	}
	end := (b.Time + 60) * 1000
	return end, end <= at
}

// apply fills what an update's bars reach (update).
func (e *Engine) apply(symbol string, s *sub, u hub.Update) {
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
			s.price, s.priceAt, s.fresh = now.Close, now.Time, u.Fresh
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
			}
			// The history's newest entries are those fills, and the orders cancelled among them.
			for i, n := 0, 0; i < len(work.History) && n < len(ex); i++ {
				if !work.History[i].Cancelled {
					work.History[i].AfterGap = true
					n++
				}
			}
			missed = missed[1:]
		}
		ex = append(ex, work.OnBars(symbol, missed, u.Fresh, true)...)
	case s.last.Time == 0:
		// A new subscription: the price now. What came before the order is no path of it.
		if by, over := e.ended(symbol, now, at); over {
			ex = work.OnPriceBy(symbol, now.Close, at, u.Fresh, by)
		} else {
			ex = work.OnPrice(symbol, now.Close, at, u.Fresh)
		}
	default:
		// A poll has the bars since the last one: the rest of the bar last seen, then the newer ones.
		prev := s.last
		for _, b := range u.Bars {
			if b.Time >= prev.Time {
				if by, over := e.ended(symbol, b, at); over {
					ex = append(ex, work.OnFormingBy(symbol, prev, b, at, u.Fresh, by)...)
				} else {
					ex = append(ex, work.OnForming(symbol, prev, b, at, u.Fresh)...)
				}
				prev = b
			}
		}
	}
	// An order cancelled when it was reached (paper.Account.Changes) is a change to save too.
	cancelled := work.Changes() != e.acct.Changes()
	if len(ex) > 0 || cancelled {
		seen := e.seenAt
		e.seenAt = at // this update's bars are written as checked with their fills
		if err := e.write(work); err != nil {
			e.seenAt = seen
			log.Printf("paper trading couldn't save a fill of %s, so it isn't made: %v", symbol, err)
			return // the same path is tried again with the next update
		}
		e.acct = work
	}
	s.missed, s.gapNext = 0, false
	if now.Time >= s.last.Time {
		s.last = now
	}
	s.price, s.priceAt, s.fresh = now.Close, now.Time, u.Fresh
	e.seen, e.seenAt = true, at
	if len(ex) > 0 || cancelled {
		e.announce(ex)
		e.resync(nil)
	}
	e.refreshRates()
}

// opened fills symbol's market orders that waited for its market (paper.Price.Waits) at the first price after
// them. In the pre- and post-market, and in the regular session before its first bar, that is Nasdaq's trade
// (Options.Extended), which the 1m bars don't have. In the regular session it is the forming bar's close: an
// order placed at 09:30:10, with no trade yet, fills at the 09:30 bar's price at 09:30:20, not the 09:31 open
// (a regular session's first bar fills those placed before it at its open, paper.Account.OnBar). Nothing
// fills while bars missed in a gap or while the app was stopped are still to be had: they come first. It is
// called without mu, after the update's bars.
func (e *Engine) opened(symbol string, s *sub, u hub.Update) {
	e.mu.Lock()
	waiting := !e.stopped && e.subs[symbol] == s && e.bad == nil && e.acct.AtOpen(symbol) && s.missed == 0 && !s.gapNext
	barAt := s.priceAt
	e.mu.Unlock()
	if !waiting || len(u.Bars) == 0 {
		return
	}
	st := e.session(symbol)
	var p float64
	var f series.Freshness
	switch {
	case st == sessions.PreMarket, st == sessions.PostMarket,
		st == sessions.Open && sessions.For(symbol).ExtendedHours() && e.beforeOpen(symbol, barAt):
		var ok bool
		if p, f, ok = e.extended(symbol, st); !ok {
			return // asked again with the next update
		}
	case st == sessions.Open:
		now := u.Bars[len(u.Bars)-1]
		if _, over := e.ended(symbol, now, e.now().UnixMilli()); over || !(now.Close > 0) {
			return // a bar that ended before the order: the next bar's open fills it
		}
		p, f = now.Close, u.Fresh
	default:
		return
	}
	if _, err := e.changeAt(symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) {
		return a.OnOpen(symbol, paper.Price{Last: p}, at, f), nil
	}); err != nil {
		log.Printf("paper trading couldn't fill the market orders of %s that waited for its market: %v", symbol, err)
	}
}

// refreshRates asks again for the rates of the currencies the account holds or waits in that are older than
// rateIdle, each on a goroutine of its own, and keeps each as it comes. The caller holds mu.
func (e *Engine) refreshRates() {
	if e.opts.Rate == nil || e.stopped || e.bad != nil {
		return
	}
	now := e.now().UnixMilli()
	for _, c := range e.acct.Currencies() {
		if r, ok := e.acct.Rates[c]; e.rating[c] || now < e.rateRetry[c] || ok && now-r.Time < rateIdle.Milliseconds() {
			continue
		}
		e.rating[c] = true
		go func() {
			r, err := e.loadRate(c)
			e.mu.Lock()
			defer e.mu.Unlock()
			delete(e.rating, c)
			if err != nil {
				// Asked again after rateRetryFirst, then twice as long each time, at most rateIdle.
				e.rateFails[c]++
				wait := min(rateRetryFirst<<min(e.rateFails[c]-1, 10), rateIdle)
				e.rateRetry[c] = e.now().UnixMilli() + wait.Milliseconds()
				return
			}
			delete(e.rateFails, c)
			delete(e.rateRetry, c)
			if e.stopped || e.bad != nil {
				return
			}
			work := e.acct.Clone()
			work.SetRate(c, r)
			if e.write(work) == nil {
				e.acct = work
				e.announce(nil)
			}
		}()
	}
}

// loadRate asks for currency's rate, stamped with the time now. It is called without mu.
func (e *Engine) loadRate(currency string) (paper.Rate, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r, err := e.opts.Rate(providers.WithPriority(ctx, providers.PriorityLive), currency)
	if err != nil {
		e.mu.Lock()
		now := e.now().UnixMilli()
		say := now-e.rateLogged[currency] >= rateLogEvery.Milliseconds()
		if say {
			e.rateLogged[currency] = now
		}
		e.mu.Unlock()
		if say {
			log.Printf("paper trading couldn't get a rate for %s (said at most once in %v): %v", currency, rateLogEvery, err)
		}
		return r, err
	}
	if !(r.Rate > 0) {
		return r, fmt.Errorf("no rate for %s", currency)
	}
	r.Time = e.now().UnixMilli()
	return r, nil
}

// rateFor is the rate an order on symbol needs, asked for when the account's is older than rateOrder: the
// currency and its new rate, or "" when the account's will do or none could be had. It is called without mu.
func (e *Engine) rateFor(symbol string) (string, paper.Rate) {
	if e.opts.Rate == nil {
		return "", paper.Rate{}
	}
	e.mu.Lock()
	c := e.acct.TermsFor(symbol).Currency
	r, ok := e.acct.Rates[c]
	fresh := ok && e.now().UnixMilli()-r.Time < rateOrder.Milliseconds()
	e.mu.Unlock()
	if c == "" || c == paper.Unknown || fresh {
		return "", paper.Rate{}
	}
	r, err := e.loadRate(c)
	if err != nil {
		return "", paper.Rate{}
	}
	return c, r
}

// write saves work as the account: the file has it when write returns nil. The caller holds mu.
func (e *Engine) write(work *paper.Account) error {
	if work.Extra == nil {
		work.Extra = map[string]json.RawMessage{}
	}
	// The bars up to the last update were seen, not those up to now: a route that writes (an order, a
	// rate) after the machine slept from Saturday to Monday evening saw none of Monday's, which the next
	// start checks. A symbol whose missed bars are still to be checked counts its own time.
	checked := e.now().UnixMilli()
	if e.seenAt > 0 {
		checked = min(checked, e.seenAt)
	}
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
		fn(e.copyOut(), slices.Clone(ex))
	}
}

// ErrStopped is a change asked of an engine that has stopped.
var ErrStopped = errors.New("paper trading has stopped: TradeCraft is closing")

// session is what symbol's market is doing now, for a market order: sessions.Open for a market without pre-
// and post-market hours (crypto, forex, futures, the exchanges outside the US), whose orders fill as they
// always did, and for a day the tables don't cover.
func (e *Engine) session(symbol string) sessions.State {
	ex := sessions.For(symbol)
	if !ex.ExtendedHours() {
		return sessions.Open
	}
	switch st := ex.StatusAt(e.now()).State; st {
	case sessions.PreMarket, sessions.PostMarket, sessions.Closed, sessions.Holiday:
		return st
	}
	return sessions.Open
}

// Market is what symbol's market is doing for the paper account, in a page's words: "open", "pre", "post" or
// "closed" for a US stock (a holiday is closed), "" for a market without pre- and post-market hours, which
// trades as it always did.
func (e *Engine) Market(symbol string) string {
	if !sessions.For(symbol).ExtendedHours() {
		return ""
	}
	switch e.session(symbol) {
	case sessions.PreMarket:
		return "pre"
	case sessions.PostMarket:
		return "post"
	case sessions.Closed, sessions.Holiday:
		return "closed"
	}
	return "open"
}

// nasdaqFresh is the freshness of a fill at Nasdaq's trade (Options.Extended).
var nasdaqFresh = series.Freshness{Kind: series.Live, Source: "Nasdaq"}

// extended is symbol's last trade in the session st from Options.Extended, with its freshness, or false when
// there is none. It is called without mu.
func (e *Engine) extended(symbol string, st sessions.State) (float64, series.Freshness, bool) {
	if e.opts.Extended == nil {
		return 0, series.Freshness{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := e.opts.Extended(providers.WithPriority(ctx, providers.PriorityLive), symbol, st)
	return p, nasdaqFresh, err == nil && p > 0 && !math.IsInf(p, 0)
}

// beforeOpen is whether a bar at barAt (Unix seconds; 0 for none) is from before the regular session that is
// open now: at 09:30 the 1m feed still has Friday's 15:59 bar until the session's first one comes.
func (e *Engine) beforeOpen(symbol string, barAt int64) bool {
	day, ok := sessions.For(symbol).DayAt(e.now())
	return ok && barAt*1000 < day.Open.UnixMilli()
}

// last is symbol's last price and its freshness: the hub's, or the source's last close when the engine
// holds none. It is called without mu.
func (e *Engine) last(symbol string) (float64, int64, series.Freshness, error) {
	e.mu.Lock()
	if s := e.subs[symbol]; s != nil && s.price > 0 {
		defer e.mu.Unlock()
		return s.price, s.priceAt, s.fresh, nil
	}
	e.mu.Unlock()
	if e.opts.Candles == nil {
		return 0, 0, series.Freshness{}, fmt.Errorf("there is no price for %s", symbol)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c, err := e.opts.Candles(providers.WithPriority(ctx, providers.PriorityLive), symbol, TF, 2)
	if err != nil {
		return 0, 0, series.Freshness{}, fmt.Errorf("couldn't get a price for %s: %w", symbol, err)
	}
	if len(c.Candles) == 0 {
		return 0, 0, series.Freshness{}, fmt.Errorf("there is no price for %s", symbol)
	}
	b := c.Candles[len(c.Candles)-1]
	return b.Close, b.Time, c.Freshness, nil
}

// priceOf is symbol's last price with its bid and ask when a source has a quote, and the freshness of the
// last price. A US stock outside its regular session trades as on TradingView's paper account: in the pre-
// and post-market at the last extended-hours trade, and while its market is closed not at all (Price.Waits:
// a market order waits for the next session's first price). It is called without mu.
func (e *Engine) priceOf(symbol string) (paper.Price, series.Freshness, error) {
	last, barAt, f, err := e.last(symbol)
	px := paper.Price{Last: last}
	switch st := e.session(symbol); st {
	case sessions.PreMarket, sessions.PostMarket:
		// The bars are the regular session's: their last close is the last regular trade, not the price now.
		if p, pf, ok := e.extended(symbol, st); ok {
			px.Last, f, err = p, pf, nil
		} else {
			px.Waits = true // no extended-hours trade yet: the order waits for one
			px.Why = fmt.Sprintf("Nasdaq has no %s trade of %s yet", sessionWords(st), symbol)
		}
	case sessions.Closed, sessions.Holiday:
		px.Waits, px.Why = true, "the market is closed"
	case sessions.Open:
		// The regular session's first seconds: the stream's last bar is the session before's, and its close
		// isn't the price now. Nasdaq's quote is, or its pre-market trade while it still says so.
		if sessions.For(symbol).ExtendedHours() && (err != nil || e.beforeOpen(symbol, barAt)) {
			if p, pf, ok := e.extended(symbol, st); ok {
				px.Last, f, err = p, pf, nil
			} else {
				px.Waits = true
				px.Why = fmt.Sprintf("the session has no trade of %s yet", symbol)
			}
		}
	}
	if e.opts.Quote != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		bid, ask, qerr := e.opts.Quote(providers.WithPriority(ctx, providers.PriorityLive), symbol)
		cancel()
		if q := (paper.Price{Bid: bid, Ask: ask}); qerr == nil && q.Quoted() {
			px.Bid, px.Ask = bid, ask
			if err != nil { // a quote without a last trade: its middle
				px.Last, err = (bid+ask)/2, nil
			}
		}
	}
	return px, f, err
}

// changeAt is change for an order on symbol: the account's rate for symbol's currency is renewed first
// when it is old.
func (e *Engine) changeAt(symbol string, fn func(a *paper.Account, at int64) ([]paper.Execution, error)) (paper.Account, error) {
	c, r := e.rateFor(symbol)
	return e.change(func(a *paper.Account, at int64) ([]paper.Execution, error) {
		if c != "" {
			a.SetRate(c, r)
		}
		return fn(a, at)
	})
}

// change makes fn's change on a copy of the account, writes it, and then takes it and announces its fills.
func (e *Engine) change(fn func(a *paper.Account, at int64) ([]paper.Execution, error)) (paper.Account, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return e.copyOut(), ErrStopped
	}
	if e.bad != nil {
		return e.copyOut(), e.bad
	}
	work := e.acct.Clone()
	before, _ := json.Marshal(work)
	ex, err := fn(work, e.now().UnixMilli())
	if err != nil {
		return e.copyOut(), err
	}
	if after, _ := json.Marshal(work); string(after) == string(before) {
		return e.copyOut(), nil // a retry, or nothing to do: nothing to write
	}
	if err := e.write(work); err != nil {
		return e.copyOut(), fmt.Errorf("couldn't save the paper account, so nothing changed: %w", err)
	}
	e.acct = work
	e.announce(ex)
	e.resync(nil)
	return e.copyOut(), nil
}

// Place places an order: a market order at the last price, the others to wait for theirs.
func (e *Engine) Place(o paper.Order) (paper.Account, error) {
	o.Closes = "" // only the engine's own Close and Reverse queue one
	e.mu.Lock()
	full := e.acct.CanFollow(o.Symbol)
	e.mu.Unlock()
	if full != nil {
		return e.Account(), full // refused before a source is asked for its price
	}
	px, f, err := e.priceOf(o.Symbol)
	if err != nil && o.Type == paper.Market {
		return e.Account(), fmt.Errorf("%w: %v", paper.ErrInvalid, err)
	}
	return e.changeAt(o.Symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) { return a.PlaceAt(o, px, at, f) })
}

// Modify changes a working order's prices, quantity or note.
func (e *Engine) Modify(id string, o paper.Order) (paper.Account, error) {
	// A limit moved through the price fills at the price, as Place fills a marketable order.
	var px paper.Price
	var f series.Freshness
	symbol := ""
	for _, w := range e.Account().Orders {
		if w.ID == id {
			symbol = w.Symbol
			px, f, _ = e.priceOf(w.Symbol)
		}
	}
	return e.changeAt(symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) {
		// A position's exit moved to a level the price has reached is refused, not filled.
		if err := a.CheckModify(id, o, px); err != nil {
			return nil, err
		}
		if err := a.ModifyAt(id, o, at); err != nil {
			return nil, err
		}
		return a.MarketableAt(id, px, at, f), nil
	})
}

// MoveGroup moves a working order to price with the brackets that wait for it, each by as much.
func (e *Engine) MoveGroup(id string, price float64) (paper.Account, error) {
	var px paper.Price
	var f series.Freshness
	symbol := ""
	for _, w := range e.Account().Orders {
		if w.ID == id {
			symbol = w.Symbol
			px, f, _ = e.priceOf(w.Symbol)
		}
	}
	return e.changeAt(symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) {
		if err := a.MoveGroupAt(id, price, at); err != nil {
			return nil, err
		}
		return a.MarketableAt(id, px, at, f), nil
	})
}

// SetExits gives symbol's position the take profit and the stop loss x has, and cancels the one x leaves
// nil: TradingView's modify_position. A level the price has reached already is refused.
func (e *Engine) SetExits(symbol string, x paper.Bracket) (paper.Account, error) {
	// Without a price a level can still be taken off: only one that is added or moved needs a price to be
	// checked against, and SetExitsAt refuses that one itself.
	px, _, _ := e.priceOf(symbol)
	return e.changeAt(symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) {
		return nil, a.SetExitsAt(symbol, x, px, at)
	})
}

// Cancel cancels a working order and the brackets that wait for it.
func (e *Engine) Cancel(id string) (paper.Account, error) {
	return e.change(func(a *paper.Account, at int64) ([]paper.Execution, error) { return nil, a.CancelAt(id, at) })
}

// Close closes qty of symbol's position at the last price, all of it for 0.
func (e *Engine) Close(symbol string, qty float64) (paper.Account, error) {
	px, f, err := e.priceOf(symbol)
	if px.Waits {
		return e.queue(symbol, qty, false, px, f)
	}
	if err != nil {
		return e.Account(), fmt.Errorf("%w: %v", paper.ErrInvalid, err)
	}
	return e.changeAt(symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) {
		return a.CloseAt(symbol, qty, px, at, f)
	})
}

// Reverse turns symbol's position the other way at the last price.
func (e *Engine) Reverse(symbol string) (paper.Account, error) {
	px, f, err := e.priceOf(symbol)
	if px.Waits {
		return e.queue(symbol, 0, true, px, f)
	}
	if err != nil {
		return e.Account(), fmt.Errorf("%w: %v", paper.ErrInvalid, err)
	}
	return e.changeAt(symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) { return a.ReverseAt(symbol, px, at, f) })
}

// queue is a close of qty of symbol's position (all of it for 0), or a reverse, while its market waits
// (paper.Price.Waits): a reduce-only market order the other way (paper.Order.Closes) that waits with the others
// for the next session's first price, and is sized then from what is held. While one waits, another close or
// reverse is refused: the position still shows, as nothing has filled, and a second press is no second order.
func (e *Engine) queue(symbol string, qty float64, reverse bool, px paper.Price, f series.Freshness) (paper.Account, error) {
	return e.changeAt(symbol, func(a *paper.Account, at int64) ([]paper.Execution, error) {
		pos := a.Positions[symbol].Qty
		if pos == 0 {
			return nil, fmt.Errorf("%w: there is no position in %s", paper.ErrInvalid, symbol)
		}
		for _, w := range a.Orders {
			if w.Symbol == symbol && w.Closes != "" {
				what := "close"
				if w.Closes == paper.ReverseOrder {
					what = "reverse"
				}
				return nil, fmt.Errorf("%w: a %s of %s already waits for the market (order %s): cancel it to place another", paper.ErrInvalid, what, symbol, w.ID)
			}
		}
		o := paper.Order{Symbol: symbol, Side: paper.Buy, Type: paper.Market, Qty: math.Abs(pos), Note: "closed", Closes: paper.CloseOrder}
		if pos > 0 {
			o.Side = paper.Sell
		}
		switch {
		case reverse:
			o.Qty, o.Note, o.Closes = 2*math.Abs(pos), "reversed", paper.ReverseOrder
		case qty > 0 && qty < o.Qty:
			o.Qty = qty
		}
		return a.PlaceAt(o, px, at, f)
	})
}

// sessionWords is a pre- or post-market session as a sentence says it.
func sessionWords(st sessions.State) string {
	if st == sessions.PreMarket {
		return "pre-market"
	}
	return "post-market"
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
		// The bars up to the last update were seen (write): the next start checks those after them, not
		// those since the last fill.
		if work := e.acct.Clone(); e.write(work) == nil {
			e.acct = work
		}
	}
	for sym, s := range e.subs {
		s.cancel()
		delete(e.subs, sym)
	}
}

// copyOut is a copy of the account to hand out: without the engine's marks, which read its subscriptions
// under mu.
func (e *Engine) copyOut() paper.Account {
	c := e.acct.Clone()
	c.Marks = nil
	return *c
}
