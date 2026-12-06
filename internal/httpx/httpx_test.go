package httpx

import (
	"context"
	"errors"
	"net/http"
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
