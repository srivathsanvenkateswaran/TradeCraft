package webclient

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
)

// liveServer is the server's /api/live/subscribe as a Fetcher: it keeps what the page sent, and answers
// what the test tells it to.
type liveServer struct {
	mu          sync.Mutex
	posts       [][]string // each request's subs, as "symbol tf provider"
	unreachable []string
	status      int // of the next answers; 0 is 200
	fail        bool
	came        chan struct{}
}

func newLiveServer() *liveServer { return &liveServer{came: make(chan struct{}, 100)} }

func (s *liveServer) Do(_ context.Context, r Request) (int, []byte, error) {
	if r.Path != "/api/live/subscribe" || r.Method != "POST" {
		return 404, []byte(`{"error":"no such route in this test"}`), nil
	}
	var body struct {
		Client string `json:"client"`
		Subs   []struct{ Symbol, Provider, TF string }
	}
	if err := json.Unmarshal(r.Body, &body); err != nil || body.Client != "page1" {
		return 400, []byte(`{"error":"bad body"}`), nil
	}
	subs := []string{}
	for _, b := range body.Subs {
		subs = append(subs, b.Symbol+" "+b.TF+" "+b.Provider)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() { s.came <- struct{}{} }()
	s.posts = append(s.posts, subs)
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
	fb := c.Live("BINANCE:BTCUSDT", "Binance", "1h", b.out)
	srv.quiet(t, "came for a second chart on the same stream")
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
