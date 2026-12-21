package paper

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
)

// usdtAccount is TradingView's paper account of measurements 50.1: 100,000 USD, crypto at 2x, and USDT at
// the rate its Balance history gave at 12:30 UTC.
func usdtAccount() *Account {
	a := Fresh(100000)
	a.Market = TermsOf
	a.SetRate("USDT", Rate{Rate: 0.998840})
	return a
}

// cents is v to the cent, as TradingView shows it.
func cents(v float64) float64 { return math.Round(v*100) / 100 }

func TestTermsOf(t *testing.T) {
	raw, err := os.ReadFile("testdata/terms.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]json.RawMessage
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for sym, c := range cases {
		if sym == "_" {
			continue
		}
		var want [3]any
		json.Unmarshal(c, &want)
		w := Terms{Currency: want[0].(string), Leverage: want[1].(float64), PointValue: want[2].(float64)}
		if got := TermsOf(sym); got != w {
			t.Errorf("TermsOf(%s) = %+v, want %+v", sym, got, w)
		}
	}
	// The world's indices under TradingView's symbols have no terms of their own: NASDAQ:NDX isn't a Nasdaq
	// share with a share's leverage, but an index as SP:SPX is.
	for _, sym := range []string{"NASDAQ:NDX", "SP:SPX", "DJ:DJI", "XETR:DAX"} {
		if got := TermsOf(sym); got != (Terms{Currency: Unknown, Leverage: 1}) {
			t.Errorf("TermsOf(%s) = %+v, want an index's", sym, got)
		}
	}
}

// TestTradingViewsFillsInDollars is measurements 50.1's four trades, at TradingView's own fills, bids and
// asks and USDT rates: each realized P&L is the USDT figure times the rate, and the account ends at
// TradingView's 100,014.03.
func TestTradingViewsFillsInDollars(t *testing.T) {
	a := usdtAccount()
	place := func(o Order, px Price, at int64) []Execution {
		t.Helper()
		ex, err := a.PlaceAt(o, px, at, live)
		if err != nil {
			t.Fatalf("PlaceAt(%+v): %v", o, err)
		}
		return ex
	}
	// 1. Market buy 1 at the ask, 45,810.01 (the bid 45,810.00); market sell 1 at the bid, 45,791.05.
	ex := place(market(btc, Buy, 1), Price{Last: 45810.00, Bid: 45810.00, Ask: 45810.01}, 1)
	if ex[0].Price != 45810.01 || ex[0].PriceKind != "ask" || ex[0].Realized != 0 || ex[0].Currency != "USDT" || ex[0].Rate != 0.998840 {
		t.Fatalf("the buy at the ask: %+v", ex[0])
	}
	// Just after it: the long is valued at the bid. Unrealized −0.01 USD, margin 22,878.43 and available
	// funds 77,121.56, as TradingView's account panel had them.
	sum := a.Summary(func(string, float64) (float64, bool) { return 45810.00, true })
	if cents(sum.Unrealized) != -0.01 || cents(sum.Margin) != 22878.43 || cents(sum.Available) != 77121.56 || cents(sum.Equity) != 99999.99 {
		t.Errorf("after the buy: %+v", sum)
	}
	ex = place(market(btc, Sell, 1), Price{Last: 45791.05, Bid: 45791.05, Ask: 45791.06}, 2)
	if ex[0].Price != 45791.05 || ex[0].PriceKind != "bid" || cents(ex[0].Realized) != -18.94 || ex[0].Avg != 45810.01 {
		t.Errorf("the sell: %+v, want −18.94 USD (−18.96 USDT × 0.998840)", ex[0])
	}
	if cents(a.Balance) != 99981.06 {
		t.Errorf("balance %v, want 99,981.06", a.Balance)
	}

	// 2. Market buys of 0.5 and 0.3, then a reverse and a close, with USDT at 0.998830 from 12:37.
	a.SetRate("USDT", Rate{Rate: 0.998830})
	place(market(btc, Buy, 0.5), Price{Last: 45825.20}, 3)
	ex = place(market(btc, Buy, 0.3), Price{Last: 45820.01}, 4)
	if ex[0].PriceKind != "last" {
		t.Errorf("a fill without a quote is %q, want last", ex[0].PriceKind)
	}
	near(t, "the average", a.Positions[btc].Avg, 45823.25375)
	// The 0.8 long at the bid 45,839.68: +13.13 USD.
	if v := a.ValueOf(btc, 45839.68); cents(v.PnL) != 13.13 || !v.OK || cents(v.PnLQuote) != 13.14 {
		t.Errorf("the long's P&L: %+v", v)
	}
	// Its take profit at 45,963.75: "+112.27 USD" on TradingView's line.
	if v, ok := a.InAccount(btc, 0.8*(45963.75-45823.25375)); !ok || cents(v) != 112.27 {
		t.Errorf("the take profit's P&L: %v %v", v, ok)
	}
	ex, err := a.ReverseAt(btc, Price{Last: 45832.78}, 5, live)
	if err != nil || len(ex) != 1 || ex[0].Qty != 1.6 || cents(ex[0].Realized) != 7.61 {
		t.Fatalf("the reverse: %+v %v, want +7.61 USD", ex, err)
	}
	// The 0.8 short at the ask 45,809.04: +18.97 USD.
	if v := a.ValueOf(btc, 45809.04); cents(v.PnL) != 18.97 {
		t.Errorf("the short's P&L: %+v", v)
	}
	if mark, kind := (Price{Last: 45809.00, Bid: 45809.03, Ask: 45809.04}).Mark(-0.8); mark != 45809.04 || kind != "ask" {
		t.Errorf("a short is marked at %v (%s), want the ask", mark, kind)
	}
	ex, err = a.CloseAt(btc, 0, Price{Last: 45800.01, Bid: 45800.00, Ask: 45800.01}, 6, live)
	if err != nil || ex[0].Price != 45800.01 || ex[0].Side != Buy || cents(ex[0].Realized) != 26.19 {
		t.Fatalf("closing the short at the ask: %+v %v, want +26.19 USD", ex, err)
	}

	// 4. A buy limit at 45,769.41 that the price reached through it, at 45,769.34: it fills there, 0.07
	// better; then a sell stop at 45,766.33 that fills at 45,765.17, the price that crossed it.
	place(Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.2, Price: f64(45769.41)}, Price{Last: 45775}, 7)
	if ex := a.OnPrice(btc, 45769.34, 8, live); len(ex) != 1 || ex[0].Price != 45769.34 {
		t.Fatalf("the limit: %+v, want a fill at 45,769.34", ex)
	}
	place(Order{Symbol: btc, Side: Sell, Type: Stop, Qty: 0.2, Price: f64(45766.33)}, Price{Last: 45769}, 9)
	ex = a.OnPrice(btc, 45765.17, 10, live)
	if len(ex) != 1 || ex[0].Price != 45765.17 || cents(ex[0].Realized) != -0.83 {
		t.Fatalf("the stop: %+v, want a fill at 45,765.17 and −0.83 USD", ex)
	}
	if cents(a.Balance) != 100014.03 || len(a.Positions) != 0 {
		t.Errorf("the account ends at %v with %+v, want TradingView's 100,014.03 and no position", a.Balance, a.Positions)
	}

	// The re-check after the fix (measurements 50.6, 13:50–13:51 UTC), USDT at 0.998880.
	a.SetRate("USDT", Rate{Rate: 0.998880})
	// 5. Market buy 0.5, filled at the ask, 45,485.68; read at the bid 45,486.40: +0.36 USD, trade value
	// 22,717.37, market value 22,717.73 and margin 11,358.86.
	place(market(btc, Buy, 0.5), Price{Last: 45485.67, Bid: 45485.67, Ask: 45485.68}, 11)
	if v := a.ValueOf(btc, 45486.40); cents(v.PnL) != 0.36 || cents(v.Value) != 22717.73 || cents(v.Margin) != 11358.86 {
		t.Errorf("the 0.5 long: %+v", v)
	}
	if tv, _ := a.InAccount(btc, 0.5*45485.68); cents(tv) != 22717.37 {
		t.Errorf("its trade value: %v", tv)
	}
	ex = place(market(btc, Sell, 0.5), Price{Last: 45484.53, Bid: 45484.53, Ask: 45484.54}, 12)
	if cents(ex[0].Realized) != -0.57 || cents(a.Balance) != 100013.45 {
		t.Errorf("selling it: %+v, balance %v, want −0.57 and 100,013.45", ex[0], a.Balance)
	}
	// 6. A buy limit 0.2 at 45,504.54, twenty over the ask: it fills at once, at the ask, 45,472.80.
	ex = place(Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 0.2, Price: f64(45504.54)}, Price{Last: 45472.79, Bid: 45472.79, Ask: 45472.80}, 13)
	if len(ex) != 1 || ex[0].Price != 45472.80 || ex[0].PriceKind != "ask" {
		t.Fatalf("the marketable limit: %+v", ex)
	}
	ex = place(market(btc, Sell, 0.2), Price{Last: 45472.06, Bid: 45472.06, Ask: 45472.07}, 14)
	if cents(ex[0].Realized) != -0.15 || cents(a.Balance) != 100013.30 {
		t.Errorf("selling it: %+v, balance %v, want −0.15 and 100,013.30", ex[0], a.Balance)
	}
	// 7. A short 0.3 at the bid, 45,468.00, read at the ask 45,466.87 (+0.34 USD, margin 6,812.73) and
	// covered there.
	place(market(btc, Sell, 0.3), Price{Last: 45468.00, Bid: 45468.00, Ask: 45468.01}, 15)
	if v := a.ValueOf(btc, 45466.87); cents(v.PnL) != 0.34 || cents(v.Margin) != 6812.73 {
		t.Errorf("the 0.3 short: %+v", v)
	}
	ex = place(market(btc, Buy, 0.3), Price{Last: 45466.86, Bid: 45466.86, Ask: 45466.87}, 16)
	if ex[0].Price != 45466.87 || cents(ex[0].Realized) != 0.34 || cents(a.Balance) != 100013.64 {
		t.Errorf("covering it: %+v, balance %v, want +0.34 and TradingView's 100,013.64", ex[0], a.Balance)
	}
}

func TestCryptoTradesAt2x(t *testing.T) {
	a := usdtAccount()
	// 3 BTC is 137,430 USDT: 68,635.27 USD of margin at 2x, within 100,000 (TradingView takes it).
	if _, err := a.PlaceAt(market(btc, Buy, 3), Price{Last: 45810.01}, 1, live); err != nil {
		t.Fatalf("3 BTC at 2x: %v", err)
	}
	if s := a.Summary(func(string, float64) (float64, bool) { return 45810.01, true }); cents(s.Margin) != cents(3*45810.01*0.99884/2) {
		t.Errorf("margin %v", s.Margin)
	}
	// 2 more would hold 114,000 USD of margin.
	_, err := a.PlaceAt(market(btc, Buy, 2), Price{Last: 45810.01}, 2, live)
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "at 2x") {
		t.Errorf("a buy past the available funds: %v", err)
	}
	// A stock is at 1x (StockLeverage) and is in dollars.
	if _, err := a.PlaceAt(market("US:AAPL", Buy, 50), Price{Last: 400}, 3, live); err != nil || a.History[0].Currency != "" || a.History[0].Rate != 0 {
		t.Errorf("a stock: %v %+v", err, a.History[0])
	}
}

func TestNoRateIsNoGuess(t *testing.T) {
	a := Fresh(100000)
	a.Market = TermsOf
	eur := "YAHOO:SAP.DE"
	_, err := a.PlaceAt(market(eur, Buy, 10), Price{Last: 200}, 1, live)
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "EUR to USD") {
		t.Fatalf("an order without a EUR rate: %v", err)
	}
	if _, err := a.PlaceAt(market("CSV:mine", Buy, 1), Price{Last: 10}, 1, live); !errors.Is(err, ErrRejected) {
		t.Errorf("an order on a symbol of no known currency: %v", err)
	}
	a.SetRate("EUR", Rate{Rate: 1.07})
	if _, err := a.PlaceAt(market(eur, Buy, 10), Price{Last: 200}, 2, live); err != nil {
		t.Fatal(err)
	}
	// The rate is gone (a fresh start before the source answered): the close keeps the P&L in euros.
	delete(a.Rates, "EUR")
	ex, err := a.CloseAt(eur, 0, Price{Last: 210}, 3, live)
	if err != nil || ex[0].Currency != "EUR" || ex[0].Rate != 0 || ex[0].Realized != 100 {
		t.Fatalf("a close without a rate: %+v %v", ex, err)
	}
	if a.Balance != 100000 || a.Unconverted["EUR"] != 100 {
		t.Errorf("balance %v, unconverted %v", a.Balance, a.Unconverted)
	}
	s := a.Summary(func(string, float64) (float64, bool) { return 0, false })
	if s.Other["EUR"] != 100 || s.Equity != 100000 {
		t.Errorf("summary %+v", s)
	}
	// A position held without a rate: its P&L is in euros, and not in the equity.
	a.SetRate("EUR", Rate{Rate: 1.07})
	a.PlaceAt(market(eur, Buy, 1), Price{Last: 200}, 4, live)
	delete(a.Rates, "EUR")
	if v := a.ValueOf(eur, 205); v.OK || v.PnLQuote != 5 || v.PnL != 0 {
		t.Errorf("a position without a rate: %+v", v)
	}
	s = a.Summary(func(string, float64) (float64, bool) { return 205, true })
	// The 100 EUR realized without a rate went into the balance when the rate came, at 1.07.
	if s.Other["EUR"] != 5 || s.Unrealized != 0 || a.Balance != 100107 || len(a.Unconverted) != 0 {
		t.Errorf("summary %+v", s)
	}
}

func TestAPositionKeepsItsTerms(t *testing.T) {
	a := usdtAccount()
	a.PlaceAt(market(btc, Buy, 1), Price{Last: 100}, 1, live)
	if p := a.Positions[btc]; p.Currency != "USDT" || p.Leverage != 2 {
		t.Fatalf("the position: %+v", p)
	}
	// A copy without the markets (the page's, read from JSON) knows them from the position.
	c := a.Clone()
	c.Market = nil
	if got := c.TermsFor(btc); got != (Terms{"USDT", 2, 0}) {
		t.Errorf("terms from the position: %+v", got)
	}
}

// A futures contract counts at its multiplier, as TradingView's ticket does (measurements 50.7): one ES at
// 7,105 is a trade value of 355,250 USD and 35,525 of margin at 10x, and a point is 50 USD.
func TestFuturesCountAtTheirPointValue(t *testing.T) {
	a := Fresh(100000)
	a.Market = TermsOf
	es := "CME:ES1!"
	ex, err := a.PlaceAt(market(es, Buy, 1), Price{Last: 7105}, 1, live)
	if err != nil {
		t.Fatal(err)
	}
	if ex[0].PointValue != 50 || a.Positions[es].PointValue != 50 {
		t.Errorf("the fill %+v and the position %+v", ex[0], a.Positions[es])
	}
	if v := a.ValueOf(es, 7107.25); v.PnL != 112.5 || v.Value != 355362.5 || v.Margin != 35536.25 {
		t.Errorf("1 ES up 2.25 points: %+v, want +112.50 USD and 35,536.25 of margin", v)
	}
	if tv, _ := a.InAccount(es, 7105); tv != 355250 {
		t.Errorf("its trade value: %v", tv)
	}
	// 2 more would hold 106,575 USD of margin, past the 100,000.
	if _, err := a.PlaceAt(market(es, Buy, 2), Price{Last: 7105}, 2, live); !errors.Is(err, ErrRejected) {
		t.Errorf("3 ES with 100,000: %v", err)
	}
	ex, err = a.CloseAt(es, 0, Price{Last: 7101.5}, 3, live)
	if err != nil || ex[0].Realized != -175 || a.Balance != 99825 {
		t.Errorf("closing 3.5 points lower: %+v %v, balance %v; want −175", ex, err, a.Balance)
	}
	// A percent commission is of the contract's value: 0.01% of 355,075.
	a.Commission = &Commission{Kind: "percent", Value: 0.01}
	ex, _ = a.PlaceAt(market("CME:MNQ1!", Buy, 1), Price{Last: 27085.25}, 4, live)
	near(t, "MNQ's commission", ex[0].Fee, 27085.25*2*0.0001)
	// A contract whose multiplier isn't known isn't traded at a guess.
	if _, err := a.PlaceAt(market("CME:XYZ1!", Buy, 1), Price{Last: 100}, 5, live); !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "point value") {
		t.Errorf("an unknown contract: %v", err)
	}
}

// An old rate refuses a new position and says how old it is; the buying power is the Available funds at the
// marks, the panel's figure; a reverse must fit what closing leaves.
func TestRateAgeMarksAndReverse(t *testing.T) {
	a := Fresh(100000)
	a.Market = TermsOf
	a.SetRate("USDT", Rate{Rate: 1, Time: 1_000})
	_, err := a.PlaceAt(market(btc, Buy, 1), Price{Last: 100}, 1_000+MaxRateAge+60_000, live)
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "31 min old") {
		t.Errorf("an order on a rate 31 minutes old: %v", err)
	}
	a.SetRate("USDT", Rate{Rate: 1, Time: 2_000_000})
	if _, err := a.PlaceAt(market(btc, Buy, 1000), Price{Last: 100}, 2_000_001, live); err != nil {
		t.Fatal(err)
	}
	// Long 1,000 at 100, 2x: 50,000 of margin at the average. At a mark of 80 the equity is 80,000 and the
	// margin 40,000: 40,000 available, the panel's figure, and 1,100 more (44,000 of margin) can't be bought,
	// though at the average prices there would be 50,000.
	a.Marks = func(string, float64) (float64, bool) { return 80, true }
	if got := a.Available(); got != 40000 {
		t.Errorf("available at the mark: %v", got)
	}
	if _, err := a.PlaceAt(market(btc, Buy, 1100), Price{Last: 80}, 2_000_002, live); !errors.Is(err, ErrRejected) {
		t.Errorf("past the available funds at the marks: %v", err)
	}
	// Short 100 at 100 with 10,000 (5,000 of margin), reversed at 150: closing leaves 5,000, and a long of
	// 100 at 150 needs 7,500.
	b := Fresh(10000)
	b.Market = TermsOf
	b.SetRate("USDT", Rate{Rate: 1})
	if _, err := b.PlaceAt(market(btc, Sell, 100), Price{Last: 100}, 1, live); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ReverseAt(btc, Price{Last: 150}, 2, live); !errors.Is(err, ErrRejected) || len(b.History) != 1 {
		t.Errorf("a reverse past what closing leaves: %v", err)
	}
}

// A position opened before point values and leverage can be closed or reversed, not added to (the owner's
// rule): an old 2 ES at 1x and a point value of 1 takes no third contract. A reverse closes the 2 at their
// old terms and opens 2 at today's, with today's margin; its commission is the two parts', and its history
// entry has the new position's point value.
func TestAnOldPositionIsntAddedTo(t *testing.T) {
	es := "CME:ES1!"
	a := Fresh(100000)
	a.Market = TermsOf
	a.Positions[es] = Position{Qty: 2, Avg: 7000} // as the migration leaves one: 1x, a point value of 1
	if !a.OldTerms(es) {
		t.Fatal("an ES position at a point value of 1 isn't old")
	}
	_, err := a.PlaceAt(market(es, Buy, 1), Price{Last: 7010}, 1, live)
	if !errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "close it first") {
		t.Fatalf("adding to it: %v", err)
	}
	if _, err := a.PlaceAt(Order{Symbol: es, Side: Buy, Type: Limit, Qty: 1, Price: f64(6900)}, Price{Last: 7010}, 1, live); !errors.Is(err, ErrRejected) {
		t.Errorf("a limit that would add to it: %v", err)
	}
	// A sell of 4 crosses it: 2 close at a point value of 1 (+20 at 7,010), 2 open short at 50, whose
	// margin, 70,100 at 10x, fits. A 0.01 % commission is 2 × 7,010 × 0.0001 + 2 × 7,010 × 50 × 0.0001.
	a.Commission = &Commission{Kind: "percent", Value: 0.01}
	ex, err := a.PlaceAt(market(es, Sell, 4), Price{Last: 7010}, 2, live)
	if err != nil {
		t.Fatal(err)
	}
	fee := 2*7010*0.0001 + 2*7010*50*0.0001
	near(t, "the fee of both parts", ex[0].Fee, fee)
	near(t, "the realized", ex[0].Realized, 20-fee)
	if p := a.Positions[es]; p.Qty != -2 || p.PointValue != 50 || p.Leverage != 10 || ex[0].PointValue != 50 {
		t.Errorf("the new short %+v, the fill %+v", p, ex[0])
	}
	if a.OldTerms(es) {
		t.Error("the new short is old")
	}
	// Its margin is today's: 2 more would hold 4 × 7,010 × 50 / 10 = 140,200.
	if _, err := a.PlaceAt(market(es, Sell, 2), Price{Last: 7010}, 3, live); !errors.Is(err, ErrRejected) {
		t.Errorf("past the funds at today's terms: %v", err)
	}
	// A crossing order whose new part doesn't fit is refused: 2 old ES long, then a sell of 6 opens 4 at
	// 50 (140,200 of margin).
	b := Fresh(100000)
	b.Market = TermsOf
	b.Positions[es] = Position{Qty: 2, Avg: 7000}
	if _, err := b.PlaceAt(market(es, Sell, 6), Price{Last: 7010}, 1, live); !errors.Is(err, ErrRejected) || len(b.History) != 0 {
		t.Errorf("a cross past the funds: %v", err)
	}
}

// Raising an order's quantity on an old rate is refused, as placing it would be.
func TestModifyChecksTheRatesAge(t *testing.T) {
	a := Fresh(100000)
	a.Market = TermsOf
	a.SetRate("USDT", Rate{Rate: 1, Time: 1_000})
	mustPlace(t, a, Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(90)}, 100, 2_000)
	id := a.Orders[0].ID
	if err := a.ModifyAt(id, Order{Qty: 2}, 1_000+MaxRateAge+1); !errors.Is(err, ErrRejected) {
		t.Errorf("raising it on a rate past MaxRateAge: %v", err)
	}
	if err := a.ModifyAt(id, Order{Qty: 2}, 2_000); err != nil {
		t.Errorf("raising it on a fresh rate: %v", err)
	}
}

// A working order placed before the upgrade that would add to an old position, when the price reaches it,
// is cancelled rather than filled (it would join at a point value of 1 with no margin checked), with the
// brackets that wait for it, and the history says why. One that crosses the position still fills, split.
func TestAnOldPositionsWorkingOrderIsCancelledWhenReached(t *testing.T) {
	es := "CME:ES1!"
	a := Fresh(100000)
	a.Market = TermsOf
	a.Positions[es] = Position{Qty: 2, Avg: 7000}
	a.Orders = []Order{
		{ID: "b1", Symbol: es, Side: Buy, Type: Limit, Price: f64(6900), Qty: 1, Placed: 1},
		{ID: "b1s", Symbol: es, Side: Sell, Type: Stop, Price: f64(6800), Qty: 1, IsBracket: true, Parent: "b1", Placed: 1},
		{ID: "s1", Symbol: es, Side: Sell, Type: Limit, Price: f64(7100), Qty: 3, Placed: 1},
	}
	before := a.Changes()
	if ex := a.OnPrice(es, 6895, 10, live); len(ex) != 0 {
		t.Fatalf("the buy limit filled: %+v", ex)
	}
	if len(a.Orders) != 1 || a.Orders[0].ID != "s1" || a.Positions[es].Qty != 2 || a.Changes() == before {
		t.Fatalf("after the price reached it: orders %+v, position %+v", a.Orders, a.Positions[es])
	}
	if h := a.History[0]; !h.Cancelled || h.Qty != 1 || !strings.Contains(h.Note, "close it first") || h.Realized != 0 {
		t.Errorf("the history says %+v", h)
	}
	// The sell limit crosses the old 2: they close at a point value of 1 (+200), and 1 opens short at 50.
	ex := a.OnPrice(es, 7100, 11, live)
	if len(ex) != 1 || ex[0].Realized != 200 || ex[0].PointValue != 50 {
		t.Fatalf("the crossing sell: %+v", ex)
	}
	if p := a.Positions[es]; p.Qty != -1 || p.PointValue != 50 {
		t.Errorf("the new short: %+v", p)
	}
}

// A futures contract on an exchange the point values don't cover is unknown, not a share at 1 a point: the
// account refuses it, and its cost has no figure.
func TestFuturesOnAnUnlistedExchangeIsRefused(t *testing.T) {
	a := &Account{Initial: 100000, Balance: 100000, Market: TermsOf}
	_, err := a.PlaceAt(market("CBOE:VX1!", Buy, 1), Price{Last: 20}, 1, live)
	if err == nil || !strings.Contains(err.Error(), "point value") {
		t.Errorf("an order on CBOE:VX1!: %v", err)
	}
	none := func(string, float64) (float64, bool) { return 0, false }
	if c := a.CostOf("CBOE:VX1!", 1, 20, none); c.OK || c.PointValue != UnknownPointValue {
		t.Errorf("its cost %+v", c)
	}
	if c := a.CostOf("CME_MINI:ESZ2026", 1, 5000, none); c.OK || c.PointValue != UnknownPointValue {
		t.Errorf("an unknown CME root's cost %+v", c)
	}
}

// MoneyPerPoint is what a move of 1 is worth for one unit in the account's dollars: ES's 50, MNQ's 2, a
// share's 1, a yen price at the yen's rate; none while the rate hasn't come. A position held from before
// point values doesn't change it: an order's exits are counted on today's terms.
func TestMoneyPerPoint(t *testing.T) {
	a := Fresh(100000)
	a.Market = TermsOf
	for sym, want := range map[string]float64{"CME_MINI:ES1!": 50, "CME_MINI:MNQ1!": 2, "NYMEX:CL1!": 1000, "COMEX:GC1!": 100, "COMEX:SI1!": 5000, "NASDAQ:AAPL": 1} {
		if got, ok := a.MoneyPerPoint(sym); got != want || !ok {
			t.Errorf("%s: %v, %v, want %v", sym, got, ok, want)
		}
	}
	for _, sym := range []string{"FX:USDJPY", "BINANCE:BTCUSDT"} {
		if got, ok := a.MoneyPerPoint(sym); ok {
			t.Errorf("%s without a rate: %v, want none", sym, got)
		}
	}
	a.SetRate("JPY", Rate{Rate: 1.0 / 150})
	a.SetRate("USDT", Rate{Rate: 0.999})
	if got, ok := a.MoneyPerPoint("FX:USDJPY"); !ok || math.Abs(got-1.0/150) > 1e-15 {
		t.Errorf("USDJPY: %v, %v, want 1/150", got, ok)
	}
	if got, ok := a.MoneyPerPoint("BINANCE:BTCUSDT"); !ok || got != 0.999 {
		t.Errorf("BTCUSDT: %v, %v, want 0.999", got, ok)
	}
	a.Positions["CME:ES1!"] = Position{Qty: 1, Avg: 5000} // opened before point values: held at 1
	if got, _ := a.MoneyPerPoint("CME:ES1!"); got != 50 {
		t.Errorf("beside an ES position held at a point value of 1, an order's exits count %v a point, want 50", got)
	}
}
