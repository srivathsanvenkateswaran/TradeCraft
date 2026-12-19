package shell

import (
	"context"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/paper"
)

// tkClick clicks the button with that name.
func tkClick(t *testing.T, ts *testShell, name string) {
	t.Helper()
	b, ok := ts.w.FindButton(name)
	if !ok {
		t.Fatalf("there is no %q button", name)
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.w.Frame()
}

// tkShows is whether the panel shows each of want.
func tkShows(t *testing.T, ts *testShell, what string, want ...string) {
	t.Helper()
	for _, w := range want {
		if got, ok := ts.w.Find(w); !ok || !got.In(ts.regions.panel) {
			t.Errorf("%s doesn't show %q (at %v)", what, w, got)
		}
	}
}

// The head is TradingView's (measurements 50.3): the account as a pill with its balance, then the six
// figures, each the engine's, with the margin buffer in percent; the eye hides them all and shows them again.
func TestTkTheHeadsSixFiguresAndTheEye(t *testing.T) {
	ts, _ := pmMoneyShell(t)
	sum := ts.accountSummary()
	// 1 BTCUSDT at 2x: 22,878.43 of 99,999.99 held, the rest free.
	if pmRound2(sum.Buffer) != 77.12 {
		t.Fatalf("the margin buffer is %v, want 77.12", sum.Buffer)
	}
	figures := []string{"100,000.00 USD", "−0.01", "0.00", "99,999.99", "22,878.43", "77,121.56", "77.12%"}
	tkShows(t, ts, "the head", "Unrealized PnL", "Realized PnL", "Equity", "Account margin", "Available funds", "Margin buffer")
	tkShows(t, ts, "the head", figures...)
	// Its names are in TradingView's order.
	var xs []int
	for _, name := range []string{paperName, "Unrealized PnL", "Realized PnL", "Equity", "Account margin", "Available funds", "Margin buffer"} {
		r, _ := ts.w.Find(name)
		xs = append(xs, r.Min.Y*10000+r.Min.X)
	}
	if !slices.IsSorted(xs) {
		t.Errorf("the head's names aren't in TradingView's order: %v", xs)
	}

	tkClick(t, ts, "Hide values")
	for _, f := range figures[:1] {
		if _, ok := ts.w.Find(f); ok {
			t.Errorf("with the eye shut the head still shows %q", f)
		}
	}
	for _, f := range []string{"99,999.99", "77,121.56", "77.12%"} {
		if _, ok := ts.w.Find(f); ok {
			t.Errorf("with the eye shut the head still shows %q", f)
		}
	}
	tkShows(t, ts, "the shut head", "Equity", "•••••")
	tkClick(t, ts, "Show values")
	tkShows(t, ts, "the head again", "99,999.99", "77.12%")
}

// The tabs are pills with how many positions and orders there are; a tab without rows has no count.
func TestTkTheTabsAreTradingViewsWithCounts(t *testing.T) {
	ts := tradeShell(t, btcChart+`}`, twoPositions(t))
	ts.openBottom(tradingTab)
	ts.w.Frame()
	p := &ts.tradingOf().panel
	if !slices.Equal(p.tabs.Labels, []string{"Positions", "Orders", "Order history", "Balance history", "Activity log", "Trade history", "Analytics"}) {
		t.Fatalf("the tabs are %q", p.tabs.Labels)
	}
	if !slices.Equal(p.tabs.Counts, []int{2, 1, -1, -1, -1, -1, -1}) {
		t.Errorf("the counts are %v, want 2 positions and 1 order", p.tabs.Counts)
	}
	tkClick(t, ts, "Trade history")
	if p.tabs.Selected != tkTabTrades {
		t.Fatalf("a click on Trade history chose tab %d", p.tabs.Selected)
	}
	tkShows(t, ts, "an account that closed nothing", "No closed trades yet")
}

// The Balance history says of each move of the balance what it was before and after, what moved it, and
// TradingView's sentence with the rate the fill was counted at (measurements 50.1: 1 BTCUSDT bought at
// 45,810.01 and sold at 45,791.05 with USDT at 0.998840 is −18.94 USD).
func TestTkTheBalanceHistorySaysTheRate(t *testing.T) {
	ts, ft := pmMoneyShell(t)
	ft.price(btc, 45791.05)
	must(t)(ft.Close(context.Background(), btc, 0))
	ts.settleTrading(t)
	ts.showTradingTab(tkTabBalance)
	ts.w.Frame()
	a := ts.account()
	rows := a.BalanceHistory()
	if len(rows) != 1 || rows[0].Before != 100000 || pmRound2(rows[0].After) != 99981.06 || pmRound2(rows[0].Realized) != -18.94 {
		t.Fatalf("the balance history is %+v", rows)
	}
	want := "Close long position for symbol BINANCE:BTCUSDT at price 45791.05 for 1 units. Position AVG Price was 45810.010000, currency: USDT, rate: 0.998840, point value: 1.000000"
	if rows[0].Action != want {
		t.Errorf("the sentence is %q", rows[0].Action)
	}
	tkShows(t, ts, "the Balance history", "Balance before", "Balance after", "Realized PnL", "Action", "100,000.00", "99,981.06", "−18.94 USD", want)
}

// The Trade history has a round trip on two lines, the exit over the entry, with its size and value, what
// it made in the account's dollars and its return.
func TestTkTheTradeHistoryIsTheRoundTrip(t *testing.T) {
	ts, ft := pmMoneyShell(t)
	ft.price(btc, 45791.05)
	must(t)(ft.Close(context.Background(), btc, 0))
	ts.settleTrading(t)
	ts.showTradingTab(tkTabTrades)
	ts.w.Frame()
	a := ts.account()
	trades := a.Trades()
	if len(trades) != 1 || !trades[0].Long || trades[0].EntryPrice != 45810.01 || trades[0].ExitPrice != 45791.05 || pmRound2(trades[0].Net) != -18.94 ||
		pmRound2(trades[0].Return) != -0.04 || trades[0].EntryOrder == "" {
		t.Fatalf("the trades are %+v", trades)
	}
	tkShows(t, ts, "the Trade history", "LONG", "Exit", "Entry", ts.priceLabel(btc, 45791.05), ts.priceLabel(btc, 45810.01), "1", "45.76 K USD", "−18.94 USD", "−0.04%",
		ts.tradeTime(trades[0].ExitTime), ts.tradeTime(trades[0].EntryTime))
	// Both lines of the row are in it: the entry under the exit.
	exit, _ := ts.w.Find("Exit")
	entry, _ := ts.w.Find("Entry")
	if entry.Min.Y <= exit.Min.Y || entry.Max.Y-exit.Min.Y > int(tkRowHeight) {
		t.Errorf("Exit is at %v and Entry at %v, want one over the other in a row of %d", exit, entry, int(tkRowHeight))
	}
}

// Close all positions asks first: Discard closes nothing, Confirm is one Close for each position.
func TestTkCloseAllAsksFirst(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openBottom(tradingTab)
	ts.w.Frame()
	tkClick(t, ts, "Close all positions")
	if _, ok := ts.w.Find("Close all 2 open positions at the market?"); !ok {
		t.Fatal("the button didn't ask")
	}
	tkClick(t, ts, "Discard")
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 || len(ts.positionRows()) != 2 {
		t.Fatalf("Discard asked %q", calls)
	}
	tkClick(t, ts, "Close all positions")
	tkClick(t, ts, "Confirm")
	ts.settleTrading(t)
	calls := ft.said()
	slices.Sort(calls)
	if !slices.Equal(calls, []string{"close " + btc + " 0", "close " + aapl + " 0"}) && !slices.Equal(calls, []string{"close " + aapl + " 0", "close " + btc + " 0"}) {
		t.Fatalf("Confirm asked %q", calls)
	}
	if rows := ts.positionRows(); len(rows) != 0 {
		t.Errorf("after Confirm the positions are %+v", rows)
	}
	// Orders has Cancel all orders.
	ts.showTradingTab(tabOrders)
	ts.w.Frame()
	tkClick(t, ts, "Cancel all orders")
	tkClick(t, ts, "Confirm")
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || !strings.HasPrefix(calls[0], "cancel ") || len(ts.orderRows()) != 0 {
		t.Errorf("Cancel all asked %q and left %d orders", calls, len(ts.orderRows()))
	}
}

// The Orders tab has TradingView's columns: an entry is Working and shows the exits that wait for it, which
// are Inactive until it fills; the expiry is the ticket's time in force; the leverage and the margin are
// what the engine says the order would take.
func TestTkTheOrdersColumns(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.setBottomHeight(460)
	ts.openTicket(btc, paper.Buy, paper.Limit, 90, "")
	tk := &ts.tradingOf().ticket
	tk.tpOn.On, tk.slOn.On = true, true
	tk.tp.SetText("120")
	tk.sl.SetText("80")
	ts.submitTicket()
	ts.settleTrading(t)
	ts.closeTicket()
	ts.openBottom(tradingTab)
	ts.showTradingTab(tabOrders)
	ts.w.Frame()
	p := &ts.tradingOf().panel
	if got := colTitles(p.orders.Cols); !slices.Equal(got, []string{"Symbol", "Side", "Type", "Quantity", "Limit price", "Stop price", "Take profit", "Stop loss",
		"Status", "Placing time", "Order ID", "Expiry", "Leverage", "Margin", ""}) {
		t.Fatalf("the columns are %q", got)
	}
	rows := ts.orderRows()
	if len(rows) != 3 {
		t.Fatalf("the orders are %+v", rows)
	}
	a := ts.account()
	var entry paper.Order
	for _, o := range rows {
		if !o.IsBracket {
			entry = o
		} else if !a.Waiting(o.ID) {
			t.Errorf("the exit %s %s doesn't wait for its entry", o.Type, o.ID)
		}
	}
	if entry.Expiry == 0 || a.Waiting(entry.ID) {
		t.Fatalf("the entry is %+v, waiting %v: want a week's expiry and Working", entry, a.Waiting(entry.ID))
	}
	if tp, sl := a.BracketsOf(entry.ID); tp == nil || *tp != 120 || sl == nil || *sl != 80 {
		t.Errorf("the entry's exits are %v and %v", tp, sl)
	}
	tkShows(t, ts, "the Orders tab", "Working", "Inactive", "Take Profit", "Stop Loss", "Limit")
	// The row's buttons stay in reach though the table is wider than the panel.
	if p.side[tabOrders].most == 0 {
		t.Fatal("the test's panel is as wide as the table: nothing to pin")
	}
	b, ok := ts.w.FindButton("Cancel order " + entry.ID)
	if !ok || !b.In(ts.regions.panel) {
		t.Fatalf("the entry's cancel button is at %v, outside the panel %v", b, ts.regions.panel)
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.w.Frame()
	ts.olPress(t, olConfirmLabel) // a row's cancel asks first
	ts.settleTrading(t)
	if rows := ts.orderRows(); len(rows) != 0 {
		t.Errorf("after the entry was cancelled the orders are %+v", rows)
	}
}

// A position's row has the exits that work for it, its trade value, its market value and its P&L in
// percent, all the engine's.
func TestTkThePositionsColumns(t *testing.T) {
	ts, _ := pmMoneyShell(t)
	rows := ts.positionRows()
	if len(rows) != 1 || pmRound2(rows[0].Trade) != 45756.87 || pmRound2(rows[0].Value) != 45756.86 || rows[0].TakeProfit != nil || rows[0].StopLoss != nil {
		t.Fatalf("the position's row is %+v", rows)
	}
	tkShows(t, ts, "the Positions tab", "Long", ts.priceLabel(btc, 45810.01), "−0.01 USD", "0.00%")
}

// An order past its time in force reads Expired until its symbol's next price cancels it. With a commission
// the slider's end is still an order the account takes: the margin and the commission are the funds.
func TestTkAnExpiredOrderSaysSoAndTheSliderCountsCommission(t *testing.T) {
	ft := newTradingFake()
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(1), Qty: 1}))
	ft.mu.Lock()
	ft.acct.Orders[0].Expiry = 1000 // long ago
	ft.mu.Unlock()
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openBottom(tradingTab)
	ts.showTradingTab(tabOrders)
	ts.w.Frame()
	tkShows(t, ts, "the Orders tab", "Expired")
	if _, ok := ts.w.Find("Working"); ok {
		t.Error("an order past its expiry reads Working")
	}

	must(t)(ft.SetCommission(context.Background(), &paper.Commission{Kind: "percent", Value: 0.5}))
	must(t)(ft.Cancel(context.Background(), ts.orderRows()[0].ID))
	ts.settleTrading(t)
	ft.said()
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	tk := &ts.tradingOf().ticket
	tk.slider.Value = 1
	ts.tkSlide()
	if c := ts.tkCost(); c.Margin+c.Fee > c.Available || c.Share > 1 || c.Share < 0.99 {
		t.Fatalf("the slider's end is %s units, which take %v and %v of %v", tk.qty.Text(), c.Margin, c.Fee, c.Available)
	}
	ts.submitTicket()
	ts.settleTrading(t)
	if tk.refused != "" || len(ts.positionRows()) != 1 {
		t.Errorf("all of the funds with a commission was refused: %q", tk.refused)
	}
}
