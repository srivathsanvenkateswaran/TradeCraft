package main

import (
	"context"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// A live poll waits at the live polls' priority, behind a chart that is loading.
func TestLivePollsAskAtTheLivePriority(t *testing.T) {
	got := make(chan providers.Priority, 4)
	p := providerData{candles: func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		got <- providers.PriorityOf(ctx)
		return series.Chart{Candles: []series.Candle{{Time: 1, Open: 1, High: 1, Low: 1, Close: 1}}}, nil
	}}
	f := p.Live("COINBASE:BTC-USD", "Coinbase", "1D", func(live.Update) {})
	defer f.Stop()
	select {
	case pr := <-got:
		if pr != providers.PriorityLive {
			t.Fatalf("polled at priority %d, want PriorityLive (%d)", pr, providers.PriorityLive)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was polled")
	}
}
