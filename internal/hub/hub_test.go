package hub

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

func testHub(f *hubtest.Binance, c *hubtest.Candles) *Hub {
	return New(Options{Dial: dialOf(f), Candles: c.Load})
}

func btc(tf string) Sub { return Sub{Symbol: "BINANCE:BTCUSDT", TF: tf, Provider: "Binance"} }

// listenTo subscribes at the charts' priority and collects what comes.
func listenTo(h *Hub, s Sub) (*got, *Subscription) {
	g := &got{}
	return g, h.Subscribe(s, providers.PriorityChart, g.add)
}

// A stream's subscriber sees what a chart's own feed showed it: Connecting, then Streaming, then the last
// five bars once as a poll, and only then the stream's bars, also those that came while the five were asked
// for.
func TestAStreamOpensWithTheLastBars(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1), hubtest.Bar(60, 2), hubtest.Bar(120, 3), hubtest.Bar(180, 4), hubtest.Bar(240, 5), hubtest.Bar(300, 6))
		c.Block = make(chan struct{})
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		synctest.Wait()
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming"}) {
			t.Fatalf("states %v", got)
		}
		// The stream's bars while the last five are on their way: two prices of one bar, then the next bar.
		f.Push("btcusdt@kline_1m", 300, 6.5, 1)
		f.Push("btcusdt@kline_1m", 300, 7, 2)
		f.Push("btcusdt@kline_1m", 360, 8, 3)
		synctest.Wait()
		if n := len(g.all()); n != 2 {
			t.Fatalf("%d updates before the last bars came, want the two states", n)
		}
		close(c.Block)
		synctest.Wait()
		us := g.all()[2:]
		if len(us) != 3 {
			t.Fatalf("%d updates after the last bars came, want the poll and two bars: %+v", len(us), us)
		}
		if !us[0].Poll || len(us[0].Bars) != 5 || us[0].Bars[0].Time != 60 || us[0].State != live.Streaming {
			t.Errorf("the first is %+v, want the last five bars as a poll", us[0])
		}
		if us[1].Poll || us[1].Bars[0] != hubtest.Bar(300, 7) || us[2].Bars[0] != hubtest.Bar(360, 8) {
			t.Errorf("then %+v and %+v, want the newest price of each bar, oldest first", us[1], us[2])
		}
		for _, u := range g.all() {
			if u.Gap {
				t.Errorf("%+v says Gap, and nothing was missed", u)
			}
			if u.Sub != (Sub{Symbol: "BINANCE:BTCUSDT", TF: "1m", Provider: "Binance", Kind: "bars"}) {
				t.Errorf("an update names %+v", u.Sub)
			}
		}
		if c.Count() != 1 {
			t.Errorf("%d requests for the last bars, want 1", c.Count())
		}
		c.Mu.Lock()
		prio := c.Calls[0].Prio
		c.Mu.Unlock()
		if prio != int(providers.PriorityLive) {
			t.Errorf("they were asked for at priority %d, want the live polls' %d", prio, providers.PriorityLive)
		}
	})
}

// Three pages with sixteen charts each on the same sixteen symbols: sixteen upstream streams on one
// connection, the last bars asked for once per symbol, and every chart gets its symbol's bars.
func TestThreePagesShareOneStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		h := testHub(f, c)
		defer shut(t, h)
		var charts [3][16]*got
		for sym := range 16 {
			c.Set(fmt.Sprintf("BINANCE:S%02dUSDT", sym), hubtest.Bar(0, 1))
		}
		for page := range 3 {
			for sym := range 16 {
				charts[page][sym], _ = listenTo(h, Sub{Symbol: fmt.Sprintf("BINANCE:S%02dUSDT", sym), TF: "1m", Provider: "Binance"})
			}
		}
		time.Sleep(2 * time.Second)
		conns := f.Open()
		if len(conns) != 1 || len(conns[0].Streams()) != 16 {
			t.Fatalf("%d connections, the first with %d streams; want 1 with 16", len(conns), len(conns[0].Streams()))
		}
		if st := h.Stats(); st.Streams != 16 || st.Subscribers != 48 || st.Polled != 0 || st.Sockets["binance"].Connections != 1 {
			t.Errorf("the hub counts %+v", st)
		}
		// One per symbol, and one more for each page that joined a symbol whose stream had opened already:
		// an answer that was under way may be from before that page's chart was loaded.
		if n := c.Count(); n < 16 || n > 48 {
			t.Errorf("%d requests for the last bars of 16 symbols", n)
		}
		for sym := range 16 {
			f.Push(fmt.Sprintf("s%02dusdt@kline_1m", sym), 60, float64(100+sym), int64(sym+1))
		}
		synctest.Wait()
		for page := range 3 {
			for sym := range 16 {
				if got := charts[page][sym].closes(); !slices.Equal(got, []float64{float64(100 + sym)}) {
					t.Fatalf("page %d's chart %d got the closes %v", page, sym, got)
				}
			}
		}
		f.CheckLimits(t)
	})
}

func TestTheLastUnsubscribeDropsTheUpstream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1))
		c.Set("US:AAPL", hubtest.Bar(0, 1))
		h := testHub(f, c)
		defer shut(t, h)
		a, subA := listenTo(h, btc("1m"))
		_, subB := listenTo(h, btc("1m"))
		_, subP := listenTo(h, Sub{Symbol: "US:AAPL", TF: "1D", Provider: "Yahoo"})
		time.Sleep(15 * time.Second)
		subA.Cancel()
		subA.Cancel()
		time.Sleep(time.Second)
		if n := len(f.Open()); n != 1 {
			t.Fatalf("%d connections with one subscriber left, want 1", n)
		}
		before := len(a.all())
		f.Push("btcusdt@kline_1m", 60, 2, 1)
		synctest.Wait()
		if len(a.all()) != before {
			t.Error("a cancelled subscriber got a bar")
		}
		subB.Cancel()
		time.Sleep(idleFor)
		synctest.Wait()
		if n := len(f.Open()); n != 0 {
			t.Errorf("%d connections with no subscriber of a stream left", n)
		}
		polls := c.Count()
		subP.Cancel()
		time.Sleep(time.Minute)
		if c.Count() != polls {
			t.Error("a symbol without subscribers was polled")
		}
		if st := h.Stats(); st.Streams != 0 || st.Subscribers != 0 || st.Polled != 0 {
			t.Errorf("the hub still counts %+v", st)
		}
		if n := h.Tasks(); n != 0 {
			t.Errorf("%d goroutines of the hub are left after the last unsubscribe", n)
		}
	})
}

// A Yahoo symbol on three pages and in an alert: one poller, at the best priority of its subscribers,
// every 10 s; the same bars again aren't handed out twice.
func TestPolledSourcesArePolledOncePerSymbol(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("US:AAPL", hubtest.Bar(0, 1), hubtest.Bar(60, 2))
		h := testHub(f, c)
		defer shut(t, h)
		aapl := Sub{Symbol: "US:AAPL", TF: "1m", Provider: "Yahoo"}
		alert := &got{}
		h.Subscribe(aapl, providers.PriorityAlerts, alert.add)
		time.Sleep(25 * time.Second)
		c.Mu.Lock()
		if len(c.Calls) != 2 || c.Calls[0].Prio != int(providers.PriorityAlerts) {
			t.Errorf("an alert alone: %d polls in 25 s, the first at priority %d", len(c.Calls), c.Calls[0].Prio)
		}
		c.Mu.Unlock()
		var pages [3]*got
		for i := range pages {
			pages[i], _ = listenTo(h, aapl)
		}
		rows := &got{}
		h.Subscribe(aapl, providers.PriorityWatchlist, rows.add)
		time.Sleep(30 * time.Second)
		c.Mu.Lock()
		if n := len(c.Calls); n != 5 {
			t.Errorf("%d polls in 55 s for five subscribers, want one every 10 s", n)
		}
		if p := c.Calls[len(c.Calls)-1].Prio; p != int(providers.PriorityLive) {
			t.Errorf("with charts subscribed the poll asks at priority %d, want the live polls' %d", p, providers.PriorityLive)
		}
		c.Mu.Unlock()
		if st := h.Stats(); st.Polled != 1 || st.Subscribers != 5 || len(f.All()) != 0 {
			t.Errorf("the hub counts %+v and dialled %d times", st, len(f.All()))
		}
		for i, g := range append(pages[:], alert, rows) {
			us := g.all()
			if len(us) != 2 || us[0].State != live.Polling || len(us[0].Bars) != 0 || !us[1].Poll || len(us[1].Bars) != 2 {
				t.Errorf("subscriber %d got %+v, want Polling and then the bars once", i, us)
			}
		}
		c.Set("US:AAPL", hubtest.Bar(0, 1), hubtest.Bar(60, 3))
		time.Sleep(10 * time.Second)
		if us := pages[0].all(); len(us) != 3 || us[2].Bars[1].Close != 3 {
			t.Errorf("after the bars changed a page has %+v", us)
		}
	})
}

// A BINANCE symbol that Kraken served is polled, and its polls name the source that answered; the same
// symbol served by Binance is a stream. Neither subscriber gets the other's bars.
func TestAStandInsBarsArePolled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 50), hubtest.Bar(60, 51))
		c.Provider["BINANCE:BTCUSDT"] = "Kraken"
		c.Fresh["BINANCE:BTCUSDT"] = series.Freshness{Kind: series.StandIn, Source: "Kraken", Reason: "Kraken's XBTUSD stands in for BTCUSDT"}
		h := testHub(f, c)
		defer shut(t, h)
		kraken, _ := listenTo(h, Sub{Symbol: "BINANCE:BTCUSDT", TF: "1m", Provider: "Kraken"})
		binance, _ := listenTo(h, btc("1m"))
		time.Sleep(4 * time.Second)
		if st := h.Stats(); st.Streams != 2 || st.Polled != 1 || st.Sockets["binance"].Streams != 1 {
			t.Fatalf("the hub counts %+v, want a stream and a poller", st)
		}
		f.Push("btcusdt@kline_1m", 60, 99, 1)
		synctest.Wait()
		if got := kraken.states(); !slices.Equal(got, []string{"Polling"}) {
			t.Errorf("the stand-in's states: %v", got)
		}
		for _, u := range kraken.all() {
			if !u.Poll && len(u.Bars) > 0 {
				t.Errorf("the stand-in's subscriber got a bar of Binance's stream: %+v", u)
			}
			if len(u.Bars) > 0 && (u.Source != "Kraken" || u.Fresh.Kind != series.StandIn) {
				t.Errorf("a poll says source %q and freshness %+v", u.Source, u.Fresh)
			}
		}
		if got := binance.closes(); !slices.Equal(got, []float64{99}) {
			t.Errorf("Binance's subscriber got the stream's closes %v", got)
		}
		// The repair of Binance's stream was answered by Kraken: the update says so, for the chart to see.
		for _, u := range binance.all() {
			if u.Poll && u.Source != "Kraken" {
				t.Errorf("the stream's first bars say source %q", u.Source)
			}
		}
	})
}

func TestUpdatesCarryFreshness(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		delayed := series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Yahoo"}
		c.Set("US:AAPL", hubtest.Bar(0, 1))
		c.Fresh["US:AAPL"] = delayed
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1))
		c.Fresh["BINANCE:BTCUSDT"] = series.Freshness{Kind: series.Live, Source: "Binance"}
		h := testHub(f, c)
		defer shut(t, h)
		stock, _ := listenTo(h, Sub{Symbol: "US:AAPL", TF: "1D", Provider: "Yahoo"})
		crypto, _ := listenTo(h, btc("1m"))
		time.Sleep(11 * time.Second)
		f.Push("btcusdt@kline_1m", 60, 2, 1)
		synctest.Wait()
		if us := stock.all(); len(us) != 2 || us[1].Fresh != delayed {
			t.Errorf("a polled stock's updates: %+v, want its source's freshness on the bars", us)
		}
		us := crypto.all()
		last := us[len(us)-1]
		if last.Poll || last.Fresh != (series.Freshness{Kind: series.Live, Source: "Binance"}) {
			t.Errorf("a stream's bar says %+v, want Binance's declared freshness", last.Fresh)
		}
	})
}

// A stream that drops is told once: Connecting, Streaming again, and the last bars with Gap set.
func TestADroppedStreamSaysGapOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1), hubtest.Bar(60, 2))
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		f.Push("btcusdt@kline_1m", 60, 2.5, 1)
		synctest.Wait()
		f.Open()[0].Close()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1), hubtest.Bar(60, 3), hubtest.Bar(120, 4))
		time.Sleep(5 * time.Second)
		f.Push("btcusdt@kline_1m", 120, 4.5, 2)
		synctest.Wait()
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming", "Connecting", "Streaming"}) {
			t.Fatalf("states %v", got)
		}
		gaps := 0
		for _, u := range g.all() {
			if u.Gap {
				gaps++
				if !u.Poll || len(u.Bars) != 3 || u.Bars[1].Close != 3 {
					t.Errorf("Gap is on %+v, want on the last bars after the stream opened again", u)
				}
			}
		}
		if gaps != 1 {
			t.Errorf("%d updates say Gap, want 1", gaps)
		}
		if got := g.closes(); !slices.Equal(got, []float64{2.5, 4.5}) {
			t.Errorf("the stream's closes: %v", got)
		}
	})
}

// While no host opens, a stream's subscribers are polled as a chart's own feed polled, and go back to the
// stream when a host opens.
func TestAStreamIsPolledWhileNoHostOpens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		f.Down["*"] = true
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1), hubtest.Bar(60, 2))
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(4 * time.Second)
		if h.Reachable("binance") || !h.Reachable("binance-futures") || !h.Reachable("yahoo") {
			t.Errorf("reachable: binance %v, futures %v, yahoo %v", h.Reachable("binance"), h.Reachable("binance-futures"), h.Reachable("yahoo"))
		}
		us := g.all()
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Polling"}) || !us[len(us)-1].Poll {
			t.Fatalf("states %v, the last update %+v; want a poll 3 s after Polling", got, us[len(us)-1])
		}
		if st := h.Stats(); st.Polled != 1 {
			t.Errorf("the hub counts %+v", st)
		}
		f.Do(func() { delete(f.Down, "*") })
		time.Sleep(2 * time.Minute)
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Polling", "Streaming"}) {
			t.Fatalf("states %v once a host opens", got)
		}
		if st := h.Stats(); st.Polled != 0 || !h.Reachable("binance") {
			t.Errorf("with the stream open the hub counts %+v", st)
		}
		polls := c.Count()
		time.Sleep(time.Minute)
		if c.Count() != polls {
			t.Error("the symbol is still polled with its stream open")
		}
	})
}

// A subscriber that never returns holds up nobody: the others get their bars, the hub's memory for it
// stays bounded, and when it comes back it is told that it missed something and gets the last bars.
func TestASlowSubscriberHoldsNobodyUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1))
		h := testHub(f, c)
		defer shut(t, h)
		release := make(chan struct{})
		slow := &got{}
		stuck := h.Subscribe(btc("1m"), providers.PriorityChart, func(u Update) {
			<-release
			slow.add(u)
		})
		fast, _ := listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		for i := range 500 {
			f.Push("btcusdt@kline_1m", int64(60*(i+1)), float64(i), int64(i+1))
			synctest.Wait()
		}
		if got := fast.closes(); len(got) != 500 {
			t.Fatalf("the other subscriber got %d of 500 bars", len(got))
		}
		stuck.s.mu.Lock()
		waiting := len(stuck.s.queue)
		stuck.s.mu.Unlock()
		if waiting > mailbox {
			t.Errorf("%d updates wait for the subscriber that doesn't return, over %d", waiting, mailbox)
		}
		close(release)
		time.Sleep(time.Second)
		us := slow.all()
		gaps := 0
		for _, u := range us {
			if u.Gap {
				gaps++
				if !u.Poll {
					t.Errorf("Gap is on %+v, want on the last bars it gets again", u)
				}
			}
		}
		if gaps != 1 {
			t.Errorf("back again it got %d updates, %d of them with Gap set; want 1", len(us), gaps)
		}
		if last := us[len(us)-1]; len(last.Bars) != 1 || last.Bars[0].Close != 499 {
			t.Errorf("its last update is %+v, want the stream's newest bar", last)
		}
	})
}

// Close waits for nothing: not for a dial that hangs, a request that hangs, or a subscriber that doesn't
// return. Everything else of the hub has ended a moment later.
func TestCloseWaitsForNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		f.Hang = true
		c.Block = make(chan struct{})
		h := testHub(f, c)
		listenTo(h, btc("1m"))
		listenTo(h, Sub{Symbol: "US:AAPL", TF: "1D", Provider: "Yahoo"})
		time.Sleep(11 * time.Second) // the dial and a poll are under way
		start := time.Now()
		h.Close()
		if d := time.Since(start); d != 0 {
			t.Errorf("Close took %v", d)
		}
		synctest.Wait()
		select {
		case <-h.Done():
		default:
			t.Errorf("%d goroutines of the hub are left after Close", h.Tasks())
		}
		// Nothing starts on a closed hub.
		g, sub := listenTo(h, btc("1h"))
		synctest.Wait()
		if len(g.all()) != 0 || h.Tasks() != 0 {
			t.Error("a subscription on a closed hub got an update or started a goroutine")
		}
		sub.Cancel()
		sub.Resync()
	})
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1))
		h := testHub(f, c)
		release := make(chan struct{})
		defer close(release)
		h.Subscribe(btc("1m"), providers.PriorityChart, func(Update) { <-release })
		time.Sleep(time.Second)
		conn := f.Open()[0]
		h.Close()
		synctest.Wait()
		if !conn.IsClosed() {
			t.Error("the connection is open after Close")
		}
		// The one goroutine left is the subscriber's own, which doesn't return.
		if n := h.Tasks(); n != 1 {
			t.Errorf("%d goroutines are left, want only the one inside the subscriber that doesn't return", n)
		}
	})
}

// Without a dial the hub streams nothing: a Binance symbol is polled, as in a build without sockets.
func TestWithoutADialEverythingIsPolled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1))
		h := New(Options{Candles: c.Load})
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(4 * time.Second)
		if got := g.states(); !slices.Equal(got, []string{"Polling"}) || c.Count() != 1 {
			t.Errorf("states %v and %d polls in 4 s, want Polling and one poll after 3 s", got, c.Count())
		}
	})
}

// Sixteen charts in each of five tabs, forty symbols between them, all opened at once, and then the
// connection dropped twice: Binance's limits hold throughout, counted by the fake server on the fake clock.
func TestBinancesLimitsHoldUnderABurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		h := testHub(f, c)
		defer shut(t, h)
		for i := range 40 {
			c.Set(fmt.Sprintf("BINANCE:S%02dUSDT", i), hubtest.Bar(0, 1))
		}
		start := make(chan struct{})
		for tab := range 5 {
			for chart := range 16 {
				sub := Sub{Symbol: fmt.Sprintf("BINANCE:S%02dUSDT", (tab*16+chart)%40), TF: "1m", Provider: "Binance"}
				go func() {
					<-start
					h.Subscribe(sub, providers.PriorityChart, func(Update) {})
				}()
			}
		}
		close(start)
		time.Sleep(2 * time.Second)
		conns := f.All()
		if len(conns) != 1 || len(conns[0].Streams()) != 40 {
			t.Fatalf("%d connections, the first with %d streams; want 1 with 40", len(conns), len(conns[0].Streams()))
		}
		msgs, requests := len(conns[0].Sent()), c.Count()
		t.Logf("80 charts on 40 symbols opened at once: %d connection, %d dial, %d SUBSCRIBE messages, %d requests for the last bars", len(conns), f.DialCount(), msgs, requests)
		if msgs > 2 {
			t.Errorf("%d messages for 40 streams, want 1, or 2 when the first went before the last chart asked", msgs)
		}
		if requests < 40 || requests > 80 {
			t.Errorf("%d requests for the last bars of 40 symbols", requests)
		}
		for range 2 {
			f.Open()[0].Close()
			time.Sleep(10 * time.Second)
		}
		if n := f.DialCount(); n != 3 {
			t.Errorf("%d dials after two drops, want 3", n)
		}
		if got := f.Open(); len(got) != 1 || len(got[0].Streams()) != 40 {
			t.Errorf("after the drops %d connections are open", len(got))
		}
		t.Logf("after two drops: %d dials in all, %d requests for the last bars", f.DialCount(), c.Count())
		f.CheckLimits(t)
	})
}

// The hub leaves no goroutine of its own behind in the process: counted outside a bubble, with real time.
func TestNoGoroutineIsLeftInTheProcess(t *testing.T) {
	before := runtime.NumGoroutine()
	dial := func(ctx context.Context, url string, _ http.Header) (Conn, error) {
		<-ctx.Done()
		return nil, errors.New("no network in tests")
	}
	load := func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		<-ctx.Done()
		return series.Chart{}, ctx.Err()
	}
	h := New(Options{Dial: dial, Candles: load})
	var subs []*Subscription
	for i := range 20 {
		subs = append(subs, h.Subscribe(Sub{Symbol: fmt.Sprintf("BINANCE:S%dUSDT", i), TF: "1m", Provider: "Binance"}, providers.PriorityChart, func(Update) {}))
		subs = append(subs, h.Subscribe(Sub{Symbol: fmt.Sprintf("US:S%d", i), TF: "1D", Provider: "Yahoo"}, providers.PriorityChart, func(Update) {}))
	}
	for _, s := range subs[:20] {
		s.Cancel()
	}
	h.Close()
	select {
	case <-h.Done():
	case <-time.After(10 * time.Second):
		t.Fatalf("%d goroutines of the hub are left", h.Tasks())
	}
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Errorf("%d goroutines after Close, %d before the hub was made", n, before)
	}
}

// A symbol whose stream name Binance would refuse is polled and never reaches the connection, where one
// such name fails a whole SUBSCRIBE and gets the connection closed. Binance's own odd names stream.
func TestANameBinanceWouldRefuseIsPolled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		f.Refuse["bad stream!@kline_1m"], f.Refuse["a/b@kline_1m"], f.Refuse["@kline_1m"] = true, true, true
		h := testHub(f, c)
		defer shut(t, h)
		good, _ := listenTo(h, btc("1m"))
		time.Sleep(2 * time.Second)
		var bad []*got
		for _, sym := range []string{"BINANCE:bad stream!", "BINANCE:A/B", "BINANCE:", "BINANCE:BTC%USDT", "BINANCE:BTC&USDT", "BINANCE:$BTC"} {
			g, _ := listenTo(h, Sub{Symbol: sym, TF: "1m", Provider: "Binance"})
			bad = append(bad, g)
		}
		odd := []string{"BINANCE:币安人生USDT", "BINANCE:BTCUSDT_261225", "BINANCE:1000SATSUSDT"}
		var odds []*got
		for _, sym := range odd {
			g, _ := listenTo(h, Sub{Symbol: sym, TF: "1m", Provider: "Binance"})
			odds = append(odds, g)
		}
		time.Sleep(time.Minute)
		for i, g := range bad {
			if got := g.states(); !slices.Equal(got, []string{"Polling"}) {
				t.Errorf("bad name %d: states %v, want Polling from the start", i, got)
			}
		}
		for i, g := range odds {
			if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming"}) {
				t.Errorf("%s: states %v", odd[i], got)
			}
		}
		if got := good.states(); !slices.Equal(got, []string{"Connecting", "Streaming"}) {
			t.Errorf("the good stream beside them: states %v", got)
		}
		if n := f.DialCount(); n != 1 {
			t.Errorf("%d dials", n)
		}
		want := []string{"1000satsusdt@kline_1m", "btcusdt@kline_1m", "btcusdt_261225@kline_1m", "币安人生usdt@kline_1m"}
		if got := f.Open()[0].Streams(); !slices.Equal(got, want) {
			t.Errorf("the connection carries %v", got)
		}
		if st := h.Stats(); st.Polled != len(bad) {
			t.Errorf("%d symbols are polled, want the %d bad names", st.Polled, len(bad))
		}
	})
}

// failing answers the hub's requests for bars with an error the first fail times, then with bars, and
// keeps whether each request asked past the cache.
type failing struct {
	mu    sync.Mutex
	fail  int
	calls int
	fresh []bool
	at    []time.Time
}

func (f *failing) load(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.fresh = append(f.fresh, providers.IsFresh(ctx))
	f.at = append(f.at, time.Now())
	if f.calls <= f.fail {
		return series.Chart{}, errors.New("no answer")
	}
	return series.Chart{Symbol: symbol, Tf: tf, Provider: "Binance", Candles: []series.Candle{hubtest.Bar(0, 1), hubtest.Bar(60, 2)}}, nil
}

// The request for a stream's last bars is tried again when it fails: after a drop over a bar's close, that
// bar would keep a wrong close. It asks past the providers' cache, whose answer may be from before the
// drop. When every try fails, the subscriber is told Gap without bars, and loads its chart again.
func TestAFailedRepairIsAskedForAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), &failing{fail: 1}
		h := New(Options{Dial: dialOf(f), Candles: c.load})
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		f.Push("btcusdt@kline_1m", 60, 2.5, 1)
		time.Sleep(repairRetry + time.Second)
		us := g.all()
		if len(us) != 4 || !us[2].Poll || len(us[2].Bars) != 2 || us[3].Bars[0].Close != 2.5 {
			t.Fatalf("after one failed request: %+v, want the states, the last bars as a poll, then the stream's bar", us)
		}
		c.mu.Lock()
		if c.calls != 2 || !c.fresh[0] || !c.fresh[1] || c.at[1].Sub(c.at[0]) != repairRetry {
			t.Errorf("%d requests, past the cache %v, at %v", c.calls, c.fresh, c.at)
		}
		// Every try fails after the next drop.
		c.fail = 100
		c.mu.Unlock()
		f.Open()[0].Close()
		time.Sleep(time.Minute)
		us = g.all()[4:]
		gaps := 0
		for _, u := range us {
			if u.Gap {
				gaps++
				if len(u.Bars) != 0 || u.State != live.Streaming {
					t.Errorf("Gap is on %+v, want on a Streaming update without bars", u)
				}
			}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if gaps != 1 || c.calls != 2+repairTries {
			t.Errorf("%d updates say Gap after %d more requests, want 1 after %d; %+v", gaps, c.calls-2, repairTries, us)
		}
	})
}

// A poll of a symbol that isn't streamed may take the cache's answer.
func TestOrdinaryPollsTakeTheCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &failing{}
		h := New(Options{Candles: c.load})
		defer shut(t, h)
		listenTo(h, Sub{Symbol: "US:AAPL", TF: "1D", Provider: "Yahoo"})
		time.Sleep(25 * time.Second)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.calls < 2 || slices.Contains(c.fresh, true) {
			t.Errorf("%d polls, past the cache %v", c.calls, c.fresh)
		}
	})
}

// A subscriber that names another priority asks at it from the next request on: a watchlist's symbol that
// gets a chart is polled at the charts' priority.
func TestASubscribersPriorityCanChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := hubtest.NewCandles()
		c.Set("US:AAPL", hubtest.Bar(0, 1))
		h := New(Options{Candles: c.Load})
		defer shut(t, h)
		sub := h.Subscribe(Sub{Symbol: "US:AAPL", TF: "1D", Provider: "Yahoo"}, providers.PriorityWatchlist, func(Update) {})
		time.Sleep(25 * time.Second)
		last := func() int {
			c.Mu.Lock()
			defer c.Mu.Unlock()
			return c.Calls[len(c.Calls)-1].Prio
		}
		if got := last(); got != int(providers.PriorityWatchlist) {
			t.Fatalf("a watchlist's symbol is polled at priority %d", got)
		}
		sub.SetPriority(providers.PriorityLive)
		time.Sleep(25 * time.Second)
		if got := last(); got != int(providers.PriorityLive) {
			t.Errorf("after the change it is polled at priority %d, want %d", got, providers.PriorityLive)
		}
		sub.Cancel()
		sub.SetPriority(providers.PriorityWatchlist) // of one that has ended: nothing
	})
}

// Again has a subscriber get the last bars once more, as one that has just joined does. It has missed
// nothing: when the request fails every time, no Gap is said, where Resync's subscriber is told one.
func TestAgainAsksWithoutAGap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), &failing{}
		h := New(Options{Dial: dialOf(f), Candles: c.load})
		defer shut(t, h)
		g, sub := listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		n := len(g.all())
		sub.Again()
		time.Sleep(time.Second)
		if us := g.all()[n:]; len(us) != 1 || !us[0].Poll || us[0].Gap || len(us[0].Bars) != 2 {
			t.Fatalf("Again brought %+v, want the last bars as a poll without Gap", us)
		}
		c.mu.Lock()
		c.fail, c.calls = 100, 0
		c.mu.Unlock()
		n = len(g.all())
		sub.Again()
		time.Sleep(time.Minute)
		if us := g.all()[n:]; len(us) != 0 {
			t.Errorf("Again whose requests failed brought %+v, want nothing", us)
		}
		sub.Resync()
		time.Sleep(time.Minute)
		if us := g.all()[n:]; len(us) != 1 || !us[0].Gap || len(us[0].Bars) != 0 {
			t.Errorf("Resync whose requests failed brought %+v, want Gap without bars", us)
		}
		sub.Cancel()
		sub.Again()
	})
}

// A polled symbol's subscriber that asks Again gets the next poll's bars whatever the last one handed it.
func TestAgainOnAPolledSymbol(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := hubtest.NewCandles()
		c.Set("US:AAPL", hubtest.Bar(0, 1))
		h := New(Options{Candles: c.Load})
		defer shut(t, h)
		g, sub := listenTo(h, Sub{Symbol: "US:AAPL", TF: "1D", Provider: "Yahoo"})
		time.Sleep(45 * time.Second)
		polls := func() (n int) {
			for _, u := range g.all() {
				if u.Poll {
					n++
					if u.Gap {
						t.Errorf("%+v says Gap", u)
					}
				}
			}
			return
		}
		if n := polls(); n != 1 {
			t.Fatalf("%d polls of bars that didn't change", n)
		}
		sub.Again()
		time.Sleep(15 * time.Second)
		if n := polls(); n != 2 {
			t.Errorf("%d polls after Again, want the same bars once more", n)
		}
	})
}

// Many polled charts: up to 60 symbols each keep their own interval, 3 s on a crypto exchange. Beyond that
// every interval grows with the count, so that all the polls together stay at 20 a second, under half of
// what the limiter lets Binance have. A symbol only a watchlist follows is polled half as often then.
func TestManyPolledSymbolsArePolledSlower(t *testing.T) {
	polls := func(n int, watch bool) (all, first, last int) {
		synctest.Test(t, func(t *testing.T) {
			c := hubtest.NewCandles()
			h := New(Options{Candles: c.Load}) // no Dial: Binance's symbols are polled
			defer shut(t, h)
			for i := range n {
				prio := providers.PriorityChart
				if watch && i == n-1 {
					prio = providers.PriorityWatchlist
				}
				h.Subscribe(Sub{Symbol: fmt.Sprintf("BINANCE:S%03dUSDT", i), TF: "1m", Provider: "Binance"}, prio, func(Update) {})
			}
			time.Sleep(10 * time.Minute)
			c.Mu.Lock()
			defer c.Mu.Unlock()
			all = len(c.Calls)
			for _, call := range c.Calls {
				switch call.Symbol {
				case "BINANCE:S000USDT":
					first++
				case fmt.Sprintf("BINANCE:S%03dUSDT", n-1):
					last++
				}
			}
		})
		return
	}
	if all, first, _ := polls(60, false); first < 195 || first > 200 || all < 60*195 {
		t.Errorf("60 symbols: %d polls in ten minutes, %d of the first; want each every 3 s", all, first)
	}
	all, first, last := polls(300, true)
	if all > 20*600 || all < 18*600 {
		t.Errorf("300 symbols: %d polls in ten minutes, want about 20 a second", all)
	}
	if first < 38 || first > 40 || last < 19 || last > 20 {
		t.Errorf("300 symbols: a chart's was polled %d times and a watchlist's %d, want every 15 s and every 30 s", first, last)
	}
}

// A 3D chart of BTCUSDT gets Binance's days (kline_1d) folded into its bar: the day of 19 Dec 2026 reaches it as
// the 3D bar of 18 Dec, with the 18th's volume from the days the repair asked for.
func TestThreeDaysFoldTheStreamsDays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const d18, d19 = 1797552000, 1797638400
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(d18, 5), hubtest.Bar(d19, 6))
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("3D"))
		synctest.Wait()
		if n := f.Push("btcusdt@kline_1d", d19, 9, 1); n != 1 {
			t.Fatalf("the day went on %d connections: the 3D chart doesn't stream kline_1d", n)
		}
		synctest.Wait()
		var bars []series.Candle
		for _, u := range g.all() {
			if !u.Poll {
				bars = append(bars, u.Bars...)
			}
		}
		if len(bars) != 1 || bars[0].Time != d18 || bars[0].Close != 9 || bars[0].Volume != 6 || bars[0].High != 9 {
			t.Fatalf("the stream's bars %+v, want the 3D bar of 18 Dec closing at 9 with volume 6", bars)
		}
		var tfs []string
		c.Mu.Lock()
		for _, call := range c.Calls {
			tfs = append(tfs, call.TF)
		}
		c.Mu.Unlock()
		if !slices.Contains(tfs, "1D") {
			t.Errorf("the repair asked for %v, not the days", tfs)
		}
	})
}

// When the repair's request for the days fails, the folder has none and the stream's days are left out; the next
// message asks for them again, and the one after it moves the bar.
func TestThreeDaysSeedAgainAfterAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const d18, d19 = 1797552000, 1797638400
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(d18, 5), hubtest.Bar(d19, 6))
		c.Fails["1D"] = 1
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("3D"))
		synctest.Wait()
		f.Push("btcusdt@kline_1d", d19, 9, 1)
		synctest.Wait()
		f.Push("btcusdt@kline_1d", d19, 10, 2)
		synctest.Wait()
		var bars []series.Candle
		for _, u := range g.all() {
			if !u.Poll {
				bars = append(bars, u.Bars...)
			}
		}
		if len(bars) != 1 || bars[0].Time != d18 || bars[0].Close != 10 || bars[0].High != 10 {
			t.Fatalf("the stream's bars %+v, want the 3D bar of 18 Dec closing at 10", bars)
		}
	})
}
