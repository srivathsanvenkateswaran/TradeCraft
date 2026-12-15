package shell

import (
	"testing"
)

// failCompare makes the source fail for X:B from now on.
func failCompare(ts *testShell) {
	ts.data.mu.Lock()
	ts.data.answer = bySymbol(nil, "X:B")
	ts.data.mu.Unlock()
}

// A compare that has bars and is loaded again when its tab is shown keeps them if that load fails: its line stays,
// and the feed it has goes on.
func TestAFailedReloadOnShowKeepsTheCompare(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	feedsOf := func() int {
		n := 0
		for _, f := range ts.data.liveFeeds() {
			if f.symbol == "X:B" {
				n++
			}
		}
		return n
	}
	feeds := feedsOf()
	ts.SetHidden(true)
	failCompare(ts)
	ts.SetHidden(false)
	ts.w.Frame()
	waitCompares(t, ts)
	c := compareOf(t, ts, "X:B")
	if c.Err != "" || len(c.Bars) == 0 {
		t.Errorf("after a failed reload: %d bars, error %q", len(c.Bars), c.Err)
	}
	if got := feedsOf() - feeds; got != 1 {
		t.Errorf("%d feeds started on show, want the one", got)
	}
	f := ts.feedOf("X:B")
	b := c.Bars[len(c.Bars)-1]
	f.tick(moved(b, 4242))
	ts.w.Frame()
	if it := ts.compare.item("X:B"); it.bars[len(it.bars)-1].Close != 4242 {
		t.Error("the feed's ticks are dropped from then on")
	}
}

// The same for a reload that a gap asks for.
func TestAFailedGapReloadKeepsTheCompare(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	failCompare(ts)
	f := ts.feedOf("X:B")
	b := openBars[len(openBars)-1]
	b.Time += 5 * 3600
	f.tick(b)
	ts.w.Frame()
	waitCompares(t, ts)
	if c := compareOf(t, ts, "X:B"); c.Err != "" || len(c.Bars) == 0 {
		t.Errorf("after a failed gap reload: %d bars, error %q", len(c.Bars), c.Err)
	}
	// A later tick still reaches it.
	last := ts.compare.item("X:B").bars
	ts.feedOf("X:B").tick(moved(last[len(last)-1], 4243))
	ts.w.Frame()
	if it := ts.compare.item("X:B"); it.bars[len(it.bars)-1].Close != 4243 {
		t.Error("the feed's ticks are dropped after the failed reload")
	}
}

// A first load that fails is still the error row.
func TestAFailedFirstLoadStillSaysWhy(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil, "X:B")
	if c := compareOf(t, ts, "X:B"); c.Err == "" {
		t.Error("a compare that never loaded has no error")
	}
}
