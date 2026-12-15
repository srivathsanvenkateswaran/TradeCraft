package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/hub"
	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/instance"
	"tradecraft/internal/providers"
	"tradecraft/internal/store"
)

// hubServer is a server that browsers on other machines can pair with, whose hub talks to a fake Binance.
func hubServer(t *testing.T) (*Server, *hubtest.Binance, *hubtest.Candles) {
	t.Helper()
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	f, c := hubtest.NewBinance(), hubtest.NewCandles()
	dial := func(ctx context.Context, url string, h http.Header) (hub.Conn, error) {
		conn, err := f.Dial(ctx, url, h)
		if err != nil {
			return nil, err
		}
		return conn, nil
	}
	s := New(Config{Host: "0.0.0.0", Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}, CustomDir: t.TempDir(),
		HostNames: []string{"pi.local"}, ShowCode: func(string, time.Time) {}, Live: &hub.Options{Dial: dial, Candles: c.Load}})
	alerts.Default().Stop()
	t.Cleanup(func() {
		s.Hub().Close()
		s.events.Close()
		select {
		case <-s.Hub().Done():
		case <-time.After(5 * time.Second):
			t.Errorf("%d goroutines of the hub are left", s.Hub().Tasks())
		}
		if s.State() != nil {
			s.State().Close()
		}
	})
	return s, f, c
}

// stream opens c's event stream for client id and returns what it writes and how to end it. code is the
// answer's status: 200 once the stream is open.
func (c *caller) stream(t *testing.T, s *Server, id string) (w *gateWriter, code int, end func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest("GET", "http://"+c.host+"/api/events?client="+id, nil).WithContext(ctx)
	r.RemoteAddr, r.Host = c.addr, c.host
	for _, k := range c.cookies {
		r.AddCookie(k)
	}
	rec := &statusWriter{gateWriter: &gateWriter{header: http.Header{}}, wrote: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.ServeHTTP(rec, r)
		rec.WriteHeader(200) // an answer without a status line
	}()
	end = func() { cancel(); <-done }
	t.Cleanup(end)
	select {
	case <-rec.wrote:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream didn't answer")
	}
	return rec.gateWriter, rec.code, end
}

type statusWriter struct {
	*gateWriter
	code  int
	wrote chan struct{}
}

func (w *statusWriter) WriteHeader(code int) {
	select {
	case <-w.wrote:
	default:
		w.code = code
		close(w.wrote)
	}
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.WriteHeader(200)
	return w.gateWriter.Write(b)
}

func subBody(client string, symbols ...string) string {
	var subs []string
	for _, sym := range symbols {
		subs = append(subs, fmt.Sprintf(`{"symbol":"BINANCE:%s","provider":"Binance","tf":"1m"}`, sym))
	}
	return fmt.Sprintf(`{"client":%q,"subs":[%s]}`, client, strings.Join(subs, ","))
}

// A client id belongs to the browser that opened its event stream. Another paired browser, or the host,
// can't open a stream with it, which would end the first, and can't set its subscriptions. The browser
// itself can do both, as a page that reloads does.
func TestAClientIdBelongsToItsBrowser(t *testing.T) {
	s, _, _ := hubServer(t)
	l, p, h := laptop, phone, host
	l.pair(s, code(t, s), "/")
	p.pair(s, code(t, s), "/")
	if len(l.cookies) == 0 || len(p.cookies) == 0 {
		t.Fatal("the browsers didn't pair")
	}
	lw, st, _ := l.stream(t, s, "abc")
	if st != 200 {
		t.Fatalf("the laptop's stream: %d", st)
	}
	gen := s.events.current("abc")
	post := func(c *caller, body string) int {
		return c.do(s, "POST", "/api/live/subscribe", body, "x-qt", "1", "Content-Type", "application/json", "Origin", "http://"+c.host).Code
	}
	if got := post(&l, subBody("abc", "AUSDT")); got != 200 {
		t.Fatalf("the laptop's own subscribe: %d", got)
	}
	for name, c := range map[string]*caller{"another paired browser": &p, "the host": &h} {
		if _, st, _ := c.stream(t, s, "abc"); st != 409 {
			t.Errorf("%s opened a stream with the laptop's id: %d", name, st)
		}
		if got := post(c, subBody("abc")); got != 409 {
			t.Errorf("%s set the laptop's subscriptions: %d", name, got)
		}
	}
	if s.events.current("abc") != gen || s.live.count() != 1 {
		t.Fatalf("the laptop's stream or its subscription is gone: gen %d, was %d, %d subscriptions", s.events.current("abc"), gen, s.live.count())
	}
	// A state change of the laptop's page says its id only on the laptop's stream.
	pw, st, _ := p.stream(t, s, "phone1")
	if st != 200 {
		t.Fatalf("the phone's own stream: %d", st)
	}
	l.do(s, "PATCH", "/api/state", `{"layout":"2"}`, "x-qt", "1", "x-tc-client", "abc", "Content-Type", "application/json", "Origin", "http://"+l.host)
	has := func(w *gateWriter, ev string) func() bool {
		return func() bool {
			for _, e := range w.got() {
				if e == ev {
					return true
				}
			}
			return false
		}
	}
	waitFor(t, "the laptop's own change with its id", has(lw, `state {"origin":"http:abc","keys":["layout"]}`))
	waitFor(t, "the change without the id on the phone", has(pw, `state {"origin":"http","keys":["layout"]}`))
	// The phone names the laptop's id on a change of its own: the laptop's page must not take it for its own.
	p.do(s, "PATCH", "/api/state", `{"layout":"4"}`, "x-qt", "1", "x-tc-client", "abc", "Content-Type", "application/json", "Origin", "http://"+p.host)
	waitFor(t, "the phone's change on the laptop", has(lw, `state {"origin":"http","keys":["layout"]}`))
	for _, e := range append(pw.got(), lw.got()[1:]...) {
		if strings.Contains(e, "abc") && e != `state {"origin":"http:abc","keys":["layout"]}` {
			t.Errorf("an event names the laptop's id: %s", e)
		}
	}
	// The laptop's page reloads: its new stream ends the old one, and takes subscriptions.
	if _, st, _ := l.stream(t, s, "abc"); st != 200 {
		t.Errorf("the laptop's second stream with its id: %d", st)
	}
	waitFor(t, "the first stream's subscriptions to end", func() bool { return s.live.count() == 0 })
	if got := post(&l, subBody("abc", "AUSDT", "BUSDT")); got != 200 || s.live.count() != 2 {
		t.Errorf("the laptop's subscribe on its new stream: %d, %d subscriptions", got, s.live.count())
	}
}

// A subscribe whose event stream ended while the request was under way stores nothing: the stream's end
// has been told already, and nothing would end the subscriptions after it.
func TestASubscribeForAStreamThatEndedStoresNothing(t *testing.T) {
	s, _, _ := hubServer(t)
	h := host
	_, _, end := h.stream(t, s, "p1")
	gen := s.events.current("p1")
	end()
	waitFor(t, "the stream to end", func() bool { return s.events.current("p1") == 0 })
	want := map[hub.Sub]liveWant{{Symbol: "BINANCE:AUSDT", TF: "1m", Provider: "Binance", Kind: "bars"}: {prio: providers.PriorityLive}}
	s.live.set(s, "p1", gen, want) // as liveSubscribe does when it read the stream before its end
	if n, st := s.live.count(), s.Hub().Stats(); n != 0 || st.Subscribers != 0 {
		t.Errorf("%d subscriptions of an ended stream are stored, the hub has %d subscribers", n, st.Subscribers)
	}
	// And of a stream that another has taken the id from.
	h.stream(t, s, "p1")
	s.live.set(s, "p1", gen, want)
	if n := s.live.count(); n != 0 {
		t.Errorf("%d subscriptions were stored for a stream that isn't the id's any more", n)
	}
	// Nor does a late request for the old stream end what the new one has subscribed.
	s.live.set(s, "p1", s.events.current("p1"), want)
	s.live.set(s, "p1", gen, map[hub.Sub]liveWant{})
	if n, st := s.live.count(), s.Hub().Stats(); n != 1 || st.Subscribers != 1 {
		t.Errorf("a request for the ended stream left %d of the new stream's subscriptions, and the hub %d subscribers", n, st.Subscribers)
	}
}

// A chart that joins a stream has missed nothing: the last bars are asked for again without Gap, so that
// a request that fails doesn't have every chart on the stream loaded again, which would be the next join.
func TestAJoinSaysNoGap(t *testing.T) {
	s, _, c := hubServer(t)
	c.Set("BINANCE:AUSDT", hubtest.Bar(0, 1))
	h := host
	w, _, _ := h.stream(t, s, "p1")
	post := func(join int) {
		t.Helper()
		body := fmt.Sprintf(`{"client":"p1","subs":[{"symbol":"BINANCE:AUSDT","provider":"Binance","tf":"1m","join":%d}]}`, join)
		if got := h.do(s, "POST", "/api/live/subscribe", body, "x-qt", "1", "Content-Type", "application/json"); got.Code != 200 {
			t.Fatalf("%d %s", got.Code, got.Body)
		}
	}
	count := func(what string) int {
		n := 0
		for _, e := range w.got() {
			if strings.HasPrefix(e, "live") && strings.Contains(e, what) {
				n++
			}
		}
		return n
	}
	post(1)
	waitFor(t, "the first bars", func() bool { return count(`"poll":true`) == 1 })
	post(2)
	waitFor(t, "the bars for the chart that joined", func() bool { return count(`"poll":true`) == 2 })
	if n := count(`"gap":true`); n != 0 {
		t.Errorf("%d events say gap for a join", n)
	}
}

// What waits of a live stream for a page that reads slowly goes when the page unsubscribes: it would
// arrive after the page has dropped the chart, and stay in memory until the stream ends if nothing reads.
func TestUnsubscribingDropsWhatWaited(t *testing.T) {
	s, f, c := hubServer(t)
	c.Set("BINANCE:AUSDT", hubtest.Bar(0, 1))
	h := host
	w, _, _ := h.stream(t, s, "p1")
	gen := s.events.current("p1")
	key := hub.Sub{Symbol: "BINANCE:AUSDT", TF: "1m", Provider: "Binance", Kind: "bars"}
	waiting := func() int {
		s.events.mu.Lock()
		defer s.events.mu.Unlock()
		st := s.events.byID["p1"]
		if len(st.order) != len(st.pending) {
			t.Errorf("%d keys are in line and %d have updates", len(st.order), len(st.pending))
		}
		return len(st.pending)
	}
	w.stop()
	s.events.Broadcast("state", "held") // the stream's goroutine now waits in a write
	waitFor(t, "the write", func() bool { return len(s.events.byID["p1"].queue) == 0 })
	s.live.set(s, "p1", gen, map[hub.Sub]liveWant{key: {prio: providers.PriorityLive}})
	waitFor(t, "updates to wait", func() bool { return waiting() == 1 })
	s.live.set(s, "p1", gen, map[hub.Sub]liveWant{})
	if n := waiting(); n != 0 {
		t.Errorf("%d live streams still have updates waiting after the page unsubscribed", n)
	}
	w.letGo()
	_ = f
}

// A key that is sent again with another priority takes it, and one sent with another join number gets the
// last bars again: a second chart on the page has joined the stream.
func TestASubscriptionSentAgainTakesPriorityAndJoin(t *testing.T) {
	s, _, c := hubServer(t)
	c.Set("BINANCE:AUSDT", hubtest.Bar(0, 1))
	h := host
	w, _, _ := h.stream(t, s, "p1")
	post := func(prio string, join int) {
		t.Helper()
		body := fmt.Sprintf(`{"client":"p1","subs":[{"symbol":"BINANCE:AUSDT","provider":"Binance","tf":"1m","priority":%q,"join":%d}]}`, prio, join)
		if got := h.do(s, "POST", "/api/live/subscribe", body, "x-qt", "1", "Content-Type", "application/json"); got.Code != 200 {
			t.Fatalf("%d %s", got.Code, got.Body)
		}
	}
	polls := func() int {
		n := 0
		for _, e := range w.got() {
			if strings.HasPrefix(e, "live") && strings.Contains(e, `"poll":true`) {
				n++
			}
		}
		return n
	}
	post("watchlist", 1)
	waitFor(t, "the first bars", func() bool { return polls() == 1 })
	prioOf := func() providers.Priority {
		s.live.mu.Lock()
		defer s.live.mu.Unlock()
		for _, sub := range s.live.clients["p1"].subs {
			return sub.prio
		}
		return -1
	}
	if got := prioOf(); got != providers.PriorityWatchlist {
		t.Fatalf("priority %d", got)
	}
	post("chart", 1)
	if got := prioOf(); got != providers.PriorityLive {
		t.Errorf("sent again as a chart's, the subscription has priority %d", got)
	}
	time.Sleep(50 * time.Millisecond)
	if n := polls(); n != 1 {
		t.Fatalf("the same join number brought the last bars %d times", n)
	}
	post("chart", 2)
	waitFor(t, "the last bars for the chart that joined", func() bool { return polls() == 2 })
	if n := s.Hub().Stats().Subscribers; n != 1 {
		t.Errorf("%d subscribers", n)
	}
}

// The end of a stream ends its own subscriptions and updates only. A page that loaded again has a new
// stream with the same id: the old one's end, told late, and an update that was under way for it leave the
// new one's alone.
func TestAnEndedStreamsLeftoversDontReachTheNext(t *testing.T) {
	s, _, _ := hubServer(t)
	h := host
	h.stream(t, s, "p1")
	old := s.events.current("p1")
	h.stream(t, s, "p1") // the page loaded again
	gen := s.events.current("p1")
	if gen == old || gen == 0 {
		t.Fatalf("the second stream is %d, the first was %d", gen, old)
	}
	key := hub.Sub{Symbol: "BINANCE:AUSDT", TF: "1m", Provider: "Binance", Kind: "bars"}
	s.live.set(s, "p1", gen, map[hub.Sub]liveWant{key: {prio: providers.PriorityLive}})
	s.live.gone("p1", old)
	if n := s.live.count(); n != 1 {
		t.Errorf("the first stream's end left %d of the second's subscriptions", n)
	}
	waitFor(t, "the second stream to have read its updates", func() bool {
		s.events.mu.Lock()
		defer s.events.mu.Unlock()
		return len(s.events.byID["p1"].pending) == 0
	})
	s.events.send("p1", old, "k", hub.Update{}, nil)
	s.events.mu.Lock()
	waiting := len(s.events.byID["p1"].pending)
	s.events.mu.Unlock()
	if waiting != 0 {
		t.Error("an update for the first stream waits on the second")
	}
	s.live.gone("p1", gen)
	if n := s.live.count(); n != 0 {
		t.Errorf("its own end left %d subscriptions", n)
	}
}

// One page has at most 1,024 live streams.
func TestAPageHasAtMost1024Streams(t *testing.T) {
	s, _, _ := hubServer(t)
	h := host
	h.stream(t, s, "p1")
	var syms []string
	for i := range maxLiveSubs + 1 {
		syms = append(syms, fmt.Sprintf("S%dUSDT", i))
	}
	post := func(body string) *httptest.ResponseRecorder {
		return h.do(s, "POST", "/api/live/subscribe", body, "x-qt", "1", "Content-Type", "application/json")
	}
	if w := post(subBody("p1", syms...)); w.Code != 400 || !strings.Contains(w.Body.String(), "1024") {
		t.Errorf("%d streams: %d %s", len(syms), w.Code, w.Body)
	}
	if n := s.live.count(); n != 0 {
		t.Errorf("%d subscriptions of a refused list", n)
	}
	if w := post(subBody("p1", syms[:maxLiveSubs]...)); w.Code != 200 || s.live.count() != maxLiveSubs {
		t.Errorf("%d streams: %d, %d subscriptions", maxLiveSubs, w.Code, s.live.count())
	}
}

// Stop ends the hub: its connection to Binance is closed and none of its goroutines is left for the next
// server on the folder.
func TestStopEndsTheHub(t *testing.T) {
	s, f, _ := hubServer(t)
	h := host
	h.stream(t, s, "p1")
	if w := h.do(s, "POST", "/api/live/subscribe", subBody("p1", "AUSDT"), "x-qt", "1", "Content-Type", "application/json"); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	waitFor(t, "the connection to Binance", func() bool { return len(f.Open()) == 1 })
	w, err := instance.Acquire(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Stop(&http.Server{Handler: s}, w); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Hub().Done():
	case <-time.After(2 * time.Second):
		t.Fatalf("after Stop %d goroutines of the hub run", s.Hub().Tasks())
	}
	if n := len(f.Open()); n != 0 {
		t.Errorf("%d connections to Binance are open after Stop", n)
	}
}
