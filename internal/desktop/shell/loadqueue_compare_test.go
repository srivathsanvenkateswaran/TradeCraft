package shell

import (
	"slices"
	"testing"
)

// A compare's load waits behind every chart's, whatever the order they were asked in, and a slot's compares
// don't take the place of its chart's load or of each other's.
func TestComparesWaitBehindTheCharts(t *testing.T) {
	s := queueShell(16, 0)
	q := &s.queue
	var started []string
	q.hold()
	for _, sl := range s.slots[:4] { // four compares asked first
		q.wantCompare(s, sl, "X:B", func() { started = append(started, "compare") })
	}
	q.wantCompare(s, s.slots[0], "X:C", func() { started = append(started, "second compare") })
	for _, sl := range s.slots {
		q.want(s, sl, func() { started = append(started, "chart") })
	}
	q.release(s)
	if !slices.Equal(started, []string{"chart", "chart", "chart", "chart"}) {
		t.Fatalf("started %v while the charts wait", started)
	}
	for q.inFlight() > 0 || q.waitsAny() {
		q.done()
		q.pump(s)
	}
	if len(started) != 21 {
		t.Fatalf("%d started, want the 16 charts' and 5 compares' loads", len(started))
	}
	if slices.Contains(started[:16], "compare") || slices.Contains(started[:16], "second compare") {
		t.Errorf("a compare started before the charts' loads: %v", started[:16])
	}
}

// At most maxLoads loads run at once, compares included, and a new ask for the same symbol replaces the one
// that waits.
func TestComparesShareTheFourLoads(t *testing.T) {
	s := queueShell(1, 0)
	q := &s.queue
	n := 0
	q.hold()
	for range 6 {
		q.wantCompare(s, s.slots[0], "X:B", func() { n++ })
	}
	for _, sym := range []string{"X:C", "X:D", "X:E", "X:F", "X:G"} {
		q.wantCompare(s, s.slots[0], sym, func() { n++ })
	}
	q.release(s)
	if n != maxLoads || q.inFlight() != maxLoads {
		t.Errorf("%d started, %d in flight", n, q.inFlight())
	}
	q.drop(s.slots[0])
	if q.waitsCompare(s.slots[0]) {
		t.Error("a dropped slot's compare waits")
	}
}
