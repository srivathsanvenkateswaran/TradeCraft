package paper

import (
	"errors"
	"strings"
	"testing"
)

// The log's lines of an account, oldest first.
func logTexts(a *Account) []string {
	var out []string
	for i := len(a.Activity) - 1; i >= 0; i-- {
		out = append(out, a.Activity[i].Text)
	}
	return out
}

func sameLines(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the log reads\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// longOf is an account that bought 1 BTC at 45,810.01, the ask.
func longOf(t *testing.T) *Account {
	t.Helper()
	a := usdtAccount()
	if _, err := a.PlaceAt(market(btc, Buy, 1), Price{Last: 45810, Bid: 45810, Ask: 45810.01}, 1000, live); err != nil {
		t.Fatal(err)
	}
	return a
}

// A long's take profit must be above the bid and its stop loss below it, as TradingView's position form says
// ("Take profit must be above current bid.", measurements 51): a level the price has reached is refused, and
// nothing is filled or changed by the refusal.
func TestAPositionsExitsAreCheckedAgainstThePrice(t *testing.T) {
	a := longOf(t)
	px := Price{Last: 45820, Bid: 45820, Ask: 45820.01}
	before := a.Clone()
	for _, c := range []struct {
		x    Bracket
		want string
	}{
		{Bracket{TakeProfit: f64(45800)}, "take profit must be above current bid"},
		{Bracket{TakeProfit: f64(45820)}, "take profit must be above current bid"},
		{Bracket{StopLoss: f64(45900)}, "stop loss must be below current bid"},
		{Bracket{StopLoss: f64(45820)}, "stop loss must be below current bid"},
		{Bracket{TakeProfit: f64(46000), StopLoss: f64(45830)}, "stop loss must be below current bid"},
		{Bracket{TakeProfit: f64(-1)}, "a take profit needs a price above 0"},
	} {
		err := a.SetExitsAt(btc, c.x, px, 2000)
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("SetExitsAt(%+v) = %v, want %q", c.x, err, c.want)
		}
	}
	if len(a.Orders) != 0 || len(a.History) != len(before.History) || a.Balance != before.Balance || len(a.Activity) != len(before.Activity) {
		t.Errorf("a refused change left %d orders, %d fills, balance %v", len(a.Orders), len(a.History), a.Balance)
	}
	// Without a quote the last price is the one.
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(45000)}, Price{Last: 45820}, 2000); err == nil || !strings.Contains(err.Error(), "take profit must be above the last price") {
		t.Errorf("without a quote: %v", err)
	}
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(46000)}, Price{}, 2000); err == nil || !strings.Contains(err.Error(), "no price") {
		t.Errorf("without a price: %v", err)
	}
	if err := a.SetExitsAt("NASDAQ:AAPL", Bracket{TakeProfit: f64(300)}, px, 2000); err == nil || !strings.Contains(err.Error(), "no position") {
		t.Errorf("without a position: %v", err)
	}
	// A stop above the entry is one that locks a gain in: it is below the bid, so it is taken.
	if err := a.SetExitsAt(btc, Bracket{StopLoss: f64(45815)}, px, 2000); err != nil {
		t.Fatalf("a stop between the entry and the bid: %v", err)
	}
	if _, sl := a.Exits(btc); sl == nil || *sl != 45815 {
		t.Errorf("the stop is %v", sl)
	}
}

// A short's are the other way round, against the ask.
func TestAShortsExitsAreCheckedAgainstTheAsk(t *testing.T) {
	a := usdtAccount()
	if _, err := a.PlaceAt(market(btc, Sell, 1), Price{Last: 45810, Bid: 45810, Ask: 45810.01}, 1000, live); err != nil {
		t.Fatal(err)
	}
	px := Price{Last: 45800, Bid: 45799.99, Ask: 45800}
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(45800)}, px, 2000); err == nil || !strings.Contains(err.Error(), "take profit must be below current ask") {
		t.Errorf("a take profit at the ask: %v", err)
	}
	if err := a.SetExitsAt(btc, Bracket{StopLoss: f64(45790)}, px, 2000); err == nil || !strings.Contains(err.Error(), "stop loss must be above current ask") {
		t.Errorf("a stop loss under the ask: %v", err)
	}
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(45700), StopLoss: f64(45900)}, px, 2000); err != nil {
		t.Fatal(err)
	}
	for _, o := range a.Orders {
		if o.Side != Buy || o.Qty != 1 || !o.IsBracket || o.OCO == "" {
			t.Errorf("an exit of the short is %+v", o)
		}
	}
}

// SetExitsAt adds, moves and cancels: the orders are the position's size on the other side, the two cancel
// each other, and the money is the same as a bracket's that came with the order.
func TestSetExitsAddsMovesAndCancels(t *testing.T) {
	a := longOf(t)
	px := Price{Last: 45820, Bid: 45820, Ask: 45820.01}
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(45963.75)}, px, 2000); err != nil {
		t.Fatal(err)
	}
	if len(a.Orders) != 1 || a.Orders[0].Type != Limit || a.Orders[0].Side != Sell || a.Orders[0].Qty != 1 || a.Orders[0].Note != "take profit" || a.Orders[0].OCO != "" {
		t.Fatalf("the take profit is %+v", a.Orders)
	}
	tpID := a.Orders[0].ID
	// The same again changes nothing and says nothing.
	lines := len(a.Activity)
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(45963.75)}, Price{Last: 46000}, 2500); err != nil || len(a.Activity) != lines {
		t.Errorf("the same exits again: %v, %d lines", err, len(a.Activity)-lines)
	}
	// A stop loss beside it, and the take profit moved: the same order, at its new price.
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(45990), StopLoss: f64(45780)}, px, 3000); err != nil {
		t.Fatal(err)
	}
	tp, sl := a.Exits(btc)
	if tp == nil || *tp != 45990 || sl == nil || *sl != 45780 || len(a.Orders) != 2 {
		t.Fatalf("the exits are %v and %v in %+v", tp, sl, a.Orders)
	}
	if a.Orders[0].ID != tpID || a.Orders[0].OCO == "" || a.Orders[0].OCO != a.Orders[1].OCO {
		t.Errorf("the two are %+v", a.Orders)
	}
	// Leaving one out cancels it.
	if err := a.SetExitsAt(btc, Bracket{StopLoss: f64(45780)}, px, 4000); err != nil {
		t.Fatal(err)
	}
	if tp, sl := a.Exits(btc); tp != nil || sl == nil || len(a.Orders) != 1 {
		t.Fatalf("after the take profit was taken off: %v, %v", tp, sl)
	}
	sameLines(t, logTexts(a)[2:], []string{
		"Modify position for symbol BINANCE:BTCUSDT with TP 45963.75",
		"Order " + tpID + " successfully placed",
		"Modify position for symbol BINANCE:BTCUSDT with SL 45780 and TP 45990",
		"Order " + a.Orders[0].ID + " successfully placed",
		"Modify position for symbol BINANCE:BTCUSDT with SL 45780",
		"Order " + tpID + " successfully cancelled",
	})
	// The stop fills as a bracket's does, at the bid after the trigger, and the P&L is the fill's own.
	ex := a.OnPrice(btc, 45779, 5000, live)
	if len(ex) != 1 || ex[0].Price != 45779 || ex[0].Side != Sell || ex[0].Closed != 1 {
		t.Fatalf("the stop's fill is %+v", ex)
	}
	near(t, "the realized", ex[0].Realized, (45779-45810.01)*0.998840)
	if len(a.Orders) != 0 || len(a.Positions) != 0 {
		t.Errorf("after the stop: %d orders, %d positions", len(a.Orders), len(a.Positions))
	}
}

// With both set, the one that fills takes the other with it, and the log says so.
func TestAnExitThatFillsCancelsTheOther(t *testing.T) {
	a := longOf(t)
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(45900), StopLoss: f64(45700)}, Price{Last: 45820}, 2000); err != nil {
		t.Fatal(err)
	}
	slID := a.Orders[0].ID
	if ex := a.OnPrice(btc, 45901, 3000, live); len(ex) != 1 || len(a.Orders) != 0 {
		t.Fatalf("the take profit's fill is %+v, and %d orders are left", ex, len(a.Orders))
	}
	got := logTexts(a)
	if n := len(got); got[n-2] != "Order "+slID+" successfully cancelled" || !strings.HasSuffix(got[n-1], "has been executed at price 45901 for 1 units") {
		t.Errorf("the log ends\n%s", strings.Join(got[n-2:], "\n"))
	}
}

// A position's exit that is moved by its line is refused at a level the price has reached, where a Modify
// would have filled it at once; an entry's bracket must stay on its side of the entry, and the entry on its
// side of its brackets.
func TestMovedBracketsKeepTheirSide(t *testing.T) {
	a := longOf(t)
	px := Price{Last: 45820, Bid: 45820, Ask: 45820.01}
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(45900), StopLoss: f64(45700)}, px, 2000); err != nil {
		t.Fatal(err)
	}
	sl, tp := a.Orders[0].ID, a.Orders[1].ID
	if err := a.CheckModify(sl, Order{Price: f64(45850)}, px); err == nil || !strings.Contains(err.Error(), "stop loss must be below current bid") {
		t.Errorf("a stop moved over the bid: %v", err)
	}
	if err := a.CheckModify(tp, Order{Price: f64(45810)}, px); err == nil || !strings.Contains(err.Error(), "take profit must be above current bid") {
		t.Errorf("a take profit moved under the bid: %v", err)
	}
	if err := a.CheckModify(sl, Order{Price: f64(45815)}, px); err != nil {
		t.Errorf("a stop moved between the entry and the bid: %v", err)
	}
	if err := a.CheckModify(sl, Order{Qty: 0.5}, px); err != nil {
		t.Errorf("a change of the quantity alone: %v", err)
	}

	// A waiting entry with brackets.
	b := usdtAccount()
	o := Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(45000), Bracket: Bracket{TakeProfit: f64(45500), StopLoss: f64(44800)}}
	if _, err := b.PlaceAt(o, Price{Last: 45800}, 1000, live); err != nil {
		t.Fatal(err)
	}
	entry := b.Orders[0].ID
	for _, c := range []struct {
		id    string
		price float64
		want  string
	}{
		{entry + "t", 44900, "take profit must be over its price"},
		{entry + "s", 45100, "stop loss must be under its price"},
		{entry, 45600, "take profit must be over its price"},
		{entry, 44700, "stop loss must be under its price"},
	} {
		if err := b.Modify(c.id, Order{Price: f64(c.price)}); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Modify(%s to %v) = %v, want %q", c.id, c.price, err, c.want)
		}
	}
	if tp, sl := b.BracketsOf(entry); *tp != 45500 || *sl != 44800 || *b.Orders[0].Price != 45000 {
		t.Errorf("a refused move changed the orders: %+v", b.Orders)
	}
	// Within its side each moves.
	if err := b.Modify(entry, Order{Price: f64(45100)}); err != nil {
		t.Error(err)
	}
	if err := b.Modify(entry+"t", Order{Price: f64(45600)}); err != nil {
		t.Error(err)
	}
	// CheckModify leaves a waiting bracket and an entry to Modify.
	if err := b.CheckModify(entry+"s", Order{Price: f64(99999)}, Price{Last: 45800}); err != nil {
		t.Errorf("a waiting bracket: %v", err)
	}
}

// The log has TradingView's sentences for each call and what came of it (measurements 51).
func TestTheActivityLogIsTradingViews(t *testing.T) {
	a := usdtAccount()
	px := Price{Last: 45810, Bid: 45810, Ask: 45810.01}
	o := Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(45820), Bracket: Bracket{TakeProfit: f64(45900), StopLoss: f64(45780)}}
	if _, err := a.PlaceAt(o, Price{Last: 45830, Bid: 45830, Ask: 45830.01}, 1000, live); err != nil {
		t.Fatal(err)
	}
	id := a.Orders[0].ID
	if err := a.ModifyAt(id, Order{Price: f64(45791.65)}, 2000); err != nil {
		t.Fatal(err)
	}
	if err := a.CancelAt(id, 3000); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PlaceAt(market(btc, Buy, 0.5), px, 4000, live); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PlaceAt(Order{Symbol: btc, Side: Sell, Type: Stop, Qty: 0.2, Price: f64(45766.33)}, px, 5000, live); err != nil {
		t.Fatal(err)
	}
	stop := a.Orders[0].ID
	a.OnPrice(btc, 45765.17, 6000, live)
	if _, err := a.CloseAt(btc, 0, Price{Last: 45800}, 7000, live); err != nil {
		t.Fatal(err)
	}
	h := a.History
	sameLines(t, logTexts(a), []string{
		"Call to place limit order to buy 1 units of symbol BINANCE:BTCUSDT at price 45820 with SL 45780 and TP 45900",
		"Order " + id + " successfully placed",
		"Order " + id + "s successfully placed",
		"Order " + id + "t successfully placed",
		"Modified order " + id + " for symbol BINANCE:BTCUSDT with price 45791.65 for 1 units with SL 45780 and TP 45900",
		"Order " + id + " modification confirmed",
		"Order " + id + " successfully cancelled",
		"Order " + id + "s successfully cancelled",
		"Order " + id + "t successfully cancelled",
		"Call to place market order to buy 0.5 units of symbol BINANCE:BTCUSDT",
		"Order " + h[2].OrderID + " for symbol BINANCE:BTCUSDT has been executed at price 45810.01 for 0.5 units",
		"Call to place stop order to sell 0.2 units of symbol BINANCE:BTCUSDT at price 45766.33",
		"Order " + stop + " successfully placed",
		"Order " + stop + " for symbol BINANCE:BTCUSDT has been executed at price 45765.17 for 0.2 units",
		"Call to place market order to sell 0.3 units of symbol BINANCE:BTCUSDT",
		"Order " + h[0].OrderID + " for symbol BINANCE:BTCUSDT has been executed at price 45800 for 0.3 units",
	})
	if h[0].OrderID == "" || a.Activity[0].Time != 7000 || a.Activity[len(a.Activity)-1].Time != 1000 {
		t.Errorf("the close's order is %q and the log runs from %d to %d", h[0].OrderID, a.Activity[len(a.Activity)-1].Time, a.Activity[0].Time)
	}
	// It goes round the JSON, and a reset empties it.
	raw, err := a.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back Account
	if err := back.UnmarshalJSON(raw); err != nil || len(back.Activity) != len(a.Activity) || back.Activity[0] != a.Activity[0] || len(back.Extra) != 0 {
		t.Errorf("read back: %v, %d lines, extra %v", err, len(back.Activity), back.Extra)
	}
	a.Reset(0)
	if len(a.ActivityLog()) != 0 {
		t.Error("a reset account has a log")
	}
}

// An account without a kept log reads one from its history: its fills and the orders it cancelled. One that
// began to keep a log later has the history's lines from before it.
func TestTheActivityLogOfAnOlderAccount(t *testing.T) {
	a := tvAccount(t)
	full := a.ActivityLog()
	a.Activity = nil
	old := a.ActivityLog()
	if len(old) != 8 {
		t.Fatalf("%d lines from the history, want its eight fills: %+v", len(old), old)
	}
	if old[0].Time != 10000 || !strings.HasSuffix(old[0].Text, "for symbol BINANCE:BTCUSDT has been executed at price 45765.17 for 0.2 units") {
		t.Errorf("the newest is %+v", old[0])
	}
	// Each of them is in the kept log too, word for word.
	for _, l := range old {
		found := false
		for _, f := range full {
			found = found || f == l
		}
		if !found {
			t.Errorf("%+v isn't in the kept log", l)
		}
	}
	// A log kept from 9000 on: the lines before it are the history's.
	b := tvAccount(t)
	for len(b.Activity) > 0 && b.Activity[len(b.Activity)-1].Time < 9000 {
		b.Activity = b.Activity[:len(b.Activity)-1]
	}
	kept := len(b.Activity)
	mixed := b.ActivityLog()
	if len(mixed) != kept+7 || mixed[kept].Time != 8000 {
		t.Errorf("%d lines with %d kept, the first of the history's at %d", len(mixed), kept, mixed[kept].Time)
	}
}

// The Analytics tab on TradingView's own trades (measurements 50.1): four round trips of −18.94, +7.61,
// +26.19 and −0.83 USD.
func TestAnalyticsOfTradingViewsTrades(t *testing.T) {
	a := tvAccount(t)
	an := a.Analytics()
	if an.Trades != 4 || an.Profitable != 2 || an.ProfitablePct != 50 || an.Waiting != 0 {
		t.Fatalf("the trades are %+v", an)
	}
	near(t, "the net", an.Net, a.Balance-a.Initial)
	if cents(an.Net) != 14.03 || cents(an.Expectancy) != 3.51 {
		t.Errorf("the net is %v and the expectancy %v, want 14.03 and 3.51", an.Net, an.Expectancy)
	}
	// 33.80 won over 19.77 lost; an average win of 16.90 over an average loss of 9.89.
	rows := a.Trades()
	won, lost := rows[1].Net+rows[2].Net, -(rows[0].Net + rows[3].Net)
	near(t, "the profit factor", an.ProfitFactor, won/lost)
	near(t, "the average R:R", an.AverageRR, (won/2)/(lost/2))
	if !an.HasProfitFactor || !an.HasRR || cents(an.ProfitFactor) != 1.71 {
		t.Errorf("the profit factor is %v", an.ProfitFactor)
	}
	var sums []float64
	for _, p := range an.Curve {
		sums = append(sums, cents(p.Sum))
	}
	if len(sums) != 4 || sums[0] != -18.94 || sums[1] != -11.33 || sums[2] != 14.86 || sums[3] != 14.03 || an.Curve[0].Time != 2000 || an.Curve[3].Time != 10000 {
		t.Errorf("the cumulative PnL is %v", sums)
	}
}

// Without a loss there is no profit factor to write, and a trade that waits for a rate is left out and counted.
func TestAnalyticsWithoutALossOrARate(t *testing.T) {
	a := usdtAccount()
	if an := a.Analytics(); an.Trades != 0 || an.ProfitablePct != 0 || an.HasProfitFactor || an.HasRR || len(an.Curve) != 0 {
		t.Errorf("an empty account's are %+v", an)
	}
	if _, err := a.PlaceAt(market(btc, Buy, 1), Price{Last: 40000}, 1000, live); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CloseAt(btc, 0, Price{Last: 40100}, 2000, live); err != nil {
		t.Fatal(err)
	}
	an := a.Analytics()
	if an.Trades != 1 || an.Profitable != 1 || an.ProfitablePct != 100 || an.HasProfitFactor || an.HasRR {
		t.Errorf("one win is %+v", an)
	}
	b := usdtAccount()
	if _, err := b.PlaceAt(market(btc, Buy, 1), Price{Last: 40000}, 1000, live); err != nil {
		t.Fatal(err)
	}
	delete(b.Rates, "USDT")
	if _, err := b.CloseAt(btc, 0, Price{Last: 40100}, 2000, live); err != nil {
		t.Fatal(err)
	}
	if an := b.Analytics(); an.Trades != 0 || an.Waiting != 1 || an.Net != 0 {
		t.Errorf("a trade without a rate is %+v", an)
	}
}

// A group moves as one: the entry to the price and its waiting brackets by as much, in one change.
func TestMoveGroupKeepsTheBracketsDistances(t *testing.T) {
	a := usdtAccount()
	o := Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(45000), Bracket: Bracket{TakeProfit: f64(45500), StopLoss: f64(44800)}}
	if _, err := a.PlaceAt(o, Price{Last: 45800}, 1000, live); err != nil {
		t.Fatal(err)
	}
	id := a.Orders[0].ID
	if err := a.MoveGroupAt(id, 44000.5, 2000); err != nil {
		t.Fatal(err)
	}
	tp, sl := a.BracketsOf(id)
	if *a.Orders[0].Price != 44000.5 || *tp != 44500.5 || *sl != 43800.5 {
		t.Errorf("the group is at %v with %v and %v", *a.Orders[0].Price, *tp, *sl)
	}
	if got := logTexts(a); got[len(got)-2] != "Modified order "+id+" for symbol BINANCE:BTCUSDT with price 44000.5 for 1 units with SL 43800.5 and TP 44500.5" {
		t.Errorf("the log says %q", got[len(got)-2])
	}
	if err := a.MoveGroupAt(id, 100, 3000); !errors.Is(err, ErrInvalid) {
		t.Errorf("a move that puts the stop under 0: %v", err)
	}
	if err := a.MoveGroupAt("none", 100, 3000); !errors.Is(err, ErrInvalid) {
		t.Errorf("a move of no order: %v", err)
	}
	if *a.Orders[0].Price != 44000.5 {
		t.Errorf("a refused move changed the entry to %v", *a.Orders[0].Price)
	}
}

func TestStock(t *testing.T) {
	for sym, want := range map[string]bool{"NASDAQ:AAPL": true, "NYSE:BRK.B": true, "NSE:RELIANCE": true, "YAHOO:SAP.DE": true,
		"BINANCE:BTCUSDT": false, "FX:EURUSD": false, "CME_MINI:ES1!": false, "YAHOO:EURUSD=X": false, "YAHOO:ES=F": false, "YAHOO:^GSPC": false,
		"YAHOO:BTC-USD": false, "AAPL": false,
		// Indices are counted in units, NASDAQ:NDX as SP:SPX, whatever their exchange's shares are.
		"NASDAQ:NDX": false, "SP:SPX": false, "XETR:DAX": false, "BSE:SENSEX": false, "NSE:NIFTY": false} {
		if got := Stock(sym); got != want {
			t.Errorf("Stock(%q) = %v", sym, got)
		}
	}
}

// A position that grew past its bracket gets exits for all of it: the stop that came with the first unit is
// made the position's size when a take profit is set, so that the stop's fill leaves nothing without an exit.
func TestSetExitsCoversAPositionThatGrewPastItsBracket(t *testing.T) {
	a := usdtAccount()
	px := Price{Last: 45800, Bid: 45800, Ask: 45800.01}
	o := market(btc, Buy, 1)
	o.Bracket = Bracket{StopLoss: f64(45600)}
	if _, err := a.PlaceAt(o, px, 1000, live); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PlaceAt(market(btc, Buy, 1), px, 2000, live); err != nil {
		t.Fatal(err)
	}
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(46000), StopLoss: f64(45600)}, px, 3000); err != nil {
		t.Fatal(err)
	}
	if len(a.Orders) != 2 {
		t.Fatalf("the exits are %+v", a.Orders)
	}
	for _, x := range a.Orders {
		if x.Qty != 2 || x.OCO == "" || x.OCO != a.Orders[0].OCO {
			t.Errorf("an exit of the position of 2 is %+v", x)
		}
	}
	ex := a.OnPrice(btc, 45590, 4000, live)
	if len(ex) != 1 || ex[0].Qty != 2 || len(a.Positions) != 0 || len(a.Orders) != 0 {
		t.Errorf("the stop filled %+v and left %d positions and %d orders", ex, len(a.Positions), len(a.Orders))
	}
}

// A position built by two bracketed orders before SyncBrackets merged them (an account saved by an older
// version) has two take profits and two stop losses. SetExitsAt leaves one of each for the whole position and
// cancels the others, in the log too; taking the exits off takes all off.
func TestSetExitsCollapsesSeveralBrackets(t *testing.T) {
	build := func() *Account {
		a := usdtAccount()
		px := Price{Last: 45800, Bid: 45800, Ask: 45800.01}
		o := market(btc, Buy, 2)
		o.Bracket = Bracket{TakeProfit: f64(46000), StopLoss: f64(45600)}
		if _, err := a.PlaceAt(o, px, 1000, live); err != nil {
			t.Fatal(err)
		}
		a.Orders = append(a.Orders,
			Order{ID: "o2000s", Symbol: btc, Side: Sell, Type: Stop, Price: f64(45400), Qty: 1, IsBracket: true, OCO: "ocoo2000", Note: "stop loss", Placed: 2000},
			Order{ID: "o2000t", Symbol: btc, Side: Sell, Type: Limit, Price: f64(46200), Qty: 1, IsBracket: true, OCO: "ocoo2000", Note: "take profit", Placed: 2000})
		if len(a.Orders) != 4 {
			t.Fatalf("two bracketed buys left %+v", a.Orders)
		}
		return a
	}
	px := Price{Last: 45800, Bid: 45800, Ask: 45800.01}
	a := build()
	lines := len(a.Activity)
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(46100), StopLoss: f64(45700)}, px, 3000); err != nil {
		t.Fatal(err)
	}
	if len(a.Orders) != 2 {
		t.Fatalf("after the exits were set: %+v", a.Orders)
	}
	for _, x := range a.Orders {
		want := 45700.0
		if x.Type == Limit {
			want = 46100
		}
		if x.Qty != 2 || *x.Price != want || x.OCO != a.Orders[0].OCO || x.OCO == "" {
			t.Errorf("an exit is %+v, want 2 at %v", x, want)
		}
	}
	cancelled := 0
	for _, l := range a.Activity[:len(a.Activity)-lines] {
		if strings.HasSuffix(l.Text, "successfully cancelled") {
			cancelled++
		}
	}
	if cancelled != 2 {
		t.Errorf("the log has %d cancellations, want the two exits that went", cancelled)
	}
	// No stop is left at 45,400: the price there has closed everything at 45,700's fill.
	a.OnPrice(btc, 45690, 4000, live)
	if len(a.Positions) != 0 || len(a.Orders) != 0 {
		t.Errorf("after the stop: %d positions, %+v", len(a.Positions), a.Orders)
	}
	// The same prices as the first pair still collapse the second.
	b := build()
	if err := b.SetExitsAt(btc, Bracket{TakeProfit: f64(46000), StopLoss: f64(45600)}, px, 3000); err != nil || len(b.Orders) != 2 || b.Orders[0].Qty != 2 {
		t.Errorf("the first pair's own prices: %v, %+v", err, b.Orders)
	}
	// Taken off: all four go.
	c := build()
	if err := c.SetExitsAt(btc, Bracket{}, Price{}, 3000); err != nil || len(c.Orders) != 0 {
		t.Errorf("the exits taken off: %v, %+v", err, c.Orders)
	}
}

// A group is an entry with brackets that wait for it: a position's own exit, or an order without brackets,
// isn't moved as one.
func TestMoveGroupIsForAnEntryWithBrackets(t *testing.T) {
	a := longOf(t)
	px := Price{Last: 45820, Bid: 45820, Ask: 45820.01}
	if err := a.SetExitsAt(btc, Bracket{StopLoss: f64(45700)}, px, 2000); err != nil {
		t.Fatal(err)
	}
	sl := a.Orders[0].ID
	if err := a.MoveGroupAt(sl, 45900, 3000); !errors.Is(err, ErrInvalid) {
		t.Errorf("a position's stop moved as a group: %v", err)
	}
	if _, err := a.PlaceAt(Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(45000)}, px, 4000, live); err != nil {
		t.Fatal(err)
	}
	if err := a.MoveGroupAt(a.Orders[1].ID, 44000, 5000); !errors.Is(err, ErrInvalid) {
		t.Errorf("an order without brackets moved as a group: %v", err)
	}
	if *a.Orders[0].Price != 45700 || *a.Orders[1].Price != 45000 || len(a.History) != 1 {
		t.Errorf("a refused move changed %+v", a.Orders)
	}
}

// A stop's trigger sent as stopPrice is what Modify takes, so it is what is checked, whatever price comes
// with it.
func TestCheckModifyReadsAStopsStopPrice(t *testing.T) {
	a := longOf(t)
	px := Price{Last: 45800, Bid: 45800, Ask: 45800.01}
	if err := a.SetExitsAt(btc, Bracket{StopLoss: f64(45700)}, px, 2000); err != nil {
		t.Fatal(err)
	}
	sl := a.Orders[0].ID
	if err := a.CheckModify(sl, Order{Price: f64(45500), StopPrice: f64(45900)}, px); err == nil || !strings.Contains(err.Error(), "stop loss must be below current bid") {
		t.Errorf("a stop price over the bid beside a price under it: %v", err)
	}
	if err := a.CheckModify(sl, Order{StopPrice: f64(45750)}, px); err != nil {
		t.Errorf("a stop price under the bid: %v", err)
	}
}

// Two orders of one millisecond have two ids: a market order and the close after it.
func TestOrderIDsAreNotReused(t *testing.T) {
	a := usdtAccount()
	px := Price{Last: 45800}
	if _, err := a.PlaceAt(market(btc, Buy, 1), px, 1000, live); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CloseAt(btc, 0, px, 1000, live); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PlaceAt(market(btc, Sell, 1), px, 1000, live); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, h := range a.History {
		if h.OrderID == "" || ids[h.OrderID] {
			t.Errorf("the order id %q is used twice or missing: %+v", h.OrderID, a.History)
		}
		ids[h.OrderID] = true
	}
	if tr := a.Trades(); len(tr) != 1 || tr[0].EntryOrder == tr[0].ExitOrder {
		t.Errorf("the trade's orders are %+v", tr)
	}
}

// An order on the side that opens is never the position's exit, whatever its note says: a buy limit under a
// long with the note "take profit" is an entry. Setting the position's take profit leaves it where it is and
// places a sell; it isn't moved over the ask to fill as a buy.
func TestAnOrderOnTheOpeningSideIsNoExit(t *testing.T) {
	a := longOf(t)
	px := Price{Last: 45810, Bid: 45810, Ask: 45810.01}
	if _, err := a.PlaceAt(Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(45000), Note: "take profit"}, px, 2000, live); err != nil {
		t.Fatal(err)
	}
	buy := a.Orders[0].ID
	if tp, sl := a.Exits(btc); tp != nil || sl != nil {
		t.Fatalf("the buy reads as an exit: %v, %v", tp, sl)
	}
	if err := a.CheckModify(buy, Order{Price: f64(45500)}, px); err != nil {
		t.Errorf("the buy is checked as an exit: %v", err)
	}
	if err := a.SetExitsAt(btc, Bracket{TakeProfit: f64(46000)}, px, 3000); err != nil {
		t.Fatal(err)
	}
	if len(a.Orders) != 2 || a.Orders[0].ID != buy || *a.Orders[0].Price != 45000 || a.Orders[0].Side != Buy {
		t.Fatalf("the buy limit is now %+v", a.Orders)
	}
	if tp := a.Orders[1]; tp.Side != Sell || tp.Type != Limit || *tp.Price != 46000 || tp.Qty != 1 {
		t.Errorf("the take profit is %+v", tp)
	}
	a.OnPrice(btc, 45811, 4000, live)
	if a.Positions[btc].Qty != 1 || len(a.History) != 1 {
		t.Errorf("the position is %v after %d fills, want 1 and the one buy", a.Positions[btc].Qty, len(a.History))
	}
	// Taking the exits off cancels the sell and leaves the buy.
	if err := a.SetExitsAt(btc, Bracket{}, px, 5000); err != nil || len(a.Orders) != 1 || a.Orders[0].ID != buy {
		t.Errorf("the exits taken off: %v, %+v", err, a.Orders)
	}
}
