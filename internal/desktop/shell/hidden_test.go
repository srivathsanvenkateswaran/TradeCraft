package shell

import (
	"testing"
	"time"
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
	deadline := time.Now().Add(5 * time.Second)
	for len(ts.data.calls()) < before+4 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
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
