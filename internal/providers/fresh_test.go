package providers

import (
	"context"
	"strings"
	"testing"
)

// A request marked Fresh asks the source again where the cache has an answer: the hub's request for a
// stream's last bars after a drop must not get bars from before it.
func TestFreshAsksPastTheCache(t *testing.T) {
	resetState()
	setHandler(baseHandler)
	setMode(map[string]any{})
	asked := func() int {
		n := 0
		for _, c := range callList() {
			if strings.Contains(c.host, "coinbase") {
				n++
			}
		}
		return n
	}
	load := func(ctx context.Context) {
		t.Helper()
		if ch, err := LoadCandles(ctx, "COINBASE:BTC-USD", "1D", 10); err != nil || len(ch.Candles) == 0 {
			t.Fatalf("%d bars, %v", len(ch.Candles), err)
		}
	}
	resetCalls()
	load(context.Background())
	first := asked()
	load(context.Background())
	if asked() != first || first == 0 {
		t.Fatalf("the second request asked Coinbase %d times more; the first %d", asked()-first, first)
	}
	if IsFresh(context.Background()) || !IsFresh(Fresh(context.Background())) {
		t.Fatal("IsFresh doesn't say what Fresh set")
	}
	load(Fresh(context.Background()))
	if asked() != 2*first {
		t.Errorf("a fresh request asked Coinbase %d times, want %d as the first did", asked()-first, first)
	}
	// What it brought is the cache's answer for the next plain request.
	load(context.Background())
	if asked() != 2*first {
		t.Error("the request after a fresh one asked again")
	}
}
