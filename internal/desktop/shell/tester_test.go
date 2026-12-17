package shell

import (
	"context"
	"encoding/json"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart/scale"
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

// Adding a strategy from the Indicators dialog opens the bottom panel on the Strategy Tester, with
// TradingView's tabs and ours.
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
	want := []string{"Metrics", "Performance analysis", "Trades analysis", "List of trades", "Quant checks"}
	if !slices.Equal(testerTabs, want) {
		t.Errorf("the report's tabs are %q, want %q", testerTabs, want)
	}
	x := 0
	for _, name := range want {
		r, ok := ts.w.FindButton(name)
		if !ok || !r.In(ts.regions.panel) || r.Min.X <= x {
			t.Fatalf("the tab %q is at %v (found %v), after x %d in the panel %v", name, r, ok, x, ts.regions.panel)
		}
		x = r.Min.X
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
			NetProfit: f(127), NetProfitPct: f(1.27), BuyHoldPct: f(19), CagrPct: f(-3.5), TotalTrades: 4, WinRatePct: f(75),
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

// The Metrics tab has the report's key numbers, each as today's browser tester writes it from the engine's
// stats: a sign and a per cent for a return, a dash for a number there isn't.
func TestTheMetrics(t *testing.T) {
	got := metricTiles(statsFixture())
	var labels []string
	vals := map[string]metricTile{}
	for _, m := range got {
		labels = append(labels, m.Label)
		vals[m.Label] = m
	}
	want := []string{"Net profit", "Max drawdown", "Total trades", "Percent profitable", "Profit factor", "Sharpe ratio", "Sortino ratio", "Buy & hold return", "CAGR", "Avg trade", "Time in market"}
	if !slices.Equal(labels, want) {
		t.Fatalf("the metrics are %q, want %q", labels, want)
	}
	for label, value := range map[string]string{
		"Net profit": "+1.27%", "Max drawdown": "-0.55%", "Total trades": "4", "Percent profitable": "75%", "Profit factor": "3.31",
		"Sharpe ratio": "1.42", "Sortino ratio": "—", "Buy & hold return": "+19%", "CAGR": "-3.5%", "Avg trade": "+3.26%", "Time in market": "55%",
	} {
		if vals[label].Value != value {
			t.Errorf("%s is %q, want %q", label, vals[label].Value, value)
		}
	}
	if vals["Net profit"].Sub != "+127.00" || vals["Net profit"].Tone != toneUp || vals["Max drawdown"].Tone != toneDown || vals["CAGR"].Tone != toneDown || vals["Total trades"].Tone != toneNone {
		t.Errorf("the tiles' second lines and colours are %+v", got)
	}
	if metricTiles(&strategyRun{}) != nil {
		t.Error("a run without a result has metrics")
	}
}

// Performance analysis has a column for all trades, for long ones and for short ones where a row is made
// of trades, and only the first where it is made of the equity.
func TestThePerformanceRows(t *testing.T) {
	rows := performanceRows(statsFixture())
	by := rowsByLabel(rows)
	for label, want := range map[string][3]string{
		"Net profit":            {"+127.00", "+75.00", "+52.00"},
		"Gross profit":          {"182.00", "130.00", "52.00"},
		"Gross loss":            {"55.00", "55.00", "0.00"},
		"Profit factor":         {"3.31", "2.36", "—"},
		"Total trades":          {"4", "3", "1"},
		"Percent profitable":    {"75%", "66.67%", "100%"},
		"Avg trade":             {"+3.26%", "+2.67%", "+5%"},
		"Avg winning trade":     {"+6.01%", "+6.5%", "+5%"},
		"Avg losing trade":      {"-5%", "-5%", "—"},
		"Largest winning trade": {"100.00", "100.00", "52.00"},
		"Largest losing trade":  {"-55.00", "-55.00", "—"},
		"Max drawdown":          {"-0.55%", "", ""},
		"Sharpe ratio":          {"1.42", "", ""},
		"Buy & hold return":     {"+19%", "", ""},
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
	if rows[0].Label != "Net profit" {
		t.Errorf("the first row is %q", rows[0].Label)
	}
}

// A position open at the end, as TradingView's open trade: an Open P&L tile after Net profit with the total
// under it, Open P&L on its side's column and Total P&L in Performance analysis, and in the List of trades
// the newest row with Open for its exit's signal; the counts stay the closed trades'.
func TestAnOpenTradeInTheReport(t *testing.T) {
	run := statsFixture()
	run.Result.Open = &backtest.Trade{Side: "short", EntryTime: 16000, ExitTime: 19000, EntryPrice: 102, ExitPrice: 104, Qty: 10, PnL: -20.2, PnLPct: -1.98, Bars: 3, EntryReason: "Short"}
	st := run.Result.Stats
	st.OpenPnL, st.TotalPnL, st.TotalPnLPct = -20.2, 106.8, 1.07
	tiles := metricTiles(run)
	if len(tiles) < 3 || tiles[0].Label != "Net profit" || tiles[1].Label != "Open P&L" || tiles[1].Value != "-20.20" || tiles[1].Sub != "Total +1.07%" ||
		tiles[1].Tone != toneDown || tiles[2].Label != "Max drawdown" {
		t.Errorf("the tiles are %+v", tiles)
	}
	by := rowsByLabel(performanceRows(run))
	for label, want := range map[string][3]string{
		"Net profit":   {"+127.00", "+75.00", "+52.00"},
		"Open P&L":     {"-20.20", "—", "-20.20"},
		"Total P&L":    {"+106.80", "", ""},
		"Total trades": {"4", "3", "1"},
	} {
		if r := by[label]; [3]string{r.All, r.Long, r.Short} != want {
			t.Errorf("%s is %q, want %q", label, [3]string{r.All, r.Long, r.Short}, want)
		}
	}
	list := listedTrades(run.Result)
	if len(list) != 5 || list[4].ExitReason != "Open" || run.Result.Open.ExitReason != "" {
		t.Fatalf("the list is %+v", list)
	}
	cells := tradeCells(list[4], 5, "1h", true)
	if cells[0][0] != "5" || cells[0][1] != "Exit short" || cells[0][3] != "Open" || cells[0][6] != "-20.20" || cells[1][3] != "Short" {
		t.Errorf("the open trade's lines are %q", cells)
	}
	// Without one, its rows have dashes and there is no tile.
	run = statsFixture()
	if tiles := metricTiles(run); tiles[1].Label != "Max drawdown" {
		t.Errorf("without an open trade the tiles are %+v", tiles)
	}
	if r := rowsByLabel(performanceRows(run))["Open P&L"]; r.All != "—" {
		t.Errorf("without an open trade Open P&L is %+v", r)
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
		"Avg bars in trades":         {"2.75", "2.67", "3"},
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

// The list of trades has TradingView's columns, the newest trade first, each trade's exit on a line over its
// entry's, with no title or cell cut off; a click on a row shows the trade's bar on the chart.
func TestTheListOfTrades(t *testing.T) {
	ts := testerShell(t, nil)
	press(t, ts.w, "List of trades")
	ts.w.Frame()
	ts.w.Frame()
	if want := []string{"Trade #", "Type", "Date and time", "Signal", "Price", "Qty", "Net P&L", "Bars"}; !slices.Equal(tradeColumns, want) {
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
	// The position still open at the end is the newest row, its exit's signal Open, and not a trade.
	if run.Result.Open == nil || n != len(run.Result.Trades)+1 || list[n-1].ExitReason != "Open" || run.Result.Stats.TotalTrades != n-1 {
		t.Errorf("the open trade: %+v in a list of %d for %d trades", run.Result.Open, n, run.Result.Stats.TotalTrades)
	}
	// A trade's number is in the first column, at the panel's left.
	number := func(k int) (image.Rectangle, bool) {
		for _, x := range ts.w.Texts() {
			if x.Text == strconv.Itoa(k) && x.Bounds.In(ts.regions.panel) && x.Bounds.Min.X < ts.regions.panel.Min.X+64 {
				return x.Bounds, true
			}
		}
		return image.Rectangle{}, false
	}
	first, ok := number(n)
	second, ok2 := number(n - 1)
	if !ok || !ok2 || first.Min.Y >= second.Min.Y {
		t.Fatalf("the newest trade, %d, is at %v and the one before it at %v", n, first, second)
	}
	newest := list[n-1]
	at := func(sec int64) string { return time.Unix(sec, 0).UTC().Format("2006-01-02 15:04") }
	cells := tradeCells(newest, n, "1h", true)
	exit := []string{strconv.Itoa(n), "Exit long", at(newest.ExitTime), newest.ExitReason, scale.FormatPrice(newest.ExitPrice),
		backtest.NumString(backtest.Round(newest.Qty, 6)), signedMoney(newest.PnL), strconv.Itoa(newest.Bars)}
	entry := []string{"", "Entry long", at(newest.EntryTime), newest.EntryReason, scale.FormatPrice(newest.EntryPrice),
		backtest.NumString(backtest.Round(newest.Qty, 6)), backtest.ToFixed(newest.PnLPct, 2) + "%", ""}
	if newest.Side != "long" || !slices.Equal(cells[0], exit) || !slices.Equal(cells[1], entry) {
		t.Errorf("the newest trade's lines are\n%q\n%q\nwant\n%q\n%q", cells[0], cells[1], exit, entry)
	}
	// On screen, in the chart's time zone: the exit's time over the entry's, in the trade's row, at the
	// trade's number's height.
	shown := ts.tester.cells[0]
	var exitAt, entryAt image.Rectangle
	for _, x := range ts.w.Texts() {
		if !x.Bounds.In(ts.regions.panel) {
			continue
		}
		switch x.Text {
		case shown[0][2]:
			exitAt = x.Bounds
		case shown[1][2]:
			entryAt = x.Bounds
		}
	}
	if exitAt.Empty() || entryAt.Empty() || exitAt.Min.X != entryAt.Min.X || exitAt.Max.Y > entryAt.Min.Y ||
		first.Min.Y < exitAt.Min.Y || first.Max.Y > entryAt.Max.Y {
		t.Errorf("the newest trade's exit time is at %v, its entry's at %v and its number at %v", exitAt, entryAt, first)
	}
	// Nothing is cut off: each title and each of the newest trade's cells has its column's room.
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	edges := ts.tester.trades.Edges()
	room := func(c int) int { return edges[c+1] - edges[c] - 16 }
	for c, title := range tradeColumns {
		if w := ts.th.Measure(gtx, title, kit.Roomy).X; w > room(c) {
			t.Errorf("the title %q is %d px wide in a column with room for %d", title, w, room(c))
		}
		for _, v := range []string{shown[0][c], shown[1][c]} {
			if w := ts.th.Measure(gtx, v, kit.Body).X; w > room(c) {
				t.Errorf("%q is %d px wide in the column %q with room for %d", v, w, title, room(c))
			}
		}
	}
	// A click on an old trade's row: its entry's bar is in view.
	old := run.Result.Trades[0]
	if from, to, ok := ts.chart.VisibleTimes(); !ok || (old.EntryTime >= from && old.EntryTime <= to) {
		t.Fatalf("the first trade's bar is in view before the click: %d in %d to %d (%v)", old.EntryTime, from, to, ok)
	}
	ts.showTrade(0)
	ts.w.Frame()
	ts.w.Frame()
	if from, to, ok := ts.chart.VisibleTimes(); !ok || old.EntryTime < from || old.EntryTime > to {
		t.Errorf("after the click the chart shows %d to %d, without the trade's entry at %d", from, to, old.EntryTime)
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
