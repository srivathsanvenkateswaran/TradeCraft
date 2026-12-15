package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// fakeBinance is a server that speaks Binance's combined-stream protocol in memory, and counts what the
// hub does to it: every dial, every message with its time, and the streams each connection carries.
type fakeBinance struct {
	mu     sync.Mutex
	conns  []*fakeConn
	dials  []fakeDial
	down   map[string]bool // hosts that refuse
	hang   bool            // dials wait for their context
	refuse map[string]bool // streams whose SUBSCRIBE is answered with an error
	mute   bool            // SUBSCRIBEs get no answer
	noPing bool            // connections can't ping
	deaf   bool            // pings get no pong
}

type fakeDial struct {
	url string
	at  time.Time
	ok  bool
}

type fakeMsg struct {
	at     time.Time
	method string // SUBSCRIBE, UNSUBSCRIBE, PING
	params []string
}

type fakeConn struct {
	srv    *fakeBinance
	url    string
	at     time.Time
	msgs   []fakeMsg
	subs   map[string]bool
	queue  [][]byte
	more   chan struct{}
	closed chan struct{}
	once   sync.Once
}

// pingConn is a fakeConn that can ping.
type pingConn struct{ *fakeConn }

func newFakeBinance() *fakeBinance {
	return &fakeBinance{down: map[string]bool{}, refuse: map[string]bool{}}
}

func (f *fakeBinance) dial(ctx context.Context, url string, _ http.Header) (Conn, error) {
	f.mu.Lock()
	if f.hang {
		f.dials = append(f.dials, fakeDial{url, time.Now(), false})
		f.mu.Unlock()
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ok := !f.down[url] && !f.down["*"]
	f.dials = append(f.dials, fakeDial{url, time.Now(), ok})
	if !ok {
		f.mu.Unlock()
		return nil, errors.New("refused")
	}
	c := &fakeConn{srv: f, url: url, at: time.Now(), subs: map[string]bool{}, more: make(chan struct{}, 1), closed: make(chan struct{})}
	f.conns = append(f.conns, c)
	noPing := f.noPing
	f.mu.Unlock()
	if noPing {
		return c, nil
	}
	return pingConn{c}, nil
}

func (c *fakeConn) Read(ctx context.Context) ([]byte, error) {
	for {
		c.srv.mu.Lock()
		if len(c.queue) > 0 {
			m := c.queue[0]
			c.queue = c.queue[1:]
			c.srv.mu.Unlock()
			return m, nil
		}
		c.srv.mu.Unlock()
		select {
		case <-c.more:
		case <-c.closed:
			return nil, errors.New("closed")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *fakeConn) Write(ctx context.Context, msg []byte) error {
	select {
	case <-c.closed:
		return errors.New("closed")
	default:
	}
	var m struct {
		Method string   `json:"method"`
		Params []string `json:"params"`
		ID     int64    `json:"id"`
	}
	if err := json.Unmarshal(msg, &m); err != nil {
		return err
	}
	f := c.srv
	f.mu.Lock()
	defer f.mu.Unlock()
	c.msgs = append(c.msgs, fakeMsg{time.Now(), m.Method, m.Params})
	refused := false
	for _, s := range m.Params {
		switch {
		case m.Method == "SUBSCRIBE" && f.refuse[s]:
			refused = true
		case m.Method == "SUBSCRIBE":
			c.subs[s] = true
		default:
			delete(c.subs, s)
		}
	}
	switch {
	case f.mute:
	case refused:
		c.sendLocked([]byte(fmt.Sprintf(`{"error":{"code":2,"msg":"Invalid request"},"id":%d}`, m.ID)))
	default:
		c.sendLocked([]byte(fmt.Sprintf(`{"result":null,"id":%d}`, m.ID)))
	}
	return nil
}

func (c pingConn) Ping(ctx context.Context) error {
	f := c.srv
	f.mu.Lock()
	c.msgs = append(c.msgs, fakeMsg{at: time.Now(), method: "PING"})
	deaf := f.deaf
	f.mu.Unlock()
	if deaf {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.closed:
			return errors.New("closed")
		}
	}
	return nil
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

func (c *fakeConn) sendLocked(msg []byte) {
	c.queue = append(c.queue, msg)
	select {
	case c.more <- struct{}{}:
	default:
	}
}

// kline is a kline message's data for a bar that opened at t (seconds) with close c, sent at event time e.
func kline(t int64, c float64, e int64) string {
	return fmt.Sprintf(`{"e":"kline","E":%d,"s":"X","k":{"t":%d,"T":%d,"o":"1","h":"%g","l":"1","c":"%g","v":"3","x":false}}`,
		e, t*1000, t*1000+59999, max(c, 1), c)
}

// push sends a kline of stream on every open connection that carries it, and says how many did.
func (f *fakeBinance) push(stream string, t int64, c float64, e int64) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, conn := range f.conns {
		if conn.subs[stream] && !conn.isClosed() {
			conn.sendLocked([]byte(fmt.Sprintf(`{"stream":%q,"data":%s}`, stream, kline(t, c, e))))
			n++
		}
	}
	return n
}

// open is the connections that aren't closed.
func (f *fakeBinance) open() []*fakeConn {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*fakeConn
	for _, c := range f.conns {
		if !c.isClosed() {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeBinance) all() []*fakeConn {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.conns)
}

func (f *fakeBinance) dialCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.dials)
}

func (f *fakeBinance) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// streams is what c carries, in order.
func (c *fakeConn) streams() []string {
	c.srv.mu.Lock()
	defer c.srv.mu.Unlock()
	out := make([]string, 0, len(c.subs))
	for s := range c.subs {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (c *fakeConn) sent() []fakeMsg {
	c.srv.mu.Lock()
	defer c.srv.mu.Unlock()
	return slices.Clone(c.msgs)
}

// checkLimits fails the test when the hub broke one of Binance's limits on any connection: more than 4
// messages in a second (5 are allowed; the hub keeps one for the pongs), more than 200 streams in a message,
// more than 1,024 streams on a connection, or more than 300 dials in five minutes.
func (f *fakeBinance) checkLimits(t *testing.T) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, c := range f.conns {
		for j, m := range c.msgs {
			if len(m.params) > 200 {
				t.Errorf("connection %d: a %s names %d streams, over 200", i, m.method, len(m.params))
			}
			n := 0
			for _, later := range c.msgs[j:] {
				if later.at.Sub(m.at) < time.Second {
					n++
				}
			}
			if n > 4 {
				t.Errorf("connection %d: %d messages within a second of %v, over 4", i, n, m.at.Format("15:04:05.000"))
			}
		}
		if len(c.subs) > 1024 {
			t.Errorf("connection %d carries %d streams, over 1,024", i, len(c.subs))
		}
	}
	for j, d := range f.dials {
		n := 0
		for _, later := range f.dials[j:] {
			if later.at.Sub(d.at) < 5*time.Minute {
				n++
			}
		}
		if n > 300 {
			t.Errorf("%d dials within five minutes of %v, over 300", n, d.at.Format("15:04:05"))
		}
	}
}

// fakeCandles answers the hub's requests for the last bars and counts them.
type fakeCandles struct {
	mu       sync.Mutex
	bars     map[string][]series.Candle // by symbol
	provider map[string]string
	fresh    map[string]series.Freshness
	calls    []candleCall
	err      error
	block    chan struct{} // when non-nil, a request waits for it or its context
}

type candleCall struct {
	symbol, tf string
	at         time.Time
	prio       int
}

func newFakeCandles() *fakeCandles {
	return &fakeCandles{bars: map[string][]series.Candle{}, provider: map[string]string{}, fresh: map[string]series.Freshness{}}
}

func (f *fakeCandles) set(symbol string, bars ...series.Candle) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bars[symbol] = bars
}

func (f *fakeCandles) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func bar(t int64, c float64) series.Candle {
	return series.Candle{Time: t, Open: 1, High: max(c, 1), Low: 1, Close: c, Volume: 3}
}

// got collects a subscriber's updates.
type got struct {
	mu sync.Mutex
	us []Update
}

func (g *got) add(u Update) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.us = append(g.us, u)
}

func (g *got) all() []Update {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.us)
}

// states is the states in the order they changed.
func (g *got) states() []string {
	var out []string
	for _, u := range g.all() {
		if s := u.State.String(); len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}

// closes is the closes of the stream's bars it got, polls left out.
func (g *got) closes() []float64 {
	var out []float64
	for _, u := range g.all() {
		if !u.Poll {
			for _, b := range u.Bars {
				out = append(out, b.Close)
			}
		}
	}
	return out
}

// shut closes the hub and waits for its goroutines, which a test's bubble must not leave behind.
func shut(t *testing.T, h *Hub) {
	t.Helper()
	h.Close()
	select {
	case <-h.Done():
	case <-time.After(time.Minute):
		t.Fatalf("the hub's goroutines didn't end: %d are left", h.Tasks())
	}
}

func (f *fakeCandles) load(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	f.mu.Lock()
	f.calls = append(f.calls, candleCall{symbol, tf, time.Now(), int(providersPriority(ctx))})
	bars, err, block := slices.Clone(f.bars[symbol]), f.err, f.block
	provider, fresh := f.provider[symbol], f.fresh[symbol]
	f.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return series.Chart{}, ctx.Err()
		}
	}
	if err != nil {
		return series.Chart{}, err
	}
	if len(bars) > limit {
		bars = bars[len(bars)-limit:]
	}
	return series.Chart{Symbol: symbol, Tf: tf, Provider: provider, Candles: bars, Freshness: fresh}, nil
}
