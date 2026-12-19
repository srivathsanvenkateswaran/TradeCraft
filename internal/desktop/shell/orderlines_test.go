package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

// lineByID is the order line with the id among lines.
func lineByID(t *testing.T, lines []chart.PriceLine, id string) chart.PriceLine {
	t.Helper()
	for _, l := range lines {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("no line %q among %+v", id, lines)
	return chart.PriceLine{}
}

// bracketed is an account long 2 of the chart's symbol from a market order at 100 with a take profit at 120
// and a stop loss at 90, and a working limit to buy 1 at 80.
func bracketed(t *testing.T) *tradingFake {
	t.Helper()
	ft := newTradingFake()
	ft.price(btc, 100)
	ctx := context.Background()
	must(t)(ft.Place(ctx, paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 2, Bracket: paper.Bracket{TakeProfit: fp(120), StopLoss: fp(90)}}))
	must(t)(ft.Place(ctx, paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(80), Qty: 1}))
	ft.said()
	return ft
}

// orderID is the id of the account's working order with the note, "" for the plain limit.
func (f *tradingFake) orderID(note string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.acct.Orders {
		if o.Note == note {
			return o.ID
		}
	}
	return ""
}

// A position is a solid line at its entry price in TradingView's blue for a long and red for a short, with
// its quantity in the box's filled cell and its P&L in money (Settings › Trading's default) beside it, and
// round buttons that close and reverse it (measurements 50.3).
func TestAPositionLine(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	last := ts.lastClose()
	l := lineByID(t, ts.orderLines(ts.cur()), positionLineID)
	want := gain(2*(last-100)) + " USD" // the live account's dollars
	if l.Price != 100 || l.Color != olBuy || len(l.Dash) != 0 || l.Close || l.Draggable || l.Head != "2" || l.Label != want ||
		l.LabelColor != gainColour(ts.th, 2*(last-100)) {
		t.Errorf("the position's line is %+v, want a solid blue one at 100 with 2 | %q", l, want)
	}
	if len(l.Buttons) != 2 || l.Buttons[0].Kind != "close" || l.Buttons[1].Kind != "reverse" || !l.Buttons[0].OnHover {
		t.Errorf("the position's buttons are %+v, want close and reverse under the pointer", l.Buttons)
	}
	if box, ok := ts.chart.PriceLineBox(orderLinesOwner, positionLineID); !ok || box.Empty() {
		// 100 is on the chart's scale: the test bars run about there.
		t.Errorf("the chart drew the position's box at %v", box)
	}
	// A short is in the down colour.
	ft2 := newTradingFake()
	ft2.price(btc, 100)
	must(t)(ft2.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Sell, Type: paper.Market, Qty: 3}))
	ts2 := tradeShell(t, btcChart+`}`, ft2)
	if l := lineByID(t, ts2.orderLines(ts2.cur()), positionLineID); l.Color != olSell || l.Head != "−3" || !strings.HasSuffix(l.Label, " USD") {
		t.Errorf("the short's line is %+v", l)
	}
}

// A working order is a line at its price dashed 8, 3, 1, 3 in its side's colour, with its quantity and then
// its side and type in the box, an outlined tag on the scale and an ×, and it can be dragged.
func TestAnOrderLine(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	l := lineByID(t, ts.orderLines(ts.cur()), orderLineID(ft.orderID("")))
	if l.Price != 80 || l.Color != olBuy || !l.Close || !l.Draggable || l.Head != "1" || l.Label != "Buy limit" ||
		!slices.Equal(l.Dash, []float32{8, 3, 1, 3}) || !l.TagOutline {
		t.Errorf("the order's line is %+v", l)
	}
}

// A position's take profit is a green line and its stop loss an orange one, both dotted 1 on and 3 off,
// each with what it would gain or lose in the account's currency.
func TestBracketLines(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	lines := ts.orderLines(ts.cur())
	tp, sl := lineByID(t, lines, orderLineID(ft.orderID("take profit"))), lineByID(t, lines, orderLineID(ft.orderID("stop loss")))
	if tp.Price != 120 || sl.Price != 90 || len(tp.Dash) == 0 || len(sl.Dash) == 0 || !tp.Draggable || !sl.Draggable || !tp.Close || !sl.Close {
		t.Fatalf("the brackets' lines are %+v and %+v", tp, sl)
	}
	if tp.Head != "2" || sl.Head != "2" || tp.Label != "+40.00 USD" || sl.Label != "−20.00 USD" ||
		tp.Color != theme.Hex("#089981") || sl.Color != theme.Hex("#ff9800") {
		t.Errorf("their labels are %q and %q in %v and %v", tp.Label, sl.Label, tp.Color, sl.Color)
	}
	if !slices.Equal(tp.Dash, []float32{1, 3}) || !slices.Equal(sl.Dash, []float32{1, 3}) || tp.LabelColor != ts.th.Up || sl.LabelColor != ts.th.Down {
		t.Errorf("their dashes are %v and %v, their amounts in %v and %v", tp.Dash, sl.Dash, tp.LabelColor, sl.LabelColor)
	}
	// The brackets of an entry that still waits count from its price; once it has filled, from the position.
	ft2 := newTradingFake()
	ft2.price(btc, 100)
	must(t)(ft2.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Sell, Type: paper.Limit, Price: fp(110), Qty: 3,
		Bracket: paper.Bracket{TakeProfit: fp(104), StopLoss: fp(112)}}))
	ts2 := tradeShell(t, btcChart+`}`, ft2)
	ft2.price(btc, 100)
	labels := func() (tp, sl string) {
		lines := ts2.orderLines(ts2.cur())
		return lineByID(t, lines, orderLineID(ft2.orderID("take profit"))).Label, lineByID(t, lines, orderLineID(ft2.orderID("stop loss"))).Label
	}
	if tp, sl := labels(); tp != "+18.00 USD" || sl != "−6.00 USD" {
		t.Errorf("the waiting entry's brackets are labelled %q and %q", tp, sl)
	}
	ft2.mu.Lock()
	ex := ft2.acct.OnPrice(btc, 111, ft2.now, series.Freshness{})
	a := *ft2.acct.Clone()
	ft2.mu.Unlock()
	if len(ex) != 1 {
		t.Fatalf("the entry didn't fill: %+v", ex)
	}
	ts2.setAccount(a)
	// The price reached the sell limit at 110 through it, at 111, which fills it there (measurements 50.1):
	// the brackets count from that entry now.
	if tp, sl := labels(); tp != "+21.00 USD" || sl != "−3.00 USD" {
		t.Errorf("after the entry filled its brackets are labelled %q and %q", tp, sl)
	}
}

// A dropped line sends nothing: it stays where it was dropped with a ✓ and a ↶, and the ✓ is one Modify of
// the order's price, and nothing else of the order (measurements 50.3, "Dragging an order").
func TestDraggingAnOrderModifiesIt(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	id := ft.orderID("")
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drag", Price: 84})
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 {
		t.Fatalf("a drag before its drop asked %q", calls)
	}
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "drop", Price: 85})
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 {
		t.Fatalf("the drop asked %q before its ✓", calls)
	}
	if l := lineByID(t, ts.orderLines(ts.cur()), orderLineID(id)); l.Price != 85 || len(l.Buttons) != 2 || l.Buttons[0].Kind != "confirm" || l.Buttons[1].Kind != "discard" {
		t.Fatalf("the dropped line is %+v, want it at 85 with ✓ and ↶", l)
	}
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "confirm"})
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "modify "+id+" 0 @85" {
		t.Fatalf("the ✓ asked %q", calls)
	}
	if l := lineByID(t, ts.orderLines(ts.cur()), orderLineID(id)); l.Price != 85 || len(l.Buttons) != 0 || !l.Close {
		t.Errorf("after the answer the line is %+v", l)
	}
}

func TestDraggingABracketModifiesIt(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	id := ft.orderID("stop loss")
	ts.olDropConfirm(t, id, 92)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "modify "+id+" 0 @92" {
		t.Fatalf("the drop asked %q", calls)
	}
	if l := lineByID(t, ts.orderLines(ts.cur()), orderLineID(id)); l.Price != 92 || l.Label != "−16.00 USD" {
		t.Errorf("after the answer the stop loss's line is %+v", l)
	}
}

// A buy limit dragged above the last price is marketable: the engine fills it at the price, as it fills an
// order placed through it (P until TradingView's is tried). What the engine refuses is said in its words,
// and the line goes back.
func TestALimitDraggedThroughTheMarket(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	last := ts.lastClose()
	id := ft.orderID("")
	ts.olDropConfirm(t, id, last+5)
	if calls := ft.said(); len(calls) != 1 || !strings.HasPrefix(calls[0], "modify "+id) {
		t.Fatalf("the drop asked %q", calls)
	}
	a := ts.account()
	if a.Positions[btc].Qty != 3 || slices.ContainsFunc(a.Orders, func(o paper.Order) bool { return o.ID == id }) {
		t.Fatalf("after the drop the position is %v and the order is still working: %+v", a.Positions[btc].Qty, a.Orders)
	}
	if h := ts.historyRows()[0]; h.Price != last {
		t.Errorf("it filled at %v, want the last price %v", h.Price, last)
	}
	for _, l := range ts.orderLines(ts.cur()) {
		if l.ID == orderLineID(id) {
			t.Error("the filled order still has a line")
		}
	}
	// A refusal.
	sl := ft.orderID("stop loss")
	sets := ts.tradingOf().lines.sets
	ft.fail = fmt.Errorf("%w: a stop order needs a price above 0", paper.ErrInvalid)
	ts.olDropConfirm(t, sl, 95)
	if !ts.saw("A stop order needs a price above 0") {
		t.Error("the engine's refusal wasn't said")
	}
	if l := lineByID(t, ts.orderLines(ts.cur()), orderLineID(sl)); l.Price != 90 || ts.tradingOf().lines.sets == sets {
		t.Errorf("after the refusal the line is at %v, and the chart was given its lines %d times more", l.Price, ts.tradingOf().lines.sets-sets)
	}
}

// The × of a position's line closes the position, and the × of an order's cancels the order, each once its
// dialog is confirmed.
func TestTheCloseXClosesOrCancels(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	id := ft.orderID("")
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: orderLineID(id), Kind: "close"})
	ts.olPress(t, olConfirmLabel)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "cancel "+id {
		t.Fatalf("the order's × asked %q", calls)
	}
	ts.orderLineEvent(chart.PriceLineEvent{Owner: orderLinesOwner, ID: positionLineID, Kind: "close"})
	ts.olPress(t, olConfirmLabel)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "close "+btc+" 0" {
		t.Fatalf("the position's × asked %q", calls)
	}
	if lines := ts.orderLines(ts.cur()); len(lines) != 0 {
		t.Errorf("with the position closed its brackets went too, but the lines are %+v", lines)
	}
	// An alert's line with the same id isn't an order's.
	ts.orderLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: positionLineID, Kind: "close"})
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 {
		t.Errorf("an alert line's event asked %q", calls)
	}
}

// An order lives with the broker: dragging its line adds nothing to undo (P until TradingView's is checked).
func TestAnOrderDragIsNotAnUndoEntry(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.w.Press("L", key.ModAlt)
	ts.w.Frame()
	before := ts.undoLabel()
	if before == "" {
		t.Fatal("the scale change left nothing to undo")
	}
	ts.olDropConfirm(t, ft.orderID(""), 82)
	if got := ts.undoLabel(); got != before {
		t.Errorf("after the drag undo is %q, want still %q", got, before)
	}
}

// Two charts of one symbol both show the order, and a chart of another symbol doesn't.
func TestTwoChartsOfOneSymbolShowTheOrder(t *testing.T) {
	ft := bracketed(t)
	ts := tradeShell(t, `{"layout":"3h","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"4h"},{"symbol":"BINANCE:ETHUSDT","tf":"1h"}]}`, ft)
	waitForAll(t, ts)
	ts.settleTrading(t)
	id := orderLineID(ft.orderID(""))
	for i, sl := range ts.slots {
		given := ts.tradingOf().lines.set[sl.id]
		has := slices.ContainsFunc(given, func(l chart.PriceLine) bool { return l.ID == id })
		if want := i < 2; has != want {
			t.Errorf("chart %d (%s) was given the order's line: %v, want %v", i, sl.shown.Symbol, has, want)
		}
	}
}

// The chart menu's three order rows are stage 2's, now enabled, with the price under the pointer: Buy below
// the last price is a limit and above it a stop. A pick opens the ticket filled in; with One-click trading
// it places the order.
func TestTheChartMenusTradingRowsAreEnabled(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	last := ts.lastClose()
	sym := ticker(btc)
	for _, c := range []struct {
		price       float64
		limit, stop string
		limitSide   paper.Side
	}{
		{last - 10, "Buy 1 " + sym + " @ P limit", "Sell 1 " + sym + " @ P stop", paper.Buy},
		{last + 10, "Sell 1 " + sym + " @ P limit", "Buy 1 " + sym + " @ P stop", paper.Sell},
	} {
		label := ts.priceText(btc, c.price)
		ts.openChartMenu(chart.DrawingEvent{Label: label, Price: c.price})
		labels := ts.chartMenuLabels()
		want := []string{strings.Replace(c.limit, "P", label, 1), strings.Replace(c.stop, "P", label, 1), "Add order on " + sym + " at " + label + "…"}
		for _, w := range want {
			i := slices.Index(labels, w)
			if i < 0 || ts.cmenu.menu.Items[i].Disabled {
				t.Fatalf("at %v the menu's rows are %q: want %q enabled", c.price, labels, w)
			}
		}
		tk := &ts.tradingOf().ticket
		ts.cmenu.pick(slices.Index(labels, want[0]))
		if !tk.open || tk.side != c.limitSide || tk.orderType() != paper.Limit || tk.price.Text() != label || len(ft.said()) != 0 {
			t.Errorf("the limit row opened the ticket %v to %s a %s at %q", tk.open, tk.side, tk.orderType(), tk.price.Text())
		}
		ts.closeTicket()
		ts.cmenu.pick(slices.Index(labels, want[1]))
		if !tk.open || tk.side == c.limitSide || tk.orderType() != paper.Stop || tk.price.Text() != label {
			t.Errorf("the stop row opened the ticket %v to %s a %s at %q", tk.open, tk.side, tk.orderType(), tk.price.Text())
		}
		ts.closeTicket()
		ts.cmenu.pick(slices.Index(labels, want[2]))
		if !tk.open || tk.side != c.limitSide || tk.orderType() != paper.Limit || tk.price.Text() != label {
			t.Errorf("Add order opened the ticket %v to %s a %s at %q", tk.open, tk.side, tk.orderType(), tk.price.Text())
		}
		ts.closeTicket()
		ts.cmenu.menu.Close(&ts.host)
	}
	// One-click trading: the row is the order.
	patch(t, ts, "settings", `{"trading":{"oneClick":true}}`)
	ts.w.Frame()
	label := ts.priceText(btc, last-10)
	ts.openChartMenu(chart.DrawingEvent{Label: label, Price: last - 10})
	labels := ts.chartMenuLabels()
	ts.cmenu.pick(slices.IndexFunc(labels, func(l string) bool { return strings.HasSuffix(l, " limit") }))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || !strings.HasPrefix(calls[0], "place "+btc+" buy limit 1 @") || ts.tradingOf().ticket.open {
		t.Errorf("with One-click trading the row asked %q", calls)
	}
}

func TestThePlusButtonsOrderRowsAreEnabled(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	price := ts.lastClose() - 10
	label := ts.priceText(btc, price)
	ts.openPlusMenu(chart.DrawingEvent{Label: label, Price: price})
	n := 0
	for i, it := range ts.cmenu.menu.Items {
		if strings.HasSuffix(it.Label, " limit") || strings.HasSuffix(it.Label, " stop") || strings.HasPrefix(it.Label, "Add order on ") {
			n++
			if it.Disabled {
				t.Errorf("the plus menu's row %d, %q, is disabled", i, it.Label)
			}
		}
	}
	if n != 3 {
		t.Fatalf("the plus menu has %d order rows: %q", n, ts.chartMenuLabels())
	}
	ts.cmenu.pick(slices.IndexFunc(ts.cmenu.menu.Items, func(it kit.MenuItem) bool { return strings.HasSuffix(it.Label, " limit") }))
	if tk := &ts.tradingOf().ticket; !tk.open || tk.side != paper.Buy || tk.price.Text() != label {
		t.Errorf("the plus menu's limit row opened the ticket %v at %q", tk.open, tk.price.Text())
	}
}

// ⌥⇧B is a limit order to buy and ⌥⇧S one to sell, at the last price; a page takes both from the browser.
func TestOptionShiftBOrS(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	tk := &ts.tradingOf().ticket
	last := ts.priceText(btc, ts.lastClose())
	ts.w.Press("B", key.ModAlt|key.ModShift)
	ts.w.Frame()
	if !tk.open || tk.side != paper.Buy || tk.orderType() != paper.Limit || tk.price.Text() != last {
		t.Fatalf("⌥⇧B opened the ticket %v to %s a %s at %q", tk.open, tk.side, tk.orderType(), tk.price.Text())
	}
	ts.closeTicket()
	ts.w.Frame()
	ts.w.Press("S", key.ModAlt|key.ModShift)
	ts.w.Frame()
	if !tk.open || tk.side != paper.Sell || tk.orderType() != paper.Limit {
		t.Fatalf("⌥⇧S opened the ticket %v to %s a %s", tk.open, tk.side, tk.orderType())
	}
	if !PageHasAltShift("B") || !PageHasAltShift("S") || !PageHasAltShift("R") || PageHasAltShift("Q") {
		t.Error("a page takes ⌥⇧B, ⌥⇧S and the drawing tools' keys from the browser, and no other")
	}
	// The menu's limit row names the key of its side.
	ts.closeTicket()
	ts.openChartMenu(chart.DrawingEvent{Label: "1", Price: ts.lastClose() - 10})
	i := slices.IndexFunc(ts.cmenu.menu.Items, func(it kit.MenuItem) bool { return strings.HasSuffix(it.Label, " limit") })
	if k := ts.cmenu.menu.Items[i].Keys; k.Key != "B" || k.Mods != key.ModAlt|key.ModShift {
		t.Errorf("below the price the limit row's key is %+v", k)
	}
}

// ⇧T opens the ticket and closes it again, and doesn't start symbol search with a T.
func TestShiftTOpensTheTicket(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	tk := &ts.tradingOf().ticket
	ts.w.Press("T", key.ModShift)
	ts.w.Frame()
	if !tk.open || tk.symbol != btc || ts.searchOpen() {
		t.Fatalf("⇧T left the ticket open %v on %q, and symbol search open %v", tk.open, tk.symbol, ts.searchOpen())
	}
	ts.w.Press("T", key.ModShift)
	ts.w.Frame()
	if tk.open {
		t.Error("a second ⇧T left the ticket open")
	}
}

// In a replay the ticket's price is the last one the chart shows, not one from after the moment.
func TestTheMenusInReplayGoByTheCut(t *testing.T) {
	bars := slices.Clone(openBars)
	for i := range bars {
		p := 100.0
		if i > 400 {
			p = 900
		}
		bars[i].Open, bars[i].High, bars[i].Low, bars[i].Close = p, p, p, p
	}
	ft := newTradingFake()
	ts := openTestShellWith(t, oneHourly, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		f.tfBars = replayBars()
		f.tfBars["1h"] = bars
		c.Trading = ft
	})
	waitForAll(t, ts)
	ts.settleTrading(t)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.openChartMenu(chart.DrawingEvent{Label: "500", Price: 500})
	i := slices.IndexFunc(ts.cmenu.menu.Items, func(it kit.MenuItem) bool { return strings.HasSuffix(it.Label, " limit") })
	if it := ts.cmenu.menu.Items[i]; !strings.HasPrefix(it.Label, "Sell 1 ") || it.Disabled {
		t.Fatalf("in the replay, at 500 over a price of 100, the limit row is %+v", it)
	}
	ts.cmenu.menu.Close(&ts.host)
	ts.w.Press("B", key.ModAlt|key.ModShift)
	ts.w.Frame()
	if tk := &ts.tradingOf().ticket; !tk.open || !tk.replay || tk.price.Text() != ts.priceText(btc, 100) {
		t.Errorf("⌥⇧B in the replay opened the ticket %v, the replay's %v, at %q: want the replay's price 100.00", tk.open, tk.replay, tk.price.Text())
	}
}

// A chart that replays shows the replay account's lines and not the live account's.
func TestAReplayingChartHidesTheLiveLines(t *testing.T) {
	ft := bracketed(t)
	ts := openTestShellWith(t, oneHourly, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		f.tfBars = replayBars()
		c.Trading = ft
	})
	waitForAll(t, ts)
	ts.settleTrading(t)
	if n := len(ts.orderLines(ts.cur())); n != 4 {
		t.Fatalf("live, the chart has %d lines, want the position's, its brackets' and the order's", n)
	}
	ts.startAt(0, 300)
	waitReplay(t, ts)
	if lines := ts.orderLines(ts.cur()); len(lines) != 0 {
		t.Fatalf("in the replay the chart has the live account's lines %+v", lines)
	}
	if given := ts.tradingOf().lines.set[ts.cur().id]; len(given) != 0 {
		t.Errorf("and the chart was given %+v", given)
	}
	ts.stopReplay()
	waitForAll(t, ts)
	ts.w.Frame()
	if n := len(ts.orderLines(ts.cur())); n != 4 {
		t.Errorf("after the replay the chart has %d lines", n)
	}
}

// "Create limit order" on a Long position's menu opens the ticket with the tool's entry as a limit and its
// target and stop as the brackets.
func TestCreateLimitOrderFromALongPosition(t *testing.T) {
	long := `{"id":"P","type":"long","points":[{"time":` + jsNum(float64(openBarTime(440))) + `,"price":100},{"time":` + jsNum(float64(openBarTime(470))) + `,"price":96}],"target":112}`
	ft := newTradingFake()
	ts := openTestShellWith(t, drawingsState(long), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Trading = ft })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleTrading(t)
	var b menuBuild
	c := ts.chartCtx()
	c.Drawing = "P"
	w := ts.weave(MenuPositionTool, c, &b, false)
	i := slices.IndexFunc(w.items, func(it kit.MenuItem) bool { return it.Label == createLimitOrder })
	if i < 0 {
		t.Fatalf("the position's menu rows are %q", labelsOf(w.items))
	}
	w.pick(i)
	tk := &ts.tradingOf().ticket
	if !tk.open || tk.side != paper.Buy || tk.orderType() != paper.Limit || tk.price.Text() != ts.priceText(btc, 100) {
		t.Fatalf("the row opened the ticket %v to %s a %s at %q", tk.open, tk.side, tk.orderType(), tk.price.Text())
	}
	o, err := ts.ticketOrder()
	if err != nil || o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 112 || o.Bracket.StopLoss == nil || *o.Bracket.StopLoss != 96 {
		t.Errorf("the ticket's order is %+v, %v: want a target of 112 and a stop of 96", o, err)
	}
	// The selected position's toolbar has the button too, before Settings.
	ts.closeTicket()
	ts.chart.Select("P")
	ts.w.Frame()
	ts.w.Frame()
	k := slices.IndexFunc(ts.tbar.controls, func(c toolbarControl) bool { return c.key == "order" })
	if k < 0 || ts.tbar.controls[k].area.Label != createLimitOrder || k+1 >= len(ts.tbar.controls) || ts.tbar.controls[k+1].key != "settings" {
		t.Fatalf("the position's toolbar has no Create limit order before Settings: %d of %d", k, len(ts.tbar.controls))
	}
	ts.toolbarClicked(ts.tbar.controls[k])
	if !tk.open || tk.orderType() != paper.Limit || tk.price.Text() != ts.priceText(btc, 100) {
		t.Errorf("the toolbar's button opened the ticket %v at %q", tk.open, tk.price.Text())
	}
	ts.chart.Select("A")
	ts.w.Frame()
	ts.w.Frame()
	if slices.ContainsFunc(ts.tbar.controls, func(c toolbarControl) bool { return c.key == "order" }) {
		t.Error("a trend line's toolbar has Create limit order")
	}
	// A trend line has no such row.
	c.Drawing = "A"
	var b2 menuBuild
	if w := ts.weave(MenuPositionTool, c, &b2, false); slices.ContainsFunc(w.items, func(it kit.MenuItem) bool { return it.Label == createLimitOrder }) {
		t.Error("a trend line offers Create limit order")
	}
}

var _ = errors.New
