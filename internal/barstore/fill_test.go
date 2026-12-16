package barstore

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// fakeDaily is a background source with the weekdays of a symbol from its listing on, the last one forming.
type fakeDaily struct {
	id     string
	listed int64
	now    func() int64

	mu     sync.Mutex
	asked  [][3]any // symbol, from, to
	splits map[string][]int64
	fail   error
	block  chan struct{} // while set, Daily waits for it to close
	factor float64       // prices are divided by it: a split since the last answer
}

func (f *fakeDaily) ID() string { return f.id }

func (f *fakeDaily) Daily(ctx context.Context, symbol string, from, to int64) (DailyAnswer, error) {
	f.mu.Lock()
	f.asked = append(f.asked, [3]any{symbol, from, to})
	fail, block, factor, splits := f.fail, f.block, f.factor, f.splits[symbol]
	f.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return DailyAnswer{}, ctx.Err()
		}
	}
	if fail != nil {
		return DailyAnswer{}, fail
	}
	if factor == 0 {
		factor = 1
	}
	end := f.now()
	if to > 0 {
		end = to
	}
	var bars []series.Candle
	for _, c := range days(max(from, f.listed), end) {
		c.Open, c.High, c.Low, c.Close = c.Open/factor, c.High/factor, c.Low/factor, c.Close/factor
		bars = append(bars, c)
	}
	a := Answer{From: from, To: to, NoEnd: to == 0, Bars: bars, Fresh: series.Freshness{Kind: series.EndOfDay}}
	return DailyAnswer{Answer: a, Splits: slices.Clone(splits)}, nil
}

func (f *fakeDaily) calls() [][3]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// days is a bar for each weekday in [from, to), at UTC midnight, priced by its day.
func days(from, to int64) []series.Candle {
	var out []series.Candle
	for d := (from + 86399) / 86400 * 86400; d < to; d += 86400 {
		if wd := time.Unix(d, 0).UTC().Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		p := float64(100 + d/86400%1000)
		out = append(out, series.Candle{Time: d, Open: p, High: p + 2, Low: p - 1, Close: p + 1, Volume: 1000})
	}
	return out
}

func fillerAt(t *testing.T, now string, sources ...BackgroundSource) (*Filler, *Store) {
	t.Helper()
	s, clock := openAt(t, t.TempDir(), 0, now)
	f := NewFiller(s, sources)
	f.now = func() time.Time { return *clock }
	f.retry = 10 * time.Millisecond
	f.Start()
	t.Cleanup(f.Stop)
	return f, s
}

// waitFor waits up to five seconds for cond.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("%s didn't happen", what)
}

func storedBars(s *Store, k Key, from, to int64) []series.Candle {
	f, _ := s.Read(k, from, to)
	return f.Bars
}

func TestWantedSymbolsAreFilled(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("1980-12-12 00:00"), now: func() int64 { return now }}
	f, s := fillerAt(t, "2026-12-15 12:00", src)
	f.Want("AAPL", "chart")
	k := Key{"tiingo", "AAPL", "1D"}
	from := time.Unix(now, 0).AddDate(-30, 0, 0).Unix()
	want := days(from, at("2026-12-15 00:00")) // the 15th is forming: no later bar says it is closed
	waitFor(t, "30 years of AAPL", func() bool { return len(storedBars(s, k, from, now)) == len(want) })
	if got := storedBars(s, k, from, now); !slices.Equal(got, want) {
		t.Fatalf("%d bars stored, not the source's %d", len(got), len(want))
	}
	if n := len(want); n < 7000 {
		t.Fatalf("only %d days in 30 years", n)
	}
	if _, err := s.Read(Key{"binance", "AAPL", "1D"}, from, now); err != nil {
		t.Fatal(err)
	}
	if got := storedBars(s, Key{"massive", "AAPL", "1D"}, from, now); len(got) != 0 {
		t.Fatal("bars under another source")
	}

	// Wanted again when it is full: no new request for 30 years, at most one for the newest days.
	before := len(src.calls())
	f.Want("AAPL", "chart")
	time.Sleep(50 * time.Millisecond)
	for _, c := range src.calls()[before:] {
		if c[1].(int64) < at("2026-12-01 00:00") {
			t.Fatalf("asked again from %d", c[1])
		}
	}
}

func TestOnlyTheHolesAreAsked(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("2000-01-03 00:00"), now: func() int64 { return now }}
	s, clock := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	k := Key{"tiingo", "MSFT", "1D"}
	// What a chart's source stored already: 2000 to 2020.
	put(t, s, k, days(at("2000-01-03 00:00"), at("2020-01-01 00:00")))
	f := NewFiller(s, []BackgroundSource{src})
	f.now = func() time.Time { return *clock }
	f.Start()
	defer f.Stop()
	f.Want("MSFT", "watchlist")
	waitFor(t, "the fill", func() bool { return len(src.calls()) > 0 && len(f.Progress()) == 0 })
	for _, c := range src.calls() {
		from, to := c[1].(int64), c[2].(int64)
		if from < at("2019-12-01 00:00") && (to == 0 || to > at("2000-01-04 00:00")) {
			t.Fatalf("asked from %s to %d, which is stored", time.Unix(from, 0).UTC(), to)
		}
	}
}

func TestASplitInvalidatesTheSymbol(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("2010-01-04 00:00"), now: func() int64 { return now }}
	s, clock := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	k := Key{"tiingo", "NVDA", "1D"}
	put(t, s, k, days(at("2010-01-04 00:00"), at("2026-06-01 00:00")))
	// A 10:1 split on 10 June: everything before it is a tenth of what was stored.
	split := at("2026-06-10 00:00")
	src.factor = 10
	src.splits = map[string][]int64{"NVDA": {split}}
	f := NewFiller(s, []BackgroundSource{src})
	f.now = func() time.Time { return *clock }
	f.Start()
	defer f.Stop()
	f.Want("NVDA", "chart")
	from := time.Unix(now, 0).AddDate(-30, 0, 0).Unix()
	want := days(at("2010-01-04 00:00"), at("2026-12-15 00:00"))
	for i := range want {
		c := &want[i]
		c.Open, c.High, c.Low, c.Close = c.Open/10, c.High/10, c.Low/10, c.Close/10
	}
	waitFor(t, "the history fetched again", func() bool { return slices.Equal(storedBars(s, k, from, now), want) })
	calls := src.calls()
	if len(calls) != 2 || calls[1][1].(int64) > at("2010-01-04 00:00") {
		t.Fatalf("asked %v: want the holes, then the whole history after the split", calls)
	}
}

func TestProgressIsReported(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("1990-01-01 00:00"), now: func() int64 { return now }, block: make(chan struct{})}
	f, _ := fillerAt(t, "2026-12-15 12:00", src)
	f.Want("AAPL", "chart")
	waitFor(t, "the request", func() bool { return len(src.calls()) == 1 })
	p := f.Progress()
	if len(p) != 1 || p[0].Symbol != "AAPL" || p[0].Source != "tiingo" || p[0].Done != 0 ||
		p[0].From > at("1997-01-01 00:00") || p[0].To < at("2026-12-14 00:00") {
		t.Fatalf("progress %+v", p)
	}
	close(src.block)
	waitFor(t, "the fill to end", func() bool { return len(f.Progress()) == 0 })
}

func TestFillNeverDelaysAChart(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("1990-01-01 00:00"), now: func() int64 { return now }, block: make(chan struct{})}
	defer close(src.block)
	f, s := fillerAt(t, "2026-12-15 12:00", src)
	f.Want("AAPL", "chart")
	waitFor(t, "the request", func() bool { return len(src.calls()) == 1 })
	// The fill waits for its source: a chart's read and keep of the same symbol go at once.
	done := make(chan error, 1)
	go func() {
		k := Key{"tiingo", "AAPL", "1D"}
		if _, err := s.Read(k, at("2026-01-01 00:00"), now); err != nil {
			done <- err
			return
		}
		done <- keep(s, k, days(at("2026-11-02 00:00"), at("2026-11-07 00:00")), live)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a chart waited for the fill")
	}
	for range 1000 {
		f.Want("MSFT", "screener") // never blocks
	}
}

func TestAChartGoesBeforeAScreener(t *testing.T) {
	chartBeforeScreener(t, nil)
}

// A fill whose keep fails (Windows: a virus scanner has the new file open, so it can't be renamed) is tried
// again later: the source is asked more than once for it, and the others still go in their order.
func TestAChartGoesBeforeAScreenerAfterAFailedKeep(t *testing.T) {
	chartBeforeScreener(t, func(s *Store) { s.disk = &renameFailsOnce{disk: s.disk} })
}

func chartBeforeScreener(t *testing.T, change func(*Store)) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("2020-01-01 00:00"), now: func() int64 { return now }, block: make(chan struct{})}
	f, s := fillerAt(t, "2026-12-15 12:00", src)
	if change != nil {
		change(s)
	}
	f.Want("FIRST", "backtest")
	waitFor(t, "the first request", func() bool { return len(src.calls()) == 1 })
	f.Want("SCREENED", "screener")
	f.Want("BACKTESTED", "backtest")
	f.Want("CHARTED", "chart")
	f.Want("WATCHED", "watchlist")
	close(src.block)
	// Each symbol's first request, in order: a failed fill is asked for again, so there can be more than five.
	var order []string
	waitFor(t, "all five", func() bool {
		order = order[:0]
		for _, c := range src.calls() {
			if sym := c[0].(string); !slices.Contains(order, sym) {
				order = append(order, sym)
			}
		}
		return len(order) == 5
	})
	if want := []string{"FIRST", "CHARTED", "WATCHED", "BACKTESTED", "SCREENED"}; !slices.Equal(order, want) {
		t.Fatalf("filled %v, want %v", order, want)
	}
}

// renameFailsOnce is a disk whose first rename fails.
type renameFailsOnce struct {
	disk
	done atomic.Bool
}

func (d *renameFailsOnce) rename(from, to string) error {
	if d.done.CompareAndSwap(false, true) {
		return errors.New("the file is in use by another process")
	}
	return d.disk.rename(from, to)
}

func TestAFailedFillIsTriedLater(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("2020-01-01 00:00"), now: func() int64 { return now }, fail: errors.New("over the hour's budget")}
	f, s := fillerAt(t, "2026-12-15 12:00", src)
	f.Want("AAPL", "chart")
	waitFor(t, "a few tries", func() bool { return len(src.calls()) >= 2 })
	src.mu.Lock()
	src.fail = nil
	src.mu.Unlock()
	k := Key{"tiingo", "AAPL", "1D"}
	waitFor(t, "the fill", func() bool { return len(storedBars(s, k, at("2020-01-01 00:00"), now)) > 0 })
	// Tries were spaced out, not a spin.
	if n := len(src.calls()); n > 100 {
		t.Fatalf("%d tries", n)
	}
}

func TestWithoutTheLockTheFillStops(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("2020-01-01 00:00"), now: func() int64 { return now }}
	s, clock := openAt(t, t.TempDir(), 0, "2026-12-15 12:00")
	s.mayWrite = func() bool { return false }
	f := NewFiller(s, []BackgroundSource{src})
	f.now = func() time.Time { return *clock }
	f.retry = time.Millisecond
	f.Start()
	defer f.Stop()
	f.Want("AAPL", "chart")
	// Nothing could be kept, so the source's budget isn't spent.
	time.Sleep(50 * time.Millisecond)
	if n := len(src.calls()); n != 0 {
		t.Fatalf("asked %d times without the lock", n)
	}
}

// The queue keeps to maxQueue symbols, and a screener's go first when it is full.
func TestTheQueueIsCapped(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("2020-01-01 00:00"), now: func() int64 { return now }, block: make(chan struct{})}
	f, _ := fillerAt(t, "2026-12-15 12:00", src)
	for i := range maxQueue + 50 {
		f.Want(fmt.Sprintf("S%03d", i), "screener")
	}
	f.Want("AAPL", "chart")
	f.mu.Lock()
	n := len(f.queue)
	chart := slices.ContainsFunc(f.queue, func(w *wanted) bool { return w.symbol == "AAPL" })
	f.mu.Unlock()
	if n > maxQueue || !chart {
		t.Fatalf("%d queued, the chart's symbol among them: %v", n, chart)
	}
	close(src.block)
}

// A symbol its source doesn't know is asked for once, and one that keeps failing is let go.
func TestAnUnknownOrFailingSymbolIsDropped(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &fakeDaily{id: "tiingo", listed: at("2020-01-01 00:00"), now: func() int64 { return now },
		fail: fmt.Errorf("Tiingo: %w", ErrUnknownSymbol)}
	f, _ := fillerAt(t, "2026-12-15 12:00", src)
	f.Want("NOPE", "chart")
	waitFor(t, "the ask", func() bool { return len(src.calls()) >= 1 })
	time.Sleep(100 * time.Millisecond)
	f.Want("NOPE", "chart")
	time.Sleep(100 * time.Millisecond)
	if n := len(src.calls()); n != 1 {
		t.Fatalf("an unknown symbol was asked %d times", n)
	}
	src.mu.Lock()
	src.fail = errors.New("a 500")
	src.mu.Unlock()
	f.Want("FLAKY", "chart")
	waitFor(t, "the tries", func() bool { return len(src.calls()) >= 1+maxFailures })
	time.Sleep(300 * time.Millisecond)
	if n := len(src.calls()); n != 1+maxFailures {
		t.Fatalf("a failing symbol was asked %d times, want %d", n-1, maxFailures)
	}
}

// budgeted is a fake source that has room for the screener's symbols only while room is true.
type budgeted struct {
	*fakeDaily
	room bool
}

func (b *budgeted) Room(symbol, reason string) bool {
	return b.room || reason == "chart" || reason == "watchlist"
}

// A source's budget kept for charts isn't spent on the screener's or backtests' symbols.
func TestTheScreenerLeavesRoomInTheBudget(t *testing.T) {
	now := at("2026-12-15 12:00")
	src := &budgeted{fakeDaily: &fakeDaily{id: "tiingo", listed: at("2020-01-01 00:00"), now: func() int64 { return now }}}
	f, _ := fillerAt(t, "2026-12-15 12:00", src)
	f.Want("SCR", "screener")
	f.Want("BT", "backtest")
	time.Sleep(100 * time.Millisecond)
	if n := len(src.calls()); n != 0 {
		t.Fatalf("asked %d times for the screener's and backtests' symbols without room", n)
	}
	f.Want("AAPL", "chart")
	waitFor(t, "the chart's symbol", func() bool { return len(src.calls()) == 1 })
}
