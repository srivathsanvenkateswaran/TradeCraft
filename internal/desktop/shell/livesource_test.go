package shell

import (
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
)

func (f *fakeData) setProvider(p string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.provider = p
}

// lastFeed is the feed Live returned last.
func lastFeed(ts *testShell) *fakeFeed {
	feeds := ts.data.liveFeeds()
	return feeds[len(feeds)-1]
}

// A poll that another source answered than the one that served the chart isn't put on the chart: the bars of
// a source that stands in are another instrument's. The chart is loaded again, and its feed starts again for
// the source that answered that load, so that a stand-in's chart never gets the first source's stream.
func TestAnotherSourcesPollLoadsTheChartAgain(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	quiet(t)
	if f.provider != "Test" {
		t.Fatalf("the feed was started for %q", f.provider)
	}
	last := lastBar(ts)
	// The source that stands in answers the polls now, with its own prices.
	other := moved(last, last.Close*3)
	f.out(live.Update{Bars: []series.Candle{other}, State: live.Polling, Poll: true, Source: "Stand-in"})
	ts.data.setProvider("Stand-in")
	standIn := testBars(500, time.Unix(last.Time, 0))
	for i := range standIn {
		standIn[i].Close *= 3
	}
	ts.data.setBars(standIn)
	ts.w.Frame()
	if lastBar(ts) != last {
		t.Fatalf("another source's bar is on the chart: %+v", lastBar(ts))
	}
	if !ts.live.reloaded.Equal(ts.w.Now()) {
		t.Fatal("the chart wasn't loaded again")
	}
	// What the old feed still brings meanwhile is the first source's, and has no place on the new bars.
	f.tick(moved(last, 4242))
	waitForReload(t, ts)
	if got := ts.chart.Data().Provider; got != "Stand-in" {
		t.Fatalf("after the reload the chart's bars are from %q", got)
	}
	if lastBar(ts).Close == 4242 || lastBar(ts) != standIn[len(standIn)-1] {
		t.Errorf("the last bar is %+v, want the stand-in's %+v", lastBar(ts), standIn[len(standIn)-1])
	}
	next := lastFeed(ts)
	if next == f || !f.stopped() || next.provider != "Stand-in" {
		t.Fatalf("the feed wasn't started again for the source that answered: %d feeds, the last for %q", len(ts.data.liveFeeds()), next.provider)
	}
	// A late update of the stopped feed changes nothing, and the new feed's polls go on the chart.
	f.tick(moved(last, 4243))
	ts.w.Frame()
	if lastBar(ts).Close == 4243 {
		t.Error("a stopped feed's bar is on the chart")
	}
	mine := moved(standIn[len(standIn)-1], 999)
	next.out(live.Update{Bars: []series.Candle{mine}, State: live.Polling, Poll: true, Source: "Stand-in"})
	ts.w.Frame()
	if lastBar(ts) != mine {
		t.Errorf("the new feed's poll isn't on the chart: %+v", lastBar(ts))
	}
	// The first source comes back within 30 s of the reload: the chart waits for that long before it loads
	// again, as it does for bars found missing.
	ts.w.Advance(5 * time.Second)
	next.out(live.Update{Bars: []series.Candle{moved(last, 1)}, State: live.Polling, Poll: true, Source: "Test"})
	reloaded := ts.live.reloaded
	ts.w.Frame()
	if !ts.live.reloaded.Equal(reloaded) || lastBar(ts) != mine {
		t.Error("two sources taking turns loaded the chart again within 30 s, or the other's bar was shown")
	}
}

// A reload that another source answers, for any reason, starts the feed again for that source.
func TestAReloadFromAnotherSourceStartsTheFeedAgain(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	quiet(t)
	last := lastBar(ts)
	ts.data.setProvider("Stand-in")
	ts.data.setBars(testBars(500, time.Unix(last.Time+5*3600, 0)))
	gapped := moved(series.Candle{Time: last.Time + 5*3600, Open: 120, High: 120, Low: 120, Close: 120}, 4242)
	f.tick(gapped) // bars are missing: the chart loads again
	ts.w.Frame()
	waitForReload(t, ts)
	if lastBar(ts).Close == 4242 {
		t.Error("the first source's bar from after the gap is on the stand-in's bars")
	}
	if next := lastFeed(ts); next == f || next.provider != "Stand-in" || !f.stopped() {
		t.Errorf("the feed goes on for %q", next.provider)
	}
}

// The same for a compare: another source's poll isn't merged, the compare is loaded again and its feed
// follows the source that answered.
func TestAnotherSourcesPollLoadsTheCompareAgain(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	quiet(t)
	f := ts.feedOf("X:B")
	bars := compareOf(t, ts, "X:B").Bars
	last := bars[len(bars)-1]
	ts.data.setProvider("Stand-in")
	f.out(live.Update{Bars: []series.Candle{moved(last, 4242)}, State: live.Polling, Poll: true, Source: "Stand-in"})
	ts.w.Frame()
	if got := compareOf(t, ts, "X:B").Bars; got[len(got)-1].Close == 4242 {
		t.Fatal("another source's bar is on the compare")
	}
	waitCompares(t, ts)
	someFrames(ts, 2)
	next := ts.feedOf("X:B")
	if next == f || !f.stopped() || next.provider != "Stand-in" {
		t.Errorf("the compare's feed wasn't started again for the source that answered: now for %q", next.provider)
	}
}

// The chart's own source answers the reload that another source's poll asked for (the providers' cache may,
// for up to a minute). What that poll carried was never shown, and the hub hands the same bars out once: the
// feed starts again, so that the chart gets the last bars whatever they are. The 30 s between two reloads
// stay.
func TestAReloadFromTheSameSourceAfterAnothersPollStartsTheFeedAgain(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	quiet(t)
	last := lastBar(ts)
	f.out(live.Update{Bars: []series.Candle{moved(last, 4242)}, State: live.Polling, Poll: true, Source: "Stand-in"})
	ts.w.Frame()
	reloaded := ts.live.reloaded
	waitForReload(t, ts)
	next := lastFeed(ts)
	if next == f || !f.stopped() || next.provider != "Test" {
		t.Fatalf("the feed wasn't started again: %d feeds, the first stopped %v", len(ts.data.liveFeeds()), f.stopped())
	}
	if lastBar(ts).Close == 4242 || ts.chart.Data().Provider != "Test" {
		t.Errorf("the chart shows %+v from %s", lastBar(ts), ts.chart.Data().Provider)
	}
	if !ts.live.reloaded.Equal(reloaded) || ts.live.moved {
		t.Error("the time of the reload was forgotten, or the chart still wants one")
	}
	// The new feed's last bars go on the chart.
	mine := moved(last, 77)
	next.out(live.Update{Bars: []series.Candle{mine}, State: live.Streaming, Poll: true, Source: "Test"})
	ts.w.Frame()
	if lastBar(ts) != mine {
		t.Errorf("the new feed's bars aren't on the chart: %+v", lastBar(ts))
	}
}

// The same for a compare.
func TestACompareReloadedFromTheSameSourceStartsItsFeedAgain(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	quiet(t)
	f := ts.feedOf("X:B")
	bars := compareOf(t, ts, "X:B").Bars
	last := bars[len(bars)-1]
	f.out(live.Update{Bars: []series.Candle{moved(last, 4242)}, State: live.Polling, Poll: true, Source: "Stand-in"})
	ts.w.Frame()
	waitCompares(t, ts)
	someFrames(ts, 2)
	next := ts.feedOf("X:B")
	if next == f || !f.stopped() || next.provider != "Test" {
		t.Fatalf("the compare's feed wasn't started again")
	}
	if got := compareOf(t, ts, "X:B").Bars; got[len(got)-1].Close == 4242 {
		t.Error("another source's bar is on the compare")
	}
}

// A stream that was down and whose last bars couldn't be had says Gap without bars: the chart may have
// missed a bar's close, and loads again. Its feed then starts again, which asks for the last bars once more.
func TestAGapWithoutBarsLoadsTheChartAgain(t *testing.T) {
	ts, f := liveShell(t, "", openBars)
	quiet(t)
	calls := len(ts.data.calls())
	f.out(live.Update{State: live.Streaming, Gap: true})
	ts.w.Frame()
	if !ts.live.reloaded.Equal(ts.w.Now()) {
		t.Fatal("the chart wasn't loaded again")
	}
	waitForReload(t, ts)
	if n := len(ts.data.calls()); n != calls+1 {
		t.Errorf("%d loads for one Gap", n-calls)
	}
	if next := lastFeed(ts); next == f || !f.stopped() {
		t.Error("the feed wasn't started again after the reload")
	}
	// A Gap that comes with bars is a poll's: the bars say what is missing, and nothing is loaded for it.
	next := lastFeed(ts)
	ts.w.Advance(time.Minute)
	next.out(live.Update{Bars: []series.Candle{moved(lastBar(ts), 5)}, State: live.Streaming, Poll: true, Gap: true})
	ts.w.Frame()
	someFrames(ts, 2)
	if n := len(ts.data.calls()); n != calls+1 || lastBar(ts).Close != 5 {
		t.Errorf("a Gap with bars: %d more loads, the last bar closes at %v", n-calls-1, lastBar(ts).Close)
	}
}

func TestAGapWithoutBarsLoadsTheCompareAgain(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	quiet(t)
	f := ts.feedOf("X:B")
	count := func() (n int) {
		for _, c := range ts.data.calls() {
			if c.Symbol == "X:B" {
				n++
			}
		}
		return
	}
	before := count()
	f.out(live.Update{State: live.Streaming, Gap: true})
	ts.w.Frame()
	waitCompares(t, ts)
	someFrames(ts, 2)
	if n := count(); n != before+1 {
		t.Errorf("the compare was loaded %d times for one Gap", n-before)
	}
	if next := ts.feedOf("X:B"); next == f {
		t.Error("the compare's feed wasn't started again")
	}
}
