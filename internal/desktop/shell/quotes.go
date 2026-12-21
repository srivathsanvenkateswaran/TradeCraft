package shell

import (
	"context"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/series"
)

// The watchlist's prices. While the panel is open a goroutine asks Data.Quotes for the symbols of the lists
// on screen, once right away and then every quoteEvery, as today's browser version does (panels.js,
// refreshQuotes). It makes the rows' texts itself, off the UI thread, and wakes the window only when a
// price or a change it got isn't the one shown. A reply that fails changes nothing and logs nothing: the
// rows keep what they had, as the browser's do when it is offline.
//
// A price that changed is drawn plain, and wlFlashDelay later its digits from the first one that changed
// are drawn in the colour of a rise or a fall until the next price comes, as on tradingview.com (section
// 6.4). That costs one timed frame, at the delay's end.

const (
	// quoteEvery is how often the quotes are asked for: the browser's setInterval(refreshQuotes, 5000).
	quoteEvery = 5 * time.Second
	// quoteTimeout bounds one request, so that one that hangs doesn't hold up the next ones. TradeCraft's
	// own: the browser's fetch has none.
	quoteTimeout = 15 * time.Second
	// wlFlashDelay is how long a new price is drawn plain before its changed digits are coloured, as
	// measured (8 prices, 499 to 501 ms).
	wlFlashDelay = 500 * time.Millisecond
)

// newTicker makes a time.Ticker of d, as its channel and its Stop. Tests give a fake one.
type newTicker func(d time.Duration) (<-chan time.Time, func())

func realTicker(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(d)
	return t.C, t.Stop
}

// quoteFeed is the goroutine that fetches the quotes, and what it has handed over. fetchLoop is the
// goroutine; the other methods are called on the UI thread.
type quoteFeed struct {
	data    Data
	wake    func()
	ticker  newTicker
	visible func() bool // Config.Visible; nil is always
	title   bool        // a page's title needs to know what is fresh, also when no quote has changed
	live    bool        // the watchlist's: its quotes come live when the Data has them (LiveQuoter)
	// skipped is whether the goroutine skipped a request because the window couldn't be seen, which show
	// makes up for as soon as it can be.
	skipped atomic.Bool

	// Of the UI thread: whether a goroutine runs, what it was asked for last, and how it is ended.
	running bool
	ask     quoteAsk
	want    chan quoteAsk // what to fetch, when it changes; the goroutine takes the newest
	cancel  context.CancelFunc

	metric unit.Metric // the last one setMetric was given
	taken  []string    // answered, as of the last take

	mu    sync.Mutex
	run   uint                // the goroutine that may hand over; one that was stopped may still be ending
	batch map[string]*wlQuote // handed over and not yet taken, nil for none
	// answered is the symbols of the last request, none when it failed (see fresh).
	answered []string
	// shared is the window's metric, which the goroutine measures the texts with.
	shared unit.Metric
}

func (f *quoteFeed) init(cfg Config) {
	f.data, f.wake, f.ticker, f.visible, f.title = cfg.Data, cfg.Wake, cfg.quoteTicker, cfg.Visible, cfg.OnTitle != nil
	if f.ticker == nil {
		f.ticker = realTicker
	}
}

// setMetric is the window's px per dp and sp, which the goroutine measures the numbers' texts with, so
// that the UI thread doesn't.
func (f *quoteFeed) setMetric(m unit.Metric) {
	if m == f.metric {
		return
	}
	f.metric = m
	f.mu.Lock()
	f.shared = m
	f.mu.Unlock()
}

// quoteAsk is what the goroutine fetches: the quotes of syms, the symbols on screen, keeping those it has of
// the symbols of keep, every list's.
type quoteAsk struct{ syms, keep []string }

// show has the quotes of syms fetched, keeping those of keep: right away when the goroutine starts, or when
// either has other symbols than it had; the same symbols in another order are no change. shown is the
// quotes the rows have now, which the goroutine compares what it gets with; neither changes the map.
func (f *quoteFeed) show(syms, keep []string, shown map[string]*wlQuote) {
	if f.running {
		// A request was skipped while the window was hidden and it can be seen now (a window that shows
		// again gets a frame): ask again at once, not at the next tick.
		if f.skipped.Load() && (f.visible == nil || f.visible()) && f.skipped.CompareAndSwap(true, false) {
			f.ask = quoteAsk{slices.Clone(syms), slices.Clone(keep)}
			f.send()
			return
		}
		if slices.Equal(syms, f.ask.syms) && slices.Equal(keep, f.ask.keep) {
			return
		}
		same := sameSet(syms, f.ask.syms) && sameSet(keep, f.ask.keep)
		f.ask = quoteAsk{slices.Clone(syms), slices.Clone(keep)}
		if same {
			return
		}
		f.send()
		return
	}
	f.running, f.ask = true, quoteAsk{slices.Clone(syms), slices.Clone(keep)}
	f.want = make(chan quoteAsk, 1)
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	f.mu.Lock()
	f.run++
	run := f.run
	f.mu.Unlock()
	if lq, ok := f.data.(LiveQuoter); ok && f.live {
		go f.liveLoop(ctx, lq, run, f.ask, f.want, shown)
		return
	}
	go f.fetchLoop(ctx, f.data, run, f.ask, f.want, shown)
}

// send hands the goroutine f.ask; it takes only the newest.
func (f *quoteFeed) send() {
	select {
	case <-f.want:
	default:
	}
	f.want <- f.ask
}

// sameSet is whether a and b have the same symbols, whatever their order. Neither has one twice.
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	in := make(map[string]bool, len(b))
	for _, s := range b {
		in[s] = true
	}
	for _, s := range a {
		if !in[s] {
			return false
		}
	}
	return true
}

// stop ends the goroutine, and forgets what it has handed over that wasn't taken.
func (f *quoteFeed) stop() {
	if !f.running {
		return
	}
	f.cancel()
	f.running, f.ask, f.want, f.taken = false, quoteAsk{}, nil, nil
	f.mu.Lock()
	f.run++
	f.batch, f.answered = nil, nil
	f.mu.Unlock()
}

// take is the quotes the goroutine handed over last, by symbol, when there are some that weren't taken.
func (f *quoteFeed) take() (map[string]*wlQuote, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b := f.batch
	f.batch, f.taken = nil, f.answered
	return b, b != nil
}

// fresh is whether the quotes that were taken last are the last request's for sym. A quote that isn't may be
// old: the request failed, or the symbol has only just come on screen.
func (f *quoteFeed) fresh(sym string) bool { return slices.Contains(f.taken, sym) }

// fetchLoop fetches what ask says now and at every tick, and what want has as soon as it has something,
// until ctx ends; but not while the window can't be seen. last is what was handed over, which the replies
// are compared with.
func (f *quoteFeed) fetchLoop(ctx context.Context, data Data, run uint, ask quoteAsk, want <-chan quoteAsk, last map[string]*wlQuote) {
	tick, stop := f.ticker(quoteEvery)
	defer stop()
	measure := f.measurer()
	for {
		// The flag is set before the window is looked at, so that show, which clears it, can't miss a window
		// that shows between the look and the flag.
		f.skipped.Store(true)
		if f.visible == nil || f.visible() {
			f.skipped.Store(false)
			next, changed, answered := fetchQuotes(ctx, data, ask, want, last, measure)
			if changed {
				last = next
			}
			f.mu.Lock()
			wake := false
			if f.run == run {
				if changed {
					f.batch, wake = next, true
				}
				syms := ask.syms
				if !answered {
					syms = nil
				}
				wake = wake || f.title && answered && !sameSet(syms, f.answered)
				f.answered = syms
			}
			f.mu.Unlock()
			if wake {
				f.wake()
			}
		} else {
			// Minimised or covered: no request. show asks again once it can be seen, or the next tick does, and
			// until then the quotes there are may be old.
			f.mu.Lock()
			if f.run == run {
				f.answered = nil
			}
			f.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case ask = <-want:
		case <-tick:
		}
	}
}

// fetchQuotes asks data for the quotes of syms and makes what the rows show of them. answered is false when the
// request failed, the goroutine is ending or newer symbols are waiting. changed is false then too, and when
// every value is the one last has: nothing is to be handed over.
func fetchQuotes(ctx context.Context, data Data, ask quoteAsk, want <-chan quoteAsk, last map[string]*wlQuote, measure func(*wlQuote)) (next map[string]*wlQuote, changed, answered bool) {
	if len(ask.syms) == 0 { // nothing to ask for; what is kept may have changed
		next, changed = makeQuotes(nil, ask.keep, nil, last, measure)
		return next, changed, true
	}
	rctx, cancel := context.WithTimeout(ctx, quoteTimeout)
	reply, err := data.Quotes(rctx, ask.syms)
	cancel()
	if err != nil || ctx.Err() != nil || len(want) > 0 {
		return nil, false, false
	}
	next, changed = makeQuotes(ask.syms, ask.keep, reply, last, measure)
	return next, changed, true
}

// measurer is what measures the texts of a new quote on the goroutine, with a shaper of its own: the
// UI thread's isn't safe to share. It measures them for the window's metric as setMetric last had it, and
// does nothing before there is one; the UI thread measures what it finds measured for another metric.
func (f *quoteFeed) measurer() func(*wlQuote) {
	var th *kit.Theme
	return func(q *wlQuote) {
		f.mu.Lock()
		m := f.shared
		f.mu.Unlock()
		if m == (unit.Metric{}) {
			return
		}
		if th == nil {
			th = kit.NewTheme(theme.Dark, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
		}
		q.measure(th, m)
	}
}

// measure sets the widths of q's texts in px for the metric m.
func (q *wlQuote) measure(th *kit.Theme, m unit.Metric) {
	gtx := layout.Context{Metric: m}
	for c := wlLast; c < wlCols; c++ {
		q.width[c] = th.MeasureFigures(gtx, q.text[c], kit.Quote)
	}
	q.measured = m
}

// makeQuotes is last with the reply to a request for syms: each of syms has the quote the reply has for
// it, and none when the reply has none or an error. The quotes of the other symbols of keep are kept, so
// that a list shown again has its prices at once; those of symbols in no list are forgotten. A quote whose
// price and change are those of last's is last's, so that its texts and widths are kept; measure, when it
// isn't nil, measures a new one's texts. changed is whether anything differs from last. last isn't
// changed.
func makeQuotes(syms, keep []string, reply map[string]Quote, last map[string]*wlQuote, measure func(*wlQuote)) (next map[string]*wlQuote, changed bool) {
	next = make(map[string]*wlQuote, len(last)+len(syms))
	kept := make(map[string]bool, len(keep))
	for _, sym := range keep {
		kept[sym] = true
	}
	for sym, q := range last {
		if kept[sym] {
			next[sym] = q
		} else {
			changed = true
		}
	}
	for _, sym := range syms {
		q, ok := reply[sym]
		old := last[sym]
		switch {
		case !ok || q.Err != "":
			if next[sym] != nil {
				delete(next, sym)
				changed = true
			}
		case old != nil && sameQuoteAs(old, q):
			next[sym] = old
		default:
			n := newWlQuote(sym, q, old)
			if measure != nil {
				measure(n)
			}
			next[sym], changed = n, true
		}
	}
	return next, changed
}

// sameQuoteAs is whether q shows what old shows: the same price, the same close before (the source's, or
// for a source without one the same percent) and the same freshness.
func sameQuoteAs(old *wlQuote, q Quote) bool {
	if !sameNumber(old.price, q.Price) || old.fresh != q.Fresh || old.ext != q.ExtPrice || old.extPct != q.ExtChangePct || old.session != q.Session {
		return false
	}
	if q.PrevClose > 0 && !math.IsNaN(q.ChangePct) {
		return old.prev == q.PrevClose
	}
	return sameNumber(old.pct, q.ChangePct)
}

// sameNumber is whether a and b are the same number, or both not one: a source that has no change for a
// symbol gives NaN every time, which is no change.
func sameNumber(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }

// wlQuote is what a row shows of a symbol's quote: the numbers and their texts, made when the quote
// arrives and not in a frame.
type wlQuote struct {
	price, change, pct float64
	// prev is the close the change is from, NaN when it isn't known: a price of the chart's feed has its
	// change worked out from it (feedQuote), so that the change follows the price.
	prev float64
	text [wlCols]string // wlLast, wlChg and wlPct
	dir  int            // of the change: 1, -1 or 0
	// flashFrom is the rune of Last's text from which it is coloured once the flash is due, -1 for
	// none, and rose whether it is in the colour of a rise. lit is whether it is coloured from the start:
	// the price is the one before, whose flash was over.
	flashFrom int
	rose, lit bool

	// The texts' widths in px for the metric measured, set by the goroutine before it hands the quote over
	// and by the UI thread for another metric.
	width    [wlCols]int
	measured unit.Metric
	// The UI thread's, set after the quote is handed over: when the flash is due.
	flashAt time.Time
	// fresh is how current the source said the price is: the row's data-mode letter (watchletter.go).
	fresh series.Freshness
	// ext is the last trade outside the regular session, 0 for none, extPct its change from price, the
	// regular close, and session "pre" or "post": the details panel's second price (details.go). A row with
	// one shows the regular session's numbers, whatever a chart with extended hours has as its last bar.
	ext, extPct float64
	session     string
}

// last is the price of the last trade in any session: what paper trading values a position at.
func (w *wlQuote) last() float64 {
	if w.ext > 0 {
		return w.ext
	}
	return w.price
}

// newWlQuote is what the row of sym shows of q, after old, which the row showed before it (nil for none). The
// close the day's change is from is the one the percent says of the price. The texts are tradingview.com's:
// no sign for a rise, and a minus sign, not a hyphen, for a fall.
func newWlQuote(sym string, q Quote, old *wlQuote) *wlQuote {
	var w *wlQuote
	if q.PrevClose > 0 && !math.IsNaN(q.ChangePct) { // the source's own close: exact, where a percent is rounded
		w = quoteFrom(sym, q.Price, q.PrevClose, (q.Price-q.PrevClose)/q.PrevClose*100, q.Fresh, old)
	} else {
		prev := q.Price / (1 + q.ChangePct/100)
		if math.IsNaN(prev) || math.IsInf(prev, 0) || prev == 0 {
			prev = math.NaN()
		}
		w = quoteFrom(sym, q.Price, prev, q.ChangePct, q.Fresh, old)
	}
	if q.ExtPrice > 0 {
		w.ext, w.extPct, w.session = q.ExtPrice, q.ExtChangePct, q.Session
	}
	return w
}

// quoteFrom is the row of sym with the price p, whose change is from prev (NaN: none) and is pct in percent.
func quoteFrom(sym string, p, prev, pct float64, fresh series.Freshness, old *wlQuote) *wlQuote {
	w := &wlQuote{price: p, prev: prev, pct: pct, change: p - prev, flashFrom: -1, fresh: fresh}
	if math.IsNaN(w.change) || math.IsInf(w.change, 0) {
		w.change = math.NaN()
	}
	switch {
	case pct > 0:
		w.dir = 1
	case pct < 0:
		w.dir = -1
	}
	w.text[wlLast] = priceText(sym, p)
	w.text[wlChg] = signed(watch.FormatChangeAs(w.change, w.text[wlLast]))
	w.text[wlPct] = signed(watch.FormatPct(pct))
	w.flashAfter(old)
	return w
}

// priceText is the price p of sym: with its market's decimals where there is a rule for them, as the chart has it,
// and any other by its size, since a quote doesn't say how many there are.
func priceText(sym string, p float64) string {
	if n, ok := series.MarketDecimals(sym, p); ok {
		return scale.FormatFixed(p, n)
	}
	return watch.FormatPrice(p)
}

// flashAfter sets what of Last's text is coloured, after old: from the first character that differs when
// the price's text changed, and what old had, already lit, when it didn't.
func (w *wlQuote) flashAfter(old *wlQuote) {
	switch {
	case old == nil:
	case old.text[wlLast] != w.text[wlLast]:
		w.flashFrom, w.rose = firstDiff(old.text[wlLast], w.text[wlLast]), w.price > old.price
	default: // the same text, whose colour stays
		w.flashFrom, w.rose, w.lit = old.flashFrom, old.rose, true
	}
}

// firstDiff is the index of the first rune where a and b differ, or of b's end when b starts with a.
func firstDiff(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	i := 0
	for i < len(ra) && i < len(rb) && ra[i] == rb[i] {
		i++
	}
	return i
}

// marked is the rune of Last's text from which it is drawn in the colour of its change at now, -1 for
// none: tradingview.com draws a new price plain until wlFlashDelay has passed.
func (w *wlQuote) marked(now time.Time) int {
	if w.flashFrom < 0 || !w.lit && now.Before(w.flashAt) {
		return -1
	}
	return w.flashFrom
}

// applyQuotes gives the rows the quotes the goroutine handed over, at now: each new price's flash is due
// wlFlashDelay from now, and the window is asked for a frame then (Shell.layoutWatchlist).
func (s *Shell) applyQuotes(now time.Time, quotes map[string]*wlQuote) {
	wl := &s.watchlist
	// A symbol whose quote is gone has no price either, until the chart's feed brings one: its row has
	// dashes, also when an older price of the feed is in the map.
	for sym := range wl.quotes {
		if quotes[sym] == nil {
			s.forgetPrice(sym)
		}
	}
	for sym, q := range quotes {
		// A new price of a quote is the symbol's price from now on, until the chart's feed has a newer one:
		// the browser's onPrice.
		if q != wl.quotes[sym] {
			s.setPrice(sym, q.last())
		}
		if q.flashFrom >= 0 && !q.lit && q.flashAt.IsZero() {
			q.flashAt = now.Add(wlFlashDelay)
			if wl.flashDue.IsZero() || q.flashAt.Before(wl.flashDue) {
				wl.flashDue = q.flashAt
			}
		}
	}
	wl.quotes, wl.stale = quotes, true
}

// watchQuotes takes what the goroutine handed over, and stops it while the panel is closed. It runs
// before the panel's events; layoutWatchlist has the goroutine fetch for the rows it shows.
func (s *Shell) watchQuotes(now time.Time, open bool) {
	wl := &s.watchlist
	wl.now = now
	if !open {
		wl.feed.stop()
		return
	}
	if q, ok := wl.feed.take(); ok {
		s.applyQuotes(now, q)
	}
}

// flashFrame asks for a frame when the next flash is due, once: the frame at that time asks for the one
// after it, if there is one.
func (s *Shell) flashFrame(gtx layout.Context) {
	wl := &s.watchlist
	if wl.flashDue.IsZero() {
		return
	}
	if gtx.Now.Before(wl.flashDue) {
		gtx.Execute(op.InvalidateCmd{At: wl.flashDue})
		return
	}
	wl.flashDue = time.Time{}
	for _, m := range []map[string]*wlQuote{wl.quotes, wl.fed} {
		for _, q := range m {
			if q.flashFrom >= 0 && !q.lit && gtx.Now.Before(q.flashAt) && (wl.flashDue.IsZero() || q.flashAt.Before(wl.flashDue)) {
				wl.flashDue = q.flashAt
			}
		}
	}
	if !wl.flashDue.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: wl.flashDue})
	}
}

// signed is a number's text with tradingview.com's signs: none before a number that isn't below zero, and
// U+2212 before one that is.
func signed(s string) string {
	if len(s) > 0 && s[0] == '+' {
		return s[1:]
	}
	if len(s) > 0 && s[0] == '-' {
		return "−" + s[1:]
	}
	return s
}

// rowQuote is what the row of sym shows: its quote, with the price of the chart's live feed when that has
// one (Shell.price), as today's browser version shows app.prices before a quote's. The texts of such a row
// are made here, on the UI thread, once for each price the feed brings: only the chart's symbol has one.
func (s *Shell) rowQuote(sym string) *wlQuote {
	wl := &s.watchlist
	q := wl.quotes[sym]
	p, ok := s.price(sym)
	// Outside regular hours the row is the regular session's close and change, as tradingview.com's is also
	// beside a chart with extended hours, whose last bar is a pre- or post-market trade.
	if !ok || q != nil && (q.price == p || q.session != "") {
		delete(wl.fed, sym)
		return q
	}
	prev := math.NaN()
	if q != nil {
		prev = q.prev
	}
	old := wl.fed[sym]
	if old != nil && old.price == p && sameNumber(old.prev, prev) && (q == nil || old.fresh == q.fresh) {
		return old
	}
	shown := old
	if shown == nil {
		shown = q
	}
	f := feedQuote(sym, p, q, shown)
	if f.flashFrom >= 0 && !f.lit {
		f.flashAt = wl.now.Add(wlFlashDelay)
		if wl.flashDue.IsZero() || f.flashAt.Before(wl.flashDue) {
			wl.flashDue = f.flashAt
		}
	}
	wl.fed[sym] = f
	return f
}

// feedQuote is the row of sym, whose price p is the chart's: the change from q's close before, when there is
// a quote that has one, worked out for p, as tradingview.com's row and its chart's legend move together;
// without one, the price alone. shown is what the row showed before.
func feedQuote(sym string, p float64, q, shown *wlQuote) *wlQuote {
	if q != nil {
		return quoteFrom(sym, p, q.prev, (p-q.prev)/q.prev*100, q.fresh, shown)
	}
	f := &wlQuote{price: p, prev: math.NaN(), change: math.NaN(), pct: math.NaN(), flashFrom: -1}
	f.text = [wlCols]string{wlLast: priceText(sym, p), wlChg: wlNoQuote, wlPct: wlNoQuote}
	f.flashAfter(shown)
	return f
}

// LiveQuoter is a Data whose quotes also come live, from the app's hub (stage 4, PR 13, T77): LiveQuotes has
// out called with the quotes of symbols that changed, on any goroutine, until the feed is stopped. A Binance
// symbol is its 24-hour ticker stream; every other symbol is in the hub's one batch request every 5 seconds,
// which every window and page share. A Data that isn't one, or returns nil, has its rows polled.
//
// It is an interface of its own, not a method of Data, so that a Data without live quotes (the page's today,
// the tests' fakes) needn't have one.
type LiveQuoter interface {
	LiveQuotes(symbols []string, out func(map[string]Quote)) Feed
}

// wlGather is how long live quotes are gathered before the rows get them (P): a busy list asks for a frame
// at most four times a second, besides its digits' colour.
const wlGather = 250 * time.Millisecond

// liveLoop is fetchLoop for live quotes: the symbols on screen are subscribed, while the window can be
// seen, and what comes is gathered for wlGather, made into the rows' texts here and handed over. The tick only
// looks whether the window can be seen.
func (f *quoteFeed) liveLoop(ctx context.Context, lq LiveQuoter, run uint, ask quoteAsk, want <-chan quoteAsk, last map[string]*wlQuote) {
	tick, stop := f.ticker(quoteEvery)
	defer stop()
	measure := f.measurer()
	var (
		mu      sync.Mutex
		pending = map[string]Quote{}
		came    = make(chan struct{}, 1)
		feed    Feed
		on      []string // the symbols feed has
	)
	unsubscribe := func() {
		if feed != nil {
			feed.Stop()
			feed, on = nil, nil
		}
	}
	defer unsubscribe()
	hand := func(next map[string]*wlQuote, changed bool) {
		if changed {
			last = next
		}
		f.mu.Lock()
		wake := false
		if f.run == run {
			if changed {
				f.batch, wake = next, true
			}
			f.answered = slices.Clone(on)
		}
		f.mu.Unlock()
		if wake {
			f.wake()
		}
	}
	for {
		visible := f.visible == nil || f.visible()
		f.skipped.Store(!visible)
		switch {
		case !visible:
			unsubscribe()
		case len(ask.syms) == 0:
			unsubscribe()
		case feed == nil || !sameSet(on, ask.syms):
			// The new rows are subscribed before the old ones are let go: a symbol in both stays in the hub,
			// with its last price, its stream and its place in the batch. What the old feed still sends is
			// left out by on.
			next := slices.Clone(ask.syms)
			nf := lq.LiveQuotes(next, func(m map[string]Quote) {
				mu.Lock()
				for k, v := range m {
					pending[k] = v
				}
				mu.Unlock()
				select {
				case came <- struct{}{}:
				default:
				}
			})
			if nf == nil { // no live quotes after all: poll
				unsubscribe()
				f.fetchLoop(ctx, f.data, run, ask, want, last)
				return
			}
			unsubscribe()
			feed, on = nf, next
		}
		select {
		case <-ctx.Done():
			return
		case ask = <-want:
			// What is kept may have changed: quotes of symbols in no list are forgotten.
			hand(makeQuotes(nil, append(slices.Clone(ask.keep), ask.syms...), nil, last, measure))
		case <-tick:
		case <-came:
			select { // more come meanwhile
			case <-ctx.Done():
				return
			case <-time.After(wlGather):
			}
			mu.Lock()
			got := pending
			pending = map[string]Quote{}
			mu.Unlock()
			syms := make([]string, 0, len(got))
			for sym := range got {
				if slices.Contains(on, sym) {
					syms = append(syms, sym)
				}
			}
			hand(makeQuotes(syms, append(slices.Clone(ask.keep), ask.syms...), got, last, measure))
		}
	}
}
