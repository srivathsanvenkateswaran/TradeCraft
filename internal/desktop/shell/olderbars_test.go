package shell

import (
	"context"
	"errors"
	"runtime"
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
	o.ask(f, "NEW", "1h", all[0].Time, 100)
	bars, exhausted, err = takeNext(t, o, woke)
	if len(bars) != 0 || !exhausted || err != nil {
		t.Errorf("before the first bar: %d bars, exhausted %v, %v", len(bars), exhausted, err)
	}
	// A full page isn't.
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
