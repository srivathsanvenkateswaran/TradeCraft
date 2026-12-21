package paper

import (
	"testing"

	"tradecraft/internal/series"
)

// A US stock's market order placed while its market is closed waits, and fills at the first price of the
// next session: a bar that opened after it was placed, or the first pre-market price (OnOpen).
func TestAMarketOrderWaitsForTheNextSession(t *testing.T) {
	const aapl = "US:AAPL"
	sat := int64(1_766_800_000_000) // a Saturday, Unix ms
	a := Fresh(100000)
	ex, err := a.PlaceAt(Order{Symbol: aapl, Side: Buy, Type: Market, Qty: 10, Bracket: Bracket{StopLoss: f64(300)}},
		Price{Last: 337.76, Waits: true}, sat, live)
	if err != nil || len(ex) != 0 {
		t.Fatalf("placed while closed: %+v, %v; want it to wait", ex, err)
	}
	if !a.AtOpen(aapl) || len(a.Orders) != 2 {
		t.Fatalf("orders %+v: want the market order and its stop loss working", a.Orders)
	}
	if !a.Waiting(a.Orders[1].ID) {
		t.Errorf("the stop loss is active before its entry filled")
	}
	friday := series.Candle{Time: sat/1000 - 86400, Open: 337, High: 338, Low: 336, Close: 337.76}
	if ex := a.OnForming(aapl, friday, friday, sat+60000, live); len(ex) != 0 {
		t.Fatalf("Friday's last bar again filled %+v", ex)
	}
	if ex := a.OnPrice(aapl, 337.76, sat+60000, live); len(ex) != 0 {
		t.Fatalf("a price while closed filled %+v", ex)
	}
	monday := series.Candle{Time: sat/1000 + 2*86400, Open: 341.10, High: 342, Low: 340, Close: 341.50}
	ex = a.OnForming(aapl, friday, monday, monday.Time*1000+30000, live)
	if len(ex) != 1 || ex[0].Price != 341.10 || ex[0].Side != Buy {
		t.Fatalf("Monday's first bar filled %+v, want a buy at its open 341.10", ex)
	}
	if a.AtOpen(aapl) || a.Positions[aapl].Qty != 10 {
		t.Errorf("after the open: waiting %v, position %+v", a.AtOpen(aapl), a.Positions[aapl])
	}
	if len(a.Orders) != 1 || a.Waiting(a.Orders[0].ID) {
		t.Errorf("the stop loss isn't active after the entry filled: %+v", a.Orders)
	}
}

func TestAWaitingOrderFillsAtThePreMarketsFirstPrice(t *testing.T) {
	const aapl = "US:AAPL"
	sat := int64(1_766_800_000_000)
	a := Fresh(100000)
	mustPlace(t, a, market(aapl, Buy, 10), 330, sat-1)
	if _, err := a.PlaceAt(market(aapl, Sell, 4), Price{Last: 337.76, Waits: true}, sat, live); err != nil {
		t.Fatal(err)
	}
	if ex := a.OnOpen(aapl, Price{Last: 339.20}, sat-1, live); len(ex) != 0 {
		t.Fatalf("a price from before the order filled %+v", ex)
	}
	ex := a.OnOpen(aapl, Price{Last: 339.20, Bid: 339.10, Ask: 339.30}, sat+2*86400_000, live)
	if len(ex) != 1 || ex[0].Price != 339.10 || ex[0].Side != Sell {
		t.Fatalf("the pre-market's first price filled %+v, want a sell at the bid 339.10", ex)
	}
	if a.Positions[aapl].Qty != 6 {
		t.Errorf("position %+v, want 6 left", a.Positions[aapl])
	}
}

// Replay and every market that isn't closed fill a market order at once, as before.
func TestAMarketOrderFillsAtOnceWhenTheMarketIsntClosed(t *testing.T) {
	a := Fresh(100000)
	ex, err := a.PlaceAt(market("US:AAPL", Buy, 1), Price{Last: 337.67}, 1, live)
	if err != nil || len(ex) != 1 || ex[0].Price != 337.67 || a.AtOpen("US:AAPL") {
		t.Fatalf("%+v, %v: want a fill at 337.67", ex, err)
	}
}
