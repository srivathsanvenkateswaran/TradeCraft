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

// While the market is closed a marketable limit doesn't fill at once at the last close, and a limit moved
// through that close (MarketableAt) doesn't either: nothing trades until the next session.
func TestNothingFillsAtOnceWhileClosed(t *testing.T) {
	const aapl = "US:AAPL"
	sat := int64(1_766_800_000_000)
	a := Fresh(100000)
	closed := Price{Last: 337.76, Waits: true}
	ex, err := a.PlaceAt(Order{Symbol: aapl, Side: Buy, Type: Limit, Qty: 1, Price: f64(340)}, closed, sat, live)
	if err != nil || len(ex) != 0 || len(a.Orders) != 1 {
		t.Fatalf("a marketable limit while closed: %+v, %v, orders %+v", ex, err, a.Orders)
	}
	id := a.Orders[0].ID
	if ex := a.MarketableAt(id, closed, sat+1, live); len(ex) != 0 {
		t.Errorf("MarketableAt filled %+v while closed", ex)
	}
	if ex := a.MarketableAt(id, Price{Last: 337.76}, sat+2, live); len(ex) != 1 {
		t.Errorf("MarketableAt with the market open filled %+v, want the limit", ex)
	}
}

// A waiting market order is a working order: it counts toward MaxWorkingOrders.
func TestAWaitingMarketOrderCountsAsWorking(t *testing.T) {
	a := Fresh(1e12)
	for i := 0; i < MaxWorkingOrders-1; i++ {
		if _, err := a.PlaceAt(Order{Symbol: "US:AAPL", Side: Buy, Type: Limit, Qty: 1, Price: f64(1)}, Price{Last: 337}, int64(i+1), live); err != nil {
			t.Fatal(err)
		}
	}
	closed := Price{Last: 337, Waits: true}
	if _, err := a.PlaceAt(market("US:AAPL", Buy, 1), closed, 1000, live); err != nil {
		t.Fatalf("the 500th working order: %v", err)
	}
	if _, err := a.PlaceAt(market("US:AAPL", Buy, 1), closed, 1001, live); err == nil {
		t.Errorf("a waiting market order past MaxWorkingOrders was placed")
	}
}

// A bar that ended before an order was placed, seen again by a poll, doesn't act on it.
func TestARepeatedBarDoesntActOnALaterOrder(t *testing.T) {
	const aapl = "US:AAPL"
	friday := series.Candle{Time: 1_766_700_000, Open: 337, High: 338, Low: 336, Close: 337.76}
	end := (friday.Time + 60) * 1000
	a := Fresh(100000)
	if _, err := a.PlaceAt(Order{Symbol: aapl, Side: Buy, Type: Limit, Qty: 1, Price: f64(340)}, Price{Last: 345}, end+5000, live); err != nil {
		t.Fatal(err)
	}
	if ex := a.OnFormingBy(aapl, friday, friday, end+6000, live, end); len(ex) != 0 {
		t.Errorf("the repeated bar filled %+v", ex)
	}
	if ex := a.OnPriceBy(aapl, friday.Close, end+6000, live, end); len(ex) != 0 {
		t.Errorf("the repeated bar's close filled %+v", ex)
	}
	if ex := a.OnForming(aapl, friday, friday, end+7000, live); len(ex) != 1 {
		t.Errorf("without the bar's end the limit through it fills: %+v", ex)
	}
}
