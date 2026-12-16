package hub

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tradecraft/internal/hub/hubtest"
	"tradecraft/internal/series"
)

// A subscription with extended hours is polled with the option, apart from the one without it for the same
// symbol and interval: each chart gets the bars of the sessions it was loaded with.
func TestExtendedHoursArePolledApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		asked := map[bool]int{}
		load := func(ctx context.Context, symbol, tf string, _ int) (series.Chart, error) {
			ext := series.Extended(ctx)
			mu.Lock()
			asked[ext]++
			mu.Unlock()
			bar := hubtest.Bar(0, 1)
			if ext {
				bar = hubtest.Bar(300, 2) // a post-market bar the regular session doesn't have
			}
			return series.Chart{Symbol: symbol, Tf: tf, Provider: "Yahoo", Candles: []series.Candle{bar}}, nil
		}
		h := New(Options{Candles: load})
		defer shut(t, h)
		got := map[bool][]series.Candle{}
		for _, ext := range []bool{false, true} {
			h.Subscribe(Sub{Symbol: "US:AAPL", TF: "5m", Provider: "Yahoo", Extended: ext}, 0, func(u Update) {
				mu.Lock()
				got[ext] = append(got[ext], u.Bars...)
				mu.Unlock()
			})
		}
		time.Sleep(25 * time.Second)
		mu.Lock()
		defer mu.Unlock()
		if asked[false] == 0 || asked[true] == 0 {
			t.Fatalf("polls without the option %d, with it %d: want both", asked[false], asked[true])
		}
		if len(got[false]) == 0 || got[false][0] != hubtest.Bar(0, 1) || len(got[true]) == 0 || got[true][0] != hubtest.Bar(300, 2) {
			t.Errorf("the regular chart got %v and the extended one %v", got[false], got[true])
		}
	})
}
