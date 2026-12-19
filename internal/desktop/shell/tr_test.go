package shell

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

// The fake account sets a position's exits and moves a group as the engine does.
func (f *tradingFake) SetExits(_ context.Context, symbol string, x paper.Bracket) (paper.Account, error) {
	call := "exits " + symbol
	if x.TakeProfit != nil {
		call += fmt.Sprintf(" tp %v", *x.TakeProfit)
	}
	if x.StopLoss != nil {
		call += fmt.Sprintf(" sl %v", *x.StopLoss)
	}
	return f.change(call, func(a *paper.Account, at int64) ([]paper.Execution, error) {
		return nil, a.SetExitsAt(symbol, x, paper.Price{Last: f.prices[symbol]}, at)
	})
}

func (f *tradingFake) MoveGroup(_ context.Context, id string, price float64) (paper.Account, error) {
	return f.change(fmt.Sprintf("group %s @%v", id, price), func(a *paper.Account, at int64) ([]paper.Execution, error) {
		if err := a.MoveGroupAt(id, price, at); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// trLong is a shell whose account is long 2 of the chart's symbol, bought at its last close, with no exits.
func trLong(t *testing.T) (*testShell, *tradingFake, float64) {
	t.Helper()
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	last := ts.lastClose()
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 2}))
	ft.said()
	ts.settleTrading(t)
	return ts, ft, last
}

func trEvent(id, kind, part string, price float64) chart.PriceLineEvent {
	return chart.PriceLineEvent{Owner: orderLinesOwner, ID: id, Kind: kind, Part: part, Price: price}
}

func trHas(lines []chart.PriceLine, id string) bool {
	return slices.ContainsFunc(lines, func(l chart.PriceLine) bool { return l.ID == id })
}

func trTabNames(l chart.PriceLine) string {
	var out []string
	for _, t := range l.Tabs {
		out = append(out, t.Label)
	}
	return strings.Join(out, " ")
}

// A position's line has TradingView's ghost tabs for the exits it doesn't have: TP over the box and SL under
// it. One that the position has as an order has no tab.
func TestTrGhostTabsForTheMissingExits(t *testing.T) {
	ts, ft, last := trLong(t)
	pos := lineByID(t, ts.orderLines(ts.cur()), positionLineID)
	if trTabNames(pos) != "TP SL" || !pos.Tabs[0].Above || pos.Tabs[1].Above {
		t.Fatalf("a position without exits has the tabs %+v", pos.Tabs)
	}
	must(t)(ft.SetExits(context.Background(), btc, paper.Bracket{TakeProfit: fp(last + 20)}))
	ts.settleTrading(t)
	if pos := lineByID(t, ts.orderLines(ts.cur()), positionLineID); trTabNames(pos) != "SL" {
		t.Errorf("with a take profit the tabs are %+v", pos.Tabs)
	}
	// The chart draws them at the box when the pointer is there.
	ts.w.Frame()
	box, ok := ts.chart.PriceLineBox(orderLinesOwner, positionLineID)
	if !ok {
		t.Fatal("the position's line isn't on the chart")
	}
	at := ts.cur().rect.Min
	ts.w.Move(float32(at.X+box.Min.X+3), float32(at.Y+box.Min.Y+box.Dy()/2))
	ts.w.Frame()
	if _, ok := ts.chart.PriceLineTab(orderLinesOwner, positionLineID, trKindSL); !ok {
		t.Error("with the pointer on the box the chart draws no SL tab")
	}
	if _, ok := ts.chart.PriceLineTab(orderLinesOwner, positionLineID, trKindTP); ok {
		t.Error("the chart draws a TP tab beside a take profit that is there")
	}
}

// A tab dragged out leaves a line where it is dropped and turns the ticket into the position's form, with
// the price in it; nothing is sent until Confirm, which is one SetExits with both levels. The position's
// line's ✓ is the same confirmation.
func TestTrDraggingTPOutOfAPosition(t *testing.T) {
	ts, ft, last := trLong(t)
	st := ts.tradingOf()
	ts.orderLineEvent(trEvent(positionLineID, "drag", trKindTP, last+10))
	lines := ts.orderLines(ts.cur())
	ghost := lineByID(t, lines, trExitLineID(trKindTP))
	if ghost.Price != last+10 || ghost.Color != olTakeProfit || ghost.Label != "+20.00 USD" || st.tr.pos.on || st.ticket.open {
		t.Fatalf("mid-drag the line is %+v, the form on: %v", ghost, st.tr.pos.on)
	}
	if pos := lineByID(t, lines, positionLineID); trTabNames(pos) != "SL" {
		t.Errorf("mid-drag the position's tabs are %+v", pos.Tabs)
	}
	ts.orderLineEvent(trEvent(positionLineID, "drop", trKindTP, last+12))
	ts.settleTrading(t)
	f := &st.tr.pos
	if !f.on || !st.ticket.open || !f.tpOn.On || f.slOn.On || f.tp.Text() != ts.priceText(btc, last+12) || len(ft.said()) != 0 {
		t.Fatalf("after the drop the form is on %v with TP %v at %q", f.on, f.tpOn.On, f.tp.Text())
	}
	for _, want := range []string{"Long 2 @ " + ts.priceLabel(btc, last), "Exits", "Take profit", "Stop loss", "Confirm", "Discard", "12 ticks"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(st.ticket.rect) {
			t.Errorf("the form doesn't show %q", want)
		}
	}
	lines = ts.orderLines(ts.cur())
	pos := lineByID(t, lines, positionLineID)
	if len(pos.Buttons) != 2 || pos.Buttons[0].Kind != "confirm" || pos.Buttons[1].Kind != "discard" || lineByID(t, lines, trExitLineID(trKindTP)).Price != last+12 {
		t.Fatalf("after the drop the position's line has %+v", pos.Buttons)
	}
	// The line that was dropped can be moved again, and the form follows it.
	ts.orderLineEvent(trEvent(trExitLineID(trKindTP), "drop", "", last+15))
	if f.tp.Text() != ts.priceText(btc, last+15) {
		t.Errorf("after the line moved the form has %q", f.tp.Text())
	}
	// A stop loss beside it, typed into the form.
	f.slOn.On = true
	f.sl.SetText(ts.priceText(btc, last-5))
	ts.orderLineEvent(trEvent(positionLineID, "confirm", "", 0))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != fmt.Sprintf("exits %s tp %v sl %v", btc, last+15, last-5) {
		t.Fatalf("the ✓ asked %q", calls)
	}
	a := ts.account()
	if tp, sl := a.Exits(btc); tp == nil || *tp != last+15 || sl == nil || *sl != last-5 || f.on || st.ticket.open {
		t.Fatalf("after the ✓ the exits are %v and %v, the form on: %v, the ticket open: %v", tp, sl, f.on, st.ticket.open)
	}
	lines = ts.orderLines(ts.cur())
	if pos := lineByID(t, lines, positionLineID); len(pos.Tabs) != 0 || trHas(lines, trExitLineID(trKindTP)) {
		t.Errorf("with both exits the position's line has %+v", pos.Tabs)
	}
	// They are in the Positions tab, and in the log in TradingView's words.
	if log := a.ActivityLog(); !strings.HasPrefix(log[2].Text, "Modify position for symbol "+btc+" with SL ") {
		t.Errorf("the log says %q", log[2].Text)
	}
}

// A level the price has reached is refused before anything is sent, in TradingView's words: a long's take
// profit must be above the price and its stop loss below it. Confirm is off meanwhile.
func TestTrACrossedLevelIsRefusedInTheForm(t *testing.T) {
	ts, ft, last := trLong(t)
	st := ts.tradingOf()
	ts.orderLineEvent(trEvent(positionLineID, "drop", trKindTP, last-10))
	ts.settleTrading(t)
	f := &st.tr.pos
	if got := ts.trFormCheck(); got != "Take profit must be above the last price" {
		t.Fatalf("a take profit under the price: %q", got)
	}
	if _, ok := ts.w.Find("Take profit must be above the last price"); !ok || !f.confirm.Disabled {
		t.Errorf("the form doesn't say it, or Confirm is on: %v", !f.confirm.Disabled)
	}
	ts.trConfirmPosition()
	ts.orderLineEvent(trEvent(positionLineID, "confirm", "", 0))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 || !f.on {
		t.Fatalf("a crossed level asked %q", calls)
	}
	f.tpOn.On, f.slOn.On = false, true
	f.sl.SetText(ts.priceText(btc, last+10))
	if got := ts.trFormCheck(); got != "Stop loss must be below the last price" {
		t.Errorf("a stop loss over the price: %q", got)
	}
	f.sl.SetText("")
	if got := ts.trFormCheck(); got != "Enter the stop loss, or switch it off" {
		t.Errorf("an empty stop loss: %q", got)
	}
	// The engine refuses it too, should it be sent.
	if _, err := ft.SetExits(context.Background(), btc, paper.Bracket{StopLoss: fp(last + 10)}); err == nil {
		t.Error("the account took a stop loss over the price")
	}
}

// Discard and the ↶ send nothing and give the ticket back as it was: an order being entered is still there.
func TestTrDiscardGivesTheTicketBack(t *testing.T) {
	ts, ft, last := trLong(t)
	st := ts.tradingOf()
	ts.openTicket(btc, paper.Sell, paper.Limit, last+50, "")
	st.ticket.qty.SetText("3")
	ts.w.Frame()
	ts.orderLineEvent(trEvent(positionLineID, "drop", trKindSL, last-10))
	ts.settleTrading(t)
	if !st.tr.pos.on || !st.tr.pos.slOn.On {
		t.Fatal("the drop of SL opened no form")
	}
	tkClick(t, ts, "Discard")
	ts.settleTrading(t)
	tk := &st.ticket
	if st.tr.pos.on || !tk.open || tk.modify != "" || tk.side != paper.Sell || tk.orderType() != paper.Limit || tk.qty.Text() != "3" ||
		tk.price.Text() != ts.priceText(btc, last+50) || len(ft.said()) != 0 {
		t.Fatalf("after Discard the ticket is open %v, %s %s %q at %q", tk.open, tk.side, tk.orderType(), tk.qty.Text(), tk.price.Text())
	}
	if lines := ts.orderLines(ts.cur()); trHas(lines, trExitLineID(trKindSL)) || trTabNames(lineByID(t, lines, positionLineID)) != "TP SL" {
		t.Errorf("after Discard the chart still has the stop's line")
	}
	// From a closed ticket, the ↶ closes it again.
	ts.closeTicket()
	ts.orderLineEvent(trEvent(positionLineID, "drop", trKindTP, last+10))
	ts.orderLineEvent(trEvent(positionLineID, "discard", "", 0))
	ts.settleTrading(t)
	if tk.open || st.tr.pos.on || len(ft.said()) != 0 {
		t.Errorf("after the ↶ the ticket is open: %v", tk.open)
	}
	// A position that changes under the form closes it, and nothing is sent.
	ts.orderLineEvent(trEvent(positionLineID, "drop", trKindTP, last+10))
	must(t)(ft.Close(context.Background(), btc, 1))
	ft.said()
	ts.settleTrading(t)
	if st.tr.pos.on || !ts.sawToast("changed: nothing was sent") {
		t.Errorf("after the position changed the form is on: %v", st.tr.pos.on)
	}
}

// With One-click trading the drop is the change, and a refusal is said.
func TestTrOneClickDropSendsTheExit(t *testing.T) {
	ts, ft, last := trLong(t)
	patch(t, ts, "settings", `{"trading":{"oneClick":true}}`)
	ts.w.Frame()
	ts.orderLineEvent(trEvent(positionLineID, "drop", trKindSL, last-10))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != fmt.Sprintf("exits %s sl %v", btc, last-10) || ts.tradingOf().tr.pos.on {
		t.Fatalf("the drop asked %q", calls)
	}
	// A second one keeps the first.
	ts.orderLineEvent(trEvent(positionLineID, "drop", trKindTP, last+10))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != fmt.Sprintf("exits %s tp %v sl %v", btc, last+10, last-10) {
		t.Fatalf("the second drop asked %q", calls)
	}
}

// The position's row has a pencil that opens the same form, with the exits it has.
func TestTrEditPositionOpensTheForm(t *testing.T) {
	ts, ft, last := trLong(t)
	must(t)(ft.SetExits(context.Background(), btc, paper.Bracket{TakeProfit: fp(last + 20)}))
	ft.said()
	ts.openBottom(tradingTab)
	ts.settleTrading(t)
	tkClick(t, ts, trEditPosition+" "+ticker(btc))
	ts.settleTrading(t)
	f := &ts.tradingOf().tr.pos
	if !f.on || !f.tpOn.On || f.slOn.On || f.tp.Text() != ts.priceText(btc, last+20) || f.sl.Text() != ts.priceText(btc, last-25) {
		t.Fatalf("the form is on %v with %q and %q", f.on, f.tp.Text(), f.sl.Text())
	}
	// Nothing was changed: Confirm sends nothing and the form goes.
	ts.trConfirmPosition()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 || f.on {
		t.Errorf("an unchanged form asked %q", calls)
	}
	// The take profit's own line, dragged while the form is open, fills the form and sends nothing.
	ts.trOpenPosition(btc, false)
	tp := ft.orderID("take profit")
	ts.orderLineEvent(trEvent(orderLineID(tp), "drop", "", last+30))
	ts.settleTrading(t)
	if f.tp.Text() != ts.priceText(btc, last+30) || len(ft.said()) != 0 || lineByID(t, ts.orderLines(ts.cur()), orderLineID(tp)).Price != last+30 {
		t.Fatalf("after its line moved the form has %q", f.tp.Text())
	}
	// Switched off in the form, its line goes, and Confirm cancels it.
	f.tpOn.On = false
	if trHas(ts.orderLines(ts.cur()), orderLineID(tp)) {
		t.Error("a take profit switched off in the form still has its line")
	}
	ts.trConfirmPosition()
	ts.settleTrading(t)
	a := ts.account()
	if calls := ft.said(); len(calls) != 1 || calls[0] != "exits "+btc || len(a.Orders) != 0 {
		t.Errorf("Confirm asked %q and left %d orders", calls, len(a.Orders))
	}
}

// While an order's line is dragged the ticket is that order's form, and its Confirm is the line's ✓: one
// Modify, not two. Discard puts the line back.
func TestTrADraggedOrderTurnsTheTicketIntoItsForm(t *testing.T) {
	ft := newTradingFake()
	ft.price(btc, 100)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(80), Qty: 2}))
	ft.said()
	ts := tradeShell(t, btcChart+`}`, ft)
	st := ts.tradingOf()
	tk := &st.ticket
	id := ft.orderID("")
	// A closed ticket stays closed while the line moves, and opens on the drop.
	ts.orderLineEvent(trEvent(orderLineID(id), "drag", "", 84))
	if tk.open {
		t.Fatal("the ticket opened under the pointer")
	}
	ts.orderLineEvent(trEvent(orderLineID(id), "drop", "", 85))
	ts.settleTrading(t)
	if !tk.open || tk.modify != id || tk.price.Text() != ts.priceText(btc, 85) {
		t.Fatalf("after the drop the ticket is open %v on %q at %q", tk.open, tk.modify, tk.price.Text())
	}
	for _, want := range []string{ticker(btc) + ", order " + id, "Buy Limit 2 @ " + ts.priceLabel(btc, 80), "Confirm", "Discard"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("the form doesn't show %q", want)
		}
	}
	// Discard in the form: the line is back, the ticket closed as it was, nothing sent.
	tkClick(t, ts, "Discard")
	ts.settleTrading(t)
	if tk.open || st.ol.drag.on || len(ft.said()) != 0 || lineByID(t, ts.orderLines(ts.cur()), orderLineID(id)).Price != 80 {
		t.Fatalf("after Discard the ticket is open %v and the drag %+v", tk.open, st.ol.drag)
	}
	// Confirm in the form: one Modify, and the line has no ✓ left to send a second.
	ts.orderLineEvent(trEvent(orderLineID(id), "drop", "", 85))
	ts.settleTrading(t)
	tkClick(t, ts, "Confirm")
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "modify "+id+" 0 @85" {
		t.Fatalf("Confirm asked %q", calls)
	}
	ts.orderLineEvent(trEvent(orderLineID(id), "confirm", "", 0))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 || st.ol.drag.on || tk.open {
		t.Fatalf("a ✓ after Confirm asked %q", calls)
	}
	// A price typed into the form moves the line, which then has the ✓ and the ↶; the ✓ sends what the form
	// has, the quantity too, once.
	o, _ := ts.olOrder(id, false)
	ts.openTicketOn(o, false)
	tk.price.SetText("82")
	tk.qty.SetText("3")
	ts.w.Frame()
	l := lineByID(t, ts.orderLines(ts.cur()), orderLineID(id))
	if l.Price != 82 || len(l.Buttons) != 2 || !st.ol.drag.on {
		t.Fatalf("after 82 was typed the line is %+v", l)
	}
	ts.orderLineEvent(trEvent(orderLineID(id), "confirm", "", 0))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "modify "+id+" 3 @82" {
		t.Fatalf("the ✓ asked %q", calls)
	}
	// The order's own price typed back takes the ✓ away.
	o, _ = ts.olOrder(id, false)
	ts.openTicketOn(o, false)
	tk.price.SetText("90")
	ts.w.Frame()
	tk.price.SetText(ts.priceText(btc, 82))
	ts.w.Frame()
	if st.ol.drag.on {
		t.Error("with the order's own price in the form its line still waits for a ✓")
	}
	// An order that goes while its form is open takes the form with it.
	must(t)(ft.Cancel(context.Background(), id))
	ts.settleTrading(t)
	if tk.open {
		t.Error("the form of a cancelled order stayed")
	}
}

// An open ticket turns into the order's form as soon as its line moves, and is the order being entered again
// after the ↶.
func TestTrAnOpenTicketFollowsTheDrag(t *testing.T) {
	ft := newTradingFake()
	ft.price(btc, 100)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(80), Qty: 2}))
	ft.said()
	ts := tradeShell(t, btcChart+`}`, ft)
	tk := &ts.tradingOf().ticket
	id := ft.orderID("")
	ts.openTicket(btc, paper.Sell, paper.Market, 0, "")
	tk.qty.SetText("7")
	ts.orderLineEvent(trEvent(orderLineID(id), "drag", "", 84))
	if tk.modify != id || tk.price.Text() != ts.priceText(btc, 84) {
		t.Fatalf("mid-drag the ticket is on %q at %q", tk.modify, tk.price.Text())
	}
	ts.orderLineEvent(trEvent(orderLineID(id), "drop", "", 86))
	ts.settleTrading(t)
	if tk.price.Text() != ts.priceText(btc, 86) {
		t.Errorf("after the drop the form has %q", tk.price.Text())
	}
	ts.orderLineEvent(trEvent(orderLineID(id), "discard", "", 0))
	ts.settleTrading(t)
	if !tk.open || tk.modify != "" || tk.side != paper.Sell || tk.qty.Text() != "7" || len(ft.said()) != 0 {
		t.Errorf("after the ↶ the ticket is open %v on %q, %s %q", tk.open, tk.modify, tk.side, tk.qty.Text())
	}
}

// With Shift held an entry's brackets move with it, and the confirmation is one move of the group. Without
// it the brackets stay, and TradingView's hint is said once.
func TestTrShiftDragsTheGroup(t *testing.T) {
	ft := newTradingFake()
	ft.price(btc, 100)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(80), Qty: 2,
		Bracket: paper.Bracket{TakeProfit: fp(95), StopLoss: fp(70)}}))
	ft.said()
	ts := tradeShell(t, btcChart+`}`, ft)
	id, tp, sl := ft.orderID(""), ft.orderID("take profit"), ft.orderID("stop loss")
	ts.orderLineEvent(trEvent(orderLineID(id), "drop", "", 82))
	ts.settleTrading(t)
	if !ts.sawToast(trShiftHint) {
		t.Error("a group's entry dropped without Shift says no hint")
	}
	ts.orderLineEvent(trEvent(orderLineID(id), "discard", "", 0))
	shift := trEvent(orderLineID(id), "drag", "", 84)
	shift.Shift = true
	ts.orderLineEvent(shift)
	lines := ts.orderLines(ts.cur())
	if lineByID(t, lines, orderLineID(tp)).Price != 99 || lineByID(t, lines, orderLineID(sl)).Price != 74 {
		t.Fatalf("with Shift the brackets are at %v and %v, want 99 and 74", lineByID(t, lines, orderLineID(tp)).Price, lineByID(t, lines, orderLineID(sl)).Price)
	}
	shift.Kind, shift.Price = "drop", 85
	ts.orderLineEvent(shift)
	ts.settleTrading(t)
	ts.orderLineEvent(trEvent(orderLineID(id), "confirm", "", 0))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "group "+id+" @85" {
		t.Fatalf("the ✓ asked %q", calls)
	}
	for _, o := range ts.account().Orders {
		if want := map[string]float64{id: 85, tp: 100, sl: 75}[o.ID]; *o.Price != want {
			t.Errorf("the order %s (%s) is at %v, want %v", o.ID, o.Note, *o.Price, want)
		}
	}
}

// The Activity log has the account's calls in TradingView's sentences, and Analytics the Trade history's
// sums, each the engine's.
func TestTrTheActivityLogAndAnalyticsTabs(t *testing.T) {
	ts, ft := pmMoneyShell(t)
	ft.price(btc, 45791.05)
	must(t)(ft.Close(context.Background(), btc, 0))
	ts.settleTrading(t)
	ts.openBottom(tradingTab)
	ts.showTradingTab(trTabActivity)
	ts.w.Frame()
	a := ts.account()
	log := a.ActivityLog()
	if len(log) != 4 {
		t.Fatalf("the log is %+v", log)
	}
	tkShows(t, ts, "the Activity log", "Time", "Text", "Call to place market order to sell 1 units of symbol BINANCE:BTCUSDT", ts.tradeTime(log[0].Time))
	if log[3].Text != "Call to place market order to buy 1 units of symbol BINANCE:BTCUSDT" {
		t.Errorf("the log begins with %q", log[3].Text)
	}
	if !ts.saw("has been executed at price 45791.05 for 1 units") {
		t.Error("the log doesn't show the fill")
	}
	ts.showTradingTab(trTabAnalytics)
	ts.w.Frame()
	an := a.Analytics()
	if an.Trades != 1 || an.Profitable != 0 || pmRound2(an.Expectancy) != -18.94 {
		t.Fatalf("the analytics are %+v", an)
	}
	tkShows(t, ts, "Analytics", "Profitable trades", "0.00%", "0/1", "Profit factor", "0.000", "Expectancy", "−18.94", "Average R:R", "—", "Performance")
	if !ts.saw("Cumulative PnL") {
		t.Error("the tab has no Cumulative PnL")
	}
	p := &ts.tradingOf().panel.analytics
	if len(p.points) != 1 || p.plot.Empty() {
		t.Errorf("the curve has %d points in %v", len(p.points), p.plot)
	}
	// A second trade, a win: two points, the later one higher on the screen.
	ft.price(btc, 45800)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 1}))
	ft.price(btc, 45900)
	must(t)(ft.Close(context.Background(), btc, 0))
	ts.settleTrading(t)
	ts.w.Frame()
	if len(p.points) != 2 || p.points[1].Y >= p.points[0].Y || p.points[1].X <= p.points[0].X {
		t.Errorf("after a win the curve is %v", p.points)
	}
	tkShows(t, ts, "Analytics after a win", "50.00%", "1/2")
	// An account that closed nothing says so.
	ts2 := tradeShell(t, btcChart+`}`, newTradingFake())
	ts2.openBottom(tradingTab)
	ts2.showTradingTab(trTabAnalytics)
	ts2.w.Frame()
	tkShows(t, ts2, "an empty account's Analytics", "0/0")
	if !ts2.saw(trNoTrades) {
		t.Error("an empty account's Analytics doesn't say that nothing was closed")
	}
	ts2.showTradingTab(trTabActivity)
	ts2.w.Frame()
	tkShows(t, ts2, "an empty account's log", trNoActivity)
}

// A stock's quantity is in Shares, as TradingView's ticket names it; anything else is in Units.
func TestTrSharesForAStock(t *testing.T) {
	if trUnitsLabel("NASDAQ:AAPL") != "Shares" || trUnitsLabel(btc) != "Units" || trUnitsLabel("FX:EURUSD") != "Units" {
		t.Fatalf("the labels are %q, %q and %q", trUnitsLabel("NASDAQ:AAPL"), trUnitsLabel(btc), trUnitsLabel("FX:EURUSD"))
	}
	ft := newTradingFake()
	ft.price("NASDAQ:AAPL", 250)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openTicket("NASDAQ:AAPL", paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	if got, ok := ts.w.Find("Shares"); !ok || !got.In(ts.tradingOf().ticket.rect) {
		t.Error("a stock's ticket doesn't say Shares")
	}
	if _, ok := ts.w.Find("Units"); ok {
		t.Error("a stock's ticket says Units")
	}
}

// The replay account's position takes exits the same way, checked against the replayed price.
func TestTrTheReplayAccountsExits(t *testing.T) {
	a := paper.Fresh(0)
	if _, err := a.Place(paper.Order{Symbol: btc, Side: paper.Sell, Type: paper.Market, Qty: 1}, 100, 1000, series.Freshness{}); err != nil {
		t.Fatal(err)
	}
	if err := a.SetExitsAt(btc, paper.Bracket{TakeProfit: fp(110)}, paper.Price{Last: 100}, 2000); err == nil || refusal(err) != "Take profit must be below the last price" {
		t.Errorf("a short's take profit over the price: %v", err)
	}
	if err := a.SetExitsAt(btc, paper.Bracket{TakeProfit: fp(90), StopLoss: fp(105)}, paper.Price{Last: 100}, 2000); err != nil {
		t.Fatal(err)
	}
	if tp, sl := a.Exits(btc); *tp != 90 || *sl != 105 {
		t.Errorf("the exits are %v and %v", *tp, *sl)
	}
}

// An order at a finer price than the chart writes isn't moved by opening its form, or by a Confirm that
// changes its quantity only.
func TestTrAFinerPriceIsNotMovedByTheForm(t *testing.T) {
	ft := newTradingFake()
	ft.price(btc, 100)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(80.4321), Qty: 2}))
	ft.said()
	ts := tradeShell(t, btcChart+`}`, ft)
	o := ts.orderRows()[0]
	if ts.priceText(btc, 80.4321) == "80.4321" {
		t.Skip("the chart writes the order's price in full")
	}
	ts.openTicketOn(o, false)
	ts.w.Frame()
	if d := ts.tradingOf().ol.drag; d.on {
		t.Fatalf("opening the form moved the line: %+v", d)
	}
	ts.tradingOf().ticket.qty.SetText("3")
	ts.submitTicket()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "modify "+o.ID+" 3" {
		t.Fatalf("Confirm asked %q", calls)
	}
	if got := ts.orderRows()[0]; *got.Price != 80.4321 {
		t.Errorf("the order's price is %v", *got.Price)
	}
}

// A live position in a symbol the paper account doesn't trade has no ⇅ on its line: it can only be closed.
// The replay account trades every symbol, and its position keeps the button.
func TestTrNoReverseOnANonTradablePosition(t *testing.T) {
	const nse = "NSE:RELIANCE"
	if paper.Tradable(nse) {
		t.Skip("the paper account trades NSE")
	}
	ft := newTradingFake()
	ft.acct.Positions[nse] = paper.Position{Qty: 2, Avg: 100}
	ts := tradeShell(t, `{"panes":[{"symbol":"`+nse+`","tf":"1h"}]}`, ft)
	kinds := func() []string {
		var out []string
		for _, b := range lineByID(t, ts.orderLines(ts.cur()), positionLineID).Buttons {
			out = append(out, b.Kind)
		}
		return out
	}
	if got := kinds(); !slices.Equal(got, []string{"close"}) {
		t.Errorf("a non-tradable position's line has the buttons %v, want close only", got)
	}
	ts2, _, _ := trLong(t)
	if got := func() []string {
		var out []string
		for _, b := range lineByID(t, ts2.orderLines(ts2.cur()), positionLineID).Buttons {
			out = append(out, b.Kind)
		}
		return out
	}(); !slices.Equal(got, []string{"close", "reverse"}) {
		t.Errorf("a tradable position's line has the buttons %v", got)
	}
}

// A buy limit under a long with the note "take profit" is no exit on the chart either: the position keeps
// its TP tab, and the form opens with no take profit.
func TestTrAnOrderOnTheOpeningSideIsNoExit(t *testing.T) {
	ts, ft, last := trLong(t)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Qty: 1, Price: fp(last - 50), Note: "take profit"}))
	ft.said()
	ts.settleTrading(t)
	if pos := lineByID(t, ts.orderLines(ts.cur()), positionLineID); trTabNames(pos) != "TP SL" {
		t.Errorf("the tabs are %+v", pos.Tabs)
	}
	a := ts.account()
	if _, has := trExitOrder(&a, btc, trKindTP); has {
		t.Error("the buy limit reads as the position's take profit")
	}
	ts.trOpenPosition(btc, false)
	if f := &ts.tradingOf().tr.pos; !f.on || f.tpOn.On {
		t.Errorf("the form is on %v with a take profit %v", f.on, f.tpOn.On)
	}
}
