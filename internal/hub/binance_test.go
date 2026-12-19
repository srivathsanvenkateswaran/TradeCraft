package hub

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub/hubtest"
)

// dialOf is f's Dial as the hub's Options.Dial.
func dialOf(f *hubtest.Binance) func(ctx context.Context, url string, h http.Header) (Conn, error) {
	return func(ctx context.Context, url string, h http.Header) (Conn, error) {
		c, err := f.Dial(ctx, url, h)
		if err != nil {
			return nil, err
		}
		return c, nil
	}
}

const spotURL, mirrorURL = "wss://stream.binance.com:9443/stream", "wss://data-stream.binance.vision/stream"

// testPool is a pool on a fake Binance, with the hub that counts its goroutines.
func testPool(t *testing.T, f *hubtest.Binance) (*binancePool, *Hub) {
	t.Helper()
	h := New(Options{Dial: dialOf(f)})
	return newBinancePool(h.ctx, "binance", []string{spotURL, mirrorURL}, h), h
}

// heldPool is testPool whose dials wait until open is called. Streams asked for before then all wait for
// the connection, as they do behind a real dial, and the connection is given them at once. Without the
// hold the fake dials in no time, and the connection's goroutine may send a SUBSCRIBE for the first
// stream before the test goroutine has asked for the next: the rest then go sendEvery later, in a second.
func heldPool(t *testing.T, f *hubtest.Binance) (p *binancePool, h *Hub, open func()) {
	t.Helper()
	held := make(chan struct{})
	dial := dialOf(f)
	h = New(Options{Dial: func(ctx context.Context, url string, hd http.Header) (Conn, error) {
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return dial(ctx, url, hd)
	}})
	var once sync.Once
	return newBinancePool(h.ctx, "binance", []string{spotURL, mirrorURL}, h), h, func() { once.Do(func() { close(held) }) }
}

// sink collects what a pool's subscriber gets.
type sink struct {
	mu   sync.Mutex
	msgs []string
	p    *binancePool
	name string
	seen []live.State
}

func (s *sink) out(data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, string(data))
}

func (s *sink) changed() {
	st, _ := s.p.state(s.name)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.seen) == 0 || s.seen[len(s.seen)-1] != st {
		s.seen = append(s.seen, st)
	}
}

func (s *sink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.msgs)
}

func (s *sink) states() []live.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen)
}

func listen(p *binancePool, stream string) (*sink, func()) {
	s := &sink{p: p, name: stream}
	return s, p.subscribe(stream, s.out, s.changed)
}

func TestUnwrapCombinedMessages(t *testing.T) {
	stream, data, err := unwrap([]byte(`{"stream":"btcusdt@kline_1m","data":` + hubtest.Kline(60, 5, 1) + `}`))
	if err != nil || stream != "btcusdt@kline_1m" {
		t.Fatalf("stream %q, %v", stream, err)
	}
	if b, ok := live.ParseKline(data); !ok || b.Time != 60 || b.Close != 5 {
		t.Errorf("the data reads as %+v, %v", b, ok)
	}
	// A SUBSCRIBE's answer isn't a stream's.
	stream, _, err = unwrap([]byte(`{"result":null,"id":1}`))
	if err != nil || stream != "" {
		t.Errorf("an answer: stream %q, %v", stream, err)
	}
	if id, refused, ok := answer([]byte(`{"result":null,"id":1}`)); !ok || id != 1 || refused != "" {
		t.Errorf("an answer reads as %d %q %v", id, refused, ok)
	}
	if id, refused, ok := answer([]byte(`{"error":{"code":2,"msg":"Invalid request"},"id":7}`)); !ok || id != 7 || refused != "Invalid request" {
		t.Errorf("a refusal reads as %d %q %v", id, refused, ok)
	}
	if _, _, err := unwrap([]byte(`{`)); err == nil {
		t.Error("broken JSON is no error")
	}
}

func TestOneConnectionCarriesManyStreams(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h, open := heldPool(t, f)
		defer shut(t, h)
		a, _ := listen(p, "btcusdt@kline_1m")
		b, _ := listen(p, "ethusdt@kline_1m")
		c, _ := listen(p, "btcusdt@kline_1h")
		open()
		time.Sleep(time.Second)
		conns := f.Open()
		if len(conns) != 1 || conns[0].URL != spotURL {
			t.Fatalf("%d connections, want one to %s", len(conns), spotURL)
		}
		if got := conns[0].Streams(); !slices.Equal(got, []string{"btcusdt@kline_1h", "btcusdt@kline_1m", "ethusdt@kline_1m"}) {
			t.Errorf("it carries %v", got)
		}
		if n := len(conns[0].Sent()); n != 1 {
			t.Errorf("%d messages for three streams asked for together, want 1", n)
		}
		f.Push("ethusdt@kline_1m", 60, 5, 1)
		synctest.Wait()
		if a.count() != 0 || b.count() != 1 || c.count() != 0 {
			t.Errorf("a message of ethusdt went to %d, %d, %d subscribers' sinks", a.count(), b.count(), c.count())
		}
		for _, s := range []*sink{a, b, c} {
			if got := s.states(); !slices.Equal(got, []live.State{live.Streaming}) {
				t.Errorf("%s: states %v, want Streaming once its SUBSCRIBE was answered", s.name, got)
			}
		}
		f.CheckLimits(t)
	})
}

// 200 streams asked for at once go out in one SUBSCRIBE, 1,000 in five, and never more than four messages
// in a second, pings counted.
func TestSubscribesArePaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h := testPool(t, f)
		defer shut(t, h)
		for i := range 200 {
			listen(p, fmt.Sprintf("s%03d@kline_1m", i))
		}
		time.Sleep(time.Second)
		c := f.Open()[0]
		// The connection's goroutine may send its first SUBSCRIBE before the last stream was asked for: then
		// the rest go in the next.
		if msgs := c.Sent(); len(msgs) > 2 || len(c.Streams()) != 200 {
			t.Fatalf("200 streams went out in %d messages, and the connection carries %d", len(msgs), len(c.Streams()))
		}
		first := len(c.Sent())
		for i := 200; i < 1000; i++ {
			listen(p, fmt.Sprintf("s%03d@kline_1m", i))
		}
		time.Sleep(5 * time.Second)
		msgs := c.Sent()
		if n := len(c.Streams()); n != 1000 {
			t.Errorf("the connection carries %d streams, want 1000", n)
		}
		if n := len(msgs) - first; n < 4 || n > 5 {
			t.Errorf("800 more streams went out in %d messages, want 4, or 5 when the first went before the last was asked for", n)
		}
		for i := first + 1; i < len(msgs); i++ {
			if d := msgs[i].At.Sub(msgs[i-1].At); d < sendEvery {
				t.Errorf("message %d went %v after the one before, want at least %v", i, d, sendEvery)
			}
		}
		// A minute of silence: the ping is a message too, and goes out in its turn.
		time.Sleep(silentFor)
		listen(p, "late@kline_1m")
		time.Sleep(time.Second)
		pings := 0
		for _, m := range c.Sent() {
			if m.Method == "PING" {
				pings++
			}
		}
		if pings != 1 {
			t.Errorf("%d pings after a minute of silence, want 1", pings)
		}
		f.CheckLimits(t)
		if len(f.All()) != 1 {
			t.Errorf("%d connections, want 1", len(f.All()))
		}
	})
}

func TestTheThousandAndTwentyFifthStreamOpensASecondConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h := testPool(t, f)
		defer shut(t, h)
		for i := range 1024 {
			listen(p, fmt.Sprintf("s%04d@kline_1m", i))
		}
		time.Sleep(5 * time.Second)
		if n := len(f.Open()); n != 1 {
			t.Fatalf("%d connections for 1,024 streams, want 1", n)
		}
		last, _ := listen(p, "s1024@kline_1m")
		time.Sleep(5 * time.Second)
		conns := f.Open()
		if len(conns) != 2 {
			t.Fatalf("%d connections for 1,025 streams, want 2", len(conns))
		}
		if a, b := len(conns[0].Streams()), len(conns[1].Streams()); a != 1024 || b != 1 {
			t.Errorf("they carry %d and %d streams, want 1024 and 1", a, b)
		}
		if got := last.states(); !slices.Equal(got, []live.State{live.Streaming}) {
			t.Errorf("the last stream's states: %v", got)
		}
		f.CheckLimits(t)
	})
}

// At 23 h 50 m a second connection opens and asks for every stream; once the server has confirmed them it
// carries them, and the first closes. Messages sent in between arrive, from one connection or both.
func TestTheDayLimitIsTakenAhead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h := testPool(t, f)
		defer shut(t, h)
		var sinks []*sink
		for i := range 300 {
			s, _ := listen(p, fmt.Sprintf("s%03d@kline_1m", i))
			sinks = append(sinks, s)
		}
		// Each stream ticks every minute until after the takeover; the fake counts what it sent.
		sent := make([]int, len(sinks))
		tick := func(e int64) {
			for i, s := range sinks {
				if f.Push(s.name, e/1000/60*60, float64(e), e) > 0 {
					sent[i]++
				}
			}
		}
		for at := time.Duration(0); at < connLife-time.Minute; at += time.Hour {
			time.Sleep(time.Hour)
			tick(time.Now().UnixMilli())
		}
		time.Sleep(time.Until(f.All()[0].At.Add(connLife)) - time.Second)
		if n := len(f.Open()); n != 1 {
			t.Fatalf("%d connections a second before 23 h 50 m, want 1", n)
		}
		// Through the takeover, a tick every 100 ms.
		for range 100 {
			time.Sleep(100 * time.Millisecond)
			tick(time.Now().UnixMilli())
		}
		synctest.Wait()
		all := f.All()
		if len(all) != 2 {
			t.Fatalf("%d connections were opened in a day, want 2", len(all))
		}
		if !all[0].IsClosed() || all[1].IsClosed() {
			t.Errorf("after the takeover the first connection is closed: %v, the second: %v", all[0].IsClosed(), all[1].IsClosed())
		}
		if got := all[1].At.Sub(all[0].At); got != connLife {
			t.Errorf("the second opened %v after the first, want %v", got, connLife)
		}
		if n := len(all[1].Streams()); n != 300 {
			t.Errorf("the second carries %d streams, want 300", n)
		}
		for i, s := range sinks {
			// Every tick arrived at least once; those sent on both connections arrived twice.
			if s.count() < sent[i] {
				t.Fatalf("%s: %d messages arrived of %d ticks", s.name, s.count(), sent[i])
			}
			if got := s.states(); !slices.Equal(got, []live.State{live.Streaming}) {
				t.Fatalf("%s: states %v, want Streaming throughout", s.name, got)
			}
		}
		f.CheckLimits(t)
	})
}

// A connection with 300 streams drops: one new connection, every stream asked for again within the pace,
// and each stream is Connecting and then Streaming once more.
func TestADroppedConnectionResubscribesAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h := testPool(t, f)
		defer shut(t, h)
		var sinks []*sink
		for i := range 300 {
			s, _ := listen(p, fmt.Sprintf("s%03d@kline_1m", i))
			sinks = append(sinks, s)
		}
		time.Sleep(2 * time.Second)
		_, before := p.state(sinks[0].name)
		f.Open()[0].Close()
		synctest.Wait()
		if st, _ := p.state(sinks[0].name); st != live.Connecting {
			t.Errorf("just after the drop a stream is %v, want Connecting", st)
		}
		time.Sleep(reconnectAfter - time.Millisecond)
		if n := f.DialCount(); n != 1 {
			t.Errorf("%d dials before 3 s have passed, want the first one only", n)
		}
		time.Sleep(2 * time.Second)
		all := f.All()
		if len(all) != 2 || f.DialCount() != 2 {
			t.Fatalf("%d connections and %d dials after the drop, want 2 and 2", len(all), f.DialCount())
		}
		if n := len(all[1].Streams()); n != 300 {
			t.Errorf("the new connection carries %d streams, want 300", n)
		}
		if n := len(all[1].Sent()); n != 2 {
			t.Errorf("300 streams were asked for again in %d messages, want 2", n)
		}
		for _, s := range sinks {
			if got := s.states(); !slices.Equal(got, []live.State{live.Streaming, live.Connecting, live.Streaming}) {
				t.Fatalf("%s: states %v", s.name, got)
			}
		}
		if _, after := p.state(sinks[0].name); after != before+1 {
			t.Errorf("the stream started %d times more, want 1", after-before)
		}
		f.CheckLimits(t)
	})
}

func TestUnsubscribeWhenTheLastGoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h, open := heldPool(t, f)
		defer shut(t, h)
		_, cancelA1 := listen(p, "a@kline_1m")
		_, cancelA2 := listen(p, "a@kline_1m")
		_, cancelB := listen(p, "b@kline_1m")
		open()
		time.Sleep(time.Second)
		c := f.Open()[0]
		cancelA1()
		time.Sleep(time.Second)
		if got := c.Streams(); !slices.Equal(got, []string{"a@kline_1m", "b@kline_1m"}) {
			t.Errorf("with one of a's two subscribers gone the connection carries %v", got)
		}
		cancelA2()
		cancelA2()
		time.Sleep(time.Second)
		if got := c.Streams(); !slices.Equal(got, []string{"b@kline_1m"}) {
			t.Errorf("with a's last subscriber gone the connection carries %v", got)
		}
		if msgs := c.Sent(); len(msgs) != 2 || msgs[1].Method != "UNSUBSCRIBE" {
			t.Errorf("the messages: %+v", msgs)
		}
		// The last stream of all: the connection waits idleFor for another, takes it, and after the next
		// last stream it closes, and nothing of the pool runs.
		cancelB()
		time.Sleep(idleFor - time.Second)
		if c.IsClosed() || len(c.Streams()) != 0 {
			t.Errorf("a second before idleFor the connection is closed: %v, and carries %v", c.IsClosed(), c.Streams())
		}
		_, cancelC := listen(p, "c@kline_1m")
		time.Sleep(idleFor + time.Second)
		if got := c.Streams(); c.IsClosed() || len(f.All()) != 1 || !slices.Equal(got, []string{"c@kline_1m"}) {
			t.Fatalf("a stream asked for within idleFor: %d connections, the first carries %v", len(f.All()), got)
		}
		// A stream dropped and asked for again before its UNSUBSCRIBE went out is Streaming at once, without a
		// message. When the connection's goroutine was quicker, the UNSUBSCRIBE and a SUBSCRIBE went out.
		before := len(c.Sent())
		cancelC()
		again, cancelC := listen(p, "c@kline_1m")
		time.Sleep(time.Second)
		if st, _ := p.state("c@kline_1m"); st != live.Streaming || len(c.Sent()) != before && len(c.Sent()) != before+2 {
			t.Errorf("dropped and asked for again at once: %v after %d messages, states %v", st, len(c.Sent())-before, again.states())
		}
		// A stream asked for and dropped before its SUBSCRIBE went out costs no message. A message has just
		// gone out for another stream, so the connection's next waits sendEvery, and the clock stands until
		// the stream is dropped: without that the connection's goroutine could send the SUBSCRIBE first, and
		// an UNSUBSCRIBE after it.
		_, cancelE := listen(p, "e@kline_1m")
		synctest.Wait()
		before = len(c.Sent())
		_, cancelD := listen(p, "d@kline_1m")
		cancelD()
		time.Sleep(time.Second)
		if n := len(c.Sent()); n != before {
			t.Errorf("%d messages for a stream that was dropped at once", n-before)
		}
		cancelE()
		cancelC()
		time.Sleep(idleFor - time.Millisecond)
		synctest.Wait()
		if c.IsClosed() {
			t.Error("the connection closed before idleFor had passed")
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if !c.IsClosed() {
			t.Error("the connection is open idleFor after its last stream went")
		}
		if n := h.Tasks(); n != 0 {
			t.Errorf("%d goroutines are left with no stream", n)
		}
		f.CheckLimits(t)
	})
}

// However often the hosts are dialled, the hub stays under Binance's 300 attempts in five minutes: a chart
// that starts while no host opens dials at once, and here one starts every 100 ms for 20 minutes. And when
// no host opens, the streams are Polling and the hosts are tried again 3, 6, 12 … 60 s apart.
func TestConnectionsPerFiveMinutesAreLimited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		f.Down["*"] = true
		p, h := testPool(t, f)
		defer shut(t, h)
		start := time.Now()
		for i := 0; time.Since(start) < 20*time.Minute; i++ {
			time.Sleep(100 * time.Millisecond)
			_, cancel := listen(p, fmt.Sprintf("s%d@kline_1m", i%50))
			defer cancel()
			if i%50 == 49 {
				time.Sleep(10 * time.Millisecond)
			}
		}
		f.CheckLimits(t)
		f.Mu.Lock()
		most := 0
		for j, d := range f.Dials {
			n := 0
			for _, later := range f.Dials[j:] {
				if later.At.Sub(d.At) < dialWindow {
					n++
				}
			}
			most = max(most, n)
		}
		f.Mu.Unlock()
		if most > dialsPerWindow || most < 50 {
			t.Errorf("at most %d dials in five minutes, want many and no more than the budget's %d", most, dialsPerWindow)
		}
	})
	// The budget itself: the 101st attempt in five minutes waits for the first to be five minutes old.
	var b dialBudget
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range dialsPerWindow {
		if wait := b.take(t0.Add(time.Duration(i) * time.Second)); wait != 0 {
			t.Fatalf("attempt %d waits %v", i, wait)
		}
	}
	if wait := b.take(t0.Add(200 * time.Second)); wait != 100*time.Second {
		t.Errorf("the attempt over the budget waits %v, want 100 s", wait)
	}
	if wait := b.take(t0.Add(dialWindow)); wait != 0 {
		t.Errorf("five minutes after the first attempt the next waits %v", wait)
	}
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		f.Down["*"] = true
		p, h := testPool(t, f)
		defer shut(t, h)
		s, _ := listen(p, "a@kline_1m")
		time.Sleep(5 * time.Minute)
		if got := s.states(); !slices.Equal(got, []live.State{live.Polling}) {
			t.Errorf("states %v, want Polling while no host opens", got)
		}
		if p.reachable() {
			t.Error("the pool says Binance is reachable")
		}
		f.Mu.Lock()
		var rounds []time.Duration
		for i := 0; i < len(f.Dials); i += 2 {
			if f.Dials[i].URL != spotURL || f.Dials[i+1].URL != mirrorURL {
				t.Fatalf("dials %d and %d went to %s and %s", i, i+1, f.Dials[i].URL, f.Dials[i+1].URL)
			}
			if i > 0 {
				rounds = append(rounds, f.Dials[i].At.Sub(f.Dials[i-2].At))
			}
		}
		f.Mu.Unlock()
		want := []time.Duration{3 * time.Second, 6 * time.Second, 12 * time.Second, 24 * time.Second, 48 * time.Second, time.Minute, time.Minute}
		if len(rounds) < len(want) || !slices.Equal(rounds[:len(want)], want) {
			t.Errorf("the rounds of dials came %v apart, want %v", rounds, want)
		}
		f.Do(func() { delete(f.Down, "*") })
		time.Sleep(time.Minute + time.Second)
		if got := s.states(); !slices.Equal(got, []live.State{live.Polling, live.Streaming}) {
			t.Errorf("states %v once a host opens", got)
		}
		if !p.reachable() {
			t.Error("the pool says Binance isn't reachable with a connection open")
		}
	})
}

// A name that Binance refuses takes the whole SUBSCRIBE down with it, and five seconds later the
// connection. The pool asks for the batch again in smaller parts until only that name is out: the others
// stream, the name is Polling and never asked for again, and a connection that Binance closed for it is
// dialled again while anyone wants its streams.
func TestARefusedNameLeavesTheOthersStreaming(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		f.Refuse["bad@kline_1m"] = true
		p, h := testPool(t, f)
		defer shut(t, h)
		var good []*sink
		for i := range 150 {
			s, _ := listen(p, fmt.Sprintf("s%03d@kline_1m", i))
			good = append(good, s)
		}
		time.Sleep(2 * time.Second)
		// A message has just gone out when the bad name comes, so the connection's next waits sendEvery,
		// and the clock stands until this goroutine has asked for the 150 names after it: they are all in
		// the bad name's message. Without that the connection could send the bad name alone, before the
		// others were asked for, and nothing would be there to halve.
		primer, _ := listen(p, "s300@kline_1m")
		good = append(good, primer)
		synctest.Wait()
		bad, cancelBad := listen(p, "bad@kline_1m")
		for i := 150; i < 300; i++ { // in the bad name's message
			s, _ := listen(p, fmt.Sprintf("s%03d@kline_1m", i))
			good = append(good, s)
		}
		time.Sleep(10 * time.Minute)
		streaming := func(when string) {
			t.Helper()
			n := 0
			for _, s := range good {
				if st, _ := p.state(s.name); st != live.Streaming {
					if n++; n == 1 {
						t.Errorf("%s %s is %v", when, s.name, st)
					}
				}
			}
			if n > 1 {
				t.Errorf("%s %d of the %d good streams aren't Streaming", when, n, len(good))
			}
			if open := f.Open(); len(open) != 1 || len(open[0].Streams()) != len(good) {
				t.Errorf("%s %d connections are open, the first with %d streams", when, len(open), len(open[0].Streams()))
			}
		}
		streaming("ten minutes after the bad name came")
		if st, _ := p.state("bad@kline_1m"); st != live.Polling {
			t.Errorf("the refused stream is %v, want Polling", st)
		}
		if got := bad.states(); got[len(got)-1] != live.Polling {
			t.Errorf("its subscriber saw %v", got)
		}
		// The parts: a refused message of n names costs at most 2 log2(n) more, and the name alone once.
		asked := 0
		for _, c := range f.All() {
			for _, m := range c.Sent() {
				if m.Method == "SUBSCRIBE" && slices.Contains(m.Params, "bad@kline_1m") {
					asked++
				}
			}
		}
		if asked < 2 || asked > 9 {
			t.Errorf("the bad name was in %d SUBSCRIBEs, want it halved down from 151 names to itself", asked)
		}
		dials := f.DialCount()
		if dials > 12 {
			t.Errorf("%d dials to get one bad name out", dials)
		}
		// From here on nothing changes: the name isn't asked for on a later connection either.
		f.Open()[0].Close()
		time.Sleep(10 * time.Minute)
		streaming("after a drop")
		last := f.Open()[0]
		for _, m := range last.Sent() {
			if slices.Contains(m.Params, "bad@kline_1m") {
				t.Error("the refused name was asked for again on a new connection")
			}
		}
		if n := f.DialCount(); n != dials+1 {
			t.Errorf("%d dials for one drop", n-dials)
		}
		cancelBad()
		time.Sleep(time.Minute)
		streaming("after the bad name's subscriber left")
		f.CheckLimits(t)
	})
}

// A connection that opens, confirms its streams and drops, again and again, is dialled later each time,
// 3 s, 6 s, 12 s and so on up to a minute, and its streams are polled while the wait is longer than the
// 3 s of one drop. Each start costs every stream a request for its last bars, so ten minutes of that with
// 300 streams were 150 dials and 45,000 requests.
func TestAConnectionThatLivesSecondsBacksOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h := testPool(t, f)
		defer shut(t, h)
		s, _ := listen(p, "a@kline_1m")
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() { // Binance, or the network, drops each connection a second after it opened
			defer close(done)
			for {
				select {
				case <-stop:
					return
				case <-time.After(100 * time.Millisecond):
				}
				for _, c := range f.Open() {
					if time.Since(c.At) >= time.Second {
						c.Close()
					}
				}
			}
		}()
		time.Sleep(10 * time.Minute)
		if n := f.DialCount(); n > 16 {
			t.Errorf("%d dials in ten minutes of a connection that drops after a second, want them a minute apart in the end", n)
		}
		if got := s.states(); !slices.Contains(got, live.Polling) {
			t.Errorf("the stream was never Polling while its connection was waited for: %v", got)
		}
		// One that stays is trusted again: the next drop is dialled 3 s later, and the stream is Connecting.
		close(stop)
		<-done
		time.Sleep(3 * time.Minute)
		if st, _ := p.state("a@kline_1m"); st != live.Streaming {
			t.Fatalf("with a connection that stays the stream is %v", st)
		}
		n := f.DialCount()
		f.Open()[0].Close()
		synctest.Wait()
		if st, _ := p.state("a@kline_1m"); st != live.Connecting {
			t.Errorf("after a drop of a connection that had stayed the stream is %v, want Connecting", st)
		}
		time.Sleep(reconnectAfter + time.Second)
		if st, _ := p.state("a@kline_1m"); st != live.Streaming || f.DialCount() != n+1 {
			t.Errorf("3 s after that drop the stream is %v after %d dials", st, f.DialCount()-n)
		}
		f.CheckLimits(t)
	})
}

// A SUBSCRIBE that gets no answer within 10 s closes its connection. After the second such try the
// streams are polled, where they stood on Connecting for good.
func TestAnUnansweredSubscribeLeadsToPolling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		f.Mute = true
		p, h := testPool(t, f)
		defer shut(t, h)
		s, _ := listen(p, "a@kline_1m")
		time.Sleep(pingWait - time.Second)
		if c := f.All()[0]; c.IsClosed() {
			t.Fatal("the connection was closed before its SUBSCRIBE had waited 10 s")
		}
		time.Sleep(wakeTick + 2*time.Second)
		if c := f.All()[0]; !c.IsClosed() {
			t.Fatal("a connection whose SUBSCRIBE got no answer in 10 s stays open")
		}
		time.Sleep(time.Minute)
		if st, _ := p.state("a@kline_1m"); st != live.Polling {
			t.Errorf("a minute into SUBSCRIBEs without an answer the stream is %v, want Polling; it saw %v", st, s.states())
		}
		if n := f.DialCount(); n < 2 || n > 6 {
			t.Errorf("%d dials in that minute", n)
		}
		f.Do(func() { f.Mute = false })
		time.Sleep(2 * time.Minute)
		if st, _ := p.state("a@kline_1m"); st != live.Streaming {
			t.Errorf("once Binance answers the stream is %v", st)
		}
	})
}

// A stream that Binance refuses when the replacement connection asks for it, at the day's rollover, is
// polled. It stood on Connecting for good, with no stream and no polls.
func TestAStreamRefusedAtTheRolloverIsPolled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h := testPool(t, f)
		defer shut(t, h)
		s, _ := listen(p, "a@kline_1m")
		time.Sleep(connLife - time.Minute)
		if st, _ := p.state("a@kline_1m"); st != live.Streaming || f.DialCount() != 1 {
			t.Fatalf("before the rollover the stream is %v on %d dials", st, f.DialCount())
		}
		f.Do(func() { f.Refuse["a@kline_1m"] = true })
		time.Sleep(30 * time.Minute)
		if st, _ := p.state("a@kline_1m"); st != live.Polling {
			t.Errorf("half an hour after the replacement was refused the stream is %v, want Polling; it saw %v", st, s.states())
		}
	})
}

// A name that was refused alone may have been refused once only. At the next rollover it is asked for once
// more, on a connection of its own, so that another refusal costs the other streams nothing.
func TestARefusedNameIsAskedForAgainAtTheRollover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		f.Refuse["bad@kline_1m"] = true
		p, h := testPool(t, f)
		defer shut(t, h)
		good, _ := listen(p, "good@kline_1m")
		time.Sleep(time.Minute)
		listen(p, "bad@kline_1m")
		time.Sleep(time.Hour)
		if st, _ := p.state("bad@kline_1m"); st != live.Polling {
			t.Fatalf("the refused stream is %v", st)
		}
		first := f.Open()[0]
		dials := f.DialCount()
		// Still refused at the first rollover: the replacement and one more connection, and the good stream
		// never leaves Streaming.
		seen := len(good.states())
		time.Sleep(time.Until(first.At.Add(connLife)) + 10*time.Minute)
		if n := f.DialCount() - dials; n != 2 {
			t.Errorf("%d dials at a rollover with a refused name, want the replacement and one for the name", n)
		}
		if st, _ := p.state("bad@kline_1m"); st != live.Polling {
			t.Errorf("refused again, the stream is %v", st)
		}
		if got := good.states(); len(got) != seen {
			t.Errorf("the good stream changed state at the rollover: %v", got[seen:])
		}
		if open := f.Open(); len(open) != 1 || !slices.Equal(open[0].Streams(), []string{"good@kline_1m"}) {
			t.Errorf("%d connections are open after it", len(open))
		}
		asked := 0
		for _, c := range f.All() {
			for _, m := range c.Sent() {
				if m.Method == "SUBSCRIBE" && slices.Contains(m.Params, "bad@kline_1m") {
					asked++
					if len(m.Params) != 1 {
						t.Errorf("the refused name was asked for with others: %v", m.Params)
					}
				}
			}
		}
		if asked != 2 {
			t.Errorf("the refused name was asked for %d times in all, want once at the start and once at the rollover", asked)
		}
		// Binance takes it at the next one.
		f.Do(func() { delete(f.Refuse, "bad@kline_1m") })
		second := f.Open()[0]
		time.Sleep(time.Until(second.At.Add(connLife)) + 10*time.Minute)
		if st, _ := p.state("bad@kline_1m"); st != live.Streaming {
			t.Errorf("a day later, with the refusal gone, the stream is %v", st)
		}
		if open := f.Open(); len(open) != 1 || len(open[0].Streams()) != 2 {
			t.Errorf("%d connections are open, the first with %v", len(open), open[0].Streams())
		}
		f.CheckLimits(t)
	})
}
