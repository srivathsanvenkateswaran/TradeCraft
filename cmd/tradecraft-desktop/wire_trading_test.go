package main

import (
	"context"
	"strings"
	"sync"
	"testing"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// quietFeed is a hub that never brings a price.
type quietFeed struct{}

func (quietFeed) Subscribe(hub.Sub, providers.Priority, func(hub.Update)) func() { return func() {} }

// The desktop's paper account is the process's engine itself: what a shell places, moves, cancels and
// closes is the engine's, a refusal has the engine's words, and every change reaches who listens with its
// fills, until they stop.
func TestTheDesktopsTradingIsTheEngines(t *testing.T) {
	st, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := engine.NewWith(st, engine.Options{Feed: quietFeed{}, Candles: func(context.Context, string, string, int) (series.Chart, error) {
		return series.Chart{Candles: []series.Candle{{Time: 60, Open: 100, High: 100, Low: 100, Close: 100}}}, nil
	}})
	t.Cleanup(func() { e.Stop(); st.Close() })
	tr := engineTrading{e}
	ctx := context.Background()
	var mu sync.Mutex
	var told [][2]int // the orders and the fills of each change
	stop := tr.Changed(func(a paper.Account, ex []paper.Execution) {
		mu.Lock()
		told = append(told, [2]int{len(a.Orders), len(ex)})
		mu.Unlock()
	})
	a, err := tr.Place(ctx, paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 3, CID: "c1"})
	if err != nil || a.Positions["X"].Qty != 3 || a.History[0].Price != 100 {
		t.Fatalf("the market order: %+v, %v", a, err)
	}
	px := 90.0
	a, err = tr.Place(ctx, paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: &px, Qty: 1})
	if err != nil || len(a.Orders) != 1 {
		t.Fatalf("the limit order: %+v, %v", a.Orders, err)
	}
	id := a.Orders[0].ID
	px = 91
	if a, err = tr.Modify(ctx, id, paper.Order{Price: &px}); err != nil || *a.Orders[0].Price != 91 {
		t.Errorf("the modify: %+v, %v", a.Orders, err)
	}
	if a, err = tr.Cancel(ctx, id); err != nil || len(a.Orders) != 0 {
		t.Errorf("the cancel: %+v, %v", a.Orders, err)
	}
	if a, err = tr.Close(ctx, "X", 1); err != nil || a.Positions["X"].Qty != 2 {
		t.Errorf("the close: %+v, %v", a.Positions, err)
	}
	if a, err = tr.Reverse(ctx, "X"); err != nil || a.Positions["X"].Qty != -2 {
		t.Errorf("the reverse: %+v, %v", a.Positions, err)
	}
	if a, err = tr.SetCommission(ctx, &paper.Commission{Kind: "fixed", Value: 1}); err != nil || a.Commission == nil {
		t.Errorf("the commission: %+v, %v", a.Commission, err)
	}
	if _, err = tr.Place(ctx, paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 1e9}); err == nil || !strings.Contains(err.Error(), "buying power") {
		t.Errorf("an order past the buying power is answered %v", err)
	}
	stop()
	if a, err = tr.Reset(ctx, 5000); err != nil || a.Balance != 5000 {
		t.Errorf("the reset: %+v, %v", a, err)
	}
	if got, err := tr.Account(ctx); err != nil || got.Balance != 5000 {
		t.Errorf("the account: %+v, %v", got, err)
	}
	mu.Lock()
	defer mu.Unlock()
	want := [][2]int{{0, 1}, {1, 0}, {1, 0}, {0, 0}, {0, 1}, {0, 1}, {0, 0}}
	if len(told) != len(want) {
		t.Fatalf("the listener was told %v, want %v", told, want)
	}
	for i := range want {
		if told[i] != want[i] {
			t.Errorf("change %d told %v, want %v", i, told[i], want[i])
		}
	}
}
