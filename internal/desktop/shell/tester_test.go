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

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/kit"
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

// Adding a strategy from the Indicators dialog opens the bottom panel on the Strategy Tester, on its report's
// page, with the head's switch for the list of trades and the quant checks.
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
	want := []string{"Report", "List of trades", "Quant checks"}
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

// The report is the active chart's strategy's: its head has the strategy's menu, the settings button, the
// range the run covers and Buy & hold. Another chart made active shows its own, and one without a strategy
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
			t.Errorf("%q isn't in the report's head", name)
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

// The report's cards: the total P&L with its per cent, the drawdown, the win rate with its count, and the
// profit factor.
func TestTheCards(t *testing.T) {
	got := summaryCards(statsFixture())
	want := []summaryCard{
		{Label: "Total P&L", Value: "+127.00", Sub: "+1.27%", Tone: toneUp},
		{Label: "Max drawdown", Value: "-0.55%", Tone: toneDown},
		{Label: "Win rate", Value: "75%", Sub: "3 of 4"},
		{Label: "Profit factor", Value: "3.31"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("the cards are\n%+v\nwant\n%+v", got, want)
	}
	if summaryCards(&strategyRun{}) != nil {
		t.Error("a run without a result has cards")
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

// All metrics and Performance have a column for all trades, for long ones and for short ones where a row is
// made of trades, and only the first where it is made of the equity.
func TestTheMetricRows(t *testing.T) {
	rows := metricRows(statsFixture())
	var labels []string
	for _, r := range rows {
		labels = append(labels, r.Label)
	}
	if want := []string{"Total P&L", "Net profit", "Open P&L", "Max drawdown", "Win rate", "Profit factor", "Total trades", "CAGR", "Avg bars in trades", "Avg winning trade", "Avg losing trade"}; !slices.Equal(labels, want) {
		t.Fatalf("All metrics has %q, want %q", labels, want)
	}
	rowsAre(t, rows, map[string][3]string{
		"Total P&L":          {"+127.00", "", ""},
		"Net profit":         {"+127.00", "+75.00", "+52.00"},
		"Open P&L":           {"—", "—", "—"},
		"Max drawdown":       {"-0.55%", "", ""},
		"Win rate":           {"75%", "66.67%", "100%"},
		"Profit factor":      {"3.31", "2.36", "—"},
		"Total trades":       {"4", "3", "1"},
		"CAGR":               {"-3.5%", "", ""},
		"Avg bars in trades": {"2.75", "2.67", "3"},
		"Avg winning trade":  {"+6.01%", "+6.5%", "+5%"},
		"Avg losing trade":   {"-5%", "-5%", "—"},
	})
	rowsAre(t, performanceRows(statsFixture()), map[string][3]string{
		"Gross profit":          {"182.00", "130.00", "52.00"},
		"Gross loss":            {"55.00", "55.00", "0.00"},
		"Avg trade":             {"+3.26%", "+2.67%", "+5%"},
		"Largest winning trade": {"100.00", "100.00", "52.00"},
		"Largest losing trade":  {"-55.00", "-55.00", "—"},
		"Sharpe ratio":          {"1.42", "", ""},
		"Sortino ratio":         {"—", "", ""},
		"Buy & hold return":     {"+19%", "", ""},
		"Time in market":        {"55%", "", ""},
	})
}

// A position open at the end: the Total P&L card and row have net profit and the open P&L, Open P&L is on its
// side's column, and in the list it is the newest row with Open for its status, a dash for its exit and its
// entry as its one order; the counts stay the closed trades'.
func TestAnOpenTradeInTheReport(t *testing.T) {
	run := statsFixture()
	run.Result.Open = &backtest.Trade{Side: "short", EntryTime: 16000, ExitTime: 19000, EntryPrice: 102, ExitPrice: 104, Qty: 10, PnL: -20.2, PnLPct: -1.98, Bars: 3, EntryReason: "Short"}
	st := run.Result.Stats
	st.OpenPnL, st.TotalPnL, st.TotalPnLPct = -20.2, 106.8, 1.07
	cards := summaryCards(run)
	if cards[0].Value != "+106.80" || cards[0].Sub != "+1.07%" || cards[0].Tone != toneUp || cards[2].Sub != "3 of 4" {
		t.Errorf("the cards are %+v", cards)
	}
	rowsAre(t, metricRows(run), map[string][3]string{
		"Total P&L":    {"+106.80", "", ""},
		"Net profit":   {"+127.00", "+75.00", "+52.00"},
		"Open P&L":     {"-20.20", "—", "-20.20"},
		"Total trades": {"4", "3", "1"},
	})
	list := listedTrades(run.Result)
	if len(list) != 5 || list[4].ExitReason != "Open" || run.Result.Open.ExitReason != "" {
		t.Fatalf("the list is %+v", list)
	}
	l := tradeRow(list[4], 5, true, "1h", true)
	if want := [7]string{"5 Short", "Open", "1970-01-01 04:26", "—", "10", "-20.20", "-1.98%"}; l.Cells != want || l.Value != "1,020.00" {
		t.Errorf("the open trade's row is %q with %q, want %q", l.Cells, l.Value, want)
	}
	if len(l.Orders) != 1 || l.Orders[0] != (tradeOrder{Time: 16000, Side: "Sell", When: "1970-01-01 04:26", Signal: "Short", Qty: "10", Price: "102.00"}) {
		t.Errorf("the open trade's orders are %+v", l.Orders)
	}
	// A closed one: its status by its P&L, and both orders.
	l = tradeRow(list[1], 2, false, "1D", true)
	if want := [7]string{"2 Long", "Loss", "1970-01-01", "1970-01-01", "10", "-55.00", "-5.00%"}; l.Cells != want || len(l.Orders) != 2 ||
		l.Orders[0].Side != "Buy" || l.Orders[1].Side != "Sell" || l.Orders[1].Signal != "Stop loss" || l.Orders[1].Time != 8000 {
		t.Errorf("a closed trade's row is %q with %+v", l.Cells, l.Orders)
	}
	if l := tradeRow(list[0], 1, false, "1D", true); l.Cells[1] != "Win" || l.Cells[5] != "+100.00" || l.Cells[6] != "+10.00%" {
		t.Errorf("a winner's row is %q", l.Cells)
	}
}

// Trades analysis counts the winners and the losers, their streaks and how long they were held.
func TestTradesAnalysis(t *testing.T) {
	by := rowsByLabel(tradesAnalysisRows(statsFixture()))
	for label, want := range map[string][3]string{
		"Winning trades":             {"3", "2", "1"},
		"Losing trades":              {"1", "1", "0"},
		"Max consecutive wins":       {"2", "1", "1"},
		"Max consecutive losses":     {"1", "1", "0"},
		"Avg bars in winning trades": {"3", "3", "3"},
		"Avg bars in losing trades":  {"2", "2", "—"},
	} {
		r, ok := by[label]
		if !ok {
			t.Errorf("there is no row %q", label)
			continue
		}
		if got := [3]string{r.All, r.Long, r.Short}; got != want {
			t.Errorf("%s is %q, want %q", label, got, want)
		}
	}
	// The distribution: each trade's return in a bin, the bins in order, none empty at either end.
	bins := pnlBins(statsFixture().Result.Trades)
	n := 0
	for _, b := range bins {
		n += b.Count
	}
	if n != 4 || len(bins) < 2 || bins[0].Count == 0 || bins[len(bins)-1].Count == 0 || bins[0].From >= bins[len(bins)-1].From {
		t.Errorf("the distribution's bins are %+v", bins)
	}
}

// The report is one page: the cards, the equity chart and the three tables, of which the later ones come
// into view when it is scrolled.
func TestTheReportIsOnePage(t *testing.T) {
	ts := testerShell(t, nil)
	for _, c := range ts.tester.cards {
		if r, ok := ts.w.Find(c.Label); !ok || !r.In(ts.regions.panel) {
			t.Errorf("the card %q is at %v (found %v), outside the panel %v", c.Label, r, ok, ts.regions.panel)
		}
	}
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 200))}
	height := ts.reportPage(gtx, ts.testerRun(), 0, false)
	rows := len(ts.tester.metricRows) + len(ts.tester.perfRows) + len(ts.tester.analysisRows)
	if want := 8 + testerCardH + testerNote + testerEquity + 3*(testerTitleH+testerHeadRow) + rows*testerRow + testerTitleH + testerBinsH + 24 + testerPad; height != want {
		t.Errorf("the page is %d high, want %d", height, want)
	}
	if _, ok := ts.w.Find(analysisTitle); ok {
		t.Fatal("Trades analysis is in view before the page was scrolled")
	}
	ts.tester.page.ScrollTo(height - 196 - len(ts.tester.analysisRows)*testerRow - testerHeadRow - testerTitleH)
	ts.w.Frame()
	ts.w.Frame()
	for _, name := range []string{analysisTitle, "Max consecutive wins"} {
		if r, ok := ts.w.Find(name); !ok || !r.In(ts.regions.panel) {
			t.Errorf("scrolled to Trades analysis the page has %q at %v (found %v)", name, r, ok)
		}
	}
	ts.tester.page.ScrollTo(1 << 20)
	ts.w.Frame()
	ts.w.Frame()
	if r, ok := ts.w.Find(binsTitle); !ok || !r.In(ts.regions.panel) {
		t.Errorf("scrolled to its end the page has the distribution's title at %v (found %v)", r, ok)
	}
	if _, ok := ts.w.Find("Total P&L"); ok {
		t.Error("the cards are in view at the page's end")
	}
}

// The list of trades has the newest trade first, with no title or cell cut off. A click on a trade's row
// shows its orders under it and its entry's bar on the chart; another hides them; a click on an order shows
// that order's bar.
func TestTheListOfTrades(t *testing.T) {
	ts := testerShell(t, nil)
	press(t, ts.w, "List of trades")
	ts.w.Frame()
	ts.w.Frame()
	if want := []string{"Trade #", "Status", "Entry", "Exit", "Size", "P&L", "P&L %"}; !slices.Equal(tradeColumns, want) {
		t.Fatalf("the columns are %q, want %q", tradeColumns, want)
	}
	for _, title := range tradeColumns {
		if _, ok := ts.w.Find(title); !ok {
			t.Errorf("the column %q has no title on screen", title)
		}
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
	find := func(text string) (image.Rectangle, bool) {
		for _, x := range ts.w.Texts() {
			if x.Text == text && x.Bounds.In(ts.regions.panel) {
				return x.Bounds, true
			}
		}
		return image.Rectangle{}, false
	}
	first, ok := find(lines[0].Cells[0])
	second, ok2 := find(lines[1].Cells[0])
	if !ok || !ok2 || second.Min.Y-first.Min.Y != testerTradeRow {
		t.Fatalf("the newest trade, %q, is at %v and the one before it at %v", lines[0].Cells[0], first, second)
	}
	// Nothing is cut off: each title and each of the first rows' cells has its column's room.
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	edges := ts.tester.trades.Edges()
	room := func(c int) int { return edges[c+1] - edges[c] - 16 }
	for c, title := range tradeColumns {
		if w := ts.th.Measure(gtx, title, kit.Roomy).X; w > room(c) {
			t.Errorf("the title %q is %d px wide in a column with room for %d", title, w, room(c))
		}
		for _, l := range lines[:3] {
			extra := 0
			if c == 0 {
				extra = 22 // the mark before the number
			}
			if w := ts.th.Measure(gtx, l.Cells[c], kit.Body).X + extra; w > room(c) {
				t.Errorf("%q is %d px wide in the column %q with room for %d", l.Cells[c], w, title, room(c))
			}
		}
	}
	// A click on the first row, the open trade's: its entry under it, the second trade a row further down.
	ts.w.Click(float32(first.Min.X+2), float32(first.Min.Y+2))
	ts.w.Frame()
	ts.w.Frame()
	if len(ts.tester.flat) != n+1 || ts.tester.flat[1] != (tradeAt{0, 0}) || ts.tester.flat[2] != (tradeAt{1, -1}) {
		t.Fatalf("after the click the rows are %v", ts.tester.flat[:4])
	}
	moved, _ := find(lines[1].Cells[0])
	entry := lines[0].Orders[0]
	at, ok := find(entry.Price)
	if moved.Min.Y-second.Min.Y != testerTradeRow || !ok || at.Min.Y < first.Max.Y || at.Max.Y > moved.Min.Y {
		t.Errorf("the second trade moved from %v to %v, and the entry order's price %q is at %v (found %v)", second, moved, entry.Price, at, ok)
	}
	if from, to, ok := ts.chart.VisibleTimes(); !ok || lines[0].Trade.EntryTime < from || lines[0].Trade.EntryTime > to {
		t.Errorf("after the click the chart shows %d to %d, without the trade's entry at %d", from, to, lines[0].Trade.EntryTime)
	}
	// A closed trade has both of its orders.
	ts.tradeClicked(2)
	if len(ts.tester.flat) != n+3 || ts.tester.flat[3] != (tradeAt{1, 0}) || ts.tester.flat[4] != (tradeAt{1, 1}) {
		t.Errorf("with the second trade expanded the rows are %v", ts.tester.flat[:6])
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
	ts.tradeClicked(len(ts.tester.flat) - 1) // its exit order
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
	// A run without trades says so in the list's place.
	ts.tester.lines, ts.tester.flat = nil, nil
	ts.w.Frame()
	if r, ok := ts.w.Find(noTrades); !ok || !r.In(ts.regions.panel) {
		t.Errorf("without trades the list says nothing (%v, %v)", r, ok)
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
	if want := backtest.TradesCSV(listedTrades(ts.testerRun().Result)); string(data) != want || !strings.HasSuffix(want, ",Open") || !strings.HasPrefix(want, "side,entry_time,") {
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
