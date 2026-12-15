package hub

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/desktop/live"
)

// Conn is one of the hub's sockets: live.Conn's Read and Close, and the Write that SUBSCRIBE needs.
type Conn interface {
	Read(ctx context.Context) ([]byte, error) // one text message
	Write(ctx context.Context, msg []byte) error
	Close() // returns at once; a Read or Write under way returns an error
}

// pinger is a Conn that can ask the server whether it is there (live.Pinger). One that can't is taken for
// dead when it has said nothing for silentFor.
type pinger interface {
	Ping(ctx context.Context) error // nil once the server's pong has been read
}

// Binance's limits for a socket (the data design's "The sources"), and how far below them the hub stays.
const (
	maxStreams = 1024                   // streams on one connection
	maxParams  = 200                    // streams named in one SUBSCRIBE or UNSUBSCRIBE
	sendEvery  = 250 * time.Millisecond // 4 messages a second of the 5 allowed, pings counted: one is left for the pongs
	// connLife is how long a connection carries streams before the next takes them over: Binance cuts one
	// after 24 hours.
	connLife = 23*time.Hour + 50*time.Minute
	// idleFor is how long a connection without a stream is kept before it is closed.
	idleFor   = 5 * time.Second
	rollAgain = time.Minute      // after a replacement that didn't open or was lost
	rollWait  = 60 * time.Second // how long a replacement gets to confirm every stream before it takes over anyway
	// dialsPerWindow of dialWindow is a third of the 300 connection attempts per 5 minutes that Binance allows
	// an address: pages that dial for themselves and other programs on the machine share that number.
	dialsPerWindow = 100
	dialWindow     = 5 * time.Minute
)

// The feed's times on main (internal/desktop/live/feed.go), which a chart on the hub keeps.
const (
	dialTimeout    = 10 * time.Second
	reconnectAfter = 3 * time.Second  // after an open connection closes
	retryFirst     = 3 * time.Second  // after a round of dials that no host took, the hosts are tried again after this,
	retryMost      = 60 * time.Second // doubling each time up to this
	silentFor      = 60 * time.Second // a connection that says nothing for this long is pinged,
	pingWait       = 10 * time.Second // and taken for dead if the pong, or a SUBSCRIBE's answer, doesn't come within this
	wakeTick       = 5 * time.Second  // how often a connection's goroutine reads the wall clock,
	wakeGap        = 4 * wakeTick     // and the wall-clock gap between two reads that means the machine slept
	// shortLife is how long a connection has to carry its streams to be trusted: one that is lost sooner, a
	// second time running, is dialled 6 s later, then 12 s and so on up to retryMost, and its streams are
	// polled meanwhile. Each new connection costs every stream a request for its last bars.
	shortLife = 30 * time.Second
)

// unwrap takes a combined stream's {"stream":"btcusdt@kline_1m","data":{…}} apart, for live.ParseKline. A
// message that is no stream's (a SUBSCRIBE's answer, an error) has stream "".
func unwrap(msg []byte) (stream string, data []byte, err error) {
	var m struct {
		Stream string          `json:"stream"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(msg, &m); err != nil {
		return "", nil, err
	}
	return m.Stream, m.Data, nil
}

// answer reads the reply to a SUBSCRIBE or UNSUBSCRIBE: {"result":null,"id":7}, or
// {"error":{"code":2,"msg":"…"},"id":7} for one that was refused. ok is false for anything else.
func answer(msg []byte) (id int64, refused string, ok bool) {
	var m struct {
		ID    *int64 `json:"id"`
		Error *struct {
			Msg string `json:"msg"`
		} `json:"error"`
	}
	if json.Unmarshal(msg, &m) != nil || m.ID == nil {
		return 0, "", false
	}
	if m.Error != nil {
		if m.Error.Msg == "" {
			m.Error.Msg = "refused"
		}
		return *m.ID, m.Error.Msg, true
	}
	return *m.ID, "", true
}

// dialBudget counts the hub's connection attempts to Binance in the last dialWindow.
type dialBudget struct {
	mu    sync.Mutex
	times []time.Time
}

// take notes an attempt at now, or says how long to wait for room.
func (b *dialBudget) take(now time.Time) (wait time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.times) > 0 && now.Sub(b.times[0]) >= dialWindow {
		b.times = b.times[1:]
	}
	if len(b.times) >= dialsPerWindow {
		return b.times[0].Add(dialWindow).Sub(now)
	}
	b.times = append(b.times, now)
	return 0
}

// binancePool keeps the connections to one of Binance's stream services, spot or USD-M futures: one
// combined-stream connection, another only past maxStreams, each replaced connLife after it opened.
//
// Its manager goroutine dials and replaces; each connection has a goroutine that writes and one that reads.
// All of them end idleFor after the last stream was dropped, or when the hub's context is done. mu guards everything
// below it and every binanceConn's fields; it is never held while dialling, reading, writing, or calling a
// subscriber's out or changed.
type binancePool struct {
	name  string   // "binance", "binance-futures"
	hosts []string // the combined endpoints, tried in order
	ctx   context.Context
	dial  func(ctx context.Context, url string, h http.Header) (Conn, error)
	now   func() time.Time
	dials *dialBudget
	tasks *tasks

	mu      sync.Mutex
	streams map[string]*poolStream
	conns   []*binanceConn // open, the oldest first
	running bool           // the manager goroutine
	wake    chan struct{}  // has a token when the manager should look
	// down is whether the last round of dials opened no host. A new stream is then Polling from the start.
	down bool
	// notBefore is when the hosts may be dialled next: 3 s after a drop, and the retry times after a round
	// that opened none.
	notBefore time.Time
	backoff   time.Duration
	attempts  int // dials tried since the pool was made, for Stats
	// flap counts the connections in a row that were lost before shortLife, and holding is whether the
	// streams are polled while the next dial waits for longer than one drop's reconnectAfter.
	flap    int
	holding bool
	groups  int // the last group number given to a part of a refused SUBSCRIBE
}

// poolStream is one stream the pool is asked for.
type poolStream struct {
	name string
	subs []*poolSub // replaced, never changed in place: a reader calls them without the lock
	conn *binanceConn
	// state is Connecting until the connection that carries the stream has confirmed its SUBSCRIBE, Streaming
	// from then on, and Polling while no host opens or the server refused the stream.
	state live.State
	// epoch counts the times the stream started Streaming. A subscriber that sees a new one knows the stream
	// was down in between, and that what it has may be old.
	epoch uint64
	// refused is that the server refused a SUBSCRIBE that named only this stream: it is polled, and isn't
	// asked for again on any connection, since what Binance refuses is the name. Binance closes a
	// connection about 5 s after it refused something on it.
	refused bool
	// group is not 0 for a stream of a SUBSCRIBE that was refused as a whole, which Binance does when one
	// of its names is bad: the message's streams are asked for again in two halves, each a group that goes
	// out in a message of its own, until the bad name is alone. A confirmed stream has group 0 again.
	group int
}

type poolSub struct {
	out     func(data []byte)
	changed func()
}

func newBinancePool(ctx context.Context, name string, hosts []string, d *Hub) *binancePool {
	return &binancePool{name: name, hosts: hosts, ctx: ctx, dial: d.opts.Dial, now: d.now, dials: &d.dials, tasks: &d.tasks,
		streams: map[string]*poolStream{}, wake: make(chan struct{}, 1), backoff: retryFirst}
}

// combined is the combined-stream endpoint of a host that live.PlanFor names by its single-stream one.
func combined(host string) string { return strings.TrimSuffix(host, "/ws/") + "/stream" }

// subscribe asks for stream. out gets the data of each of its messages, on the goroutine that reads the
// connection: it must not block. While one connection takes over from another, the same message may come
// from both, and they may arrive out of order (the hub goes by their event time). changed is called, on
// any of the pool's goroutines and without its lock, whenever the stream's state may have changed: state
// says what it is then. Neither is called for long after cancel returns; one under way may still finish.
func (p *binancePool) subscribe(stream string, out func(data []byte), changed func()) (cancel func()) {
	cancel, _, _ = p.join(stream, out, changed)
	return cancel
}

// join is subscribe, with the stream's state and count of starts as they were when the subscriber was
// added: changed is called for every change after that, so the caller misses none.
func (p *binancePool) join(stream string, out func(data []byte), changed func()) (cancel func(), st live.State, epoch uint64) {
	sub := &poolSub{out, changed}
	p.mu.Lock()
	ps := p.streams[stream]
	if ps == nil {
		ps = &poolStream{name: stream, state: live.Connecting}
		if p.down {
			ps.state = live.Polling
			// A chart that starts while Binance couldn't be reached dials at once, as its own feed did.
			p.notBefore, p.backoff = time.Time{}, retryFirst
		} else if p.holding {
			ps.state = live.Polling // until the connection that keeps dropping is dialled again
		}
		p.streams[stream] = ps
	}
	ps.subs = append(slices.Clone(ps.subs), sub)
	st, epoch = ps.state, ps.epoch
	p.startLocked()
	p.mu.Unlock()
	p.poke()
	var once sync.Once
	return func() {
		once.Do(func() {
			p.mu.Lock()
			ps.subs = slices.DeleteFunc(slices.Clone(ps.subs), func(s *poolSub) bool { return s == sub })
			if len(ps.subs) == 0 && p.streams[stream] == ps {
				delete(p.streams, stream)
				for _, c := range p.conns {
					if _, ok := c.want[stream]; ok {
						delete(c.want, stream)
						c.poke()
					}
				}
				ps.conn = nil
			}
			p.mu.Unlock()
			p.poke()
		})
	}, st, epoch
}

// state is stream's state and how many times it has started Streaming.
func (p *binancePool) state(stream string) (live.State, uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ps := p.streams[stream]; ps != nil {
		return ps.state, ps.epoch
	}
	return live.Connecting, 0
}

// reachable is false while the last round of dials opened no host.
func (p *binancePool) reachable() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.down
}

// poolStats is what Stats says of a pool.
type poolStats struct {
	Connections int `json:"connections"`
	Streams     int `json:"streams"`
	Dials       int `json:"dials"` // attempts since the app started
}

func (p *binancePool) stats() poolStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	return poolStats{Connections: len(p.conns), Streams: len(p.streams), Dials: p.attempts}
}

// poke wakes the manager.
func (p *binancePool) poke() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// startLocked starts the manager unless it runs.
func (p *binancePool) startLocked() {
	if p.running {
		return
	}
	if p.running = p.tasks.Go(p.manage); !p.running {
		return // the hub is closed
	}
}

// setLocked gives ps a state and returns who to tell.
func (p *binancePool) setLocked(ps *poolStream, st live.State, told []*poolSub) []*poolSub {
	if ps.state == st {
		return told
	}
	ps.state = st
	if st == live.Streaming {
		ps.epoch++
	}
	return append(told, ps.subs...)
}

func tell(subs []*poolSub) {
	for _, s := range subs {
		s.changed()
	}
}

// manage is the pool's manager: it runs from the first stream to the last, dials when streams wait for a
// connection, gives them to the connections that have room, and replaces a connection before its day ends.
func (p *binancePool) manage() {
	defer p.tasks.done()
	var idleSince time.Time // when the last stream went, while a connection is kept for the next
	for {
		p.mu.Lock()
		if len(p.streams) > 0 {
			idleSince = time.Time{}
		} else if len(p.conns) > 0 && p.ctx.Err() == nil {
			// A tab that is hidden drops its streams a moment before the tab shown in its place asks for its
			// own, and a chart drops its stream before its next symbol has loaded: the connection waits idleFor
			// for them, where closing and dialling at each would use up the attempts Binance allows.
			if idleSince.IsZero() {
				idleSince = time.Now()
			}
			if left := idleFor - time.Since(idleSince); left > 0 {
				p.mu.Unlock()
				select {
				case <-p.ctx.Done():
				case <-p.wake:
				case <-time.After(left):
				}
				continue
			}
		}
		if len(p.streams) == 0 || p.ctx.Err() != nil {
			conns := p.conns
			p.conns, p.running, p.down = nil, false, false
			p.notBefore, p.backoff = time.Time{}, retryFirst
			p.flap, p.holding = 0, false
			for _, c := range conns {
				c.closed = true
			}
			p.mu.Unlock()
			for _, c := range conns {
				c.stop()
			}
			return
		}
		told := p.assignLocked()
		now := p.now()
		// An heir that hasn't confirmed every stream in time takes over all the same: its streams that
		// aren't confirmed are Connecting until they are.
		var takeIn time.Duration
		for _, c := range p.conns {
			if old := c.heirOf; old != nil {
				if d := c.takeBy.Sub(now); d <= 0 {
					told = append(told, p.takeOverLocked(old)...)
				} else if takeIn == 0 || d < takeIn {
					takeIn = d
				}
			}
		}
		waiting := p.waitingLocked()
		var empty []*binanceConn
		for _, c := range p.conns {
			if len(c.want) == 0 && c.heir == nil {
				empty = append(empty, c)
			}
		}
		var timer <-chan time.Time
		dialNow := false
		if waiting {
			if d := p.notBefore.Sub(now); d > 0 {
				timer = time.After(d)
			} else {
				dialNow = true
			}
		}
		roll, rollIn := p.nextRollLocked(now)
		p.mu.Unlock()
		tell(told)
		for _, c := range empty {
			c.stop() // its goroutine takes it off the list
		}
		switch {
		case dialNow:
			p.connect()
			continue
		case roll != nil && rollIn <= 0:
			p.replace(roll)
			p.tasks.Go(p.askRefused) // not started when the hub is closing, which the loop sees next
			continue
		}
		var rollTimer, takeTimer <-chan time.Time
		if roll != nil {
			rollTimer = time.After(rollIn)
		}
		if takeIn > 0 {
			takeTimer = time.After(takeIn)
		}
		select {
		case <-p.ctx.Done():
		case <-p.wake:
		case <-timer:
		case <-rollTimer:
		case <-takeTimer:
		}
	}
}

// assignLocked gives each stream that no connection carries to one that has room, and returns who to tell: a
// stream that the connection still carries from a moment ago, its UNSUBSCRIBE not sent yet, is Streaming at
// once.
func (p *binancePool) assignLocked() (told []*poolSub) {
	for _, name := range p.sortedLocked() {
		ps := p.streams[name]
		if ps.conn != nil || ps.refused {
			continue
		}
		for _, c := range p.conns {
			if c.closed || c.retiring || len(c.want) >= maxStreams {
				continue
			}
			c.want[name] = struct{}{}
			ps.conn = c
			if _, ok := c.acked[name]; ok {
				told = p.setLocked(ps, live.Streaming, told)
			}
			c.poke()
			break
		}
	}
	return told
}

// sortedLocked is the streams' names in order, so that what a connection is asked for doesn't depend on a
// map's order.
func (p *binancePool) sortedLocked() []string {
	names := make([]string, 0, len(p.streams))
	for name := range p.streams {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// waitingLocked is whether a stream waits for a connection that has to be dialled.
func (p *binancePool) waitingLocked() bool {
	for _, ps := range p.streams {
		if ps.conn == nil && !ps.refused {
			return true
		}
	}
	return false
}

// nextRollLocked is the connection to replace next, and in how long.
func (p *binancePool) nextRollLocked(now time.Time) (*binanceConn, time.Duration) {
	var next *binanceConn
	for _, c := range p.conns {
		if c.closed || c.retiring || c.heir != nil || c.heirOf != nil {
			continue
		}
		if next == nil || c.rollAt.Before(next.rollAt) {
			next = c
		}
	}
	if next == nil {
		return nil, 0
	}
	return next, next.rollAt.Sub(now)
}

// open dials the hosts in order and returns the first connection that opens, or nil and the time to wait
// when the attempts of the last five minutes are used up.
func (p *binancePool) open() (Conn, string, time.Duration) {
	for _, h := range p.hosts {
		if p.ctx.Err() != nil {
			return nil, "", 0
		}
		if wait := p.dials.take(p.now()); wait > 0 {
			return nil, "", wait
		}
		p.mu.Lock()
		p.attempts++
		p.mu.Unlock()
		ctx, cancel := context.WithTimeout(p.ctx, dialTimeout)
		c, err := p.dial(ctx, h, nil)
		cancel()
		if err == nil && c != nil {
			if p.ctx.Err() != nil {
				c.Close()
				return nil, "", 0
			}
			return c, h, 0
		}
	}
	return nil, "", 0
}

// connect dials for the streams that wait. When no host opens they are Polling, and the hosts are tried
// again after 3 s, 6 s, 12 s and so on up to a minute apart, as a chart's own feed did.
func (p *binancePool) connect() {
	c, url, wait := p.open()
	p.mu.Lock()
	if c == nil {
		var told []*poolSub
		p.down = true
		for _, ps := range p.streams {
			if ps.conn == nil {
				told = p.setLocked(ps, live.Polling, told)
			}
		}
		p.notBefore = p.now().Add(max(p.backoff, wait))
		p.backoff = min(2*p.backoff, retryMost)
		p.mu.Unlock()
		tell(told)
		return
	}
	p.down, p.holding, p.backoff, p.notBefore = false, false, retryFirst, time.Time{}
	bc := p.adoptLocked(c, url)
	p.mu.Unlock()
	if bc == nil {
		c.Close()
	}
}

// adoptLocked makes c one of the pool's connections and starts its goroutines; nil when the hub is closed.
func (p *binancePool) adoptLocked(c Conn, url string) *binanceConn {
	now := p.now()
	bc := &binanceConn{p: p, c: c, url: url, opened: now, rollAt: now.Add(connLife),
		want: map[string]struct{}{}, on: map[string]struct{}{}, acked: map[string]struct{}{},
		await: map[int64]asked{}, work: make(chan struct{}, 1), heard: make(chan struct{}, 1)}
	bc.ctx, bc.cancel = context.WithCancel(p.ctx)
	if !p.tasks.Go(bc.run) {
		bc.cancel()
		return nil
	}
	p.conns = append(p.conns, bc)
	return bc
}

// replace opens the connection that takes over old's streams before old's day ends. The new one asks for
// all of them while old still carries them, and takes over once the server has confirmed every one, so no
// message is lost in between; then old is closed (takeOver).
func (p *binancePool) replace(old *binanceConn) {
	c, url, _ := p.open()
	p.mu.Lock()
	if c == nil || old.closed {
		old.rollAt = p.now().Add(rollAgain)
		p.mu.Unlock()
		if c != nil {
			c.Close()
		}
		return
	}
	heir := p.adoptLocked(c, url)
	if heir == nil {
		p.mu.Unlock()
		c.Close()
		return
	}
	for name := range old.want {
		heir.want[name] = struct{}{}
	}
	old.retiring, old.heir, heir.heirOf = true, heir, old
	heir.takeBy = p.now().Add(rollWait)
	heir.poke()
	p.mu.Unlock()
}

// askedAgain is how many refused names are asked for again at one rollover.
const askedAgain = 4

// askRefused asks once more for the names that Binance refused alone: a refusal may have been a one-off,
// and such a name was polled until its last chart closed. Each is asked for on a connection of its own,
// which Binance closes when it refuses again, so the connection the other streams share isn't touched.
// The manager starts it at each rollover.
func (p *binancePool) askRefused() {
	defer p.tasks.done()
	p.mu.Lock()
	var names []string
	for _, name := range p.sortedLocked() {
		if p.streams[name].refused && len(names) < askedAgain {
			names = append(names, name)
		}
	}
	p.mu.Unlock()
	for _, name := range names {
		if !p.takes(name) {
			continue
		}
		p.mu.Lock()
		var told []*poolSub
		if ps := p.streams[name]; ps != nil && ps.refused {
			ps.refused = false
			told = p.setLocked(ps, live.Connecting, told)
		}
		p.mu.Unlock()
		tell(told)
		p.poke()
	}
}

// takes is whether Binance confirms a SUBSCRIBE of name alone, on a connection made for the question.
func (p *binancePool) takes(name string) bool {
	c, _, _ := p.open()
	if c == nil {
		return false
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(p.ctx, pingWait)
	defer cancel()
	msg, _ := json.Marshal(struct {
		Method string   `json:"method"`
		Params []string `json:"params"`
		ID     int64    `json:"id"`
	}{"SUBSCRIBE", []string{name}, 1})
	if c.Write(ctx, msg) != nil {
		return false
	}
	for {
		msg, err := c.Read(ctx)
		if err != nil {
			return false
		}
		if id, refused, ok := answer(msg); ok && id == 1 {
			return refused == ""
		}
	}
}

// takeOverLocked moves old's streams to its heir and returns who to tell. A stream the heir hasn't
// confirmed yet is Connecting until it has.
func (p *binancePool) takeOverLocked(old *binanceConn) (told []*poolSub) {
	heir := old.heir
	for _, ps := range p.streams {
		if ps.conn != old {
			continue
		}
		if ps.refused {
			// The replacement asked for it and was refused: it has no connection, and is polled.
			ps.conn = nil
			told = p.setLocked(ps, live.Polling, told)
			continue
		}
		ps.conn = heir
		if _, ok := heir.acked[ps.name]; !ok {
			told = p.setLocked(ps, live.Connecting, told)
		}
	}
	old.heir, heir.heirOf = nil, nil
	old.want = map[string]struct{}{}
	return told
}

// binanceConn is one combined-stream connection. Its fields are guarded by its pool's mu.
type binanceConn struct {
	p      *binancePool
	c      Conn
	url    string
	ctx    context.Context
	cancel context.CancelFunc
	opened time.Time
	rollAt time.Time // when it is replaced

	want  map[string]struct{} // the streams it should carry
	on    map[string]struct{} // those it has sent a SUBSCRIBE for and no UNSUBSCRIBE since
	acked map[string]struct{} // those of on that the server has confirmed
	await map[int64]asked     // the SUBSCRIBEs without an answer yet
	next  int64               // the last message id

	retiring bool          // it is being replaced, and takes no new stream
	heir     *binanceConn  // the connection that takes its streams over
	heirOf   *binanceConn  // the connection whose streams it takes over
	takeBy   time.Time     // an heir takes over by then, confirmed or not
	closed   bool          // it carries nothing any more
	refused  bool          // the server refused a SUBSCRIBE on it: it answers nothing more, and closes it 5 s later
	woke     bool          // it was closed because the machine slept
	work     chan struct{} // has a token when want changed
	heard    chan struct{} // has a token when a message came
}

// asked is one SUBSCRIBE that waits for its answer.
type asked struct {
	streams []string
	at      time.Time
}

func (c *binanceConn) poke() {
	select {
	case c.work <- struct{}{}:
	default:
	}
}

// stop ends the connection's goroutines and closes its socket, without waiting for either.
func (c *binanceConn) stop() {
	c.cancel()
	c.c.Close()
}

// add and drop change what the connection should carry; its goroutine sends the SUBSCRIBE and UNSUBSCRIBE
// messages, several streams in one message's params, at most one message every sendEvery.
func (c *binanceConn) add(streams ...string) {
	c.p.mu.Lock()
	for _, s := range streams {
		c.want[s] = struct{}{}
	}
	c.p.mu.Unlock()
	c.poke()
}

func (c *binanceConn) drop(streams ...string) {
	c.p.mu.Lock()
	for _, s := range streams {
		delete(c.want, s)
	}
	c.p.mu.Unlock()
	c.poke()
}

// frame is the next message to send, nil when the server has what the connection should carry: a
// SUBSCRIBE for up to maxParams streams it lacks, else an UNSUBSCRIBE for those it has too many.
func (c *binanceConn) frame() []byte {
	p := c.p
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.closed || c.refused {
		return nil // after a refusal Binance answers nothing more on the connection
	}
	var add, drop []string
	for s := range c.want {
		if _, ok := c.on[s]; !ok {
			add = append(add, s)
		}
	}
	for s := range c.on {
		if _, ok := c.want[s]; !ok {
			drop = append(drop, s)
		}
	}
	// The parts of a refused SUBSCRIBE go out one part to a message, after the streams nothing is known
	// against: a bad name among them takes down only its own part.
	if len(add) > 0 {
		group := -1
		for _, s := range add {
			g := 0
			if ps := p.streams[s]; ps != nil {
				g = ps.group
			}
			if group < 0 || g < group {
				group = g
			}
		}
		add = slices.DeleteFunc(add, func(s string) bool {
			ps := p.streams[s]
			return ps != nil && ps.group != group || ps == nil && group != 0
		})
	}
	method, params := "SUBSCRIBE", add
	if len(add) == 0 {
		if len(drop) == 0 {
			return nil
		}
		method, params = "UNSUBSCRIBE", drop
	}
	sort.Strings(params)
	if len(params) > maxParams {
		params = params[:maxParams]
	}
	c.next++
	if method == "SUBSCRIBE" {
		for _, s := range params {
			c.on[s] = struct{}{}
		}
		c.await[c.next] = asked{params, p.now()}
	} else {
		for _, s := range params {
			delete(c.on, s)
			delete(c.acked, s)
		}
	}
	msg, _ := json.Marshal(struct {
		Method string   `json:"method"`
		Params []string `json:"params"`
		ID     int64    `json:"id"`
	}{method, params, c.next})
	return msg
}

// errWoke is why a connection whose machine slept is closed.
var errWoke = errors.New("the machine slept")

// run writes the connection's messages and watches over it until it closes, fails, says nothing for
// silentFor and doesn't answer a ping, leaves a SUBSCRIBE unanswered for pingWait, the machine is found to
// have slept, or its context is done. Then its streams wait for another connection.
func (c *binanceConn) run() {
	p := c.p
	defer p.tasks.done()
	readDone := make(chan struct{})
	rctx, cancel := context.WithCancel(c.ctx)
	if !p.tasks.Go(func() {
		defer p.tasks.done()
		defer close(readDone)
		c.read(rctx)
	}) {
		close(readDone)
	}
	// pinged is non-nil while a ping is out, and gets its answer. The ping runs on a goroutine of its own:
	// the pong is read by the reader, which must not wait for this loop meanwhile.
	var pinged chan error
	defer func() {
		cancel()
		c.c.Close()
		<-readDone
		if pinged != nil {
			<-pinged
		}
		c.gone()
	}()

	silence := time.NewTimer(silentFor)
	defer silence.Stop()
	tick := time.NewTicker(wakeTick)
	defer tick.Stop()
	var pongBy <-chan time.Time // armed while a ping is out
	wantPing := false
	last := p.now().Round(0)
	var sent time.Time // the last message, pings counted
	var pace <-chan time.Time
	for {
		// One message at a time, sendEvery apart: a ping first, then what the server lacks.
		if pace == nil {
			wait := time.Duration(0)
			if !sent.IsZero() {
				wait = sendEvery - time.Since(sent)
			}
			switch {
			case !wantPing && !c.pending():
				// Nothing to send. A stream asked for from here on wakes the loop (c.work), which then
				// looks at the pace again: frame is never reached with a wait left.
			case wait > 0:
				pace = time.After(wait)
			case wantPing:
				wantPing = false
				ping, _ := c.c.(pinger)
				pinged, pongBy = make(chan error, 1), time.After(pingWait)
				sent = time.Now()
				go func(pinged chan<- error) { pinged <- ping.Ping(rctx) }(pinged)
				continue
			default:
				if msg := c.frame(); msg != nil {
					sent = time.Now()
					wctx, done := context.WithTimeout(c.ctx, pingWait)
					err := c.c.Write(wctx, msg)
					done()
					if err != nil {
						return
					}
					continue
				}
			}
		}
		select {
		case <-c.ctx.Done():
			return
		case <-readDone:
			return
		case <-pace:
			pace = nil
		case <-c.work:
		case <-c.heard:
			// A message shows the connection is alive: the silence starts again, and a ping that is out no
			// longer has a deadline (its answer is still read, and a failed ping still closes it).
			silence.Reset(silentFor)
			pongBy = nil
		case <-silence.C:
			if _, ok := c.c.(pinger); !ok {
				return
			}
			if pinged == nil {
				wantPing = true
			}
		case err := <-pinged:
			pinged, pongBy = nil, nil
			if err != nil {
				return
			}
			silence.Reset(silentFor)
		case <-pongBy:
			return
		case <-tick.C:
			now := p.now().Round(0)
			if now.Sub(last) > wakeGap {
				p.mu.Lock()
				c.woke = true
				p.mu.Unlock()
				return
			}
			last = now
			if c.unanswered(now) {
				return
			}
		}
	}
}

// pending is whether the server lacks a stream the connection should carry, or has one it shouldn't.
func (c *binanceConn) pending() bool {
	p := c.p
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.closed {
		return false
	}
	if len(c.want) != len(c.on) {
		return true
	}
	for s := range c.want {
		if _, ok := c.on[s]; !ok {
			return true
		}
	}
	return false
}

// unanswered is whether a SUBSCRIBE has waited pingWait for its answer.
func (c *binanceConn) unanswered(now time.Time) bool {
	p := c.p
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range c.await {
		if now.Sub(a.at) > pingWait {
			return true
		}
	}
	return false
}

// read hands the connection's messages out until a read fails.
func (c *binanceConn) read(ctx context.Context) {
	p := c.p
	for {
		msg, err := c.c.Read(ctx)
		if err != nil {
			return
		}
		select {
		case c.heard <- struct{}{}:
		default:
		}
		stream, data, err := unwrap(msg)
		if err != nil {
			continue
		}
		if stream != "" {
			p.mu.Lock()
			var subs []*poolSub
			if ps := p.streams[stream]; ps != nil {
				if _, ok := c.want[stream]; ok {
					subs = ps.subs
				}
			}
			p.mu.Unlock()
			for _, s := range subs {
				s.out(data)
			}
			continue
		}
		if id, refused, ok := answer(msg); ok {
			c.answered(id, refused)
		}
	}
}

// answered takes the server's answer to the SUBSCRIBE with id. Confirmed, its streams are Streaming. A
// refused SUBSCRIBE of one stream makes that stream Polling for good; one of several is asked for again in
// two halves (poolStream.group), since Binance refuses a whole message for one bad name in it.
func (c *binanceConn) answered(id int64, refused string) {
	p := c.p
	p.mu.Lock()
	a, ok := c.await[id]
	if !ok {
		p.mu.Unlock()
		return // an UNSUBSCRIBE's
	}
	delete(c.await, id)
	var told []*poolSub
	var again []*poolStream // the streams of a refused message that are still wanted
	for _, s := range a.streams {
		if _, ok := c.on[s]; !ok {
			continue // dropped since
		}
		ps := p.streams[s]
		if refused == "" {
			c.acked[s] = struct{}{}
			if ps != nil {
				ps.group = 0
				if ps.conn == c {
					told = p.setLocked(ps, live.Streaming, told)
				}
			}
			continue
		}
		c.refused = true
		delete(c.on, s) // the server has none of the message's streams
		switch {
		case len(a.streams) > 1 && ps != nil:
			again = append(again, ps)
		default:
			delete(c.want, s)
			if ps != nil {
				ps.refused, ps.group = true, 0
				if ps.conn == c {
					ps.conn = nil
				}
				told = p.setLocked(ps, live.Polling, told)
			}
		}
	}
	if n := len(again); n > 0 {
		p.groups += 2
		for i, ps := range again {
			ps.group = p.groups - 1
			if i >= (n+1)/2 {
				ps.group = p.groups
			}
		}
		c.poke()
	}
	// An heir that has confirmed everything takes over.
	if old := c.heirOf; old != nil && c.confirmedLocked() {
		told = append(told, p.takeOverLocked(old)...)
	}
	p.mu.Unlock()
	tell(told)
	p.poke()
}

// confirmedLocked is whether the server has confirmed every stream the connection should carry.
func (c *binanceConn) confirmedLocked() bool {
	for s := range c.want {
		if _, ok := c.acked[s]; !ok {
			return false
		}
	}
	return true
}

// gone takes a connection that has ended off the pool. Its streams wait for the next: their own heir
// when one was taking over, else a connection dialled 3 s later, or at once after a sleep.
func (c *binanceConn) gone() {
	p := c.p
	p.mu.Lock()
	c.closed = true
	p.conns = slices.DeleteFunc(p.conns, func(x *binanceConn) bool { return x == c })
	var told []*poolSub
	switch {
	case c.heir != nil:
		told = p.takeOverLocked(c)
	case c.heirOf != nil:
		// A replacement that was lost before it took over: the old one goes on, and is replaced later.
		old := c.heirOf
		old.heir, old.retiring, old.rollAt = nil, false, p.now().Add(rollAgain)
	}
	lost := false
	for _, ps := range p.streams {
		if ps.conn == c {
			ps.conn, lost = nil, true
		}
	}
	if lost {
		wait := reconnectAfter
		switch {
		case c.woke:
			wait = 0
		case p.now().Sub(c.opened) >= shortLife:
			p.flap = 0
		case c.refused:
			// Binance closed it for a name it refused. What was refused is asked for in smaller parts on the
			// next, so this ends by itself, in a few connections.
		default:
			// It was lost within seconds of opening: Binance closed it for a name it refused, never answered
			// a SUBSCRIBE on it, or the network keeps cutting it. The next is dialled later each time.
			p.flap++
			wait = min(reconnectAfter<<min(p.flap-1, 8), retryMost)
		}
		if at := p.now().Add(wait); wait == 0 {
			p.notBefore = time.Time{}
		} else if at.After(p.notBefore) {
			p.notBefore = at
		}
		// For the 3 s after one drop the streams wait, as a chart's own feed did; for longer they are polled.
		st := live.Connecting
		if p.holding = wait > reconnectAfter; p.holding {
			st = live.Polling
		}
		for _, ps := range p.streams {
			if ps.conn == nil && !ps.refused {
				told = p.setLocked(ps, st, told)
			}
		}
	}
	for _, ps := range p.streams {
		if ps.conn == nil && ps.refused {
			told = p.setLocked(ps, live.Polling, told) // whatever a takeover made of it meanwhile
		}
	}
	p.mu.Unlock()
	tell(told)
	p.poke()
}

// closeNow closes the pool's sockets at once, for a hub that is closing: their goroutines end by the
// hub's context, and a read or write under way fails.
func (p *binancePool) closeNow() {
	p.mu.Lock()
	conns := slices.Clone(p.conns)
	p.mu.Unlock()
	for _, c := range conns {
		c.stop()
	}
	p.poke()
}
