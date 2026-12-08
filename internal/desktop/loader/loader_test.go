package loader

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLoaderKeepsOnlyTheLatestLoad(t *testing.T) {
	woke := make(chan struct{}, 4)
	l := &Loader[string]{Timeout: time.Minute, Wake: func() { woke <- struct{}{} }}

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
	if !ok || r.Val != "486 bars" || r.Label != "1W" {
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
	l := &Loader[int]{Timeout: time.Minute}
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
	if !ok || r.Val != 2 {
		t.Fatalf("got %+v %v, want the new load's result", r, ok)
	}
}

func TestLoaderTimeout(t *testing.T) {
	l := &Loader[int]{Timeout: 20 * time.Millisecond}
	done := make(chan struct{})
	l.Wake = func() { close(done) }
	l.Start("slow", func(ctx context.Context) (int, error) { <-ctx.Done(); return 0, ctx.Err() })
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the timeout did not end the load")
	}
	if r, _ := l.Take(); !errors.Is(r.Err, context.DeadlineExceeded) {
		t.Fatalf("err %v", r.Err)
	}
}

// Without a timeout a load runs until the next one or Stop.
func TestLoaderWithoutTimeout(t *testing.T) {
	l := &Loader[int]{}
	got := make(chan bool, 1)
	l.Start("open", func(ctx context.Context) (int, error) {
		_, has := ctx.Deadline()
		got <- has
		return 0, nil
	})
	if <-got {
		t.Error("a zero Timeout gave the load a deadline")
	}
}

// Stop cancels the load in flight, drops its result and wakes nobody.
func TestLoaderStop(t *testing.T) {
	woke := make(chan struct{}, 1)
	l := &Loader[int]{Timeout: time.Minute, Wake: func() { woke <- struct{}{} }}
	ended := make(chan error, 1)
	started := make(chan struct{})
	l.Start("x", func(ctx context.Context) (int, error) {
		close(started)
		<-ctx.Done()
		ended <- ctx.Err()
		return 1, nil
	})
	<-started
	l.Stop()
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("the load ended with %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Stop didn't cancel the load")
	}
	time.Sleep(10 * time.Millisecond)
	if _, ok := l.Take(); ok {
		t.Error("a result after Stop")
	}
	if p := l.Pending(); p != "" {
		t.Errorf("pending %q after Stop", p)
	}
	select {
	case <-woke:
		t.Error("the stopped load woke the window")
	default:
	}
	l.Stop() // twice, and with nothing running
}

// Busy is whether a load is in flight or has a result that wasn't taken yet.
func TestLoaderBusy(t *testing.T) {
	woke := make(chan struct{}, 1)
	l := &Loader[string]{Wake: func() { woke <- struct{}{} }}
	if l.Busy() {
		t.Error("busy before any load")
	}
	release := make(chan struct{})
	l.Start("1W", func(context.Context) (string, error) {
		<-release
		return "486 bars", nil
	})
	if !l.Busy() {
		t.Error("not busy with a load in flight")
	}
	close(release)
	<-woke
	if l.Pending() != "" || !l.Busy() {
		t.Errorf("pending %q and busy %v with a result to take", l.Pending(), l.Busy())
	}
	if _, ok := l.Take(); !ok || l.Busy() {
		t.Errorf("took a result: %v, busy after: %v", ok, l.Busy())
	}
	l.Start("1D", func(context.Context) (string, error) { return "", nil })
	l.Stop()
	if l.Busy() {
		t.Error("busy after Stop")
	}
}
