package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// A hidden tab's shell stops its charts' feeds, and none is started while it is hidden.
func TestAHiddenTabStopsItsFeeds(t *testing.T) {
	ts := gridShell(t, fourCharts)
	feeds := ts.data.liveFeeds()
	if len(feeds) != 4 {
		t.Fatalf("%d feeds for four charts", len(feeds))
	}
	ts.SetHidden(true)
	for i, f := range feeds {
		if !f.stopped() {
			t.Errorf("feed %d runs on under a hidden tab", i)
		}
	}
	if !ts.Hidden() {
		t.Error("Hidden is false")
	}
	if got := len(ts.data.liveFeeds()); got != 4 {
		t.Errorf("%d feeds after hiding, want the four that were stopped", got)
	}
}

// A hidden tab asks for no frames: what its goroutines would wake the window for waits until it is shown,
// and then asks once.
func TestHiddenAsksForNoFrames(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.SetHidden(true)
	drainWakes(ts)
	ts.Pinch(1.1, 10, 10)
	ts.Toast("late", 0, 0)
	ts.IndicatorsChanged()
	time.Sleep(50 * time.Millisecond)
	if n := len(ts.data.woke); n != 0 {
		t.Fatalf("a hidden tab woke the window %d times", n)
	}
	ts.SetHidden(false)
	if n := len(ts.data.woke); n == 0 {
		t.Error("the shown tab didn't ask for the frame it had waited for")
	}
}

// Shown again, each chart keeps its view, starts a feed and loads its bars again, without the loading
// screen: its bars are stale by however long it was hidden.
func TestAShownTabReloadsWhatIsStale(t *testing.T) {
	ts := gridShell(t, fourCharts)
	before := len(ts.data.calls())
	ts.slots[1].chart.Pan(300)
	ts.w.Frame()
	view := rightBar(ts.slots[1].chart)
	ts.SetHidden(true)
	ts.SetHidden(false)
	ts.w.Frame()
	for i, sl := range ts.slots {
		if sl.loading {
			t.Errorf("chart %d shows the loading screen", i)
		}
	}
	feeds := ts.data.liveFeeds()
	if len(feeds) != 8 {
		t.Fatalf("%d feeds, want four new ones", len(feeds))
	}
	for i, f := range feeds[4:] {
		if f.stopped() {
			t.Errorf("new feed %d is stopped", i)
		}
	}
	waitFor(t, ts, "the four reloads", func() bool { return len(ts.data.calls()) >= before+4 && ts.queue.inFlight() == 0 })
	if got := len(ts.data.calls()) - before; got != 4 {
		t.Errorf("%d loads after showing, want one per chart", got)
	}
	ts.w.Frame()
	if got := rightBar(ts.slots[1].chart); got != view {
		t.Errorf("chart 1's view moved: its right bar is %v, was %v", got, view)
	}
	// Hiding and showing a tab that was never laid out since changes nothing more.
	ts.SetHidden(false)
	if got := len(ts.data.liveFeeds()); got != 8 {
		t.Errorf("showing a shown tab made %d feeds", got)
	}
}

// The charts of a tab that is shown again load their bars again through the window's queue: three at a time, the
// active one first, and each gets them.
func TestAShownTabsReloadsWaitTheirTurn(t *testing.T) {
	quiet(t)
	gate := make(chan struct{})
	var on atomic.Bool
	var running, most atomic.Int32
	var mu sync.Mutex
	var asked []string
	ts := openTestShellWith(t, strings.Replace(eightCharts("X:A"), `{"layout"`, `{"active":6,"layout"`, 1), &memPrefs{}, image.Pt(1600, 1000), 1, func(f *fakeData, _ *Config) {
		f.answer = func(ctx context.Context, sym, _ string, _ int) ([]series.Candle, bool, error) {
			bars := slices.Clone(openBars)
			if on.Load() {
				mu.Lock()
				asked = append(asked, sym)
				mu.Unlock()
				n := running.Add(1)
				defer running.Add(-1)
				for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
				}
				waitOn(ctx, gate)
				bars[0].Close = 123 // a bar that only the reload has so
			}
			return bars, false, nil
		}
	})
	waitForAll(t, ts)
	on.Store(true)
	ts.SetHidden(true)
	ts.SetHidden(false)
	someFrames(ts, 10)
	mu.Lock()
	first := slices.Clone(asked)
	mu.Unlock()
	if m := most.Load(); m > maxReloads || !slices.Contains(first, "X:A6") {
		t.Errorf("%d requests at once, the limit is %d; the first are for %v, the active chart has X:A6", m, maxReloads, first)
	}
	close(gate)
	waitFor(t, ts, "every chart's reload", func() bool {
		return !slices.ContainsFunc(ts.slots, func(sl *slot) bool { return sl.chart.Data().Bars[0].Close != 123 })
	})
	if m := most.Load(); m > maxReloads {
		t.Errorf("%d requests at once, the limit is %d", m, maxReloads)
	}
	if n := ts.queue.inFlight(); n != 0 || ts.queue.waitsAny() {
		t.Errorf("%d loads still count, others wait: %v", n, ts.queue.waitsAny())
	}
}

// A reload that waits its turn goes when its chart gets another symbol, or its tab is hidden again.
func TestAWaitingReloadGoesWithItsFeed(t *testing.T) {
	quiet(t)
	gate := make(chan struct{})
	var on atomic.Bool
	ts := openTestShellWith(t, eightCharts("X:A"), &memPrefs{}, image.Pt(1600, 1000), 1, func(f *fakeData, _ *Config) {
		f.answer = func(ctx context.Context, _, _ string, _ int) ([]series.Candle, bool, error) {
			if on.Load() {
				waitOn(ctx, gate)
			}
			return slices.Clone(openBars), false, nil
		}
	})
	waitForAll(t, ts)
	on.Store(true)
	before := len(ts.data.calls())
	ts.SetHidden(true)
	ts.SetHidden(false)
	someFrames(ts, 3)
	ts.within(ts.slots[7], func() { ts.setSymbol("X:NEW") })
	waitFor(t, ts, "the new symbol's load, beside the reloads", func() bool {
		return slices.ContainsFunc(ts.data.calls()[before:], func(c candleCall) bool { return c.Symbol == "X:NEW" })
	})
	if n := len(ts.data.calls()) - before; n != maxReloads+1 {
		t.Errorf("%d requests, want %d reloads and the new symbol's load", n, maxReloads)
	}
	close(gate)
	waitForAll(t, ts)
	someFrames(ts, 10)
	seen := map[string]int{}
	for _, c := range ts.data.calls()[before:] {
		seen[c.Symbol]++
	}
	if seen["X:A7"] != 0 || seen["X:NEW"] != 1 || seen["X:A6"] != 1 {
		t.Errorf("the requests were %v", seen)
	}
}

// A bar that closes while its chart's reload waits its turn keeps its close, also when the reload is answered
// with bars from before it closed, as the providers' short cache can.
func TestABarClosedWhileTheReloadWaitsKeepsItsClose(t *testing.T) {
	quiet(t)
	gate := make(chan struct{})
	var on atomic.Bool
	ts := openTestShellWith(t, eightCharts("X:A"), &memPrefs{}, image.Pt(1600, 1000), 1, func(f *fakeData, _ *Config) {
		f.answer = func(ctx context.Context, _, _ string, _ int) ([]series.Candle, bool, error) {
			bars := slices.Clone(openBars)
			if on.Load() {
				waitOn(ctx, gate)
				bars[0].Close = 123 // a bar that only the reload has so
			}
			return bars, false, nil
		}
	})
	waitForAll(t, ts)
	on.Store(true)
	ts.SetHidden(true)
	ts.SetHidden(false)
	someFrames(ts, 5)
	last, sl := openBars[len(openBars)-1], ts.slots[7]
	if !ts.queue.waitsReload(sl) {
		t.Fatal("the last chart's reload doesn't wait its turn")
	}
	f := ts.feedOf("X:A7")
	f.tick(moved(last, 777)) // the bar's last price
	someFrames(ts, 2)
	f.tick(afterLast(1, 300))
	someFrames(ts, 2)
	close(gate)
	waitFor(t, ts, "the last chart's reload", func() bool { return sl.chart.Data().Bars[0].Close == 123 })
	bars := sl.chart.Data().Bars
	if i := slices.IndexFunc(bars, func(b series.Candle) bool { return b.Time == last.Time }); i != len(bars)-2 || bars[i].Close != 777 {
		t.Errorf("the closed bar is at %d of %d and closes at %v, want 777", i, len(bars), bars[i].Close)
	}
}
