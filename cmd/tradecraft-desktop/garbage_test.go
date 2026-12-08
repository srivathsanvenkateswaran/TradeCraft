package main

import (
	"runtime/debug"
	"testing"

	"tradecraft/internal/desktop/chart"
)

// Memory goes back to the system once for each set of bars, when they and their indicators are drawn, and
// again when a lot more bars come into view. A live bar, a pan and a crosshair give nothing back: the
// collection that comes with it would cost every frame.
func TestGarbageIsGivenBackAfterALoadAndAZoomOut(t *testing.T) {
	a, b := &chart.Data{}, &chart.Data{}
	var g garbage
	for i, step := range []struct {
		name    string
		data    *chart.Data
		settled bool
		visible int
		want    bool
	}{
		{"no bars yet", nil, false, 0, false},
		{"the bars, the indicators still running", a, false, 300, false},
		{"the same, another frame", a, false, 300, false},
		{"the indicators are drawn", a, true, 300, true},
		{"the next frame", a, true, 300, false},
		{"a live bar starts a run of the indicators", a, false, 300, false},
		{"which ends", a, true, 300, false},
		{"panning", a, true, 301, false},
		{"zoomed out by a quarter", a, true, 375, false},
		{"and a little more", a, true, 376, true},
		{"zoomed in", a, true, 40, false},
		{"and out again, to less than before", a, true, 376, false},
		{"all the way out", a, true, 2400, true},
		{"another symbol is loading", nil, false, 0, false},
		{"its bars, settled in the same frame", b, true, 200, true},
		{"the next frame", b, true, 200, false},
		{"more bars in view than at first", b, true, 251, true},
	} {
		if got := g.left(step.data, step.settled, step.visible); got != step.want {
			t.Errorf("step %d, %s: left is %v, want %v", i, step.name, got, step.want)
		}
	}
}

// The app's window and the measured one collect sooner than Go does by default, and than 1a's window.
func TestCollectSooner(t *testing.T) {
	old := debug.SetGCPercent(100)
	defer debug.SetGCPercent(old)
	collectSooner()
	if got := debug.SetGCPercent(100); got != gcPercent || got >= 50 {
		t.Errorf("the garbage may grow to %d%% of what is in use, want %d, under 1a's 50", got, gcPercent)
	}
}
