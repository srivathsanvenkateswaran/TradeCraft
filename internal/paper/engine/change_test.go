package engine_test

import (
	"errors"
	"strings"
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

// Every change the engine writes goes up a revision, which a copy of the account carries, so that a window
// can tell an older answer from a newer one; a retry that changes nothing keeps it.
func TestEveryChangeGoesUpARevision(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if a := r.e.Account(); a.Rev() != 0 {
		rev := a.Rev()
		t.Fatalf("a fresh account is at revision %d", rev)
	}
	o := paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1, CID: "tc-one"}
	a, err := r.e.Place(o)
	if err != nil {
		t.Fatal(err)
	}
	if saved := r.saved(t); a.Rev() != 1 || saved.Rev() != 1 {
		t.Errorf("after one change the answer is at %d and the file at %d, want 1", a.Rev(), saved.Rev())
	}
	if a, _ = r.e.Place(o); a.Rev() != 1 {
		t.Errorf("a retry moved the revision to %d", a.Rev())
	}
	if a, _ = r.e.Cancel(a.Orders[0].ID); a.Rev() != 2 {
		t.Errorf("a cancel left the revision at %d, want 2", a.Rev())
	}
	if a, _ = r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(90), Qty: 1}); a.Rev() != 3 {
		t.Errorf("a second order left the revision at %d, want 3", a.Rev())
	}
	if a, _ = r.e.Reset(0); a.Rev() != 4 {
		t.Errorf("a reset left the revision at %d, want 4", a.Rev())
	}
}

// The live account is TradingView's paper account, which doesn't trade NSE's symbols.
func TestTheLiveAccountRefusesNSE(t *testing.T) {
	r := newRig(t)
	r.src.set("NSE:RELIANCE", flat(t0, 1400))
	_, err := r.e.Place(paper.Order{Symbol: "NSE:RELIANCE", Side: paper.Buy, Type: paper.Limit, Price: ptr(1300), Qty: 1})
	if !errors.Is(err, paper.ErrRejected) || !strings.Contains(err.Error(), paper.NonTradable) {
		t.Errorf("a limit buy of NSE:RELIANCE on the live account: %v", err)
	}
	if a := r.e.Account(); len(a.Orders) != 0 {
		t.Errorf("orders after the refusal: %+v", a.Orders)
	}
}
