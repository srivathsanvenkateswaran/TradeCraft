package providers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

// LoadCandles is the desktop app's path: cancelling its context stops the fetch at once, does
// not fall through to the next source, and does not mark the host or the provider as down.
func TestLoadCandlesCancels(t *testing.T) {
	resetState()
	hang := func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.exchange.coinbase.com" {
			return drop(r)
		}
		return baseHandler(r)
	}
	setHandler(hang)
	setMode(map[string]any{})
	before := Health()["coinbase"]

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	start := time.Now()
	_, err := LoadCandles(ctx, "COINBASE:BTC-USD", "1D", 50)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want one wrapping context.Canceled", err)
	}
	if d := time.Since(start); d > 250*time.Millisecond {
		t.Fatalf("cancelled load took %v (the request timeout is 300ms)", d)
	}
	if after := Health()["coinbase"]; after != before {
		t.Fatalf("a cancelled load changed coinbase's health: %+v -> %+v", before, after)
	}

	// The host was not put on the skip list: the next load reaches it and succeeds.
	setHandler(baseHandler)
	resetCalls()
	ch, err := LoadCandles(context.Background(), "COINBASE:BTC-USD", "1D", 50)
	if err != nil || ch.Provider != "Coinbase" || len(ch.Candles) != 50 {
		t.Fatalf("second load: provider %q, %d bars, err %v", ch.Provider, len(ch.Candles), err)
	}
	reached := false
	for _, c := range callList() {
		reached = reached || strings.Contains(c.host, "coinbase")
	}
	if !reached {
		t.Fatal("coinbase was skipped after a cancelled request")
	}
}

// GetCandles keeps the server's behaviour: a caller going away does not stop the fetch.
func TestGetCandlesIgnoresCancel(t *testing.T) {
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		time.Sleep(40 * time.Millisecond)
		return baseHandler(r)
	})
	setMode(map[string]any{})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(10*time.Millisecond, cancel)
	ch, err := GetCandles(ctx, "COINBASE:BTC-USD", "1D", 20)
	if err != nil || len(ch.Candles) != 20 {
		t.Fatalf("GetCandles after the caller left: %d bars, err %v", len(ch.Candles), err)
	}
}
