package shell

import (
	"context"
	"encoding/json"
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/backtest"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// fakeFiles is a shell.Files that keeps what was saved and opens what it was given.
type fakeFiles struct {
	mu    sync.Mutex
	saved map[string][]byte
	names []string
	open  func(exts []string) (string, []byte, error)
}

func (f *fakeFiles) Open(_ context.Context, exts []string) (string, []byte, error) {
	return f.open(exts)
}

func (f *fakeFiles) Save(_ context.Context, name string, data []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saved == nil {
		f.saved = map[string][]byte{}
	}
	f.saved[name] = slices.Clone(data)
	f.names = append(f.names, name)
	return "Downloads/" + name, nil
}

func (f *fakeFiles) last() (string, []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.names) == 0 {
		return "", nil
	}
	n := f.names[len(f.names)-1]
	return n, f.saved[n]
}

// testerShell is a shell with EMA cross (9/21) on 400 bars, its report there and the Strategy Tester open.
func testerShell(t *testing.T, setup func(*fakeData, *Config)) *testShell {
	t.Helper()
	ts := strategyShell(t, strategyPane("EMA cross (9/21)", exampleJSON(t, "EMA cross (9/21)")), func(f *fakeData, c *Config) {
		f.bars = wavyBars(400, testStart.Add(-30*time.Minute))
		if setup != nil {
			setup(f, c)
		}
	})
	ts.openBottom(testerTabID)
	ts.w.Frame()
	ts.w.Frame()
	return ts
}

// texts is the window's texts, joined.
func texts(ts *testShell) string {
	var b strings.Builder
	for _, x := range ts.w.Texts() {
		b.WriteString(x.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

// Adding a strategy from the Indicators dialog opens the bottom panel on the Strategy Tester, on its overview,
// with the head's switch to the list of trades at the left and the quant checks at the right.
func TestTheTesterOpensWithAStrategy(t *testing.T) {
	ts := openStrategyPicker(t)
	if ts.bottomOpen() != "" {
		t.Fatal("the bottom panel is open before a strategy was added")
	}
	clickText(t, ts, "EMA cross (9/21)")
	ts.picker.dialog.Close(&ts.host)
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	if ts.bottomOpen() != testerTabID || ts.regions.panel.Empty() {
		t.Fatalf("the bottom panel is on %q at %v", ts.bottomOpen(), ts.regions.panel)
	}
	if _, ok := ts.w.FindButton("Strategy Tester"); !ok {
		t.Error("the strip has no Strategy Tester tab")
	}
	want := []string{"Overview", "List of trades", "Quant checks"}
	if !slices.Equal(testerViews, want) {
		t.Errorf("the switch has %q, want %q", testerViews, want)
	}
	x := 0
	for _, name := range want {
		r, ok := ts.w.FindButton(name)
		if !ok || !r.In(ts.regions.panel) || r.Min.X <= x {
			t.Fatalf("the choice %q is at %v (found %v), after x %d in the panel %v", name, r, ok, x, ts.regions.panel)
		}
		x = r.Min.X
	}
	if ts.tester.view != viewReport {
		t.Errorf("the tester opened on view %d", ts.tester.view)
	}
}

// The report is the active chart's strategy's: its head has the strategy's menu, the settings button and the
// range the run covers, and the chart's card Buy & hold. Another chart made active shows its own, and one without a strategy
// takes the tab out of the strip.
func TestTheTesterShowsTheChartsOneStrategy(t *testing.T) {
	bars := wavyBars(400, testStart.Add(-30*time.Minute))
	pane := func(symbol, ind string) string {
		return `{"symbol":"` + symbol + `","tf":"1h","indicators":[` + ind + `]}`
	}
	one := `{"uid":"s1","id":"strategy:EMA cross (9/21)","params":` + exampleJSON(t, "EMA cross (9/21)") + `}`
	two := `{"uid":"s2","id":"strategy:Supertrend follow","params":` + exampleJSON(t, "Supertrend follow") + `}`
	ts := strategyShell(t, `{"layout":"3v","panes":[`+pane("A:ONE", one)+`,`+pane("B:TWO", two)+`,`+pane("C:THREE", "")+`],"active":0,"settings":{"volume":false}}`, withBars(bars))
	ts.openBottom(testerTabID)
	ts.w.Frame()
	ts.w.Frame()
	head := ts.testerHead()
	if head.name != "EMA cross (9/21)" || !slices.Contains(head.menu, "EMA cross (9/21)") || head.menu[0] != "EMA cross (9/21)" {
		t.Fatalf("the head is %+v", head)
	}
	from, to := time.Unix(bars[0].Time, 0), time.Unix(bars[399].Time, 0) // the chart's zone: local here
	if want := from.Format("Jan 2, 2006") + " — " + to.Format("Jan 2, 2006"); head.span != want {
		t.Errorf("the head's range is %q, want %q", head.span, want)
	}
	for _, name := range []string{"Buy & hold", "EMA cross (9/21)"} {
		if _, ok := ts.w.Find(name); !ok {
			t.Errorf("%q isn't on the report", name)
		}
	}
	if _, ok := ts.w.FindButton("Strategy settings"); !ok {
		t.Error("the head has no settings button")
	}
	// The menu lists the chart's strategy first, then the others there are (P): picking one puts it on the
	// chart in the first one's place.
	if !slices.Contains(head.menu, "Bollinger breakout") {
		t.Errorf("the strategy menu has %q", head.menu)
	}
	// The second chart active: its strategy's report.
	ts.activate(ts.slots[1])
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.testerHead().name; got != "Supertrend follow" {
		t.Errorf("with the second chart active the report is %q's", got)
	}
	if ts.testerRun() != ts.slots[1].strat.run || ts.testerRun() == nil {
		t.Error("the report isn't the second chart's run")
	}
	// The third has none: no tab, no panel; back on the first, the panel is back.
	ts.activate(ts.slots[2])
	ts.w.Frame()
	if _, ok := ts.w.FindButton("Strategy Tester"); ok || !ts.regions.panel.Empty() {
		t.Error("a chart without a strategy has the Strategy Tester")
	}
	ts.activate(ts.slots[0])
	ts.w.Frame()
	ts.w.Frame()
	if ts.bottomOpen() != testerTabID || ts.testerHead().name != "EMA cross (9/21)" {
		t.Errorf("back on the first chart the panel is on %q", ts.bottomOpen())
	}
}

// statsFixture is a report with known numbers.
func statsFixture() *strategyRun {
	f := func(v float64) jsonx.F { return jsonx.F(v) }
	trades := []backtest.Trade{
		{Side: "long", EntryTime: 1000, ExitTime: 5000, EntryPrice: 100, ExitPrice: 110, Qty: 10, PnL: 100, PnLPct: 10, Bars: 4, ExitReason: "Exit long"},
		{Side: "long", EntryTime: 6000, ExitTime: 8000, EntryPrice: 110, ExitPrice: 104.5, Qty: 10, PnL: -55, PnLPct: -5, Bars: 2, ExitReason: "Stop loss"},
		{Side: "short", EntryTime: 9000, ExitTime: 12000, EntryPrice: 104, ExitPrice: 98.8, Qty: 10, PnL: 52, PnLPct: 5, Bars: 3, ExitReason: "Exit short"},
		{Side: "long", EntryTime: 13000, ExitTime: 15000, EntryPrice: 99, ExitPrice: 102, Qty: 10, PnL: 30, PnLPct: 3, Bars: 2, ExitReason: "Exit long"},
	}
	bars := make([]series.Candle, 20)
	for i := range bars {
		bars[i] = series.Candle{Time: int64(1000 * i), Open: 100, High: 101, Low: 99, Close: 100 + float64(i)}
	}
	return &strategyRun{Name: "Fixture", Symbol: "A:ONE", Tf: "1h", Bars: bars, Strategy: backtest.NewObject(),
		Result: &backtest.Result{Trades: trades, Stats: &backtest.Stats{
			NetProfit: f(127), NetProfitPct: f(1.27), TotalPnL: f(127), TotalPnLPct: f(1.27), BuyHoldPct: f(19), CagrPct: f(-3.5), TotalTrades: 4, WinRatePct: f(75),
			ProfitFactor: f(3.31), MaxDrawdownPct: f(0.55), AvgTradePct: f(3.26), AvgWinPct: f(6.01), AvgLossPct: f(-5),
			LargestWin: f(100), LargestLoss: f(-55), Sharpe: f(1.42), Sortino: jsonx.F(math.NaN()), ExposurePct: f(55),
			FeesAndSlippage: "0.1% fee + 0.05% slippage per side", Fills: "next bar's open"}}}
}

// rowsByLabel is rows by their labels.
func rowsByLabel(rows []reportRow) map[string]reportRow {
	out := map[string]reportRow{}
	for _, r := range rows {
		out[r.Label] = r
	}
	return out
}

// The report's cards are TradingView's four: the total PnL in money and per cent, the deepest drawdown in
// money and per cent, the share of profitable trades with their count, and the profit factor.
func TestTheCards(t *testing.T) {
	run := statsFixture()
	run.Result.Equity = []backtest.Point{{Time: 0, Value: 100000}, {Time: 1000, Value: 100100}, {Time: 2000, Value: 99550}, {Time: 3000, Value: 100127}}
	got := summaryCards(run)
	want := []summaryCard{
		{Label: "Total PnL", Value: "+127.00", Sub: "+1.27%", Tone: toneUp},
		{Label: "Max drawdown", Value: "550.00", Sub: "0.55%"},
		{Label: "Profitable trades", Value: "75.00%", Sub: "3/4"},
		{Label: "Profit factor", Value: "3.31"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("the cards are\n%+v\nwant\n%+v", got, want)
	}
	if summaryCards(&strategyRun{}) != nil {
		t.Error("a run without a result has cards")
	}
	// The drawdown's per cent is of the fall its money is of. Here the deepest fall in money is 3,000 from
	// 200,000, 1.5 %, and the deepest in per cent 2,000 from 100,000, which the engine's number is: the card
	// has the first with its own per cent, and so has the metrics' row; the engine's is in a row of its own.
	run.Result.Equity = []backtest.Point{{Value: 100000}, {Value: 98000}, {Value: 200000}, {Value: 197000}}
	run.Result.Stats.MaxDrawdownPct = 2
	if c := summaryCards(run)[1]; c.Value != "3,000.00" || c.Sub != "1.50%" {
		t.Errorf("the drawdown's card is %+v, want 3,000.00 and 1.50%%", c)
	}
	rowsAre(t, metricRows(run), map[string][3]string{
		"Max drawdown":              {"-1.50%", "", ""},
		"Largest relative drawdown": {"-2.00%", "", ""},
	})
}

// A trade that broke even is neither a winner nor a loser, in the metrics as in the ring and the columns: it
// has a row of its own, it ends a streak of either, and it isn't in the average loss.
func TestBreakevensAreCountedOneWay(t *testing.T) {
	run := statsFixture()
	run.Result.Trades = append(run.Result.Trades,
		backtest.Trade{Side: "long", EntryTime: 16000, ExitTime: 17000, PnL: 0, PnLPct: 0, Bars: 1},
		backtest.Trade{Side: "long", EntryTime: 17000, ExitTime: 18000, PnL: -10, PnLPct: -1, Bars: 1},
		backtest.Trade{Side: "long", EntryTime: 18000, ExitTime: 19000, PnL: 0, PnLPct: 0, Bars: 3})
	rowsAre(t, metricRows(run), map[string][3]string{
		"Winning trades":                {"3", "2", "1"},
		"Losing trades":                 {"2", "2", "0"},
		"Breakeven trades":              {"2", "2", "0"},
		"Average loss":                  {"-3.00%", "-3.00%", "—"},
		"Max consecutive losses":        {"1", "1", "0"},
		"Average bars in losing trades": {"1.5", "1.5", "—"},
	})
	d := tlDistribution(run.Result.Trades)
	if d.Won != 3 || d.Lost != 2 || d.Even != 2 || d.Flat != 2 || d.Bins[tlBins/2] != 2 || d.AvgLoss != -3 {
		t.Errorf("the distribution is %+v", d)
	}
}

// rowsAre checks rows against want, by their labels.
func rowsAre(t *testing.T, rows []reportRow, want map[string][3]string) {
	t.Helper()
	by := rowsByLabel(rows)
	for label, w := range want {
		r, ok := by[label]
		if !ok {
			t.Errorf("there is no row %q", label)
			continue
		}
		if got := [3]string{r.All, r.Long, r.Short}; got != w {
			t.Errorf("%s is %q, want %q", label, got, w)
		}
	}
}

// tlMetricNames is the Metrics table's rows: TradingView's eleven in its order, with Open PnL in Commission's
// place after Net profit, then the engine's other numbers.
var tlMetricNames = []string{"Total PnL", "Net profit", "Open PnL", "Max drawdown", "Win rate", "Profit factor", "Total trades",
	"Annualized return (CAGR)", "Average holding time", "Average win", "Average loss",
	"Gross profit", "Gross loss", "Average trade", "Largest winning trade", "Largest losing trade", "Largest relative drawdown", "Buy & hold return", "Sharpe ratio",
	"Sortino ratio", "Time in market", "Winning trades", "Losing trades", "Breakeven trades", "Max consecutive wins", "Max consecutive losses",
	"Average bars in trades", "Average bars in winning trades", "Average bars in losing trades"}

// The Metrics table has a column for all trades, for long ones and for short ones where a row is made of
// trades, and only the first where it is made of the equity. Its PnL rows are shares of the initial capital.
func TestTheMetricRows(t *testing.T) {
	run := statsFixture()
	run.Strategy.Set("initialCapital", 10000)
	rows := metricRows(run)
	var labels []string
	for _, r := range rows {
		labels = append(labels, r.Label)
	}
	if !slices.Equal(labels, tlMetricNames) {
		t.Fatalf("the metrics are %q, want %q", labels, tlMetricNames)
	}
	rowsAre(t, rows, map[string][3]string{
		"Total PnL":                      {"+1.27%", "", ""},
		"Net profit":                     {"+1.27%", "+0.75%", "+0.52%"},
		"Open PnL":                       {"—", "—", "—"},
		"Max drawdown":                   {"-0.00%", "", ""}, // the fixture has no equity
		"Win rate":                       {"75.00%", "66.67%", "100.00%"},
		"Profit factor":                  {"3.31", "2.36", "—"}, // a side without a loss has no factor
		"Total trades":                   {"4", "3", "1"},
		"Annualized return (CAGR)":       {"-3.50%", "", ""},
		"Average holding time":           {"0h 45m", "0h 44m", "0h 50m"},
		"Average win":                    {"+6.01%", "+6.50%", "+5.00%"},
		"Average loss":                   {"-5.00%", "-5.00%", "—"},
		"Gross profit":                   {"182.00", "130.00", "52.00"},
		"Gross loss":                     {"55.00", "55.00", "0.00"},
		"Average trade":                  {"+3.26%", "+2.67%", "+5.00%"},
		"Largest winning trade":          {"100.00", "100.00", "52.00"},
		"Largest losing trade":           {"-55.00", "-55.00", "—"},
		"Largest relative drawdown":      {"-0.55%", "", ""},
		"Sharpe ratio":                   {"1.42", "", ""},
		"Sortino ratio":                  {"—", "", ""},
		"Buy & hold return":              {"+19.00%", "", ""},
		"Time in market":                 {"55.00%", "", ""},
		"Winning trades":                 {"3", "2", "1"},
		"Losing trades":                  {"1", "1", "0"},
		"Breakeven trades":               {"0", "0", "0"},
		"Max consecutive wins":           {"2", "1", "1"},
		"Max consecutive losses":         {"1", "1", "0"},
		"Average bars in trades":         {"2.75", "2.67", "3"},
		"Average bars in winning trades": {"3", "3", "3"},
		"Average bars in losing trades":  {"2", "2", "—"},
	})
	// A holding time of days is written in days and hours.
	if got := tlHeld([]backtest.Trade{{EntryTime: 0, ExitTime: 494*86400 + 19*3600 + 1200}}); got != "494D 19h" {
		t.Errorf("a trade held for 494 days and 19 hours reads %q", got)
	}
}

// A position open at the end: the Total PnL card and row have net profit and the open PnL, Open PnL is on its
// side's column, the breakdown counts it under its entry's signal, and in the list it is the newest row with
// Open for its status, a dash for its exit and its entry as its one order; the counts stay the closed trades'.
func TestAnOpenTradeInTheReport(t *testing.T) {
	run := statsFixture()
	run.Strategy.Set("initialCapital", 10000)
	run.Result.Open = &backtest.Trade{Side: "short", EntryTime: 16000, ExitTime: 19000, EntryPrice: 102, ExitPrice: 104, Qty: 10, PnL: -20.2, PnLPct: -1.98, Bars: 3, EntryReason: "Short"}
	st := run.Result.Stats
	st.OpenPnL, st.TotalPnL, st.TotalPnLPct = -20.2, 106.8, 1.07
	cards := summaryCards(run)
	if cards[0].Value != "+106.80" || cards[0].Sub != "+1.07%" || cards[0].Tone != toneUp || cards[2].Sub != "3/4" {
		t.Errorf("the cards are %+v", cards)
	}
	rowsAre(t, metricRows(run), map[string][3]string{
		"Total PnL":    {"+1.07%", "", ""},
		"Net profit":   {"+1.27%", "+0.75%", "+0.52%"},
		"Open PnL":     {"-0.20%", "—", "-0.20%"},
		"Total trades": {"4", "3", "1"},
	})
	if bars := tlBreakdown(run.Result, false); len(bars) != 3 || bars[0].Label != tlAllSignals || bars[0].Net() != 106.8 ||
		bars[1] != (tlBar{Label: tlNoSignal, Profit: 182, Loss: 55}) || bars[2] != (tlBar{Label: "Short", Loss: 20.2}) {
		t.Errorf("the breakdown by signals is %+v", bars)
	}
	if bars := tlBreakdown(run.Result, true); len(bars) != 3 || bars[0].Label != tlBothSides || bars[0].Net() != 106.8 ||
		bars[1] != (tlBar{Label: tlLongs, Profit: 130, Loss: 55}) || bars[2] != (tlBar{Label: tlShorts, Profit: 52, Loss: 20.2}) {
		t.Errorf("the breakdown by side is %+v", bars)
	}
	list := listedTrades(run.Result)
	if len(list) != 5 || list[4].ExitReason != "Open" || run.Result.Open.ExitReason != "" {
		t.Fatalf("the list is %+v", list)
	}
	l := tradeRow(list[4], 5, true, "1h", true)
	if want := [7]string{"5", "Open", "Jan 1, 1970 04:26", "—", "10", "-20.20", "-1.98%"}; l.Cells != want || l.Value != "1,020.00" || l.Long {
		t.Errorf("the open trade's row is %q with %q, want %q", l.Cells, l.Value, want)
	}
	if len(l.Orders) != 1 || l.Orders[0] != (tradeOrder{Time: 16000, Side: "Sell", When: "Jan 1, 1970 04:26", Signal: "Short", Qty: "-10", Price: "102.00", Size: "1,020.00"}) {
		t.Errorf("the open trade's orders are %+v", l.Orders)
	}
	// A closed one: its status by its PnL, and both orders, the exit first with the trade's PnL.
	l = tradeRow(list[1], 2, false, "1D", true)
	if want := [7]string{"2", "Loss", "Jan 1, 1970", "Jan 1, 1970", "10", "-55.00", "-5.00%"}; l.Cells != want || !l.Long || len(l.Orders) != 2 ||
		l.Orders[1].Side != "Buy" || l.Orders[1].Qty != "10" || l.Orders[1].PnL != "" ||
		l.Orders[0] != (tradeOrder{Time: 8000, Side: "Sell", When: "Jan 1, 1970", Signal: "Stop loss", Qty: "-10", Price: "104.50", Size: "1,045.00", PnL: "-55.00"}) {
		t.Errorf("a closed trade's row is %q with %+v", l.Cells, l.Orders)
	}
	if l := tradeRow(list[0], 1, false, "1D", true); l.Cells[1] != "Win" || l.Cells[5] != "+100.00" || l.Cells[6] != "+10.00%" {
		t.Errorf("a winner's row is %q", l.Cells)
	}
}

// The distribution of returns: fourteen columns of losses and fourteen of gains on a step that holds the
// furthest return, the counts' scale, the winners, the losers and the trades that broke even, and the
// averages of the first two.
func TestTheDistributionOfReturns(t *testing.T) {
	trades := append(slices.Clone(statsFixture().Result.Trades), backtest.Trade{Side: "long", PnL: 0, PnLPct: 0})
	d := tlDistribution(trades)
	var want [tlBins]int
	want[14-5], want[14+10], want[14+5], want[14+3], want[14] = 1, 1, 1, 1, 1 // -5 %, +10 %, +5 %, +3 % and 0 on a step of 1
	if d.Step != 1 || d.Bins != want || d.Flat != 1 || d.Won != 3 || d.Lost != 1 || d.Even != 1 || d.Top != 1 || d.Tick != 1 || d.AvgWin != 6 || d.AvgLoss != -5 {
		t.Errorf("the distribution is %+v", d)
	}
	// Returns beyond fourteen steps can't be: the step grows to hold the furthest. 117 trades in a column
	// have a scale to 150 in steps of 50, as TradingView's.
	far := make([]backtest.Trade, 117)
	for i := range far {
		far[i] = backtest.Trade{PnL: -1, PnLPct: -250}
	}
	far = append(far, backtest.Trade{PnL: -1, PnLPct: -2500})
	if d := tlDistribution(far); d.Step != 200 || d.Bins[14-2] != 117 || d.Bins[14-13] != 1 || d.Top != 150 || d.Tick != 50 || !math.IsNaN(d.AvgWin) {
		t.Errorf("the distribution of far returns is %+v", d)
	}
	if d := tlDistribution(nil); d.Top != 1 || d.Step != 1 || d.Won+d.Lost+d.Even != 0 {
		t.Errorf("the distribution of no trades is %+v", d)
	}
	for v, want := range map[float64]float64{0.3: 0.5, 1: 1, 9.6: 10, 178: 200, 29: 50, 4.75: 5} {
		if got := tlNice(v); got != want {
			t.Errorf("the step for %v is %v, want %v", v, got, want)
		}
	}
}

// The overview is one page with TradingView's lengths: the chart's card, the four cards, All metrics, which a
// click opens, then Performance analysis and Trades analysis, which come into view when it is scrolled.
func TestTheReportIsOnePage(t *testing.T) {
	ts := testerShell(t, nil)
	for _, name := range tlCurves {
		if r, ok := ts.w.FindButton(name); !ok || !r.In(ts.regions.panel) {
			t.Errorf("the chart's switch has %q at %v (found %v), outside the panel %v", name, r, ok, ts.regions.panel)
		}
	}
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1034, 200))}
	closed := ts.reportPage(gtx, ts.testerRun(), 0, false)
	bars := len(ts.tester.bars[0])
	// TradingView's page at 1034 wide with three rows of profits and losses: its chart's card ends at 662 under
	// a toolbar that ends at 91, its cards at 764, All metrics at 806, the first heading is at 838 and its
	// card from 902 to 1149, the second at 1181 and its card from 1245 to 1661.
	perf := tlBody + bars*tlBarRow + tlBarRule + tlInset
	if want := (806 - 91) + tlSection + tlHeadingCard + perf + tlSection + tlHeadingCard + tlDistCard + tlGap + 18 + tlBottom; closed != want {
		t.Errorf("the page is %d high, want %d", closed, want)
	}
	if bars == 3 && perf != 1149-902 {
		t.Errorf("the card of three rows of profits and losses is %d high, want 247", perf)
	}
	if _, ok := ts.w.Find(analysisTitle); ok {
		t.Fatal("Trades analysis is in view before the page was scrolled")
	}
	// The cards, and All metrics: a click opens the table, whose page is TradingView's 591 higher with its
	// eleven rows and 42 more for each of the others.
	ts.tester.page.ScrollTo(tlTop + tlChartCard)
	ts.w.Frame()
	ts.w.Frame()
	for _, c := range ts.tester.cards {
		if r, ok := ts.w.Find(c.Label); !ok || !r.In(ts.regions.panel) {
			t.Errorf("the card %q is at %v (found %v), outside the panel %v", c.Label, r, ok, ts.regions.panel)
		}
	}
	if _, ok := ts.w.Find(tlMetricsName); ok {
		t.Fatal("the metrics show before All metrics was clicked")
	}
	press(t, ts.w, metricsTitle)
	ts.w.Frame()
	ts.w.Frame()
	open := ts.reportPage(gtx, ts.testerRun(), 0, false)
	if want := closed + 591 + (len(tlMetricNames)-11)*tlMetricsRow; !ts.tester.metricsOpen || open != want {
		t.Errorf("with the metrics open (%v) the page is %d high, want %d", ts.tester.metricsOpen, open, want)
	}
	ts.tester.page.ScrollTo(tlTop + tlChartCard + tlGap + tlCardH + tlMoreGap + tlMoreH + tlMoreGap)
	ts.w.Frame()
	ts.w.Frame()
	for _, name := range []string{tlMetricsName, "Net profit", "Long", "Short"} {
		if r, ok := ts.w.Find(name); !ok || !r.In(ts.regions.panel) {
			t.Errorf("the open metrics have %q at %v (found %v)", name, r, ok)
		}
	}
	ts.tester.page.ScrollTo(tlTop + tlChartCard)
	ts.w.Frame()
	press(t, ts.w, metricsTitle)
	ts.w.Frame()
	if ts.tester.metricsOpen {
		t.Error("a second click left the metrics open")
	}
	// Performance analysis: by signals, and by side after a click.
	ts.tester.page.ScrollTo(806 - 91 + tlSection + tlHeadingCard)
	ts.w.Frame()
	ts.w.Frame()
	for _, name := range []string{tlBreakdownTab, tlProfitsTitle, tlAllSignals} {
		if r, ok := ts.w.Find(name); !ok || !r.In(ts.regions.panel) {
			t.Errorf("Performance analysis has %q at %v (found %v)", name, r, ok)
		}
	}
	press(t, ts.w, tlByNames[1])
	ts.w.Frame()
	ts.tester.page.ScrollTo(806 - 91 + tlSection + tlHeadingCard + tlBarRow)
	ts.w.Frame()
	ts.w.Frame()
	for _, name := range []string{tlBothSides, tlLongs, tlShorts} {
		if r, ok := ts.w.Find(name); !ok || !r.In(ts.regions.panel) {
			t.Errorf("by side, Performance analysis has %q at %v (found %v)", name, r, ok)
		}
	}
	// The page's end: Trades analysis with the ring's rows, and no card.
	ts.tester.page.ScrollTo(1 << 20)
	ts.w.Frame()
	ts.w.Frame()
	for _, name := range []string{"Winning", "Breakevens", "Average profit"} {
		if r, ok := ts.w.Find(name); !ok || !r.In(ts.regions.panel) {
			t.Errorf("scrolled to its end the page has %q at %v (found %v)", name, r, ok)
		}
	}
	if _, ok := ts.w.Find("Total PnL"); ok {
		t.Error("the cards are in view at the page's end")
	}
	// The distribution of the long trades alone.
	ts.tester.page.ScrollTo(ts.tester.page.Offset() - (tlDistCard + tlGap + 18 + tlBottom - 150))
	ts.w.Frame()
	ts.w.Frame()
	press(t, ts.w, "Long")
	ts.w.Frame()
	if ts.tester.distSide != 1 {
		t.Errorf("after a click on Long the distribution is of side %d", ts.tester.distSide)
	}
}

// The chart's card shows the equity, the cumulative PnL or the drawdown: the equity less the initial capital,
// and how far it is under its peak so far.
func TestTheChartsThreeCurves(t *testing.T) {
	ts := testerShell(t, nil)
	eq := ts.testerRun().Result.Equity
	start := backtest.Num(backtest.Prop(backtest.Settings(ts.testerRun().Strategy), "initialCapital"))
	last := func() float64 {
		b := ts.tester.equity.chart.Data().Bars
		return b[len(b)-1].Close
	}
	if got := last(); got != eq[len(eq)-1].Value {
		t.Fatalf("the equity's last point is %v, want %v", got, eq[len(eq)-1].Value)
	}
	// The legend has the value alone: a bar's change from the one before means nothing for an equity, and its
	// per cent would be of the last PnL for the cumulative PnL.
	if !ts.tester.equity.chart.LegendNoChange {
		t.Fatal("the report's chart has the change from the bar before in its legend")
	}
	for _, v := range ts.tester.equity.chart.ValuesAt(eq[len(eq)-1].Time) {
		if v.Name == "Change" || strings.Contains(v.Value, "%") {
			t.Errorf("the report's chart's legend has %q: %q", v.Name, v.Value)
		}
	}
	press(t, ts.w, tlCurves[tlCumulative])
	ts.w.Frame()
	ts.w.Frame()
	if got, want := last(), eq[len(eq)-1].Value-start; ts.tester.curve != tlCumulative || got != want {
		t.Errorf("the cumulative PnL's last point is %v, want %v", got, want)
	}
	press(t, ts.w, tlCurves[tlDrawdownCurve])
	ts.w.Frame()
	ts.w.Frame()
	peak := 0.0
	for _, p := range eq {
		peak = max(peak, p.Value)
	}
	if got, want := last(), eq[len(eq)-1].Value-peak; got != want || got > 0 || len(ts.tester.equity.chart.Data().Lines) != 0 {
		t.Errorf("the drawdown's last point is %v, want %v, with %d lines beside it", got, want, len(ts.tester.equity.chart.Data().Lines))
	}
}

// The list of trades has TradingView's columns and rows of 62, the newest trade first. A click on a trade's
// row shows its orders in a table under it and its entry's bar on the chart; another hides them; a click on an
// order shows that order's bar.
func TestTheListOfTrades(t *testing.T) {
	ts := testerShell(t, nil)
	press(t, ts.w, "List of trades")
	ts.w.Frame()
	ts.w.Frame()
	if want := []string{"Trade number", "Status", "Entry date", "Exit date", "Size", "Total PnL", "Total PnL, %"}; !slices.Equal(tradeColumns, want) {
		t.Fatalf("the columns are %q, want %q", tradeColumns, want)
	}
	panel := ts.regions.panel
	find := func(text string) (image.Rectangle, bool) {
		for _, x := range ts.w.Texts() {
			if x.Text == text && x.Bounds.In(panel) {
				return x.Bounds, true
			}
		}
		return image.Rectangle{}, false
	}
	// The titles, in their order and none over the next.
	x := 0
	for _, title := range tradeColumns {
		r, ok := find(title)
		if !ok || r.Min.X < x {
			t.Errorf("the column %q has its title at %v (found %v), after x %d", title, r, ok, x)
		}
		x = r.Max.X
	}
	run := ts.testerRun()
	list := listedTrades(run.Result)
	n := len(list)
	if n < 3 {
		t.Fatalf("the report has %d trades", n)
	}
	// The position still open at the end is the newest row, and not a trade.
	lines := ts.tester.lines
	if run.Result.Open == nil || n != len(run.Result.Trades)+1 || len(lines) != n || !lines[0].Open || lines[0].Cells[1] != statusOpen ||
		lines[0].Cells[3] != noValue || lines[1].Open || run.Result.Stats.TotalTrades != n-1 {
		t.Errorf("the open trade: %+v in a list of %d for %d trades", lines[0], n, run.Result.Stats.TotalTrades)
	}
	row := func(k int) image.Rectangle {
		t.Helper()
		r, ok := ts.w.FindButtonIn("Trade "+lines[k].Cells[0], panel)
		if !ok {
			t.Fatalf("there is no row for trade %s", lines[k].Cells[0])
		}
		return r
	}
	first, second := row(0), row(1)
	title, _ := find(tradeColumns[0])
	if first.Dy() != tlTradeRow || second.Min.Y-first.Min.Y != tlTradeRow || first.Min.X != panel.Min.X+tlListSide || first.Max.X != panel.Max.X-tlListSide ||
		first.Min.Y != title.Min.Y-16+tlListHead || title.Min.X != first.Min.X {
		t.Fatalf("the newest trade's row is at %v and the one before it at %v, in the panel %v", first, second, panel)
	}
	// Nothing is over its neighbour: in each of the first rows the cells follow each other from left to right.
	cols := ts.tester.cols
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	pen := tlPen{ts.Shell, gtx}
	for _, l := range lines[:3] {
		ends := []int{cols.entry + pen.width(l.Cells[2], 14, font.Normal), cols.exit + pen.width(l.Cells[3], 14, font.Normal)}
		starts := []int{cols.exit, cols.size - max(pen.width(l.Cells[4], 14, font.Normal), pen.width(l.Value, 14, font.Normal))}
		for i := range ends {
			if ends[i]+8 > starts[i] {
				t.Errorf("trade %s: a cell that ends at %d is over the next, which starts at %d", l.Cells[0], ends[i], starts[i])
			}
		}
		if size, pnl := cols.size, cols.pnl-pen.width(l.Cells[5], 14, font.SemiBold); size+8 > pnl {
			t.Errorf("trade %s: the size ends at %d and the PnL starts at %d", l.Cells[0], size, pnl)
		}
		if pnl, pct := cols.pnl, cols.pct-pen.width(l.Cells[6], 14, font.Normal); pnl+8 > pct {
			t.Errorf("trade %s: the PnL ends at %d and its per cent starts at %d", l.Cells[0], pnl, pct)
		}
	}
	// A click on the first row, the open trade's: its one order in a table under it, and the second trade
	// further down by the table's height.
	ts.w.Click(float32(first.Min.X+200), float32(first.Min.Y+20))
	ts.w.Frame()
	ts.w.Frame()
	if len(ts.tester.flat) != n+1 || ts.tester.flat[1] != (tradeAt{0, 0}) || ts.tester.flat[2] != (tradeAt{1, -1}) {
		t.Fatalf("after the click the rows are %v", ts.tester.flat[:4])
	}
	entry := lines[0].Orders[0]
	at, ok := find(entry.Price)
	end := first.Min.Y + tlGroupHeight(1) // where the second trade is now, which may be under the panel's end
	if tlGroupHeight(1) != 62+98+8 || !ok || at.Min.Y < first.Max.Y || at.Max.Y > end {
		t.Errorf("the open trade with its order shown is %d high, want 168, and the order's price %q is at %v (found %v) under the row %v", tlGroupHeight(1), entry.Price, at, ok, first)
	}
	if r, ok := ts.w.FindButtonIn("Trade "+lines[1].Cells[0], panel); ok && r.Min.Y != end {
		t.Errorf("the second trade moved from %v to %v, want its top at %d", second, r, end)
	}
	for _, title := range tlOrderColumns {
		if title == "Size" {
			continue // the list has a column of that name too
		}
		if r, ok := find(title); !ok || r.Min.Y < first.Max.Y || r.Max.Y > end {
			t.Errorf("the orders' column %q has its title at %v (found %v)", title, r, ok)
		}
	}
	if from, to, ok := ts.chart.VisibleTimes(); !ok || lines[0].Trade.EntryTime < from || lines[0].Trade.EntryTime > to {
		t.Errorf("after the click the chart shows %d to %d, without the trade's entry at %d", from, to, lines[0].Trade.EntryTime)
	}
	// A closed trade has both of its orders, the exit first.
	ts.tradeClicked(2)
	if len(ts.tester.flat) != n+3 || ts.tester.flat[3] != (tradeAt{1, 0}) || ts.tester.flat[4] != (tradeAt{1, 1}) ||
		lines[1].Orders[0].Time != lines[1].Trade.ExitTime || lines[1].Orders[1].Time != lines[1].Trade.EntryTime || lines[1].Orders[0].PnL != lines[1].Cells[5] {
		t.Errorf("with the second trade expanded the rows are %v and its orders %+v", ts.tester.flat[:6], lines[1].Orders)
	}
	if tlGroupHeight(2) != 62+134+8 {
		t.Errorf("a trade with two orders shown is %d high, want 204", tlGroupHeight(2))
	}
	ts.tradeClicked(0)
	// A click on an old trade's order: that order's bar is in view.
	old := run.Result.Trades[0]
	ts.showTrade(n - 1)
	ts.w.Frame()
	if from, to, ok := ts.chart.VisibleTimes(); !ok || (old.EntryTime >= from && old.EntryTime <= to) {
		t.Fatalf("the first trade's bar is in view before the click: %d in %d to %d (%v)", old.EntryTime, from, to, ok)
	}
	ts.tradeClicked(len(ts.tester.flat) - 1) // the oldest trade's row: expanded, and shown
	ts.w.Frame()
	ts.w.Frame()
	if from, to, ok := ts.chart.VisibleTimes(); !ok || old.EntryTime < from || old.EntryTime > to {
		t.Errorf("after the click the chart shows %d to %d, without the trade's entry at %d", from, to, old.EntryTime)
	}
	ts.showTrade(n - 1)
	ts.tradeClicked(len(ts.tester.flat) - 2) // its exit order, the first of its two
	ts.w.Frame()
	ts.w.Frame()
	if from, to, ok := ts.chart.VisibleTimes(); !ok || old.ExitTime < from || old.ExitTime > to {
		t.Errorf("after the click on its exit order the chart shows %d to %d, without %d", from, to, old.ExitTime)
	}
	// A second click on the second row hides its orders.
	ts.tradeClicked(1)
	if ts.tester.flat[2] != (tradeAt{2, -1}) {
		t.Errorf("after the second click the rows are %v", ts.tester.flat[:4])
	}
	// A run without trades says so in the list's place, and in the overview's.
	ts.tester.lines, ts.tester.flat = nil, nil
	ts.w.Frame()
	if r, ok := ts.w.Find(noTrades); !ok || !r.In(ts.regions.panel) {
		t.Errorf("without trades the list says nothing (%v, %v)", r, ok)
	}
	press(t, ts.w, testerViews[viewReport])
	ts.w.Frame()
	if r, ok := ts.w.Find(noTrades); !ok || !r.In(ts.regions.panel) {
		t.Errorf("without trades the overview says nothing (%v, %v)", r, ok)
	}
}

// Export writes the trades as today's CSV, under today's name, through the binary's Files.
func TestExportTradesIsTodaysCSV(t *testing.T) {
	files := &fakeFiles{}
	ts := testerShell(t, func(_ *fakeData, c *Config) { c.Files = files })
	if _, ok := ts.w.FindButton("Export"); !ok {
		t.Fatal("the head has no export button")
	}
	ts.exportTrades()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.w.Frame()
		if name, _ := files.last(); name != "" || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	name, data := files.last()
	if name != "BTCUSDT-1h-trades.csv" {
		t.Errorf("the file is %q, want BTCUSDT-1h-trades.csv", name)
	}
	if want := backtest.TradesCSV(listedTrades(ts.testerRun().Result)); string(data) != want || !strings.HasSuffix(want, ",Open,1") || !strings.HasPrefix(want, "side,entry_time,") {
		t.Errorf("the file has\n%s\nwant\n%s", data, want)
	}
	ts.w.Frame()
	// Without Files the head has no export.
	plain := testerShell(t, nil)
	if _, ok := plain.w.FindButton("Export"); ok {
		t.Error("a shell without Files has the export button")
	}
}

// A new run gives the report's equity chart its new points: the chart isn't made again, and a frame
// without a new run draws neither it nor the chart above again.
func TestANewRunUpdatesWithoutRebuildingTheChart(t *testing.T) {
	quiet(t)
	bars := wavyBars(400, testStart.Add(-30*time.Minute))
	ts := testerShell(t, nil)
	waitForSources(t, ts)
	eq := ts.tester.equity.chart
	if eq == nil || len(eq.Data().Bars) != 400 {
		t.Fatalf("the equity chart is %v", eq)
	}
	for range 3 {
		ts.w.Frame()
	}
	main, own := ts.chart.BodyBuilds(), eq.BodyBuilds()
	for range 5 {
		ts.w.Frame()
	}
	if ts.chart.BodyBuilds() != main || eq.BodyBuilds() != own {
		t.Errorf("idle frames drew the chart %d times and the equity chart %d times", ts.chart.BodyBuilds()-main, eq.BodyBuilds()-own)
	}
	feeds := ts.data.liveFeeds()
	last := bars[len(bars)-1]
	feeds[len(feeds)-1].tick(series.Candle{Time: last.Time + 3600, Open: last.Close, High: last.Close + 1, Low: last.Close - 1, Close: last.Close, Volume: 1})
	ts.w.Frame()
	waitForStrategy(t, ts)
	ts.w.Frame()
	if ts.tester.equity.chart != eq || len(eq.Data().Bars) != 401 {
		t.Errorf("after a new run the equity chart was made again (%v) or has %d points", ts.tester.equity.chart != eq, len(eq.Data().Bars))
	}
}

// Two saved sets of strategies of the same length in bytes each rebuild the tester's strategy menu.
func TestTheStrategyMenuFollowsSavedStrategiesOfTheSameLength(t *testing.T) {
	ts := testerShell(t, nil)
	rules := exampleJSON(t, "EMA cross (9/21)")
	put := func(name string) {
		ts.cfg.State.Update("other", func(st *state.State) { st.Strategies = json.RawMessage(`{"` + name + `":` + rules + `}`) })
		ts.w.Frame()
		ts.w.Frame()
	}
	put("AAAA")
	if m := ts.testerHead().menu; !slices.Contains(m, "AAAA") {
		t.Fatalf("the menu with AAAA saved is %q", m)
	}
	put("BBBB")
	if m := ts.testerHead().menu; !slices.Contains(m, "BBBB") || slices.Contains(m, "AAAA") {
		t.Fatalf("after AAAA was replaced by BBBB, of the same length, the menu is %q", m)
	}
}

// While a run for new settings is in flight the tester says so over the report it still shows, which is
// dimmed, as TradingView's is while it recalculates; the new report takes its place without the cue.
func TestTheTesterSaysItRecalculates(t *testing.T) {
	ts := testerShell(t, nil)
	if ts.tester.recalculating {
		t.Fatal("the tester says it recalculates with its report in")
	}
	if _, ok := ts.w.Find(testerRecalculating); ok {
		t.Fatal("the cue is on screen with the report in")
	}
	old := ts.testerRun()
	gate := make(chan struct{})
	strategyGate = gate
	t.Cleanup(func() { strategyGate = nil })
	ind, _ := ts.strategyStudy()
	strat := old.Strategy.Clone()
	strat.Set("feePct", 0.3)
	ts.setStrategy(*ind.UID, strategyName(ind), strat)
	ts.w.Frame()
	ts.w.Frame()
	if ts.testerRun() != old {
		t.Fatal("the report went before its new run ended")
	}
	r, ok := ts.w.Find(testerRecalculating)
	if !ts.tester.recalculating || !ok || !r.In(ts.regions.panel) {
		t.Errorf("while the run is in flight the tester's cue is %v at %v (found %v)", ts.tester.recalculating, r, ok)
	}
	close(gate)
	strategyGate = nil
	waitForStrategy(t, ts)
	if ts.testerRun() == old || ts.tester.recalculating {
		t.Error("after the run the report is the old one, or the tester still says it recalculates")
	}
	if _, ok := ts.w.Find(testerRecalculating); ok {
		t.Error("the cue is on screen after the run")
	}
}

// A futures trade's value in the list of trades is its contracts' notional, price × point value, as
// TradingView's Size column: one ES at 5,000 is 250,000 USD.
func TestATradesValueCountsThePointValue(t *testing.T) {
	tr := backtest.Trade{Side: "long", EntryTime: 86400, ExitTime: 2 * 86400, EntryPrice: 5000, ExitPrice: 5010, Qty: 1,
		PnL: 500, PnLPct: 0.2, Bars: 1, EntryReason: "Long", ExitReason: "Exit long", PointValue: 50}
	l := tradeRow(tr, 1, false, "1D", true)
	if l.Cells[4] != "1" || l.Cells[5] != "+500.00" || l.Value != "250,000.00" {
		t.Errorf("the row is %q with %q", l.Cells, l.Value)
	}
	if l.Orders[0].Size != "250,500.00" || l.Orders[1].Size != "250,000.00" {
		t.Errorf("the orders are %+v", l.Orders)
	}
}

// A futures run whose order size never came to one contract says so where the report would be.
func TestNoTradesSaysTheSizeWasUnderOneContract(t *testing.T) {
	s := &Shell{}
	run := statsFixture()
	run.Result.Trades, run.Result.Open = nil, nil
	s.testerRows(run)
	if s.tester.empty != tlNoTradesMore {
		t.Errorf("a run without trades says %q", s.tester.empty)
	}
	run = statsFixture()
	run.Result.Trades, run.Result.Open = nil, nil
	run.Result.Stats.Unfilled = 49 // a condition true on 49 bars: the note doesn't call them 49 trades
	run.Symbol = "CME_MINI:ES1!"
	s.testerRows(run)
	if want := "No entry was filled: one contract (its price × 50) is worth more than the order size. Raise the initial capital or the order size."; s.tester.empty != want {
		t.Errorf("a run of unfilled entries says %q, want %q", s.tester.empty, want)
	}
}
