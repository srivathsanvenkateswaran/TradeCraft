package engine_test

import (
	"errors"
	"sync"
	"testing"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

// A panel hears of every change of the account, with the fills that made it: a working order placed or
// cancelled has none, and a fill from the stream has its execution.
func TestOnChangeTellsOfEveryChange(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	type told struct {
		orders, fills int
	}
	var mu sync.Mutex
	var got []told
	stop := r.e.OnChange(func(a paper.Account, ex []paper.Execution) {
		mu.Lock()
		got = append(got, told{len(a.Orders), len(ex)})
		mu.Unlock()
	})
	a, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0, 100, 100, 94, 96)}})
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Sell, Type: paper.Limit, Price: ptr(120), Qty: 1}); err != nil {
		t.Fatal(err)
	}
	b := r.e.Account()
	if _, err := r.e.Cancel(b.Orders[0].ID); err != nil {
		t.Fatal(err)
	}
	stop()
	if _, err := r.e.Reset(0); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []told{{1, 0}, {0, 1}, {1, 0}, {0, 0}}
	if len(got) != len(want) {
		t.Fatalf("told %+v, want %+v (the first order was %s)", got, want, a.Orders[0].ID)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("change %d told %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TradingView's Commission Settings: a percent of the order's value, a fixed amount an order or an amount a
// unit, saved with the account and kept by a reset.
func TestSetCommission(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.SetCommission(&paper.Commission{Kind: "perContract", Value: 0.5}); err != nil {
		t.Fatal(err)
	}
	a, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 4})
	if err != nil {
		t.Fatal(err)
	}
	if a.History[0].Fee != 2 {
		t.Errorf("4 units at 0.5 a unit cost a fee of %v", a.History[0].Fee)
	}
	if c := r.saved(t).Commission; c == nil || c.Kind != "perContract" || c.Value != 0.5 {
		t.Errorf("the file has the commission %+v", c)
	}
	for _, bad := range []*paper.Commission{{Kind: "tips", Value: 1}, {Kind: "percent", Value: -1}, {Kind: "percent", Value: 101}} {
		if _, err := r.e.SetCommission(bad); !errors.Is(err, paper.ErrInvalid) {
			t.Errorf("%+v was answered %v, want it refused", bad, err)
		}
	}
	// None is the account's own fee again, as today's browser version keeps it.
	if a, err := r.e.SetCommission(nil); err != nil || a.Commission != nil {
		t.Errorf("no commission: %+v, %v", a.Commission, err)
	}
}
