package shell

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// newTestOlder is an olderBars whose wake is a channel the test waits on.
func newTestOlder(t *testing.T) (*olderBars, chan struct{}) {
	woke := make(chan struct{}, 16)
	o := newOlderBars(func() { woke <- struct{}{} })
	t.Cleanup(o.stop)
	return o, woke
}

// takeNext waits for the page that arrives next.
func takeNext(t *testing.T, o *olderBars, woke chan struct{}) ([]series.Candle, bool, error) {
	t.Helper()
	p, err := takePage(t, o, woke)
	return p.bars, p.exhausted, err
}

// takePage waits for the page that arrives next.
func takePage(t *testing.T, o *olderBars, woke chan struct{}) (olderPage, error) {
	t.Helper()
	select {
	case <-woke:
	case <-time.After(5 * time.Second):
		t.Fatal("no page arrived")
	}
	p, err, ok := o.take()
	if !ok {
		t.Fatal("woken without a page")
	}
	return p, err
}

// Two pages whose ends are one bar apart: the caller has bars strictly before each end, and joined they
// have no bar twice.
func TestPagesJoinWithoutARepeat(t *testing.T) {
	all := testBars(1000, testStart)
	f := &fakeData{history: map[string][]series.Candle{"BINANCE:BTCUSDT": all}}
	o, woke := newTestOlder(t)
	have := all[900:]
	o.ask(f, "BINANCE:BTCUSDT", "1h", have[0].Time, 100)
	page, exhausted, err := takeNext(t, o, woke)
	if err != nil || exhausted {
		t.Fatalf("%v, exhausted %v", err, exhausted)
	}
	have = joinOlder(page, have)
	// The next page asked for one bar later than it should be, as a caller that kept the end of the page
	// before its first bar would: it overlaps by one.
	o.ask(f, "BINANCE:BTCUSDT", "1h", have[1].Time, 100)
	page, _, err = takeNext(t, o, woke)
	if err != nil {
		t.Fatal(err)
	}
	have = joinOlder(page, have)
	if len(have) != 299 {
		t.Fatalf("%d bars, want 299", len(have))
	}
	for i := 1; i < len(have); i++ {
		if have[i].Time <= have[i-1].Time {
			t.Fatalf("bar %d at %d after %d", i, have[i].Time, have[i-1].Time)
		}
	}
	if have[0] != all[701] || have[len(have)-1] != all[999] {
		t.Errorf("from %d to %d", have[0].Time, have[len(have)-1].Time)
	}
	if got := joinOlder(nil, have); len(got) != len(have) {
		t.Errorf("nothing older: %d bars", len(got))
	}
	if got := joinOlder(page, nil); len(got) != len(page) {
		t.Errorf("nothing to join to: %d bars", len(got))
	}
}

func TestAskForAnotherSymbolDropsTheFlight(t *testing.T) {
	ended := make(chan error, 1)
	f := &fakeData{older: func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
		if symbol == "SLOW" {
			<-ctx.Done()
			ended <- ctx.Err()
			return series.Chart{Candles: testBars(5, testStart)}, nil
		}
		return series.Chart{Candles: testBars(3, testStart)}, nil
	}}
	o, woke := newTestOlder(t)
	o.ask(f, "SLOW", "1h", testStart.Unix(), 100)
	o.ask(f, "SLOW", "1h", testStart.Unix(), 100) // the same in flight: not asked again
	o.ask(f, "FAST", "1h", testStart.Unix(), 100)
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("the first flight ended by %v", err)
	}
	bars, _, err := takeNext(t, o, woke)
	if err != nil || len(bars) != 3 {
		t.Fatalf("%d bars, %v; want FAST's 3", len(bars), err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, _, ok := o.take(); ok {
		t.Error("the dropped page arrived")
	}
	if n := len(f.beforeCalls()); n != 2 {
		t.Errorf("%d requests, want 2", n)
	}
	// Another interval drops the flight as well.
	f.mu.Lock()
	f.older = func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
		if tf == "1h" {
			<-ctx.Done()
			ended <- ctx.Err()
		}
		return series.Chart{Candles: testBars(2, testStart)}, nil
	}
	f.mu.Unlock()
	o.ask(f, "FAST", "1h", testStart.Unix(), 100)
	o.ask(f, "FAST", "4h", testStart.Unix(), 100)
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("the 1h flight ended by %v", err)
	}
	if bars, _, _ := takeNext(t, o, woke); len(bars) != 2 {
		t.Errorf("%d bars", len(bars))
	}
}

func TestNoHistoryIsExhausted(t *testing.T) {
	o, woke := newTestOlder(t)
	o.ask(&fakeData{}, "KRAKEN:XBTUSD", "1h", testStart.Unix(), 100)
	bars, exhausted, err := takeNext(t, o, woke)
	if len(bars) != 0 || !exhausted || !errors.Is(err, ErrNoHistory) {
		t.Errorf("%d bars, exhausted %v, %v; want none, true and ErrNoHistory", len(bars), exhausted, err)
	}
}

func TestReachedIsExhausted(t *testing.T) {
	all := testBars(50, testStart)
	f := &fakeData{history: map[string][]series.Candle{"NEW": all}}
	o, woke := newTestOlder(t)
	o.ask(f, "NEW", "1h", all[49].Time, 100)
	bars, exhausted, err := takeNext(t, o, woke)
	if len(bars) != 49 || !exhausted || err != nil {
		t.Errorf("%d bars, exhausted %v, %v; want 49 and true", len(bars), exhausted, err)
	}
	// Each case on an olderBars of its own: one remembers that NEW ran out (TestAnExhaustedSymbolIsntAskedAgain).
	o, woke = newTestOlder(t)
	o.ask(f, "NEW", "1h", all[0].Time, 100)
	bars, exhausted, err = takeNext(t, o, woke)
	if len(bars) != 0 || !exhausted || err != nil {
		t.Errorf("before the first bar: %d bars, exhausted %v, %v", len(bars), exhausted, err)
	}
	// A full page isn't.
	o, woke = newTestOlder(t)
	o.ask(f, "NEW", "1h", all[49].Time, 10)
	if _, exhausted, _ = takeNext(t, o, woke); exhausted {
		t.Error("a full page is exhausted")
	}
}

func TestAnErrorArrivesOnce(t *testing.T) {
	boom := errors.New("Binance isn't answering")
	f := &fakeData{older: func(context.Context, string, string, int64, int) (series.Chart, error) {
		return series.Chart{}, boom
	}}
	o, woke := newTestOlder(t)
	o.ask(f, "BINANCE:BTCUSDT", "1h", testStart.Unix(), 100)
	if _, exhausted, err := takeNext(t, o, woke); !errors.Is(err, boom) || exhausted {
		t.Errorf("%v, exhausted %v; want the error and not exhausted: asking again may work", err, exhausted)
	}
	if _, _, ok := o.take(); ok {
		t.Error("the error arrived twice")
	}
}

// waitGoroutines waits until there are no more goroutines than n: the runtime's count, as the shell's tests
// have no leak checker.
func waitGoroutines(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > n {
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines, want %d at most", runtime.NumGoroutine(), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestStopEndsTheFlight(t *testing.T) {
	ended := make(chan error, 1)
	f := &fakeData{older: func(ctx context.Context, _, _ string, _ int64, _ int) (series.Chart, error) {
		<-ctx.Done()
		ended <- ctx.Err()
		return series.Chart{}, ctx.Err()
	}}
	before := runtime.NumGoroutine()
	o, _ := newTestOlder(t)
	o.ask(f, "BINANCE:BTCUSDT", "1h", testStart.Unix(), 100)
	if runtime.NumGoroutine() <= before {
		t.Fatal("no flight")
	}
	o.stop()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("the flight ended by %v", err)
	}
	waitGoroutines(t, before)
	if _, _, ok := o.take(); ok {
		t.Error("a page arrived after stop")
	}
}

// A page says which source it came from, so that a caller can refuse one from another source than its chart's.
func TestAPageSaysItsSource(t *testing.T) {
	f := &fakeData{provider: "Binance", history: map[string][]series.Candle{"BINANCE:BTCUSDT": testBars(50, testStart)}}
	o, woke := newTestOlder(t)
	o.ask(f, "BINANCE:BTCUSDT", "1h", testStart.Unix(), 10)
	if p, err := takePage(t, o, woke); err != nil || p.provider != "Binance" || len(p.bars) != 10 {
		t.Errorf("%+v, %v; want Binance's 10 bars", p, err)
	}
}

// frames is a caller that asks for the same page on every frame of 16 ms, for d of a fake clock, and takes
// each page that arrives. It returns how many requests reached Data.
func frames(t *testing.T, o *olderBars, woke chan struct{}, f *fakeData, clock *time.Time, d time.Duration, symbol string, end int64) int {
	t.Helper()
	for stop := clock.Add(d); clock.Before(stop); *clock = clock.Add(16 * time.Millisecond) {
		o.ask(f, symbol, "1h", end, 100)
		if o.load.Busy() {
			takePage(t, o, woke)
		}
	}
	return len(f.beforeCalls())
}

// A caller that asks again on every frame after an error makes a bounded number of requests: the same
// symbol and interval wait 2 s after an error, then 4, 8, up to a minute; a page that comes resets it.
func TestAskingEveryFrameAfterAnErrorBacksOff(t *testing.T) {
	boom := errors.New("Binance isn't answering")
	var fail atomic.Bool
	fail.Store(true)
	f := &fakeData{older: func(context.Context, string, string, int64, int) (series.Chart, error) {
		if fail.Load() {
			return series.Chart{}, boom
		}
		return series.Chart{Candles: testBars(100, testStart)}, nil
	}}
	clock := testStart
	o, woke := newTestOlder(t)
	o.now = func() time.Time { return clock }
	// Asked at 0 s, 2 s and 6 s (after 2 and 4 s) in 10 s of frames, then 14 s (8 s later), 30 s, 62 s, and a
	// minute apart from there.
	if n := frames(t, o, woke, f, &clock, 10*time.Second, "BINANCE:BTCUSDT", testStart.Unix()); n != 3 {
		t.Errorf("%d requests in 10 s of frames, want 3", n)
	}
	if n := frames(t, o, woke, f, &clock, 170*time.Second, "BINANCE:BTCUSDT", testStart.Unix()); n != 7 {
		t.Errorf("%d requests in 3 minutes of frames, want 7", n)
	}
	// Another symbol isn't held back.
	before := len(f.beforeCalls())
	o.ask(f, "BINANCE:ETHUSDT", "1h", testStart.Unix(), 100)
	takePage(t, o, woke)
	if n := len(f.beforeCalls()); n != before+1 {
		t.Errorf("another symbol: %d requests, want %d", n, before+1)
	}
	// A page resets the wait.
	fail.Store(false)
	clock = clock.Add(time.Minute)
	o.ask(f, "BINANCE:BTCUSDT", "1h", testStart.Unix(), 100)
	if _, err := takePage(t, o, woke); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	before = len(f.beforeCalls())
	if n := frames(t, o, woke, f, &clock, 10*time.Second, "BINANCE:BTCUSDT", testStart.Unix()-3600); n != before+3 {
		t.Errorf("after a page: %d requests in 10 s of frames, want 3", n-before)
	}
}

// A symbol that has run out is remembered: asking for bars before its first one asks nothing, while a
// later end still does.
func TestAnExhaustedSymbolIsntAskedAgain(t *testing.T) {
	all := testBars(50, testStart)
	f := &fakeData{history: map[string][]series.Candle{"NEW": all}}
	clock := testStart
	o, woke := newTestOlder(t)
	o.now = func() time.Time { return clock }
	o.ask(f, "NEW", "1h", all[49].Time, 100)
	if p, _ := takePage(t, o, woke); !p.exhausted {
		t.Fatal("not exhausted")
	}
	if n := frames(t, o, woke, f, &clock, 5*time.Second, "NEW", all[0].Time); n != 1 {
		t.Errorf("before the first bar: %d requests, want only the first", n)
	}
	o.ask(f, "NEW", "1h", all[30].Time, 100) // inside what came: no more than came
	if o.load.Busy() {
		t.Error("asked again inside an exhausted page")
	}
	o.ask(f, "NEW", "1h", all[49].Time+3600, 100) // a later end
	if !o.load.Busy() {
		t.Fatal("a later end wasn't asked")
	}
	takePage(t, o, woke)
	// A symbol without history is asked once.
	o.ask(f, "KRAKEN:XBTUSD", "1h", testStart.Unix(), 100)
	takePage(t, o, woke)
	before := len(f.beforeCalls())
	if n := frames(t, o, woke, f, &clock, 5*time.Second, "KRAKEN:XBTUSD", testStart.Unix()); n != before {
		t.Errorf("ErrNoHistory: %d more requests", n-before)
	}
}

// One page is 5,000 bars at most: 50,000 one-minute bars would be 50 requests to Binance.
func TestAPageIsCapped(t *testing.T) {
	f := &fakeData{history: map[string][]series.Candle{"A": testBars(10, testStart)}}
	o, woke := newTestOlder(t)
	o.ask(f, "A", "1m", testStart.Unix(), 50000)
	takePage(t, o, woke)
	if calls := f.beforeCalls(); len(calls) != 1 || calls[0].Limit != 5000 {
		t.Errorf("%+v, want one request for 5,000", calls)
	}
}
