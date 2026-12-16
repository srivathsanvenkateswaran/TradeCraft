package paper

import (
	"testing"

	"tradecraft/internal/series"
)

func TestBracketsComeWithTheParentsFill(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 2, Price: f64(95), Bracket: Bracket{TakeProfit: f64(105), StopLoss: f64(90)}}, 100, 1)
	if len(a.Orders) != 3 {
		t.Fatalf("orders: %+v", a.Orders)
	}
	parent := a.Orders[0]
	for _, c := range a.Orders[1:] {
		if !c.IsBracket || c.Parent != parent.ID || c.OCO == "" || c.OCO != a.Orders[1].OCO || c.Qty != 2 || c.Side != Sell {
			t.Errorf("a bracket order is %+v", c)
		}
	}
	if a.Orders[1].Note != "stop loss" && a.Orders[2].Note != "stop loss" {
		t.Errorf("no stop loss: %+v", a.Orders)
	}
	if ex := a.OnPrice(btc, 106, 2, live); len(ex) != 0 {
		t.Fatalf("a take profit filled before its parent: %+v", ex)
	}
	if ex := a.OnPrice(btc, 94, 3, live); len(ex) != 1 || ex[0].Price != 95 {
		t.Fatalf("the entry: %+v", ex)
	}
	if len(a.Orders) != 2 {
		t.Fatalf("after the entry: %+v", a.Orders)
	}
	if ex := a.OnPrice(btc, 106, 4, live); len(ex) != 1 || ex[0].Price != 105 || ex[0].Note != "take profit" {
		t.Errorf("the take profit: %+v", ex)
	}
	if len(a.Orders) != 0 || len(a.Positions) != 0 {
		t.Errorf("left: %+v %+v", a.Orders, a.Positions)
	}
	// A market entry's brackets have no parent, as today's browser makes them.
	mustPlace(t, a, Order{Symbol: btc, Side: Sell, Type: Market, Qty: 1, Bracket: Bracket{StopLoss: f64(110)}}, 100, 5)
	if len(a.Orders) != 1 || a.Orders[0].Parent != "" || a.Orders[0].OCO != "" || a.Orders[0].Side != Buy || a.Orders[0].Type != Stop {
		t.Errorf("a market entry's stop loss: %+v", a.Orders)
	}
	// A bracket on the wrong side is refused.
	if _, err := a.Place(Order{Symbol: btc, Side: Buy, Type: Market, Qty: 1, Bracket: Bracket{TakeProfit: f64(90)}}, 100, 6, live); err == nil {
		t.Errorf("a take profit under a buy's price was placed")
	}
}

func TestOCOCancelsTheOther(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 1, Bracket: Bracket{TakeProfit: f64(110), StopLoss: f64(90)}}, 100, 1)
	if len(a.Orders) != 2 {
		t.Fatalf("orders: %+v", a.Orders)
	}
	ex := a.OnPrice(btc, 89, 2, live)
	if len(ex) != 1 || ex[0].Price != 89 || ex[0].Note != "stop loss" {
		t.Errorf("the stop loss: %+v", ex)
	}
	if len(a.Orders) != 0 || len(a.Positions) != 0 {
		t.Errorf("left: %+v %+v", a.Orders, a.Positions)
	}
}

func TestSyncBracketsIsPaperJs(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 10, Bracket: Bracket{TakeProfit: f64(110), StopLoss: f64(90)}}, 100, 1)
	// Scaling out shrinks the stop and the target to what is left.
	if _, err := a.ClosePosition(btc, 4, 100, 2, live); err != nil {
		t.Fatal(err)
	}
	for _, o := range a.Orders {
		near(t, o.Note+" qty", o.Qty, 6)
	}
	// An exit on the side that doesn't close the position goes.
	a.Orders = append(a.Orders, Order{ID: "wrong", Symbol: btc, Side: Buy, Type: Stop, Qty: 1, Price: f64(120), Note: "stop loss"})
	a.SyncBrackets(btc)
	for _, o := range a.Orders {
		if o.ID == "wrong" {
			t.Errorf("a buy exit of a long stayed")
		}
	}
	// Closing the position removes them.
	if _, err := a.ClosePosition(btc, 0, 100, 3, live); err != nil {
		t.Fatal(err)
	}
	if len(a.Orders) != 0 {
		t.Errorf("after closing: %+v", a.Orders)
	}
	// An exit whose parent is still working is left alone.
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 3, Price: f64(95), Bracket: Bracket{TakeProfit: f64(110), StopLoss: f64(90)}}, 100, 4)
	a.SyncBrackets(btc)
	if len(a.Orders) != 3 {
		t.Errorf("a working entry's exits were touched: %+v", a.Orders)
	}
	// Orders of another symbol, and those that aren't exits, are left alone.
	mustPlace(t, a, Order{Symbol: "US:X", Side: Sell, Type: Limit, Qty: 3, Price: f64(200)}, 100, 5)
	a.SyncBrackets("US:X")
	if len(a.Orders) != 4 {
		t.Errorf("a plain order went: %+v", a.Orders)
	}
}

func TestABarThroughBothBracketsFillsTheNearer(t *testing.T) {
	cases := []struct {
		name  string
		bar   series.Candle
		price float64
		note  string
	}{
		{"the high is nearer the open", series.Candle{Time: 60, Open: 100.5, High: 105, Low: 94, Close: 100}, 104, "take profit"},
		{"the low is nearer the open", series.Candle{Time: 60, Open: 99, High: 105, Low: 94, Close: 100}, 95, "stop loss"},
		{"it opens under the stop", series.Candle{Time: 60, Open: 93, High: 105, Low: 92, Close: 100}, 93, "stop loss"},
		{"it opens over the target", series.Candle{Time: 60, Open: 106, High: 107, Low: 94, Close: 100}, 106, "take profit"},
	}
	for _, c := range cases {
		a := Fresh(100000)
		mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 1, Bracket: Bracket{TakeProfit: f64(104), StopLoss: f64(95)}}, 100, 1)
		ex := a.OnBar(btc, c.bar, live)
		if len(ex) != 1 || ex[0].Price != c.price || ex[0].Note != c.note {
			t.Errorf("%s: %+v, want the %s at %v", c.name, ex, c.note, c.price)
		}
		if len(a.Orders) != 0 {
			t.Errorf("%s: the other is left: %+v", c.name, a.Orders)
		}
		if ex[0].Time != 60000 {
			t.Errorf("%s: filled at %d, want the bar's time in ms", c.name, ex[0].Time)
		}
	}
	// Bars after a gap say so.
	a := Fresh(100000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(95)}, 100, 1)
	ex := a.OnBars(btc, []series.Candle{{Time: 60, Open: 100, High: 101, Low: 99, Close: 100}, {Time: 120, Open: 100, High: 100, Low: 94, Close: 96}}, live, true)
	if len(ex) != 1 || !ex[0].AfterGap || ex[0].Time != 120000 || !a.History[0].AfterGap {
		t.Errorf("after a gap: %+v", ex)
	}
}
