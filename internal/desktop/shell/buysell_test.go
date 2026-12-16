package shell

import (
	"strings"
	"testing"
	"tradecraft/internal/desktop/theme"

	"tradecraft/internal/paper"
)

// Buy and Sell are two buttons in the chart's status line, each with the last price, while Settings ›
// Trading's Buy/sell buttons is on (its start). A click opens the ticket on that side; with One-click
// trading it places a market order at once. Sell is red and Buy blue, TradingView Desktop's (measurements 47.2).
func TestBuySellButtonsInTheStatusLine(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	last := ts.priceLabel(btc, ts.lastClose())
	bs := ts.buySellButtons(ts.cur())
	if len(bs) != 2 || bs[0].ID != "trading:sell" || bs[0].Text != "Sell" || bs[0].Sub != last || bs[0].Color != theme.Hex("#f23645") ||
		bs[1].ID != "trading:buy" || bs[1].Text != "Buy" || bs[1].Sub != last || bs[1].Color != theme.Hex("#2962ff") {
		t.Fatalf("the buttons are %+v, want Sell and Buy at %s", bs, last)
	}
	if given := ts.tradingOf().bs.set[ts.cur().id]; len(given) != 2 {
		t.Fatalf("the chart was given %+v", given)
	}
	tk := &ts.tradingOf().ticket
	ts.buySellEvent("buy")
	if !tk.open || tk.side != paper.Buy || tk.orderType() != paper.Market || tk.symbol != btc || len(ft.said()) != 0 {
		t.Fatalf("Buy opened the ticket %v to %s a %s", tk.open, tk.side, tk.orderType())
	}
	ts.buySellEvent("sell")
	if !tk.open || tk.side != paper.Sell {
		t.Errorf("Sell left the ticket to %s", tk.side)
	}
	ts.closeTicket()

	patch(t, ts, "settings", `{"trading":{"oneClick":true}}`)
	ts.w.Frame()
	ts.buySellEvent("sell")
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || !strings.HasPrefix(calls[0], "place "+btc+" sell market 1 cid ") || tk.open {
		t.Fatalf("with One-click trading Sell asked %q, the ticket open %v", calls, tk.open)
	}

	patch(t, ts, "settings", `{"trading":{"buySell":false}}`)
	ts.w.Frame()
	if bs := ts.buySellButtons(ts.cur()); len(bs) != 0 || len(ts.tradingOf().bs.set[ts.cur().id]) != 0 {
		t.Errorf("with Buy/sell buttons off the chart has %+v", bs)
	}
}
