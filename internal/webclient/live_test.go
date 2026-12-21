package webclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
)

// liveServer is the server's /api/live/subscribe as a Fetcher: it keeps what the page sent, and answers
// what the test tells it to.
type liveServer struct {
	mu          sync.Mutex
	posts       [][]string // each request's subs, as "symbol tf provider"
	joins       []map[string]int
	candles     func(path string) (series.Chart, error) // answers /api/candles; nil is a 404
	unreachable []string
	status      int // of the next answers; 0 is 200
	fail        bool
	came        chan struct{}
}

func newLiveServer() *liveServer { return &liveServer{came: make(chan struct{}, 100)} }

func (s *liveServer) Do(_ context.Context, r Request) (int, []byte, error) {
	if strings.HasPrefix(r.Path, "/api/candles") {
		s.mu.Lock()
		candles := s.candles
		s.mu.Unlock()
		if candles != nil {
			ch, err := candles(r.Path)
			if err != nil {
				return 0, nil, err
			}
			b, _ := json.Marshal(ch)
			return 200, b, nil
		}
	}
	if r.Path != "/api/live/subscribe" || r.Method != "POST" {
		return 404, []byte(`{"error":"no such route in this test"}`), nil
	}
	var body struct {
		Client string `json:"client"`
		Subs   []struct {
			Symbol, Provider, TF string
			Join                 int
		}
	}
	if err := json.Unmarshal(r.Body, &body); err != nil || body.Client != "page1" {
		return 400, []byte(`{"error":"bad body"}`), nil
	}
	subs, joins := []string{}, map[string]int{}
	for _, b := range body.Subs {
		subs = append(subs, b.Symbol+" "+b.TF+" "+b.Provider)
		joins[b.Symbol+" "+b.TF+" "+b.Provider] = b.Join
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() { s.came <- struct{}{} }()
	s.posts = append(s.posts, subs)
	s.joins = append(s.joins, joins)
	if s.fail {
		return 0, nil, errors.New("no answer")
	}
	if s.status != 0 {
		return s.status, []byte(`{"error":"refused"}`), nil
	}
	out, _ := json.Marshal(map[string]any{"unreachable": append([]string{}, s.unreachable...)})
	return 200, out, nil
}

func (s *liveServer) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

// last waits for the next request and returns its subs.
func (s *liveServer) last(t *testing.T) []string {
	t.Helper()
	select {
	case <-s.came:
	case <-time.After(5 * time.Second):
		t.Fatal("no subscribe request came")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.posts[len(s.posts)-1]
}

// quietFor fails the test when a request comes within a short while.
func (s *liveServer) quiet(t *testing.T, why string) {
	t.Helper()
	select {
	case <-s.came:
		t.Fatalf("a subscribe request %s", why)
	case <-time.After(50 * time.Millisecond):
	}
}

// taken collects a feed's updates.
type taken struct {
	mu sync.Mutex
	us []live.Update
}

func (k *taken) out(u live.Update) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.us = append(k.us, u)
}

func (k *taken) all() []live.Update {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.us)
}

func liveEventOf(symbol, provider, tf, state string, more string) []byte {
	return []byte(`{"symbol":"` + symbol + `","provider":"` + provider + `","tf":"` + tf + `","kind":"bars","state":"` + state + `"` + more + `}`)
}

const btc = "BINANCE:BTCUSDT 1h Binance"

// Two charts on one symbol and interval are one entry of the page's subscriptions, sent once, and both
// get the stream's updates in order.
func TestLiveSubscribesOnce(t *testing.T) {
	srv := newLiveServer()
	c := &Client{Fetch: srv, ClientID: "page1"}
	var a, b taken
	fa := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	// Before the event stream is open the server doesn't know the page: nothing is sent.
	srv.quiet(t, "came before the event stream was open")
	c.LiveOpened()
	if got := srv.last(t); !reflect.DeepEqual(got, []string{btc}) {
		t.Fatalf("subscribed to %v", got)
	}
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", ""))
	// A second chart on the stream is no second subscription. The list goes out again with another join
	// number for the stream, which has the server send the last bars again: the chart has bars from a
	// moment ago, and a bar may have closed since.
	fb := c.Live("BINANCE:BTCUSDT", "Binance", "1h", b.out)
	if got := srv.last(t); !reflect.DeepEqual(got, []string{btc}) {
		t.Fatalf("after a second chart joined the list is %v", got)
	}
	srv.set(func() {
		if n := len(srv.joins); n != 2 || srv.joins[0][btc] == srv.joins[1][btc] {
			t.Errorf("the join numbers of the two requests are %v", srv.joins)
		}
	})
	if got := c.LiveSubscriptions(); !reflect.DeepEqual(got, []string{btc}) {
		t.Fatalf("the page's subscriptions are %v", got)
	}
	bar := series.Candle{Time: 3600, Open: 1, High: 3, Low: 0.5, Close: 2, Volume: 7}
	js, _ := json.Marshal([]series.Candle{bar})
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", `,"bars":`+string(js)))
	// Another stream's event, and one that isn't JSON, reach nobody.
	c.LiveEvent(liveEventOf("BINANCE:ETHUSDT", "Binance", "1h", "streaming", `,"bars":`+string(js)))
	c.LiveEvent([]byte("{"))
	wantA := []live.Update{{State: live.Connecting}, {State: live.Streaming}, {State: live.Streaming, Bars: []series.Candle{bar}}}
	if got := a.all(); !reflect.DeepEqual(got, wantA) {
		t.Errorf("the first chart got %+v", got)
	}
	// The chart that joined hears the stream's state as it is, then the bar.
	wantB := []live.Update{{State: live.Streaming}, {State: live.Streaming, Bars: []series.Candle{bar}}}
	if got := b.all(); !reflect.DeepEqual(got, wantB) {
		t.Errorf("the second chart got %+v", got)
	}
	fa.Stop()
	fb.Stop()
	srv.last(t)
}

// Stopping one of two feeds changes nothing at the server; stopping the last takes the stream out of the
// page's subscriptions, and what the stream still brings reaches nobody.
func TestStoppingTheLastFeedUnsubscribes(t *testing.T) {
	srv := newLiveServer()
	c := &Client{Fetch: srv, ClientID: "page1"}
	c.LiveOpened()
	var a, b, e taken
	fa := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	srv.last(t)
	fb := c.Live("BINANCE:BTCUSDT", "Binance", "1h", b.out)
	srv.last(t)
	fe := c.Live("US:AAPL", "Yahoo", "1D", e.out)
	if got := srv.last(t); !reflect.DeepEqual(got, []string{btc, "US:AAPL 1D Yahoo"}) {
		t.Fatalf("subscribed to %v", got)
	}
	fa.Stop()
	fa.Stop()
	select {
	case <-fa.Done():
	default:
		t.Error("a stopped feed isn't done")
	}
	srv.quiet(t, "came when one of two charts left the stream")
	fb.Stop()
	if got := srv.last(t); !reflect.DeepEqual(got, []string{"US:AAPL 1D Yahoo"}) {
		t.Fatalf("after the last chart left: %v", got)
	}
	n := len(b.all())
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", ""))
	if len(b.all()) != n || len(a.all()) != 1 {
		t.Error("a stopped feed got an update")
	}
	fe.Stop()
	if got := srv.last(t); len(got) != 0 {
		t.Fatalf("after every chart left: %v", got)
	}
	if got := c.LiveSubscriptions(); len(got) != 0 {
		t.Errorf("the page's subscriptions are %v", got)
	}
	// With nothing subscribed and nothing wanted, a new event stream sends nothing.
	c.LiveClosed()
	c.LiveOpened()
	srv.quiet(t, "came with nothing to subscribe to")
}

// A stream that broke: the hub's charts say Connecting, and the subscriptions go out again when the next
// one is open. A request that the server refuses because it doesn't know the stream waits for that too,
// and one that got no answer is sent again 3 s later.
func TestTheSubscriptionsFollowTheEventStream(t *testing.T) {
	srv := newLiveServer()
	w := &waits{}
	c := &Client{Fetch: srv, ClientID: "page1", After: w.After}
	c.LiveOpened()
	var a taken
	f := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	defer f.Stop()
	srv.last(t)
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", ""))
	c.LiveClosed()
	if got := a.all(); got[len(got)-1].State != live.Connecting {
		t.Errorf("with the stream broken the chart says %v", got[len(got)-1].State)
	}
	srv.quiet(t, "came while the event stream was broken")
	c.LiveOpened()
	if got := srv.last(t); !reflect.DeepEqual(got, []string{btc}) {
		t.Fatalf("after the stream opened again: %v", got)
	}
	// The server ended the stream without the page knowing yet: 409, and no retry until the next open.
	srv.set(func() { srv.status = 409 })
	g := c.Live("US:AAPL", "Yahoo", "1D", func(live.Update) {})
	defer g.Stop()
	srv.last(t)
	srv.quiet(t, "was sent again after a 409")
	srv.set(func() { srv.status = 0 })
	c.LiveOpened()
	if got := srv.last(t); !reflect.DeepEqual(got, []string{btc, "US:AAPL 1D Yahoo"}) {
		t.Fatalf("after the 409 and a new stream: %v", got)
	}
	// No answer: again after 3 s.
	srv.set(func() { srv.fail = true })
	h := c.Live("BINANCE:ETHUSDT", "Binance", "1h", func(live.Update) {})
	defer h.Stop()
	srv.last(t)
	srv.set(func() { srv.fail = false })
	w.fire(t, liveRetry)
	if got := srv.last(t); len(got) != 3 {
		t.Fatalf("the retry sent %v", got)
	}
}

// pageDial is the page's WebSocket in tests: it counts the dials and opens silent sockets.
type pageDial struct {
	mu   sync.Mutex
	urls []string
}

func (d *pageDial) dial(ctx context.Context, url string) (live.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.urls = append(d.urls, url)
	return &silentConn{closed: make(chan struct{})}, nil
}

func (d *pageDial) dialled() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.urls)
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("waited 5 s for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// A host that can't reach Binance: the answer says so, and the page dials Binance itself for its Binance
// charts, as it did before there was a hub. Those leave its subscriptions; the others stay with the hub.
func TestThePageDialsWhenTheHubCant(t *testing.T) {
	srv := newLiveServer()
	srv.unreachable = []string{"binance"}
	d := &pageDial{}
	w := &waits{}
	c := &Client{Fetch: srv, ClientID: "page1", Dial: d.dial, After: w.After}
	c.LiveOpened()
	var a, e taken
	fa := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	fe := c.Live("US:AAPL", "Yahoo", "1D", e.out)
	waitUntil(t, "the page's own socket", func() bool { return len(d.dialled()) == 1 })
	if u := d.dialled()[0]; !strings.HasSuffix(u, "/ws/btcusdt@kline_1h") {
		t.Errorf("dialled %s", u)
	}
	waitUntil(t, "the stream to leave the subscriptions", func() bool {
		return reflect.DeepEqual(c.LiveSubscriptions(), []string{"US:AAPL 1D Yahoo"})
	})
	waitUntil(t, "the socket's state", func() bool {
		got := a.all()
		return got[len(got)-1].State == live.Streaming
	})
	// The hub's updates for the stream the page has taken over reach nobody; AAPL's do.
	n := len(a.all())
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "polling", ""))
	c.LiveEvent(liveEventOf("US:AAPL", "Yahoo", "1D", "polling", ""))
	if len(a.all()) != n {
		t.Error("the hub's update reached a chart on the page's own socket")
	}
	if got := e.all(); len(got) != 2 || got[1].State != live.Polling {
		t.Errorf("AAPL's chart got %+v", got)
	}
	if len(d.dialled()) != 1 {
		t.Errorf("dialled %v: a symbol without a stream doesn't dial", d.dialled())
	}
	// A broken event stream doesn't touch the page's own socket.
	c.LiveClosed()
	if got := a.all(); got[len(got)-1].State != live.Streaming {
		t.Error("the page's own socket went to Connecting with the event stream")
	}
	c.LiveOpened()
	// The last chart's Stop ends the page's socket.
	fa.Stop()
	fe.Stop()
	waitUntil(t, "nothing subscribed", func() bool { return len(c.LiveSubscriptions()) == 0 })
}

// The hub says it polls a symbol that has a stream: the page tries Binance itself. Without a socket of its
// own, or for a symbol without a stream, the page stays with the hub's polls.
func TestThePageDialsWhenTheHubPolls(t *testing.T) {
	srv := newLiveServer()
	d := &pageDial{}
	c := &Client{Fetch: srv, ClientID: "page1", Dial: d.dial, After: (&waits{}).After}
	c.LiveOpened()
	var a taken
	f := c.Live("BINANCE:BTCUSDT.P", "Binance futures", "1h", a.out)
	defer f.Stop()
	srv.last(t)
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT.P", "Binance futures", "1h", "connecting", ""))
	if len(d.dialled()) != 0 {
		t.Fatal("dialled while the hub was connecting")
	}
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT.P", "Binance futures", "1h", "polling", ""))
	waitUntil(t, "the page's own socket", func() bool { return len(d.dialled()) == 1 })
	if u := d.dialled()[0]; !strings.Contains(u, "fstream") || !strings.HasSuffix(u, "btcusdt@kline_1h") {
		t.Errorf("dialled %s", u)
	}
	if got := srv.last(t); len(got) != 0 {
		t.Errorf("the stream stayed in the subscriptions: %v", got)
	}

	// No Dial: the hub's polls are all there is.
	srv2 := newLiveServer()
	srv2.unreachable = []string{"binance"}
	c2 := &Client{Fetch: srv2, ClientID: "page1"}
	c2.LiveOpened()
	var b taken
	g := c2.Live("BINANCE:BTCUSDT", "Binance", "1h", b.out)
	defer g.Stop()
	srv2.last(t)
	c2.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "polling", ""))
	srv2.quiet(t, "came: the page without a socket left the hub")
	if got := b.all(); got[len(got)-1].State != live.Polling {
		t.Errorf("the chart says %v", got[len(got)-1].State)
	}
}

// Bars after a gap come as a poll's, with their source: the chart fills what it missed from them, and
// loads again when more are missing or when another source answered (the shell's liveBars).
func TestAGapAsksForAReload(t *testing.T) {
	srv := newLiveServer()
	c := &Client{Fetch: srv, ClientID: "page1"}
	c.LiveOpened()
	var a taken
	f := c.Live("US:AAPL", "Yahoo", "1D", a.out)
	defer f.Stop()
	srv.last(t)
	bars := testBars(5)
	js, _ := json.Marshal(bars)
	c.LiveEvent(liveEventOf("US:AAPL", "Yahoo", "1D", "streaming", `,"gap":true,"bars":`+string(js)))
	c.LiveEvent(liveEventOf("US:AAPL", "Yahoo", "1D", "polling", `,"poll":true,"source":"Nasdaq","bars":`+string(js)))
	// A Gap without bars: the stream was down and its last bars couldn't be had. The chart loads again.
	c.LiveEvent(liveEventOf("US:AAPL", "Yahoo", "1D", "streaming", `,"gap":true`))
	got := a.all()
	if len(got) != 4 {
		t.Fatalf("%+v", got)
	}
	if u := got[3]; !u.Gap || len(u.Bars) != 0 || u.State != live.Streaming {
		t.Errorf("a Gap without bars came as %+v", u)
	}
	if u := got[1]; !u.Poll || u.State != live.Streaming || !reflect.DeepEqual(u.Bars, bars) {
		t.Errorf("the bars after a gap came as %+v", u)
	}
	if u := got[2]; !u.Poll || u.Source != "Nasdaq" || u.State != live.Polling {
		t.Errorf("a poll came as %+v", u)
	}
}

// A server without the route (an older one at the same address): every chart keeps itself up to date, as
// before there was a hub.
func TestAServerWithoutAHub(t *testing.T) {
	srv := newLiveServer()
	srv.status = 404
	asked := make(chan string, 10)
	w := &waits{}
	c := &Client{ClientID: "page1", After: w.After}
	c.Fetch = fetchFunc(func(ctx context.Context, r Request) (int, []byte, error) {
		if strings.HasPrefix(r.Path, "/api/candles") {
			asked <- r.Path
			b, _ := json.Marshal(series.Chart{Symbol: "US:AAPL", Candles: testBars(5)})
			return 200, b, nil
		}
		return srv.Do(ctx, r)
	})
	c.LiveOpened()
	var a taken
	f := c.Live("US:AAPL", "Yahoo", "1D", a.out)
	srv.last(t)
	w.fire(t, 10*time.Second)
	recv(t, asked)
	waitUntil(t, "the chart's own poll", func() bool {
		got := a.all()
		return got[len(got)-1].Poll
	})
	srv.quiet(t, "was sent again to a server without the route")
	f.Stop()
}

type fetchFunc func(ctx context.Context, r Request) (int, []byte, error)

func (f fetchFunc) Do(ctx context.Context, r Request) (int, []byte, error) { return f(ctx, r) }

// talkConn is a socket of the page's that the test sends messages on.
type talkConn struct {
	msgs   chan string
	once   sync.Once
	closed chan struct{}
}

func newTalkConn() *talkConn {
	return &talkConn{msgs: make(chan string, 10), closed: make(chan struct{})}
}

func (c *talkConn) Read(ctx context.Context) ([]byte, error) {
	select {
	case m := <-c.msgs:
		return []byte(m), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.closed:
		return nil, io.EOF
	}
}

func (c *talkConn) Close() { c.once.Do(func() { close(c.closed) }) }

func (c *talkConn) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

const pageKline = `{"e":"kline","s":"BTCUSDT","k":{"t":3600000,"T":7199999,"o":"1","h":"9","l":"1","c":"%g","v":"3"}}`

// A chart that joins a stream which the page feeds from its own socket gets the last bars too, asked for
// once for that chart, and the socket's bars that came meanwhile after them. The charts that were there
// aren't held up.
func TestAChartThatJoinsThePagesOwnSocketGetsTheLastBars(t *testing.T) {
	srv := newLiveServer()
	srv.unreachable = []string{"binance"}
	conn := newTalkConn()
	gate := make(chan struct{})
	var asked atomic.Int32
	srv.candles = func(string) (series.Chart, error) {
		if asked.Add(1) > 1 { // the first is the socket's own, when it opened
			<-gate
		}
		return series.Chart{Symbol: "BINANCE:BTCUSDT", Provider: "Binance", Candles: testBars(3)}, nil
	}
	c := &Client{Fetch: srv, ClientID: "page1", After: (&waits{}).After}
	c.Dial = func(context.Context, string) (live.Conn, error) { return conn, nil }
	c.LiveOpened()
	var a, b taken
	fa := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	defer fa.Stop()
	waitUntil(t, "the socket's own last bars", func() bool {
		us := a.all()
		return us[len(us)-1].Poll && us[len(us)-1].State == live.Streaming
	})
	n := len(a.all())
	fb := c.Live("BINANCE:BTCUSDT", "Binance", "1h", b.out)
	defer fb.Stop()
	waitUntil(t, "the request for the joiner's bars", func() bool { return asked.Load() == 2 })
	conn.msgs <- fmt.Sprintf(pageKline, 4242.0)
	waitUntil(t, "the socket's bar on the first chart", func() bool { return len(a.all()) == n+1 })
	if us := b.all(); len(us) != 1 || us[0].State != live.Streaming || len(us[0].Bars) != 0 {
		t.Fatalf("before its last bars came the joiner got %+v, want the state alone", us)
	}
	close(gate)
	waitUntil(t, "the joiner's bars", func() bool { return len(b.all()) == 3 })
	us := b.all()
	if !us[1].Poll || us[1].Source != "Binance" || len(us[1].Bars) != 3 || us[1].State != live.Streaming {
		t.Errorf("the joiner's last bars came as %+v", us[1])
	}
	if us[2].Poll || us[2].Bars[0].Close != 4242 {
		t.Errorf("after them came %+v, want the socket's bar", us[2])
	}
	if len(a.all()) != n+1 || asked.Load() != 2 {
		t.Errorf("the first chart got %d more updates and %d requests were made, want 1 and 2", len(a.all())-n, asked.Load())
	}
	// From here on both get the socket's bars as they come.
	conn.msgs <- fmt.Sprintf(pageKline, 4243.0)
	waitUntil(t, "the next bar on both", func() bool { return len(b.all()) == 4 && len(a.all()) == n+2 })
}

// A page whose event stream has been down for 15 s keeps its charts up to date itself, with the browser's
// socket or polls through the server, as before there was a hub: with the app closed, a page that is still
// open goes on showing Binance's prices. When the stream is back the charts return to the hub's.
func TestAPageWithoutItsEventStreamFeedsItself(t *testing.T) {
	srv := newLiveServer()
	w := &waits{}
	var conns []*talkConn
	var mu sync.Mutex
	c := &Client{Fetch: srv, ClientID: "page1", After: w.After}
	c.Dial = func(context.Context, string) (live.Conn, error) {
		mu.Lock()
		defer mu.Unlock()
		conns = append(conns, newTalkConn())
		return conns[len(conns)-1], nil
	}
	dialled := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(conns)
	}
	c.LiveOpened()
	var a, e taken
	fa := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	defer fa.Stop()
	fe := c.Live("US:AAPL", "Yahoo", "1D", e.out)
	defer fe.Stop()
	waitUntil(t, "both subscriptions", func() bool {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		return len(srv.posts) > 0 && len(srv.posts[len(srv.posts)-1]) == 2
	})
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", ""))
	c.LiveClosed()
	// A stream that is back before the 15 s are over changes nothing.
	c.LiveOpened()
	w.fire(t, liveDown)
	time.Sleep(20 * time.Millisecond)
	if dialled() != 0 || len(c.LiveSubscriptions()) != 2 {
		t.Fatalf("a stream that came back within 15 s: %d dials, subscriptions %v", dialled(), c.LiveSubscriptions())
	}
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", ""))
	c.LiveClosed()
	w.fire(t, liveDown)
	waitUntil(t, "the page's own socket", func() bool { return dialled() == 1 })
	waitUntil(t, "Streaming from the page's own socket", func() bool {
		us := a.all()
		return us[len(us)-1].State == live.Streaming
	})
	waitUntil(t, "AAPL's own polls", func() bool {
		us := e.all()
		return us[len(us)-1].State == live.Polling
	})
	// The stream is back: the page asks the hub for both again, and each chart returns when the hub says
	// how it has the stream.
	srv.set(func() { srv.posts = nil })
	c.LiveOpened()
	waitUntil(t, "both asked of the hub again", func() bool {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		return len(srv.posts) > 0 && len(srv.posts[len(srv.posts)-1]) == 2
	})
	mu.Lock()
	own := conns[0]
	mu.Unlock()
	if own.isClosed() {
		t.Fatal("the page's socket was closed before the hub said that it streams")
	}
	n := len(a.all())
	js, _ := json.Marshal(testBars(2))
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", ""))
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", `,"poll":true,"source":"Binance","bars":`+string(js)))
	c.LiveEvent(liveEventOf("US:AAPL", "Yahoo", "1D", "polling", ""))
	waitUntil(t, "the page's socket to close", own.isClosed)
	us := a.all()[n:]
	if len(us) != 2 || us[0].State != live.Streaming || !us[1].Poll || len(us[1].Bars) != 2 {
		t.Errorf("back on the hub the chart got %+v, want the state and the hub's last bars", us)
	}
	if got := c.LiveSubscriptions(); len(got) != 2 {
		t.Errorf("the subscriptions are %v", got)
	}
	m := len(e.all())
	c.LiveEvent(liveEventOf("US:AAPL", "Yahoo", "1D", "polling", `,"poll":true,"source":"Yahoo","bars":`+string(js)))
	if us := e.all(); len(us) != m+1 || !us[m].Poll {
		t.Errorf("AAPL's chart didn't return to the hub's polls: %+v", us[m:])
	}
}

// A stream that the page took over because the app couldn't reach Binance returns to the hub when the hub
// streams it again: the page asks the hub every 45 s, keeps its own socket meanwhile, and leaves the
// hub alone again when the hub still polls.
func TestATakenOverStreamReturnsToTheHub(t *testing.T) {
	srv := newLiveServer()
	srv.unreachable = []string{"binance"}
	w := &waits{}
	conn := newTalkConn()
	c := &Client{Fetch: srv, ClientID: "page1", After: w.After}
	c.Dial = func(context.Context, string) (live.Conn, error) { return conn, nil }
	c.LiveOpened()
	var a taken
	f := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	defer f.Stop()
	waitUntil(t, "the stream to leave the subscriptions", func() bool { return len(c.LiveSubscriptions()) == 0 })
	waitUntil(t, "the page's socket", func() bool {
		us := a.all()
		return us[len(us)-1].State == live.Streaming
	})
	asks := func() int {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		n := 0
		for _, p := range srv.posts[1:] {
			if len(p) == 1 {
				n++
			}
		}
		return n
	}
	// The first look: the hub still polls. The page stays on its socket and takes the stream out again.
	w.fire(t, liveProbe)
	waitUntil(t, "the hub to be asked", func() bool { return asks() == 1 })
	n := len(a.all())
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "polling", ""))
	waitUntil(t, "the stream to leave the subscriptions again", func() bool { return len(c.LiveSubscriptions()) == 0 })
	if conn.isClosed() || len(a.all()) != n {
		t.Fatalf("a hub that still polls took the chart off the page's socket: %+v", a.all()[n:])
	}
	// The second: the hub connects, then streams.
	srv.set(func() { srv.unreachable = nil })
	w.fire(t, liveProbe)
	waitUntil(t, "the hub to be asked again", func() bool { return asks() == 2 })
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "connecting", ""))
	if conn.isClosed() || len(a.all()) != n {
		t.Fatal("a hub that is connecting took the chart off the page's socket")
	}
	c.LiveEvent(liveEventOf("BINANCE:BTCUSDT", "Binance", "1h", "streaming", ""))
	waitUntil(t, "the page's socket to close", conn.isClosed)
	if us := a.all()[n:]; len(us) != 1 || us[0].State != live.Streaming {
		t.Errorf("on its return the chart got %+v", us)
	}
	if got := c.LiveSubscriptions(); !reflect.DeepEqual(got, []string{btc}) {
		t.Errorf("the subscriptions are %v", got)
	}
}

// The server answers 409: it doesn't know the page's stream, and the page hasn't heard that it broke (a
// proxy may hold it open). The 15 s count from that answer too, and the page then feeds its charts itself.
func TestA409StartsTheWaitForTheStream(t *testing.T) {
	srv := newLiveServer()
	srv.status = 409
	d := &pageDial{}
	w := &waits{}
	c := &Client{Fetch: srv, ClientID: "page1", Dial: d.dial, After: w.After}
	c.LiveOpened()
	var a taken
	f := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	defer f.Stop()
	srv.last(t)
	w.fire(t, liveDown)
	waitUntil(t, "the page's own socket", func() bool { return len(d.dialled()) == 1 })
}

// quotesTaken collects what a LiveQuotes feed hands over.
type quotesTaken struct {
	mu   sync.Mutex
	last map[string]shell.Quote
}

func (q *quotesTaken) out(m map[string]shell.Quote) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.last == nil {
		q.last = map[string]shell.Quote{}
	}
	for k, v := range m {
		q.last[k] = v
	}
}

func (q *quotesTaken) of(sym string) shell.Quote {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.last[sym]
}

// quotesServer is a server for quotes: /api/live/subscribe keeps what the page asked for, with status, and
// /api/quotes answers each symbol with a price of 7.
type quotesServer struct {
	mu     sync.Mutex
	subs   [][]string // each subscribe's subs, as "symbol kind provider priority"
	status int
	polled atomic.Int32
}

func (s *quotesServer) Do(_ context.Context, r Request) (int, []byte, error) {
	switch {
	case strings.HasPrefix(r.Path, "/api/quotes"):
		s.polled.Add(1)
		out := map[string]map[string]any{}
		for _, sym := range strings.Split(strings.SplitN(r.Path, "symbols=", 2)[1], "%2C") {
			out[strings.ReplaceAll(sym, "%3A", ":")] = map[string]any{"price": 7, "changePct": 0.5}
		}
		b, _ := json.Marshal(out)
		return 200, b, nil
	case r.Path == "/api/live/subscribe":
		var body struct {
			Subs []struct{ Symbol, Provider, TF, Kind, Priority string }
		}
		json.Unmarshal(r.Body, &body)
		var subs []string
		for _, b := range body.Subs {
			subs = append(subs, strings.Join([]string{b.Symbol, b.Kind, b.Provider, b.Priority}, " "))
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.subs = append(s.subs, subs)
		if s.status != 0 {
			return s.status, []byte(`{"error":"refused"}`), nil
		}
		return 200, []byte(`{"unreachable":[]}`), nil
	}
	return 404, []byte(`{"error":"no such route in this test"}`), nil
}

func (s *quotesServer) last() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.subs) == 0 {
		return nil
	}
	return s.subs[len(s.subs)-1]
}

// A page's quotes are "quote" subscriptions at the watchlist's priority, sent with the charts' streams; an
// event of one is handed to the feeds of its symbol. Without its event stream for 15 s, or with a server that
// has no hub, the page asks /api/quotes itself every 5 s, and stops when the stream is back.
func TestThePagesQuotes(t *testing.T) {
	srv := &quotesServer{}
	w := &waits{}
	c := &Client{Fetch: srv, ClientID: "page1", After: w.After}
	if (&Client{Fetch: srv}).LiveQuotes([]string{"US:AAPL"}, func(map[string]shell.Quote) {}) != nil {
		t.Error("a page without an event stream has live quotes: it polls")
	}
	c.LiveOpened()
	var q quotesTaken
	feed := c.LiveQuotes([]string{"US:AAPL", "BINANCE:BTCUSDT"}, q.out)
	chart := c.Live("BINANCE:BTCUSDT", "Binance", "1h", func(live.Update) {})
	defer chart.Stop()
	want := []string{"BINANCE:BTCUSDT  Binance ", // a chart's stream: kind left out, which is bars
		"BINANCE:BTCUSDT quote Binance watchlist", "US:AAPL quote  watchlist"}
	waitUntil(t, "the quotes' subscriptions", func() bool { return slices.Equal(srv.last(), want) })
	c.LiveEvent([]byte(`{"symbol":"US:AAPL","kind":"quote","state":"polling","quote":{"price":201.5,"changePct":1.2},"fresh":{"delayMin":15}}`))
	if got := q.of("US:AAPL"); got.Price != 201.5 || got.ChangePct != 1.2 || got.Fresh.DelayMin != 15 {
		t.Errorf("AAPL's quote is %+v", got)
	}
	// A change that isn't known comes as null, and is no number.
	c.LiveEvent([]byte(`{"symbol":"BINANCE:BTCUSDT","kind":"quote","state":"streaming","quote":{"price":45870.41,"changePct":null}}`))
	if got := q.of("BINANCE:BTCUSDT"); got.Price != 45870.41 || !math.IsNaN(got.ChangePct) {
		t.Errorf("BTCUSDT's quote without a change is %+v", got)
	}
	// The close the change is from comes with it.
	c.LiveEvent([]byte(`{"symbol":"BINANCE:BTCUSDT","kind":"quote","state":"streaming","quote":{"price":45870.41,"changePct":-1.2,"prevClose":46442.97}}`))
	if got := q.of("BINANCE:BTCUSDT"); got.PrevClose != 46442.97 {
		t.Errorf("BTCUSDT's quote with its close is %+v", got)
	}
	// A pre-market quote has the trade outside the session apart from the regular close.
	c.LiveEvent([]byte(`{"symbol":"US:AAPL","kind":"quote","state":"polling","quote":{"price":337.76,"changePct":2.75,"prevClose":328.73,"extPrice":337.67,"extChangePct":-0.03,"session":"pre"}}`))
	if got := q.of("US:AAPL"); got.Price != 337.76 || got.ExtPrice != 337.67 || got.ExtChangePct != -0.03 || got.Session != "pre" {
		t.Errorf("AAPL's pre-market quote is %+v", got)
	}
	// The stream breaks for 15 s: the page polls its quotes.
	c.LiveClosed()
	w.fire(t, liveDown)
	waitUntil(t, "a poll of the quotes", func() bool { return q.of("BINANCE:BTCUSDT").Price == 7 })
	w.fire(t, quotePollEvery)
	waitUntil(t, "a second poll", func() bool { return srv.polled.Load() == 2 })
	// Back: the polls end at their next turn, and the subscriptions go out again.
	c.LiveOpened()
	w.fire(t, quotePollEvery)
	time.Sleep(20 * time.Millisecond)
	if n := srv.polled.Load(); n != 2 {
		t.Errorf("%d polls with the stream back", n)
	}
	feed.Stop()
	waitUntil(t, "the quotes leave the subscriptions", func() bool { return slices.Equal(srv.last(), want[:1]) })
	// A server without a hub: the quotes are polled at once.
	srv.mu.Lock()
	srv.status = 404
	srv.mu.Unlock()
	var q2 quotesTaken
	feed2 := c.LiveQuotes([]string{"US:NVDA"}, q2.out)
	defer feed2.Stop()
	waitUntil(t, "NVDA polled", func() bool { return q2.of("US:NVDA").Price == 7 })
}
