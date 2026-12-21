package backtest_test

import (
	"math"
	"strconv"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
)

// The tester's money against figures worked out by hand, and against TradingView's own where measurements
// section 49 has them: each side's commission on what that side trades, an open position at the end kept
// out of the trades, and the entries' names as the signals.

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// oneTrade is three daily bars: a signal on the first close, the fill at the second's open (entry), the
// exit's signal on the second close and its fill at the third's open (exit), and that bar closing at last.
func oneTrade(entry, exit, last float64) []series.Candle {
	return []series.Candle{
		day(0, entry, entry, entry, entry),
		day(1, entry, math.Max(entry, exit), math.Min(entry, exit), exit),
		day(2, exit, math.Max(exit, last), math.Min(exit, last), last),
	}
}

// capitalFor is the capital that buys exactly one share at price with a commission of 0.1 %.
func capitalFor(price float64) string { return strconv.FormatFloat(price*1.001, 'f', -1, 64) }

func TestLongCommissionIsOnEachSidesValue(t *testing.T) {
	// 1,001 buys 10 shares at 100 with 1.00 of commission. Sold at 110: 1.10 of commission on 1,100.
	// P&L = 10 × (110 − 100) − 1.00 − 1.10 = 97.90, over the 1,001 put in: 9.78022 %.
	b := oneTrade(100, 110, 90)
	s := obj(t, `{"initialCapital":1001,"feePct":0.1,"slippagePct":0,
		"entryLong":[{"left":"close","op":">=","right":100}],"exitLong":[{"left":"close","op":">=","right":110}]}`)
	r := mustBacktest(t, b, s, backtest.Options{})
	if len(r.Trades) != 1 || r.Open != nil {
		t.Fatalf("trades %+v, open %v", r.Trades, r.Open)
	}
	tr := r.Trades[0]
	near(t, "qty", tr.Qty, 10, 1e-9)
	near(t, "entry", tr.EntryPrice, 100, 0)
	near(t, "exit", tr.ExitPrice, 110, 0)
	near(t, "P&L", tr.PnL, 97.9, 1e-9)
	near(t, "P&L %", tr.PnLPct, 97.9/1001*100, 1e-9)
	near(t, "net profit", float64(r.Stats.NetProfit), 97.9, 0)
	near(t, "equity", r.Equity[len(r.Equity)-1].Value, 1098.9, 1e-9)
}

func TestShortCommissionIsOnEachSidesValue(t *testing.T) {
	// Short 10 at 100 (1.00 of commission), covered at 90: 0.90 of commission on 900, where qty × (2 ×
	// entry − exit) would make it 1.10. P&L = 10 × (100 − 90) − 1.00 − 0.90 = 98.10: 9.80020 % of 1,001.
	b := oneTrade(100, 90, 110)
	s := obj(t, `{"initialCapital":1001,"feePct":0.1,"slippagePct":0,
		"entryShort":[{"left":"close","op":"<=","right":100}],"exitShort":[{"left":"close","op":"<=","right":90}]}`)
	r := mustBacktest(t, b, s, backtest.Options{})
	if len(r.Trades) != 1 || r.Open != nil {
		t.Fatalf("trades %+v, open %v", r.Trades, r.Open)
	}
	tr := r.Trades[0]
	near(t, "qty", tr.Qty, 10, 1e-9)
	near(t, "P&L", tr.PnL, 98.1, 1e-9)
	near(t, "P&L %", tr.PnLPct, 98.1/1001*100, 1e-9)
	near(t, "equity", r.Equity[len(r.Equity)-1].Value, 1099.1, 1e-9)

	// A short that loses: covered at 120, 1.20 of commission. P&L = −200 − 1.00 − 1.20 = −202.20.
	r = mustBacktest(t, oneTrade(100, 120, 90), with(t, s, `{"exitShort":[{"left":"close","op":">=","right":120}]}`), backtest.Options{})
	if len(r.Trades) != 1 {
		t.Fatalf("trades %+v", r.Trades)
	}
	near(t, "losing short's P&L", r.Trades[0].PnL, -202.2, 1e-9)
}

func TestShortMatchesTradingViewsTrade70(t *testing.T) {
	// Measurements 49.3, TradingView's RSI strategy on AAPL 1D with 1 share and 0.1 %: #70 short at 190.98,
	// covered at 224.74, −34.18 USD and −17.88 %. By hand: −33.76 − 0.19098 − 0.22474 = −34.17572, over
	// 190.98 + 0.19098 = 191.17098: −17.877 %.
	b := oneTrade(190.98, 224.74, 224.74)
	s := obj(t, `{"initialCapital":`+capitalFor(190.98)+`,"feePct":0.1,"slippagePct":0,
		"entryShort":[{"left":"close","op":"<=","right":190.98}],"exitShort":[{"left":"close","op":">=","right":224.74}]}`)
	r := mustBacktest(t, b, s, backtest.Options{})
	if len(r.Trades) != 1 {
		t.Fatalf("trades %+v", r.Trades)
	}
	tr := r.Trades[0]
	near(t, "qty", tr.Qty, 1, 1e-12)
	near(t, "P&L", tr.PnL, -34.17572, 1e-9)
	if got := backtest.ToFixed(tr.PnL, 2); got != "-34.18" {
		t.Errorf("P&L %s, TradingView's −34.18", got)
	}
	if got := backtest.ToFixed(tr.PnLPct, 2); got != "-17.88" {
		t.Errorf("P&L %% %s, TradingView's −17.88", got)
	}
}

func TestAnOpenPositionAtTheEndIsNotATrade(t *testing.T) {
	// Long 10 at 100 with 1.00 of commission, the last close 105. Its open P&L is what closing there would
	// make: 10 × 5 − 1.00 − 1.05 = 47.95, 4.79021 % of 1,001. It isn't a trade: no total, no win rate, no
	// averages, a net profit of 0, and a total P&L of 47.95.
	b := oneTrade(100, 103, 105)
	s := obj(t, `{"initialCapital":1001,"feePct":0.1,"slippagePct":0,"entryLong":[{"left":"close","op":">=","right":100}]}`)
	r := mustBacktest(t, b, s, backtest.Options{})
	if len(r.Trades) != 0 || r.Open == nil {
		t.Fatalf("trades %+v, open %v", r.Trades, r.Open)
	}
	o := r.Open
	if o.Side != "long" || o.EntryTime != b[1].Time || o.ExitTime != b[2].Time || o.Bars != 1 || o.EntryReason != "Long" || o.ExitReason != "" {
		t.Errorf("open %+v", o)
	}
	near(t, "open exit price", o.ExitPrice, 105, 0)
	near(t, "open P&L", o.PnL, 47.95, 1e-9)
	near(t, "open P&L %", o.PnLPct, 47.95/1001*100, 1e-9)
	st := r.Stats
	if st.TotalTrades != 0 || !math.IsNaN(float64(st.WinRatePct)) || !math.IsNaN(float64(st.AvgTradePct)) ||
		!math.IsNaN(float64(st.LargestWin)) || !math.IsNaN(float64(st.ProfitFactor)) {
		t.Errorf("an open trade counted: %+v", st)
	}
	near(t, "net profit", float64(st.NetProfit), 0, 0)
	near(t, "open P&L stat", float64(st.OpenPnL), 47.95, 0)
	near(t, "total P&L", float64(st.TotalPnL), 47.95, 0)
	near(t, "total P&L %", float64(st.TotalPnLPct), 4.79, 0)
	near(t, "equity", r.Equity[len(r.Equity)-1].Value, 1048.95, 1e-9)

	// With a closed trade before it: the closed one is the only trade, and Total PnL is both.
	b = append(oneTrade(100, 110, 110), day(3, 110, 110, 100, 100), day(4, 100, 100, 100, 100), day(5, 100, 104, 100, 104))
	s = obj(t, `{"initialCapital":1001,"feePct":0.1,"slippagePct":0,
		"entryLong":[{"left":"close","op":"<=","right":100}],"exitLong":[{"left":"close","op":">=","right":110}]}`)
	r = mustBacktest(t, b, s, backtest.Options{})
	if len(r.Trades) != 1 || r.Open == nil || r.Stats.TotalTrades != 1 {
		t.Fatalf("trades %+v, open %v", r.Trades, r.Open)
	}
	// The first trade: 97.90, as above, leaves 1,098.90. The second buys at 100 with all of it, commission
	// included: qty 1098.9 / 100.1, entry commission qty × 100 × 0.001 and exit commission qty × 104 × 0.001.
	qty := 1098.9 / 100.1
	openPnL := qty*4 - qty*100*0.001 - qty*104*0.001
	near(t, "second qty", r.Open.Qty, qty, 1e-9)
	near(t, "second open P&L", r.Open.PnL, openPnL, 1e-9)
	near(t, "net profit", float64(r.Stats.NetProfit), 97.9, 0)
	near(t, "total P&L", float64(r.Stats.TotalPnL), backtest.Round(97.9+openPnL, 2), 0)
	near(t, "win rate", float64(r.Stats.WinRatePct), 100, 0)
}

func TestAShortOpenAtTheEndMatchesTradingViews(t *testing.T) {
	// Measurements 49.3: TradingView's #74, short 1 share from 307.46, open at the last close 326.57 with
	// 0.1 %: −19.74 USD, −6.42 %. By hand: −19.11 − 0.30746 − 0.32657 = −19.74403, over 307.76746.
	b := oneTrade(307.46, 310, 326.57)
	s := obj(t, `{"initialCapital":`+capitalFor(307.46)+`,"feePct":0.1,"slippagePct":0,"entryShort":[{"left":"close","op":"<=","right":307.46}]}`)
	r := mustBacktest(t, b, s, backtest.Options{})
	if len(r.Trades) != 0 || r.Open == nil {
		t.Fatalf("trades %+v, open %v", r.Trades, r.Open)
	}
	near(t, "open P&L", r.Open.PnL, -19.74403, 1e-9)
	if got := backtest.ToFixed(r.Open.PnL, 2) + " " + backtest.ToFixed(r.Open.PnLPct, 2); got != "-19.74 -6.42" {
		t.Errorf("open trade %s, TradingView's −19.74 and −6.42 %%", got)
	}
}

func TestSignalsAreTheEntriesNames(t *testing.T) {
	// Long, reversed to short, reversed to long: each entry's signal is its name, and the exit a reversal
	// makes is named after the entry that reverses it, as TradingView's list has RsiLE and RsiSE.
	b := flat(100, 100, 90, 90, 110, 110, 110)
	rules := `"entryLong":[{"left":"close","op":">=","right":100}],"entryShort":[{"left":"close","op":"<","right":100}]`
	for _, c := range []struct {
		names      string
		long, shrt string
	}{
		{``, "Long", "Short"},
		{`,"entryLongName":"RsiLE","entryShortName":"RsiSE"`, "RsiLE", "RsiSE"},
	} {
		r := mustBacktest(t, b, obj(t, `{`+noCosts+`,`+rules+c.names+`}`), backtest.Options{})
		if len(r.Trades) != 2 || r.Open == nil {
			t.Fatalf("%s: trades %+v, open %v", c.long, r.Trades, r.Open)
		}
		got := [][2]string{{r.Trades[0].EntryReason, r.Trades[0].ExitReason}, {r.Trades[1].EntryReason, r.Trades[1].ExitReason}, {r.Open.EntryReason, r.Open.ExitReason}}
		want := [][2]string{{c.long, c.shrt}, {c.shrt, c.long}, {c.long, ""}}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: trade %d signals %v, want %v", c.long, i+1, got[i], want[i])
			}
		}
	}
}

func TestTheDefaultsAreTradingViews(t *testing.T) {
	// 100,000 of capital, no commission, no slippage: a long of 100,000 / 100 = 1,000 shares at the open.
	b := oneTrade(100, 110, 90)
	r := mustBacktest(t, b, obj(t, `{"entryLong":[{"left":"close","op":">=","right":100}],"exitLong":[{"left":"close","op":">=","right":110}]}`), backtest.Options{})
	if len(r.Trades) != 1 {
		t.Fatalf("trades %+v", r.Trades)
	}
	near(t, "qty", r.Trades[0].Qty, 1000, 0)
	near(t, "entry", r.Trades[0].EntryPrice, 100, 0)
	near(t, "P&L", r.Trades[0].PnL, 10000, 0)
	if r.Stats.FeesAndSlippage != "0% fee + 0% slippage per side" {
		t.Errorf("%q", r.Stats.FeesAndSlippage)
	}
}

func TestTradesCSVQuotesWhatNeedsIt(t *testing.T) {
	// RFC 4180: a field with a comma, a double quote or a line break is quoted, its quotes doubled.
	trades := []backtest.Trade{{Side: "long", EntryPrice: 1, ExitPrice: 2, Qty: 1, PnL: 1, PnLPct: 100, Bars: 1,
		EntryReason: `Rsi, "LE"`, ExitReason: "Rsi\nSE"}, {Side: "short", EntryReason: "Short", ExitReason: "Open", PointValue: 50}}
	got := backtest.TradesCSV(trades)
	want := "side,entry_time,exit_time,entry_price,exit_price,qty,pnl,pnl_pct,bars,entry_reason,exit_reason,point_value\n" +
		"long,1970-01-01T00:00:00.000Z,1970-01-01T00:00:00.000Z,1,2,1,1.00,100.00,1,\"Rsi, \"\"LE\"\"\",\"Rsi\nSE\",1\n" +
		"short,1970-01-01T00:00:00.000Z,1970-01-01T00:00:00.000Z,0,0,0,0.00,0.00,0,Short,Open,50"
	if got != want {
		t.Errorf("the CSV is\n%s\nwant\n%s", got, want)
	}
}
