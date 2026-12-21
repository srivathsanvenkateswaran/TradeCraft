package backtest_test

import (
	"strings"
	"testing"

	"tradecraft/internal/backtest"
)

// A futures contract's money counts its point value, as TradingView's Strategy Tester counts
// syminfo.pointvalue: a move of 1 in the price of one ES contract is 50 USD, of one CL contract 1,000 USD.
// The percent-of-equity order size is of the contracts' notional, price × point value.

const longAt = `"entryLong":[{"left":"close","op":">","right":0}],"exitLong":[{"left":"close","op":">","right":0}]`

func TestESContractGainingTenPointsMakesFiveHundred(t *testing.T) {
	// 250,000 at 100 % of equity buys one ES at 5,000 (notional 5,000 × 50). Sold at 5,010: 10 points, 500 USD.
	s := obj(t, `{"initialCapital":250000,"feePct":0,"slippagePct":0,`+longAt+`}`)
	r := mustBacktest(t, oneTrade(5000, 5010, 5010), s, backtest.Options{Symbol: "CME_MINI:ES1!", Tf: "1D"})
	if len(r.Trades) != 1 {
		t.Fatalf("trades %+v", r.Trades)
	}
	tr := r.Trades[0]
	near(t, "contracts", tr.Qty, 1, 1e-9)
	near(t, "P&L", tr.PnL, 500, 1e-6)
	near(t, "P&L %", tr.PnLPct, 500.0/250000*100, 1e-9)
	near(t, "point value", tr.PointValue, 50, 0)
	near(t, "net profit", float64(r.Stats.NetProfit), 500, 0)
	near(t, "equity", r.Equity[len(r.Equity)-1].Value, 250500, 1e-6)
	if !strings.Contains(r.Stats.FeesAndSlippage, "50 a point") {
		t.Errorf("the costs line %q doesn't say the point value", r.Stats.FeesAndSlippage)
	}
}

func TestCLContractCountsAThousandAPoint(t *testing.T) {
	// 70,000 buys one CL at 70.00 (notional 70 × 1,000). Short it and cover at 69.50: 0.50 × 1,000 = 500.
	s := obj(t, `{"initialCapital":70000,"feePct":0,"slippagePct":0,
		"entryShort":[{"left":"close","op":">","right":0}],"exitShort":[{"left":"close","op":">","right":0}]}`)
	r := mustBacktest(t, oneTrade(70, 69.5, 69.5), s, backtest.Options{Symbol: "NYMEX:CL1!"})
	if len(r.Trades) != 1 {
		t.Fatalf("trades %+v", r.Trades)
	}
	near(t, "contracts", r.Trades[0].Qty, 1, 1e-9)
	near(t, "P&L", r.Trades[0].PnL, 500, 1e-6)
	near(t, "net profit", float64(r.Stats.NetProfit), 500, 0)
}

func TestPercentOfEquityIsOfTheNotional(t *testing.T) {
	// 50 % of 1,000,000 is 500,000: two ES contracts at 5,000 × 50. Their 10 points are 1,000 USD, and the
	// equity curve marks them at 50 a point: the bar that closes at 4,990 after the entry is −1,000.
	s := obj(t, `{"initialCapital":1000000,"positionPct":50,"feePct":0,"slippagePct":0,`+longAt+`}`)
	b := oneTrade(5000, 5010, 5010)
	b[1].Close, b[1].Low = 4990, 4990
	b[2].Open = 5010
	r := mustBacktest(t, b, s, backtest.Options{Symbol: "CME_MINI:ES1!"})
	if len(r.Trades) != 1 {
		t.Fatalf("trades %+v", r.Trades)
	}
	near(t, "contracts", r.Trades[0].Qty, 2, 1e-9)
	near(t, "P&L", r.Trades[0].PnL, 1000, 1e-6)
	near(t, "equity marked at 4,990", r.Equity[1].Value, 1000000-1000, 1e-6)
	near(t, "max drawdown %", float64(r.Stats.MaxDrawdownPct), 0.1, 1e-9)
}

func TestCommissionIsOfTheNotional(t *testing.T) {
	// 0.1 % of one ES at 5,000 is 250 USD; at 5,010 it is 250.50. 250,250 buys the one contract with its
	// commission. P&L = 500 − 250 − 250.50 = −0.50.
	s := obj(t, `{"initialCapital":250250,"feePct":0.1,"slippagePct":0,`+longAt+`}`)
	r := mustBacktest(t, oneTrade(5000, 5010, 5010), s, backtest.Options{Symbol: "CME_MINI:ES1!"})
	if len(r.Trades) != 1 {
		t.Fatalf("trades %+v", r.Trades)
	}
	near(t, "contracts", r.Trades[0].Qty, 1, 1e-9)
	near(t, "P&L", r.Trades[0].PnL, -0.5, 1e-6)
	near(t, "P&L %", r.Trades[0].PnLPct, -0.5/250250*100, 1e-9)
}

func TestCryptoAndStocksCountOneAPoint(t *testing.T) {
	s := obj(t, `{"initialCapital":1000,"feePct":0.1,"slippagePct":0.05,`+longAt+`}`)
	b := oneTrade(100, 110, 90)
	want := mustBacktest(t, b, s, backtest.Options{})
	for _, sym := range []string{"BINANCE:BTCUSDT", "NASDAQ:AAPL", "FX:EURUSD", "NSE:RELIANCE"} {
		r := mustBacktest(t, b, s, backtest.Options{Symbol: sym})
		got, _ := backtest.Marshal(r)
		exp, _ := backtest.Marshal(want)
		if string(got) != string(exp) {
			t.Errorf("%s: %s\nwant %s", sym, got, exp)
		}
		if r.Trades[0].PointValue != 1 {
			t.Errorf("%s: point value %v", sym, r.Trades[0].PointValue)
		}
	}
}

func TestUnknownContractSaysItCountsOneAPoint(t *testing.T) {
	s := obj(t, `{"initialCapital":1000,"feePct":0,"slippagePct":0,`+longAt+`}`)
	r := mustBacktest(t, oneTrade(100, 110, 110), s, backtest.Options{Symbol: "CME:ZZZ1!"})
	near(t, "P&L", r.Trades[0].PnL, 100, 1e-9)
	if !strings.Contains(r.Stats.FeesAndSlippage, "point value unknown") {
		t.Errorf("the costs line %q doesn't say the point value is unknown", r.Stats.FeesAndSlippage)
	}
}

func TestPointValueInTheTradesJSON(t *testing.T) {
	s := obj(t, `{"initialCapital":250000,"feePct":0,"slippagePct":0,`+longAt+`}`)
	r := mustBacktest(t, oneTrade(5000, 5010, 5010), s, backtest.Options{Symbol: "CME_MINI:ES1!"})
	b, _ := r.Trades[0].MarshalJSON()
	if !strings.Contains(string(b), `"pointValue":50`) {
		t.Errorf("trade JSON %s has no point value", b)
	}
	r = mustBacktest(t, oneTrade(100, 110, 110), s, backtest.Options{Symbol: "NASDAQ:AAPL"})
	if b, _ := r.Trades[0].MarshalJSON(); strings.Contains(string(b), "pointValue") {
		t.Errorf("a share's trade JSON %s has a point value", b)
	}
}

func TestFuturesSizeIsTruncatedToWholeContracts(t *testing.T) {
	// 600,000 at 100 % is 2.4 ES contracts at 5,000 × 50: TradingView truncates it to 2.
	s := obj(t, `{"initialCapital":600000,"feePct":0,"slippagePct":0,`+longAt+`}`)
	r := mustBacktest(t, oneTrade(5000, 5010, 5010), s, backtest.Options{Symbol: "CME_MINI:ES1!"})
	if len(r.Trades) != 1 {
		t.Fatalf("trades %+v", r.Trades)
	}
	near(t, "contracts", r.Trades[0].Qty, 2, 0)
	near(t, "P&L", r.Trades[0].PnL, 1000, 1e-6)
	near(t, "equity", r.Equity[len(r.Equity)-1].Value, 601000, 1e-6)
	if r.Stats.Unfilled != 0 {
		t.Errorf("unfilled %d", r.Stats.Unfilled)
	}

	// 100,000, TradingView's default capital, buys 0.4 of one: no trade, and the run says why.
	r = mustBacktest(t, oneTrade(5000, 5010, 5010), with(t, s, `{"initialCapital":100000}`), backtest.Options{Symbol: "CME_MINI:ES1!"})
	if len(r.Trades) != 0 || r.Open != nil || r.Stats.Unfilled != 2 { // the signal on each of the first two closes
		t.Errorf("trades %+v, open %v, unfilled %d", r.Trades, r.Open, r.Stats.Unfilled)
	}
	if b, _ := backtest.Marshal(r); !strings.Contains(string(b), `"unfilled":2`) {
		t.Errorf("the JSON %s doesn't count the unfilled entry", b)
	}

	// A share keeps its fraction.
	r = mustBacktest(t, oneTrade(5000, 5010, 5010), with(t, s, `{"initialCapital":100000}`), backtest.Options{Symbol: "NASDAQ:AAPL"})
	near(t, "shares", r.Trades[0].Qty, 20, 1e-9)
}

func TestFuturesOnAnUnlistedExchangeSayTheirPointValueIsUnknown(t *testing.T) {
	// CBOE's VX is 1,000 a point, which the table doesn't have: counted as 1, in whole contracts, and said.
	s := obj(t, `{"initialCapital":1000,"feePct":0,"slippagePct":0,`+longAt+`}`)
	r := mustBacktest(t, oneTrade(15.5, 16, 16), s, backtest.Options{Symbol: "CBOE:VX1!"})
	near(t, "contracts", r.Trades[0].Qty, 64, 0)
	if !strings.Contains(r.Stats.FeesAndSlippage, "point value unknown") {
		t.Errorf("the costs line %q", r.Stats.FeesAndSlippage)
	}
}

func TestUnfilledNoteDoesNotCountTrades(t *testing.T) {
	for _, c := range []struct {
		n      int
		traded bool
		pv     float64
		want   string
	}{
		{0, false, 50, ""},
		{49, false, 50, "No entry was filled: one contract (its price × 50) is worth more than the order size. Raise the initial capital or the order size."},
		{3, true, 1000, "Some entries weren't filled: one contract (its price × 1000) was worth more than the order size then. Raise the initial capital or the order size."},
		{1, false, -1, "No entry was filled: one contract is worth more than the order size. Raise the initial capital or the order size."},
	} {
		if got := backtest.UnfilledNote(c.n, c.traded, c.pv); got != c.want {
			t.Errorf("UnfilledNote(%d, %v, %v) = %q, want %q", c.n, c.traded, c.pv, got, c.want)
		}
	}
}
