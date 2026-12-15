package alerts_test

import (
	"context"
	"testing"

	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// The alert checker's bars wait at the alerts' priority, behind a chart on screen, live polls and the
// watchlist (the data design's order).
func TestTheCheckerAsksAtTheAlertsPriority(t *testing.T) {
	m := setup(t)
	var got []providers.Priority
	m.Candles = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
		got = append(got, providers.PriorityOf(ctx))
		return rising(60), nil
	}
	add(t, m, `{"symbol":"BTCUSDT","tf":"1D","conditions":[{"left":"close","op":">","right":1}]}`)
	if err := m.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("the checker asked for no bars")
	}
	for _, p := range got {
		if p != providers.PriorityAlerts {
			t.Fatalf("asked at priority %d, want PriorityAlerts (%d)", p, providers.PriorityAlerts)
		}
	}
}
