package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// fakeConn is a socket the test plays the server of: a message sent on msgs is read, and closing msgs
// is the server closing the socket.
type fakeConn struct {
	msgs   chan []byte
	closed chan struct{} // closed by Close
	once   sync.Once
}

var errClosed = errors.New("use of closed connection")

func newFakeConn() *fakeConn {
	return &fakeConn{msgs: make(chan []byte), closed: make(chan struct{})}
}

func (c *fakeConn) Read(ctx context.Context) ([]byte, error) {
	select {
	case m, ok := <-c.msgs:
		if !ok {
			return nil, io.EOF
		}
		return m, nil
	case <-c.closed:
		return nil, errClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *fakeConn) Close() { c.once.Do(func() { close(c.closed) }) }

// pingConn is a fakeConn that answers pings with ping.
type pingConn struct {
	*fakeConn
	ping func(ctx context.Context) error
}

func (c pingConn) Ping(ctx context.Context) error { return c.ping(ctx) }

func (c *fakeConn) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

// send hands the feed one message, failing the test if the feed doesn't read it.
func (c *fakeConn) send(t *testing.T, msg string) {
	t.Helper()
	select {
	case c.msgs <- []byte(msg):
	case <-time.After(2 * time.Second):
		t.Fatalf("the feed didn't read %s", msg)
	}
}

// wait is one call of the fake After: the test fires it by hand.
type wait struct {
	d time.Duration
	c chan time.Time
}

func (w wait) fire() { w.c <- time.Time{} }

// clock is the fake After and Now. The feed has several waits armed at once (silence, the wake check, a
// poll, a retry), so the test takes each wait by its length, in the order the feed armed those.
type clock struct {
	mu      sync.Mutex
	now     time.Time
	pending []wait // armed and not yet taken by the test
	armed   int    // every wait ever armed
	added   chan struct{}
}

func newClock() *clock {
	return &clock{now: time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC), added: make(chan struct{}, 1)}
}

func (c *clock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	c.mu.Lock()
	c.pending = append(c.pending, wait{d, ch})
	c.armed++
	c.mu.Unlock()
	select {
	case c.added <- struct{}{}:
	default:
	}
	return ch
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// advance moves the wall clock on.
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// take returns the first armed wait of length d that the test hasn't taken yet.
func (c *clock) take(t *testing.T, d time.Duration) wait {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		c.mu.Lock()
		for i, w := range c.pending {
			if w.d == d {
				c.pending = append(c.pending[:i], c.pending[i+1:]...)
				c.mu.Unlock()
				return w
			}
		}
		c.mu.Unlock()
		select {
		case <-c.added:
		case <-timeout:
			t.Fatalf("no wait of %v", d)
		}
	}
}

// noneOf checks that no wait of length d is armed for a while.
func (c *clock) noneOf(t *testing.T, d time.Duration) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, w := range c.pending {
		if w.d == d {
			t.Fatalf("unexpected wait of %v", d)
		}
	}
}

// noNewWaits checks that the feed arms no wait for a while.
func (c *clock) noNewWaits(t *testing.T) {
	t.Helper()
	c.mu.Lock()
	before := c.armed
	c.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.armed != before {
		t.Fatalf("%d waits armed", c.armed-before)
	}
}

type candlesCall struct {
	symbol, tf string
	limit      int
}

// harness runs one feed against fakes and records what it does.
type harness struct {
	t       *testing.T
	dials   chan string    // every URL dialled, in order
	conns   chan *fakeConn // every socket that opened, in order
	clk     *clock
	candles chan candlesCall
	ups     chan Update
	stopped atomic.Bool // set once Stop has returned
	feed    *Feed

	// opens says whether a dial of url opens; nil opens every one. dialBlocks makes Dial wait for its
	// context instead.
	opens      func(url string) bool
	dialBlocks atomic.Bool
	// ping, when set, makes the sockets Pingers that answer with it.
	ping func(ctx context.Context) error
	// result answers the nth (from 0) call of Candles; nil gives fiveBars.
	result      func(n int) (series.Chart, error)
	candleBlock bool // Candles waits for its context instead
	nCandles    int
}

var fiveBars = []series.Candle{
	{Time: 100, Open: 1, High: 2, Low: 0.5, Close: 1.5, Volume: 10},
	{Time: 160, Open: 1.5, High: 2, Low: 1, Close: 1.8, Volume: 11},
	{Time: 220, Open: 1.8, High: 3, Low: 1.7, Close: 2.5, Volume: 12},
	{Time: 280, Open: 2.5, High: 2.6, Low: 2, Close: 2.1, Volume: 13},
	{Time: 340, Open: 2.1, High: 2.2, Low: 1.9, Close: 2, Volume: 14},
}

func newHarness(t *testing.T) *harness {
	return &harness{
		t:       t,
		dials:   make(chan string, 100),
		conns:   make(chan *fakeConn, 100),
		clk:     newClock(),
		candles: make(chan candlesCall, 100),
		ups:     make(chan Update, 100),
	}
}

func (h *harness) start(symbol, tf string, p Plan) {
	h.t.Helper()
	d := Deps{
		Dial: func(ctx context.Context, url string) (Conn, error) {
			h.dials <- url
			if h.dialBlocks.Load() {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			if h.opens != nil && !h.opens(url) {
				return nil, errors.New("connection refused")
			}
			c := newFakeConn()
			h.conns <- c
			if h.ping != nil {
				return pingConn{c, h.ping}, nil
			}
			return c, nil
		},
		Candles: func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
			h.candles <- candlesCall{symbol, tf, limit}
			if h.candleBlock {
				<-ctx.Done()
				return series.Chart{}, ctx.Err()
			}
			n := h.nCandles
			h.nCandles++
			if h.result != nil {
				return h.result(n)
			}
			return series.Chart{Symbol: symbol, Tf: tf, Candles: fiveBars}, nil
		},
		After: h.clk.After,
		Now:   h.clk.Now,
	}
	h.feed = Start(context.Background(), symbol, tf, p, d, func(u Update) {
		if h.stopped.Load() {
			h.t.Errorf("out was called after Stop: %+v", u)
		}
		h.ups <- u
	})
	h.t.Cleanup(func() {
		h.feed.Stop()
		select {
		case <-h.feed.Done():
		case <-time.After(time.Second):
			h.t.Errorf("the feed's goroutines hadn't ended a second after Stop")
		}
	})
}

// stop stops the feed and checks that its goroutines end within a second.
func (h *harness) stop() {
	h.t.Helper()
	h.feed.Stop()
	h.stopped.Store(true)
	select {
	case <-h.feed.Done():
	case <-time.After(time.Second):
		h.t.Fatal("the feed's goroutines hadn't ended a second after Stop")
	}
}

func recv[T any](t *testing.T, c <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(2 * time.Second):
		var zero T
		t.Fatalf("no %s", what)
		return zero
	}
}

// none checks that nothing arrives on c for a while.
func none[T any](t *testing.T, c <-chan T, what string) {
	t.Helper()
	select {
	case v := <-c:
		t.Fatalf("unexpected %s: %+v", what, v)
	case <-time.After(50 * time.Millisecond):
	}
}

func (h *harness) wantDial(url string) {
	h.t.Helper()
	if got := recv(h.t, h.dials, "dial"); got != url {
		h.t.Fatalf("dialled %s, want %s", got, url)
	}
}

func (h *harness) wantUpdate(want Update) {
	h.t.Helper()
	if got := recv(h.t, h.ups, "update"); !reflect.DeepEqual(got, want) {
		h.t.Fatalf("update %+v, want %+v", got, want)
	}
}

func (h *harness) wantWait(d time.Duration) wait {
	h.t.Helper()
	return h.clk.take(h.t, d)
}

func (h *harness) wantCandles(symbol, tf string) {
	h.t.Helper()
	if got, want := recv(h.t, h.candles, "call of Candles"), (candlesCall{symbol, tf, 5}); got != want {
		h.t.Fatalf("Candles%+v, want %+v", got, want)
	}
}

// wantRepair takes the poll the feed makes when a socket of the spot plan has opened.
func (h *harness) wantRepair() {
	h.t.Helper()
	h.wantCandles("BINANCE:BTCUSDT", "1h")
	h.wantUpdate(Update{Bars: fiveBars, State: Streaming, Poll: true})
}

const (
	spot1  = "wss://stream.binance.com:9443/ws/btcusdt@kline_1h"
	spot2  = "wss://data-stream.binance.vision/ws/btcusdt@kline_1h"
	kline1 = `{"e":"kline","s":"BTCUSDT","k":{"t":1717200000000,"T":1717203599999,"o":"67000.5","h":"67100","l":"66900","c":"67050.25","v":"12.5"}}`
	kline2 = `{"e":"kline","s":"BTCUSDT","k":{"t":1717200000000,"T":1717203599999,"o":"67000.5","h":"67200","l":"66900","c":"67150","v":"13"}}`
)

var (
	bar1 = series.Candle{Time: 1717200000, Open: 67000.5, High: 67100, Low: 66900, Close: 67050.25, Volume: 12.5}
	bar2 = series.Candle{Time: 1717200000, Open: 67000.5, High: 67200, Low: 66900, Close: 67150, Volume: 13}
)

func spotPlan() Plan { return PlanFor("BINANCE:BTCUSDT", "Binance", "1h") }

// opened starts a feed on the spot plan whose first host opens, and returns its socket and the wait
// for silence it armed.
func (h *harness) opened() (*fakeConn, wait) {
	h.t.Helper()
	h.start("BINANCE:BTCUSDT", "1h", spotPlan())
	h.wantDial(spot1)
	h.wantUpdate(Update{State: Connecting})
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	return recv(h.t, h.conns, "socket"), h.wantWait(60 * time.Second)
}

func TestSocketDeliversBars(t *testing.T) {
	h := newHarness(t)
	c, _ := h.opened()

	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	c.send(t, `{"result":null,"id":1}`) // not a bar: nothing goes out
	c.send(t, kline2)
	h.wantUpdate(Update{Bars: []series.Candle{bar2}, State: Streaming})
	none(t, h.ups, "update")
	none(t, h.dials, "dial")
	h.stop()
	if !c.isClosed() {
		t.Error("the socket is still open after Stop")
	}
}

func TestSecondHostWhenTheFirstFails(t *testing.T) {
	h := newHarness(t)
	h.opens = func(url string) bool { return url != spot1 }
	h.start("BINANCE:BTCUSDT", "1h", spotPlan())
	h.wantDial(spot1)
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Connecting})
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	c := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	none(t, h.dials, "dial")
	h.stop()
}

// No host opens at the start: the feed polls, and tries the hosts again as it does after a drop, where
// the browser polls for good.
func TestPollsAndRetriesWhenNoHostOpensAtFirst(t *testing.T) {
	h := newHarness(t)
	var up atomic.Bool
	h.opens = func(string) bool { return up.Load() }
	h.result = func(n int) (series.Chart, error) { // each poll brings a new last bar
		bars := slices.Clone(fiveBars)
		bars[4].Close += float64(n)
		return series.Chart{Candles: bars}, nil
	}
	h.start("BINANCE:BTCUSDT", "1h", retryPlan())
	h.wantDial(spot1)
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Connecting})
	h.wantUpdate(Update{State: Polling})
	retry := h.wantWait(3 * time.Second)
	for n := range 3 {
		w := h.wantWait(4 * time.Second)
		none(t, h.candles, "call of Candles before the wait ends")
		w.fire()
		h.wantCandles("BINANCE:BTCUSDT", "1h")
		want := slices.Clone(fiveBars)
		want[4].Close += float64(n)
		h.wantUpdate(Update{Bars: want, State: Polling, Poll: true})
	}
	none(t, h.dials, "dial before the retry's wait ends")
	retry.fire()
	h.wantDial(spot1)
	h.wantDial(spot2)
	retry = h.wantWait(6 * time.Second)

	up.Store(true)
	retry.fire()
	h.wantDial(spot1)
	h.wantUpdate(Update{State: Streaming})
	h.wantCandles("BINANCE:BTCUSDT", "1h")
	want := slices.Clone(fiveBars)
	want[4].Close += 3
	h.wantUpdate(Update{Bars: want, State: Streaming, Poll: true})
	c := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	h.stop()
}

// Each time a socket opens, the first time or after a drop, the last five bars are asked for once before
// it is read: the bar that was forming at the drop gets its close. A poll that fails sends nothing, and
// the socket is read all the same.
func TestEachSocketThatOpensIsFollowedByAPoll(t *testing.T) {
	h := newHarness(t)
	h.result = func(n int) (series.Chart, error) {
		if n == 0 {
			return series.Chart{}, errors.New("rate limited")
		}
		return series.Chart{Candles: fiveBars}, nil
	}
	h.start("BINANCE:BTCUSDT", "1h", spotPlan())
	h.wantDial(spot1)
	h.wantUpdate(Update{State: Connecting})
	h.wantUpdate(Update{State: Streaming})
	h.wantCandles("BINANCE:BTCUSDT", "1h")
	c := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming}) // the failed poll sent nothing

	close(c.msgs)
	h.wantUpdate(Update{State: Connecting})
	h.wantWait(3 * time.Second).fire()
	h.wantDial(spot1)
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	c2 := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c2.send(t, kline2)
	h.wantUpdate(Update{Bars: []series.Candle{bar2}, State: Streaming})
	none(t, h.candles, "call of Candles while streaming")
	h.stop()
}

func TestReconnectsThreeSecondsAfterAClose(t *testing.T) {
	h := newHarness(t)
	c, _ := h.opened()
	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	h.wantWait(60 * time.Second)

	close(c.msgs) // the server closes the socket
	h.wantUpdate(Update{State: Connecting})
	w := h.wantWait(3 * time.Second)
	none(t, h.dials, "dial before the 3 s have passed")
	if !c.isClosed() {
		t.Error("the feed didn't close the socket it had")
	}
	w.fire()
	h.wantDial(spot1) // from the first host again
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	c2 := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c2.send(t, kline2)
	h.wantUpdate(Update{Bars: []series.Candle{bar2}, State: Streaming})
	h.stop()
}

// retryPlan is the spot plan with a poll every 4 s, so that its polls aren't taken for the 3 s waits.
func retryPlan() Plan {
	p := spotPlan()
	p.Every = 4 * time.Second
	return p
}

// dropped starts a feed on retryPlan whose socket opens on the second host only while up is set, drops
// that socket with up cleared, and lets the reconnect fail: the feed is polling and has armed its first
// retry, which it returns.
func (h *harness) dropped(up *atomic.Bool) wait {
	h.t.Helper()
	up.Store(true)
	h.opens = func(url string) bool { return url == spot2 && up.Load() }
	h.start("BINANCE:BTCUSDT", "1h", retryPlan())
	h.wantDial(spot1)
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Connecting})
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	c := recv(h.t, h.conns, "socket")
	h.wantWait(60 * time.Second)

	up.Store(false)
	close(c.msgs)
	h.wantUpdate(Update{State: Connecting})
	h.wantWait(3 * time.Second).fire()
	h.wantDial(spot1) // from the first host again
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Polling})
	return h.wantWait(3 * time.Second)
}

// Once a socket has opened, a reconnect that no host takes doesn't end in polling for good, as in the
// browser: the feed polls while it tries the hosts again, and goes back to the socket when one opens
// (Ruling 1b-U, TradingView reconnects).
func TestADroppedSocketPollsWhileItRetries(t *testing.T) {
	h := newHarness(t)
	var up atomic.Bool
	retry := h.dropped(&up)

	h.wantWait(4 * time.Second).fire()
	h.wantCandles("BINANCE:BTCUSDT", "1h")
	h.wantUpdate(Update{Bars: fiveBars, State: Polling, Poll: true})
	tick := h.wantWait(4 * time.Second)

	none(t, h.dials, "dial before the retry's wait ends")
	retry.fire()
	h.wantDial(spot1)
	h.wantDial(spot2)
	retry = h.wantWait(6 * time.Second)

	up.Store(true)
	retry.fire()
	h.wantDial(spot1)
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	c := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	tick.fire() // the poll it had armed: polling has stopped
	none(t, h.candles, "call of Candles after the socket opened")
	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	h.clk.noneOf(t, 4*time.Second)
	h.stop()
}

// The hosts are tried again after 3 s, then twice as long each time, up to a minute.
func TestRetriesBackOffToAMinute(t *testing.T) {
	h := newHarness(t)
	var up atomic.Bool
	retry := h.dropped(&up)
	for _, d := range []time.Duration{6, 12, 24, 48, 60, 60, 60} {
		retry.fire()
		h.wantDial(spot1)
		h.wantDial(spot2)
		retry = h.wantWait(d * time.Second)
	}
	none(t, h.dials, "dial")
	h.stop()
}

func TestStopDuringTheRetries(t *testing.T) {
	t.Run("while waiting to retry", func(t *testing.T) {
		h := newHarness(t)
		var up atomic.Bool
		retry := h.dropped(&up)
		h.stop()
		retry.fire()
		none(t, h.dials, "dial")
		none(t, h.ups, "update")
	})
	t.Run("while a retry dials", func(t *testing.T) {
		h := newHarness(t)
		var up atomic.Bool
		retry := h.dropped(&up)
		h.dialBlocks.Store(true)
		retry.fire()
		h.wantDial(spot1)
		h.stop() // Done within a second: the dial's goroutine has ended too
		none(t, h.dials, "dial")
		none(t, h.ups, "update")
	})
	t.Run("while a poll is under way", func(t *testing.T) {
		h := newHarness(t)
		var up atomic.Bool
		h.dropped(&up)
		h.candleBlock = true
		h.wantWait(4 * time.Second).fire()
		h.wantCandles("BINANCE:BTCUSDT", "1h")
		h.stop()
		h.clk.noNewWaits(t)
		none(t, h.ups, "update")
	})
}

// A wake from sleep: the wall clock jumped between two of the feed's 5 s reads of it. The socket may look
// open but the server is long gone, so the feed closes it and dials again at once, without the 3 s wait
// and without waiting out 60 s of silence.
func TestAWakeFromSleepReconnectsAtOnce(t *testing.T) {
	h := newHarness(t)
	c, _ := h.opened()
	for range 3 { // an awake machine: each read is about 5 s after the one before
		h.clk.advance(5 * time.Second)
		h.wantWait(5 * time.Second).fire()
	}
	h.clk.advance(19 * time.Second) // a busy machine, late by 14 s, isn't taken for a sleep
	h.wantWait(5 * time.Second).fire()
	none(t, h.ups, "update")
	if c.isClosed() {
		t.Fatal("the socket was closed on an awake machine")
	}

	h.clk.advance(40 * time.Minute)
	h.wantWait(5 * time.Second).fire()
	h.wantUpdate(Update{State: Connecting})
	if !c.isClosed() {
		t.Error("the socket wasn't closed after the sleep")
	}
	h.wantDial(spot1)
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	h.clk.noneOf(t, 3*time.Second)
	c2 := recv(t, h.conns, "socket")
	c2.send(t, kline2)
	h.wantUpdate(Update{Bars: []series.Candle{bar2}, State: Streaming})
	h.stop()
}

// The network drops without a word: the socket stays open and says nothing. After 60 s of silence the feed
// closes a socket it can't ping (the browser's) and reconnects as it does after a close. Each message
// starts the 60 s again.
func TestASilentSocketReconnects(t *testing.T) {
	h := newHarness(t)
	c, w1 := h.opened()
	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	w2 := h.wantWait(60 * time.Second)
	c.send(t, `{"result":null,"id":1}`) // any message shows the socket is alive
	w3 := h.wantWait(60 * time.Second)

	w1.fire() // a wait a later message replaced: nothing happens
	w2.fire()
	none(t, h.ups, "update")
	if c.isClosed() {
		t.Fatal("the socket was closed though it wasn't silent for 60 s")
	}

	w3.fire()
	h.wantUpdate(Update{State: Connecting})
	if !c.isClosed() {
		t.Error("the silent socket wasn't closed")
	}
	w := h.wantWait(3 * time.Second)
	none(t, h.dials, "dial before the 3 s have passed")
	w.fire()
	h.wantDial(spot1)
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	c2 := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c2.send(t, kline2)
	h.wantUpdate(Update{Bars: []series.Candle{bar2}, State: Streaming})
	h.stop()
}

// A socket that can be pinged (Dial's) is pinged after 60 s of silence instead: a quiet pair on a long
// interval can go a minute without a trade. It stays open while the server answers, and is closed as a
// silent one is when the ping fails or no pong comes within 10 s.
func TestASilentSocketIsPinged(t *testing.T) {
	pings := make(chan context.Context, 10)
	answers := make(chan error, 10)
	h := newHarness(t)
	h.ping = func(ctx context.Context) error {
		pings <- ctx
		select {
		case err := <-answers:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	c, w := h.opened()

	// The server answers: the socket stays open, and the silence is counted from the pong.
	w.fire()
	recv(t, pings, "ping")
	h.wantWait(10 * time.Second)
	answers <- nil
	w = h.wantWait(60 * time.Second)
	none(t, h.ups, "update")
	if c.isClosed() {
		t.Fatal("a socket that answered the ping was closed")
	}
	c.send(t, kline1) // and it is still read
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	w = h.wantWait(60 * time.Second)

	// The ping fails.
	w.fire()
	recv(t, pings, "ping")
	h.wantWait(10 * time.Second)
	answers <- errClosed
	h.wantUpdate(Update{State: Connecting})
	if !c.isClosed() {
		t.Error("a socket whose ping failed wasn't closed")
	}
	h.wantWait(3 * time.Second).fire()
	h.wantDial(spot1)
	h.wantUpdate(Update{State: Streaming})
	h.wantRepair()
	c2 := recv(t, h.conns, "socket")
	w = h.wantWait(60 * time.Second)

	// No pong comes: 10 s later the socket is closed, and the ping is given up.
	w.fire()
	ping := recv(t, pings, "ping")
	h.wantWait(10 * time.Second).fire()
	h.wantUpdate(Update{State: Connecting})
	if !c2.isClosed() {
		t.Error("a socket that didn't answer the ping wasn't closed")
	}
	select {
	case <-ping.Done():
	case <-time.After(time.Second):
		t.Error("the unanswered ping wasn't given up")
	}
	h.stop()
}

func TestPollPlan(t *testing.T) {
	h := newHarness(t)
	moved := slices.Clone(fiveBars)
	moved[4].Close = 2.05
	h.result = func(n int) (series.Chart, error) {
		if n >= 2 {
			return series.Chart{Candles: moved}, nil
		}
		return series.Chart{Candles: fiveBars}, nil
	}
	h.start("US:AAPL", "1D", PlanFor("US:AAPL", "Nasdaq", "1D"))
	h.wantUpdate(Update{State: Polling})
	for i, want := range [][]series.Candle{fiveBars, nil, moved} {
		w := h.wantWait(10 * time.Second)
		none(t, h.candles, "call of Candles before the wait ends")
		w.fire()
		h.wantCandles("US:AAPL", "1D")
		if want == nil { // the same bars as the poll before: nothing goes out
			none(t, h.ups, fmt.Sprintf("update of poll %d", i))
			continue
		}
		h.wantUpdate(Update{Bars: want, State: Polling, Poll: true})
	}
	none(t, h.dials, "dial")
	h.stop()
}

func TestPollErrorsAreSkipped(t *testing.T) {
	h := newHarness(t)
	h.result = func(n int) (series.Chart, error) {
		switch n {
		case 0:
			return series.Chart{}, errors.New("rate limited")
		case 1:
			return series.Chart{}, nil // no bars: nothing to send
		}
		return series.Chart{Candles: fiveBars}, nil
	}
	h.start("KRAKEN:XBTUSD", "1h", PlanFor("KRAKEN:XBTUSD", "Kraken", "1h"))
	h.wantUpdate(Update{State: Polling})
	for range 2 {
		h.wantWait(3 * time.Second).fire()
		h.wantCandles("KRAKEN:XBTUSD", "1h")
	}
	h.wantWait(3 * time.Second).fire()
	h.wantCandles("KRAKEN:XBTUSD", "1h")
	h.wantUpdate(Update{Bars: fiveBars, State: Polling, Poll: true}) // the first update is the third poll's
	h.stop()
}

func TestStopEndsEverything(t *testing.T) {
	t.Run("while dialling", func(t *testing.T) {
		h := newHarness(t)
		h.dialBlocks.Store(true)
		h.start("BINANCE:BTCUSDT", "1h", spotPlan())
		h.wantDial(spot1)
		h.wantUpdate(Update{State: Connecting})
		h.stop()
		none(t, h.dials, "dial")
		none(t, h.ups, "update")
	})
	t.Run("during the poll after the socket opened", func(t *testing.T) {
		h := newHarness(t)
		h.candleBlock = true
		h.start("BINANCE:BTCUSDT", "1h", spotPlan())
		h.wantDial(spot1)
		h.wantUpdate(Update{State: Connecting})
		h.wantUpdate(Update{State: Streaming})
		h.wantCandles("BINANCE:BTCUSDT", "1h")
		c := recv(t, h.conns, "socket")
		h.stop()
		if !c.isClosed() {
			t.Error("the socket is still open")
		}
		none(t, h.ups, "update")
		h.clk.noneOf(t, 60*time.Second) // the socket wasn't read
	})
	t.Run("while a ping is out", func(t *testing.T) {
		h := newHarness(t)
		h.ping = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
		c, w := h.opened()
		w.fire()
		h.wantWait(10 * time.Second)
		h.stop() // Done within a second: the ping's goroutine has ended too
		if !c.isClosed() {
			t.Error("the socket is still open")
		}
		none(t, h.ups, "update")
	})
	t.Run("while reading", func(t *testing.T) {
		h := newHarness(t)
		c, w := h.opened()
		h.stop()
		if !c.isClosed() {
			t.Error("the socket is still open")
		}
		w.fire()
		none(t, h.ups, "update")
		none(t, h.dials, "dial")
	})
	t.Run("while waiting to reconnect", func(t *testing.T) {
		h := newHarness(t)
		c, _ := h.opened()
		close(c.msgs)
		h.wantUpdate(Update{State: Connecting})
		w := h.wantWait(3 * time.Second)
		h.stop()
		w.fire()
		none(t, h.dials, "dial")
		none(t, h.ups, "update")
	})
	t.Run("while waiting for a poll", func(t *testing.T) {
		h := newHarness(t)
		h.start("US:AAPL", "1D", PlanFor("US:AAPL", "Nasdaq", "1D"))
		h.wantUpdate(Update{State: Polling})
		w := h.wantWait(10 * time.Second)
		h.stop()
		w.fire()
		none(t, h.candles, "call of Candles")
		none(t, h.ups, "update")
	})
	t.Run("while a poll is under way", func(t *testing.T) {
		h := newHarness(t)
		h.candleBlock = true
		h.start("US:AAPL", "1D", PlanFor("US:AAPL", "Nasdaq", "1D"))
		h.wantUpdate(Update{State: Polling})
		h.wantWait(10 * time.Second).fire()
		h.wantCandles("US:AAPL", "1D")
		h.stop()
		none(t, h.ups, "update")
		h.clk.noNewWaits(t)
	})
	t.Run("twice", func(t *testing.T) {
		h := newHarness(t)
		h.opened()
		h.stop()
		h.stop()
	})
}

// Without a Dial (a page that has no socket yet), a socket plan polls and dials nothing.
func TestASocketPlanWithoutADialPolls(t *testing.T) {
	h := newHarness(t)
	f := Start(context.Background(), "BINANCE:BTCUSDT", "1h", spotPlan(), Deps{
		Candles: func(context.Context, string, string, int) (series.Chart, error) {
			return series.Chart{Candles: fiveBars}, nil
		},
		After: h.clk.After,
	}, func(u Update) { h.ups <- u })
	h.wantUpdate(Update{State: Polling})
	h.wantWait(3 * time.Second).fire()
	h.wantUpdate(Update{Bars: fiveBars, State: Polling, Poll: true})
	f.Stop()
	<-f.Done()
}

// Cancelling the context Start was given stops the feed as Stop does.
func TestCancellingTheContextStopsTheFeed(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	f := Start(ctx, "US:AAPL", "1D", PlanFor("US:AAPL", "Nasdaq", "1D"), Deps{
		After: h.clk.After,
	}, func(u Update) { h.ups <- u })
	h.wantUpdate(Update{State: Polling})
	w := h.wantWait(10 * time.Second)
	cancel()
	select {
	case <-f.Done():
	case <-time.After(time.Second):
		t.Fatal("the feed's goroutines hadn't ended a second after its context was cancelled")
	}
	w.fire()
	none(t, h.ups, "update")
}

// Messages that arrive while a ping is out show the socket is alive: the pong's deadline is dropped, so
// a pong that is slow to be read doesn't close a socket that streams.
func TestMessagesWhileAPingIsOutKeepTheSocket(t *testing.T) {
	pings := make(chan context.Context, 10)
	h := newHarness(t)
	h.ping = func(ctx context.Context) error {
		pings <- ctx
		<-ctx.Done()
		return ctx.Err()
	}
	c, w := h.opened()
	w.fire()
	recv(t, pings, "ping")
	pong := h.wantWait(10 * time.Second)
	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	h.wantWait(60 * time.Second)
	pong.fire()
	none(t, h.ups, "update")
	if c.isClosed() {
		t.Error("a socket that streams while its ping is out was closed at the pong's deadline")
	}
	h.stop()
}

// A feed says who answered each poll: while it polls, and the poll it makes when a socket opens. When a
// stream's own source is down another one answers /api/candles, and the chart must not take those bars
// for its own source's (the shell's source rule).
func TestAPollSaysWhoAnswered(t *testing.T) {
	h := newHarness(t)
	var up atomic.Bool
	h.opens = func(string) bool { return up.Load() }
	h.result = func(n int) (series.Chart, error) {
		return series.Chart{Provider: []string{"Coinbase", "Binance"}[n%2], Candles: fiveBars}, nil
	}
	h.start("BINANCE:BTCUSDT", "1h", retryPlan())
	h.wantDial(spot1)
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Connecting})
	h.wantUpdate(Update{State: Polling})
	retry := h.wantWait(3 * time.Second)
	h.wantWait(4 * time.Second).fire()
	h.wantCandles("BINANCE:BTCUSDT", "1h")
	h.wantUpdate(Update{Bars: fiveBars, State: Polling, Poll: true, Source: "Coinbase"})
	up.Store(true)
	retry.fire()
	h.wantDial(spot1)
	h.wantUpdate(Update{State: Streaming})
	h.wantCandles("BINANCE:BTCUSDT", "1h")
	h.wantUpdate(Update{Bars: fiveBars, State: Streaming, Poll: true, Source: "Binance"})
	h.stop()
}
