package shell

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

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

// The ticket is TradingView's (measurements 50.3): a panel 316 wide at the chart's right, which gives it the
// room, with the tabs Market, Limit and Stop, and no Stop Limit.
func TestTheTicketsTabs(t *testing.T) {
	ft := newTradingFake()
	ts := tradeShell(t, btcChart+`}`, ft)
	plain := ts.regions.chart
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	ts.w.Frame()
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	if !slices.Equal(tk.tabs.Labels, []string{"Market", "Limit", "Stop"}) {
		t.Fatalf("the tabs are %q", tk.tabs.Labels)
	}
	if tk.rect.Dx() != 316 || tk.rect.Max.X != plain.Max.X || tk.rect.Min.Y != plain.Min.Y || tk.rect.Max.Y != plain.Max.Y {
		t.Errorf("the ticket is at %v, want 316 wide at the right of the chart's %v", tk.rect, plain)
	}
	if got := ts.regions.chart; got.Max.X != tk.rect.Min.X-int(ticketGap) || got.Min != plain.Min {
		t.Errorf("beside the ticket the chart is at %v", got)
	}
	for _, want := range []string{"Sell", "Buy", "Market", "Limit", "Stop", "Units", "Exits", "Take profit", "Stop loss", ticker(btc)} {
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

// A market order has no price field: Sell and Buy show the price it would fill at, the last one where no
// source quotes a bid and an ask, which the ticket says between them.
func TestMarketShowsTheLastPrice(t *testing.T) {
	ts, _ := ticketShell(t, paper.Market, 0)
	tk := &ts.tradingOf().ticket
	last := ts.priceLabel(btc, ts.lastClose())
	if got, ok := ts.w.Find(last); !ok || !got.In(tk.rect) {
		t.Errorf("the ticket doesn't show the last price %s", last)
	}
	if got, ok := ts.w.Find("last"); !ok || !got.In(tk.rect) {
		t.Error("without a bid and an ask the ticket doesn't say that its price is the last")
	}
	if _, ok := ts.w.Find("Time in force"); ok {
		t.Error("a market order has a time in force")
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
	for _, want := range []string{"Price", "Time in force", "Week"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("a limit's ticket doesn't show %q", want)
		}
	}
	tk.price.SetText("96")
	tk.qty.SetText("3")
	o, err := ts.ticketOrder()
	if err != nil || o.Type != paper.Limit || o.Price == nil || *o.Price != 96 || o.StopPrice != nil || o.Qty != 3 {
		t.Errorf("the order is %+v, %v", o, err)
	}
	// It waits a week, TradingView's time in force for a new limit; good till cancelled has no expiry.
	if week := ts.cfg.Now().AddDate(0, 0, 7).UnixMilli(); o.Expiry < week-60_000 || o.Expiry > week {
		t.Errorf("the limit expires at %d, want a week from now (%d)", o.Expiry, week)
	}
	tk.force.Value = tkForceGTC
	if o, _ := ts.ticketOrder(); o.Expiry != 0 {
		t.Errorf("good till cancelled expires at %d", o.Expiry)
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
	tk.slOn.On, tk.tpOn.On = true, true
	tk.unit.Value = unitPercent
	tk.sl.SetText("2")
	tk.tp.SetText("5")
	o, err := ts.ticketOrder()
	if err != nil || o.Bracket.StopLoss == nil || *o.Bracket.StopLoss != 98 || o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 105 {
		t.Fatalf("the order is %+v, %v", o, err)
	}
	tk.slOn.On = false
	if o, _ := ts.ticketOrder(); o.Bracket.StopLoss != nil || o.Bracket.TakeProfit == nil {
		t.Errorf("with Stop loss switched off the brackets are %+v", o.Bracket)
	}
}

// An exit that is switched on starts where TradingView's does, a take profit 75 ticks from the entry and a
// stop loss 25, on the side of the entry that gains or loses; the ticket says the distance in ticks and,
// with both, what the order risks for what it would gain. The test's chart writes its prices without
// decimals, so a tick is 1.
func TestTheExitsStartAt75And25Ticks(t *testing.T) {
	ts, _ := ticketShell(t, paper.Limit, 100)
	tk := &ts.tradingOf().ticket
	click := func(name string) {
		t.Helper()
		b, ok := ts.w.FindButton(name)
		if !ok {
			t.Fatalf("the ticket has no %q switch", name)
		}
		ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
		ts.w.Frame()
	}
	click("Take profit")
	click("Stop loss")
	if !tk.tpOn.On || !tk.slOn.On || tk.tp.Text() != "175" || tk.sl.Text() != "75" {
		t.Fatalf("the exits are on %v and %v at %q and %q, want 175 and 75", tk.tpOn.On, tk.slOn.On, tk.tp.Text(), tk.sl.Text())
	}
	o, err := ts.ticketOrder()
	if err != nil || o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 175 || o.Bracket.StopLoss == nil || *o.Bracket.StopLoss != 75 {
		t.Fatalf("the order is %+v, %v", o, err)
	}
	ts.w.Frame()
	for _, want := range []string{"75 ticks", "25 ticks", "Risk/Reward", "1 : 3"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("the ticket doesn't show %q", want)
		}
	}
	// A sell's are on the other sides.
	ts.openTicket(btc, paper.Sell, paper.Limit, 100, "")
	ts.w.Frame()
	click("Take profit")
	click("Stop loss")
	if tk.tp.Text() != "25" || tk.sl.Text() != "125" {
		t.Errorf("a sell's exits start at %q and %q, want 25 and 125", tk.tp.Text(), tk.sl.Text())
	}
}

// The slider is the order's margin as a part of the available funds, and sets the units to a part of them:
// both are the engine's figures.
func TestTheSliderIsAShareOfTheFunds(t *testing.T) {
	ts, _ := ticketShell(t, paper.Limit, 100)
	tk := &ts.tradingOf().ticket
	tk.qty.SetText("250") // 25,000 of 100,000 at 1x
	ts.w.Frame()
	if c := ts.tkCost(); c.Margin != 25000 || c.Available != 100000 || c.Share != 0.25 {
		t.Fatalf("250 at 100 costs %+v", c)
	}
	if got, ok := ts.w.Find("25%"); !ok || !got.In(tk.rect) {
		t.Error("the ticket doesn't say that the order takes 25% of the funds")
	}
	if got, ok := ts.w.Find("25,000.00 USD"); !ok || !got.In(tk.rect) {
		t.Error("the ticket doesn't show the margin beside the units")
	}
	tk.slider.Value = 0.5
	ts.tkSlide()
	if tk.qty.Text() != "500" {
		t.Errorf("half of the funds is %q units, want 500", tk.qty.Text())
	}
}

// After an order went through the button is grey and reads "Start creating order" until something in the
// ticket changes; a press on it sends nothing and makes the ticket ready for the next order.
func TestAfterAnOrderTheButtonWaits(t *testing.T) {
	ts, ft := ticketShell(t, paper.Limit, 95)
	tk := &ts.tradingOf().ticket
	ts.submitTicket()
	ts.settleTrading(t)
	if !tk.placed || tk.submit.Label != "Start creating order" {
		t.Fatalf("after the order the ticket is placed %v with the button %q", tk.placed, tk.submit.Label)
	}
	ft.said()
	b, ok := ts.w.FindButton("Start creating order")
	if !ok {
		t.Fatal("the button isn't there")
	}
	ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 || tk.placed || !strings.HasPrefix(tk.submit.Label, "Buy 1 ") {
		t.Fatalf("the press asked %q and left the ticket placed %v with the button %q", calls, tk.placed, tk.submit.Label)
	}
	// A sell stop at or above the price it sells at is reached already: the button is off.
	ts.openTicket(btc, paper.Sell, paper.Stop, ts.lastClose()+1, "")
	ts.w.Frame()
	if !tk.submit.Disabled {
		t.Error("a sell stop above the last price has its button on")
	}
	ts.submitTicket()
	ts.settleTrading(t)
	if calls := ft.said(); len(calls) != 0 {
		t.Errorf("it was sent: %q", calls)
	}
	tk.price.SetText(ts.priceText(btc, ts.lastClose()-1))
	ts.w.Frame()
	if tk.submit.Disabled {
		t.Error("a sell stop under the last price has its button off")
	}
}

// The ticket's figures are the engine's: what the order is worth, the margin it takes beside the units, and
// a commission that was set. On a market at 1x there is no grey box, as on TradingView; at 2x it has the
// trade value and the available margin.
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
	for _, want := range []string{"2,500.00 USD", "Commission", "2.50 USD"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("the ticket doesn't show %q", want)
		}
	}
	if _, ok := ts.w.Find("Trade value"); ok {
		t.Error("at 1x the ticket has a Trade value box")
	}
	ft.mu.Lock()
	ft.acct.Market = func(string) paper.Terms { return paper.Terms{Leverage: 2} }
	ft.mu.Unlock()
	must(t)(ft.SetCommission(context.Background(), nil))
	ts.settleTrading(t)
	ts.w.Frame()
	for _, want := range []string{"Trade value (2x)", "2,500.00", "1,250.00 USD", "Available margin", "100,000.00"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(tk.rect) {
			t.Errorf("at 2x the ticket doesn't show %q", want)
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
	tk.touched()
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
	if tk.modify != o.ID || tk.side != paper.Sell || tk.price.Text() != ts.priceText(btc, 150) || tk.qty.Text() != "1" || tk.trConfirm.Label != "Confirm" || tk.trDiscard.Label != "Discard" {
		t.Fatalf("the ticket is on %q, %s at %q for %q, its buttons %q and %q", tk.modify, tk.side, tk.price.Text(), tk.qty.Text(), tk.trConfirm.Label, tk.trDiscard.Label)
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

// Day is until the session closes where the exchange's hours are known, Month the same day of the next
// month, and good till cancelled never.
func TestTkTheTimesInForce(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// A Tuesday morning in New York: the regular session closes at 16:00.
	now := time.Date(2026, 3, 10, 11, 0, 0, 0, ny)
	if got, want := tkExpiry("NASDAQ:AAPL", tkForceDay, now), time.Date(2026, 3, 10, 16, 0, 0, 0, ny); !got.Equal(want) {
		t.Errorf("a day order on AAPL at 11:00 expires at %v, want the close at %v", got.In(ny), want)
	}
	// After the close it is the next session's: Friday evening's is Monday's.
	friday := time.Date(2026, 3, 13, 18, 0, 0, 0, ny)
	if got, want := tkExpiry("NASDAQ:AAPL", tkForceDay, friday), time.Date(2026, 3, 16, 16, 0, 0, 0, ny); !got.Equal(want) {
		t.Errorf("a day order on AAPL on Friday evening expires at %v, want Monday's close at %v", got.In(ny), want)
	}
	// Crypto's day ends at midnight UTC.
	utc := time.Date(2026, 3, 10, 15, 0, 0, 0, time.UTC)
	if got, want := tkExpiry(btc, tkForceDay, utc), time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("a day order on BTCUSDT expires at %v, want %v", got, want)
	}
	// An exchange without hours: 24 hours.
	if got := tkExpiry("NOWHERE:XYZ", tkForceDay, utc); !got.Equal(utc.Add(24 * time.Hour)) {
		t.Errorf("a day order on an exchange without hours expires at %v", got)
	}
	jan := time.Date(2026, 1, 15, 9, 30, 0, 0, time.UTC)
	if got := tkExpiry(btc, tkForceMonth, jan); !got.Equal(time.Date(2026, 2, 15, 9, 30, 0, 0, time.UTC)) {
		t.Errorf("a month from 15 January is %v", got)
	}
	if got := tkExpiry(btc, tkForceWeek, jan); !got.Equal(jan.AddDate(0, 0, 7)) {
		t.Errorf("a week from 15 January is %v", got)
	}
	if got := tkExpiry(btc, tkForceGTC, jan); !got.IsZero() {
		t.Errorf("good till cancelled expires at %v", got)
	}
}

// The live ticket of a symbol the paper account doesn't trade says so and has its button disabled, as
// TradingView's does; the BTC ticket does not.
func TestFuTheTicketOfANonTradableSymbolSaysSo(t *testing.T) {
	ts, _ := ticketShell(t, paper.Market, 0)
	tk := &ts.tradingOf().ticket
	if ts.fuTicketNonTradable() {
		t.Error("the BTC ticket is non-tradable")
	}
	tk.symbol = "NSE:RELIANCE"
	ts.w.Frame()
	if !ts.fuTicketNonTradable() {
		t.Fatal("the NSE ticket with nothing held can be placed")
	}
	if got, ok := ts.w.Find(paper.NonTradable); !ok || !got.In(tk.rect) {
		t.Errorf("the ticket doesn't say %q", paper.NonTradable)
	}
	if !tk.submit.Disabled {
		t.Error("the button is enabled")
	}
	tk.replay = true
	if ts.fuTicketNonTradable() {
		t.Error("a replay ticket is non-tradable")
	}
}

// The dogfood run of 2026-12-21 (S2-2): "45800" typed after "45990.00" in the price field made
// 45990.0045800. TradingView takes the digits while the field is being typed in, prices the order and says
// it on the button at the nearest tick ("@ 45,990.00"), and writes the field at the tick when it is left or
// Enter is pressed (45800.129 is 45800.13), as the review of fix/trading-ticket measured it.
func TestThePriceFieldIsPricedAtTheTick(t *testing.T) {
	ft := newTradingFake()
	ts := openTestShellWith(t, btcChart+`}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		c.Trading = ft
		f.bars = slices.Clone(openBars)
		for i := range f.bars { // prices with cents: the symbol's tick is 0.01
			b := &f.bars[i]
			b.Open, b.High, b.Low, b.Close = b.Open+0.01, b.High+0.01, b.Low+0.01, b.Close+0.01
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if n := ts.symbolDecimals(btc, 0); n != 2 {
		t.Fatalf("the chart writes %d decimals, want 2", n)
	}
	ts.openTicket(btc, paper.Buy, paper.Limit, 95, "")
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	was := tk.price.Text()
	if was != "95.00" {
		t.Fatalf("the price field has %q", was)
	}
	// The keyboard in the field, the caret after its text, as a click at its end leaves it.
	focus := func() {
		ts.under = func(gtx layout.Context) { tk.price.Focus(gtx); ts.under = nil }
		ts.w.Frame()
		ts.w.Frame()
	}
	focus()
	tk.price.SetText(was)
	ts.w.Frame()
	ts.w.Type("45800")
	ts.w.Frame()
	if tk.price.Text() != "95.0045800" {
		t.Errorf("45800 typed after %s made %q, want the digits taken", was, tk.price.Text())
	}
	if _, second := ts.submitWords(); second != "1 BTCUSDT @ 95.00 LIMIT" {
		t.Errorf("the button says %q", second)
	}
	if o, err := ts.ticketOrder(); err != nil || o.Price == nil || *o.Price != 95 {
		t.Errorf("the order is %+v, %v, want it at 95", o, err)
	}
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	ts.w.Frame()
	if tk.price.Text() != "95.00" {
		t.Errorf("the field left reads %q, want 95.00", tk.price.Text())
	}

	focus()
	tk.price.SetText("95.129")
	ts.w.Frame()
	if _, second := ts.submitWords(); second != "1 BTCUSDT @ 95.13 LIMIT" {
		t.Errorf("for 95.129 the button says %q", second)
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if tk.price.Text() != "95.13" {
		t.Errorf("after Enter the field reads %q, want 95.13", tk.price.Text())
	}
	// A half tick goes up whatever its binary form: 1.005 is a hair under 1.005 as a float.
	focus()
	tk.price.SetText("1.005")
	ts.w.Frame()
	if _, second := ts.submitWords(); second != "1 BTCUSDT @ 1.01 LIMIT" {
		t.Errorf("for 1.005 the button says %q", second)
	}
}

// onTick rounds to the nearest step, a half step up, in decimals: TradingView's 45800.125 → 45800.13, and the
// halves whose floats are a little under them (1.005, 1.08245) go up too (re-review of fix/trading-ticket).
func TestOnTickRoundsHalfUp(t *testing.T) {
	for _, c := range []struct{ px, tick, want float64 }{
		{45800.125, 0.01, 45800.13}, {45800.129, 0.01, 45800.13}, {45800.124, 0.01, 45800.12},
		{1.005, 0.01, 1.01}, {2.675, 0.01, 2.68}, {1.08245, 0.0001, 1.0825}, {1.08244, 0.0001, 1.0824},
		{5000.125, 0.25, 5000.25}, {5000.12, 0.25, 5000}, {5000.375, 0.25, 5000.5}, {117.015625, 1.0 / 64, 117.015625},
		{117.0234375, 1.0 / 32, 117.03125}, {95.0045800, 0.01, 95}, {96.5, 1, 97}, {7, 0, 7},
	} {
		if got := onTick(c.px, c.tick); got != c.want {
			t.Errorf("onTick(%v, %v) = %v, want %v", c.px, c.tick, got, c.want)
		}
	}
}

// A futures contract is priced at its own tick, not its last decimal: ES in quarters, as TradingView's ticket
// steps it.
func TestAFuturesOrderIsPricedAtItsTick(t *testing.T) {
	const es = "CME_MINI:ES1!"
	ts, _ := ticketShell(t, paper.Limit, 100)
	ts.openTicket(es, paper.Buy, paper.Limit, 5000.1, "")
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	if got := ts.symbolTick(es, 5000); got != 0.25 {
		t.Fatalf("ES's tick is %v", got)
	}
	for text, want := range map[string]float64{"5000.10": 5000, "5000.13": 5000.25, "4999.874": 4999.75, "5000.5": 5000.5} {
		tk.price.SetText(text)
		if o, err := ts.ticketOrder(); err != nil || o.Price == nil || *o.Price != want {
			t.Errorf("%s is priced %+v, %v, want %v", text, o.Price, err, want)
		}
	}
	tk.price.SetText("5000")
	tk.unit.Value = unitTicks
	tk.tpOn.On, tk.slOn.On = true, true
	tk.tp.SetText("4")
	tk.sl.SetText("2")
	o, err := ts.ticketOrder()
	if err != nil || o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 5001 || o.Bracket.StopLoss == nil || *o.Bracket.StopLoss != 4999.5 {
		t.Errorf("4 and 2 ticks from 5000 are %+v, %v, want 5001 and 4999.5", o.Bracket, err)
	}
}

// A change of the exits' unit shows the same take profit and stop loss in the new one, as TradingView does,
// rather than reading the old numbers in the new unit.
func TestTheExitsKeepTheirLevelsWhenTheUnitChanges(t *testing.T) {
	ts, _ := ticketShell(t, paper.Limit, 100) // the chart's prices are whole: the tick is 1
	tk := &ts.tradingOf().ticket
	tk.qty.SetText("10")
	tk.tpOn.On, tk.slOn.On = true, true
	tk.unit.Value = unitTicks
	tk.tp.SetText("3")
	tk.sl.SetText("2")
	levels := func(when string) {
		t.Helper()
		o, err := ts.ticketOrder()
		if err != nil || o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 103 || o.Bracket.StopLoss == nil || *o.Bracket.StopLoss != 98 {
			t.Errorf("%s the exits are %+v, %v, want 103 and 98", when, o.Bracket, err)
		}
	}
	levels("in ticks")
	for _, c := range []struct {
		unit   int
		tp, sl string
	}{
		{unitPrice, "103", "98"},
		{unitPercent, "3", "2"},
		{unitMoney, "30.00", "20.00"},
		{unitTicks, "3", "2"},
		{unitPercent, "3", "2"},
		{unitPrice, "103", "98"},
	} {
		from := tk.unit.Value
		tk.unit.Value = c.unit
		ts.tkConvertExits(from)
		if tk.tp.Text() != c.tp || tk.sl.Text() != c.sl {
			t.Errorf("from unit %d to %d the exits read %q and %q, want %q and %q", from, c.unit, tk.tp.Text(), tk.sl.Text(), c.tp, c.sl)
		}
		levels("after the change to unit " + strconv.Itoa(c.unit))
	}
}

// A take profit or a stop loss entered in money on a futures contract counts the contract's multiplier, as
// TradingView's ticket does: 100 USD on one ES contract, which is worth 50 USD a point, is 2 points from the
// entry, not 100. Shown back in money after a change of unit, the same exit is 100.00 again.
func TestMoneyExitsOnFuturesCountThePointValue(t *testing.T) {
	const es = "CME_MINI:ES1!"
	ts, ft := ticketShell(t, paper.Limit, 100)
	ft.acct.Market = paper.TermsOf
	acct := ts.tradingOf().acct
	acct.Market = paper.TermsOf
	ts.setAccount(acct)
	ts.openTicket(es, paper.Buy, paper.Limit, 5000, "")
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	tk.price.SetText("5000")
	tk.qty.SetText("1")
	tk.tpOn.On, tk.slOn.On = true, true
	tk.unit.Value = unitMoney
	tk.tp.SetText("100")
	tk.sl.SetText("50")
	o, err := ts.ticketOrder()
	if err != nil || o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 5002 || o.Bracket.StopLoss == nil || *o.Bracket.StopLoss != 4999 {
		t.Fatalf("100 and 50 USD on 1 ES from 5000 are %+v, %v, want 5002 and 4999", o.Bracket, err)
	}
	// 2 ES contracts: 100 USD is 1 point.
	tk.qty.SetText("2")
	if o, _ := ts.ticketOrder(); o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 5001 {
		t.Errorf("100 USD on 2 ES from 5000 is %v, want 5001", o.Bracket.TakeProfit)
	}
	tk.qty.SetText("1")
	for _, c := range []struct {
		unit   int
		tp, sl string
	}{
		{unitTicks, "8", "4"}, // ES's tick is 0.25
		{unitPrice, "5002.00", "4999.00"},
		{unitMoney, "100.00", "50.00"},
	} {
		from := tk.unit.Value
		tk.unit.Value = c.unit
		ts.tkConvertExits(from)
		if tk.tp.Text() != c.tp || tk.sl.Text() != c.sl {
			t.Errorf("from unit %d to %d the exits read %q and %q, want %q and %q", from, c.unit, tk.tp.Text(), tk.sl.Text(), c.tp, c.sl)
		}
	}
	// The default exits, 75 and 25 ticks, written in money: 18.75 and 6.25 points of 50 USD.
	tk.tp.SetText("")
	tk.sl.SetText("")
	ts.tkExitDefault(true)
	ts.tkExitDefault(false)
	if tk.tp.Text() != "937.50" || tk.sl.Text() != "312.50" {
		t.Errorf("the default exits in money read %q and %q, want 937.50 and 312.50", tk.tp.Text(), tk.sl.Text())
	}
	// Micro contracts have their own: 100 USD on one MNQ (2 USD a point) is 50 points.
	ts.openTicket("CME_MINI:MNQ1!", paper.Buy, paper.Limit, 20000, "")
	ts.w.Frame()
	tk.price.SetText("20000")
	tk.qty.SetText("1")
	tk.tpOn.On, tk.unit.Value = true, unitMoney
	tk.tp.SetText("100")
	if o, _ := ts.ticketOrder(); o.Bracket.TakeProfit == nil || *o.Bracket.TakeProfit != 20050 {
		t.Errorf("100 USD on 1 MNQ from 20000 is %v, want 20050", o.Bracket.TakeProfit)
	}
}

// moneyTicket is a limit ticket on symbol at price for qty, its exits on and in money, on an account that
// trades each symbol on its terms (paper.TermsOf), with rates.
func moneyTicket(t *testing.T, symbol string, side paper.Side, price float64, qty string, rates map[string]float64, held map[string]paper.Position) (*testShell, *orderTicket) {
	t.Helper()
	ts, ft := ticketShell(t, paper.Limit, 100)
	acct := ts.tradingOf().acct
	acct.Market = paper.TermsOf
	for c, r := range rates {
		acct.SetRate(c, paper.Rate{Rate: r})
	}
	for sym, p := range held {
		acct.Positions[sym] = p
	}
	ft.acct = acct.Clone()
	ts.setAccount(acct)
	ts.openTicket(symbol, side, paper.Limit, price, "")
	ts.w.Frame()
	tk := &ts.tradingOf().ticket
	tk.price.SetText(strconv.FormatFloat(price, 'f', -1, 64))
	tk.qty.SetText(qty)
	tk.tpOn.On, tk.slOn.On = true, true
	tk.unit.Value = unitMoney
	return ts, tk
}

// exitsOf is the take profit and stop loss the ticket sends for money tp and sl, or the refusal.
func exitsOf(t *testing.T, ts *testShell, tk *orderTicket, tp, sl string) (float64, float64, error) {
	t.Helper()
	tk.tp.SetText(tp)
	tk.sl.SetText(sl)
	o, err := ts.ticketOrder()
	if err != nil {
		return 0, 0, err
	}
	if o.Bracket.TakeProfit == nil || o.Bracket.StopLoss == nil {
		t.Fatalf("the brackets are %+v", o.Bracket)
	}
	return *o.Bracket.TakeProfit, *o.Bracket.StopLoss, nil
}

// Money exits on futures sold, and on a quantity that doesn't divide them: a sell of 1 ES from 5000 with
// 100 and 50 USD is 4998 and 5001; 3 ES are 150 USD a point, so 100 USD is 0.67 points, on the tick 0.75.
func TestMoneyExitsOnFuturesSoldAndOnThreeContracts(t *testing.T) {
	const es = "CME_MINI:ES1!"
	for _, c := range []struct {
		side   paper.Side
		qty    string
		tp, sl float64
		back   [2]string
	}{
		{paper.Sell, "1", 4998, 5001, [2]string{"100.00", "50.00"}},
		{paper.Buy, "3", 5000.75, 4999.75, [2]string{"112.50", "37.50"}},
		{paper.Sell, "3", 4999.25, 5000.25, [2]string{"112.50", "37.50"}},
	} {
		ts, tk := moneyTicket(t, es, c.side, 5000, c.qty, nil, nil)
		tp, sl, err := exitsOf(t, ts, tk, "100", "50")
		if err != nil || tp != c.tp || sl != c.sl {
			t.Errorf("%s %s ES: 100/50 USD are %v/%v, %v, want %v/%v", c.side, c.qty, tp, sl, err, c.tp, c.sl)
		}
		tk.unit.Value = unitTicks
		ts.tkConvertExits(unitMoney)
		tk.unit.Value = unitMoney
		ts.tkConvertExits(unitTicks)
		if got := [2]string{tk.tp.Text(), tk.sl.Text()}; got != c.back {
			t.Errorf("%s %s ES: back in money the exits read %q, want %q", c.side, c.qty, got, c.back)
		}
	}
}

// The ticket's exits protect what the order opens, on today's terms: a sell of 2 ES beside a long of 1 held
// from before point values (counted at 1 a point) leaves a short at 50 USD a point, so 100 USD is 2 points.
func TestMoneyExitsBesideAPositionHeldOnOldTerms(t *testing.T) {
	const es = "CME_MINI:ES1!"
	ts, tk := moneyTicket(t, es, paper.Sell, 5000, "2", nil, map[string]paper.Position{es: {Qty: 1, Avg: 4990}})
	if !ts.tradingOf().acct.OldTerms(es) {
		t.Fatal("the held position isn't on old terms")
	}
	if tp, sl, err := exitsOf(t, ts, tk, "100", "50"); err != nil || tp != 4999 || sl != 5000.5 {
		t.Errorf("sell 2 ES beside an old long: 100/50 USD are %v/%v, %v, want 4999 and 5000.5", tp, sl, err)
	}
}

// Money is the account's dollars, as every other figure in the ticket: 100 USD on 10,000 USDJPY at a yen of
// 1/150 USD is 1.50 yen; on 1 BTCUSDT at a USDT of 0.8 USD, 125 USDT. The unit says USD. While the
// currency has no rate the ticket waits for it, as its box does.
func TestMoneyExitsAreInTheAccountsDollars(t *testing.T) {
	ts, tk := moneyTicket(t, "FX:USDJPY", paper.Buy, 150, "10000", map[string]float64{"JPY": 1.0 / 150}, nil)
	if tp, sl, err := exitsOf(t, ts, tk, "100", "50"); err != nil || math.Abs(tp-151.5) > 1e-9 || math.Abs(sl-149.25) > 1e-9 {
		t.Errorf("10,000 USDJPY from 150: 100/50 USD are %v/%v, %v, want 151.5 and 149.25", tp, sl, err)
	}
	ts.w.Frame()
	if got := tk.unit.Options[unitMoney]; got != "USD" {
		t.Errorf("the money unit reads %q, want USD", got)
	}
	tk.unit.Value = unitPrice
	ts.tkConvertExits(unitMoney)
	tk.unit.Value = unitMoney
	ts.tkConvertExits(unitPrice)
	if tk.tp.Text() != "100.00" || tk.sl.Text() != "50.00" {
		t.Errorf("back in money the USDJPY exits read %q and %q, want 100.00 and 50.00", tk.tp.Text(), tk.sl.Text())
	}

	// A USDT of 0.8 USD (the test chart's tick is 1): 100 USD is 125 USDT, 40 USD 50 USDT.
	ts, tk = moneyTicket(t, "BINANCE:BTCUSDT", paper.Buy, 45000, "1", map[string]float64{"USDT": 0.8}, nil)
	if tp, sl, err := exitsOf(t, ts, tk, "100", "40"); err != nil || tp != 45125 || sl != 44950 {
		t.Errorf("1 BTCUSDT from 45000: 100/40 USD are %v/%v, %v, want 45125 and 44950", tp, sl, err)
	}

	ts, tk = moneyTicket(t, "FX:USDJPY", paper.Buy, 150, "10000", nil, nil)
	if _, _, err := exitsOf(t, ts, tk, "100", "50"); err == nil || !strings.Contains(err.Error(), "JPY rate") {
		t.Errorf("without a JPY rate the money exits are refused with %v, want a wait for the JPY rate", err)
	}
	tk.unit.Value = unitPrice
	if _, _, err := exitsOf(t, ts, tk, "151", "149"); err != nil {
		t.Errorf("without a rate exits as prices are refused: %v", err)
	}
}

// An amount worth less than a tick isn't an exit: the ticket says so in its words, with what a tick is
// worth, rather than send one at the entry. In money or ticks a distance of 0 reads 0, not -0.
func TestAMoneyExitUnderATickIsRefused(t *testing.T) {
	ts, tk := moneyTicket(t, "CME_MINI:ES1!", paper.Buy, 5000, "1", nil, nil)
	_, _, err := exitsOf(t, ts, tk, "5", "50")
	if err == nil || !strings.Contains(err.Error(), "less than one tick") || !strings.Contains(err.Error(), "12.50 USD") {
		t.Errorf("5 USD on 1 ES is refused with %v, want less than one tick (12.50 USD)", err)
	}
	for _, unit := range []int{unitMoney, unitTicks} {
		if got := ts.tkExitText(5000, false, 5000, unit); got != "0" && got != "0.00" {
			t.Errorf("an exit at the entry in unit %d reads %q", unit, got)
		}
	}
}
