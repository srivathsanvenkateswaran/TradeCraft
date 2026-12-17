package providers

// The bar store (internal/barstore) behind the chains. A link of a source whose bars are kept reads the
// store first: when the store has the bars a chart needs up to its newest ones, the source is asked only for
// those after the last stored bar, and a page before a time that the store has whole asks nothing. Whatever
// the source answers is kept, closed bars only, under the source that sent it and the instrument it was
// asked for. A chart is the same series that the source alone would have given: the store's bars are the
// source's own, cut to as many as the source would have sent, and built to the chart's interval by
// finishTf as the source does. Where the store can't say that, the source is asked as it was before.

import (
	"context"
	"errors"
	"log"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tradecraft/internal/barstore"
	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// storeLink is how a link's bars are kept.
type storeLink struct {
	// source is the store's source of the link's bars; pick, when set, names it before the source is asked
	// (Binance's link, which Binance.US may answer).
	source string
	pick   func() string
	// also are the other sources that may answer the link (binance-us), whose answer says so.
	also []string
	// symbol is the instrument as the source is asked for it.
	symbol string
	// natives are the source's own intervals in order: a chart's interval is built from the longest that
	// divides it (series.NativeBase), and only 1s, 1m, 1h and 1D are kept.
	natives []string
	// want is how many bars of base the source asks for a chart of limit bars on tf.
	want func(base, tf string, limit int) int
	// bases, when set, are the only intervals of the source that are kept (Yahoo's days).
	bases []string
	// since, when set, is the oldest time that the source's answer for want bars before end (0: none) has at
	// now: Yahoo's range, or its window.
	since func(base string, end int64, want int, now time.Time) int64
	// deep: Binance Vision's monthly files have the source's older bars too (Binance spot): a page before a time
	// reads them where the store has none of the source's own, and asks Vision for the months it lacks.
	deep bool
	// ranged: asked without an end, the source sends a range whatever the limit (Yahoo's range=), so the
	// newest bars are asked for with an end after now.
	ranged bool
	// shape, when set, is what of bars, the source's own before end (0: none), it would send for want bars:
	// those of the windows that Coinbase asks until it has them.
	shape func(base string, bars []series.Candle, end int64, want int, now time.Time) []series.Candle
}

// wantPlus is the want of a source that asks for limit bars of tf and one bar of tf more (Binance).
func wantPlus(base, tf string, limit int) int {
	r := ratioFor(tf, base)
	return min(limit*r+r, series.MaxBars)
}

// overlap is how many stored bars the newest bars asked of a source include, to see whether it changed them.
const overlap = 5

// keptIntervals are the intervals the store keeps.
var keptIntervals = map[string]int64{"1s": 1, "1m": 60, "1h": 3600, "1D": 86400}

// ---------- what a source answered ----------

// rawAnswer is one answer of a source as it sent it: bars of the base interval, before finishTf builds
// another interval and before a limit cuts them, and what the request was. See barstore.Answer.
type rawAnswer struct {
	source           string // the store's source when it isn't the link's: binance-us
	base             string
	from, to         int64
	noStart, noEnd   bool
	cutOld, cutNew   bool
	bars             []series.Candle
	noPrice          []int64
	begins           int64 // when the symbol was first traded, as the source says it (see SetBegins)
	newest           int64 // a later bar's open than the answer's, that the source was seen to have (barstore.Answer.Newest)
	hasBegin, broken bool  // broken: the answer can't be kept (pages from two exchanges)
}

type tapKey struct{}

// tap is the answers that the sources of one request sent.
type tap struct {
	mu      sync.Mutex
	answers []rawAnswer
}

// tapped is ctx with a tap that the sources' answers go to.
func tapped(ctx context.Context) (context.Context, *tap) {
	t := &tap{}
	return context.WithValue(ctx, tapKey{}, t), t
}

// tapAnswer gives a source's answer to the store, when the request is one whose bars are kept.
func tapAnswer(ctx context.Context, a rawAnswer) {
	if t, ok := ctx.Value(tapKey{}).(*tap); ok {
		t.mu.Lock()
		t.answers = append(t.answers, a)
		t.mu.Unlock()
	}
}

func (t *tap) take() []rawAnswer {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := t.answers
	t.answers = nil
	return out
}

// ---------- the store and what is kept ----------

// keeper keeps answers in the store after the chart has its bars: one at a time, in the order they came, on
// a goroutine of its own. In the CLI they are held until KeepHeld.
type keeper struct {
	s      *barstore.Store
	held   bool
	unhook func() // takes out its Forget hook

	mu      sync.Mutex
	queue   []keepJob
	running bool
	idle    *sync.Cond
	lastSec map[barstore.Key]time.Time // when 1s bars were last kept
	changed map[string]bool            // "<source>/<symbol>" seen changed, while held: the store isn't read

	visionQueue   []visionJob
	visionSeen    map[visionJob]bool // asked once in this process, whatever came of it
	visionRunning bool
	visionStop    context.Context // done once the store is taken away: Vision's downloads end
	stopVision    context.CancelFunc
}

// keepJob is one answer to keep, and the begin it says, if any.
type keepJob struct {
	k        barstore.Key
	a        barstore.Answer
	begins   int64
	hasBegin bool
	forget   bool   // forget k's symbol at k's source, before what comes after it
	interval bool   // with forget: k's interval only
	clear    string // clear where the symbols of this source begin
}

var storeNow atomic.Pointer[keeper]

// SetStore puts s behind the charts' chains, or takes the store away with nil, after what was on its way to
// the old one is kept. Answers are kept on a goroutine, after the chart has its bars. The caller holds the
// data folder's lock while s is set: s refuses changes without it, and the answers are then lost.
func SetStore(s *barstore.Store) { setStore(s, false) }

// SetStoreHeld is SetStore for a process that holds the data folder's lock only for a moment (the CLI): its
// answers are held in memory until KeepHeld, which it calls under the lock.
func SetStoreHeld(s *barstore.Store) { setStore(s, true) }

func setStore(s *barstore.Store, held bool) {
	var k *keeper
	if s != nil {
		k = &keeper{s: s, held: held, lastSec: map[barstore.Key]time.Time{}, changed: map[string]bool{}}
		k.idle = sync.NewCond(&k.mu)
		k.visionStop, k.stopVision = context.WithCancel(context.Background())
		// A removed key's bars go with it. The CLI removes a key under the folder's lock; without it, the
		// key is the app's to remove, and so are its bars.
		k.unhook = OnForget(func(source string) error {
			if err := s.Forget(source); err != nil && !(held && errors.Is(err, barstore.ErrNotWriter)) {
				return err
			}
			return nil
		})
	}
	if old := storeNow.Swap(k); old != nil {
		old.stopVision() // what is queued for Vision is dropped, and a download under way ends
		old.wait()
		if old.unhook != nil {
			old.unhook()
		}
	}
}

// keyChangedStore forgets where the symbols of a source whose key or plan changed begin: the new one may
// reach further back.
func keyChangedStore(id string) {
	if k := storeNow.Load(); k != nil && !k.held {
		k.add(keepJob{clear: id}) // it looks through the whole store: not in the request that changed the key
	}
	if fn := fillKeys.Load(); fn != nil {
		(*fn)(id)
	}
}

// keyArrivedStore starts the fill again for a key that the keychain gave only after the start.
func keyArrivedStore(id string) {
	if fn := fillKeys.Load(); fn != nil {
		(*fn)(id)
	}
}

var fillKeys atomic.Pointer[func(id string)]

// OnFillKeyChanged has fn called when the key of one of the background fill's sources was set, changed or
// removed, so that the fill asks the sources that have keys now; nil stops it.
func OnFillKeyChanged(fn func()) {
	if fn == nil {
		fillKeys.Store(nil)
		return
	}
	f := func(id string) {
		if id == "tiingo" || id == "massive" || id == "polygon" {
			fn()
		}
	}
	fillKeys.Store(&f)
}

// ---------- the background fill ----------

// Wanter is what fills the store in the background (barstore.Filler).
type Wanter interface{ Want(symbol, reason string) }

type wanterBox struct{ w Wanter }

var fillNow atomic.Pointer[wanterBox]

// SetFiller is what Want asks; nil for none.
func SetFiller(w Wanter) {
	if w == nil {
		fillNow.Store(nil)
		return
	}
	fillNow.Store(&wanterBox{w})
}

type hostKey struct{}

// ForHost is ctx of a request of the computer TradeCraft runs on, which Want works for.
func ForHost(ctx context.Context) context.Context { return context.WithValue(ctx, hostKey{}, true) }

// Want asks the background fill for the daily history of rawSymbol, which the user wants for reason
// ("chart", "watchlist", "screener" or "backtest"). The fill's sources, Tiingo and Massive, have US stocks
// and ETFs only, so other symbols are no work for it, and only the host's requests (ForHost) are. It doesn't
// wait.
func Want(ctx context.Context, rawSymbol, reason string) {
	b := fillNow.Load()
	if b == nil {
		return
	}
	if host, _ := ctx.Value(hostKey{}).(bool); !host {
		return // a paired browser's charts would spend the host's budgets (Tiingo's 500 symbols a month)
	}
	s, err := Resolve(ctx, rawSymbol)
	if err != nil || classOf(s) != USStock {
		return
	}
	b.w.Want(s.Ticker, reason)
}

// FlushStore waits until every answer on its way to the store is kept, and the months asked of Binance Vision
// (not those that KeepHeld keeps).
func FlushStore() {
	if k := storeNow.Load(); k != nil {
		k.wait()
	}
}

// HeldAnswers is how many answers wait for KeepHeld.
func HeldAnswers() int {
	k := storeNow.Load()
	if k == nil || !k.held {
		return 0
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.queue)
}

// KeepHeld keeps the answers SetStoreHeld held, and is how many it kept. The caller holds the data folder's
// lock. Without it they are dropped: nothing older than this process is lost, and the next command asks again.
func KeepHeld() int {
	k := storeNow.Load()
	if k == nil || !k.held {
		return 0
	}
	k.mu.Lock()
	jobs := k.queue
	k.queue = nil
	k.mu.Unlock()
	n := 0
	for _, j := range jobs {
		if k.do(j) {
			n++
		}
	}
	return n
}

func (k *keeper) wait() {
	k.mu.Lock()
	for k.running || k.visionRunning {
		k.idle.Wait()
	}
	k.mu.Unlock()
}

// markChanged has the CLI forget k's symbol when it keeps, and read none of its bars meanwhile.
func (k *keeper) markChanged(key barstore.Key) {
	k.mu.Lock()
	k.changed[key.Source+"/"+key.Symbol] = true
	k.mu.Unlock()
	k.add(keepJob{k: key, forget: true})
}

func (k *keeper) seenChanged(key barstore.Key) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.changed[key.Source+"/"+key.Symbol] || k.changed[key.Source+"/"+key.Symbol+"/"+key.Interval]
}

// markIntervalChanged is markChanged for k's interval alone.
func (k *keeper) markIntervalChanged(key barstore.Key) {
	k.mu.Lock()
	k.changed[key.Source+"/"+key.Symbol+"/"+key.Interval] = true
	k.mu.Unlock()
	k.add(keepJob{k: key, forget: true, interval: true})
}

// add queues jobs, after what is queued.
func (k *keeper) add(jobs ...keepJob) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	for _, j := range jobs {
		// An answer a second would wait for the disk each second: 1s bars are kept a minute apart, and those
		// in between are asked again when they are wanted.
		if j.k.Interval == "1s" {
			if now.Sub(k.lastSec[j.k]) < time.Minute {
				continue
			}
			k.lastSec[j.k] = now
		}
		k.queue = append(k.queue, j)
	}
	if k.held || k.running || len(k.queue) == 0 {
		return
	}
	k.running = true
	go k.run()
}

func (k *keeper) run() {
	for {
		k.mu.Lock()
		if len(k.queue) == 0 {
			k.running = false
			k.idle.Broadcast()
			k.mu.Unlock()
			return
		}
		j := k.queue[0]
		k.queue = k.queue[1:]
		k.mu.Unlock()
		k.do(j)
	}
}

// do keeps one answer, and is whether it was kept. An answer of a source forgotten since, or one this
// process may not write, is dropped without a word; anything else is logged, as the chart has its bars.
func (k *keeper) do(j keepJob) bool {
	if j.clear != "" {
		err := k.s.ClearBegins(j.clear)
		if err != nil && !quiet(err) {
			log.Printf("couldn't clear where %s's bars begin: %v", j.clear, err)
		}
		return err == nil
	}
	if j.forget {
		forget := func() error { return k.s.ForgetSymbol(j.k.Source, j.k.Symbol) }
		if j.interval {
			forget = func() error { return k.s.ForgetInterval(j.k) }
		}
		err := forget()
		if err != nil && !quiet(err) {
			log.Printf("couldn't forget %s's bars of %s: %v", j.k.Source, j.k.Symbol, err)
		}
		return err == nil
	}
	err := k.s.Keep(j.k, j.a)
	if err == nil && j.hasBegin {
		if err := k.s.SetBegins(j.k, j.begins, j.a.Ticket); err != nil && !quiet(err) {
			storeDebug("%s %s %s doesn't begin at %d: %v", j.k.Source, j.k.Symbol, j.k.Interval, j.begins, err)
		}
	}
	if err != nil && !quiet(err) {
		log.Printf("couldn't keep %s's %s bars of %s: %v", j.k.Source, j.k.Interval, j.k.Symbol, err)
	}
	return err == nil
}

func quiet(err error) bool {
	return errors.Is(err, barstore.ErrForgotten) || errors.Is(err, barstore.ErrNotWriter)
}

// storeDebug logs what the store did for a chart when TRADECRAFT_DEBUG is set.
func storeDebug(format string, a ...any) {
	if os.Getenv("TRADECRAFT_DEBUG") != "" {
		log.Printf("bar store: "+format, a...)
	}
}

// ---------- a chain's link through the store ----------

// throughStore is l, the i-th link that bars makes for a, reading the store first when its bars are kept.
func throughStore(a barsAsk, l link, i int, bars func(a barsAsk) []link) link {
	k := storeNow.Load()
	if l.store == nil || k == nil || extended(a.ctx) {
		// A request with the pre- and post-market sessions is the source's own: the store's key has no
		// session, and its bars are the regular one's.
		return l
	}
	base := series.NativeBase(a.tf, l.store.natives)
	if _, ok := keptIntervals[base]; !ok || l.store.bases != nil && !slices.Contains(l.store.bases, base) {
		return l // 4h and weekly bars stay the source's own
	}
	r := &storeRead{k: k, a: a, l: l, i: i, bars: bars, base: base}
	l.fn = r.fetch
	return l
}

// storeRead is one chart's request through the store.
type storeRead struct {
	k    *keeper
	a    barsAsk
	l    link
	i    int
	bars func(a barsAsk) []link
	base string

	tickets map[string]barstore.Ticket // by source, from before the source was asked
}

func (r *storeRead) key(source string) barstore.Key {
	return barstore.Key{Source: source, Symbol: r.l.store.symbol, Interval: r.base}
}

// sources is the link's sources, the one it reads first.
func (r *storeRead) sources() []string {
	sl := r.l.store
	first := sl.source
	if sl.pick != nil {
		first = sl.pick()
	}
	out := []string{first}
	for _, s := range append([]string{sl.source}, sl.also...) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// takeTickets reads a ticket for each of the link's sources: the answer asked for after it is kept only if
// none of them was forgotten meanwhile.
func (r *storeRead) takeTickets() {
	r.tickets = map[string]barstore.Ticket{}
	for _, src := range r.sources() {
		if f, err := r.k.s.Read(r.key(src), 0, 0); err == nil {
			r.tickets[src] = f.Ticket
		}
	}
}

// ask asks the link's source for a, with the answers it sends noted, and is its bars and the answers.
func (r *storeRead) ask(a barsAsk) ([]series.Candle, []rawAnswer, error) {
	ctx, t := tapped(a.ctx)
	a.ctx = ctx
	links := r.bars(a)
	if r.i >= len(links) || links[r.i].name != r.l.name || links[r.i].store == nil || links[r.i].store.symbol != r.l.store.symbol {
		return nil, nil, errLinksChanged
	}
	bars, err := links[r.i].fn()
	return bars, t.take(), err
}

// fetch is the link's bars, read from the store and asked of the source.
func (r *storeRead) fetch() ([]series.Candle, error) {
	sec := keptIntervals[r.base]
	now := time.Now()
	end := r.a.end
	upTo := end
	if end <= 0 {
		upTo = now.Unix() + sec
	}
	src := r.sources()[0]
	k := r.key(src)
	if r.k.seenChanged(k) {
		r.takeTickets()
		return r.whole() // the CLI saw it change, and forgets it when it keeps
	}
	r.takeTickets()
	want := r.l.store.want(r.base, r.a.tf, r.a.limit)
	var also []barstore.Key
	deep := r.l.store.deep && src == r.l.store.source && r.base != "1s"
	if deep {
		also = append(also, barstore.Key{Source: barstore.VisionSource, Symbol: k.Symbol, Interval: k.Interval})
	}
	old, tail, reached, ok := readBack(r.k.s, k, also, upTo, want)
	if deep && end > 0 && (!ok || len(old) < want && !reached) && !r.k.held {
		r.k.vision(k.Symbol, k.Interval, upTo-int64(want)*sec*3/2, upTo)
	}
	if !ok {
		storeDebug("%s %s %s: the store hasn't the bars before %d, so the source is asked for all", k.Source, k.Symbol, k.Interval, upTo)
		return r.whole()
	}
	if len(old) < want && !reached && (tail >= upTo || len(old)+int((upTo-tail)/sec)+1 < want) {
		return r.whole() // the store hasn't enough of the bars before the newest
	}
	if tail >= upTo { // all from the store
		storeDebug("%s %s %s: %d bars from the store, none asked", k.Source, k.Symbol, k.Interval, len(old))
		if reached && len(old) < want {
			ranOut(r.a.ctx)
		}
		return finishFor(r.a.ctx, r.cut(old, end, now), r.base, r.a.tf, r.a.limit), nil
	}
	// The newest bars are asked from a few stored ones back: a source that applies a split a few bars late
	// (Yahoo's day after it) changed those, which says that the stored ones are from before it.
	lastOld := tail
	if len(old) > 0 {
		lastOld = old[max(0, len(old)-overlap)].Time
	}
	n := int((min(upTo, now.Unix()+1)-1-lastOld)/sec) + 1 // those stored bars and the ones after them
	if n >= want || len(old) == 0 {
		return r.whole()
	}
	a := r.a
	a.tf, a.limit = r.base, n
	if r.l.store.ranged && a.end <= 0 {
		a.end = upTo
	}
	d, _ := r.a.ctx.Value(depthKey{}).(*depth)
	newest, answers, err := r.ask(a)
	if d != nil {
		d.ranOut = false // a short newest page says nothing of the symbol's first bar
	}
	if err != nil {
		return nil, err
	}
	storeDebug("%s %s %s: %d bars from the store, the newest %d asked of the source", k.Source, k.Symbol, k.Interval, len(old), n)
	for _, x := range answers {
		from := x.source
		if from == "" {
			from = r.l.store.source
		}
		if from != src || x.broken {
			// Another exchange answered than the one that was read (Binance.US): what it sent is kept, and the
			// chart is its own answer alone.
			r.keepAll(answers)
			return r.whole()
		}
	}
	if len(newest) == 0 || newest[0].Time > lastOld {
		r.keepAll(answers)
		return r.whole() // the newest bars don't reach the stored ones
	}
	if changed(old, newest) {
		// A split, or a source that corrected its past: what is stored of the symbol goes.
		log.Printf("%s's %s bars of %s changed since they were kept, so they are fetched again", k.Source, k.Interval, k.Symbol)
		if r.k.held {
			r.k.markChanged(k)
		} else if err := r.k.s.ForgetSymbol(k.Source, k.Symbol); err != nil && !quiet(err) {
			log.Printf("couldn't forget %s's bars of %s: %v", k.Source, k.Symbol, err)
		}
		r.takeTickets()
		return r.whole()
	}
	r.keepAll(answers)
	i, _ := slices.BinarySearchFunc(old, newest[0].Time, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
	merged := append(slices.Clip(old[:i]), newest...)
	if len(merged) < want && !reached {
		return r.whole()
	}
	merged = last(merged, want)
	merged = r.cut(merged, end, now)
	if reached && len(merged) < want {
		ranOut(r.a.ctx)
	}
	return finishFor(r.a.ctx, merged, r.base, r.a.tf, r.a.limit), nil
}

// cut is bars without those the source's own answer at now wouldn't have.
func (r *storeRead) cut(bars []series.Candle, end int64, now time.Time) []series.Candle {
	if end > 0 {
		bars = slices.DeleteFunc(slices.Clone(bars), func(c series.Candle) bool { return c.Time >= end })
	}
	if r.l.store.shape != nil {
		bars = r.l.store.shape(r.base, bars, end, r.l.store.want(r.base, r.a.tf, r.a.limit), now)
	}
	if r.l.store.since != nil {
		from := r.l.store.since(r.base, end, r.l.store.want(r.base, r.a.tf, r.a.limit), now)
		i, _ := slices.BinarySearchFunc(bars, from, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
		bars = bars[i:]
	}
	return bars
}

// whole asks the source for the chart as it did without the store, and keeps what it sent.
func (r *storeRead) whole() ([]series.Candle, error) {
	bars, answers, err := r.ask(r.a)
	if err != nil && errors.Is(err, errLinksChanged) {
		return r.l.fn()
	}
	r.keepAll(answers)
	return bars, err
}

var errLinksChanged = errors.New("the source's links changed")

// keepAll queues the source's answers for the store.
func (r *storeRead) keepAll(answers []rawAnswer) {
	var jobs []keepJob
	for _, x := range answers {
		if x.broken || x.base != r.base {
			continue
		}
		src := x.source
		if src == "" {
			src = r.l.store.source
		}
		t, ok := r.tickets[src]
		if !ok {
			continue
		}
		jobs = append(jobs, keepJob{
			k: r.key(src),
			a: barstore.Answer{Ticket: t, From: x.from, To: x.to, NoStart: x.noStart, NoEnd: x.noEnd, Bars: x.bars,
				CutOld: x.cutOld, CutNew: x.cutNew, NoPrice: x.noPrice, Newest: x.newest,
				Fresh: linkFreshness(r.l, r.a.s, r.a.class, r.a.tf)},
			begins: x.begins, hasBegin: x.hasBegin,
		})
	}
	r.k.add(jobs...)
}

// changed is whether a bar of newest that is stored too has other prices than the stored one: more than a
// rounding apart.
func changed(old, newest []series.Candle) bool {
	for _, c := range newest {
		i, ok := slices.BinarySearchFunc(old, c.Time, func(o series.Candle, t int64) int { return cmpInt(o.Time, t) })
		if !ok {
			continue
		}
		o := old[i]
		for _, p := range [...][2]float64{{o.Open, c.Open}, {o.Close, c.Close}} {
			if math.Abs(p[0]-p[1]) > 0.005*math.Max(math.Abs(p[0]), math.Abs(p[1])) {
				return true
			}
		}
	}
	return false
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// readBack is the last want bars of k before upTo that the store has with nothing missing between them and
// tail, the start of what it doesn't have before upTo (upTo when it has all). They are fewer than want when
// the store doesn't have those before them, or when reached: the store knows them to be the symbol's first
// bars. ok is false when nothing is stored near upTo.
func readBack(s *barstore.Store, k barstore.Key, also []barstore.Key, upTo int64, want int) (old []series.Candle, tail int64, reached, ok bool) {
	sec := keptIntervals[k.Interval]
	span := int64(want) * sec * 2
	for range 12 {
		from := upTo - span
		if from < -4e9 {
			from = -4e9
		}
		f, err := readKeys(s, k, also, from, upTo)
		if err != nil {
			return nil, 0, false, false
		}
		holes := f.Holes
		tail = upTo
		if n := len(holes); n > 0 && holes[n-1][1] >= upTo {
			tail = holes[n-1][0]
			holes = holes[:n-1]
		}
		if tail <= from {
			return nil, 0, false, false // nothing is stored near upTo
		}
		start := from
		if n := len(holes); n > 0 {
			start = holes[n-1][1]
		}
		i, _ := slices.BinarySearchFunc(f.Bars, start, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
		j, _ := slices.BinarySearchFunc(f.Bars, tail, func(c series.Candle, t int64) int { return cmpInt(c.Time, t) })
		bars := f.Bars[i:j]
		if len(bars) >= want {
			return bars[len(bars)-want:], tail, false, true
		}
		if len(holes) > 0 {
			// A hole before them: they are enough when the newest bars make up the rest.
			return bars, tail, false, true
		}
		if b, ok := s.Begins(k); ok && b >= from {
			return bars, tail, true, true
		}
		if from == -4e9 {
			return nil, 0, false, false
		}
		span *= 4
	}
	return nil, 0, false, false
}

// readKeys is Read of k, with what the store doesn't have of it read from also in turn: Binance Vision's
// months of Binance's bars.
func readKeys(s *barstore.Store, k barstore.Key, also []barstore.Key, from, to int64) (barstore.Found, error) {
	f, err := s.Read(k, from, to)
	if err != nil || len(also) == 0 || len(f.Holes) == 0 {
		return f, err
	}
	var holes [][2]int64
	bars := f.Bars
	for _, h := range f.Holes {
		g, err := readKeys(s, also[0], also[1:], h[0], h[1])
		if err != nil || len(g.Bars) == 0 {
			holes = append(holes, h)
			continue
		}
		bars = append(bars, g.Bars...)
		holes = append(holes, g.Holes...)
	}
	slices.SortStableFunc(bars, func(a, b series.Candle) int { return cmpInt(a.Time, b.Time) })
	f.Bars = dedupe(bars)
	f.Holes = holes
	return f, nil
}

// ---------- Binance Vision's months ----------

// visionMonths is the most months that one page before a time asks Vision for, and visionQueued the most
// that wait for their download: a browser walking many symbols back doesn't make the server download
// gigabytes.
const (
	visionMonths = 4
	visionQueued = 8
)

type visionJob struct {
	symbol, interval string
	month            time.Time
}

// vision asks Binance Vision for the months of symbol's interval in [from, to) that are over and that the
// store has whole neither from Binance nor from Vision, one file at a time on a goroutine of their own.
func (k *keeper) vision(symbol, interval string, from, to int64) {
	now := time.Now().UTC()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	m := time.Unix(to, 0).UTC()
	m = time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, time.UTC)
	var jobs []visionJob
	for ; m.Unix()+31*86400 > from && len(jobs) < visionMonths; m = m.AddDate(0, -1, 0) {
		end := m.AddDate(0, 1, 0)
		if end.After(thisMonth) || m.Year() < 2017 {
			continue // not over, or before Binance
		}
		f, err := readKeys(k.s, barstore.Key{Source: "binance", Symbol: symbol, Interval: interval},
			[]barstore.Key{{Source: barstore.VisionSource, Symbol: symbol, Interval: interval}}, m.Unix(), end.Unix())
		if err == nil && len(f.Holes) == 0 {
			continue
		}
		jobs = append(jobs, visionJob{symbol, interval, m})
	}
	if len(jobs) == 0 {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.visionSeen == nil {
		k.visionSeen = map[visionJob]bool{}
	}
	for _, j := range jobs {
		if len(k.visionQueue) >= visionQueued {
			break // a page asked later asks again
		}
		if !k.visionSeen[j] {
			k.visionSeen[j] = true
			k.visionQueue = append(k.visionQueue, j)
		}
	}
	if !k.visionRunning && len(k.visionQueue) > 0 {
		k.visionRunning = true
		go k.visionRun()
	}
}

// visionPause is the time between two of Vision's files: its hosts are asked gently.
var visionPause = time.Second

func (k *keeper) visionRun() {
	for {
		k.mu.Lock()
		if len(k.visionQueue) == 0 || k.visionStop.Err() != nil {
			k.visionQueue = nil
			k.visionRunning = false
			k.idle.Broadcast()
			k.mu.Unlock()
			return
		}
		j := k.visionQueue[0]
		k.visionQueue = k.visionQueue[1:]
		k.mu.Unlock()
		ctx := WithPriority(k.visionStop, PriorityBackfill)
		get := func(ctx context.Context, u string) ([]byte, error) { return httpx.Get(ctx, u, nil) }
		err := barstore.Vision(ctx, k.s, get, j.symbol, j.interval, j.month)
		if errors.Is(err, ErrBusy) {
			// Turned away for more urgent requests: a page asked later asks for it again.
			k.mu.Lock()
			delete(k.visionSeen, j)
			k.mu.Unlock()
		}
		if err != nil && !quiet(err) {
			storeDebug("Binance Vision's %s %s of %s: %v", j.symbol, j.interval, j.month.Format("2006-01"), err)
		}
		select {
		case <-k.visionStop.Done():
		case <-time.After(visionPause):
		}
	}
}

// ---------- the screener's daily bars ----------

// dailySources are the sources whose stored daily bars StoredDaily reads, the deepest first.
var dailySources = []string{"tiingo", "massive", "yahoo"}

// StoredDaily is the store's daily bars of US stocks for the screener's technical columns (DailyStore):
// those of one source, Tiingo's if it has any, then Massive's, then Yahoo's.
type StoredDaily struct{}

// tickerOf is the ticker that the store keeps a US stock under ("US:AAPL" is AAPL), or "" for another market.
func tickerOf(symbol string) string {
	ex, t, ok := strings.Cut(symbol, ":")
	switch {
	case !ok:
		return symbol
	case ex == "US":
		return t
	}
	return ""
}

// Daily is symbol's stored daily bars, oldest first, from one source; none without a store or bars.
func (StoredDaily) Daily(symbol string) []series.Candle {
	k := storeNow.Load()
	t := tickerOf(symbol)
	if k == nil || t == "" {
		return nil
	}
	now := time.Now().Unix()
	for _, src := range dailySources {
		f, err := k.s.Read(barstore.Key{Source: src, Symbol: t, Interval: "1D"}, now-40*365*86400, now+86400)
		if err == nil && len(f.Bars) > 0 {
			return f.Bars
		}
	}
	return nil
}

// Want queues symbol for the background fill, for a screen of the host's only: a paired page's screen of a
// thousand rows would spend the host's Tiingo symbols.
func (StoredDaily) Want(ctx context.Context, symbol, reason string) {
	b := fillNow.Load()
	if host, _ := ctx.Value(hostKey{}).(bool); b == nil || !host {
		return
	}
	if t := tickerOf(symbol); t != "" {
		b.w.Want(t, reason)
	}
}
