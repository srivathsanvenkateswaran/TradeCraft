package shell

import (
	"context"
	"fmt"
	"image"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
)

// Reloads, refreshes and pages that are under way while live bars, a hidden tab or the load queue change what
// they were asked for.

// someFrames lays out n frames with a moment between them, for what answers on other goroutines.
func someFrames(ts *testShell, n int) {
	for range n {
		ts.w.Frame()
		time.Sleep(3 * time.Millisecond)
	}
}

// barsBefore is up to n of bars that open before end.
func barsBefore(bars []series.Candle, end int64, n int) []series.Candle {
	i := 0
	for i < len(bars) && bars[i].Time < end {
		i++
	}
	return slices.Clone(bars[max(0, i-n):i])
}

// missingHours is how many hourly bars aren't there between the first and the last of bars.
func missingHours(bars []series.Candle) int {
	n := 0
	for i := 1; i < len(bars); i++ {
		n += int((bars[i].Time-bars[i-1].Time)/3600) - 1
	}
	return n
}

// closeAt is the close of the bar that opened at t.
func closeAt(t *testing.T, bars []series.Candle, at int64) float64 {
	t.Helper()
	for _, b := range bars {
		if b.Time == at {
			return b.Close
		}
	}
	t.Fatalf("no bar at %d", at)
	return 0
}

// waitOn waits until ch is closed or the request's context ends.
func waitOn(ctx context.Context, ch <-chan struct{}) {
	select {
	case <-ch:
	case <-ctx.Done():
	}
}

// pagingShell is a shell whose compare X:B has the last 210 to 10 bars before the end of openBars and waits for
// a page of older ones, which comes when gate is closed. A later load of X:B brings the last 200 bars.
func pagingShell(t *testing.T, gate chan struct{}, reached bool) *testShell {
	t.Helper()
	quiet(t)
	var loads atomic.Int32
	ts := openTestShellWith(t, oneCompare, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = func(_ context.Context, sym, _ string, _ int) ([]series.Candle, bool, error) {
			if sym != "X:B" {
				return slices.Clone(openBars), false, nil
			}
			if loads.Add(1) == 1 {
				return slices.Clone(openBars[290:490]), false, nil
			}
			return slices.Clone(openBars[300:]), false, nil
		}
		f.older = func(ctx context.Context, sym, tf string, end int64, n int) (series.Chart, error) {
			waitOn(ctx, gate)
			return series.Chart{Symbol: sym, Tf: tf, Provider: "Test", Candles: barsBefore(openBars, end, n), Reached: reached}, ctx.Err()
		}
	})
	for end := time.Now().Add(5 * time.Second); ts.compare.paging == nil; {
		if time.Now().After(end) {
			t.Fatal("the compare didn't ask for older bars")
		}
		someFrames(ts, 1)
	}
	return ts
}

// A compare's refresh brings bars that start later than the old ones, while a page that ends at the old first
// bar is on its way: no bars are missing between the two afterwards.
func TestARefreshDropsThePageOnItsWay(t *testing.T) {
	gate := make(chan struct{})
	ts := pagingShell(t, gate, false)
	ts.SetHidden(true)
	ts.SetHidden(false)
	someFrames(ts, 20) // the refresh lands, the page doesn't
	close(gate)
	waitCompares(t, ts)
	if b := compareOf(t, ts, "X:B").Bars; missingHours(b) != 0 || len(b) != len(openBars) {
		t.Errorf("the compare has %d bars with %d missing inside, want %d and none", len(b), missingHours(b), len(openBars))
	}
}

// A page that doesn't end where the compare's bars start isn't joined, and what it said of the source's first
// bar doesn't keep the bars that were dropped with it from being asked for again.
func TestAPageThatDoesntReachTheBarsIsDropped(t *testing.T) {
	gate := make(chan struct{})
	ts := pagingShell(t, gate, true)
	it := ts.compare.item("X:B")
	it.bars, it.given = slices.Clone(it.bars[10:]), nil
	close(gate)
	waitCompares(t, ts)
	b := compareOf(t, ts, "X:B").Bars
	if missingHours(b) != 0 || len(b) == 0 || b[0].Time != openBars[0].Time {
		t.Errorf("the compare has %d bars with %d missing inside", len(b), missingHours(b))
	}
}

// staleShell is oneCompare's shell, hidden and shown again, whose refreshes of the chart and the compare have
// taken their bars, next for the answer when it isn't nil, and bring them when gate is closed.
func staleShell(t *testing.T, next []series.Candle) (ts *testShell, gate chan struct{}) {
	t.Helper()
	quiet(t)
	gate = make(chan struct{})
	var on atomic.Bool
	ts = openTestShellWith(t, oneCompare, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = func(ctx context.Context, _, _ string, _ int) ([]series.Candle, bool, error) {
			if !on.Load() {
				return slices.Clone(openBars), false, nil
			}
			waitOn(ctx, gate)
			if next != nil {
				return slices.Clone(next), false, nil
			}
			return slices.Clone(openBars), false, nil
		}
	})
	waitCompares(t, ts)
	on.Store(true)
	ts.SetHidden(true)
	ts.SetHidden(false)
	someFrames(ts, 5)
	return ts, gate
}

// rawOf is the bars of the chart, X:A, or of the compare, X:B.
func (ts *testShell) rawOf(t *testing.T, sym string) []series.Candle {
	t.Helper()
	if sym == "X:A" {
		return ts.chart.Data().Bars
	}
	return compareOf(t, ts, sym).Bars
}

// afterLast is the bar n hours after the last of openBars.
func afterLast(n int, close float64) series.Candle {
	b := openBars[len(openBars)-1]
	b.Time += int64(n) * 3600
	b.Open, b.High, b.Low, b.Close = close, close, close, close
	return b
}

// A bar's last message comes while a reload is under way, whose bars are from before it: the bar keeps the close
// of that message, on the chart and on a compare.
func TestABarThatClosesDuringAReloadKeepsItsClose(t *testing.T) {
	last := openBars[len(openBars)-1]
	for _, sym := range []string{"X:A", "X:B"} {
		for _, tc := range []struct {
			name string
			send func(f *fakeFeed)
		}{
			{"socket", func(f *fakeFeed) { f.tick(moved(last, 777)) }},
			{"poll", func(f *fakeFeed) {
				f.out(live.Update{Bars: []series.Candle{openBars[len(openBars)-2], moved(last, 777)}, State: live.Streaming, Poll: true})
			}},
		} {
			t.Run(sym+" "+tc.name, func(t *testing.T) {
				ts, gate := staleShell(t, nil)
				f := ts.feedOf(sym)
				tc.send(f)
				someFrames(ts, 2)
				if c := closeAt(t, ts.rawOf(t, sym), last.Time); c != 777 {
					t.Errorf("while the reload is under way the bar is at %v, want the feed's 777", c)
				}
				f.tick(afterLast(1, 300))
				someFrames(ts, 2)
				close(gate)
				waitCompares(t, ts)
				someFrames(ts, 10)
				f.tick(afterLast(1, 301))
				someFrames(ts, 3)
				bars := ts.rawOf(t, sym)
				if c := closeAt(t, bars, last.Time); c != 777 {
					t.Errorf("the closed bar is at %v, its last message said 777", c)
				}
				if c := closeAt(t, bars, last.Time+3600); c != 301 || len(bars) != len(openBars)+1 {
					t.Errorf("%d bars, the last at %v; want %d and 301", len(bars), c, len(openBars)+1)
				}
			})
		}
	}
}

// The reload's bars are newer than the last message of a bar that has closed since: its close is the reload's.
func TestAReloadNewerThanTheFeedKeepsItsBars(t *testing.T) {
	last := openBars[len(openBars)-1]
	next := append(slices.Clone(openBars), afterLast(1, 300))
	next[len(next)-2].Close = 888
	for _, sym := range []string{"X:A", "X:B"} {
		ts, gate := staleShell(t, next)
		ts.feedOf(sym).tick(moved(last, 777))
		someFrames(ts, 2)
		close(gate)
		waitCompares(t, ts)
		someFrames(ts, 10)
		bars := ts.rawOf(t, sym)
		if c := closeAt(t, bars, last.Time); c != 888 || len(bars) != len(next) {
			t.Errorf("%s: the closed bar of %d is at %v, want the reload's 888", sym, len(bars), c)
		}
	}
}

// Bars that come after a gap wait for the refresh that the gap asks for, and go on the bars it brings.
func TestWhatComesAfterACompareGapIsKept(t *testing.T) {
	quiet(t)
	gate := make(chan struct{})
	var on atomic.Bool
	ts := openTestShellWith(t, oneCompare, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = func(ctx context.Context, _, _ string, _ int) ([]series.Candle, bool, error) {
			bars := slices.Clone(openBars)
			if on.Load() {
				waitOn(ctx, gate)
				bars = append(bars, afterLast(1, 201), afterLast(2, 202), afterLast(3, 203))
			}
			return bars, false, nil
		}
	})
	waitCompares(t, ts)
	on.Store(true)
	f := ts.feedOf("X:B")
	f.tick(afterLast(3, 333)) // two bars are missing before it: the refresh's answer has it half done
	someFrames(ts, 2)
	f.tick(afterLast(4, 444))
	someFrames(ts, 2)
	close(gate)
	waitCompares(t, ts)
	someFrames(ts, 5)
	bars := compareOf(t, ts, "X:B").Bars
	end := openBars[len(openBars)-1].Time
	if missingHours(bars) != 0 || len(bars) != len(openBars)+4 || closeAt(t, bars, end+3*3600) != 333 || closeAt(t, bars, end+4*3600) != 444 {
		t.Errorf("%d bars with %d missing, the last %v", len(bars), missingHours(bars), bars[max(0, len(bars)-4):])
	}
}

// What is kept for a reload that takes long has one update per bar, however many polls and ticks came.
func TestWhatWaitsForAReloadStaysSmall(t *testing.T) {
	ts, gate := staleShell(t, nil)
	defer close(gate)
	n := len(openBars)
	for i := range 200 {
		for _, sym := range []string{"X:A", "X:B"} {
			poll := append(slices.Clone(openBars[n-4:n-1]), moved(openBars[n-1], float64(500+i)))
			ts.feedOf(sym).out(live.Update{Bars: poll, State: live.Polling, Poll: true})
		}
		if i%10 == 0 {
			ts.w.Frame()
		}
	}
	ts.w.Frame()
	for i := range 200 {
		for _, sym := range []string{"X:A", "X:B"} {
			ts.feedOf(sym).tick(moved(openBars[n-1], float64(900+i)))
		}
		ts.w.Frame()
	}
	if a, b := len(ts.live.during), len(ts.compare.item("X:B").during); a != 2 || b != 2 {
		t.Errorf("the chart keeps %d updates and the compare %d, want the last poll and the last tick", a, b)
	}
}

// A replay that starts while a reload is under way shows nothing after its moment, whatever the feed and the
// reload bring, and the chart is live again after it with the right closes.
func TestAReplayDuringAReloadShowsNothingLater(t *testing.T) {
	ts, gate := staleShell(t, nil)
	last := openBars[len(openBars)-1]
	f := ts.feedOf("X:A")
	f.tick(moved(last, 777))
	someFrames(ts, 2)
	ts.startReplay()
	at := openBars[400].Time + 3600
	ts.replayFrom(at, 0)
	for i := range 12 {
		if i == 4 {
			f.tick(afterLast(1, 300))
		}
		if i == 8 {
			close(gate)
		}
		someFrames(ts, 1)
		if end, ok := ts.cutOf(0); !ok || end > openBars[400].Time {
			t.Fatalf("frame %d: the chart shows bars up to %d (cut %v), the moment's last bar is %d", i, end, ok, openBars[400].Time)
		}
	}
	ts.stopReplay()
	waitCompares(t, ts)
	ts.feedOf("X:A").tick(moved(last, 778))
	someFrames(ts, 3)
	if c := closeAt(t, ts.chart.Data().Bars, last.Time); c != 778 {
		t.Errorf("after the replay the last bar is at %v", c)
	}
}

func eightCharts(sym string) string {
	var p []string
	for i := range 8 {
		p = append(p, fmt.Sprintf(`{"symbol":"%s%d","tf":"1h"}`, sym, i))
	}
	return `{"layout":"8c","panes":[` + strings.Join(p, ",") + `]}`
}

// A hidden tab of eight charts gets other symbols: shown again, four load and four wait. Those that wait start
// no feed and no request of their own, and never show a price of the symbol they left.
func TestAChartInTheQueueStartsNoFeedWhenItsTabIsShown(t *testing.T) {
	quiet(t)
	gate := make(chan struct{})
	var on atomic.Bool
	var running, most atomic.Int32
	ts := openTestShellWith(t, eightCharts("X:A"), &memPrefs{}, image.Pt(1600, 1000), 1, func(f *fakeData, _ *Config) {
		f.answer = func(ctx context.Context, _, _ string, _ int) ([]series.Candle, bool, error) {
			if on.Load() {
				n := running.Add(1)
				defer running.Add(-1)
				for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
				}
				waitOn(ctx, gate)
			}
			return slices.Clone(openBars), false, nil
		}
	})
	waitForAll(t, ts)
	on.Store(true)
	ts.SetHidden(true)
	n := len(ts.data.liveFeeds())
	ts.queue.hold()
	for i, sl := range ts.slots {
		ts.within(sl, func() { ts.setSymbol(fmt.Sprintf("X:N%d", i)) })
	}
	ts.queue.release(ts.Shell)
	ts.SetHidden(false)
	someFrames(ts, 6)
	for _, f := range ts.data.liveFeeds()[n:] {
		if strings.HasPrefix(f.symbol, "X:A") {
			t.Errorf("a feed started for %s, which its chart has left", f.symbol)
		}
	}
	if m := most.Load(); m > maxLoads {
		t.Errorf("%d requests at once, the limit is %d", m, maxLoads)
	}
	close(gate)
	waitForAll(t, ts)
	for i, sl := range ts.slots {
		want := fmt.Sprintf("X:N%d", i)
		if f := ts.feedOf(want); sl.chart.Data().Symbol != want || f == nil || f.stopped() {
			t.Errorf("chart %d shows %s and the feed of %s is %v", i, sl.chart.Data().Symbol, want, f)
		}
	}
}

// What is asked of a chart while its load waits in the queue is done on the load's bars, not on those of the
// symbol it leaves: Go to under date range sync, and the time zone.
func TestAChartInTheQueueWaitsForItsLoad(t *testing.T) {
	quiet(t)
	gate := make(chan struct{})
	var on atomic.Bool
	ts := openTestShellWith(t, eightCharts("X:A"), &memPrefs{}, image.Pt(1600, 1000), 1, func(f *fakeData, c *Config) {
		c.Now = func() time.Time { return testStart.In(time.FixedZone("", 19800)) }
		f.answer = func(ctx context.Context, _, _ string, _ int) ([]series.Candle, bool, error) {
			if on.Load() {
				waitOn(ctx, gate)
			}
			return slices.Clone(openBars), false, nil
		}
	})
	waitForAll(t, ts)
	ts.setSyncFlag("dateRange", true)
	ts.w.Frame()
	on.Store(true)
	ts.setSymbolEverywhere("X:NEW")
	ts.w.Frame()
	// Every other chart gets the other time zone: among them are some whose load is under way and some in the queue.
	utc := !ts.shown.UTC
	for i, sl := range ts.slots {
		if i%2 == 0 {
			ts.within(sl, func() { ts.setUTC(utc) })
		}
	}
	ts.w.Frame()
	at := openBars[50].Time
	ts.goToCharts(goToWait{from: at})
	someFrames(ts, 3)
	close(gate)
	waitForAll(t, ts)
	someFrames(ts, 5)
	for i, sl := range ts.slots {
		if a, b, _ := sl.chart.VisibleSpan(); a > at || at > b {
			t.Errorf("chart %d shows %d to %d, without the date asked for, %d", i, a, b, at)
		}
		want := int64(19800)
		if utc == (i%2 == 0) {
			want = 0 // it shows UTC
		}
		if got := sl.chart.Data().Shift; got != want {
			t.Errorf("chart %d's times are moved by %d, want %d", i, got, want)
		}
	}
}

// A page of a replay's older bars that arrives together with a load of another interval isn't shown as that
// interval's bars.
func TestAReplayPageOfTheIntervalLeftIsDropped(t *testing.T) {
	long := testBars(8000, testStart.Add(-30*time.Minute))
	var fourHours []series.Candle
	for _, b := range long {
		if b.Time%(4*3600) == 0 {
			fourHours = append(fourHours, b)
		}
	}
	of := func(tf string) []series.Candle {
		if tf == "4h" {
			return fourHours
		}
		return long
	}
	page, load := make(chan struct{}), make(chan struct{})
	ts := replayShell(t, `{"panes":[{"symbol":"X:A","tf":"1h"}]}`, func(f *fakeData) {
		f.answer = func(ctx context.Context, _, tf string, _ int) ([]series.Candle, bool, error) {
			if tf == "4h" {
				waitOn(ctx, load)
			}
			b := of(tf)
			return slices.Clone(b[max(0, len(b)-3000):]), false, nil
		}
		f.older = func(ctx context.Context, sym, tf string, end int64, n int) (series.Chart, error) {
			if tf == "1h" {
				waitOn(ctx, page)
			}
			return series.Chart{Symbol: sym, Tf: tf, Provider: "Test", Candles: barsBefore(of(tf), end, n)}, ctx.Err()
		}
	})
	ts.startReplay()
	ts.replayFrom(long[2000].Time, 0)
	someFrames(ts, 5)
	if ts.slots[0].replay.ask.kind != windowPage {
		t.Fatal("the replay asks for no window")
	}
	ts.setTf("4h")
	ts.w.Frame()
	close(load)
	close(page)
	time.Sleep(50 * time.Millisecond) // both are there for the next frame
	for range 40 {
		someFrames(ts, 1)
		d := ts.slots[0].chart.Data()
		for i := 1; d.Tf == "4h" && i < len(d.Bars); i++ {
			if d.Bars[i].Time-d.Bars[i-1].Time < 4*3600 {
				t.Fatalf("the 4h chart has bars an hour apart")
			}
		}
	}
}

// The link keeps what each colour was told last for the tabs that come later, but not the shell that told it.
func TestTheLinkKeepsNoClosedShell(t *testing.T) {
	ts := openTestShell(t, oneCompare, &memPrefs{}, image.Pt(1280, 800), 1)
	quiet(t)
	link := NewLink()
	shared := OpenSharedPrefs(&memPrefs{})
	defer shared.Close()
	shared.Change(func(p *Prefs) bool {
		p.Links = map[string]LinkPrefs{"Red": {Symbol: true, Interval: true}}
		return true
	})
	open := func() *Shell {
		return New(Config{State: ts.store, Data: &fakeData{bars: openBars}, SharedPrefs: shared, GOOS: "darwin", noHistory: true,
			Link: link, LinkColor: "Red", Now: func() time.Time { return testStart }})
	}
	hidden := open() // its inbox has the events until it is shown
	defer hidden.Close()
	hidden.SetHidden(true)
	freed := make(chan struct{})
	func() {
		sh := open()
		big := new([1 << 20]byte) // reachable from the shell alone
		sh.barHooks = append(sh.barHooks, func() { _ = big[0] })
		runtime.SetFinalizer(big, func(*[1 << 20]byte) { close(freed) })
		sh.syncSymbol("X:Q")
		sh.syncInterval("4h")
		sh.Close()
	}()
	for range 200 {
		runtime.GC()
		select {
		case <-freed:
			later := open()
			defer later.Close()
			if e := later.link.inbox[linkSymbol]; e == nil || e.Symbol != "X:Q" {
				t.Errorf("a tab that comes later is told %+v", e)
			}
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Error("the closed tab's shell is still reachable")
}
