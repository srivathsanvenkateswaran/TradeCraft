package live

import (
	"context"
	"slices"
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
	Now     func() time.Time                                                              // time.Now; nil is time.Now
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
	retryFirst     = 3 * time.Second  // after a reconnect that no host took, the hosts are tried again after this,
	retryMost      = 60 * time.Second // doubling each time up to this
	silentFor      = 60 * time.Second // an open socket that says nothing for this long is taken for dead
	wakeTick       = 5 * time.Second  // how often an open socket's feed reads the wall clock,
	wakeGap        = 4 * wakeTick     // and the wall-clock gap between two reads that means the machine slept
	pollBars       = 5                // the bars a poll asks for, as the browser asks
)

// Feed keeps one chart up to date until it is stopped.
type Feed struct {
	symbol, tf string
	plan       Plan
	deps       Deps
	out        func(Update)

	// lastPoll is the bars the last poll handed out since the feed started polling, which an equal poll
	// doesn't hand out again. Only the feed's own goroutine uses it.
	lastPoll []series.Candle

	cancel  context.CancelFunc
	done    chan struct{}
	mu      sync.Mutex // held while out runs, so that Stop knows out won't be called again
	stopped bool
}

// Start starts a feed for symbol on tf that follows p, and returns at once. out gets each update on the
// feed's goroutine: a change of state as it happens, and the bars as they arrive. Once Stop has returned
// it isn't called again (see Stop for what out must not do). A ctx that is done stops the feed too.
//
// Socket: Hosts are dialled in order with Stream, and the first that opens is read. When none opens at
// the start, the feed polls from then on, as the browser does. An open socket that closes, fails a read,
// or says nothing for 60 s is closed, and after 3 s the feed starts over from the first host. If then no
// host opens, the feed polls and tries the hosts again after 3 s, 6 s, 12 s and so on up to a minute
// apart, and goes back to the socket when one opens: TradingView's chart reconnects its socket, where the
// browser version polls for good.
//
// While a socket is open the feed also reads the wall clock every 5 s. A gap of more than 20 s between two
// reads means the machine slept, and the socket is closed and dialled again at once: the timers measure
// time the machine was awake, so the 60 s of silence would only start counting after the wake. The silence
// rule and this one are the desktop's own; the browser is told when the machine wakes.
//
// Poll: every p.Every, the last five bars from d.Candles go out together. A poll that fails, has no bars,
// or has the same bars as the poll before it, sends nothing, and the next tries again.
func Start(ctx context.Context, symbol, tf string, p Plan, d Deps, out func(Update)) *Feed {
	if d.Now == nil {
		d.Now = time.Now
	}
	ctx, cancel := context.WithCancel(ctx)
	f := &Feed{symbol: symbol, tf: tf, plan: p, deps: d, out: out, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(f.done)
		defer cancel()
		f.run(ctx)
	}()
	return f
}

// Stop stops the feed. It returns at once unless out is running, which it waits for, so that out isn't
// called again once Stop has returned. So out must not call Stop, must not block on or take a lock held by
// a goroutine that may be calling Stop, and Stop must not be called while holding a lock that out takes.
// out should be short, such as putting the update in a queue and asking for a frame: while it runs the
// feed doesn't read its socket, and the socket's pings are answered only while it is read. Done says when
// the feed's goroutines have ended.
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

// now is the wall-clock time, without the monotonic reading that would hide a sleep.
func (f *Feed) now() time.Time { return f.deps.Now().Round(0) }

func (f *Feed) run(ctx context.Context) {
	if f.plan.Kind != Socket {
		f.poll(ctx)
		return
	}
	f.emit(ctx, Update{State: Connecting})
	c := f.open(ctx)
	if c == nil {
		f.poll(ctx) // no socket ever opened: poll for good, as the browser does
		return
	}
	for {
		f.emit(ctx, Update{State: Streaming})
		woke := f.stream(ctx, c)
		if ctx.Err() != nil {
			return
		}
		f.emit(ctx, Update{State: Connecting})
		if !woke && !f.wait(ctx, reconnectAfter) {
			return
		}
		if c = f.open(ctx); c == nil {
			c = f.pollUntilOpen(ctx)
		}
		if c == nil {
			return
		}
	}
}

// open dials the plan's hosts in order and returns the first socket that opens, or nil.
func (f *Feed) open(ctx context.Context) Conn {
	for _, h := range f.plan.Hosts {
		if ctx.Err() != nil {
			return nil
		}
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

// stream hands out c's bars until c closes, fails a read, or says nothing for silentFor, the machine is
// found to have slept, or ctx is done. It closes c, returns once the goroutine reading c has ended, and
// says whether it stopped for a sleep.
func (f *Feed) stream(ctx context.Context, c Conn) (woke bool) {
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
	last, tick := f.now(), f.deps.After(wakeTick)
	for {
		select {
		case <-ctx.Done():
			return false
		case <-silence:
			return false
		case <-tick:
			now := f.now()
			if now.Sub(last) > wakeGap {
				return true
			}
			last, tick = now, f.deps.After(wakeTick)
		case m, ok := <-msgs:
			if !ok {
				return false
			}
			silence = f.deps.After(silentFor)
			if b, ok := ParseKline(m); ok {
				f.emit(ctx, Update{Bars: []series.Candle{b}, State: Streaming})
			}
		}
	}
}

// pollUntilOpen polls as poll does while it tries the plan's hosts again, after retryFirst and then twice
// as long each time up to retryMost. It returns the socket that opened, or nil when ctx is done. The
// hosts are dialled on a goroutine of their own, so that polls go on while a dial waits for its timeout.
func (f *Feed) pollUntilOpen(ctx context.Context) Conn {
	f.emit(ctx, Update{State: Polling})
	f.lastPoll = nil
	backoff := retryFirst
	tick, retry := f.deps.After(f.every()), f.deps.After(backoff)
	var dialled chan Conn // non-nil while the hosts are being dialled
	for {
		if ctx.Err() != nil {
			if dialled != nil { // wait for the dial, and close a socket that opened just before the stop
				if c := <-dialled; c != nil {
					c.Close()
				}
			}
			return nil
		}
		select {
		case <-ctx.Done():
		case <-tick:
			f.pollOnce(ctx)
			tick = f.deps.After(f.every())
		case <-retry:
			dialled = make(chan Conn, 1)
			go func(dialled chan<- Conn) { dialled <- f.open(ctx) }(dialled)
		case c := <-dialled:
			dialled = nil
			if c != nil {
				return c
			}
			backoff = min(2*backoff, retryMost)
			retry = f.deps.After(backoff)
		}
	}
}

// poll hands out the last bars every plan.Every until ctx is done. The first poll is one wait after the
// start, as in the browser, since the chart has just been loaded.
func (f *Feed) poll(ctx context.Context) {
	f.emit(ctx, Update{State: Polling})
	f.lastPoll = nil
	for f.wait(ctx, f.every()) {
		f.pollOnce(ctx)
	}
}

// pollOnce hands out the last bars, unless the poll fails, has none, or has the same as the last poll: a
// quiet market then costs the chart no frame.
func (f *Feed) pollOnce(ctx context.Context) {
	ch, err := f.deps.Candles(ctx, f.symbol, f.tf, pollBars)
	if err != nil || len(ch.Candles) == 0 || slices.Equal(ch.Candles, f.lastPoll) {
		return
	}
	f.lastPoll = slices.Clone(ch.Candles)
	f.emit(ctx, Update{Bars: ch.Candles, State: Polling})
}

// every is how often to poll: the plan's Every, or 10 s for a Plan that PlanFor didn't make, rather than
// asking in a tight loop.
func (f *Feed) every() time.Duration {
	if f.plan.Every <= 0 {
		return 10 * time.Second
	}
	return f.plan.Every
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
