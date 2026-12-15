package hub

import (
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub/hubtest"
)

// A machine that slept has a connection that looks open and says nothing. The connection's goroutine
// reads the wall clock every 5 s: a jump between two reads closes the connection and dials at once,
// without the 3 s of a drop and without counting as a connection that keeps dropping.
func TestAfterASleepTheConnectionIsDialledAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h := testPool(t, f)
		defer shut(t, h)
		var slept atomic.Int64
		p.now = func() time.Time { return time.Now().Add(time.Duration(slept.Load())) }
		s, _ := listen(p, "a@kline_1m")
		time.Sleep(10 * time.Second) // young enough to count as short-lived, if it were a drop
		first := f.Open()[0]
		slept.Store(int64(time.Hour))
		at := time.Now()
		time.Sleep(wakeTick + time.Second)
		if !first.IsClosed() {
			t.Fatal("the connection from before the sleep is still open")
		}
		if n := f.DialCount(); n != 2 {
			t.Fatalf("%d dials", n)
		}
		f.Mu.Lock()
		waited := f.Dials[1].At.Sub(at)
		f.Mu.Unlock()
		if waited > wakeTick {
			t.Errorf("the new connection was dialled %v after the wake, want at the next look at the clock", waited)
		}
		if st, _ := p.state("a@kline_1m"); st != live.Streaming {
			t.Errorf("the stream is %v", st)
		}
		if got := s.states(); slices.Contains(got, live.Polling) {
			t.Errorf("the stream was polled for a sleep: %v", got)
		}
	})
}

// A connection that has said nothing for a minute is pinged, and closed when no pong comes in 10 s. One
// that answers stays, however quiet its streams are.
func TestAConnectionWithoutAPongIsDialledAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := hubtest.NewBinance()
		p, h := testPool(t, f)
		defer shut(t, h)
		f.Deaf = true
		listen(p, "a@kline_1m")
		time.Sleep(time.Second)
		first := f.Open()[0]
		time.Sleep(silentFor + pingWait - 3*time.Second)
		if first.IsClosed() {
			t.Fatal("the connection was closed before its ping had waited 10 s")
		}
		time.Sleep(5 * time.Second)
		if !first.IsClosed() {
			t.Fatal("a connection that answers no ping stays open")
		}
		f.Do(func() { f.Deaf = false })
		time.Sleep(time.Minute)
		if st, _ := p.state("a@kline_1m"); st != live.Streaming || len(f.Open()) != 1 {
			t.Fatalf("after it the stream is %v on %d connections", st, len(f.Open()))
		}
		n := f.DialCount()
		time.Sleep(10 * time.Minute)
		if f.DialCount() != n {
			t.Errorf("%d dials in ten quiet minutes with pongs", f.DialCount()-n)
		}
	})
}

// While one connection takes over from another both send a stream. A message with an older event time
// than the last one handed out is left out: a bar's close never goes back. A stream that starts again
// counts from nothing.
func TestAnOlderMessageIsLeftOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1))
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		for _, m := range []struct {
			close float64
			e     int64
		}{{10, 500}, {9, 300}, {11, 500}, {12, 501}, {8, 499}} {
			f.Push("btcusdt@kline_1m", 60, m.close, m.e)
			synctest.Wait()
		}
		if got := g.closes(); !slices.Equal(got, []float64{10, 11, 12}) {
			t.Fatalf("closes %v, want those in the order of their event times: 10, 11, 12", got)
		}
		f.Open()[0].Close()
		time.Sleep(10 * time.Second)
		f.Push("btcusdt@kline_1m", 120, 20, 5) // the new connection's, whatever its clock says
		synctest.Wait()
		if got := g.closes(); !slices.Equal(got, []float64{10, 11, 12, 20}) {
			t.Errorf("after the stream started again: closes %v", got)
		}
	})
}

// A stream that dropped and opened again between two looks of the hub is Streaming both times. The pool
// counts the starts, and the hub tells such a stream as dropped and started: its subscribers get the last
// bars again, with Gap.
func TestAStreamThatRestartedUnseenIsToldAsADrop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1))
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		before := len(g.all())
		h.mu.Lock()
		e := h.entries[Sub{Symbol: "BINANCE:BTCUSDT", TF: "1m", Provider: "Binance", Kind: "bars"}]
		h.mu.Unlock()
		// Nothing changed: no word.
		h.streamChanged(e)
		synctest.Wait()
		if n := len(g.all()); n != before {
			t.Fatalf("%d updates for a stream that didn't change", n-before)
		}
		e.pool.mu.Lock()
		e.pool.streams[e.plan.Stream].epoch++
		e.pool.mu.Unlock()
		h.streamChanged(e)
		time.Sleep(time.Second)
		us := g.all()[before:]
		if len(us) != 3 || us[0].State != live.Connecting || us[1].State != live.Streaming || !us[2].Poll || !us[2].Gap {
			t.Errorf("a restart between two looks came as %+v, want Connecting, Streaming and the last bars with Gap", us)
		}
	})
}

// A chart that joins a stream which is under way has bars from a moment ago. It gets the last bars as a
// poll, as the first did, and the stream's bars that came while they were asked for after them. The
// charts that were there get those bars as they come, and no second poll.
func TestALateJoinerGetsTheLastBars(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", hubtest.Bar(0, 1), hubtest.Bar(60, 2))
		h := testHub(f, c)
		defer shut(t, h)
		first, _ := listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		was := len(first.all())
		calls := c.Count()
		block := make(chan struct{})
		c.Mu.Lock()
		c.Block = block
		c.Mu.Unlock()
		late, _ := listenTo(h, btc("1m"))
		synctest.Wait()
		f.Push("btcusdt@kline_1m", 60, 2.5, 1)
		synctest.Wait()
		if us := first.all()[was:]; len(us) != 1 || us[0].Poll || us[0].Bars[0].Close != 2.5 {
			t.Fatalf("the chart that was there got %+v while the joiner's bars were asked for, want the stream's bar", us)
		}
		if us := late.all(); len(us) != 1 || us[0].State != live.Streaming || len(us[0].Bars) != 0 {
			t.Fatalf("before its last bars came the joiner got %+v, want the state alone", us)
		}
		close(block)
		synctest.Wait()
		us := late.all()
		if len(us) != 3 || !us[1].Poll || len(us[1].Bars) != 2 || us[1].Gap || us[2].Poll || us[2].Bars[0].Close != 2.5 {
			t.Errorf("the joiner got %+v, want the state, the last bars as a poll, then the stream's bar that came meanwhile", us)
		}
		if n := c.Count() - calls; n != 1 {
			t.Errorf("%d requests for one joiner", n)
		}
		if us := first.all()[was:]; len(us) != 1 {
			t.Errorf("the chart that was there got %d more updates, want none: %+v", len(us)-1, us[1:])
		}
	})
}
