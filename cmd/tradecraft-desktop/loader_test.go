package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLoaderKeepsOnlyTheLatestLoad(t *testing.T) {
	woke := make(chan struct{}, 4)
	l := &loader[string]{timeout: time.Minute, wake: func() { woke <- struct{}{} }}

	slowStarted, slowDone := make(chan struct{}), make(chan error, 1)
	release := make(chan struct{})
	l.Start("50k × 1m", func(ctx context.Context) (string, error) {
		close(slowStarted)
		select {
		case <-ctx.Done():
			slowDone <- ctx.Err()
		case <-release:
			slowDone <- nil
		}
		return "50k bars", nil
	})
	<-slowStarted
	fastRelease := make(chan struct{})
	l.Start("1W", func(ctx context.Context) (string, error) {
		<-fastRelease
		return "486 bars", nil
	})
	// Starting the second load cancelled the first.
	select {
	case err := <-slowDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("first load ended with %v, want cancelled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("the first load was not cancelled")
	}
	if _, ok := l.Take(); ok {
		t.Fatal("a result from the cancelled load")
	}
	if p := l.Pending(); p != "1W" {
		t.Fatalf("pending %q, want 1W: the loading label must stay until the latest load ends", p)
	}
	close(fastRelease)
	<-woke
	r, ok := l.Take()
	if !ok || r.val != "486 bars" || r.label != "1W" {
		t.Fatalf("result %+v %v", r, ok)
	}
	if l.Pending() != "" {
		t.Fatal("still pending after the result")
	}
	if _, ok := l.Take(); ok {
		t.Fatal("Take returned the result twice")
	}
}

// Results arrive in completion order; an older load finishing last must not replace a newer one.
func TestLoaderDropsAResultThatArrivesLate(t *testing.T) {
	l := &loader[int]{timeout: time.Minute}
	oldDone := make(chan struct{})
	l.Start("old", func(ctx context.Context) (int, error) {
		<-ctx.Done() // a fetch that ignores cancellation until it has its data
		defer close(oldDone)
		return 1, nil
	})
	newDone := make(chan struct{})
	l.Start("new", func(context.Context) (int, error) { defer close(newDone); return 2, nil })
	<-newDone
	<-oldDone
	time.Sleep(10 * time.Millisecond)
	r, ok := l.Take()
	if !ok || r.val != 2 {
		t.Fatalf("got %+v %v, want the new load's result", r, ok)
	}
}

func TestLoaderTimeout(t *testing.T) {
	l := &loader[int]{timeout: 20 * time.Millisecond}
	done := make(chan struct{})
	l.wake = func() { close(done) }
	l.Start("slow", func(ctx context.Context) (int, error) { <-ctx.Done(); return 0, ctx.Err() })
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the timeout did not end the load")
	}
	if r, _ := l.Take(); !errors.Is(r.err, context.DeadlineExceeded) {
		t.Fatalf("err %v", r.err)
	}
}
