package barstore

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"time"
)

// The background fill: daily bars from the sources that serve no chart on screen (Tiingo, Massive), fetched for
// the symbols the user charts, watches, screens or backtests, so that deep daily history is stored before it is
// asked for.

// BackgroundSource is a source the Filler fetches daily bars from (Tiingo, Massive). It waits on its own
// limiter at backfill priority, so Daily may take long or fail with a budget error.
type BackgroundSource interface {
	ID() string // the store's source: "tiingo", "massive"
	// Daily is symbol's daily bars that open in [from, to), UTC seconds; to 0 is up to now.
	Daily(ctx context.Context, symbol string, from, to int64) (DailyAnswer, error)
}

// DailyAnswer is what a background source sent.
type DailyAnswer struct {
	Answer Answer  // as Keep takes it, without Ticket: the Filler gives it the one of its Read
	Splits []int64 // the days of splits that the answer has
}

// FillProgress is one fetch of the fill: "Loading 1996 to 2026 from Tiingo". Done is how much of the symbol's
// sources are done, from 0 to 1.
type FillProgress struct {
	Symbol, Source string
	From, To       int64
	Done           float64
}

// fillYears is how far back the fill reaches.
const fillYears = 30

// maxQueue is the most symbols waiting to be filled: past it, the least urgent newest one goes.
const maxQueue = 200

// maxFailures is how often a symbol's fill may fail before it is let go, until it is wanted again.
const maxFailures = 5

// ErrUnknownSymbol is a background source's error for a symbol it doesn't have (Tiingo's 404). It isn't
// asked for that symbol again while the process runs.
var ErrUnknownSymbol = errors.New("the source doesn't have this symbol")

// Budgeted is a BackgroundSource with a budget of its own that only some reasons may spend: Tiingo keeps a
// share of its month's symbols for the charts and watchlists.
type Budgeted interface {
	// Room is whether symbol may be asked for now, for reason.
	Room(symbol, reason string) bool
}

// reasons orders what a symbol is wanted for: what the user looks at first.
var reasons = map[string]int{"chart": 0, "watchlist": 1, "backtest": 2, "screener": 3}

type wanted struct {
	symbol string
	rank   int
	seq    uint64
	after  time.Time     // not before then, by this computer's clock: a source failed
	wait   time.Duration // how long the next failure waits
	fails  int
}

// reasonOf is the reason of rank.
func reasonOf(rank int) string {
	for r, n := range reasons {
		if n == rank {
			return r
		}
	}
	return ""
}

// Filler fetches daily bars from background sources for wanted symbols. Its methods can be called from any
// goroutine; Want never waits.
type Filler struct {
	s       *Store
	sources []BackgroundSource
	now     func() time.Time
	retry   time.Duration // the first wait after a failure; it doubles up to an hour

	mu       sync.Mutex
	queue    []*wanted
	seq      uint64
	filled   map[string]time.Time // when a symbol was last filled
	unknown  map[string]bool      // "<source> <symbol>" that the source doesn't have
	paused   bool                 // the store can't be changed by this process: until the next Want
	progress *FillProgress

	wake   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

// NewFiller is a Filler of s from sources, in their order. Start starts it.
func NewFiller(s *Store, sources []BackgroundSource) *Filler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Filler{s: s, sources: sources, now: time.Now, retry: time.Minute, filled: map[string]time.Time{}, unknown: map[string]bool{},
		wake: make(chan struct{}, 1), ctx: ctx, cancel: cancel}
}

// Want queues symbol for filling. reason is "chart", "watchlist", "screener" or "backtest": a chart's symbol is
// filled first. A symbol filled in the last 12 hours isn't asked for again.
func (f *Filler) Want(symbol, reason string) {
	if f == nil || symbol == "" || len(f.sources) == 0 {
		return
	}
	rank, ok := reasons[reason]
	if !ok {
		rank = len(reasons)
	}
	f.mu.Lock()
	f.paused = false
	if t, ok := f.filled[symbol]; ok && f.now().Sub(t) < 12*time.Hour {
		f.mu.Unlock()
		return
	}
	if i := slices.IndexFunc(f.queue, func(w *wanted) bool { return w.symbol == symbol }); i >= 0 {
		f.queue[i].rank = min(f.queue[i].rank, rank)
	} else {
		f.seq++
		f.queue = append(f.queue, &wanted{symbol: symbol, rank: rank, seq: f.seq, wait: f.retry})
		if len(f.queue) > maxQueue {
			// The least urgent, and of those the newest, goes: a screen of a thousand rows doesn't push out
			// the charts' symbols.
			worst := 0
			for i, w := range f.queue {
				if w.rank > f.queue[worst].rank || w.rank == f.queue[worst].rank && w.seq > f.queue[worst].seq {
					worst = i
				}
			}
			f.queue = slices.Delete(f.queue, worst, worst+1)
		}
	}
	f.mu.Unlock()
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// Progress is what the fill is fetching now.
func (f *Filler) Progress() []FillProgress {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.progress == nil {
		return nil
	}
	return []FillProgress{*f.progress}
}

// Start starts filling in a goroutine of its own.
func (f *Filler) Start() {
	if f == nil || f.done != nil {
		return
	}
	f.done = make(chan struct{})
	go f.run()
}

// Stop ends the fill, the fetch it is in too, and waits for it.
func (f *Filler) Stop() {
	if f == nil || f.done == nil {
		return
	}
	f.cancel()
	<-f.done
}

// next is the wanted symbol to fill now, or how long until one may be.
func (f *Filler) next() (*wanted, time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.paused || len(f.queue) == 0 {
		return nil, -1
	}
	now := time.Now()
	var best *wanted
	soonest := time.Duration(-1)
	for _, w := range f.queue {
		if d := w.after.Sub(now); d > 0 {
			if soonest < 0 || d < soonest {
				soonest = d
			}
			continue
		}
		if best == nil || w.rank < best.rank || w.rank == best.rank && w.seq < best.seq {
			best = w
		}
	}
	return best, soonest
}

func (f *Filler) run() {
	defer close(f.done)
	for {
		w, d := f.next()
		if w == nil {
			var timer <-chan time.Time
			if d >= 0 {
				timer = time.After(d)
			}
			select {
			case <-f.ctx.Done():
				return
			case <-f.wake:
			case <-timer:
			}
			continue
		}
		err := f.fill(w.symbol, reasonOf(w.rank))
		if f.ctx.Err() != nil {
			return
		}
		f.mu.Lock()
		switch {
		case errors.Is(err, ErrNotWriter):
			f.paused = true // the queue stays for the next Want
		case err != nil:
			w.after = time.Now().Add(w.wait)
			w.wait = min(2*w.wait, time.Hour)
			if w.fails++; w.fails >= maxFailures {
				f.queue = slices.DeleteFunc(f.queue, func(x *wanted) bool { return x == w })
			}
		default:
			f.queue = slices.DeleteFunc(f.queue, func(x *wanted) bool { return x == w })
			f.filled[w.symbol] = f.now()
		}
		f.mu.Unlock()
	}
}

// fill asks each source for what the store lacks of symbol's daily bars. The error is the first source's that
// failed; the others are still asked.
func (f *Filler) fill(symbol, reason string) error {
	defer func() {
		f.mu.Lock()
		f.progress = nil
		f.mu.Unlock()
	}()
	var first error
	for i, src := range f.sources {
		if !f.s.mayWrite() {
			return ErrNotWriter // nothing could be kept: the source's budget isn't spent on it
		}
		f.mu.Lock()
		unknown := f.unknown[src.ID()+" "+symbol]
		f.mu.Unlock()
		if b, ok := src.(Budgeted); unknown || ok && !b.Room(symbol, reason) {
			continue
		}
		err := f.fillFrom(src, symbol, float64(i)/float64(len(f.sources)))
		switch {
		case errors.Is(err, ErrUnknownSymbol):
			f.mu.Lock()
			f.unknown[src.ID()+" "+symbol] = true
			f.mu.Unlock()
		case errors.Is(err, ErrNotWriter) || f.ctx.Err() != nil:
			return err
		case errors.Is(err, ErrForgotten):
		case err != nil:
			log.Printf("couldn't fill %s's daily bars from %s: %v", symbol, src.ID(), err)
			first = cmpOr(first, err)
		}
	}
	return first
}

func cmpOr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// fillFrom fills symbol's holes from src: each one, oldest first, or the whole span from the first when there
// are many. A hole that is only the newest days is left to the next fill.
func (f *Filler) fillFrom(src BackgroundSource, symbol string, done float64) error {
	k := Key{src.ID(), symbol, "1D"}
	now := f.now()
	from, to := now.AddDate(-fillYears, 0, 0).Unix(), now.Unix()
	found, err := f.s.Read(k, from, to)
	if err != nil {
		return err
	}
	holes := found.Holes
	if n := len(holes); n > 0 && holes[n-1][1] >= to && holes[n-1][0] > to-4*86400 {
		holes = holes[:n-1] // a weekend and the day that is forming
	}
	if len(holes) > 3 {
		holes = [][2]int64{{holes[0][0], to}}
	}
	for _, h := range holes {
		end := h[1]
		if end >= to {
			end = 0
		}
		a, err := f.ask(src, symbol, h[0], end, done, found.Ticket)
		if err != nil {
			return err
		}
		if splitIn(a.Splits, found) {
			// The stored bars from before the split have its old prices: they all go, and are asked for again.
			if err := f.s.ForgetSymbol(src.ID(), symbol); err != nil {
				return err
			}
			if found, err = f.s.Read(k, from, to); err != nil {
				return err
			}
			_, err = f.ask(src, symbol, from, 0, done, found.Ticket)
			return err
		}
	}
	return nil
}

// ask asks src for [from, to) and keeps the answer with t.
func (f *Filler) ask(src BackgroundSource, symbol string, from, to int64, done float64, t Ticket) (DailyAnswer, error) {
	shown := to
	if shown == 0 {
		shown = f.now().Unix()
	}
	f.mu.Lock()
	f.progress = &FillProgress{Symbol: symbol, Source: src.ID(), From: from, To: shown, Done: done}
	f.mu.Unlock()
	a, err := src.Daily(f.ctx, symbol, from, to)
	if err != nil {
		return a, err
	}
	a.Answer.Ticket = t
	return a, f.s.Keep(Key{src.ID(), symbol, "1D"}, a.Answer)
}

// splitIn is whether a split happened after a stored bar at a time that wasn't stored: the bars stored before it
// have the prices from before it.
func splitIn(splits []int64, found Found) bool {
	for _, d := range splits {
		before := len(found.Bars) > 0 && found.Bars[0].Time < d
		inHole := slices.ContainsFunc(found.Holes, func(h [2]int64) bool { return h[0] <= d && d < h[1] })
		if before && inHole {
			return true
		}
	}
	return false
}
