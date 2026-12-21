package shell

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
)

// olderFrom is a CandlesBefore that serves each interval's bars of m, as fakeData's history does for one.
// gate, when set, is waited on by each call for a newer page than the first.
func olderFrom(m map[string][]series.Candle) func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
	return func(_ context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
		bars, ok := m[tf]
		if !ok {
			return series.Chart{}, ErrNoHistory
		}
		i, _ := slices.BinarySearchFunc(bars, end, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
		n := min(limit, i)
		return series.Chart{Symbol: symbol, Tf: tf, Provider: "Test", Candles: slices.Clone(bars[i-n : i]), Reached: n == i}, nil
	}
}

// deep is 6,000 hourly bars that end where openBars do; a load has the last 3,000 of them.
var deep = testBars(6000, testStart.Add(-30*time.Minute))

// deepShell is a shell on one hourly chart whose load brought the last 3,000 of deep, and whose source has
// all of them before any time.
func deepShell(t *testing.T, older func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error)) *testShell {
	return replayShell(t, oneHourly, func(f *fakeData) {
		f.tfBars["1h"] = deep[3000:]
		if older == nil {
			older = olderFrom(map[string][]series.Candle{"1h": deep})
		}
		f.older = older
	})
}

// forward steps the replay once and lays out the frames until it shows.
func (ts *testShell) forward(t *testing.T) {
	t.Helper()
	ts.stepForward()
	waitReplay(t, ts)
}

func TestAStartInsideTheBarsNeedsNoPage(t *testing.T) {
	ts := deepShell(t, nil)
	ts.startAt(0, 1000)
	waitReplay(t, ts)
	if calls := ts.data.beforeCalls(); len(calls) != 0 {
		t.Errorf("a start among the bars asked for %v", calls)
	}
	if end, ok := ts.cutOf(0); !ok || end != deep[4000].Time {
		t.Errorf("the cut is at %d %v", end, ok)
	}
}

func TestAStartBeforeTheBarsLoadsAWindow(t *testing.T) {
	ts := deepShell(t, nil)
	at := replay.End(deep[1000].Time, "1h")
	ts.replayFrom(at, 0)
	waitReplay(t, ts)
	calls := ts.data.beforeCalls()
	want := beforeCall{"BINANCE:BTCUSDT", "1h", at + replayPage*3600, replayContext + replayPage}
	if len(calls) == 0 || calls[0] != want {
		t.Fatalf("the window asked for %v, want %v first", calls, want)
	}
	if end, ok := ts.cutOf(0); !ok || end != deep[1000].Time {
		t.Errorf("the cut is at %d %v, want %d", end, ok, deep[1000].Time)
	}
	bars := ts.slots[0].chart.Data().Bars
	// The window's bars before the start and the start's are replayContext.
	if bars[0].Time != deep[1001-replayContext].Time || !ts.slots[0].replay.window {
		t.Errorf("the window starts at %v", time.Unix(bars[0].Time, 0).UTC())
	}
}

func TestReplayWaitsForTheNextPage(t *testing.T) {
	gate := make(chan struct{})
	serve := olderFrom(map[string][]series.Candle{"1h": deep})
	calls := 0
	ts := deepShell(t, func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
		calls++
		if calls > 1 {
			select {
			case <-gate:
			case <-ctx.Done():
				return series.Chart{}, ctx.Err()
			}
		}
		return serve(ctx, symbol, tf, end, limit)
	})
	// The window's last bar is deep[1000+replayPage]. Steps up to it ask for the next page, which waits.
	last := 1000 + replayPage
	ts.replayFrom(replay.End(deep[1000].Time, "1h"), 0)
	waitReplay(t, ts)
	ts.stepTill(t, deep[last].Time)
	if ts.slots[0].replay.ask.kind != newerPage {
		t.Fatalf("the next page isn't asked for at the window's end: %+v", ts.slots[0].replay.ask)
	}
	at := ts.rp.sess.At
	ts.togglePlay()
	ts.w.Frame()
	ts.w.Advance(3 * time.Second)
	if ts.rp.sess.At != at || !ts.rp.sess.Playing || !ts.rp.waiting {
		t.Errorf("without the page the replay went on to %d (playing %v, waiting %v)", ts.rp.sess.At, ts.rp.sess.Playing, ts.rp.waiting)
	}
	close(gate)
	deadline := time.Now().Add(5 * time.Second)
	for ts.rp.sess.At == at && time.Now().Before(deadline) {
		ts.w.Advance(time.Second)
		select {
		case <-ts.data.woke:
		case <-time.After(10 * time.Millisecond):
		}
	}
	if ts.rp.sess.At <= at {
		t.Error("the page came and the replay didn't go on")
	}
}

func TestPagesJoinAsTheReplayGoes(t *testing.T) {
	ts := deepShell(t, nil)
	ts.replayFrom(replay.End(deep[1000].Time, "1h"), 0)
	waitReplay(t, ts)
	for range 2*replayPage + 100 {
		ts.forward(t)
	}
	if end, _ := ts.cutOf(0); end != deep[1000+2*replayPage+100].Time {
		t.Errorf("the cut is at %v", time.Unix(end, 0).UTC())
	}
	bars := ts.slots[0].chart.Data().Bars
	first := slices.IndexFunc(deep, func(b series.Candle) bool { return b.Time == bars[0].Time })
	if first < 0 || len(bars) > len(deep)-first || !slices.Equal(bars, deep[first:first+len(bars)]) {
		t.Errorf("the joined bars aren't the source's from %d on: %d bars", first, len(bars))
	}
}

func TestReplayOnASourceWithoutHistory(t *testing.T) {
	ts := replayShell(t, oneHourly, func(f *fakeData) { f.tfBars["1h"] = deep[3000:] }) // no history: ErrNoHistory
	ts.replayFrom(replay.End(deep[1000].Time, "1h"), 0)
	waitReplay(t, ts)
	if end, ok := ts.cutOf(0); !ok || end != deep[3000].Time {
		t.Errorf("the start before the bars is at %d %v, want the first loaded bar %d", end, ok, deep[3000].Time)
	}
	if !ts.sawToast("no older bars") {
		t.Error("no toast says why the start moved")
	}
}

func TestAFailedPageStopsPlayingAndSaysSo(t *testing.T) {
	serve := olderFrom(map[string][]series.Candle{"1h": deep})
	calls := 0
	ts := deepShell(t, func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
		calls++
		if calls > 1 {
			return series.Chart{}, errors.New("the source said no")
		}
		return serve(ctx, symbol, tf, end, limit)
	})
	ts.replayFrom(replay.End(deep[1000].Time, "1h"), 0)
	waitReplay(t, ts)
	ts.stepTill(t, deep[1000+replayPage-replayAhead-5].Time)
	ts.togglePlay()
	ts.w.Frame()
	toast := false
	for range 40 {
		ts.w.Advance(500 * time.Millisecond)
		select {
		case <-ts.data.woke:
		case <-time.After(10 * time.Millisecond):
		}
		toast = toast || ts.sawToast("the source said no")
	}
	if ts.rp.sess.Playing {
		t.Error("the replay plays on after a page failed")
	}
	if !toast {
		t.Error("no toast says the page failed")
	}
}

// A page that failed once is asked again after olderBackoff, and the replay goes on: one failure doesn't leave it
// stuck at the window's end.
func TestAFailedPageIsAskedAgain(t *testing.T) {
	serve := olderFrom(map[string][]series.Candle{"1h": deep})
	var calls atomic.Int32
	ts := deepShell(t, func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
		if calls.Add(1) == 2 {
			return series.Chart{}, errors.New("blip")
		}
		return serve(ctx, symbol, tf, end, limit)
	})
	ts.slots[0].older.now = ts.w.Now // the backoff on the window's clock
	ts.replayFrom(replay.End(deep[1000].Time, "1h"), 0)
	waitReplay(t, ts)
	ts.stepTill(t, deep[1000+replayPage-replayAhead-5].Time)
	for range 10 { // into the window's last hundred bars: the next page is asked for, and fails
		ts.stepForward()
		ts.w.Frame()
		time.Sleep(2 * time.Millisecond)
		ts.w.Frame()
	}
	if calls.Load() < 2 {
		t.Fatalf("the next page wasn't asked for: %d calls", calls.Load())
	}
	ts.togglePlay()
	for i := 0; i < 400 && ts.rp.sess.At <= replay.End(deep[1000+replayPage].Time, "1h"); i++ {
		ts.w.Advance(500 * time.Millisecond)
		select {
		case <-ts.data.woke:
		case <-time.After(2 * time.Millisecond):
		}
	}
	if cut, _ := ts.cutOf(0); cut <= deep[1000+replayPage].Time {
		t.Errorf("after one failed page the replay is stuck at %v (%d calls)", time.Unix(cut, 0).UTC(), calls.Load())
	}
}

// A source that keeps failing says so once while the replay is stuck, not at every retry.
func TestAFailingSourceSaysSoOnce(t *testing.T) {
	serve := olderFrom(map[string][]series.Candle{"1h": deep})
	var calls atomic.Int32
	ts := deepShell(t, func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
		if calls.Add(1) > 1 {
			return series.Chart{}, errors.New("down")
		}
		return serve(ctx, symbol, tf, end, limit)
	})
	ts.slots[0].older.now = ts.w.Now
	ts.replayFrom(replay.End(deep[1000].Time, "1h"), 0)
	waitReplay(t, ts)
	ts.stepTill(t, deep[1000+replayPage-replayAhead-5].Time)
	for range 3 {
		ts.togglePlay() // pressed again after each pause, as a user would
		for range 60 {
			ts.w.Advance(time.Second)
			select {
			case <-ts.data.woke:
			case <-time.After(2 * time.Millisecond):
			}
		}
		if !ts.rp.sess.Playing {
			continue
		}
		ts.togglePlay()
	}
	if calls.Load() < 3 { // the window, then the next page failing at least twice
		t.Fatalf("the page was asked for %d times", calls.Load())
	}
	if n := ts.rp.failToasts; n != 1 {
		t.Errorf("%d toasts for one source that keeps failing", n)
	}
}

func TestReachingTheLiveBarsStopsPlaying(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 495)
	ts.togglePlay()
	ts.w.Frame()
	ts.w.Advance(10 * time.Second)
	if ts.rp.sess.Playing {
		t.Error("the replay plays past the latest bar")
	}
	// The last bar still forms: the replay shows the one before it.
	if end, _ := ts.cutOf(0); end != openBars[498].Time {
		t.Errorf("the replay stopped at %v, want the last bar that has ended", time.Unix(end, 0).UTC())
	}
}

func TestLiveBarsDontReachAReplay(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	feed := ts.data.feeds[len(ts.data.feeds)-1]
	before := slices.Clone(ts.slots[0].chart.Data().Bars)
	next := openBars[499]
	next.Time += 3600
	feed.tick(next)
	ts.w.Frame()
	if after := ts.slots[0].chart.Data().Bars; !slices.Equal(before, after) {
		t.Errorf("a live bar reached the replay's bars: %d to %d", len(before), len(after))
	}
	if !ts.slots[0].replay.stale {
		t.Error("the dropped bar isn't remembered for the replay's end")
	}
}

const withEMA = `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":5}}]}]}`

func TestStudiesAreComputedOnTheCutBars(t *testing.T) {
	ts := replayShell(t, withEMA, nil)
	waitReplay(t, ts)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	calls := ts.data.computes()
	last := calls[len(calls)-1]
	if n := len(last.Bars); n != 301 || last.Bars[n-1].Time != openBars[300].Time {
		t.Fatalf("the EMA was computed on %d bars", n)
	}
	st := ts.slots[0].chart.Studies()
	if len(st) != 1 || st[0].Pending || len(st[0].Series[0].Values) != 301 {
		t.Errorf("the chart's studies are %+v", st)
	}
	ts.forward(t)
	calls = ts.data.computes()
	if n := len(calls[len(calls)-1].Bars); n != 302 {
		t.Errorf("after a step the EMA was computed on %d bars", n)
	}
}

func TestAHigherIntervalIndicatorUsesOnlyFinishedBars(t *testing.T) {
	ts := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":5},"tf":"4h"}]}]}`, nil)
	waitReplay(t, ts)
	at := ts.startAt(0, 301)
	waitReplay(t, ts)
	deadline := time.Now().Add(5 * time.Second)
	var four []series.Candle
	for four == nil && time.Now().Before(deadline) {
		for _, c := range ts.data.computes() {
			if n := len(c.Bars); n > 1 && c.Bars[n-1].Time-c.Bars[n-2].Time == 4*3600 {
				four = c.Bars
			}
		}
		ts.w.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if four == nil {
		t.Fatal("the 4h EMA wasn't computed")
	}
	if end := replay.End(four[len(four)-1].Time, "4h"); end > at {
		t.Errorf("the 4h EMA has a bar that ends at %v, after the moment %v", time.Unix(end, 0).UTC(), time.Unix(at, 0).UTC())
	}
	all := replayBars()["4h"]
	if want, _ := replay.Cut(all, "", "4h", at); four[len(four)-1].Time != want {
		t.Errorf("the 4h EMA's last bar is %v, want the last finished one %v", time.Unix(four[len(four)-1].Time, 0).UTC(), time.Unix(want, 0).UTC())
	}
}

func TestUpdateIntervalBuildsTheFormingBar(t *testing.T) {
	day := testStart.Truncate(24 * time.Hour)
	daily := barsOf("1D", 300, day.Add(-24*time.Hour))
	hourly := barsOf("1h", 24*300, testStart.Truncate(time.Hour).Add(-time.Hour))
	ts := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}]}`, func(f *fakeData) {
		f.tfBars["1D"] = daily
		f.older = olderFrom(map[string][]series.Candle{"1D": daily, "1h": hourly})
	})
	k := 250
	ts.startAt(0, k)
	ts.setReplayStep("1h")
	waitReplay(t, ts)
	var lastHigh float64
	for i := 1; i < 24; i++ {
		ts.forward(t)
		r, ok := ts.slots[0].chart.Replay()
		if !ok || r.Forming == nil || r.End != daily[k+1].Time {
			t.Fatalf("step %d: the cut is %+v", i, r)
		}
		f := *r.Forming
		want, _ := replay.Forming(hourly, "1h", daily[k+1].Time, ts.rp.sess.At)
		if f != want || f.High < lastHigh {
			t.Errorf("step %d: the forming bar is %+v, want %+v", i, f, want)
		}
		lastHigh = f.High
	}
	ts.forward(t)
	if r, _ := ts.slots[0].chart.Replay(); r.Forming != nil || r.End != daily[k+1].Time {
		t.Errorf("after 24 steps the day isn't whole: %+v", r)
	}
}

// A new start months earlier with an update interval asks for that interval's bars around the new start, a
// few pages at most, and Forward goes one hour from it.
func TestAnEarlierStartWithAnUpdateInterval(t *testing.T) {
	day := testStart.Truncate(24 * time.Hour)
	daily := barsOf("1D", 300, day.Add(-24*time.Hour))
	hourly := barsOf("1h", 24*300, testStart.Truncate(time.Hour).Add(-time.Hour))
	ts := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}]}`, func(f *fakeData) {
		f.tfBars["1D"] = daily
		f.older = olderFrom(map[string][]series.Candle{"1D": daily, "1h": hourly})
	})
	ts.startAt(0, 250)
	ts.setReplayStep("1h")
	waitReplay(t, ts)
	ts.forward(t)
	n0 := len(ts.data.beforeCalls())
	at := ts.startAt(0, 100)
	waitReplay(t, ts)
	ts.forward(t)
	for range 20 {
		ts.w.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	if n := len(ts.data.beforeCalls()) - n0; n > 4 {
		t.Errorf("the earlier start asked for %d pages", n)
	}
	r, _ := ts.slots[0].chart.Replay()
	want, _ := replay.Forming(hourly, "1h", daily[101].Time, at+3600)
	if ts.rp.sess.At != at+3600 || r.End != daily[101].Time || r.Forming == nil || *r.Forming != want {
		t.Errorf("forward from %v went to %v with the cut %+v", time.Unix(at, 0).UTC(), time.Unix(ts.rp.sess.At, 0).UTC(), r)
	}
}

// A compare is cut with its chart: its values end at the replay's moment, whole in both ends of a step, and
// the bars after it come back when the replay ends.
func TestComparesAreCutToo(t *testing.T) {
	cmpBars := testBars(500, testStart.Add(-30*time.Minute))
	for i := range cmpBars {
		cmpBars[i].Close += 1000 // another price: the value at a bar says which compare bar it is from
	}
	ts := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","compare":["X:B"]}]}`, func(f *fakeData) {
		f.answer = func(_ context.Context, sym, tf string, limit int) ([]series.Candle, bool, error) {
			if sym == "X:B" {
				return slices.Clone(cmpBars), false, nil
			}
			return slices.Clone(openBars), false, nil
		}
	})
	waitCompares(t, ts)
	ch := ts.slots[0].chart
	bars := ch.Data().Bars
	ts.startAt(0, 300)
	waitReplay(t, ts)
	end, ok := ts.cutOf(0)
	if !ok || end != bars[300].Time {
		t.Fatalf("the cut is at %d %v, want %d", end, ok, bars[300].Time)
	}
	if v, ok := ch.CompareValue("X:B", 300); !ok || v != cmpBars[300].Close {
		t.Errorf("at the cut the compare is %v (%v), want %v", v, ok, cmpBars[300].Close)
	}
	for _, i := range []int{301, 302, 450} {
		if v, ok := ch.CompareValue("X:B", i); ok {
			t.Errorf("the compare has %v at bar %d, after the cut", v, i)
		}
	}
	ts.forward(t)
	if v, ok := ch.CompareValue("X:B", 301); !ok || v != cmpBars[301].Close {
		t.Errorf("after a step the compare is %v (%v), want %v", v, ok, cmpBars[301].Close)
	}
	if _, ok := ch.CompareValue("X:B", 302); ok {
		t.Error("a step showed two bars of the compare")
	}
	// A live bar of the compare during the replay isn't shown, and is there when the replay ends.
	if f := ts.feedOf("X:B"); f != nil {
		f.tick(moved(cmpBars[len(cmpBars)-1], 9999))
		ts.w.Frame()
		if v, _ := ch.CompareValue("X:B", 301); v != cmpBars[301].Close {
			t.Errorf("a live update moved the cut's value to %v", v)
		}
	}
	ts.stopReplay()
	waitReplay(t, ts)
	if v, ok := ch.CompareValue("X:B", len(bars)-1); !ok || v != 9999 {
		t.Errorf("after the replay the compare has %v (%v) at the last bar, want the live bar's 9999", v, ok)
	}
}

// With an update interval the bar at the cut is still forming: the compare shows its open there, as nothing in
// the replay is from after the moment.
func TestAComparesBarFormsWithTheCharts(t *testing.T) {
	day := testStart.Truncate(24 * time.Hour)
	daily := barsOf("1D", 300, day.Add(-24*time.Hour))
	hourly := barsOf("1h", 24*300, testStart.Truncate(time.Hour).Add(-time.Hour))
	cmpDaily := barsOf("1D", 300, day.Add(-24*time.Hour))
	for i := range cmpDaily {
		cmpDaily[i].Open, cmpDaily[i].Close = float64(500+i), float64(700+i)
	}
	ts := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","compare":["X:B"]}]}`, func(f *fakeData) {
		f.tfBars["1D"] = daily
		f.older = olderFrom(map[string][]series.Candle{"1D": daily, "1h": hourly})
		f.answer = func(_ context.Context, sym, tf string, limit int) ([]series.Candle, bool, error) {
			if sym == "X:B" {
				return slices.Clone(cmpDaily), false, nil
			}
			return slices.Clone(daily), false, nil
		}
	})
	waitCompares(t, ts)
	ts.startAt(0, 250)
	ts.setReplayStep("1h")
	waitReplay(t, ts)
	ts.forward(t)
	ch := ts.slots[0].chart
	r, _ := ch.Replay()
	if r.Forming == nil {
		t.Skip("the step has no forming bar here")
	}
	last := slices.IndexFunc(ch.Data().Bars, func(b series.Candle) bool { return b.Time == r.End })
	if v, ok := ch.CompareValue("X:B", last); !ok || v != cmpDaily[last].Open {
		t.Errorf("the compare's forming bar shows %v (%v), want its open %v and not its close %v", v, ok, cmpDaily[last].Open, cmpDaily[last].Close)
	}
}

// stepTill steps the replay until its cut is at end, without waiting for its pages.
func (ts *testShell) stepTill(t *testing.T, end int64) {
	t.Helper()
	for range 5000 {
		if cut, _ := ts.cutOf(0); cut >= end {
			return
		}
		ts.stepForward()
		ts.w.Frame()
	}
	t.Fatal("the cut didn't get there")
}

// sawToast is whether a toast with text in it shows.
func (ts *testShell) sawToast(text string) bool {
	ts.w.Frame()
	for _, x := range ts.w.Texts() {
		if strings.Contains(x.Text, text) {
			return true
		}
	}
	return false
}

// A new start, a resume and the end of replay mode forget that a failing source was told: the next failure
// says so again.
func TestANewReplayTellsAFailureAgain(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.rp.failSaid = true
	ts.startAt(0, 300)
	if ts.rp.failSaid {
		t.Error("a new start kept the failure told")
	}
	ts.rp.failSaid = true
	ts.stopReplay()
	if ts.rp.failSaid {
		t.Error("the end of replay mode kept the failure told")
	}
	ts.rp.failSaid = true
	ts.startReplay() // resumes the replay the exit kept
	if !ts.rp.has || ts.rp.failSaid {
		t.Errorf("the resume kept the failure told (resumed %v)", ts.rp.has)
	}
}

// A stock's 2h and 4h bars, built from 1h bars that open at half past, keep their late closes in a window of older
// bars, on the pages that join it, and in the chart's own bars again after a new start.
func TestAWindowKeepsHowLateItsBarsAre(t *testing.T) {
	hours := testBars(12000, testStart.Add(-30*time.Minute))
	two, four := series.Resample(hours, series.MustParseTf("2h")), series.Resample(hours, series.MustParseTf("4h"))
	const late = 1800
	ts := replayShell(t, `{"panes":[{"symbol":"A:ONE","tf":"2h","indicators":[{"uid":"c1","id":"sma","params":{"length":1},"tf":"4h"}]}]}`, func(f *fakeData) {
		f.tfBars = map[string][]series.Candle{"2h": two[len(two)-3000:], "4h": four}
		f.late = map[string]int64{"2h": late, "4h": late}
		older := olderFrom(map[string][]series.Candle{"2h": two})
		f.older = func(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error) {
			ch, err := older(ctx, symbol, tf, end, limit)
			ch.Late = late
			return ch, err
		}
	})
	check := func(how string, window bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); studyByID(t, ts.slots[0].chart, "c1").Pending && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
			waitReplay(t, ts)
		}
		d := ts.slots[0].chart.Data()
		if ts.slots[0].replay.window != window || d.Late != late {
			t.Errorf("%s: a window %v, %d s late", how, ts.slots[0].replay.window, d.Late)
		}
		cut, _ := ts.cutOf(0)
		v, seen := studyByID(t, ts.slots[0].chart, "c1").Series[0].Values, 0
		for i, b := range d.Bars {
			if b.Time > cut {
				break
			}
			closes := b.Time%14400 == 7200
			if closes {
				seen++
			}
			if finiteAt(v, i) != closes || closes && v[i] != b.Close {
				t.Fatalf("%s: the bar of %v has %v, its close is %v", how, time.Unix(b.Time, 0).UTC(), v[i], b.Close)
			}
		}
		if seen < 10 {
			t.Errorf("%s: %d values", how, seen)
		}
	}
	waitReplay(t, ts)
	ts.replayFrom(replay.End(two[1000].Time, "2h"), 0)
	waitReplay(t, ts)
	check("window", true)
	for range 3 {
		ts.forward(t)
		check("a step on", true)
	}
	ts.replayFrom(replay.End(two[len(two)-100].Time, "2h"), 0)
	waitReplay(t, ts)
	check("a later start", false)
}
