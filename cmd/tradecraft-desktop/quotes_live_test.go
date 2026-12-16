package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/hub"
	"tradecraft/internal/providers"
)

// The desktop's watchlist takes its quotes from the hub: each symbol is a "quote" subscription, polled in the
// hub's one batch, and a stopped feed ends them.
func TestDesktopQuotesComeFromTheHub(t *testing.T) {
	var mu sync.Mutex
	var asked [][]string
	h := hub.New(hub.Options{Quotes: func(_ context.Context, syms []string) map[string]providers.Quote {
		mu.Lock()
		asked = append(asked, syms)
		mu.Unlock()
		out := map[string]providers.Quote{}
		for _, s := range syms {
			out[s] = providers.Quote{Price: 12.5, ChangePct: -0.4}
		}
		return out
	}})
	defer h.Close()
	p := &providerData{}
	if _, ok := any(p).(shell.LiveQuoter); !ok {
		t.Fatal("the desktop's data has no live quotes")
	}
	if p.LiveQuotes([]string{"US:AAPL"}, func(map[string]shell.Quote) {}) != nil {
		t.Error("without a hub there are live quotes")
	}
	p.useHub(h)
	got := make(chan map[string]shell.Quote, 8)
	f := p.LiveQuotes([]string{"US:AAPL", "US:NVDA"}, func(m map[string]shell.Quote) { got <- m })
	seen := map[string]shell.Quote{}
	for len(seen) < 2 {
		select {
		case m := <-got:
			for k, v := range m {
				seen[k] = v
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the quotes didn't come: %v", seen)
		}
	}
	if q := seen["US:NVDA"]; q.Price != 12.5 || q.ChangePct != -0.4 {
		t.Errorf("NVDA's quote is %+v", q)
	}
	mu.Lock()
	if len(asked) != 1 || len(asked[0]) != 2 {
		t.Errorf("the hub asked %q", asked)
	}
	mu.Unlock()
	f.Stop()
	<-f.Done()
	if n := h.Stats(); n.Subscribers != 0 {
		t.Errorf("%d subscribers after Stop", n.Subscribers)
	}
}
