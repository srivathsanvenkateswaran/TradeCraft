package paper

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// tvAccount is the account after TradingView's trades of 2026-12-17 (measurements 50.1): a long of 1 bought
// at 45,810.01 and sold at 45,791.05 at USDT 0.998840, then, at 0.998830, 0.5 and 0.3 bought, the 0.8
// reversed and the short closed, and a limit and a stop of 0.2.
func tvAccount(t *testing.T) *Account {
	t.Helper()
	a := usdtAccount()
	place := func(o Order, px Price, at int64) {
		t.Helper()
		if _, err := a.PlaceAt(o, px, at, live); err != nil {
			t.Fatalf("PlaceAt(%+v): %v", o, err)
		}
	}
	place(market(btc, Buy, 1), Price{Last: 45810.00, Bid: 45810.00, Ask: 45810.01}, 1000)
	place(market(btc, Sell, 1), Price{Last: 45791.05, Bid: 45791.05, Ask: 45791.06}, 2000)
	a.SetRate("USDT", Rate{Rate: 0.998830})
	place(market(btc, Buy, 0.5), Price{Last: 45825.20}, 3000)
	place(market(btc, Buy, 0.3), Price{Last: 45820.01}, 4000)
	if _, err := a.ReverseAt(btc, Price{Last: 45832.78}, 5000, live); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CloseAt(btc, 0, Price{Last: 45800.01, Bid: 45800.00, Ask: 45800.01}, 6000, live); err != nil {
		t.Fatal(err)
	}
	place(Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.2, Price: f64(45769.41)}, Price{Last: 45775}, 7000)
	a.OnPrice(btc, 45769.34, 8000, live)
	place(Order{Symbol: btc, Side: Sell, Type: Stop, Qty: 0.2, Price: f64(45766.33)}, Price{Last: 45769}, 9000)
	a.OnPrice(btc, 45765.17, 10000, live)
	return a
}

// The Balance history has TradingView's rows for its own trades: each close with the balance before and after
// it, what it realized in dollars, and the sentence with the rate.
func TestTheBalanceHistoryIsTradingViews(t *testing.T) {
	a := tvAccount(t)
	rows := a.BalanceHistory()
	if len(rows) != 4 {
		t.Fatalf("%d rows, want the four closes: %+v", len(rows), rows)
	}
	want := []struct {
		at            int64
		before, after float64
		realized      float64
	}{
		{10000, 100014.86, 100014.03, -0.83},
		{6000, 99988.67, 100014.86, 26.19},
		{5000, 99981.06, 99988.67, 7.61},
		{2000, 100000, 99981.06, -18.94},
	}
	for i, w := range want {
		r := rows[i]
		if r.Time != w.at || cents(r.Before) != w.before || cents(r.After) != w.after || cents(r.Realized) != w.realized {
			t.Errorf("row %d is %+v, want %+v", i, r, w)
		}
	}
	const first = "Close long position for symbol BINANCE:BTCUSDT at price 45791.05 for 1 units. Position AVG Price was 45810.010000, currency: USDT, rate: 0.998840, point value: 1.000000"
	if rows[3].Action != first {
		t.Errorf("the first close reads\n%s\nwant TradingView's\n%s", rows[3].Action, first)
	}
	// The reverse sold 1.6 and closed 0.8 of it; the short's close is a buy.
	if got := rows[2].Action; !strings.HasPrefix(got, "Close long position for symbol BINANCE:BTCUSDT at price 45832.78 for 0.8 units. Position AVG Price was 45823.253750, currency: USDT, rate: 0.998830") {
		t.Errorf("the reverse reads %q", got)
	}
	if got := rows[1].Action; !strings.HasPrefix(got, "Close short position for symbol BINANCE:BTCUSDT at price 45800.01 for 0.8 units. Position AVG Price was 45832.780000") {
		t.Errorf("the short's close reads %q", got)
	}
	if rows[0].After != a.Balance {
		t.Errorf("the newest row ends at %v, the balance is %v", rows[0].After, a.Balance)
	}
}

// The Trade history has a row a round trip, with TradingView's figures: the first, 1 long from 45,810.01 to
// 45,791.05, is a size of 45.76 K USD, −18.94 USD and −0.04 %.
func TestTheTradeHistoryIsTradingViews(t *testing.T) {
	a := tvAccount(t)
	rows := a.Trades()
	if len(rows) != 4 {
		t.Fatalf("%d trades, want four: %+v", len(rows), rows)
	}
	first := rows[3]
	if !first.Long || first.Qty != 1 || first.EntryPrice != 45810.01 || first.ExitPrice != 45791.05 || first.EntryTime != 1000 || first.ExitTime != 2000 ||
		cents(first.Value) != 45756.87 || cents(first.Net) != -18.94 || cents(first.Return) != -0.04 || !first.Converted {
		t.Errorf("the first trade is %+v", first)
	}
	if first.EntryOrder == "" || first.ExitOrder == "" || first.EntryOrder == first.ExitOrder {
		t.Errorf("its orders are %q and %q", first.EntryOrder, first.ExitOrder)
	}
	// The 0.8 long, built from two buys, began with the first; the short that the reverse opened began then.
	if r := rows[2]; !r.Long || r.Qty != 0.8 || r.EntryTime != 3000 || r.ExitTime != 5000 || cents(r.Net) != 7.61 {
		t.Errorf("the long of 0.8 is %+v", r)
	}
	if r := rows[1]; r.Long || r.Qty != 0.8 || r.EntryTime != 5000 || r.EntryPrice != 45832.78 || cents(r.Net) != 26.19 {
		t.Errorf("the short of 0.8 is %+v", r)
	}
	if r := rows[0]; !r.Long || r.Qty != 0.2 || r.EntryPrice != 45769.34 || r.ExitPrice != 45765.17 || cents(r.Net) != -0.83 {
		t.Errorf("the last trade is %+v", r)
	}
	// What the trades made is what the balance moved by.
	sum := 0.0
	for _, r := range rows {
		sum += r.Net
	}
	near(t, "the trades' sum", sum, a.Balance-a.Initial)
}

// An account whose history was written before the balance, the closed quantity and the order's id were kept
// reads the same from the fills themselves.
func TestAnOlderHistoryReadsTheSame(t *testing.T) {
	a := tvAccount(t)
	wantB, wantT := a.BalanceHistory(), a.Trades()
	for i := range a.History {
		a.History[i].Balance, a.History[i].Closed, a.History[i].OrderID = nil, 0, ""
	}
	gotT := a.Trades()
	for i := range wantT {
		wantT[i].EntryOrder, wantT[i].ExitOrder = "", ""
	}
	if got := a.BalanceHistory(); !reflect.DeepEqual(got, wantB) {
		t.Errorf("the balance history is\n%+v\nwant\n%+v", got, wantB)
	}
	if !reflect.DeepEqual(gotT, wantT) {
		t.Errorf("the trades are\n%+v\nwant\n%+v", gotT, wantT)
	}
}

// A commission on a fill that opens a position moves the balance, and the Balance history says what for.
func TestACommissionIsInTheBalanceHistory(t *testing.T) {
	a := usdtAccount()
	a.Commission = &Commission{Kind: "fixed", Value: 2}
	if _, err := a.PlaceAt(market(btc, Buy, 1), Price{Last: 40000}, 1000, live); err != nil {
		t.Fatal(err)
	}
	rows := a.BalanceHistory()
	if len(rows) != 1 || rows[0].Before != 100000 || rows[0].After != 99998 || rows[0].Realized != -2 ||
		!strings.HasPrefix(rows[0].Action, "Commission for: Enter long position for symbol BINANCE:BTCUSDT at price 40000 for 1 units") {
		t.Errorf("the rows are %+v", rows)
	}
	if len(a.Trades()) != 0 {
		t.Errorf("an open position is a trade: %+v", a.Trades())
	}
}

// The margin buffer is the part of the equity that no position holds, in percent: TradingView's 100.00 %
// with no position (measurements 50.3).
func TestTheMarginBuffer(t *testing.T) {
	a := usdtAccount()
	none := func(string, float64) (float64, bool) { return 0, false }
	if s := a.Summary(none); s.Buffer != 100 {
		t.Errorf("an empty account's buffer is %v, want 100", s.Buffer)
	}
	if _, err := a.PlaceAt(market(btc, Buy, 1), Price{Last: 45810.00, Bid: 45810.00, Ask: 45810.01}, 1, live); err != nil {
		t.Fatal(err)
	}
	s := a.Summary(func(string, float64) (float64, bool) { return 45810.00, true })
	// Available 77,121.56 of an equity of 99,999.99.
	if cents(s.Buffer) != 77.12 {
		t.Errorf("after buying 1 BTC the buffer is %v, want 77.12", s.Buffer)
	}
	v := a.ValueOf(btc, 45810.00)
	if cents(v.Trade) != 45756.87 || cents(v.Value) != 45756.86 || cents(v.PnLPct*1000) != -0.02 {
		t.Errorf("the position's values are %+v", v)
	}
}

// What an order would take is the engine's own count: TradingView's ticket for 1 BTCUSDT at 2x, and the
// slider's quantity for a part of the available funds.
func TestTheCostOfAnOrder(t *testing.T) {
	a := usdtAccount()
	none := func(string, float64) (float64, bool) { return 0, false }
	c := a.CostOf(btc, 1, 45810.01, none)
	if !c.OK || c.Leverage != 2 || cents(c.Value) != 45756.87 || cents(c.Margin) != 22878.44 || c.Available != 100000 || cents(c.Share*100) != 22.88 {
		t.Errorf("the cost is %+v", c)
	}
	q := a.QtyFor(btc, 45810.01, 0.5, none)
	if got := a.CostOf(btc, q, 45810.01, none); cents(got.Margin) != 50000 {
		t.Errorf("half of the funds is %v BTC, whose margin is %v", q, got.Margin)
	}
	// What the slider gives at its end is an order the account takes.
	full := a.QtyFor(btc, 45810.01, 1, none)
	if _, err := a.PlaceAt(market(btc, Buy, full), Price{Last: 45810.01}, 1, live); err != nil {
		t.Errorf("all of the funds, %v BTC, is refused: %v", full, err)
	}
	// Without a rate nothing is counted in dollars.
	b := Fresh(0)
	b.Market = TermsOf
	if c := b.CostOf(btc, 1, 45810.01, none); c.OK || c.Share != 0 || b.QtyFor(btc, 45810.01, 0.5, none) != 0 {
		t.Errorf("without a rate the cost is %+v", c)
	}
}

// An order past its time in force is cancelled at the next price, with its brackets, and never filled.
func TestAnOrderExpires(t *testing.T) {
	a := usdtAccount()
	o := Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.1, Price: f64(40000), Expiry: 5000, Bracket: Bracket{TakeProfit: f64(41000), StopLoss: f64(39000)}}
	if _, err := a.PlaceAt(o, Price{Last: 42000}, 1000, live); err != nil {
		t.Fatal(err)
	}
	if len(a.Orders) != 3 || a.Orders[0].Expiry != 5000 || a.Orders[1].Expiry != 0 {
		t.Fatalf("the orders are %+v", a.Orders)
	}
	if tp, sl := a.BracketsOf(a.Orders[0].ID); tp == nil || *tp != 41000 || sl == nil || *sl != 39000 || !a.Waiting(a.Orders[1].ID) || a.Waiting(a.Orders[0].ID) {
		t.Errorf("the entry's brackets are %v and %v", tp, sl)
	}
	if ex := a.OnPrice(btc, 41000, 4999, live); len(ex) != 0 || len(a.Orders) != 3 {
		t.Fatalf("before its expiry: %+v, %d orders", ex, len(a.Orders))
	}
	before := a.Changes()
	// The price that would fill it comes after its time.
	if ex := a.OnPrice(btc, 39990, 5000, live); len(ex) != 0 {
		t.Fatalf("an expired order filled: %+v", ex)
	}
	if len(a.Orders) != 0 || len(a.Positions) != 0 || a.Changes() == before {
		t.Errorf("after its expiry there are %d orders and %d positions", len(a.Orders), len(a.Positions))
	}
	if h := a.History; len(h) != 1 || !h[0].Cancelled || !strings.Contains(h[0].Note, "expired") || h[0].OrderID == "" {
		t.Errorf("the history is %+v", h)
	}
	if _, err := a.PlaceAt(Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.1, Price: f64(40000), Expiry: 900}, Price{Last: 42000}, 1000, live); err == nil {
		t.Error("an order whose expiry has passed was placed")
	}
	// An order without one waits.
	if _, err := a.PlaceAt(Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.1, Price: f64(40000)}, Price{Last: 42000}, 1000, live); err != nil {
		t.Fatal(err)
	}
	if a.OnPrice(btc, 41000, 1<<50, live); len(a.Orders) != 1 {
		t.Error("an order without an expiry went")
	}
}

// A position's exits are its working take profit and stop loss.
func TestAPositionsExits(t *testing.T) {
	a := usdtAccount()
	o := market(btc, Buy, 1)
	o.Bracket = Bracket{TakeProfit: f64(46000), StopLoss: f64(45000)}
	if _, err := a.PlaceAt(o, Price{Last: 45800}, 1, live); err != nil {
		t.Fatal(err)
	}
	if tp, sl := a.Exits(btc); tp == nil || *tp != 46000 || sl == nil || *sl != 45000 {
		t.Errorf("the exits are %v and %v", tp, sl)
	}
	if tp, sl := a.Exits("BINANCE:ETHUSDT"); tp != nil || sl != nil {
		t.Error("a symbol without a position has exits")
	}
}

// ledgerCase is what web/test/paper-ledger.test.mjs checks web/js/paper.js against: the same account, and
// what this package reads from it.
type ledgerCase struct {
	Account *Account           `json:"account"`
	Marks   map[string]float64 `json:"marks"`
	Summary struct {
		Balance, Realized, Unrealized, Equity, Margin, Available, Buffer float64
	} `json:"summary"`
	Balance []BalanceEntry `json:"balanceHistory"`
	Trades  []Trade        `json:"trades"`
	Cost    Cost           `json:"cost"`
	QtyHalf float64        `json:"qtyHalf"`
}

// The file that the page's tests read is what the engine says today. UPDATE_LEDGER=1 writes it.
func TestTheLedgerFileForThePage(t *testing.T) {
	a := tvAccount(t)
	// A position left open, with exits, so that the summary has a margin.
	o := market(btc, Sell, 0.4)
	o.Bracket = Bracket{TakeProfit: f64(45000), StopLoss: f64(46500)}
	if _, err := a.PlaceAt(o, Price{Last: 45760, Bid: 45760, Ask: 45760.01}, 11000, live); err != nil {
		t.Fatal(err)
	}
	marks := map[string]float64{btc: 45700.5}
	mark := func(s string, _ float64) (float64, bool) { v, ok := marks[s]; return v, ok }
	var c ledgerCase
	c.Account, c.Marks = a, marks
	s := a.Summary(mark)
	c.Summary.Balance, c.Summary.Realized, c.Summary.Unrealized, c.Summary.Equity = s.Balance, s.Realized, s.Unrealized, s.Equity
	c.Summary.Margin, c.Summary.Available, c.Summary.Buffer = s.Margin, s.Available, s.Buffer
	c.Balance, c.Trades = a.BalanceHistory(), a.Trades()
	c.Cost = a.CostOf(btc, 0.25, 45700, mark)
	c.QtyHalf = a.QtyFor(btc, 45700, 0.5, mark)
	got, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	const file = "testdata/ledger.json"
	if os.Getenv("UPDATE_LEDGER") != "" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(got) {
		t.Errorf("%s isn't what the engine says: run UPDATE_LEDGER=1 go test ./internal/paper -run TestTheLedgerFileForThePage, and check web/js/paper.js against it", file)
	}
}
