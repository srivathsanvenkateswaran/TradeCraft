package paper

import (
	"errors"
	"strings"
	"testing"

	"tradecraft/internal/series"
)

var live = series.Freshness{Kind: series.Live}

func TestLimitAndStopTrigger(t *testing.T) {
	a := Fresh(1000000)
	mustPlace(t, a, market(btc, Buy, 5), 100, 0) // a position for the sells to reduce
	limBuy := Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(95)}
	limSell := Order{Symbol: btc, Side: Sell, Type: Limit, Qty: 1, Price: f64(105)}
	stopBuy := Order{Symbol: btc, Side: Buy, Type: Stop, Qty: 1, Price: f64(110)}
	stopSell := Order{Symbol: btc, Side: Sell, Type: Stop, Qty: 1, Price: f64(90)}
	for _, o := range []Order{limBuy, limSell, stopBuy, stopSell} {
		if ex := mustPlace(t, a, o, 100, 1); len(ex) != 0 {
			t.Fatalf("%s %s filled at placement", o.Side, o.Type)
		}
	}
	// One that this model doesn't know stays and never fills.
	a.Orders = append(a.Orders, Order{ID: "x", Symbol: btc, Side: Buy, Type: "trailing", Qty: 1, Price: f64(1000)})

	if ex := a.OnPrice(btc, 96, 2, live); len(ex) != 0 {
		t.Errorf("96 filled %+v", ex)
	}
	check := func(px float64, side Side, at float64) {
		t.Helper()
		ex := a.OnPrice(btc, px, 3, live)
		if len(ex) != 1 || ex[0].Side != side || ex[0].Price != at {
			t.Errorf("at %v: %+v, want one %s at %v", px, ex, side, at)
		}
	}
	check(94, Buy, 94)    // a live price through a limit fills it there, the better price (measurements 50.1)
	check(106, Sell, 106) // the same for a sell
	check(111, Buy, 111)  // a stop at the price that reached it
	check(89, Sell, 89)
	if len(a.Orders) != 1 || a.Orders[0].ID != "x" {
		t.Errorf("left: %+v", a.Orders)
	}
	if a.Orders[0].Type != "trailing" {
		t.Errorf("the unknown order changed: %+v", a.Orders[0])
	}
	// A limit already through at placement fills at once, at the better price.
	ex := mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(101)}, 100, 4)
	if len(ex) != 1 || ex[0].Price != 100 {
		t.Errorf("a marketable limit: %+v", ex)
	}
	ex = mustPlace(t, a, Order{Symbol: btc, Side: Sell, Type: Stop, Qty: 1, Price: f64(101)}, 100, 4)
	if len(ex) != 1 || ex[0].Price != 100 {
		t.Errorf("a stop already through: %+v", ex)
	}
	if ex := a.OnPrice("US:OTHER", 1, 5, live); len(ex) != 0 {
		t.Errorf("another symbol's price filled %+v", ex)
	}
}

func TestStopLimitBecomesALimit(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: StopLimit, Qty: 1, StopPrice: f64(110), Price: f64(111)}, 100, 1)
	if ex := a.OnPrice(btc, 112, 2, live); len(ex) != 0 {
		t.Fatalf("112 filled a limit at 111: %+v", ex)
	}
	o := a.Orders[0]
	if o.Type != Limit || *o.Price != 111 || o.StopPrice != nil {
		t.Fatalf("the triggered stop limit is %+v", o)
	}
	if ex := a.OnPrice(btc, 110.9, 3, live); len(ex) != 1 || ex[0].Price != 110.9 {
		t.Errorf("110.9: %+v", ex)
	}
	if _, err := a.Place(Order{Symbol: btc, Side: Buy, Type: StopLimit, Qty: 1, Price: f64(111)}, 100, 4, live); err == nil {
		t.Errorf("a stop limit without its stop price was placed")
	}
}

func TestAWickFillsALimit(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, market(btc, Buy, 1), 99, 1)
	mustPlace(t, a, Order{Symbol: btc, Side: Sell, Type: Limit, Qty: 1, Price: f64(101)}, 99, 1)
	prev := series.Candle{Time: 60, Open: 99, High: 100, Low: 98.5, Close: 99.5}
	if ex := a.OnForming(btc, prev, series.Candle{Time: 60, Open: 99, High: 100.8, Low: 98.5, Close: 100.2}, 70000, live); len(ex) != 0 {
		t.Fatalf("a high of 100.8 filled %+v", ex)
	}
	prev.High = 100.8
	ex := a.OnForming(btc, prev, series.Candle{Time: 60, Open: 99, High: 101.5, Low: 98.5, Close: 100.2}, 70000, live)
	if len(ex) != 1 || ex[0].Price != 101 || ex[0].Side != Sell {
		t.Errorf("a wick to 101.5: %+v", ex)
	}
	// A new bar is its whole path.
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(97)}, 100, 2)
	ex = a.OnForming(btc, series.Candle{Time: 60, Close: 100, High: 101.5, Low: 98.5}, series.Candle{Time: 120, Open: 100, High: 100.5, Low: 96, Close: 99}, 130000, live)
	if len(ex) != 1 || ex[0].Price != 97 {
		t.Errorf("a new bar's low: %+v", ex)
	}
}

func TestModifyCancelAndReverse(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, Order{ID: "e", Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(95), Bracket: Bracket{StopLoss: f64(90)}}, 100, 1)
	if err := a.Modify("e", Order{Price: f64(96), Qty: 2}); err != nil {
		t.Fatal(err)
	}
	if *a.Orders[0].Price != 96 || a.Orders[0].Qty != 2 || a.Orders[1].Qty != 2 {
		t.Errorf("modified: %+v", a.Orders)
	}
	if err := a.Modify("nope", Order{Qty: 1}); err == nil {
		t.Errorf("modifying an order that isn't there")
	}
	if err := a.Cancel("e"); err != nil || len(a.Orders) != 0 {
		t.Errorf("cancel: %v, %+v", err, a.Orders)
	}
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 3, Bracket: Bracket{StopLoss: f64(90)}}, 100, 2)
	ex, err := a.Reverse(btc, 101, 3, live)
	if err != nil || len(ex) != 1 || ex[0].Qty != 6 || a.Positions[btc].Qty != -3 || len(a.Orders) != 0 {
		t.Errorf("reverse: %+v %v %+v %+v", ex, err, a.Positions, a.Orders)
	}
}

// A live price that reaches a limit through it fills it at that better price; a wick between two updates,
// which the market went through, fills it at its own (measurements 50.1, item 2 of 50.4).
func TestALiveLimitFillsAtTheBetterPrice(t *testing.T) {
	a := Fresh(1000000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.2, Price: f64(45769.41)}, 45775, 1)
	prev := series.Candle{Time: 60, Open: 45775, High: 45780, Low: 45770, Close: 45772}
	// The next update's price is 45,769.34, the bar's new low: TradingView's fill, 0.07 better.
	ex := a.OnForming(btc, prev, series.Candle{Time: 60, Open: 45775, High: 45780, Low: 45769.34, Close: 45769.34}, 61000, live)
	if len(ex) != 1 || ex[0].Price != 45769.34 {
		t.Fatalf("the limit reached through it: %+v", ex)
	}
	// A wick to 45,760 that came back to 45,765: the market went through 45,764 on the way, which fills there.
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.2, Price: f64(45764)}, 45769.34, 2)
	prev = series.Candle{Time: 60, Open: 45775, High: 45780, Low: 45769.34, Close: 45769.34}
	ex = a.OnForming(btc, prev, series.Candle{Time: 60, Open: 45775, High: 45780, Low: 45760, Close: 45765}, 62000, live)
	if len(ex) != 1 || ex[0].Price != 45764 {
		t.Fatalf("a wick through the limit: %+v", ex)
	}
	// A sell limit that the close passed without a new high fills at the close.
	mustPlace(t, a, Order{Symbol: btc, Side: Sell, Type: Limit, Qty: 0.2, Price: f64(45770)}, 45765, 3)
	prev = series.Candle{Time: 60, Open: 45775, High: 45780, Low: 45760, Close: 45765}
	ex = a.OnForming(btc, prev, series.Candle{Time: 60, Open: 45775, High: 45780, Low: 45760, Close: 45771.5}, 63000, live)
	if len(ex) != 1 || ex[0].Price != 45771.5 {
		t.Fatalf("a close through a sell limit: %+v", ex)
	}
}

// TradingView's paper account refuses NSE symbols ("Non-tradable symbol"): an order that opens one is refused,
// one that only closes a position already held is not.
func TestNSEIsNonTradable(t *testing.T) {
	a := Fresh(100000)
	a.Market = TermsOf
	a.SetRate("INR", Rate{Rate: 0.012, Time: 1_000})
	_, err := a.PlaceAt(market("NSE:RELIANCE", Buy, 1), Price{Last: 1400}, 1_000, live)
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), NonTradable) {
		t.Fatalf("a buy of NSE:RELIANCE: %v, want %q", err, NonTradable)
	}
	if len(a.Positions) != 0 {
		t.Errorf("positions after the refusal: %v", a.Positions)
	}
	if Tradable("NSE:RELIANCE") || !Tradable("NASDAQ:AAPL") || !Tradable("BSE:RELIANCE") {
		t.Errorf("Tradable: NSE %v, NASDAQ %v, BSE %v", Tradable("NSE:RELIANCE"), Tradable("NASDAQ:AAPL"), Tradable("BSE:RELIANCE"))
	}
	// A position held from before is still closed.
	a.Positions["NSE:TCS"] = Position{Qty: 2, Avg: 3000, Currency: "INR", Leverage: 1}
	if _, err := a.PlaceAt(market("NSE:TCS", Sell, 2), Price{Last: 3100}, 2_000, live); err != nil {
		t.Errorf("closing a held NSE position: %v", err)
	}
}
