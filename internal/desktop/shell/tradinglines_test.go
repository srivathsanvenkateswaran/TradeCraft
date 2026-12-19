package shell

import (
	"context"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/paper"
)

// olPress frames the window, clicks the open confirmation's button called name and waits for the account.
func (ts *testShell) olPress(t *testing.T, name string) {
	t.Helper()
	ts.settleTrading(t)
	if !ts.tradingOf().ol.confirm.dialog.IsOpen(&ts.host) {
		t.Fatalf("no confirmation is open to press %q in", name)
	}
	b := button(t, ts.w, name)
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.settleTrading(t)
}

// olDropConfirm drops the line of the order with the id at price and presses its ✓.
func (ts *testShell) olDropConfirm(t *testing.T, id string, price float64) {
	t.Helper()
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drop", Price: price})
	ts.settleTrading(t)
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "confirm"})
	ts.settleTrading(t)
}

// olOpen is the open confirmation, which the test fails without.
func (ts *testShell) olOpen(t *testing.T) *olConfirm {
	t.Helper()
	ts.settleTrading(t)
	d := &ts.tradingOf().ol.confirm
	if !d.dialog.IsOpen(&ts.host) {
		t.Fatal("no confirmation is open")
	}
	return d
}

// olLabels is the window's texts inside the open confirmation.
func (ts *testShell) olLabels() []string {
	r := ts.tradingOf().ol.confirm.dialog.Rect()
	var out []string
	for _, x := range ts.w.Texts() {
		if x.Bounds.In(r) {
			out = append(out, x.Text)
		}
	}
	return out
}

func closeEvent(id string) chart.PriceLineEvent {
	return chart.PriceLineEvent{Owner: orderLinesOwner, ID: id, Kind: "close"}
}

// Close position asks first, with the symbol and the position as TradingView writes them. Discard sends
// nothing, and Confirm one Close of the whole position.
func TestClosePositionAsksFirst(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.orderLineEvent(closeEvent(positionLineID))
	d := ts.olOpen(t)
	if d.dialog.Title != "Close position" || !ts.saw(btc) || !ts.saw("Long 2 @ "+ts.priceLabel(btc, 100)) || !ts.saw("Partial close") {
		t.Fatalf("the dialog %q shows %q", d.dialog.Title, ts.olLabels())
	}
	ts.olPress(t, "Discard")
	if calls := ft.said(); len(calls) != 0 || d.dialog.IsOpen(&ts.host) || ts.account().Positions[btc].Qty != 2 {
		t.Fatalf("Discard asked %q; the dialog is open: %v", calls, d.dialog.IsOpen(&ts.host))
	}
	ts.orderLineEvent(closeEvent(positionLineID))
	ts.olPress(t, "Confirm")
	if calls := ft.said(); len(calls) != 1 || calls[0] != "close "+btc+" 0" {
		t.Fatalf("Confirm asked %q", calls)
	}
	if _, has := ts.account().Positions[btc]; has {
		t.Errorf("after Confirm the positions are %+v", ts.account().Positions)
	}
}

// Partial close closes the quantity in its field and leaves the rest, with its take profit and stop loss
// shrunk to it. A quantity that is no part of the position sends nothing.
func TestPartialClose(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.orderLineEvent(closeEvent(positionLineID))
	d := ts.olOpen(t)
	if d.qty.Text() != "2" {
		t.Fatalf("the quantity starts at %q, want the position's 2", d.qty.Text())
	}
	d.partial.Value = true
	for _, bad := range []string{"0", "-1", "2.5", "abc", ""} {
		d.qty.SetText(bad)
		ts.olPress(t, "Confirm")
		if calls := ft.said(); len(calls) != 0 || !d.dialog.IsOpen(&ts.host) || !ts.saw("Enter a quantity above 0 and up to 2") {
			t.Fatalf("a partial close of %q asked %q; the dialog is open: %v", bad, calls, d.dialog.IsOpen(&ts.host))
		}
	}
	d.qty.SetText("0.5")
	ts.olPress(t, "Confirm")
	if calls := ft.said(); len(calls) != 1 || calls[0] != "close "+btc+" 0.5" {
		t.Fatalf("the partial close asked %q", calls)
	}
	a := ts.account()
	if a.Positions[btc].Qty != 1.5 || a.Positions[btc].Avg != 100 {
		t.Fatalf("after closing 0.5 of 2 the position is %+v", a.Positions[btc])
	}
	for _, o := range a.Orders {
		if (o.Note == "take profit" || o.Note == "stop loss") && o.Qty != 1.5 {
			t.Errorf("the %s is for %v, want what is left, 1.5", o.Note, o.Qty)
		}
	}
	if h := ts.historyRows()[0]; h.Qty != 0.5 || h.Side != paper.Sell {
		t.Errorf("the fill is %+v, want a sell of 0.5", h.Execution)
	}
	// Without the tick the field's quantity doesn't count: the whole position goes.
	ts.orderLineEvent(closeEvent(positionLineID))
	d = ts.olOpen(t)
	if d.partial.Value || d.qty.Text() != "1.5" {
		t.Fatalf("the next dialog starts with Partial close %v and %q", d.partial.Value, d.qty.Text())
	}
	d.qty.SetText("1")
	ts.olPress(t, "Confirm")
	if calls := ft.said(); len(calls) != 1 || calls[0] != "close "+btc+" 0" {
		t.Fatalf("a close without Partial close asked %q", calls)
	}
}

// Reverse asks "Reverse … position?" and says the order it sends; Confirm is one Reverse.
func TestReverseAsksFirst(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: positionLineID, Kind: "reverse"})
	d := ts.olOpen(t)
	if !ts.saw("Reverse "+btc+" position?") || !ts.saw("One market order to sell 4.") || !ts.saw("take profit and stop loss are cancelled") {
		t.Fatalf("the dialog shows %q", ts.olLabels())
	}
	ts.olPress(t, "Discard")
	if calls := ft.said(); len(calls) != 0 {
		t.Fatalf("Discard asked %q", calls)
	}
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: positionLineID, Kind: "reverse"})
	ts.olPress(t, "Confirm")
	if calls := ft.said(); len(calls) != 1 || calls[0] != "reverse "+btc {
		t.Fatalf("Confirm asked %q", calls)
	}
	if q := ts.account().Positions[btc].Qty; q != -2 || d.dialog.IsOpen(&ts.host) {
		t.Errorf("after the reverse the position is %v", q)
	}
}

// Cancel order asks with the order as TradingView writes it, and cancelling an entry takes its take profit
// and stop loss with it.
func TestCancelOrderAsksFirstAndTakesTheBrackets(t *testing.T) {
	ft := newTradingFake()
	ft.price(btc, 100)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(80), Qty: 1,
		Bracket: paper.Bracket{TakeProfit: fp(95), StopLoss: fp(70)}}))
	ft.said()
	ts := tradeShell(t, btcChart+`}`, ft)
	id := ft.orderID("")
	if n := len(ts.account().Orders); n != 3 {
		t.Fatalf("the account has %d orders, want the entry and its two brackets", n)
	}
	ts.orderLineEvent(closeEvent(orderLineID(id)))
	d := ts.olOpen(t)
	if d.dialog.Title != "Cancel order" || !ts.saw("Buy Limit 1 @ "+ts.priceLabel(btc, 80)) || !ts.saw("Its take profit and stop loss are cancelled with it.") {
		t.Fatalf("the dialog %q shows %q", d.dialog.Title, ts.olLabels())
	}
	ts.olPress(t, "Discard")
	if calls := ft.said(); len(calls) != 0 || len(ts.account().Orders) != 3 {
		t.Fatalf("Discard asked %q and left %d orders", calls, len(ts.account().Orders))
	}
	ts.orderLineEvent(closeEvent(orderLineID(id)))
	ts.olPress(t, "Confirm")
	if calls := ft.said(); len(calls) != 1 || calls[0] != "cancel "+id {
		t.Fatalf("Confirm asked %q", calls)
	}
	if a := ts.account(); len(a.Orders) != 0 || a.Balance != paper.DefaultInitial {
		t.Errorf("after the cancel the orders are %+v and the balance %v", a.Orders, a.Balance)
	}
}

// A position that changed sides while its dialog was open isn't closed by the Confirm of the old one.
func TestAConfirmationOfAPositionThatTurned(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.orderLineEvent(closeEvent(positionLineID))
	d := ts.olOpen(t)
	a, err := ft.Reverse(context.Background(), btc)
	if err != nil {
		t.Fatal(err)
	}
	ft.said()
	ts.setAccount(a)
	ts.olConfirmed()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 || d.dialog.IsOpen(&ts.host) || ts.account().Positions[btc].Qty != -2 {
		t.Fatalf("the old dialog's Confirm asked %q; the position is %v", calls, ts.account().Positions[btc].Qty)
	}
}

// With One-click trading nothing asks: the ×, the ⇅ and a drop each send at once.
func TestOneClickTradingSkipsTheConfirmations(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	if ts.tradingSettings().oneClick {
		t.Fatal("One-click trading starts on")
	}
	patch(t, ts, "settings", `{"trading":{"oneClick":true}}`)
	ts.w.Frame()
	id := ft.orderID("")
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drop", Price: 85})
	ts.settleTrading(t)
	ts.orderLineEvent(closeEvent(orderLineID(id)))
	ts.settleTrading(t)
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: positionLineID, Kind: "reverse"})
	ts.settleTrading(t)
	ts.orderLineEvent(closeEvent(positionLineID))
	ts.settleTrading(t)
	want := []string{"modify " + id + " 0 @85", "cancel " + id, "reverse " + btc, "close " + btc + " 0"}
	if calls := ft.said(); !slices.Equal(calls, want) || ts.tradingOf().ol.confirm.dialog.IsOpen(&ts.host) {
		t.Fatalf("with One-click trading the account was asked %q, want %q", calls, want)
	}
}

// A dragged entry sends nothing until its ✓, and meanwhile its brackets' boxes count from where it was
// dropped. The ↶ puts the line and the boxes back and sends nothing.
func TestADraggedEntryWaitsForItsConfirm(t *testing.T) {
	ft := newTradingFake()
	ft.price(btc, 100)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(80), Qty: 2,
		Bracket: paper.Bracket{TakeProfit: fp(95), StopLoss: fp(70)}}))
	ft.said()
	ts := tradeShell(t, btcChart+`}`, ft)
	id, tp, sl := ft.orderID(""), ft.orderID("take profit"), ft.orderID("stop loss")
	labels := func() (entry chart.PriceLine, gain, loss string) {
		lines := ts.orderLines(ts.cur())
		return lineByID(t, lines, orderLineID(id)), lineByID(t, lines, orderLineID(tp)).Label, lineByID(t, lines, orderLineID(sl)).Label
	}
	if _, gain, loss := labels(); gain != "+30.00 USD" || loss != "−20.00 USD" {
		t.Fatalf("the brackets start at %q and %q", gain, loss)
	}
	// While it moves the boxes follow, and there is nothing to press yet.
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drag", Price: 84})
	if e, gain, loss := labels(); len(e.Buttons) != 0 || gain != "+22.00 USD" || loss != "−28.00 USD" {
		t.Fatalf("mid-drag the entry has %+v and the brackets %q and %q", e.Buttons, gain, loss)
	}
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drop", Price: 85})
	ts.settleTrading(t)
	e, gain, loss := labels()
	if e.Price != 85 || len(e.Buttons) != 2 || e.Close || gain != "+20.00 USD" || loss != "−30.00 USD" {
		t.Fatalf("after the drop the entry is %+v and the brackets %q and %q", e, gain, loss)
	}
	// The brackets stay at their prices, and the engine's order where it was.
	lines := ts.orderLines(ts.cur())
	if lineByID(t, lines, orderLineID(tp)).Price != 95 || lineByID(t, lines, orderLineID(sl)).Price != 70 {
		t.Errorf("the brackets moved: %+v", lines)
	}
	if o, _ := ts.olOrder(id, false); *o.Price != 80 || len(ft.said()) != 0 {
		t.Fatalf("before the ✓ the order is at %v", *o.Price)
	}
	// ↶: back to 80, nothing sent.
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "discard"})
	ts.settleTrading(t)
	if e, gain, loss := labels(); e.Price != 80 || len(e.Buttons) != 0 || !e.Close || gain != "+30.00 USD" || loss != "−20.00 USD" || len(ft.said()) != 0 {
		t.Fatalf("after the ↶ the entry is %+v and the brackets %q and %q", e, gain, loss)
	}
	// A ✓ with nothing dropped sends nothing.
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "confirm"})
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 {
		t.Fatalf("a ✓ without a drop asked %q", calls)
	}

	// ✓: one Modify, and the brackets keep their prices.
	ts.olDropConfirm(t, id, 85)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "modify "+id+" 0 @85" {
		t.Fatalf("the ✓ asked %q", calls)
	}
	e, gain, loss = labels()
	if e.Price != 85 || len(e.Buttons) != 0 || gain != "+20.00 USD" || loss != "−30.00 USD" {
		t.Errorf("after the ✓ the entry is %+v and the brackets %q and %q", e, gain, loss)
	}
	for _, o := range ts.account().Orders {
		if want := map[string]float64{id: 85, tp: 95, sl: 70}[o.ID]; *o.Price != want {
			t.Errorf("the order %s (%s) is at %v, want %v", o.ID, o.Note, *o.Price, want)
		}
	}

	// The chart draws the two buttons beside the box of a line dropped where the chart shows it, and a click
	// on the ↶ is the line's "discard".
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drop", Price: ts.lastClose()})
	ts.w.Frame()
	ts.w.Frame()
	_, ok := ts.chart.PriceLineButton(orderLinesOwner, orderLineID(id), "confirm")
	undo, ok2 := ts.chart.PriceLineButton(orderLinesOwner, orderLineID(id), "discard")
	if !ok || !ok2 {
		t.Fatalf("the chart drew the ✓: %v, the ↶: %v", ok, ok2)
	}
	at := ts.cur().rect.Min
	ts.w.Click(float32(at.X+undo.Min.X+undo.Dx()/2), float32(at.Y+undo.Min.Y+undo.Dy()/2))
	ts.settleTrading(t)
	if d := ts.tradingOf().ol.drag; d.on || len(ft.said()) != 0 {
		t.Errorf("after a click on the ↶ the drag is %+v", d)
	}
}

// A dropped line whose order fills or is cancelled before its ✓ is forgotten: a later ✓ sends nothing.
func TestADroppedLineWhoseOrderWent(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	id := ft.orderID("")
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drop", Price: 85})
	ts.settleTrading(t)
	a, err := ft.Cancel(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	ft.said()
	ts.setAccount(a)
	ts.w.Frame()
	if d := ts.tradingOf().ol.drag; d.on {
		t.Fatalf("the drag of a cancelled order is still kept: %+v", d)
	}
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "confirm"})
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 {
		t.Fatalf("the ✓ of a cancelled order asked %q", calls)
	}
}

// The replay account's position asks too, and Confirm closes it there, not on the live account.
func TestTheReplayAccountAsksToo(t *testing.T) {
	ts, ft := replayTradeShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 2}, nil)
	ts.settleTrading(t)
	if q := ts.replayAccount().Positions[btc].Qty; q != 2 {
		t.Fatalf("the replay position is %v", q)
	}
	ts.orderLineEvent(closeEvent(positionLineID))
	d := ts.olOpen(t)
	if !d.replay || !strings.Contains(strings.Join(ts.olLabels(), "|"), "Long 2 @ ") {
		t.Fatalf("the dialog is the replay's: %v, and shows %q", d.replay, ts.olLabels())
	}
	d.partial.Value = true
	d.qty.SetText("0.5")
	ts.olPress(t, "Confirm")
	if q := ts.replayAccount().Positions[btc].Qty; q != 1.5 {
		t.Errorf("after the partial close the replay position is %v", q)
	}
	if calls := ft.said(); len(calls) != 0 {
		t.Errorf("the live account was asked %q", calls)
	}
}

// A position that grew while its dialog was open isn't closed by the Confirm of the old one: the dialog
// named another quantity.
func TestAConfirmationOfAPositionThatGrew(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.orderLineEvent(closeEvent(positionLineID))
	d := ts.olOpen(t)
	a, err := ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	ft.said()
	ts.setAccount(a)
	ts.olConfirmed()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 || d.dialog.IsOpen(&ts.host) || ts.account().Positions[btc].Qty != 3 {
		t.Fatalf("the old dialog's Confirm asked %q; the position is %v", calls, ts.account().Positions[btc].Qty)
	}
	if !ts.sawToast("changed: nothing was sent") {
		t.Error("nothing said that the position changed")
	}
	// The same when the frame sees it first: the dialog closes and says so.
	ts.orderLineEvent(closeEvent(positionLineID))
	d = ts.olOpen(t)
	a, err = ft.Close(context.Background(), btc, 1)
	if err != nil {
		t.Fatal(err)
	}
	ft.said()
	ts.setAccount(a)
	ts.w.Frame()
	ts.w.Frame()
	if d.dialog.IsOpen(&ts.host) || len(ft.said()) != 0 {
		t.Fatal("the dialog of a position that shrank stayed open")
	}
}

// A drag that the chart cancels (the pointer was taken away) leaves nothing behind: the line and its
// brackets' boxes are back, and a drag that was already dropped stays.
func TestACancelledDragIsForgotten(t *testing.T) {
	ft := newTradingFake()
	ft.price(btc, 100)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(80), Qty: 2,
		Bracket: paper.Bracket{TakeProfit: fp(95), StopLoss: fp(70)}}))
	ft.said()
	ts := tradeShell(t, btcChart+`}`, ft)
	id, tp := ft.orderID(""), ft.orderID("take profit")
	event := func(kind string, price float64) {
		ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: kind, Price: price})
	}
	event("drag", 84)
	event("cancel", 80)
	lines := ts.orderLines(ts.cur())
	if e, gain := lineByID(t, lines, orderLineID(id)), lineByID(t, lines, orderLineID(tp)).Label; e.Price != 80 || gain != "+30.00 USD" || ts.tradingOf().ol.drag.on {
		t.Fatalf("after the cancel the entry is at %v and its take profit reads %q", e.Price, gain)
	}
	event("drop", 85)
	event("cancel", 80)
	if e := lineByID(t, ts.orderLines(ts.cur()), orderLineID(id)); e.Price != 85 || len(e.Buttons) != 2 {
		t.Fatalf("a cancel after the drop took the dropped line: %+v", e)
	}
	if calls := ft.said(); len(calls) != 0 {
		t.Fatalf("the account was asked %q", calls)
	}
}
