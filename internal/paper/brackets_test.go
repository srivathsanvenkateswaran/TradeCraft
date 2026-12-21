package paper

import (
	"encoding/json"
	"slices"
	"strings"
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
	if ex := a.OnPrice(btc, 94, 3, live); len(ex) != 1 || ex[0].Price != 94 {
		t.Fatalf("the entry: %+v", ex)
	}
	if len(a.Orders) != 2 {
		t.Fatalf("after the entry: %+v", a.Orders)
	}
	if ex := a.OnPrice(btc, 106, 4, live); len(ex) != 1 || ex[0].Price != 106 || ex[0].Note != "take profit" {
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

// exitsOf is symbol's working take profit and stop loss quantities, and how many of each there are.
func exitsOf(a *Account, symbol string) (tp, sl float64, ntp, nsl int) {
	for i := range a.Orders {
		o := &a.Orders[i]
		if o.Symbol != symbol || !isExit(o) || !a.active(o) {
			continue
		}
		switch o.Type {
		case Limit:
			tp, ntp = tp+o.Qty, ntp+1
		case Stop:
			sl, nsl = sl+o.Qty, nsl+1
		}
	}
	return
}

// The dogfood run of 2026-12-21 (S1-6): long 1, a bracketed buy limit for 0.5 fills, then 0.7 is sold. The
// position's take profit and stop loss cover all of it after each step, one of each, so a stop that is hit
// leaves nothing open without one.
func TestBracketsCoverTheWholePositionAfterEveryFill(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 1}, 46000, 1)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.5, Price: f64(45990), Bracket: Bracket{TakeProfit: f64(46500), StopLoss: f64(45500)}}, 46000, 2)
	if ex := a.OnPrice(btc, 45989, 3, live); len(ex) != 1 {
		t.Fatalf("the limit didn't fill: %+v", ex)
	}
	check := func(step string, want float64) {
		t.Helper()
		tp, sl, ntp, nsl := exitsOf(a, btc)
		if ntp != 1 || nsl != 1 || !closeTo(tp, want) || !closeTo(sl, want) {
			t.Errorf("%s: the position is %v, its exits TP %v (%d) and SL %v (%d), want one of each for %v",
				step, a.Positions[btc].Qty, tp, ntp, sl, nsl, want)
		}
	}
	check("after the limit's fill", 1.5)
	if _, err := a.ClosePosition(btc, 0.7, 46000, 4, live); err != nil {
		t.Fatal(err)
	}
	check("after selling 0.7", 0.8)
	// A buy without exits adds to the position: its exits grow with it.
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 0.2}, 46000, 5)
	check("after buying 0.2 more", 1)
	// The stop is hit: nothing is left open.
	a.OnPrice(btc, 45400, 6, live)
	if q := a.Positions[btc].Qty; q != 0 || len(a.Orders) != 0 {
		t.Errorf("after the stop: %v held, orders %+v", q, a.Orders)
	}
}

// Two bracketed entries into one position: the later one's levels are the position's, for all of it, and
// they cancel each other.
func TestALaterBracketedEntryGivesThePositionItsLevels(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 1, Bracket: Bracket{TakeProfit: f64(110), StopLoss: f64(90)}}, 100, 1)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 2, Bracket: Bracket{TakeProfit: f64(120)}}, 100, 2)
	tp, sl, ntp, nsl := exitsOf(a, btc)
	if ntp != 1 || nsl != 1 || tp != 3 || sl != 3 {
		t.Fatalf("exits TP %v (%d) SL %v (%d): %+v", tp, ntp, sl, nsl, a.Orders)
	}
	var oco []string
	for _, o := range a.Orders {
		switch {
		case o.Type == Limit && *o.Price != 120, o.Type == Stop && *o.Price != 90:
			t.Errorf("kept %s at %v", o.Note, *o.Price)
		}
		oco = append(oco, o.OCO)
	}
	if len(oco) != 2 || oco[0] == "" || oco[0] != oco[1] {
		t.Errorf("the two don't cancel each other: %+v", a.Orders)
	}
}

func closeTo(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

// An account saved before exits followed the position (should-fix 1 of the review of 2026-12-21): long 1.5
// with a 0.5 stop and target that cancel each other. Read and synced, they cover all 1.5, so the stop leaves
// nothing open; without the sync it filled 0.5, the other went with it, and 1 was left without an exit.
func TestASavedHalfCoveredPositionIsCoveredWhenRead(t *testing.T) {
	saved := `{"balance":100000,"positions":{"BINANCE:BTCUSDT":{"qty":1.5,"avg":46000}},"orders":[
		{"id":"o2s","symbol":"BINANCE:BTCUSDT","side":"sell","type":"stop","price":45500,"qty":0.5,"bracket":true,"oco":"ocoo2","note":"stop loss","placed":2},
		{"id":"o2t","symbol":"BINANCE:BTCUSDT","side":"sell","type":"limit","price":46500,"qty":0.5,"bracket":true,"oco":"ocoo2","note":"take profit","placed":2}],"history":[]}`
	var a Account
	if err := json.Unmarshal([]byte(saved), &a); err != nil {
		t.Fatal(err)
	}
	if !a.SyncAllBrackets() {
		t.Fatal("the sync changed nothing")
	}
	if tp, sl, ntp, nsl := exitsOf(&a, btc); ntp != 1 || nsl != 1 || tp != 1.5 || sl != 1.5 {
		t.Fatalf("exits TP %v (%d) SL %v (%d)", tp, ntp, sl, nsl)
	}
	if a.SyncAllBrackets() {
		t.Error("a second sync changed something")
	}
	a.OnPrice(btc, 45400, 3, live)
	if q := a.Positions[btc].Qty; q != 0 || len(a.Orders) != 0 {
		t.Errorf("after the stop: %v held, orders %+v", q, a.Orders)
	}
}

// Two bracketed buy limits fill out of the order they were placed in (the review's probe of 2026-12-21): B
// at 45,000 placed first, C at 45,500 second; the price falls through C, then B. B filled last, so its
// levels are the position's, for all 2, as TradingView gives the levels of the entry that filled last.
func TestTheEntryThatFilledLastGivesTheLevels(t *testing.T) {
	a := Fresh(1_000_000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(45000), Bracket: Bracket{TakeProfit: f64(46000), StopLoss: f64(44000)}}, 46000, 1)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(45500), Bracket: Bracket{TakeProfit: f64(47000), StopLoss: f64(44500)}}, 46000, 2)
	a.OnPrice(btc, 45400, 3, live)
	a.OnPrice(btc, 44900, 4, live)
	if q := a.Positions[btc].Qty; q != 2 {
		t.Fatalf("held %v", q)
	}
	tp, sl, ntp, nsl := exitsOf(a, btc)
	if ntp != 1 || nsl != 1 || tp != 2 || sl != 2 {
		t.Fatalf("exits TP %v (%d) SL %v (%d): %+v", tp, ntp, sl, nsl, a.Orders)
	}
	for _, o := range a.Orders {
		if want := map[OrderType]float64{Limit: 46000, Stop: 44000}[o.Type]; *o.Price != want {
			t.Errorf("the %s is at %v, want B's %v", o.Note, *o.Price, want)
		}
	}
}

// The Activity log of a bracketed market buy into a bracketed position is TradingView's order (measured
// 2026-12-21): the position's old exits cancelled, the fill, then the new exits placed.
func TestTheLogCancelsTheOldExitsBeforeTheFill(t *testing.T) {
	a := Fresh(1_000_000)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 1, Bracket: Bracket{TakeProfit: f64(45700), StopLoss: f64(44800)}}, 45000, 1)
	from := len(a.Activity)
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Market, Qty: 0.5, Bracket: Bracket{TakeProfit: f64(46000), StopLoss: f64(44500)}}, 45000, 2)
	var kinds []string
	added := slices.Clone(a.Activity[:len(a.Activity)-from]) // the log is newest first
	slices.Reverse(added)
	for _, l := range added {
		switch {
		case strings.HasSuffix(l.Text, "successfully cancelled"):
			kinds = append(kinds, "cancelled")
		case strings.Contains(l.Text, "has been executed"):
			kinds = append(kinds, "filled")
		case strings.HasSuffix(l.Text, "successfully placed"):
			kinds = append(kinds, "placed")
		}
	}
	if want := []string{"cancelled", "cancelled", "filled", "placed", "placed"}; !slices.Equal(kinds, want) {
		t.Errorf("the log is %q, want %q", kinds, want)
	}
	tp, sl, ntp, nsl := exitsOf(a, btc)
	if ntp != 1 || nsl != 1 || tp != 1.5 || sl != 1.5 {
		t.Errorf("exits TP %v (%d) SL %v (%d)", tp, ntp, sl, nsl)
	}
}
