package shell

import (
	"math"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
)

// What the Strategy Tester's tabs say, as rows of text made of a run's result. The numbers are the
// engine's (backtest.Stats), written as today's browser tester writes them: a return with its sign and a
// per cent, a number that isn't there as a dash. A column for long or for short trades is the engine's own
// summary (backtest.StatsOf) of that side's trades, so its numbers are made as the first column's are.
//
// Which rows TradingView's tabs have wasn't measured (measurements 34.4 names the tabs and their parts);
// these are (P). A row TradingView has and the engine has no number for isn't shown: margin calls, the
// run-up, the contracts held. A position still open at the end isn't one of the trades, as TradingView's
// open trade: it is in Open P&L and Total P&L alone.

// noValue stands for a number there isn't.
const noValue = "—"

// tone is the colour of a number.
type tone uint8

const (
	toneNone tone = iota
	toneUp
	toneDown
)

// metricTile is one of the Metrics tab's key numbers: Value under Label, and Sub under it when it has one.
type metricTile struct {
	Label, Value, Sub string
	Tone              tone
}

// reportRow is a row of Performance analysis or Trades analysis: a number for all trades, for the long
// ones and for the short ones. Long and Short are "" where the number is made of the equity, which has no
// sides.
type reportRow struct {
	Label            string
	All, Long, Short string
}

// num is v as today's browser prints a stat, or a dash.
func num(v jsonx.F) string {
	if f := float64(v); !math.IsNaN(f) && !math.IsInf(f, 0) {
		return backtest.NumString(f)
	}
	return noValue
}

// signedPct is a return with its sign and a per cent ("+1.27%"), or a dash.
func signedPct(v jsonx.F) string {
	s := num(v)
	if s == noValue {
		return s
	}
	if float64(v) >= 0 {
		s = "+" + s
	}
	return s + "%"
}

// plainPct is a share with a per cent ("75%"), or a dash.
func plainPct(v jsonx.F) string {
	if s := num(v); s != noValue {
		return s + "%"
	}
	return noValue
}

// drawdownPct is a drawdown as a fall ("-0.55%"), or a dash.
func drawdownPct(v jsonx.F) string {
	if s := num(v); s != noValue {
		return "-" + s + "%"
	}
	return noValue
}

// money is an amount of the account's currency with two decimals and commas ("1,234.50"), or a dash.
func money(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return noValue
	}
	s := strconv.FormatFloat(math.Abs(v), 'f', 2, 64)
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	if v < 0 && s != "0.00" {
		b.WriteByte('-')
	}
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String() + "." + frac
}

// signedMoney is money with a plus before a gain.
func signedMoney(v float64) string {
	if s := money(v); v >= 0 && s != noValue {
		return "+" + s
	} else {
		return s
	}
}

// toneOf is the colour of a number by its sign.
func toneOf(v jsonx.F) tone {
	switch f := float64(v); {
	case math.IsNaN(f):
		return toneNone
	case f < 0:
		return toneDown
	}
	return toneUp
}

// textTone is the colour of a number as it is written: a plus is up, a minus down.
func textTone(s string) tone {
	switch {
	case strings.HasPrefix(s, "+"):
		return toneUp
	case strings.HasPrefix(s, "-"):
		return toneDown
	}
	return toneNone
}

// metricTiles is the Metrics tab's key numbers (P: 34.4 names the tab, not what it holds).
func metricTiles(run *strategyRun) []metricTile {
	if run == nil || run.Result == nil || run.Result.Stats == nil {
		return nil
	}
	st := run.Result.Stats
	tiles := []metricTile{
		{Label: "Net profit", Value: signedPct(st.NetProfitPct), Sub: signedMoney(float64(st.NetProfit)), Tone: toneOf(st.NetProfitPct)},
		{Label: "Max drawdown", Value: drawdownPct(st.MaxDrawdownPct), Tone: toneDown},
		{Label: "Total trades", Value: strconv.Itoa(st.TotalTrades)},
		{Label: "Percent profitable", Value: plainPct(st.WinRatePct)},
		{Label: "Profit factor", Value: num(st.ProfitFactor)},
		{Label: "Sharpe ratio", Value: num(st.Sharpe)},
		{Label: "Sortino ratio", Value: num(st.Sortino)},
		{Label: "Buy & hold return", Value: signedPct(st.BuyHoldPct), Tone: toneOf(st.BuyHoldPct)},
		{Label: "CAGR", Value: signedPct(st.CagrPct), Tone: toneOf(st.CagrPct)},
		{Label: "Avg trade", Value: signedPct(st.AvgTradePct), Tone: toneOf(st.AvgTradePct)},
		{Label: "Time in market", Value: plainPct(st.ExposurePct)},
	}
	if run.Result.Open != nil {
		// After Net profit, as TradingView's Total PnL is net profit and the open P&L.
		open := metricTile{Label: "Open P&L", Value: signedMoney(float64(st.OpenPnL)), Sub: "Total " + signedPct(st.TotalPnLPct), Tone: toneOf(st.OpenPnL)}
		tiles = append(tiles[:1], append([]metricTile{open}, tiles[1:]...)...)
	}
	return tiles
}

// sideOf is the run's trades of a side, "" for all.
func sideOf(trades []backtest.Trade, side string) []backtest.Trade {
	if side == "" {
		return trades
	}
	var out []backtest.Trade
	for _, t := range trades {
		if t.Side == side {
			out = append(out, t)
		}
	}
	return out
}

// sides is a row's three numbers: of all trades, of the long ones and of the short ones.
func sides(run *strategyRun, of func(trades []backtest.Trade, st *backtest.Stats, all bool) string) (out [3]string) {
	set := backtest.Settings(run.Strategy)
	for i, side := range []string{"", "long", "short"} {
		trades := sideOf(run.Result.Trades, side)
		st := run.Result.Stats
		if side != "" {
			st = backtest.StatsOf(run.Bars, trades, nil, set)
		}
		out[i] = of(trades, st, side == "")
	}
	return out
}

// gross is the trades' gains and their losses, both as amounts above zero.
func gross(trades []backtest.Trade) (won, lost float64) {
	for _, t := range trades {
		if t.PnL > 0 {
			won += t.PnL
		} else {
			lost -= t.PnL
		}
	}
	return won, lost
}

// performanceRows is the Performance analysis tab's rows (P).
func performanceRows(run *strategyRun) []reportRow {
	if run == nil || run.Result == nil || run.Result.Stats == nil {
		return nil
	}
	row := func(label string, of func(trades []backtest.Trade, st *backtest.Stats, all bool) string) reportRow {
		v := sides(run, of)
		return reportRow{label, v[0], v[1], v[2]}
	}
	st := run.Result.Stats
	rows := []reportRow{
		row("Net profit", func(trades []backtest.Trade, st *backtest.Stats, all bool) string {
			if all {
				return signedMoney(float64(st.NetProfit)) // the closed trades', as made of the equity
			}
			won, lost := gross(trades)
			return signedMoney(backtest.Round(won-lost, 2))
		}),
		openRow(run, "Open P&L", func(o *backtest.Trade) string { return signedMoney(backtest.Round(o.PnL, 2)) },
			signedMoney(float64(st.OpenPnL))),
		openRow(run, "Total P&L", func(o *backtest.Trade) string { return "" }, signedMoney(float64(st.TotalPnL))),
		row("Gross profit", func(trades []backtest.Trade, _ *backtest.Stats, _ bool) string {
			won, _ := gross(trades)
			return money(backtest.Round(won, 2))
		}),
		row("Gross loss", func(trades []backtest.Trade, _ *backtest.Stats, _ bool) string {
			_, lost := gross(trades)
			return money(backtest.Round(lost, 2))
		}),
		row("Profit factor", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return num(st.ProfitFactor) }),
		row("Total trades", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return strconv.Itoa(st.TotalTrades) }),
		row("Percent profitable", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return plainPct(st.WinRatePct) }),
		row("Avg trade", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return signedPct(st.AvgTradePct) }),
		row("Avg winning trade", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return signedPct(st.AvgWinPct) }),
		row("Avg losing trade", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return signedPct(st.AvgLossPct) }),
		row("Largest winning trade", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return money(float64(st.LargestWin)) }),
		row("Largest losing trade", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return money(float64(st.LargestLoss)) }),
		{Label: "Buy & hold return", All: signedPct(st.BuyHoldPct)},
		{Label: "CAGR", All: signedPct(st.CagrPct)},
		{Label: "Max drawdown", All: drawdownPct(st.MaxDrawdownPct)},
		{Label: "Sharpe ratio", All: num(st.Sharpe)},
		{Label: "Sortino ratio", All: num(st.Sortino)},
		{Label: "Time in market", All: plainPct(st.ExposurePct)},
	}
	return rows
}

// openRow is a row of the open trade's: all on the All column, and of on the side's column of the open trade,
// a dash on the other side's; a dash everywhere without an open trade.
func openRow(run *strategyRun, label string, of func(o *backtest.Trade) string, all string) reportRow {
	o := run.Result.Open
	if o == nil {
		return reportRow{Label: label, All: noValue, Long: noValue, Short: noValue}
	}
	r := reportRow{Label: label, All: all, Long: noValue, Short: noValue}
	v := of(o)
	if v == "" {
		r.Long, r.Short = "", ""
	} else if o.Side == "long" {
		r.Long = v
	} else {
		r.Short = v
	}
	return r
}

// streak is the longest run of trades in a row that won, or that didn't.
func streak(trades []backtest.Trade, won bool) int {
	best, now := 0, 0
	for _, t := range trades {
		if (t.PnL > 0) == won {
			now++
			best = max(best, now)
		} else {
			now = 0
		}
	}
	return best
}

// avgBars is how many bars the trades that won, that didn't, or all of them (which: 1, -1, 0) were held
// for on average, or a dash without any.
func avgBars(trades []backtest.Trade, which int) string {
	n, sum := 0, 0
	for _, t := range trades {
		if which == 0 || (which > 0) == (t.PnL > 0) {
			n++
			sum += t.Bars
		}
	}
	if n == 0 {
		return noValue
	}
	return backtest.NumString(backtest.Round(float64(sum)/float64(n), 2))
}

// tradesAnalysisRows is the Trades analysis tab's rows (P): the counts, the streaks and the time held.
func tradesAnalysisRows(run *strategyRun) []reportRow {
	if run == nil || run.Result == nil || run.Result.Stats == nil {
		return nil
	}
	row := func(label string, of func(trades []backtest.Trade) string) reportRow {
		v := sides(run, func(trades []backtest.Trade, _ *backtest.Stats, _ bool) string { return of(trades) })
		return reportRow{label, v[0], v[1], v[2]}
	}
	count := func(won bool) func([]backtest.Trade) string {
		return func(trades []backtest.Trade) string {
			n := 0
			for _, t := range trades {
				if (t.PnL > 0) == won {
					n++
				}
			}
			return strconv.Itoa(n)
		}
	}
	return []reportRow{
		row("Total trades", func(trades []backtest.Trade) string { return strconv.Itoa(len(trades)) }),
		row("Winning trades", count(true)),
		row("Losing trades", count(false)),
		row("Max consecutive wins", func(trades []backtest.Trade) string { return strconv.Itoa(streak(trades, true)) }),
		row("Max consecutive losses", func(trades []backtest.Trade) string { return strconv.Itoa(streak(trades, false)) }),
		row("Avg bars in trades", func(trades []backtest.Trade) string { return avgBars(trades, 0) }),
		row("Avg bars in winning trades", func(trades []backtest.Trade) string { return avgBars(trades, 1) }),
		row("Avg bars in losing trades", func(trades []backtest.Trade) string { return avgBars(trades, -1) }),
	}
}

// pnlBin is a column of the distribution of the trades' returns: how many are from From up to To per cent.
type pnlBin struct {
	From, To float64
	Count    int
}

// pnlBins sorts the trades' returns into at most 24 columns as wide as the smallest of 0.5, 1, 2, 5 and
// their tens that needs no more, from the column of the worst trade to that of the best.
func pnlBins(trades []backtest.Trade) []pnlBin {
	if len(trades) == 0 {
		return nil
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, t := range trades {
		lo, hi = math.Min(lo, t.PnLPct), math.Max(hi, t.PnLPct)
	}
	if math.IsNaN(lo) || math.IsInf(lo, 0) || math.IsInf(hi, 0) {
		return nil
	}
	width, steps := 0.5, []float64{2, 2, 2.5}
	for k := 0; math.Floor(hi/width)-math.Floor(lo/width)+1 > 24 && k < 60; k++ {
		width *= steps[k%3]
	}
	first := math.Floor(lo / width)
	bins := make([]pnlBin, int(math.Floor(hi/width)-first)+1)
	for i := range bins {
		bins[i].From = (first + float64(i)) * width
		bins[i].To = bins[i].From + width
	}
	for _, t := range trades {
		k := min(max(int(math.Floor(t.PnLPct/width)-first), 0), len(bins)-1)
		bins[k].Count++
	}
	return bins
}

// tradeColumns is the List of trades' columns: TradingView's, less the run-up, the drawdown and the
// cumulative P&L, which today's tester doesn't show, and with the bars the trade was held (P).
var tradeColumns = []string{"Trade #", "Type", "Date and time", "Signal", "Price", "Qty", "Net P&L", "Bars"}

// tradeCells is trade number n's two lines, as TradingView has them: the exit over the entry, each with a
// cell for each of tradeColumns. The number and the bars are on the exit's line alone, and are drawn across
// both; the P&L is in money on the exit's line and in per cent on the entry's. Its times are in UTC or in
// local time, as the chart's are, with the time of day on an intraday interval tf.
func tradeCells(t backtest.Trade, n int, tf string, utc bool) [2][]string {
	layout := "2006-01-02"
	if series.IsIntraday(tf) {
		layout = "2006-01-02 15:04"
	}
	at := func(sec int64) string {
		when := time.Unix(sec, 0)
		if utc {
			when = when.UTC()
		}
		return when.Format(layout)
	}
	side := "short"
	if t.Side == "long" {
		side = "long"
	}
	qty := backtest.NumString(backtest.Round(t.Qty, 6))
	return [2][]string{
		{strconv.Itoa(n), "Exit " + side, at(t.ExitTime), t.ExitReason, scale.FormatPrice(t.ExitPrice), qty, signedMoney(t.PnL), strconv.Itoa(t.Bars)},
		{"", "Entry " + side, at(t.EntryTime), t.EntryReason, scale.FormatPrice(t.EntryPrice), qty, backtest.ToFixed(t.PnLPct, 2) + "%", ""},
	}
}
