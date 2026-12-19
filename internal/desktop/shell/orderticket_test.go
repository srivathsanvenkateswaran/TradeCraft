package shell

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/paper"
)

// ticketShell is a shell on the BTC chart with an empty paper account and the ticket open to buy.
func ticketShell(t *testing.T, typ paper.OrderType, price float64) (*testShell, *tradingFake) {
	t.Helper()
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	ts.openTicket(btc, paper.Buy, typ, price, "")
	ts.w.Frame()
	return ts, ft
}

// The ticket (P: TradingView's wasn't measured, measurements 37 and 40) is a panel 320 wide at the chart's
// right, which gives it the room, with a tab for each order type, none of them cut off.
func TestTheTicketsTabs(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	plain := ts.regions.chart
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	if !slices.Equal(tk.tabs.Labels, []string{"Market", "Limit", "Stop", "Stop Limit"}) {
		t.Fatalf("the tabs are %q", tk.tabs.Labels)
	}
	if tk.rect.Dx() != 320 || tk.rect.Max.X != plain.Max.X || tk.rect.Min.Y != plain.Min.Y || tk.rect.Max.Y != plain.Max.Y {
		t.Errorf("the ticket is at %v, want 320 wide at the right of the chart's %v", tk.rect, plain)
	}
	if got := ts.regions.chart; got.Max.X != tk.rect.Min.X-int(ticketGap) || got.Min != plain.Min {
		t.Errorf("beside the ticket the chart is at %v", got)
	}
	for _, want := range []string{"Market", "Limit", "Stop", "Stop Limit", "Units", "Take profit", "Stop loss", "Trade value", "Margin", "Available funds", ticker(btc)} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("the ticket doesn't show %q (at %v)", want, got)
		}
	}
	ts.closeTicket()
	ts.w.Frame()
	if ts.regions.chart != plain {
		t.Errorf("after the ticket closed the chart is at %v, want %v", ts.regions.chart, plain)
	}
	// A chart that changes symbol leaves the ticket on the symbol it was opened for.
	ts.openTicket(btc, paper.Sell, paper.Limit, 120, "")
	ts.within(ts.cur(), func() { ts.setSymbol("BINANCE:ETHUSDT") })
	ts.w.Frame()
	if !tk.open || tk.symbol != btc || tk.side != paper.Sell {
		t.Errorf("after the chart's symbol changed the ticket is open %v on %s", tk.open, tk.symbol)
	}
}

// A market order has no price field: it shows the last price it would fill at.
func TestMarketShowsTheLastPrice(t *testing.T) {
	ts, _ := ticketShell(t, paper.Market, 0)
	tk := &ts.tradingOf().ticket
	last := ts.priceLabel(btc, ts.lastClose())
	if got, ok := ts.w.Find(last); !ok || !got.In(tk.rect) {
		t.Errorf("the ticket doesn't show the last price %s", last)
	}
	if _, ok := ts.w.Find("Limit price"); ok {
		t.Error("a market order has a price field")
	}
	o, err := ts.ticketOrder()
	if err != nil || o.Type != paper.Market || o.Price != nil || o.StopPrice != nil || o.Qty != 1 || o.Symbol != btc || o.Side != paper.Buy {
		t.Errorf("the order is %+v, %v", o, err)
	}
}

func TestLimitTakesItsPrice(t *testing.T) {
	ts, _ := ticketShell(t, paper.Limit, 95)
	tk := &ts.tradingOf().ticket
	if tk.price.Text() != ts.priceText(btc, 95) {
		t.Fatalf("the price field has %q", tk.price.Text())
	}
	if _, ok := ts.w.Find("Limit price"); !ok {
		t.Error("the limit's field has no label")
	}
	tk.price.SetText("96.5")
	tk.qty.SetText("3")
	o, err := ts.ticketOrder()
	if err != nil || o.Type != paper.Limit || o.Price == nil || *o.Price != 96.5 || o.StopPrice != nil || o.Qty != 3 {
		t.Errorf("the order is %+v, %v", o, err)
	}
	tk.price.SetText("")
	if _, err := ts.ticketOrder(); err == nil {
		t.Error("a limit without a price is an order")
	}
	// A stop's trigger is its price, as the engine keeps it.
	ts.openTicket(btc, paper.Sell, paper.Stop, 90, "")
	if o, err := ts.ticketOrder(); err != nil || o.Type != paper.Stop || *o.Price != 90 || o.Side != paper.Sell {
		t.Errorf("the stop is %+v, %v", o, err)
	}
}

func TestStopLimitTakesBoth(t *testing.T) {
	ts, _ := ticketShell(t, paper.StopLimit, 105)
	tk := &ts.tradingOf().ticket
	for _, want := range []string{"Stop price", "Limit price"} {
		if _, ok := ts.w.Find(want); !ok {
			t.Errorf("a stop limit has no %q", want)
		}
	}
	tk.stop.SetText("105")
	tk.price.SetText("106")
	o, err := ts.ticketOrder()
	if err != nil || o.Type != paper.StopLimit || *o.StopPrice != 105 || *o.Price != 106 {
		t.Errorf("the order is %+v, %v", o, err)
	}
}

// Brackets are entered as a price, in ticks, in money or in percent, and sent as prices: a long at 100 with
// a stop 2% away sends 98.
func TestBracketsInPriceTicksMoneyAndPercent(t *testing.T) {
	for _, c := range []struct {
		side       paper.Side
		takeProfit bool
		value      float64
		unit       int
		want       float64
	}{
		{paper.Buy, false, 2, unitPercent, 98},
		{paper.Buy, true, 5, unitPercent, 105},
		{paper.Sell, false, 2, unitPercent, 102},
		{paper.Sell, true, 5, unitPercent, 95},
		{paper.Buy, false, 97.5, unitPrice, 97.5},
		{paper.Buy, false, 50, unitTicks, 99.5},  // a tick of 0.01
		{paper.Buy, true, 150, unitTicks, 101.5}, //
		{paper.Buy, false, 20, unitMoney, 98},    // 10 units: 2 a unit
		{paper.Sell, true, 30, unitMoney, 97},
	} {
		if got := bracketPrice(100, c.side, c.takeProfit, c.value, c.unit, 0.01, 10); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s take profit %v, %v in unit %d: %v, want %v", c.side, c.takeProfit, c.value, c.unit, got, c.want)
		}
	}
	ts, _ := ticketShell(t, paper.Limit, 100)
	tk := &ts.tradingOf().ticket
	tk.qty.SetText("10")
	tk.slOn.Value, tk.tpOn.Value = true, true
	tk.unit.Value = unitPercent
	tk.sl.SetText("2")
	tk.tp.SetText("5")
	o, err := ts.ticketOrder()
	if err != nil || o.Bracket.StopLoss == nil || *o.Bracket.StopLoss != 98 || o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 105 {
		t.Fatalf("the order is %+v, %v", o, err)
	}
	tk.slOn.Value = false
	if o, _ := ts.ticketOrder(); o.Bracket.StopLoss != nil || o.Bracket.TakeProfit == nil {
		t.Errorf("with Stop loss unticked the brackets are %+v", o.Bracket)
	}
}

// Under the fields the ticket says what the order is worth and what it costs in commission.
func TestTheOrderInfoLines(t *testing.T) {
	ts, ft := ticketShell(t, paper.Limit, 100)
	must(t)(ft.SetCommission(context.Background(), &paper.Commission{Kind: "percent", Value: 0.1}))
	ts.settleTrading(t)
	tk := &ts.tradingOf().ticket
	tk.qty.SetText("25")
	value, fee := ts.ticketInfo()
	if value != 2500 || math.Abs(fee-2.5) > 1e-9 {
		t.Fatalf("25 at 100 with 0.1%%: a value of %v and a commission of %v", value, fee)
	}
	ts.w.Frame()
	for _, want := range []string{"Trade value", "2,500.00 USD", "Margin", "Commission", "2.50"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("the ticket doesn't show %q", want)
		}
	}
}

// The ticket's button is one Place, with a client id; the order then shows as working from the engine's
// answer.
func TestBuyIsOnePlace(t *testing.T) {
	ts, ft := ticketShell(t, paper.Limit, 95)
	tk := &ts.tradingOf().ticket
	b, ok := ts.w.FindButton(tk.submit.Label)
	if !ok || !strings.HasPrefix(tk.submit.Label, "Buy 1 "+ticker(btc)) {
		t.Fatalf("the ticket's button is %q, found %v", tk.submit.Label, ok)
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.settleTrading(t)
	calls := ft.said()
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "place "+btc+" buy limit 1 @95 cid ") {
		t.Fatalf("the button asked %q", calls)
	}
	if rows := ts.orderRows(); len(rows) != 1 || rows[0].CID == "" {
		t.Errorf("after the answer the working orders are %+v", rows)
	}
	// The next order has another client id.
	ts.submitTicket()
	ts.settleTrading(t)
	if again := ft.said(); len(again) != 1 || again[0] == calls[0] {
		t.Errorf("a second order asked %q after %q", again, calls)
	}
}

// A Place that times out is sent again with the same client id, so the engine makes one order of it; the
// button is off meanwhile.
func TestATicketsRetryKeepsItsCID(t *testing.T) {
	was := ticketTimeout
	ticketTimeout = 30 * time.Millisecond
	t.Cleanup(func() { ticketTimeout = was })
	ts, ft := ticketShell(t, paper.Limit, 95)
	tk := &ts.tradingOf().ticket
	gate := make(chan struct{})
	ft.mu.Lock()
	ft.gate = gate
	ft.mu.Unlock()
	ts.submitTicket()
	ts.w.Frame()
	if !tk.sending || !tk.submit.Disabled {
		t.Fatalf("while the order is out the ticket is sending %v with its button disabled %v", tk.sending, tk.submit.Disabled)
	}
	ts.submitTicket() // a second press meanwhile sends nothing
	end := time.Now().Add(5 * time.Second)
	for {
		ft.mu.Lock()
		n := len(ft.calls)
		ft.mu.Unlock()
		if n >= 1 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the first Place didn't time out")
		}
		time.Sleep(time.Millisecond)
	}
	close(gate)
	ts.settleTrading(t)
	calls := ft.said()
	if len(calls) < 2 || !strings.HasSuffix(calls[0], "(timed out)") {
		t.Fatalf("the calls were %q, want a timeout and then the order", calls)
	}
	first := strings.TrimSuffix(calls[0], " (timed out)")
	for _, c := range calls[1:] {
		if strings.TrimSuffix(c, " (timed out)") != first {
			t.Errorf("the retry was %q after %q: want the same order with the same cid", c, calls[0])
		}
	}
	if rows := ts.orderRows(); len(rows) != 1 {
		t.Errorf("the account has %d working orders, want the one", len(rows))
	}
	if tk.sending || tk.submit.Disabled {
		t.Error("after the answer the button is still off")
	}
}

// A ticket opened on a working order sends Modify with what changed, not a new order.
func TestAModifySendsModify(t *testing.T) {
	ft := twoPositions(t)
	ts := tradeShell(t, btcChart+`}`, ft)
	o := ts.orderRows()[0]
	ts.openTicketOn(o, false)
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	if tk.modify != o.ID || tk.side != paper.Sell || tk.price.Text() != ts.priceText(btc, 150) || tk.qty.Text() != "1" || tk.submit.Label != "Modify order" {
		t.Fatalf("the ticket is on %q, %s at %q for %q, its button %q", tk.modify, tk.side, tk.price.Text(), tk.qty.Text(), tk.submit.Label)
	}
	if _, ok := ts.w.Find("Take profit"); ok {
		t.Error("a modify offers brackets")
	}
	tk.price.SetText("155")
	ts.submitTicket()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 1 || calls[0] != "modify "+o.ID+" 0 @155" {
		t.Fatalf("the button asked %q", calls)
	}
	if rows := ts.orderRows(); len(rows) != 1 || *rows[0].Price != 155 {
		t.Errorf("after the answer the order is %+v", rows)
	}
	if tk.open {
		t.Error("the ticket stayed open after the order was modified")
	}
}

// The engine's refusal shows in the ticket, in its words, and the ticket stays.
func TestARejectionShowsTheEnginesMessage(t *testing.T) {
	ts, ft := ticketShell(t, paper.Limit, 95)
	tk := &ts.tradingOf().ticket
	tk.qty.SetText("1000000")
	ts.submitTicket()
	ts.settleTrading(t)
	if !tk.open || !strings.Contains(tk.refused, "buying power") || strings.Contains(tk.refused, "order rejected") {
		t.Fatalf("the ticket is open %v and says %q", tk.open, tk.refused)
	}
	ts.w.Frame()
	found := false
	for _, x := range ts.w.Texts() {
		if strings.Contains(x.Text, "buying power") && x.Bounds.In(tk.rect.Inset(-1)) {
			found = true
		}
	}
	if !found {
		t.Error("the refusal isn't in the ticket")
	}
	ft.fail = errors.New("couldn't save the paper account, so nothing changed: disk full")
	tk.qty.SetText("1")
	ts.submitTicket()
	ts.settleTrading(t)
	if !strings.Contains(tk.refused, "disk full") || len(ts.orderRows()) != 0 {
		t.Errorf("a failed write says %q with %d orders", tk.refused, len(ts.orderRows()))
	}
}

var _ = image.Pt
