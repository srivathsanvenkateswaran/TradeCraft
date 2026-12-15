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
