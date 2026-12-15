package shell

import (
	"testing"
	"time"
)

// A refresh that is under way when the tab hides fails while it is hidden: shown again, the compare still has a
// feed, and goes on updating.
func TestARefreshThatFailsWhileHiddenLeavesTheFeed(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	failCompare(ts)
	f := ts.feedOf("X:B")
	b := openBars[len(openBars)-1]
	b.Time += 5 * 3600
	f.tick(b)
	ts.w.Frame() // the gap: a refresh starts
	ts.SetHidden(true)
	time.Sleep(50 * time.Millisecond) // the failing refresh ends, untaken
	ts.SetHidden(false)
	ts.w.Frame()
	waitCompares(t, ts)
	it := ts.compare.item("X:B")
	if it.feed == nil {
		t.Fatal("shown again after a failed refresh the compare has no feed: it never updates again")
	}
	last := it.bars
	ts.feedOf("X:B").tick(moved(last[len(last)-1], 4244))
	ts.w.Frame()
	if got := ts.compare.item("X:B").bars; got[len(got)-1].Close != 4244 {
		t.Error("its feed's ticks don't reach it")
	}
	if c := compareOf(t, ts, "X:B"); c.Err != "" || len(c.Bars) == 0 {
		t.Errorf("%d bars, error %q", len(c.Bars), c.Err)
	}
}
