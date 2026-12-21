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

// What the Strategy Tester's report says, as text made of a run's result. The numbers are the engine's
// (backtest.Stats), written as today's browser tester writes them: a return with its sign and a per cent, a
// number that isn't there as a dash. A column for long or for short trades is the engine's own summary
// (backtest.StatsOf) of that side's trades, so its numbers are made as the first column's are.
//
// The cards, the first rows of the metrics and the list's columns have TradingView's names and order
// (tradingview-ui-measurements.md, 49.13). A number the engine hasn't isn't shown: margin calls, the run-up,
// the commission paid, the excursions. A position still open at the end isn't one of the trades: it is in
// Open PnL and Total PnL, and in the breakdown of profits and losses, which sums to Total PnL.

// noValue stands for a number there isn't.
const noValue = "—"

// tone is the colour of a number.
type tone uint8

const (
	toneNone tone = iota
	toneUp
	toneDown
)

// summaryCard is one of the report's four cards: Value under Label, with Sub after it when it has one.
type summaryCard struct {
	Label, Value, Sub string
	Tone              tone
}

// reportRow is a row of one of the report's tables: a number for all trades, for the long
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

// pct2 is v with two decimals, as TradingView writes every per cent ("56.16", "0.10"), or a dash.
func pct2(v jsonx.F) string {
	if f := float64(v); !math.IsNaN(f) && !math.IsInf(f, 0) {
		return backtest.ToFixed(f, 2)
	}
	return noValue
}

// signedPct is a return with its sign and a per cent ("+1.27%"), or a dash.
func signedPct(v jsonx.F) string {
	s := pct2(v)
	if s == noValue {
		return s
	}
	if float64(v) >= 0 && !strings.HasPrefix(s, "-") {
		s = "+" + s
	}
	return s + "%"
}

// plainPct is a share with a per cent ("75.00%"), or a dash.
func plainPct(v jsonx.F) string {
	if s := pct2(v); s != noValue {
		return s + "%"
	}
	return noValue
}

// drawdownPct is a drawdown as a fall ("-0.55%"), or a dash.
func drawdownPct(v jsonx.F) string {
	if s := pct2(v); s != noValue {
		return "-" + strings.TrimPrefix(s, "-") + "%"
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

// tlDrawdown is the deepest fall of the equity from a peak before it, in money, and that fall as a per cent
// of the peak it fell from: the two are of one fall. The engine's own maxDrawdownPct is the largest fall in
// per cent, which can be another, smaller fall from a lower peak; it has its own row of the metrics.
func tlDrawdown(eq []backtest.Point) (amount, pct float64) {
	peak := math.Inf(-1)
	for _, p := range eq {
		peak = math.Max(peak, p.Value)
		if d := peak - p.Value; d > amount {
			amount, pct = d, 0
			if peak > 0 {
				pct = d / peak * 100
			}
		}
	}
	return amount, pct
}

// tlAvgLoss is the average return of the trades that lost, PnL under zero, as a signed per cent, or a dash
// without one. The engine's avgLossPct has the trades that broke even among the losers.
func tlAvgLoss(trades []backtest.Trade) string {
	n, sum := 0, 0.0
	for _, t := range trades {
		if t.PnL < 0 {
			n++
			sum += t.PnLPct
		}
	}
	if n == 0 {
		return noValue
	}
	return signedPct(jsonx.F(backtest.Round(sum/float64(n), 2)))
}

// tlResult is which way a trade went: 1 for a gain, -1 for a loss, 0 for one that broke even, as TradingView
// counts them.
func tlResult(t backtest.Trade) int {
	switch {
	case t.PnL > 0:
		return 1
	case t.PnL < 0:
		return -1
	}
	return 0
}

// summaryCards is the report's cards, TradingView's four: the total PnL (net profit and the open trade's) in
// money and per cent, the deepest drawdown in money and per cent, the share of the closed trades that won
// with their count, and the profit factor.
func summaryCards(run *strategyRun) []summaryCard {
	if run == nil || run.Result == nil || run.Result.Stats == nil {
		return nil
	}
	st := run.Result.Stats
	won := 0
	for _, t := range run.Result.Trades {
		if t.PnL > 0 {
			won++
		}
	}
	fall, fallPct := tlDrawdown(run.Result.Equity)
	rate := summaryCard{Label: "Profitable trades", Value: plainPct(st.WinRatePct)}
	if st.TotalTrades > 0 {
		rate.Sub = strconv.Itoa(won) + "/" + strconv.Itoa(st.TotalTrades)
	}
	return []summaryCard{
		{Label: "Total PnL", Value: signedMoney(float64(st.TotalPnL)), Sub: signedPct(st.TotalPnLPct), Tone: toneOf(st.TotalPnL)},
		{Label: "Max drawdown", Value: money(backtest.Round(fall, 2)), Sub: plainPct(jsonx.F(backtest.Round(fallPct, 2)))},
		rate,
		{Label: "Profit factor", Value: num(st.ProfitFactor)},
	}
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

// tlShare is amount as a signed share of the run's initial capital in per cent, or a dash without capital.
func tlShare(run *strategyRun, amount float64) string {
	start := backtest.Num(backtest.Prop(backtest.Settings(run.Strategy), "initialCapital"))
	if start <= 0 || math.IsNaN(amount) {
		return noValue
	}
	return signedPct(jsonx.F(backtest.Round(amount/start*100, 2)))
}

// tlHeld is how long the trades were held on average, as TradingView writes it ("494D 19h", "5h 30m"), or a
// dash without any.
func tlHeld(trades []backtest.Trade) string {
	if len(trades) == 0 {
		return noValue
	}
	var sum int64
	for _, t := range trades {
		sum += t.ExitTime - t.EntryTime
	}
	sec := sum / int64(len(trades))
	d, h, m := sec/86400, sec%86400/3600, sec%3600/60
	if d > 0 {
		return strconv.FormatInt(d, 10) + "D " + strconv.FormatInt(h, 10) + "h"
	}
	return strconv.FormatInt(h, 10) + "h " + strconv.FormatInt(m, 10) + "m"
}

// metricRows is the rows of the Metrics table: TradingView's in its order (Commission, which the engine
// doesn't sum, left out, and Open PnL added after Net profit), then the engine's other numbers. The first
// three are shares of the initial capital, as TradingView's are. A position still open at the end isn't one
// of the trades: it is in Open PnL and Total PnL alone.
func metricRows(run *strategyRun) []reportRow {
	if run == nil || run.Result == nil || run.Result.Stats == nil {
		return nil
	}
	row := func(label string, of func(trades []backtest.Trade, st *backtest.Stats, all bool) string) reportRow {
		v := sides(run, of)
		return reportRow{label, v[0], v[1], v[2]}
	}
	byTrades := func(label string, of func(trades []backtest.Trade) string) reportRow {
		return row(label, func(trades []backtest.Trade, _ *backtest.Stats, _ bool) string { return of(trades) })
	}
	count := func(result int) func([]backtest.Trade) string {
		return func(trades []backtest.Trade) string {
			n := 0
			for _, t := range trades {
				if tlResult(t) == result {
					n++
				}
			}
			return strconv.Itoa(n)
		}
	}
	st := run.Result.Stats
	_, fallPct := tlDrawdown(run.Result.Equity)
	return []reportRow{
		{Label: "Total PnL", All: signedPct(st.TotalPnLPct)},
		row("Net profit", func(trades []backtest.Trade, st *backtest.Stats, all bool) string {
			if all {
				return signedPct(st.NetProfitPct) // the closed trades', as made of the equity
			}
			if len(trades) == 0 {
				return noValue
			}
			won, lost := gross(trades)
			return tlShare(run, won-lost)
		}),
		openRow(run, "Open PnL", func(o *backtest.Trade) string { return tlShare(run, o.PnL) }, tlShare(run, float64(st.OpenPnL))),
		{Label: "Max drawdown", All: drawdownPct(jsonx.F(backtest.Round(fallPct, 2)))},
		row("Win rate", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return plainPct(st.WinRatePct) }),
		row("Profit factor", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return num(st.ProfitFactor) }),
		row("Total trades", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return strconv.Itoa(st.TotalTrades) }),
		{Label: "Annualized return (CAGR)", All: signedPct(st.CagrPct)},
		byTrades("Average holding time", tlHeld),
		row("Average win", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return signedPct(st.AvgWinPct) }),
		byTrades("Average loss", tlAvgLoss),

		// The engine's other numbers.
		row("Gross profit", func(trades []backtest.Trade, _ *backtest.Stats, _ bool) string {
			won, _ := gross(trades)
			return money(backtest.Round(won, 2))
		}),
		row("Gross loss", func(trades []backtest.Trade, _ *backtest.Stats, _ bool) string {
			_, lost := gross(trades)
			return money(backtest.Round(lost, 2))
		}),
		row("Average trade", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return signedPct(st.AvgTradePct) }),
		row("Largest winning trade", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return money(float64(st.LargestWin)) }),
		row("Largest losing trade", func(_ []backtest.Trade, st *backtest.Stats, _ bool) string { return money(float64(st.LargestLoss)) }),
		{Label: "Largest relative drawdown", All: drawdownPct(st.MaxDrawdownPct)},
		{Label: "Buy & hold return", All: signedPct(st.BuyHoldPct)},
		{Label: "Sharpe ratio", All: num(st.Sharpe)},
		{Label: "Sortino ratio", All: num(st.Sortino)},
		{Label: "Time in market", All: plainPct(st.ExposurePct)},
		byTrades("Winning trades", count(1)),
		byTrades("Losing trades", count(-1)),
		byTrades("Breakeven trades", count(0)),
		byTrades("Max consecutive wins", func(trades []backtest.Trade) string { return strconv.Itoa(streak(trades, 1)) }),
		byTrades("Max consecutive losses", func(trades []backtest.Trade) string { return strconv.Itoa(streak(trades, -1)) }),
		byTrades("Average bars in trades", func(trades []backtest.Trade) string { return avgBars(trades, 0) }),
		byTrades("Average bars in winning trades", func(trades []backtest.Trade) string { return avgBars(trades, 1) }),
		byTrades("Average bars in losing trades", func(trades []backtest.Trade) string { return avgBars(trades, -1) }),
	}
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

// streak is the longest run of trades in a row that won (result 1), or that lost (-1).
func streak(trades []backtest.Trade, result int) int {
	best, now := 0, 0
	for _, t := range trades {
		if tlResult(t) == result {
			now++
			best = max(best, now)
		} else {
			now = 0
		}
	}
	return best
}

// avgBars is how many bars the trades that won, that lost, or all of them (which: 1, -1, 0) were held
// for on average, or a dash without any.
func avgBars(trades []backtest.Trade, which int) string {
	n, sum := 0, 0
	for _, t := range trades {
		if which == 0 || which == tlResult(t) {
			n++
			sum += t.Bars
		}
	}
	if n == 0 {
		return noValue
	}
	return backtest.NumString(backtest.Round(float64(sum)/float64(n), 2))
}

// tlBar is a row of Profits and losses: what a signal's or a side's trades won and lost, both as amounts
// above zero, and their difference.
type tlBar struct {
	Label        string
	Profit, Loss float64
}

// Net is what the row's trades made.
func (b tlBar) Net() float64 { return backtest.Round(b.Profit-b.Loss, 2) }

// The first row of the breakdown, and the sides' rows.
const (
	tlAllSignals = "All signals"
	tlNoSignal   = "Unnamed" // an entry without a name
	tlBothSides  = "Both sides"
	tlLongs      = "Longs"
	tlShorts     = "Shorts"
)

// tlBreakdown is the rows of Profits and losses: all trades first, then a row for each entry signal in the
// order the signals first traded, or for each side when bySide is set. The position still open at the end
// is one of them here, so that the first row's difference is Total PnL.
func tlBreakdown(r *backtest.Result, bySide bool) []tlBar {
	if r == nil {
		return nil
	}
	out := []tlBar{{Label: tlAllSignals}}
	if bySide {
		out = []tlBar{{Label: tlBothSides}, {Label: tlLongs}, {Label: tlShorts}}
	}
	add := func(b *tlBar, pnl float64) {
		if pnl > 0 {
			b.Profit += pnl
		} else {
			b.Loss -= pnl
		}
	}
	for _, t := range listedTrades(r) {
		add(&out[0], t.PnL)
		k := -1
		if bySide {
			k = 2
			if t.Side == "long" {
				k = 1
			}
		} else {
			name := t.EntryReason
			if name == "" {
				name = tlNoSignal
			}
			for i := 1; i < len(out); i++ {
				if out[i].Label == name {
					k = i
				}
			}
			if k < 0 {
				out, k = append(out, tlBar{Label: name}), len(out)
			}
		}
		add(&out[k], t.PnL)
	}
	return out
}

// tlBins is how many columns the distribution of returns has: fourteen of losses, then fourteen of gains.
const tlBins = 28

// tlDist is the distribution of the closed trades' returns: how many are in each column Step per cent
// wide, the columns from -14 steps to +14 with the returns beyond them in the first and the last; of those
// in the first column of gains, how many broke even (Flat); the top of the count's scale and the step of its
// labels; how many won, lost and broke even, and the winners' and the losers' average return.
type tlDist struct {
	Bins            [tlBins]int
	Flat            int
	Step            float64
	Top, Tick       int
	Won, Lost, Even int
	AvgWin, AvgLoss float64 // NaN without one
}

// tlNice is the smallest of 1, 2, 5 and their tens that is at least v.
func tlNice(v float64) float64 {
	if !(v > 0) || math.IsInf(v, 0) {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range [...]float64{1, 2, 5, 10} {
		if m*p >= v*(1-1e-12) {
			return m * p
		}
	}
	return 10 * p
}

// tlDistribution sorts the trades' returns into the columns.
func tlDistribution(trades []backtest.Trade) tlDist {
	d := tlDist{AvgWin: math.NaN(), AvgLoss: math.NaN()}
	far, won, lost := 0.0, 0.0, 0.0
	for _, t := range trades {
		if v := math.Abs(t.PnLPct); !math.IsNaN(v) && !math.IsInf(v, 0) {
			far = math.Max(far, v)
		}
	}
	d.Step = tlNice(far / (tlBins / 2))
	for _, t := range trades {
		switch {
		case t.PnL > 0:
			d.Won++
			won += t.PnLPct
		case t.PnL < 0:
			d.Lost++
			lost += t.PnLPct
		default:
			d.Even++
			d.Flat++
			d.Bins[tlBins/2]++
			continue
		}
		k := tlBins/2 + int(math.Floor(t.PnLPct/d.Step))
		d.Bins[min(max(k, 0), tlBins-1)]++
	}
	if d.Won > 0 {
		d.AvgWin = won / float64(d.Won)
	}
	if d.Lost > 0 {
		d.AvgLoss = lost / float64(d.Lost)
	}
	most := 0
	for _, n := range d.Bins {
		most = max(most, n)
	}
	d.Tick = max(1, int(tlNice(float64(most)/4)))
	d.Top = max(1, (most+d.Tick-1)/d.Tick) * d.Tick
	return d
}

// tradeColumns is the list of trades' columns, TradingView's.
var tradeColumns = []string{"Trade number", "Status", "Entry date", "Exit date", "Size", "Total PnL", "Total PnL, %"}

// tlOrderColumns is the columns of a trade's orders, TradingView's.
var tlOrderColumns = []string{"Side", "Date", "Signal", "Quantity", "Price", "Size", "Realized PnL"}

// The words of a trade's status.
const (
	statusWin  = "Win"
	statusLoss = "Loss"
	statusOpen = "Open"
)

// tradeOrder is one of a trade's orders, a row of the table under the trade's while it is open in the list:
// what it did ("Buy", "Sell"), when, the signal that sent it, how much it traded (below zero for a sale), at
// what price, what that was worth, and the trade's PnL on the order that closed it.
type tradeOrder struct {
	Time                                      int64
	Side, When, Signal, Qty, Price, Size, PnL string
}

// tradeLine is a trade's row of the list: a cell for each of tradeColumns, the entry's value under the size,
// and its orders, the newest first. A position still open at the end has Open for its status, a dash for its
// exit and its entry alone as an order.
type tradeLine struct {
	Trade  backtest.Trade
	N      int // its number, from 1 for the oldest
	Open   bool
	Long   bool
	Cells  [7]string
	Value  string // the entry's value, under the size
	Orders []tradeOrder
}

// tlDate is the layout of a time in the list: the day as TradingView writes it, with the time of day on an
// intraday interval.
func tlDate(tf string) string {
	if series.IsIntraday(tf) {
		return "Jan 2, 2006 15:04"
	}
	return "Jan 2, 2006"
}

// tradeRow is trade number n's row. Its times are in UTC or in local time, as the chart's are, with the time
// of day on an intraday interval tf.
func tradeRow(t backtest.Trade, n int, open bool, tf string, utc bool) tradeLine {
	layout := tlDate(tf)
	at := func(sec int64) string {
		when := time.Unix(sec, 0)
		if utc {
			when = when.UTC()
		}
		return when.Format(layout)
	}
	long := t.Side == "long"
	in, out := "Sell", "Buy"
	if long {
		in, out = "Buy", "Sell"
	}
	qty := backtest.NumString(backtest.Round(t.Qty, 6))
	signed := func(side string) string {
		if side == "Sell" {
			return "-" + qty
		}
		return qty
	}
	status := statusLoss
	switch {
	case open:
		status = statusOpen
	case t.PnL > 0:
		status = statusWin
	}
	entry := tradeOrder{Time: t.EntryTime, Side: in, When: at(t.EntryTime), Signal: t.EntryReason, Qty: signed(in),
		Price: scale.FormatPrice(t.EntryPrice), Size: money(t.ValueAt(t.EntryPrice))}
	l := tradeLine{Trade: t, N: n, Open: open, Long: long, Value: money(t.ValueAt(t.EntryPrice)),
		Cells:  [7]string{strconv.Itoa(n), status, at(t.EntryTime), at(t.ExitTime), qty, signedMoney(t.PnL), signedFixed(t.PnLPct) + "%"},
		Orders: []tradeOrder{entry}}
	if open {
		l.Cells[3] = noValue
	} else {
		exit := tradeOrder{Time: t.ExitTime, Side: out, When: at(t.ExitTime), Signal: t.ExitReason, Qty: signed(out),
			Price: scale.FormatPrice(t.ExitPrice), Size: money(t.ValueAt(t.ExitPrice)), PnL: signedMoney(t.PnL)}
		l.Orders = []tradeOrder{exit, entry}
	}
	return l
}

// signedFixed is v with two decimals and a plus before a gain.
func signedFixed(v float64) string {
	s := backtest.ToFixed(v, 2)
	if v >= 0 && !strings.HasPrefix(s, "-") {
		return "+" + s
	}
	return s
}
