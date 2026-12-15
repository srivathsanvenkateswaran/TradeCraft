package shell

import (
	"slices"
	"strings"
	"testing"
)

// queueShell is a Shell with n slots and the active one, enough for the queue.
func queueShell(n, active int) *Shell {
	s := &Shell{active: active}
	for i := range n {
		s.slots = append(s.slots, &slot{id: uint64(i + 1)})
	}
	return s
}

// The queue starts four, the active slot's first and then in grid order, and one more each time one ends.
func TestTheQueueStartsTheActiveFirst(t *testing.T) {
	s := queueShell(8, 5)
	q := &s.queue
	var started []uint64
	q.hold()
	for _, sl := range s.slots {
		q.want(s, sl, func() { started = append(started, sl.id) })
	}
	if len(started) != 0 {
		t.Fatalf("%v started while held", started)
	}
	q.release(s)
	if !slices.Equal(started, []uint64{6, 1, 2, 3}) || q.inFlight() != 4 {
		t.Fatalf("started %v, %d in flight", started, q.inFlight())
	}
	q.done()
	q.pump(s)
	if !slices.Equal(started, []uint64{6, 1, 2, 3, 4}) {
		t.Errorf("after one ended: %v", started)
	}
}

// A slot's newer load takes the place of its waiting one; a dropped slot's never starts.
func TestTheQueueKeepsOneLoadPerSlotAndDrops(t *testing.T) {
	s := queueShell(6, 0)
	q := &s.queue
	var started []string
	q.hold()
	for _, sl := range s.slots {
		q.want(s, sl, func() { started = append(started, "old") })
	}
	q.want(s, s.slots[5], func() { started = append(started, "new") })
	q.drop(s.slots[4])
	q.release(s)
	for range 2 {
		q.done()
		q.pump(s)
	}
	if !slices.Equal(started, []string{"old", "old", "old", "old", "new"}) || q.waits(s.slots[4]) {
		t.Errorf("started %v", started)
	}
}

// A load whose slot left the grid while it waited is dropped.
func TestTheQueueDropsAGoneSlot(t *testing.T) {
	s := queueShell(6, 0)
	q := &s.queue
	n := 0
	q.hold()
	for _, sl := range s.slots {
		q.want(s, sl, func() { n++ })
	}
	s.slots = s.slots[:4]
	q.release(s)
	q.done()
	q.pump(s)
	if n != 4 || len(q.waiting) != 0 {
		t.Errorf("%d started, %d waiting", n, len(q.waiting))
	}
}

// Reloads wait behind every chart's load and go before the compares', the active slot's first, whatever the
// order they were asked in.
func TestReloadsGoBetweenTheChartsAndTheCompares(t *testing.T) {
	s := queueShell(3, 2)
	q := &s.queue
	var started []string
	say := func(name string) func() { return func() { started = append(started, name) } }
	q.hold()
	q.wantCompare(s, s.slots[2], "X:B", say("compare 3"))
	for i, sl := range s.slots {
		q.wantReload(s, sl, say("reload "+string(rune('1'+i))))
	}
	for i, sl := range s.slots {
		q.want(s, sl, say("chart "+string(rune('1'+i))))
	}
	q.running = maxLoads - 1 // one at a time
	q.release(s)
	for q.waitsAny() {
		if strings.HasPrefix(started[len(started)-1], "reload") {
			q.doneReload()
		} else {
			q.done()
		}
		q.pump(s)
	}
	want := []string{"chart 3", "chart 1", "chart 2", "reload 3", "reload 1", "reload 2", "compare 3"}
	if !slices.Equal(started, want) {
		t.Errorf("started %v, want %v", started, want)
	}
}

// Reloads leave one of the places free: a chart that gets another symbol while they run loads at once, and
// doesn't wait for a source that answers slowly.
func TestReloadsLeaveAPlaceForAChart(t *testing.T) {
	s := queueShell(8, 0)
	q := &s.queue
	reloads, charts := 0, 0
	for _, sl := range s.slots {
		q.wantReload(s, sl, func() { reloads++ })
	}
	if reloads != maxReloads || q.inFlight() != maxReloads {
		t.Fatalf("%d reloads started, %d loads in flight, want %d", reloads, q.inFlight(), maxReloads)
	}
	q.want(s, s.slots[7], func() { charts++ })
	if charts != 1 || q.inFlight() != maxLoads {
		t.Errorf("%d chart loads started beside the reloads, %d in flight", charts, q.inFlight())
	}
	q.done() // the chart's: its place stays free
	q.pump(s)
	if reloads != maxReloads {
		t.Errorf("%d reloads run", reloads)
	}
	q.doneReload()
	q.pump(s)
	if reloads != maxReloads+1 || q.inFlight() != maxReloads {
		t.Errorf("after one reload ended %d have started, %d are in flight", reloads, q.inFlight())
	}
}
