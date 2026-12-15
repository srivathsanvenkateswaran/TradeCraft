package main

import (
	"context"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// A chart's live poll waits at the live polls' priority, behind a chart that is loading. The poll is the
// hub's now, which asks for its subscribers.
func TestLivePollsAskAtTheLivePriority(t *testing.T) {
	got := make(chan providers.Priority, 4)
	h := hub.New(hub.Options{Candles: func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		got <- providers.PriorityOf(ctx)
		return series.Chart{Candles: []series.Candle{{Time: 1, Open: 1, High: 1, Low: 1, Close: 1}}}, nil
	}})
	defer h.Close()
	p := &providerData{}
	p.useHub(h)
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

// Without a hub there is no feed, and a stopped feed says so at once.
func TestAFeedWithoutAHubIsNone(t *testing.T) {
	p := &providerData{}
	if f := p.Live("BINANCE:BTCUSDT", "Binance", "1h", func(live.Update) {}); f != nil {
		t.Fatal("a feed without a hub")
	}
	h := hub.New(hub.Options{Candles: func(ctx context.Context, _, _ string, _ int) (series.Chart, error) {
		<-ctx.Done()
		return series.Chart{}, ctx.Err()
	}})
	defer h.Close()
	p.useHub(h)
	f := p.Live("US:AAPL", "Yahoo", "1D", func(live.Update) {})
	f.Stop()
	f.Stop()
	select {
	case <-f.Done():
	default:
		t.Error("a stopped feed isn't done")
	}
	if st := h.Stats(); st.Subscribers != 0 || st.Polled != 0 {
		t.Errorf("after Stop the hub counts %+v", st)
	}
}

// A Gap of the hub reaches the shell, which loads the chart again when it comes without bars.
func TestTheHubsGapReachesTheChart(t *testing.T) {
	bars := []series.Candle{{Time: 1, Close: 2}}
	got := liveUpdate(hub.Update{State: live.Streaming, Gap: true})
	if !got.Gap || got.State != live.Streaming || got.Bars != nil {
		t.Errorf("a Gap without bars came as %+v", got)
	}
	got = liveUpdate(hub.Update{State: live.Polling, Bars: bars, Poll: true, Source: "Kraken", Gap: true})
	if !got.Gap || !got.Poll || got.Source != "Kraken" || len(got.Bars) != 1 || got.State != live.Polling {
		t.Errorf("a poll with Gap came as %+v", got)
	}
}
