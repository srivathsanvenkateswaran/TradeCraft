package httpx

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// hangRT holds every request open until its context ends, like a host that never answers.
type hangRT struct{}

func (hangRT) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func withTransport(t *testing.T, rt http.RoundTripper) {
	old := Client.Transport
	Client.Transport = rt
	t.Cleanup(func() { Client.Transport = old })
}

func isDown(host string) bool {
	downMu.Lock()
	defer downMu.Unlock()
	return time.Now().Before(hostDownUntil[host])
}

func TestCancelledRequestDoesNotMarkHostDown(t *testing.T) {
	withTransport(t, hangRT{})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	start := time.Now()
	_, err := Get(ctx, "https://cancel.example/x", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want one wrapping context.Canceled", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("cancel took %v to return", d)
	}
	if isDown("cancel.example") {
		t.Fatal("a cancelled request marked the host down")
	}
}

func TestTimedOutRequestStillMarksHostDown(t *testing.T) {
	withTransport(t, hangRT{})
	old := Timeout
	Timeout = 30 * time.Millisecond
	t.Cleanup(func() { Timeout = old })
	_, err := Get(context.Background(), "https://slow.example/x", nil)
	var e *Error
	if !errors.As(err, &e) || !e.Upstream {
		t.Fatalf("err = %v, want an upstream error", err)
	}
	if !isDown("slow.example") {
		t.Fatal("a host that timed out was not skipped")
	}
	// A caller that cannot cancel (the HTTP server detaches) behaves as before.
	if _, err := Get(context.WithoutCancel(context.Background()), "https://slow.example/x", nil); err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the skip-list error", err)
	}
}

// Joined shares a fetch in flight between callers and keeps nothing once it has settled: pages of bars before a
// time are seldom asked for twice, and would push the charts' loads out of the cache.
func TestJoinedSharesAFetchAndKeepsNothing(t *testing.T) {
	c := NewCache(10)
	var calls atomic.Int32
	gate := make(chan struct{})
	fn := func() (int, error) {
		calls.Add(1)
		<-gate
		return 7, nil
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if v, err := Joined(c, "k", fn); v != 7 || err != nil {
				t.Errorf("%d, %v", v, err)
			}
		})
	}
	for calls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // the other two join
	close(gate)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Errorf("%d fetches for three callers at once, want 1", n)
	}
	c.mu.Lock()
	n, order := len(c.items), len(c.order)
	c.mu.Unlock()
	if n != 0 || order != 0 {
		t.Errorf("%d entries and %d in order kept, want none", n, order)
	}
	if v, _ := Joined(c, "k", fn); v != 7 || calls.Load() != 2 {
		t.Errorf("asked again: %d fetches, want 2", calls.Load())
	}
}
