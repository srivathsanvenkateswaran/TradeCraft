// Package hubtest has what the tests of the hub and of its users stand in for the network with: a server
// that speaks Binance's combined-stream protocol in memory and counts what is done to it, and a source of
// bars. Nothing here reaches the network.
package hubtest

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

	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// Binance is a server that speaks Binance's combined-stream protocol in memory, and counts what the
// hub does to it: every dial, every message with its time, and the streams each connection carries.
type Binance struct {
	Mu     sync.Mutex
	Conns  []*Conn
	Dials  []DialRec
	Down   map[string]bool // hosts that refuse; "*" is all of them
	Hang   bool            // dials wait for their context
	Refuse map[string]bool // streams that make a SUBSCRIBE naming them fail as a whole, and the connection go silent and close 5 s later
	Mute   bool            // SUBSCRIBEs get no answer
	NoPing bool            // connections can't ping
	Deaf   bool            // pings get no pong
}

// RefusedCloses is how long after a refused SUBSCRIBE the fake closes the connection.
const RefusedCloses = 5 * time.Second

type DialRec struct {
	URL string
	At  time.Time
	OK  bool
}

type Msg struct {
	At     time.Time
	Method string // SUBSCRIBE, UNSUBSCRIBE, PING
	Params []string
}

type Conn struct {
	srv    *Binance
	URL    string
	At     time.Time
	Msgs   []Msg
	Subs   map[string]bool
	silent bool // it refused a SUBSCRIBE: Binance answers nothing more on such a connection
	queue  [][]byte
	more   chan struct{}
	closed chan struct{}
	once   sync.Once
}

// PingConn is a Conn that can ping.
type PingConn struct{ *Conn }

func NewBinance() *Binance {
	return &Binance{Down: map[string]bool{}, Refuse: map[string]bool{}}
}

// Socket is what Dial returns: a hub.Conn, which this package doesn't name so that the hub's own tests can
// use it. A connection can also ping unless NoPing is set.
type Socket interface {
	Read(ctx context.Context) ([]byte, error)
	Write(ctx context.Context, msg []byte) error
	Close()
}

// Dial is the hub's Options.Dial, but for its result's type.
func (f *Binance) Dial(ctx context.Context, url string, _ http.Header) (Socket, error) {
	f.Mu.Lock()
	if f.Hang {
		f.Dials = append(f.Dials, DialRec{url, time.Now(), false})
		f.Mu.Unlock()
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ok := !f.Down[url] && !f.Down["*"]
	f.Dials = append(f.Dials, DialRec{url, time.Now(), ok})
	if !ok {
		f.Mu.Unlock()
		return nil, errors.New("refused")
	}
	c := &Conn{srv: f, URL: url, At: time.Now(), Subs: map[string]bool{}, more: make(chan struct{}, 1), closed: make(chan struct{})}
	f.Conns = append(f.Conns, c)
	noPing := f.NoPing
	f.Mu.Unlock()
	if noPing {
		return c, nil
	}
	return PingConn{c}, nil
}

func (c *Conn) Read(ctx context.Context) ([]byte, error) {
	for {
		c.srv.Mu.Lock()
		if len(c.queue) > 0 {
			m := c.queue[0]
			c.queue = c.queue[1:]
			c.srv.Mu.Unlock()
			return m, nil
		}
		c.srv.Mu.Unlock()
		select {
		case <-c.more:
		case <-c.closed:
			return nil, errors.New("closed")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *Conn) Write(ctx context.Context, msg []byte) error {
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
	f.Mu.Lock()
	defer f.Mu.Unlock()
	c.Msgs = append(c.Msgs, Msg{time.Now(), m.Method, m.Params})
	if c.silent {
		// After a refusal Binance answers nothing more on the connection, on spot and futures, until it
		// closes it: what is asked for meanwhile doesn't start.
		return nil
	}
	// One name it refuses, and Binance refuses the whole SUBSCRIBE: none of its streams start.
	refused := false
	for _, s := range m.Params {
		refused = refused || m.Method == "SUBSCRIBE" && f.Refuse[s]
	}
	for _, s := range m.Params {
		switch {
		case refused:
		case m.Method == "SUBSCRIBE":
			c.Subs[s] = true
		default:
			delete(c.Subs, s)
		}
	}
	switch {
	case f.Mute:
	case refused:
		c.sendLocked([]byte(fmt.Sprintf(`{"error":{"code":2,"msg":"Invalid request: invalid stream"},"id":%d}`, m.ID)))
		// And about 5 s later it closes the connection (1008, "Invalid request"), as measured on spot and
		// futures on 2026-12-15.
		c.silent = true
		time.AfterFunc(RefusedCloses, c.Close)
	default:
		c.sendLocked([]byte(fmt.Sprintf(`{"result":null,"id":%d}`, m.ID)))
	}
	return nil
}

func (c PingConn) Ping(ctx context.Context) error {
	f := c.srv
	f.Mu.Lock()
	c.Msgs = append(c.Msgs, Msg{At: time.Now(), Method: "PING"})
	deaf := f.Deaf
	f.Mu.Unlock()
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

func (c *Conn) Close() { c.once.Do(func() { close(c.closed) }) }

func (c *Conn) IsClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

func (c *Conn) sendLocked(msg []byte) {
	c.queue = append(c.queue, msg)
	select {
	case c.more <- struct{}{}:
	default:
	}
}

// kline is a kline message's data for a bar that opened at t (seconds) with close c, sent at event time e.
func Kline(t int64, c float64, e int64) string {
	return fmt.Sprintf(`{"e":"kline","E":%d,"s":"X","k":{"t":%d,"T":%d,"o":"1","h":"%g","l":"1","c":"%g","v":"3","x":false}}`,
		e, t*1000, t*1000+59999, max(c, 1), c)
}

// push sends a kline of stream on every open connection that carries it, and says how many did.
func (f *Binance) Push(stream string, t int64, c float64, e int64) int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := 0
	for _, conn := range f.Conns {
		if conn.Subs[stream] && !conn.IsClosed() {
			conn.sendLocked([]byte(fmt.Sprintf(`{"stream":%q,"data":%s}`, stream, Kline(t, c, e))))
			n++
		}
	}
	return n
}

// PushData sends data, a message's "data" as Binance has it, on every open connection that carries stream,
// and says how many did: a 24-hour ticker's, say.
func (f *Binance) PushData(stream, data string) int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := 0
	for _, conn := range f.Conns {
		if conn.Subs[stream] && !conn.IsClosed() {
			conn.sendLocked([]byte(fmt.Sprintf(`{"stream":%q,"data":%s}`, stream, data)))
			n++
		}
	}
	return n
}

// open is the connections that aren't closed.
func (f *Binance) Open() []*Conn {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var out []*Conn
	for _, c := range f.Conns {
		if !c.IsClosed() {
			out = append(out, c)
		}
	}
	return out
}

func (f *Binance) All() []*Conn {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Conns)
}

func (f *Binance) DialCount() int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return len(f.Dials)
}

func (f *Binance) Do(fn func()) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	fn()
}

// streams is what c carries, in order.
func (c *Conn) Streams() []string {
	c.srv.Mu.Lock()
	defer c.srv.Mu.Unlock()
	out := make([]string, 0, len(c.Subs))
	for s := range c.Subs {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (c *Conn) Sent() []Msg {
	c.srv.Mu.Lock()
	defer c.srv.Mu.Unlock()
	return slices.Clone(c.Msgs)
}

// checkLimits fails the test when the hub broke one of Binance's limits on any connection: more than 4
// messages in a second (5 are allowed; the hub keeps one for the pongs), more than 200 streams in a message,
// more than 1,024 streams on a connection, or more than 300 dials in five minutes.
func (f *Binance) CheckLimits(t *testing.T) {
	t.Helper()
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i, c := range f.Conns {
		for j, m := range c.Msgs {
			if len(m.Params) > 200 {
				t.Errorf("connection %d: a %s names %d streams, over 200", i, m.Method, len(m.Params))
			}
			n := 0
			for _, later := range c.Msgs[j:] {
				if later.At.Sub(m.At) < time.Second {
					n++
				}
			}
			if n > 4 {
				t.Errorf("connection %d: %d messages within a second of %v, over 4", i, n, m.At.Format("15:04:05.000"))
			}
		}
		if len(c.Subs) > 1024 {
			t.Errorf("connection %d carries %d streams, over 1,024", i, len(c.Subs))
		}
	}
	for j, d := range f.Dials {
		n := 0
		for _, later := range f.Dials[j:] {
			if later.At.Sub(d.At) < 5*time.Minute {
				n++
			}
		}
		if n > 300 {
			t.Errorf("%d dials within five minutes of %v, over 300", n, d.At.Format("15:04:05"))
		}
	}
}

// Candles answers the hub's requests for the last bars and counts them.
type Candles struct {
	Mu       sync.Mutex
	Bars     map[string][]series.Candle // by symbol
	Provider map[string]string
	Fresh    map[string]series.Freshness
	Calls    []Call
	Err      error
	Block    chan struct{}  // when non-nil, a request waits for it or its context
	Fails    map[string]int // by interval, how many more requests for it fail
}

type Call struct {
	Symbol, TF string
	At         time.Time
	Prio       int
}

func NewCandles() *Candles {
	return &Candles{Bars: map[string][]series.Candle{}, Provider: map[string]string{}, Fresh: map[string]series.Freshness{}, Fails: map[string]int{}}
}

func (f *Candles) Set(symbol string, bars ...series.Candle) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Bars[symbol] = bars
}

func (f *Candles) Count() int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return len(f.Calls)
}

func Bar(t int64, c float64) series.Candle {
	return series.Candle{Time: t, Open: 1, High: max(c, 1), Low: 1, Close: c, Volume: 3}
}

func (f *Candles) Load(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	f.Mu.Lock()
	f.Calls = append(f.Calls, Call{symbol, tf, time.Now(), int(providers.PriorityOf(ctx))})
	bars, err, block := slices.Clone(f.Bars[symbol]), f.Err, f.Block
	if f.Fails[tf] > 0 {
		f.Fails[tf]--
		err = errors.New("the source failed")
	}
	provider, fresh := f.Provider[symbol], f.Fresh[symbol]
	f.Mu.Unlock()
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
