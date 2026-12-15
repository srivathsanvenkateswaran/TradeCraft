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

// An order counts toward the cap with its brackets, a market order's too.
func TestBracketsCountTowardTheCap(t *testing.T) {
	a := Fresh(0)
	for i := range 400 {
		if _, err := a.Place(Order{Symbol: "X", Side: Buy, Type: Market, Qty: 0.001, Bracket: Bracket{StopLoss: pf(50), TakeProfit: pf(150)}}, 100, int64(i+1), none); err != nil {
			break
		}
	}
	if n := len(a.Orders); n > MaxWorkingOrders {
		t.Errorf("%d working orders after market orders with brackets", n)
	}
	b := Fresh(1e9)
	for i := range MaxWorkingOrders - 1 {
		b.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(1), Qty: 1}, 100, int64(i+1), none)
	}
	b.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(90), Qty: 1, Bracket: Bracket{StopLoss: pf(50), TakeProfit: pf(150)}}, 100, 1e6, none)
	if n := len(b.Orders); n > MaxWorkingOrders {
		t.Errorf("a bracketed limit took the account to %d working orders", n)
	}
}

// After a gap, an order placed inside a missed bar acts on that bar's close, which came after it, and not on
// its path.
func TestAnOrderPlacedInsideAMissedBarActsOnItsClose(t *testing.T) {
	a := Fresh(0)
	a.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(95), Qty: 1}, 100, 60_000+20_000, none) // placed 20 s into the 60 bar
	ex := a.OnBars("X", []series.Candle{
		{Time: 60, Open: 100, High: 100, Low: 90, Close: 94},
		{Time: 120, Open: 96, High: 97, Low: 96, Close: 96},
	}, none, true)
	if len(ex) != 1 || ex[0].Price != 94 {
		t.Errorf("fills %+v: want one at the bar's close, 94", ex)
	}
}

// A followed-symbol cap that the next order would pass is refused before anything is asked of a source.
func TestCanFollow(t *testing.T) {
	a := Fresh(1e12)
	for i := range MaxSymbols {
		a.Place(Order{Symbol: fmt.Sprint("S", i), Side: Buy, Type: Limit, Price: pf(1), Qty: 1}, 100, int64(i+1), none)
	}
	if err := a.CanFollow("NEW"); !errors.Is(err, ErrRejected) {
		t.Errorf("a new symbol: %v", err)
	}
	if err := a.CanFollow("S3"); err != nil {
		t.Errorf("a symbol it follows: %v", err)
	}
}
