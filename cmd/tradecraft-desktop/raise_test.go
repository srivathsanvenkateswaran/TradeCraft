package main

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestRaiseAsksTheWindow(t *testing.T) {
	var wakes atomic.Int32
	r := &raiser{wake: func() { wakes.Add(1) }}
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
	time.Sleep(3 * rewake)
	if n := wakes.Load(); n != 1 {
		t.Errorf("the window was woken %d more times after the loop read the raise, want none", n-1)
	}
}

// A wake that Gio drops is made up for: until the loop reads the raise, the window is woken again.
func TestAnUnreadRaiseWakesAgain(t *testing.T) {
	var wakes atomic.Int32
	r := &raiser{wake: func() { wakes.Add(1) }}
	r.Raise()
	time.Sleep(3*rewake + rewake/2)
	if n := wakes.Load(); n < 3 {
		t.Errorf("woken %d times in three and a half rewakes, want at least 3", n)
	}
	r.Pending()
	time.Sleep(2 * rewake) // a wake that was under way
	n := wakes.Load()
	time.Sleep(2 * rewake)
	if wakes.Load() != n {
		t.Error("still waking after the raise was read")
	}
}
