package paper

import (
	"testing"

	"tradecraft/internal/series"
)

func pf(v float64) *float64 { return &v }

// a stop limit whose stop is hit fills at its limit, a price the bar never reached.
func TestAStopLimitFillsAtTheStopWhenItsLimitIsThrough(t *testing.T) {
	a := Fresh(0)
	a.Place(Order{Symbol: "X", Side: Buy, Type: StopLimit, StopPrice: pf(105), Price: pf(106), Qty: 1}, 100, 1, series.Freshness{})
	ex := a.OnBar("X", series.Candle{Time: 60, Open: 100, High: 105.5, Low: 100, Close: 105}, series.Freshness{})
	for _, x := range ex {
		if x.Price > 105.5 {
			t.Errorf("WRONG PRICE: filled at %v, bar high 105.5", x.Price)
		}
	}
	t.Logf("%+v", ex)
}

// brackets: limit entry with SL/TP; one bar hits entry then SL.
func TestAnEntryAndItsStopInOneBar(t *testing.T) {
	a := Fresh(0)
	_, err := a.Place(Order{Symbol: "X", Side: Buy, Type: Limit, Price: pf(95), Qty: 10, Bracket: Bracket{StopLoss: pf(90), TakeProfit: pf(110)}}, 100, 1, series.Freshness{})
	if err != nil {
		t.Fatal(err)
	}
	ex := a.OnBar("X", series.Candle{Time: 60, Open: 100, High: 101, Low: 89, Close: 92}, series.Freshness{})
	t.Logf("fills %+v orders %+v balance %v pos %+v", ex, a.Orders, a.Balance, a.Positions)
	if len(ex) != 2 || len(a.Orders) != 0 || a.Positions["X"].Qty != 0 {
		t.Errorf("entry then stop in one bar")
	}
}

// two brackets on one fill: fees, realized, equity like TradingView.
func TestFixedCommissionNumbers(t *testing.T) {
	a := Fresh(0)
	a.Commission = &Commission{Kind: "fixed", Value: 1}
	a.Place(Order{Symbol: "X", Side: Buy, Type: Market, Qty: 10}, 100, 1, series.Freshness{})
	a.Place(Order{Symbol: "X", Side: Sell, Type: Market, Qty: 4}, 110, 2, series.Freshness{})
	eq := a.Equity(func(string) (float64, bool) { return 120, true })
	t.Logf("balance %v pos %+v equity %v hist %+v", a.Balance, a.Positions, eq, a.History)
	if eq != 100000-2+40+6*20 {
		t.Errorf("equity %v", eq)
	}
}
