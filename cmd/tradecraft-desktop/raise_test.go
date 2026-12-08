package main

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestRaiseAsksTheWindow(t *testing.T) {
	var wakes atomic.Int32
	r := &raiser{wake: func() { wakes.Add(1) }, every: time.Hour} // no wake again within the test
	if r.Pending() {
		t.Fatal("pending before Raise")
	}
	if !r.Raise() {
		t.Error("Raise says there is no window")
	}
	if n := wakes.Load(); n != 1 {
		t.Errorf("Raise woke the window %d times, want 1", n)
	}
	if !r.Pending() {
		t.Error("not pending after Raise")
	}
	if r.Pending() {
		t.Error("still pending after the loop saw it")
	}
}

// A wake that Gio drops is made up for: until the loop reads the raise, the window is woken again, and after
// that it isn't.
func TestAnUnreadRaiseWakesAgain(t *testing.T) {
	const every = 5 * time.Millisecond
	var wakes atomic.Int32
	r := &raiser{wake: func() { wakes.Add(1) }, every: every}
	r.Raise()
	for deadline := time.Now().Add(5 * time.Second); wakes.Load() < 3; time.Sleep(every) {
		if time.Now().After(deadline) {
			t.Fatalf("woken %d times in 5 s while the raise was unread", wakes.Load())
		}
	}
	r.Pending()
	n := wakes.Load()
	time.Sleep(20 * every)
	if m := wakes.Load(); m > n+1 { // one may have been under way
		t.Errorf("woken %d more times after the raise was read", m-n)
	}
}

// A window that is quitting can't come forward. Raise says so (the server answers 409), so that a launch in
// the last moments of a quit waits for the folder and opens a window of its own instead of ending.
func TestRaiseWhileQuittingSaysNoWindow(t *testing.T) {
	var wakes atomic.Int32
	r := &raiser{wake: func() { wakes.Add(1) }, every: time.Hour, quitting: func() bool { return true }}
	if r.Raise() {
		t.Error("Raise says a quitting window came forward")
	}
	if r.Pending() || wakes.Load() != 0 {
		t.Errorf("pending %v and %d wakes after a Raise while quitting, want neither", r.Pending(), wakes.Load())
	}
}
