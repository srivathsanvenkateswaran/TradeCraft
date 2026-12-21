//go:build !js

package webclient

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub"
	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// hubServer is TradeCraft's own server with a hub that talks to a fake Binance and a fake source of bars.
func hubServer(t *testing.T) (*httptest.Server, *server.Server, *hubtest.Binance, *hubtest.Candles) {
	t.Helper()
	return hubServerWith(t, nil)
}

// hubServerWith is hubServer whose hub answers the quotes it polls with quotes.
func hubServerWith(t *testing.T, quotes func(ctx context.Context, symbols []string) map[string]providers.Quote) (*httptest.Server, *server.Server, *hubtest.Binance, *hubtest.Candles) {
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
	s := server.New(server.Config{Web: fstest.MapFS{}, CustomDir: t.TempDir(), Live: &hub.Options{Dial: dial, Candles: c.Load, Quotes: quotes}})
	alerts.Default().Stop()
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
		s.State().Close()
	})
	return srv, s, f, c
}

// pageOn is a page's client with its event stream open, as cmd/tradecraft-web runs it: the stream's
// opening, its "live" events and its end go to the client in order. close breaks the stream.
func pageOn(t *testing.T, srv *httptest.Server, id string) (c *Client, closeStream func()) {
	t.Helper()
	c = &Client{Fetch: httpFetcher{srv.URL, id}, ClientID: id}
	return c, streamOf(t, srv, c)
}

func streamOf(t *testing.T, srv *httptest.Server, c *Client) (closeStream func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events?client="+c.ClientID, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer res.Body.Close()
		c.LiveOpened()
		defer c.LiveClosed()
		name := ""
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			line := sc.Text()
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				name = v
			} else if v, ok := strings.CutPrefix(line, "data: "); ok && name == "live" {
				c.LiveEvent([]byte(v))
			} else if line == "" {
				name = ""
			}
		}
	}()
	stop := func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

// Two pages and two charts each on one symbol, through the real server: one stream upstream, every chart
// gets its state and bars, and the stream goes with the last chart.
func TestPagesShareTheHubsStream(t *testing.T) {
	srv, s, f, cands := hubServer(t)
	cands.Set("BINANCE:BTCUSDT", hubtest.Bar(3600, 10))
	p1, _ := pageOn(t, srv, "page1")
	p2, close2 := pageOn(t, srv, "page2")
	var charts [4]taken
	feeds := []interface{ Stop() }{
		p1.Live("BINANCE:BTCUSDT", "Binance", "1h", charts[0].out),
		p1.Live("BINANCE:BTCUSDT", "Binance", "1h", charts[1].out),
		p2.Live("BINANCE:BTCUSDT", "Binance", "1h", charts[2].out),
		p2.Live("BINANCE:BTCUSDT", "Binance", "1h", charts[3].out),
	}
	waitUntil(t, "two subscribers at the hub", func() bool { return s.Hub().Stats().Subscribers == 2 })
	lastOf := func(k *taken) live.Update {
		us := k.all()
		for i := len(us) - 1; i >= 0; i-- {
			if len(us[i].Bars) > 0 {
				return us[i]
			}
		}
		return live.Update{}
	}
	waitUntil(t, "the stream's bar on every chart", func() bool {
		f.Push("btcusdt@kline_1h", 3600, 4242, time.Now().UnixMilli())
		for i := range charts {
			u := lastOf(&charts[i])
			if u.State != live.Streaming || len(u.Bars) == 0 || u.Bars[len(u.Bars)-1].Close != 4242 {
				return false
			}
		}
		return true
	})
	if st := s.Hub().Stats(); st.Streams != 1 || len(f.All()) != 1 || !slices.Equal(f.Open()[0].Streams(), []string{"btcusdt@kline_1h"}) {
		t.Errorf("the hub counts %+v on %d connections", st, len(f.All()))
	}
	// Each chart got the repair's last bars as a poll before the stream's bars.
	for i := range charts {
		us := charts[i].all()
		poll := slices.IndexFunc(us, func(u live.Update) bool { return u.Poll })
		bar := slices.IndexFunc(us, func(u live.Update) bool { return len(u.Bars) > 0 && !u.Poll })
		if i%2 == 0 && (poll < 0 || bar < poll) {
			t.Errorf("chart %d: the poll came at %d, the first stream bar at %d", i, poll, bar)
		}
	}
	// A page that goes without a word: its subscriptions end with its stream.
	close2()
	waitUntil(t, "page 2's subscription to end", func() bool { return s.Hub().Stats().Subscribers == 1 })
	feeds[0].Stop()
	if st := s.Hub().Stats(); st.Subscribers != 1 {
		t.Errorf("one of page 1's two charts left: %+v", st)
	}
	feeds[1].Stop()
	waitUntil(t, "the last subscription to end", func() bool { return s.Hub().Stats().Subscribers == 0 })
	f.CheckLimits(t)
}

// A page whose event stream broke subscribes again on the next one, and its chart gets the last bars again.
func TestAPageSubscribesAgainAfterItsStreamBroke(t *testing.T) {
	srv, s, f, cands := hubServer(t)
	cands.Set("BINANCE:BTCUSDT", hubtest.Bar(3600, 10))
	c, closeStream := pageOn(t, srv, "page1")
	var k taken
	feed := c.Live("BINANCE:BTCUSDT", "Binance", "1h", k.out)
	defer feed.Stop()
	polls := func() int {
		n := 0
		for _, u := range k.all() {
			if u.Poll {
				n++
			}
		}
		return n
	}
	waitUntil(t, "the first repair", func() bool { return polls() == 1 })
	closeStream()
	if us := k.all(); us[len(us)-1].State != live.Connecting {
		t.Errorf("with the stream broken the chart says %v", us[len(us)-1].State)
	}
	waitUntil(t, "the server to end the subscription", func() bool { return s.Hub().Stats().Subscribers == 0 })
	cands.Set("BINANCE:BTCUSDT", hubtest.Bar(3600, 10), hubtest.Bar(7200, 11))
	streamOf(t, srv, c)
	waitUntil(t, "the bars the page missed", func() bool {
		us := k.all()
		u := us[len(us)-1]
		return polls() == 2 && u.State == live.Streaming && u.Bars[len(u.Bars)-1].Time == 7200
	})
	if n := len(f.All()); n != 1 {
		t.Errorf("%d connections: the hub's was kept for the page that came back", n)
	}
}

// A second chart on a stream the page has, through the real server: a bar closed between the chart's load
// and its joining, and the next tick is the bar after it. The chart gets the last bars, with that close.
func TestASecondChartOnThePagesStreamGetsTheLastBars(t *testing.T) {
	srv, s, _, cands := hubServer(t)
	cands.Set("BINANCE:BTCUSDT", hubtest.Bar(3600, 10))
	c, _ := pageOn(t, srv, "page1")
	var a, b taken
	fa := c.Live("BINANCE:BTCUSDT", "Binance", "1h", a.out)
	defer fa.Stop()
	polls := func(k *taken) (n int, last live.Update) {
		for _, u := range k.all() {
			if u.Poll {
				n, last = n+1, u
			}
		}
		return
	}
	waitUntil(t, "the first chart's last bars", func() bool { n, _ := polls(&a); return n == 1 })
	cands.Set("BINANCE:BTCUSDT", hubtest.Bar(3600, 4242), hubtest.Bar(7200, 11)) // the bar closed at 4242
	fb := c.Live("BINANCE:BTCUSDT", "Binance", "1h", b.out)
	defer fb.Stop()
	waitUntil(t, "the second chart's last bars", func() bool { n, _ := polls(&b); return n == 1 })
	if _, u := polls(&b); len(u.Bars) != 2 || u.Bars[0].Close != 4242 || u.State != live.Streaming {
		t.Errorf("the second chart got %+v", u)
	}
	if st := s.Hub().Stats(); st.Subscribers != 1 || st.Streams != 1 {
		t.Errorf("the hub counts %+v for two charts of one page", st)
	}
}

// The /app page's watchlist takes its quotes from the event stream, through the real server's hub: a Binance
// symbol from Binance's ticker, the others from the hub's one request, and the page asks /api/quotes nothing.
func TestQuotesComeOnTheEventStream(t *testing.T) {
	var asked atomic.Int32
	srv, s, f, cs := hubServerWith(t, func(_ context.Context, syms []string) map[string]providers.Quote {
		asked.Add(1)
		out := map[string]providers.Quote{}
		for _, sym := range syms {
			if sym == "US:AAPL" {
				out[sym] = providers.Quote{Price: 201.5, ChangePct: 1.2}
			}
		}
		return out
	})
	// Yesterday's daily close, which BTCUSDT's change is from: not the ticker's rolling 24 hours.
	day := time.Now().Unix() / 86400 * 86400
	cs.Mu.Lock()
	cs.Bars["BINANCE:BTCUSDT"] = []series.Candle{{Time: day - 86400, Close: 98461}, {Time: day, Close: 97250.5}}
	cs.Mu.Unlock()
	var quotesAsked atomic.Int32
	c := &Client{ClientID: "page1"}
	inner := httpFetcher{srv.URL, "page1"}
	c.Fetch = fetchFunc(func(ctx context.Context, r Request) (int, []byte, error) {
		if strings.HasPrefix(r.Path, "/api/quotes") {
			quotesAsked.Add(1)
		}
		return inner.Do(ctx, r)
	})
	streamOf(t, srv, c)
	var q quotesTaken
	feed := c.LiveQuotes([]string{"US:AAPL", "BINANCE:BTCUSDT"}, q.out)
	if feed == nil {
		t.Fatal("a page with an event stream has no live quotes")
	}
	waitUntil(t, "AAPL's quote from the hub's request", func() bool { return q.of("US:AAPL").Price == 201.5 })
	waitUntil(t, "BTCUSDT's ticker", func() bool {
		f.PushData("btcusdt@ticker", `{"e":"24hrTicker","s":"BTCUSDT","c":"97250.5","P":"-1.23"}`)
		return q.of("BINANCE:BTCUSDT").Price == 97250.5
	})
	if got := q.of("BINANCE:BTCUSDT"); got.ChangePct != (97250.5-98461)/98461*100 {
		t.Errorf("BTCUSDT's quote is %+v", got)
	}
	// A second feed of the page on a symbol the first has: it gets the last quote at once, and one
	// subscription at the hub serves both.
	var q2 quotesTaken
	feed2 := c.LiveQuotes([]string{"US:AAPL"}, q2.out)
	waitUntil(t, "the second feed's quote", func() bool { return q2.of("US:AAPL").Price == 201.5 })
	if n := quotesAsked.Load(); n != 0 {
		t.Errorf("the page asked /api/quotes %d times", n)
	}
	feed.Stop()
	waitUntil(t, "BTCUSDT's subscription to end", func() bool { return s.Hub().Stats().Subscribers == 1 })
	feed2.Stop()
	waitUntil(t, "the last subscription to end", func() bool { return s.Hub().Stats().Subscribers == 0 })
	if asked.Load() == 0 {
		t.Error("the hub asked for no quotes")
	}
}
