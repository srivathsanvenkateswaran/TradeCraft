package main

import "testing"

func TestRaiseAsksTheWindow(t *testing.T) {
	wakes := 0
	r := &raiser{wake: func() { wakes++ }}
	if r.Pending() {
		t.Fatal("pending before Raise")
	}
	if !r.Raise() {
		t.Error("Raise says there is no window")
	}
	if wakes != 1 {
		t.Errorf("Raise woke the window %d times, want 1", wakes)
	}
	if !r.Pending() {
		t.Error("not pending after Raise")
	}
	if r.Pending() {
		t.Error("still pending after the loop saw it")
	}
}
