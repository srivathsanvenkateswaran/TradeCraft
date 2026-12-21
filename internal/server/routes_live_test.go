package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/hub"
	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/series"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// liveServer is a server whose hub talks to a fake Binance and a fake source of bars.
func liveServer(t *testing.T) (*httptest.Server, *server.Server, *hubtest.Binance, *hubtest.Candles) {
	t.Helper()
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	f, c := hubtest.NewBinance(), hubtest.NewCandles()
	dial := func(ctx context.Context, url string, h http.Header) (hub.Conn, error) {
		conn, err := f.Dial(ctx, url, h)
		if err != nil {
			return nil, err
		}
		return conn, nil
	}
	s := newServer(t, server.Config{CustomDir: t.TempDir(), Live: &hub.Options{Dial: dial, Candles: c.Load}})
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		s.Hub().Close()
		srv.CloseClientConnections()
		srv.Close()
		select {
		case <-s.Hub().Done():
		case <-time.After(5 * time.Second):
			t.Errorf("%d goroutines of the hub are left", s.Hub().Tasks())
		}
		if err := s.State().Close(); err != nil {
			t.Error(err)
		}
	})
	return srv, s, f, c
}

// page is one page's event stream, opened with its client id.
type page struct {
	id     string
	events <-chan event
	close  func()
}

func openPage(t *testing.T, srv *httptest.Server, id string) *page {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	path := "/api/events"
	if id != "" {
		path += "?client=" + id
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+path, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	out, done := make(chan event, 10000), make(chan struct{})
	go func() {
		defer close(done)
		defer close(out)
		defer res.Body.Close()
		for r := bufio.NewReader(res.Body); ; {
			e, err := readEvent(r)
			if err != nil {
				return
			}
			out <- e
		}
	}()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)
	return &page{id, out, stop}
}

type liveEvent struct {
	Symbol   string           `json:"symbol"`
	Provider string           `json:"provider"`
	TF       string           `json:"tf"`
	Kind     string           `json:"kind"`
	State    string           `json:"state"`
	Bars     []series.Candle  `json:"bars"`
	Poll     bool             `json:"poll"`
	Source   string           `json:"source"`
	Fresh    series.Freshness `json:"fresh"`
	Gap      bool             `json:"gap"`
	Quote    *struct {
		Price     float64 `json:"price"`
		ChangePct float64 `json:"changePct"`
	} `json:"quote"`
}

// live waits for the page's next "live" event that ok takes.
func (p *page) live(t *testing.T, what string, ok func(liveEvent) bool) liveEvent {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case e, open := <-p.events:
			if !open {
				t.Fatalf("the stream ended while waiting for %s", what)
			}
			if e.Type != "live" {
				continue
			}
			var l liveEvent
			if err := json.Unmarshal([]byte(e.Data), &l); err != nil {
				t.Fatalf("a live event is %s: %v", e.Data, err)
			}
			if ok(l) {
				return l
			}
		case <-deadline:
			t.Fatalf("no live event with %s came", what)
		}
	}
}

// each waits until the page has had a "live" event for every one of want, in whatever order they come:
// two subscriptions' events have no order between them.
func (p *page) each(t *testing.T, want map[string]func(liveEvent) bool) {
	t.Helper()
	left := make(map[string]func(liveEvent) bool, len(want))
	for what, ok := range want {
		left[what] = ok
	}
	deadline := time.After(10 * time.Second)
	for len(left) > 0 {
		select {
		case e, open := <-p.events:
			if !open {
				t.Fatalf("the stream ended while waiting for %v", waited(left))
			}
			if e.Type != "live" {
				continue
			}
			var l liveEvent
			if err := json.Unmarshal([]byte(e.Data), &l); err != nil {
				t.Fatalf("a live event is %s: %v", e.Data, err)
			}
			for what, ok := range left {
				if ok(l) {
					delete(left, what)
				}
			}
		case <-deadline:
			t.Fatalf("no live event with %v came", waited(left))
		}
	}
}

func waited(left map[string]func(liveEvent) bool) []string {
	var out []string
	for what := range left {
		out = append(out, what)
	}
	slices.Sort(out)
	return out
}

func subsJSON(client string, subs ...string) string {
	return fmt.Sprintf(`{"client":%q,"subs":[%s]}`, client, strings.Join(subs, ","))
}

func binanceSub(symbol string) string {
	return fmt.Sprintf(`{"symbol":"BINANCE:%s","provider":"Binance","tf":"1m"}`, symbol)
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("waited 10 s for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestTheStreamHasNoBuffering(t *testing.T) {
	srv, _, _, _ := liveServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if got := res.Header.Get("X-Accel-Buffering"); got != "no" {
		t.Errorf("X-Accel-Buffering is %q, want no", got)
	}
}

// Three pages with sixteen charts each on the same sixteen symbols: sixteen streams on one connection to
// Binance, and each page gets every symbol's bars.
func TestThreePagesShareOneStream(t *testing.T) {
	srv, s, f, c := liveServer(t)
	var subs []string
	for i := range 16 {
		sym := fmt.Sprintf("S%02dUSDT", i)
		c.Set("BINANCE:"+sym, hubtest.Bar(0, 1))
		subs = append(subs, binanceSub(sym))
	}
	pages := []*page{openPage(t, srv, "p1"), openPage(t, srv, "p2"), openPage(t, srv, "p3")}
	for _, p := range pages {
		var reply struct {
			Unreachable []string `json:"unreachable"`
		}
		if err := json.Unmarshal(ask(t, srv, "POST", "/api/live/subscribe", subsJSON(p.id, subs...), 200), &reply); err != nil || len(reply.Unreachable) != 0 {
			t.Fatalf("the answer: %+v, %v", reply, err)
		}
	}
	waitUntil(t, "the streams", func() bool {
		conns := f.Open()
		return len(conns) == 1 && len(conns[0].Streams()) == 16
	})
	if st := s.Hub().Stats(); st.Streams != 16 || st.Subscribers != 48 {
		t.Errorf("the hub counts %+v", st)
	}
	for _, p := range pages {
		p.live(t, "streaming", func(l liveEvent) bool { return l.Symbol == "BINANCE:S15USDT" && l.State == "streaming" })
	}
	waitUntil(t, "a bar to go out", func() bool { return f.Push("s07usdt@kline_1m", 60, 777, 1) == 1 })
	for _, p := range pages {
		l := p.live(t, "the bar", func(l liveEvent) bool { return l.Symbol == "BINANCE:S07USDT" && !l.Poll && len(l.Bars) == 1 })
		if l.Bars[0].Close != 777 || l.Provider != "Binance" || l.TF != "1m" || l.Kind != "bars" || l.State != "streaming" || l.Fresh.Source != "Binance" {
			t.Errorf("page %s got %+v", p.id, l)
		}
	}
	if len(f.All()) != 1 {
		t.Errorf("%d connections were opened", len(f.All()))
	}
	f.CheckLimits(t)
	// The health answer counts them.
	var h struct {
		Live hub.Stats `json:"live"`
	}
	if err := json.Unmarshal(ask(t, srv, "GET", "/api/health", "", 200), &h); err != nil || h.Live.Sockets["binance"].Connections != 1 || h.Live.Sockets["binance"].Streams != 16 {
		t.Errorf("/api/health says %+v, %v", h.Live, err)
	}
}

// A page sets its subscriptions as a whole: what it leaves out ends, and with the last page of a symbol
// its upstream stream. When the page's event stream ends, so do its subscriptions.
func TestAClientsSubscriptionsEndWithItsStream(t *testing.T) {
	srv, s, f, c := liveServer(t)
	c.Set("BINANCE:AUSDT", hubtest.Bar(0, 1))
	c.Set("BINANCE:BUSDT", hubtest.Bar(0, 1))
	p1, p2 := openPage(t, srv, "p1"), openPage(t, srv, "p2")
	ask(t, srv, "POST", "/api/live/subscribe", subsJSON("p1", binanceSub("AUSDT"), binanceSub("BUSDT")), 200)
	ask(t, srv, "POST", "/api/live/subscribe", subsJSON("p2", binanceSub("AUSDT")), 200)
	waitUntil(t, "two streams", func() bool { return len(f.Open()) == 1 && len(f.Open()[0].Streams()) == 2 })
	// The same list again changes nothing, and the client's id may come in the header instead.
	ask(t, srv, "POST", "/api/live/subscribe", `{"subs":[`+binanceSub("AUSDT")+`]}`, 200, "x-tc-client", "p1")
	waitUntil(t, "B to be unsubscribed", func() bool { return len(f.Open()) == 1 && len(f.Open()[0].Streams()) == 1 })
	if st := s.Hub().Stats(); st.Subscribers != 2 || st.Streams != 1 {
		t.Errorf("the hub counts %+v", st)
	}
	p2.close()
	waitUntil(t, "p2's subscription to end", func() bool { return s.Hub().Stats().Subscribers == 1 })
	if n := len(f.Open()); n != 1 {
		t.Errorf("%d connections with one page left on the symbol", n)
	}
	p1.close()
	waitUntil(t, "the connection to close", func() bool { return len(f.Open()) == 0 && s.Hub().Stats().Subscribers == 0 })
	waitUntil(t, "the hub's goroutines to end", func() bool { return s.Hub().Tasks() == 0 })
	// A page whose stream broke opens a new one with the same id and subscribes again.
	p1 = openPage(t, srv, "p1")
	ask(t, srv, "POST", "/api/live/subscribe", subsJSON("p1", binanceSub("AUSDT")), 200)
	p1.live(t, "streaming", func(l liveEvent) bool { return l.State == "streaming" })
	// A second stream with the id ends the first, and its subscriptions.
	again := openPage(t, srv, "p1")
	waitUntil(t, "the first stream's subscriptions to end", func() bool { return s.Hub().Stats().Subscribers == 0 })
	select {
	case _, open := <-p1.events:
		for open {
			_, open = <-p1.events
		}
	case <-time.After(5 * time.Second):
		t.Error("the first stream with the id is still open")
	}
	ask(t, srv, "POST", "/api/live/subscribe", subsJSON("p1", binanceSub("AUSDT")), 200)
	again.live(t, "streaming", func(l liveEvent) bool { return l.State == "streaming" })
}

// A stream opened without a client's id, as today's browser version opens it, gets the state's events and
// no market data; and nobody can subscribe for a client that has no stream.
func TestAStreamWithoutAClientGetsNoMarketData(t *testing.T) {
	srv, s, f, c := liveServer(t)
	c.Set("BINANCE:AUSDT", hubtest.Bar(0, 1))
	old := openPage(t, srv, "")
	mine := openPage(t, srv, "p1")
	if b := ask(t, srv, "POST", "/api/live/subscribe", subsJSON("nobody", binanceSub("AUSDT")), 409); !strings.Contains(string(b), "/api/events?client=nobody") {
		t.Errorf("subscribing without a stream says %s", b)
	}
	for _, bad := range []string{
		`{"client":"p 1","subs":[]}`,
		subsJSON("p1", `{"symbol":"","provider":"Binance","tf":"1m"}`),
		subsJSON("p1", `{"symbol":"BINANCE:AUSDT","provider":"Binance","tf":"soon"}`),
		subsJSON("p1", `{"symbol":"BINANCE:AUSDT","provider":"Binance","tf":"1m","kind":"depth"}`),
		subsJSON("p1", `{"symbol":"BINANCE:AUSDT","provider":"Binance","tf":"1m","priority":"first"}`),
	} {
		ask(t, srv, "POST", "/api/live/subscribe", bad, 400)
	}
	if st := s.Hub().Stats(); st.Subscribers != 0 {
		t.Fatalf("a refused request subscribed: %+v", st)
	}
	ask(t, srv, "POST", "/api/live/subscribe", subsJSON("p1", binanceSub("AUSDT"), `{"symbol":"US:AAPL","provider":"Yahoo","tf":"1D","priority":"watchlist"}`), 200)
	// The row is polling as soon as it is subscribed, and Binance's stream opens on goroutines of the hub's:
	// either may be told first.
	mine.each(t, map[string]func(liveEvent) bool{
		"the watchlist row's state": func(l liveEvent) bool { return l.Symbol == "US:AAPL" && l.State == "polling" },
		"streaming":                 func(l liveEvent) bool { return l.Symbol == "BINANCE:AUSDT" && l.State == "streaming" },
	})
	waitUntil(t, "a bar to go out", func() bool { return f.Push("ausdt@kline_1m", 60, 5, 1) == 1 })
	mine.live(t, "the bar", func(l liveEvent) bool { return len(l.Bars) == 1 && !l.Poll })
	ask(t, srv, "PATCH", "/api/state", `{"theme":"light"}`, 200)
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-old.events:
			if e.Type == "live" {
				t.Fatalf("a stream without a client's id got market data: %s", e.Data)
			}
			if e.Type == "state" {
				return
			}
		case <-deadline:
			t.Fatal("the stream without a client's id got no state event")
		}
	}
}

// When the hub can't reach Binance, the answer to a subscription says so, and the page's updates say
// Polling: the page then dials Binance itself.
func TestSubscribeAnswersUnreachable(t *testing.T) {
	srv, s, f, c := liveServer(t)
	f.Do(func() { f.Down["*"] = true })
	c.Set("BINANCE:AUSDT", hubtest.Bar(0, 1))
	p := openPage(t, srv, "p1")
	ask(t, srv, "POST", "/api/live/subscribe", subsJSON("p1", binanceSub("AUSDT")), 200)
	p.live(t, "polling", func(l liveEvent) bool { return l.State == "polling" })
	if s.Hub().Reachable("binance") {
		t.Fatal("the hub says it can reach Binance")
	}
	var reply struct {
		Unreachable []string `json:"unreachable"`
	}
	b := ask(t, srv, "POST", "/api/live/subscribe", subsJSON("p1", binanceSub("AUSDT")), 200)
	if err := json.Unmarshal(b, &reply); err != nil || len(reply.Unreachable) != 1 || reply.Unreachable[0] != "binance" {
		t.Errorf("the answer is %s", b)
	}
}

// A page's watchlist rows subscribe their quotes: a BINANCE symbol's comes on Binance's ticker stream, the
// others in the hub's one batch, as "live" events with a quote (stage 4, PR 13).
func TestAPagesQuotesComeOnTheStream(t *testing.T) {
	srv, _, f, c := liveServer(t)
	// Yesterday's daily close, which the day's change is from: not the ticker's rolling 24 hours.
	day := time.Now().Unix() / 86400 * 86400
	c.Mu.Lock()
	c.Bars["BINANCE:BTCUSDT"] = []series.Candle{{Time: day - 86400, Close: 98461}, {Time: day, Close: 97250.5}}
	c.Mu.Unlock()
	p := openPage(t, srv, "p1")
	ask(t, srv, "POST", "/api/live/subscribe", subsJSON("p1",
		`{"symbol":"BINANCE:BTCUSDT","provider":"Binance","kind":"quote","priority":"watchlist"}`), 200)
	p.live(t, "streaming", func(l liveEvent) bool { return l.Kind == "quote" && l.State == "streaming" })
	waitUntil(t, "the ticker to go out", func() bool {
		return f.PushData("btcusdt@ticker", `{"e":"24hrTicker","c":"97250.5","P":"-1.23"}`) == 1
	})
	l := p.live(t, "the quote", func(l liveEvent) bool { return l.Quote != nil })
	if want := (97250.5 - 98461) / 98461 * 100; l.Symbol != "BINANCE:BTCUSDT" || l.Quote.Price != 97250.5 || l.Quote.ChangePct != want {
		t.Errorf("the event is %+v with %+v", l, *l.Quote)
	}
}
