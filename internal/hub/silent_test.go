package hub

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

func traded(t int64, c, volume float64) series.Candle {
	b := hubtest.Bar(t, c)
	b.Volume = volume
	return b
}

// A stream that is open and says nothing, while the source's bars show trades it didn't report: after a
// minute of silence the last bars are asked for once, and the symbol is polled. It streams again when the
// stream has spoken twice within a minute; one message proves little.
func TestASilentStreamIsPolled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", traded(0, 1, 3), traded(60, 2, 3))
		c.Provider["BINANCE:BTCUSDT"] = "Binance"
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(2 * time.Second)
		if n := c.Count(); n != 1 {
			t.Fatalf("%d requests at the start", n)
		}
		c.Set("BINANCE:BTCUSDT", traded(60, 2.5, 9), traded(120, 3, 4)) // trades the stream didn't report
		time.Sleep(silentAfter - 5*time.Second)
		if n := c.Count(); n != 1 {
			t.Fatalf("%d requests before the stream was silent for a minute", n)
		}
		time.Sleep(watchEvery + 10*time.Second)
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming", "Polling"}) {
			t.Fatalf("a minute into a silent stream with trades: states %v, want Polling at the end", got)
		}
		c.Mu.Lock()
		if check := c.Calls[1]; check.Prio != int(providers.PriorityBackfill) {
			t.Errorf("the look at a silent stream was asked at priority %d, want the lowest", check.Prio)
		}
		c.Mu.Unlock()
		us := g.all()
		if u := us[len(us)-1]; !u.Poll || u.State != live.Polling || u.Bars[len(u.Bars)-1].Close != 3 {
			t.Errorf("the last update is %+v, want the poll's bars", u)
		}
		if st, _ := h.entries[btc("1m").withKind()].pool.state("btcusdt@kline_1m"); st != live.Streaming {
			t.Errorf("the pool's stream is %v: it is kept, to hear when it speaks again", st)
		}
		// One message: still polled.
		f.Push("btcusdt@kline_1m", 120, 3.5, 1)
		time.Sleep(2 * time.Minute)
		if got := g.states(); got[len(got)-1] != "Polling" {
			t.Fatalf("after one message in two minutes: %v", got)
		}
		// Two within a minute: the stream is back, and its subscribers get the last bars first.
		f.Push("btcusdt@kline_1m", 240, 5, 2)
		time.Sleep(10 * time.Second)
		f.Push("btcusdt@kline_1m", 240, 5.5, 3)
		time.Sleep(time.Second)
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming", "Polling", "Streaming"}) {
			t.Fatalf("after two messages: states %v", got)
		}
		if got := g.closes(); !slices.Equal(got, []float64{5.5}) {
			t.Errorf("the stream's bars after its return: %v", got)
		}
		if n := f.DialCount(); n != 1 {
			t.Errorf("%d dials", n)
		}
	})
}

// A symbol that nobody trades is silent too. Its bars show no trade, so it goes on streaming, and is looked
// at less and less often: after a minute and a half, then twice as long each time, and every 32 minutes in
// the end.
func TestAQuietSymbolIsLeftAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", traded(0, 1, 3), traded(60, 2, 3))
		c.Provider["BINANCE:BTCUSDT"] = "Binance"
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(2 * time.Second)
		// Binance's bars go on without trades: each new minute has a bar of no volume.
		c.Set("BINANCE:BTCUSDT", traded(60, 2, 3), traded(120, 2, 0), traded(180, 2, 0))
		time.Sleep(3 * time.Hour)
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming"}) {
			t.Errorf("a quiet symbol's states: %v", got)
		}
		n := c.Count() - 1
		if n < 5 || n > 10 {
			t.Errorf("%d looks at a quiet symbol in three hours, want them to double up to 32 minutes apart", n)
		}
		time.Sleep(time.Hour)
		if more := c.Count() - 1 - n; more > 2 {
			t.Errorf("%d looks in the fourth hour", more)
		}
		// Another source's answer says nothing about this stream.
		c.Mu.Lock()
		c.Provider["BINANCE:BTCUSDT"] = "Coinbase"
		c.Bars["BINANCE:BTCUSDT"] = []series.Candle{traded(600, 9, 50)}
		c.Mu.Unlock()
		time.Sleep(2 * time.Hour)
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming"}) {
			t.Errorf("after a stand-in's bars: states %v", got)
		}
	})
}

// A stream that speaks is never looked at.
func TestAStreamThatSpeaksCostsNoRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", traded(0, 1, 3))
		c.Provider["BINANCE:BTCUSDT"] = "Binance"
		h := testHub(f, c)
		defer shut(t, h)
		g, _ := listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		for i := range 40 {
			time.Sleep(30 * time.Second)
			c.Set("BINANCE:BTCUSDT", traded(int64(60*i), 2, float64(10+i)))
			f.Push("btcusdt@kline_1m", int64(60*i), 2, int64(i+1))
		}
		if n := c.Count(); n != 1 {
			t.Errorf("%d requests in twenty minutes of a stream that speaks", n)
		}
		if got := g.states(); !slices.Equal(got, []string{"Connecting", "Streaming"}) {
			t.Errorf("states %v", got)
		}
	})
}

func (s Sub) withKind() Sub {
	if s.Kind == "" {
		s.Kind = "bars"
	}
	return s
}

// A quiet 1m stream still gets its closing bar every minute, without volume, a little late now and then.
// That is the stream speaking: no request is made for it.
func TestAQuietMinuteStreamCostsNoRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, c := hubtest.NewBinance(), hubtest.NewCandles()
		c.Set("BINANCE:BTCUSDT", traded(0, 1, 3))
		c.Provider["BINANCE:BTCUSDT"] = "Binance"
		h := testHub(f, c)
		defer shut(t, h)
		listenTo(h, btc("1m"))
		time.Sleep(time.Second)
		for i := range 60 {
			time.Sleep(time.Minute + time.Duration(i%5)*time.Second)
			f.Push("btcusdt@kline_1m", int64(60*i), 1, int64(i+1))
		}
		if n := c.Count(); n != 1 {
			t.Errorf("%d requests in an hour of a quiet 1m stream that sends its closing bars", n)
		}
	})
}
