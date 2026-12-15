package paper

import (
	"errors"
	"fmt"
	"testing"

	"tradecraft/internal/series"
)

var none = series.Freshness{}

func TestModifyChecksBuyingPower(t *testing.T) {
	a := Fresh(1000)
	if _, err := a.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(10), Qty: 1}, 20, 1, none); err != nil {
		t.Fatal(err)
	}
	if err := a.Modify(a.Orders[0].ID, Order{Qty: 1e6}); !errors.Is(err, ErrRejected) {
		t.Errorf("a quantity past the buying power: %v", err)
	}
	if a.Orders[0].Qty != 1 {
		t.Errorf("a refused Modify changed the order: qty %v", a.Orders[0].Qty)
	}
	if err := a.Modify(a.Orders[0].ID, Order{Qty: 50}); err != nil {
		t.Errorf("a quantity within it: %v", err)
	}
}

func TestTheAccountHasLimits(t *testing.T) {
	a := Fresh(1e12)
	for i := range MaxWorkingOrders {
		if _, err := a.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(1), Qty: 1}, 100, int64(i+1), none); err != nil {
			t.Fatalf("order %d: %v", i, err)
		}
	}
	if _, err := a.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(1), Qty: 1}, 100, 1e6, none); !errors.Is(err, ErrRejected) {
		t.Errorf("order %d: %v", MaxWorkingOrders+1, err)
	}
	b := Fresh(1e12)
	for i := range MaxSymbols {
		if _, err := b.Place(Order{Symbol: fmt.Sprint("S", i), Side: Buy, Type: Limit, Price: pf(1), Qty: 1}, 100, int64(i+1), none); err != nil {
			t.Fatalf("symbol %d: %v", i, err)
		}
	}
	if _, err := b.Place(Order{Symbol: "NEW", Side: Buy, Type: Limit, Price: pf(1), Qty: 1}, 100, 1e6, none); !errors.Is(err, ErrRejected) {
		t.Errorf("symbol %d: %v", MaxSymbols+1, err)
	}
	if _, err := b.Place(Order{Symbol: "S5", Side: Buy, Type: Limit, Price: pf(1), Qty: 1}, 100, 1e6+1, none); err != nil {
		t.Errorf("another order on a symbol it follows: %v", err)
	}
}

func TestACIDOutlivesTheHistory(t *testing.T) {
	a := Fresh(0)
	a.Place(Order{Symbol: "X", Side: Buy, Type: Market, Qty: 1, CID: "k"}, 10, 1, none)
	for i := range 600 {
		side := Buy
		if i%2 == 1 {
			side = Sell
		}
		a.Place(Order{Symbol: "X", Side: side, Type: Market, Qty: 1}, 10, int64(i+2), none)
	}
	if ex, _ := a.Place(Order{Symbol: "X", Side: Buy, Type: Market, Qty: 1, CID: "k"}, 10, 1000, none); len(ex) != 0 {
		t.Error("a retry after 600 newer fills filled again")
	}
	a.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(5), Qty: 1, CID: "c"}, 10, 1001, none)
	a.Cancel(a.Orders[len(a.Orders)-1].ID)
	a.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(5), Qty: 1, CID: "c"}, 10, 1002, none)
	if len(a.Orders) != 0 {
		t.Error("a retry of a cancelled order placed it again")
	}
	a.Reset(0)
	if ex, _ := a.Place(Order{Symbol: "X", Side: Buy, Type: Market, Qty: 1, CID: "k"}, 10, 1003, none); len(ex) != 0 {
		t.Error("a retry after a reset filled again")
	}
	b := a.Clone()
	raw, _ := b.MarshalJSON()
	var c Account
	if err := c.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	if ex, _ := c.Place(Order{Symbol: "X", Side: Buy, Type: Market, Qty: 1, CID: "k"}, 10, 1004, none); len(ex) != 0 {
		t.Error("the client ids aren't kept in the account's JSON")
	}
}
