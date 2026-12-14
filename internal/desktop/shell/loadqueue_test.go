package shell

import (
	"slices"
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
