package live

import (
	"context"
	"errors"
	"io"
	"reflect"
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

type candlesCall struct {
	symbol, tf string
	limit      int
}

// harness runs one feed against fakes and records what it does.
type harness struct {
	t       *testing.T
	dials   chan string    // every URL dialled, in order
	conns   chan *fakeConn // every socket that opened, in order
	waits   chan wait      // every After, in order
	candles chan candlesCall
	ups     chan Update
	stopped atomic.Bool // set once Stop has returned
	feed    *Feed

	// opens says whether a dial of url opens; nil opens every one. dialBlocks makes Dial wait for its
	// context instead.
	opens      func(url string) bool
	dialBlocks bool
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
		waits:   make(chan wait, 100),
		candles: make(chan candlesCall, 100),
		ups:     make(chan Update, 100),
	}
}

func (h *harness) start(symbol, tf string, p Plan) {
	h.t.Helper()
	d := Deps{
		Dial: func(ctx context.Context, url string) (Conn, error) {
			h.dials <- url
			if h.dialBlocks {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			if h.opens != nil && !h.opens(url) {
				return nil, errors.New("connection refused")
			}
			c := newFakeConn()
			h.conns <- c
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
		After: func(d time.Duration) <-chan time.Time {
			c := make(chan time.Time, 1)
			h.waits <- wait{d, c}
			return c
		},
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
	w := recv(h.t, h.waits, "wait")
	if w.d != d {
		h.t.Fatalf("waits %v, want %v", w.d, d)
	}
	return w
}

func (h *harness) wantCandles(symbol, tf string) {
	h.t.Helper()
	if got, want := recv(h.t, h.candles, "call of Candles"), (candlesCall{symbol, tf, 5}); got != want {
		h.t.Fatalf("Candles%+v, want %+v", got, want)
	}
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
	c := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c.send(t, kline1)
	h.wantUpdate(Update{Bars: []series.Candle{bar1}, State: Streaming})
	none(t, h.dials, "dial")
	h.stop()
}

func TestPollsWhenNoHostOpens(t *testing.T) {
	h := newHarness(t)
	h.opens = func(string) bool { return false }
	h.start("BINANCE:BTCUSDT", "1h", spotPlan())
	h.wantDial(spot1)
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Connecting})
	h.wantUpdate(Update{State: Polling})
	for range 3 {
		w := h.wantWait(3 * time.Second)
		none(t, h.candles, "call of Candles before the wait ends")
		w.fire()
		h.wantCandles("BINANCE:BTCUSDT", "1h")
		h.wantUpdate(Update{Bars: fiveBars, State: Polling})
	}
	none(t, h.dials, "dial") // as in the browser, the feed polls from then on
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
	c2 := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c2.send(t, kline2)
	h.wantUpdate(Update{Bars: []series.Candle{bar2}, State: Streaming})
	h.stop()
}

// A socket whose second host opened starts over from the first after a close, and a socket that no
// host opens any more falls back to polling, as the browser's startLive does.
func TestAReconnectThatFailsPolls(t *testing.T) {
	h := newHarness(t)
	var down atomic.Bool
	h.opens = func(url string) bool { return url == spot2 && !down.Load() }
	h.start("BINANCE:BTCUSDT", "1h", spotPlan())
	h.wantDial(spot1)
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Connecting})
	h.wantUpdate(Update{State: Streaming})
	c := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)

	down.Store(true)
	close(c.msgs)
	h.wantUpdate(Update{State: Connecting})
	h.wantWait(3 * time.Second).fire()
	h.wantDial(spot1)
	h.wantDial(spot2)
	h.wantUpdate(Update{State: Polling})
	h.wantWait(3 * time.Second).fire()
	h.wantCandles("BINANCE:BTCUSDT", "1h")
	h.wantUpdate(Update{Bars: fiveBars, State: Polling})
	h.stop()
}

// The laptop sleeps, or the network drops without a word: the socket stays open and says nothing. After
// 60 s of silence the feed closes it and reconnects as it does after a close. Each message starts the
// 60 s again.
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
	c2 := recv(t, h.conns, "socket")
	h.wantWait(60 * time.Second)
	c2.send(t, kline2)
	h.wantUpdate(Update{Bars: []series.Candle{bar2}, State: Streaming})
	h.stop()
}

func TestPollPlan(t *testing.T) {
	h := newHarness(t)
	h.start("US:AAPL", "1D", PlanFor("US:AAPL", "Nasdaq", "1D"))
	h.wantUpdate(Update{State: Polling})
	for range 2 {
		w := h.wantWait(10 * time.Second)
		none(t, h.candles, "call of Candles before the wait ends")
		w.fire()
		h.wantCandles("US:AAPL", "1D")
		h.wantUpdate(Update{Bars: fiveBars, State: Polling})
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
	h.wantUpdate(Update{Bars: fiveBars, State: Polling}) // the first update is the third poll's
	h.stop()
}

func TestStopEndsEverything(t *testing.T) {
	t.Run("while dialling", func(t *testing.T) {
		h := newHarness(t)
		h.dialBlocks = true
		h.start("BINANCE:BTCUSDT", "1h", spotPlan())
		h.wantDial(spot1)
		h.wantUpdate(Update{State: Connecting})
		h.stop()
		none(t, h.dials, "dial")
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
		none(t, h.waits, "wait")
	})
	t.Run("twice", func(t *testing.T) {
		h := newHarness(t)
		h.opened()
		h.stop()
		h.stop()
	})
}

// Cancelling the context Start was given stops the feed as Stop does.
func TestCancellingTheContextStopsTheFeed(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	f := Start(ctx, "US:AAPL", "1D", PlanFor("US:AAPL", "Nasdaq", "1D"), Deps{
		After: func(d time.Duration) <-chan time.Time {
			c := make(chan time.Time, 1)
			h.waits <- wait{d, c}
			return c
		},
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
