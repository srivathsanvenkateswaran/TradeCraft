package live

import (
	"context"
	"sync"
	"time"

	"tradecraft/internal/series"
)

// Conn is an open WebSocket: Dial's on the desktop, the browser's own WebSocket in the page.
type Conn interface {
	Read(ctx context.Context) ([]byte, error) // one text message
	Close()                                   // returns at once; a Read under way returns an error
}

// Deps is what a feed uses of the world outside it, so that tests can fake each part.
type Deps struct {
	Dial    func(ctx context.Context, url string) (Conn, error)                           // Dial below; needed by socket plans only
	Candles func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) // the poll: shell.Data's Candles
	After   func(d time.Duration) <-chan time.Time                                        // time.After
}

// State is how a feed is getting its bars.
type State uint8

const (
	Connecting State = iota // opening a socket, or waiting to open one again
	Streaming               // a socket is open
	Polling                 // asking for the last bars every Plan.Every
)

func (s State) String() string {
	switch s {
	case Connecting:
		return "Connecting"
	case Streaming:
		return "Streaming"
	case Polling:
		return "Polling"
	}
	return "State(?)"
}

// Update is what a feed hands out.
type Update struct {
	Bars  []series.Candle // one for a socket message, up to five for a poll; nil for a change of State only
	State State
}

const (
	reconnectAfter = 3 * time.Second  // after an open socket closes, as the browser waits
	silentFor      = 60 * time.Second // an open socket that says nothing for this long is taken for dead
	pollBars       = 5                // the bars a poll asks for, as the browser asks
)

// Feed keeps one chart up to date until it is stopped.
type Feed struct {
	symbol, tf string
	plan       Plan
	deps       Deps
	out        func(Update)

	cancel  context.CancelFunc
	done    chan struct{}
	mu      sync.Mutex // held while out runs, so that Stop knows out won't be called again
	stopped bool
}

// Start starts a feed for symbol on tf that follows p, and returns at once. out gets each update on the
// feed's goroutine: a change of state as it happens, and the bars as they arrive. Once Stop has returned
// it isn't called again, and it must not call Stop itself. A ctx that is done stops the feed too.
//
// Socket: Hosts are dialled in order with Stream; the first that opens is read, and when none opens the
// feed polls from then on. An open socket that closes, fails a read, or says nothing for 60 s is closed,
// and after 3 s the feed starts over from the first host. The silence rule is the desktop's own: the
// browser is told when the machine wakes from sleep, while a Go socket can stay half-open for minutes.
//
// Poll: every p.Every, the last five bars from d.Candles go out together. A poll that fails, or has no
// bars, sends nothing, and the next tries again.
func Start(ctx context.Context, symbol, tf string, p Plan, d Deps, out func(Update)) *Feed {
	ctx, cancel := context.WithCancel(ctx)
	f := &Feed{symbol: symbol, tf: tf, plan: p, deps: d, out: out, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(f.done)
		defer cancel()
		f.run(ctx)
	}()
	return f
}

// Stop stops the feed. It returns at once, unless out is running, which it waits for; out isn't called
// again. Done says when the feed's goroutines have ended.
func (f *Feed) Stop() {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
	f.cancel()
}

// Done is closed when the feed's goroutines have ended.
func (f *Feed) Done() <-chan struct{} { return f.done }

// emit hands u to out unless the feed has been stopped.
func (f *Feed) emit(ctx context.Context, u Update) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopped || ctx.Err() != nil {
		return
	}
	f.out(u)
}

func (f *Feed) run(ctx context.Context) {
	if f.plan.Kind == Socket {
		f.emit(ctx, Update{State: Connecting})
		for {
			c := f.open(ctx)
			if ctx.Err() != nil {
				return
			}
			if c == nil {
				break
			}
			f.emit(ctx, Update{State: Streaming})
			f.stream(ctx, c)
			if ctx.Err() != nil {
				return
			}
			f.emit(ctx, Update{State: Connecting})
			if !f.wait(ctx, reconnectAfter) {
				return
			}
		}
	}
	f.poll(ctx)
}

// open dials the plan's hosts in order and returns the first socket that opens, or nil.
func (f *Feed) open(ctx context.Context) Conn {
	for _, h := range f.plan.Hosts {
		c, err := f.deps.Dial(ctx, h+f.plan.Stream)
		if err == nil && c != nil {
			if ctx.Err() != nil {
				c.Close()
				return nil
			}
			return c
		}
		if ctx.Err() != nil {
			return nil
		}
	}
	return nil
}

// stream hands out c's bars until c closes, fails a read, or says nothing for silentFor, or ctx is
// done. It closes c, and returns once the goroutine reading c has ended.
func (f *Feed) stream(ctx context.Context, c Conn) {
	rctx, cancel := context.WithCancel(ctx)
	msgs := make(chan []byte)
	go func() {
		defer close(msgs)
		for {
			m, err := c.Read(rctx)
			if err != nil {
				return
			}
			select {
			case msgs <- m:
			case <-rctx.Done():
				return
			}
		}
	}()
	defer func() {
		cancel()
		c.Close()
		for range msgs { // until the reader has ended
		}
	}()

	silence := f.deps.After(silentFor)
	for {
		select {
		case <-ctx.Done():
			return
		case <-silence:
			return
		case m, ok := <-msgs:
			if !ok {
				return
			}
			silence = f.deps.After(silentFor)
			if b, ok := ParseKline(m); ok {
				f.emit(ctx, Update{Bars: []series.Candle{b}, State: Streaming})
			}
		}
	}
}

// poll hands out the last bars every plan.Every until ctx is done. The first poll is one wait after the
// start, as in the browser, since the chart has just been loaded.
func (f *Feed) poll(ctx context.Context) {
	every := f.plan.Every
	if every <= 0 { // a Plan that PlanFor didn't make: don't ask in a tight loop
		every = 10 * time.Second
	}
	f.emit(ctx, Update{State: Polling})
	for f.wait(ctx, every) {
		ch, err := f.deps.Candles(ctx, f.symbol, f.tf, pollBars)
		if err != nil || len(ch.Candles) == 0 {
			continue
		}
		f.emit(ctx, Update{Bars: ch.Candles, State: Polling})
	}
}

// wait waits d, and says false if ctx was done first.
func (f *Feed) wait(ctx context.Context, d time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case <-f.deps.After(d):
		return ctx.Err() == nil
	}
}
