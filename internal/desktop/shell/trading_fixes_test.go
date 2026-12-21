package shell

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/paper"
)

// twoBTC is a layout of two charts of BTCUSDT side by side.
const twoBTC = `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`

// The chart menu's limit and stop rows say the quantity and the price they send. With One-click trading the
// order is that quantity, the ticket's last one, at the price rounded to the chart's decimals, as the row
// writes it; without it the ticket opens with that quantity.
func TestTheOrderRowsSendWhatTheySay(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	ts.tradingOf().ticket.qty.SetText("5")
	ts.closeTicket()
	ts.w.Frame()

	price := ts.lastClose() - 10.123456789
	label := ts.priceText(btc, price)
	ts.openChartMenu(chart.DrawingEvent{Label: label, Price: price})
	i := ts.rowStarting(t, ts.cmenu.menu.Items, "Buy 5 "+ticker(btc)+" @ "+label+" limit")
	ts.cmenu.pick(i)
	ts.cmenu.menu.Close(&ts.host)
	if tk := &ts.tradingOf().ticket; !tk.open || tk.qty.Text() != "5" || tk.price.Text() != label {
		t.Errorf("without One-click the row opened the ticket %v for %q at %q", tk.open, tk.qty.Text(), tk.price.Text())
	}
	ts.closeTicket()

	patch(t, ts, "settings", `{"trading":{"oneClick":true}}`)
	ts.w.Frame()
	for _, row := range []struct{ name, label, sent string }{
		{"limit", "Buy 5 " + ticker(btc) + " @ " + label + " limit", btc + " buy limit 5 @" + label + " "},
		{"stop", "Sell 5 " + ticker(btc) + " @ " + label + " stop", btc + " sell stop 5 @" + label + " "},
	} {
		ts.openChartMenu(chart.DrawingEvent{Label: label, Price: price})
		ts.cmenu.pick(ts.rowStarting(t, ts.cmenu.menu.Items, row.label))
		ts.cmenu.menu.Close(&ts.host)
		ts.settleTrading(t)
		calls := ft.said()
		if len(calls) != 1 || !strings.HasPrefix(strings.TrimPrefix(calls[0], "place "), row.sent) {
			t.Errorf("the %s row %q sent %q, want %q", row.name, row.label, calls, row.sent)
		}
	}
}

// Buy and ⌥⇧B on a live chart go to the live account, also while another chart replays the symbol.
func TestALiveChartBesideAReplayTradesLive(t *testing.T) {
	ts, ft := replayTradeShell(t, twoBTC, nil)
	ft.price(btc, 100)
	patch(t, ts, "settings", `{"trading":{"oneClick":true}}`)
	ts.startAt(1, 300) // only the second chart replays
	waitReplay(t, ts)
	ts.activate(ts.slots[0])
	ts.w.Frame()
	if ts.replaying(ts.cur()) || !ts.replaying(ts.slots[1]) {
		t.Fatal("want the second chart to replay and the first not")
	}
	ft.said()
	before := len(ts.replayAccount().History) + len(ts.replayAccount().Orders)

	ts.within(ts.cur(), func() { ts.buySellEvent("buy") })
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || !strings.HasPrefix(calls[0], "place "+btc+" buy market") {
		t.Errorf("Buy on the live chart asked the live account %q", calls)
	}
	ts.w.Press("B", key.ModAlt|key.ModShift)
	ts.w.Frame()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || !strings.HasPrefix(calls[0], "place "+btc+" buy limit") {
		t.Errorf("⌥⇧B on the live chart asked the live account %q", calls)
	}
	if after := len(ts.replayAccount().History) + len(ts.replayAccount().Orders); after != before {
		t.Errorf("the replay account went from %d fills and orders to %d", before, after)
	}

	// The replaying chart's own Buy is the replay account's.
	ts.activate(ts.slots[1])
	ts.w.Frame()
	ts.within(ts.cur(), func() { ts.buySellEvent("buy") })
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 {
		t.Errorf("Buy on the replaying chart asked the live account %q", calls)
	}
	if after := len(ts.replayAccount().History); after != before+1 {
		t.Errorf("Buy on the replaying chart left the replay account with %d fills, want %d", after, before+1)
	}
}

// A ticket opened on a working order is that order's account's: the Trading panel's are live, the Replay
// Trading tab's the replay's, and an order line's that of the chart it is on.
func TestTheTicketOnAnOrderIsItsAccounts(t *testing.T) {
	ts, ft := replayTradeShell(t, twoBTC, nil)
	ft.price(btc, 100)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(50), Qty: 1}))
	ts.settleTrading(t)
	ts.startAt(1, 300)
	waitReplay(t, ts)
	tk := &ts.tradingOf().ticket

	// The Trading panel's modify of the live order, with the replaying chart active.
	ts.activate(ts.slots[1])
	ts.w.Frame()
	live := ts.orderRows()[0]
	ts.openTicketOn(live, false)
	if !tk.open || tk.replay || tk.modify != live.ID {
		t.Errorf("the panel's modify of a live order opened a ticket %v, the replay's %v, on %q", tk.open, tk.replay, tk.modify)
	}
	ts.closeTicket()

	// A click on the live order's line on the live chart, with the replaying chart still active.
	ts.within(ts.slots[0], func() {
		ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLinePre + live.ID, Kind: "click"})
	})
	if !tk.open || tk.replay || tk.modify != live.ID {
		t.Errorf("the live line's click opened a ticket %v, the replay's %v, on %q", tk.open, tk.replay, tk.modify)
	}
	ts.closeTicket()

	// The Replay Trading tab's modify of a replay order, with the live chart active.
	ts.within(ts.slots[1], func() {
		ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(1), Qty: 2}, nil)
	})
	ts.w.Frame()
	if len(ts.replayAccount().Orders) != 1 {
		t.Fatalf("the replay account has the orders %+v", ts.replayAccount().Orders)
	}
	ro := ts.replayAccount().Orders[0]
	ts.activate(ts.slots[0])
	ts.w.Frame()
	ts.openTicketOn(ro, true)
	if !tk.open || !tk.replay || tk.slotID != ts.slots[1].id || tk.modify != ro.ID {
		t.Errorf("the Replay Trading tab's modify opened a ticket %v, the replay's %v for chart %d, on %q", tk.open, tk.replay, tk.slotID, tk.modify)
	}
	ts.closeTicket()
}

// lateAnswer places on the fake and answers only after the caller's context is gone, as a request whose
// answer was lost does, slow times.
type lateAnswer struct {
	*tradingFake
	mu   sync.Mutex
	slow int
}

func (l *lateAnswer) Place(ctx context.Context, o paper.Order) (paper.Account, error) {
	a, err := l.tradingFake.Place(context.Background(), o)
	l.mu.Lock()
	slow := l.slow > 0
	if slow {
		l.slow--
	}
	l.mu.Unlock()
	if slow {
		<-ctx.Done()
		return paper.Account{}, ctx.Err()
	}
	return a, err
}

// cidsOf is the client ids of the places in calls, in order.
func cidsOf(calls []string) []string {
	var out []string
	for _, c := range calls {
		if _, cid, ok := strings.Cut(c, " cid "); ok && strings.HasPrefix(c, "place ") {
			out = append(out, cid)
		}
	}
	return out
}

// After "may have been placed", sending the same order again is a retry under the same client id, and
// sending a changed one is another order with an id of its own.
func TestAChangedTicketIsAnotherOrder(t *testing.T) {
	was := ticketTimeout
	ticketTimeout = 50 * time.Millisecond
	t.Cleanup(func() { ticketTimeout = was })
	ft := newTradingFake()
	ft.price(btc, 100)
	la := &lateAnswer{tradingFake: ft, slow: ticketTries}
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.cfg.Trading = la
	tk := &ts.tradingOf().ticket
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	ts.submitTicket()
	ts.settleTrading(t)
	if tk.refused == "" {
		t.Fatal("three lost answers didn't say the order may have been placed")
	}
	first := cidsOf(ft.said())
	if len(first) != ticketTries || len(slices.Compact(slices.Clone(first))) != 1 {
		t.Fatalf("the three tries went with the ids %q", first)
	}

	// A changed order is another one.
	tk.side = paper.Sell
	tk.qty.SetText("7")
	ts.submitTicket()
	ts.settleTrading(t)
	sold := cidsOf(ft.said())
	if len(sold) != 1 || sold[0] == first[0] {
		t.Errorf("Sell 7 went with the ids %q after Buy 1's %q", sold, first[0])
	}
	a := must(t)(ft.Account(context.Background()))
	if !slices.ContainsFunc(a.History, func(x paper.Execution) bool { return x.Side == paper.Sell && x.Qty == 7 }) {
		t.Errorf("the ticket said Sell 7 went through, the account has %+v", a.History)
	}

	// The same order again after "may have been placed" is a retry: the engine knows the id and makes no
	// second order of it.
	tk.touched() // past "Start creating order"
	la.mu.Lock()
	la.slow = ticketTries
	la.mu.Unlock()
	ts.submitTicket()
	ts.settleTrading(t)
	lost := cidsOf(ft.said())
	if tk.refused == "" || len(lost) != ticketTries || len(slices.Compact(slices.Clone(lost))) != 1 {
		t.Fatalf("three lost answers went with the ids %q and said %q", lost, tk.refused)
	}
	ts.submitTicket()
	ts.settleTrading(t)
	if again := cidsOf(ft.said()); len(again) != 1 || again[0] != lost[0] {
		t.Errorf("the same order sent again went with %q, want %q", again, lost[0])
	}
	a = must(t)(ft.Account(context.Background()))
	if n := len(a.History); n != 3 {
		t.Errorf("the account has %d fills, want Buy 1 and Sell 7 twice: %+v", n, a.History)
	}
}

// The menu's limit row places the side it showed, also when the price crossed the row's price after the
// menu opened.
func TestTheMenuRowKeepsItsSide(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	price := ts.lastClose() - 10
	label := ts.priceText(btc, price)
	ts.openChartMenu(chart.DrawingEvent{Label: label, Price: price})
	i := ts.rowStarting(t, ts.cmenu.menu.Items, "Buy 1 "+ticker(btc))
	// The price falls under the row's before the pick.
	d := ts.chart.Data()
	bars := d.Bars
	d.Bars = slices.Clone(bars)
	d.Bars[len(d.Bars)-1].Close = price - 10
	t.Cleanup(func() { d.Bars = bars })
	if ts.limitSide(price) != paper.Sell {
		t.Fatal("the test's price didn't cross")
	}
	ts.cmenu.pick(i)
	ts.cmenu.menu.Close(&ts.host)
	if tk := &ts.tradingOf().ticket; !tk.open || tk.side != paper.Buy || tk.orderType() != paper.Limit {
		t.Errorf("the row that said Buy opened the ticket %v to %s a %s", tk.open, tk.side, tk.orderType())
	}
}

// An answer to a ticket that has been opened again since is not the new ticket's: it neither shows its
// refusal in it nor closes it; the refusal is a toast.
func TestALateAnswerLeavesAReopenedTicket(t *testing.T) {
	ft := newTradingFake()
	ft.price(btc, 100)
	ts := tradeShell(t, btcChart+`}`, ft)
	gate := make(chan struct{})
	ft.mu.Lock()
	ft.gate = gate
	ft.fail = errors.New("order rejected: not enough buying power for the old order")
	ft.mu.Unlock()
	tk := &ts.tradingOf().ticket
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	ts.submitTicket()
	ts.openTicket(btc, paper.Sell, paper.Limit, 120, "")
	ts.w.Frame()
	close(gate)
	ts.settleTrading(t)
	if !tk.open || tk.refused != "" || tk.side != paper.Sell {
		t.Errorf("the old order's refusal reached the new ticket: open %v, refused %q, side %s", tk.open, tk.refused, tk.side)
	}
	if !ts.sawToast("Not enough buying power for the old order") {
		t.Error("no toast says the old order was refused")
	}
}

// withRev is a with the engine's revision rev.
func withRev(a paper.Account, rev uint64) paper.Account {
	a.Extra = map[string]json.RawMessage{paper.RevKey: json.RawMessage(strconv.FormatUint(rev, 10))}
	return a
}

// An account older than the one the shell has (an answer that came after a newer change) doesn't replace
// it.
func TestAnOlderAccountDoesntReplaceANewer(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	newer, older := *paper.Fresh(0), *paper.Fresh(0)
	newer.Balance, older.Balance = 90_000, 95_000
	ts.setAccount(withRev(newer, 7))
	ts.setAccount(withRev(older, 6))
	if c := ts.account().Balance; c != 90_000 {
		t.Errorf("the account of revision 6 replaced that of 7: cash %v", c)
	}
	ts.setAccount(withRev(older, 8))
	if c := ts.account().Balance; c != 95_000 {
		t.Errorf("the account of revision 8 didn't replace that of 7: cash %v", c)
	}
}

// A take profit or a stop loss entered in percent is a price on the chart's tick.
func TestPercentBracketsAreOnTheTick(t *testing.T) {
	for _, c := range []struct {
		entry, pct, tick float64
		tp               bool
		want             float64
	}{
		{100.13, 1.37, 0.01, true, 101.50},       // 101.501781
		{100.13, 1.37, 0.01, false, 98.76},       // 98.758219
		{27.5, 3, 0.5, true, 28.5},               // 28.325
		{0.012347, 10, 0.000001, true, 0.013582}, // 0.0135817
	} {
		if got := bracketPrice(c.entry, paper.Buy, c.tp, c.pct, unitPercent, c.tick, 1); got != c.want {
			t.Errorf("%v%% from %v on a tick of %v is %v, want %v", c.pct, c.entry, c.tick, got, c.want)
		}
	}
}

// The Buy and Sell buttons' ids are trading's own, so that its reading of the chart's clicks leaves other
// owners' alone.
func TestTheBuySellIDsAreTradings(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	for _, b := range ts.buySellButtons(ts.cur()) {
		if !strings.HasPrefix(b.ID, buySellOwner+":") {
			t.Errorf("the button %q has the id %q", b.Text, b.ID)
		}
	}
}

// A click on the legend's Buy button opens the ticket: the shell's one reader of the legend's clicks hands
// it to trading, beside the data and market marks' own.
func TestAClickOnBuyReachesTrading(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.w.Frame()
	r := ts.markOf(t, ts.slot, buySellPre+"buy")
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	if tk := &ts.tradingOf().ticket; !tk.open || tk.side != paper.Buy {
		t.Errorf("a click on Buy left the ticket open %v on %s", tk.open, tk.side)
	}
}

// A market order with a take profit in ticks, sent again unchanged after "may have been placed", is the same
// order also when the price moved meanwhile: its bracket's price follows the last price, the ticket doesn't.
func TestAResentBracketedMarketOrderIsOneOrder(t *testing.T) {
	was := ticketTimeout
	ticketTimeout = 50 * time.Millisecond
	t.Cleanup(func() { ticketTimeout = was })
	ft := newTradingFake()
	ft.price(btc, 100)
	la := &lateAnswer{tradingFake: ft, slow: ticketTries}
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.cfg.Trading = la
	tk := &ts.tradingOf().ticket
	ts.setPrice(btc, 100)
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	tk.unit.Value = unitTicks
	tk.tpOn.On = true
	tk.tp.SetText("100")
	ts.w.Frame()
	ts.submitTicket()
	ts.settleTrading(t)
	first := cidsOf(ft.said())
	if tk.refused == "" || len(first) == 0 {
		t.Fatalf("three lost answers sent %q and said %q", first, tk.refused)
	}
	ts.setPrice(btc, 105)
	ts.submitTicket()
	ts.settleTrading(t)
	if again := cidsOf(ft.said()); len(again) != 1 || again[0] != first[0] {
		t.Errorf("the unchanged ticket went again with %q, want %q", again, first[0])
	}
	a := must(t)(ft.Account(context.Background()))
	if n := len(a.History); n != 1 {
		t.Errorf("the unchanged ticket sent again made %d fills, want 1", n)
	}
}

// Money brackets are prices on the tick too.
func TestMoneyBracketsAreOnTheTick(t *testing.T) {
	// 100.13 + 50/3 = 116.7966…
	if got := bracketPrice(100.13, paper.Buy, true, 50, unitMoney, 0.01, 3); got != 116.80 {
		t.Errorf("50 over 3 units from 100.13 is %v, want 116.80", got)
	}
}

// Once the shell has an account with a revision, one without (0) is older.
func TestAnAccountWithoutARevisionDoesntReplaceOneWith(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	newer := *paper.Fresh(0)
	newer.Balance = 90_000
	ts.setAccount(withRev(newer, 3))
	plain := *paper.Fresh(0)
	plain.Balance = 80_000
	ts.setAccount(plain)
	if c := ts.account().Balance; c != 90_000 {
		t.Errorf("an account without a revision replaced one of revision 3: cash %v", c)
	}
}

// The pinned buttons' cover starts at the left edge of the column it would cut, so a cell beside them shows
// whole or not at all: in the dogfood run of 2026-12-21 the Positions row read "36" of a trade value of
// 36,799.77, "45," of 45,990.00 and "2026-12-2" of a placing time.
func TestThePinnedButtonsCoverWholeColumns(t *testing.T) {
	edges := []int{0, 100, 230, 360, 456} // three columns, then the buttons' column from 360
	for _, c := range []struct{ x, want int }{
		{300, 230}, // inside the third column: from its start
		{230, 230}, // at its start
		{120, 100}, // inside the second
		{380, 380}, // in the buttons' own column
		{-5, -5},   // left of the table
	} {
		if got := tkPinCover(edges, c.x); got != c.want {
			t.Errorf("a cover from %d starts at %d, want %d", c.x, got, c.want)
		}
	}
}
