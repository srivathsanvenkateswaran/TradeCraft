package shell

import (
	"context"
	"image"
	"image/color"
	"slices"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The Strategy Tester: a tab of the bottom panel, in the strip while the active chart has a strategy and
// opened when one is added (overview, decision 3). It shows that chart's report (strategy_run.go); another
// chart made active shows its own, and each desktop tab has its own panel.
//
// Its tabs are TradingView's Strategy Report's (measurements 34.4, from its help page): Metrics, Performance
// analysis, Trades analysis and List of trades, and after them one of ours, Quant checks. Its head has what
// that page names: the strategy's menu, its settings button, the range the run covers, Buy & hold and the
// export. The look, the rows and the head's order weren't measured, as the report needs an account, so every
// length here is a proposal (P) in the bottom panel's and the dialogs' own sizes.

// testerTabID is the Strategy Tester's tab of the bottom panel.
const testerTabID = "tester"

// testerTabs is the report's tabs.
var testerTabs = []string{"Metrics", "Performance analysis", "Trades analysis", "List of trades", "Quant checks"}

const (
	tabMetrics = iota
	tabPerformance
	tabTradesAnalysis
	tabTrades
	tabQuant
)

// The report's lengths in dp (P).
const (
	testerPad       = 12  // at the body's sides, and between the head's controls
	testerHeadH     = 44  // the head's row
	testerTile      = 148 // a metric's tile: its width, and testerTileH high
	testerTileH     = 62
	testerNote      = 24  // the line under the tiles that says the costs and the fills
	testerTradeLine = 28  // (P) a line of the List of trades: a trade's row is its exit's and its entry's
	testerEquity    = 120 // the equity chart's least height
	testerValues    = 104 // a column of numbers in the analysis tabs
	testerBinsW     = 300 // the distribution of returns beside the rows, at most
	testerBinsFrom  = 640 // the body's least width for it
	testerBinsLeast = 120 // and its least height
	testerBinsMax   = 28  // how wide one of its columns is at most
	testerGear      = 28  // the settings button
)

// The head's own words.
const (
	testerSettingsName = "Strategy settings"
	testerExportName   = "Export"
	exportTradesRow    = "Export trades (CSV)"
	buyHoldName        = "Buy & hold"
	binsTitle          = "P&L distribution, % per trade"
	testerRunning      = "Running the strategy…"
	// (P) TradingView dims its report while it recalculates; its words weren't seen.
	testerRecalculating = "Recalculating…"
)

func init() {
	// After the tests' and before the Trading panel's place in the strip (P: TradingView's order wasn't seen).
	addBottomTab(bottomTab{ID: testerTabID, Name: "Strategy Tester", Order: 30,
		Shown: func(s *Shell) bool {
			_, has := s.strategyStudy()
			return has
		},
		Layout: func(s *Shell, gtx layout.Context) layout.Dimensions { return s.layoutTester(gtx) }})
}

// testerTab is what a shell keeps of its Strategy Tester.
type testerTab struct {
	tabs     kit.Tabs
	strategy kit.Select // the head's menu: the chart's strategy, then the others there are
	menu     []testerChoice
	menuFor  string // the strategy the menu was made for, and the saved ones' count
	settings kit.Button
	hold     kit.Checkbox
	holdSet  bool
	export   kit.Select
	ptq      kit.Button

	perf, analysis kit.Table
	trades         kit.Table
	rowsFor        *strategyRun // the run the rows below were made of
	perfRows       []reportRow
	analysisRows   []reportRow
	bins           []pnlBin
	tiles          []metricTile
	cells          [][2][]string // the list of trades, newest first: each one's exit and entry lines

	equity equityChart

	quantRun    kit.Button
	quantScroll kit.List

	// recalculating is whether the report shown is waiting for a run for other settings, another strategy or
	// a moved replay cut, as of the last frame.
	recalculating bool
}

// testerChoice is a row of the head's menu.
type testerChoice struct {
	name  string
	strat *backtest.Object // nil for the chart's own
}

// testerHead is the report's head as it reads, for tests.
type testerHead struct {
	name, span string
	menu       []string
}

// testerRun is the report the tab shows: the active chart's.
func (s *Shell) testerRun() *strategyRun { return s.cur().strat.run }

// testerHead is the head of the report as the last frame drew it.
func (s *Shell) testerHead() testerHead {
	t := &s.tester
	h := testerHead{span: runSpan(s.testerRun(), s.shown.UTC)}
	if len(t.menu) > 0 {
		h.name = t.menu[0].name
	}
	for _, c := range t.menu {
		h.menu = append(h.menu, c.name)
	}
	return h
}

// runSpan is the range a run covers, from its first bar's day to its last one's ("Jan 2, 2024 — Jan 5,
// 2026"), "" without bars.
func runSpan(run *strategyRun, utc bool) string {
	if run == nil || len(run.Bars) == 0 {
		return ""
	}
	day := func(sec int64) string {
		t := time.Unix(sec, 0)
		if utc {
			t = t.UTC()
		}
		return t.Format("Jan 2, 2006")
	}
	return day(run.Bars[0].Time) + " — " + day(run.Bars[len(run.Bars)-1].Time)
}

// strategyChoices is the head's menu for the chart's strategy name: it first, then the examples and the
// saved strategies with another name.
func (s *Shell) strategyChoices(name string) []testerChoice {
	out := []testerChoice{{name: name}}
	ex := backtest.ExampleStrategies()
	for _, n := range ex.Keys() {
		if o, ok := backtest.Prop(ex, n).(*backtest.Object); ok && n != name {
			out = append(out, testerChoice{n, o})
		}
	}
	saved := s.savedStrategies()
	for _, n := range saved.Keys() {
		if o, ok := backtest.Prop(saved, n).(*backtest.Object); ok && n != name && !slices.ContainsFunc(out, func(c testerChoice) bool { return c.name == n }) {
			out = append(out, testerChoice{n, o})
		}
	}
	return out
}

// toneColor is a tone's colour.
func (s *Shell) toneColor(t tone) color.NRGBA {
	switch t {
	case toneUp:
		return s.th.Up
	case toneDown:
		return s.th.Down
	}
	return s.th.Text
}

// layoutTester draws the tab's body: the head, the tabs and the selected tab's part of the report.
func (s *Shell) layoutTester(gtx layout.Context) layout.Dimensions {
	t, th := &s.tester, s.th
	size := gtx.Constraints.Max
	dp := gtx.Dp
	ind, has := s.strategyStudy()
	if !has {
		return layout.Dimensions{Size: size}
	}
	st := &s.slot.strat
	run := st.run
	if !t.holdSet {
		t.hold.Value, t.holdSet = true, true
	}
	t.hold.Label = buyHoldName
	s.testerEvents(gtx, ind.UID)

	// The head.
	name := strategyName(ind)
	// The menu is made again when the saved strategies change, which the state's subscription counts.
	if key := name + "\x00" + strconv.FormatUint(s.picker.srcVersion, 10) + "\x00" + strconv.FormatUint(s.stratsVer.Load(), 10); key != t.menuFor || len(t.menu) == 0 {
		t.menuFor, t.menu = key, s.strategyChoices(name)
		t.strategy.Options = t.strategy.Options[:0]
		for _, c := range t.menu {
			t.strategy.Options = append(t.strategy.Options, c.name)
		}
		t.strategy.Value = 0
	}
	head := dp(testerHeadH)
	hgtx := gtx
	hgtx.Constraints = layout.Constraints{Max: image.Pt(size.X, head)}
	x := dp(testerPad)
	put := func(w layout.Widget) int {
		m := op.Record(gtx.Ops)
		d := w(hgtx)
		c := m.Stop()
		at := op.Offset(image.Pt(x, (head-d.Size.Y)/2)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		at.Pop()
		x += d.Size.X + dp(testerPad)
		return d.Size.X
	}
	t.strategy.Size, t.strategy.Tip = kit.Compact, kit.Tip{Name: "Strategy", Side: kit.Above}
	put(func(gtx layout.Context) layout.Dimensions { return t.strategy.Layout(gtx, th) })
	t.settings.Kind, t.settings.Icon, t.settings.Size = kit.Ghost, icons.Settings, kit.Compact
	t.settings.Tip = kit.Tip{Name: testerSettingsName, Side: kit.Above}
	put(func(gtx layout.Context) layout.Dimensions { return t.settings.Layout(gtx, th) })
	if span := runSpan(run, s.shown.UTC); span != "" {
		put(func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, span, kit.Body, th.Muted) })
	}
	put(func(gtx layout.Context) layout.Dimensions { return t.hold.Layout(gtx, th) })
	t.recalculating = run != nil && !run.key.sameReport(st.want)
	if t.recalculating {
		put(func(gtx layout.Context) layout.Dimensions {
			return th.Label(gtx, testerRecalculating, kit.Body, th.Muted)
		})
	}
	// At the right: the export, and the PTQ check when the binary has PTQ.
	right := size.X - dp(testerPad)
	putRight := func(w layout.Widget) {
		m := op.Record(gtx.Ops)
		d := w(hgtx)
		c := m.Stop()
		right -= d.Size.X
		if right >= x {
			at := op.Offset(image.Pt(right, (head-d.Size.Y)/2)).Push(gtx.Ops)
			c.Add(gtx.Ops)
			at.Pop()
		}
		right -= dp(testerPad)
	}
	if s.hasFiles() {
		t.export.Label, t.export.Options, t.export.Value, t.export.Size = testerExportName, []string{exportTradesRow}, -1, kit.Compact
		t.export.Disabled = run == nil || run.Result == nil
		putRight(func(gtx layout.Context) layout.Dimensions { return t.export.Layout(gtx, th) })
	}
	if s.hasPTQ() {
		t.ptq.Label, t.ptq.Size = ptqCheckName, kit.Compact
		t.ptq.Disabled = run == nil || run.Result == nil
		putRight(func(gtx layout.Context) layout.Dimensions { return t.ptq.Layout(gtx, th) })
	}

	// The tabs.
	t.tabs.Labels = testerTabs
	tgtx := gtx
	tgtx.Constraints = layout.Exact(image.Pt(max(0, size.X-2*dp(testerPad)), size.Y))
	at := op.Offset(image.Pt(dp(testerPad), head)).Push(gtx.Ops)
	tabsH := t.tabs.Layout(tgtx, th).Size.Y
	at.Pop()

	// The body.
	top := head + tabsH
	body := image.Rect(0, top, size.X, size.Y)
	if body.Dy() <= 0 {
		return layout.Dimensions{Size: size}
	}
	defer clip.Rect(body).Push(gtx.Ops).Pop()
	defer op.Offset(body.Min).Push(gtx.Ops).Pop()
	bgtx := gtx
	bgtx.Constraints = layout.Exact(body.Size())
	switch {
	case t.tabs.Selected == tabQuant:
		s.layoutQuantTab(bgtx, run)
	case run == nil:
		s.testerMessage(bgtx, testerRunning, th.Muted)
	case run.Err != nil:
		s.testerMessage(bgtx, run.Err.Error(), th.Down)
	default:
		s.testerRows(run)
		switch t.tabs.Selected {
		case tabMetrics:
			s.layoutMetrics(bgtx, run)
		case tabPerformance:
			s.layoutReportRows(bgtx, &t.perf, t.perfRows, 0)
		case tabTradesAnalysis:
			s.layoutTradesAnalysis(bgtx)
		case tabTrades:
			s.layoutTrades(bgtx)
		}
		// The old report dimmed while it waits for other settings or another strategy; not for a replay's
		// step, which would have it blink at each one.
		if t.recalculating && (run.key.uid != st.want.uid || run.key.id != st.want.id || run.key.params != st.want.params) {
			kit.Fill(gtx, image.Rectangle{Max: body.Size()}, 0, color.NRGBA{R: th.Bg.R, G: th.Bg.G, B: th.Bg.B, A: 0x99})
		}
	}
	return layout.Dimensions{Size: size}
}

// testerEvents does what the head's controls were asked since the last frame.
func (s *Shell) testerEvents(gtx layout.Context, uid *string) {
	t := &s.tester
	if t.strategy.Changed(gtx) {
		if k := t.strategy.Value; k > 0 && k < len(t.menu) && t.menu[k].strat != nil {
			s.addStrategy(t.menu[k].name, t.menu[k].strat)
		}
		t.strategy.Value = 0
	}
	if t.settings.Clicked(gtx) && uid != nil {
		s.openStrategyDialog(s.slot, *uid)
	}
	if t.hold.Changed(gtx) {
		gtx.Execute(op.InvalidateCmd{})
	}
	if t.export.Changed(gtx) {
		t.export.Value = -1
		s.exportTrades()
	}
	if t.ptq.Clicked(gtx) && uid != nil {
		s.checkWithPTQ(*uid)
	}
	if i, ok := t.trades.Clicked(gtx); ok {
		if run := s.slot.strat.run; run != nil && run.Result != nil {
			s.showTrade(len(listedTrades(run.Result)) - 1 - i)
		}
	}
}

// testerRows makes the tabs' rows of run, once for each run.
func (s *Shell) testerRows(run *strategyRun) {
	t := &s.tester
	if t.rowsFor == run {
		return
	}
	t.rowsFor = run
	t.tiles, t.perfRows, t.analysisRows = metricTiles(run), performanceRows(run), tradesAnalysisRows(run)
	t.bins = pnlBins(run.Result.Trades)
	list := listedTrades(run.Result)
	n := len(list)
	t.cells = make([][2][]string, n)
	for i := range t.cells { // newest first
		k := n - 1 - i
		t.cells[i] = tradeCells(list[k], k+1, run.Tf, s.shown.UTC)
	}
}

// openSignal is the signal of an open trade's exit line, as TradingView's list has it.
const openSignal = "Open"

// listedTrades is the List of trades' trades, oldest first: the closed ones, then the open one, if there is
// one, with its exit line's signal saying it is open.
func listedTrades(r *backtest.Result) []backtest.Trade {
	if r == nil {
		return nil
	}
	if r.Open == nil {
		return r.Trades
	}
	o := *r.Open
	o.ExitReason = openSignal
	return append(slices.Clip(r.Trades), o)
}

// testerMessage writes one sentence in the body's middle.
func (s *Shell) testerMessage(gtx layout.Context, text string, col color.NRGBA) {
	size := gtx.Constraints.Max
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*gtx.Dp(testerPad)), size.Y)}
	m := op.Record(gtx.Ops)
	d := s.th.Wrapped(lgtx, text, kit.Roomy, col)
	c := m.Stop()
	defer op.Offset(image.Pt((size.X-d.Size.X)/2, max(0, (size.Y-d.Size.Y)/2))).Push(gtx.Ops).Pop()
	c.Add(gtx.Ops)
}

// layoutMetrics draws the Metrics tab: the key numbers in tiles, the line that says the run's costs and
// fills, and the equity chart in what is left.
func (s *Shell) layoutMetrics(gtx layout.Context, run *strategyRun) {
	t, th := &s.tester, s.th
	size := gtx.Constraints.Max
	dp := gtx.Dp
	pad, tile, tileH := dp(testerPad), dp(testerTile), dp(testerTileH)
	// As many tiles in a row as fit; with room for one row only when the panel is low.
	perRow := max(1, (size.X-2*pad)/tile)
	rows := (len(t.tiles) + perRow - 1) / perRow
	if rows*tileH+dp(testerNote)+dp(testerEquity) > size.Y {
		rows = min(rows, max(1, (size.Y-dp(testerNote)-dp(testerEquity))/tileH))
	}
	for i, m := range t.tiles {
		if i/perRow >= rows {
			break
		}
		at := op.Offset(image.Pt(pad+(i%perRow)*tile, 6+(i/perRow)*tileH)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(tile-pad, tileH)}
		y := th.Label(lgtx, m.Label, kit.Small, th.Muted).Size.Y + dp(2)
		v := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		y += th.Label(lgtx, m.Value, kit.Large, s.toneColor(m.Tone)).Size.Y
		v.Pop()
		if m.Sub != "" {
			sub := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			th.Label(lgtx, m.Sub, kit.Small, th.Muted)
			sub.Pop()
		}
		at.Pop()
	}
	y := 6 + rows*tileH
	note := run.Result.Stats.FeesAndSlippage
	if f := run.Result.Stats.Fills; f != "" {
		note += " · " + f
	}
	note = strconv.Itoa(len(run.Bars)) + " bars · " + note
	if run.Note != "" {
		note += " · " + run.Note
	}
	ngtx := gtx
	ngtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad), dp(testerNote))}
	nat := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
	th.Label(ngtx, note, kit.Small, th.Muted)
	nat.Pop()
	y += dp(testerNote)
	if size.Y-y < dp(40) {
		return
	}
	t.equity.show(s, run, t.hold.Value)
	egtx := gtx
	egtx.Constraints = layout.Exact(image.Pt(size.X, size.Y-y))
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: egtx.Constraints.Max}.Push(gtx.Ops).Pop()
	t.equity.Layout(egtx)
}

// layoutReportRows draws rows as a table from y down: a name and a number for all trades, for the long ones
// and for the short ones.
func (s *Shell) layoutReportRows(gtx layout.Context, tb *kit.Table, rows []reportRow, y int) {
	th := s.th
	if len(tb.Cols) == 0 {
		tb.Cols = []kit.Col{{Title: ""}, {Title: "All", Width: testerValues, Right: true}, {Title: "Long", Width: testerValues, Right: true}, {Title: "Short", Width: testerValues, Right: true}}
		tb.Header, tb.SortBy = true, -1
	}
	tb.Selected = -1
	size := gtx.Constraints.Max
	if size.Y <= y {
		return
	}
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, size.Y-y))
	tb.Layout(gtx, th, len(rows), func(gtx layout.Context, row, col int, _ kit.RowState) layout.Dimensions {
		r := rows[row]
		if col == 0 {
			return th.Label(gtx, r.Label, kit.Body, th.Text)
		}
		v := [...]string{r.All, r.Long, r.Short}[col-1]
		return th.Label(gtx, v, kit.Body, s.toneColor(textTone(v)))
	})
}

// layoutTradesAnalysis draws the Trades analysis tab: the rows, and at their right, where the panel is wide
// enough for both, the distribution of the trades' returns as columns, losses in the down colour and gains
// in the up colour.
func (s *Shell) layoutTradesAnalysis(gtx layout.Context) {
	t, th := &s.tester, s.th
	dp := gtx.Dp
	size := gtx.Constraints.Max
	pad := dp(testerPad)
	wide := 0
	if len(t.bins) > 0 && size.X >= dp(testerBinsFrom) && size.Y >= dp(testerBinsLeast) {
		wide = min(dp(testerBinsW), size.X*2/5)
	}
	tgtx := gtx
	tgtx.Constraints = layout.Exact(image.Pt(size.X-wide, size.Y))
	s.layoutReportRows(tgtx, &t.analysis, t.analysisRows, 0)
	if wide == 0 {
		return
	}
	defer op.Offset(image.Pt(size.X-wide, 0)).Push(gtx.Ops).Pop()
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(wide-2*pad, size.Y)}
	at := op.Offset(image.Pt(pad, dp(6))).Push(gtx.Ops)
	title := th.Label(lgtx, binsTitle, kit.Small, th.Muted).Size.Y
	at.Pop()
	top := dp(6) + title + dp(6)
	height := size.Y - top - dp(24)
	if height < dp(20) {
		return
	}
	most := 0
	for _, b := range t.bins {
		most = max(most, b.Count)
	}
	w := min(dp(testerBinsMax), max(2, (wide-2*pad)/len(t.bins)))
	every := max(1, (dp(40)+w-1)/w) // a label under every column that has the room
	for i, b := range t.bins {
		col := th.Up
		if b.To <= 0 {
			col = th.Down
		}
		if b.Count > 0 {
			h := max(1, height*b.Count/max(most, 1))
			kit.Fill(gtx, image.Rect(pad+i*w+1, top+height-h, pad+(i+1)*w-1, top+height), 0, col)
		}
		if i%every == 0 {
			lat := op.Offset(image.Pt(pad+i*w, top+height+dp(4))).Push(gtx.Ops)
			th.Label(lgtx, backtest.NumString(b.From), kit.Tiny, th.Muted)
			lat.Pop()
		}
	}
	kit.Fill(gtx, image.Rect(pad, top+height, pad+len(t.bins)*w, top+height+1), 0, th.Border)
}

// layoutTrades draws the List of trades: a row for each trade, the newest first, with its exit on a line over
// its entry, as TradingView's.
func (s *Shell) layoutTrades(gtx layout.Context) {
	t, th := &s.tester, s.th
	if len(t.trades.Cols) == 0 {
		widths := []int{76, 96, 144, 0, 100, 96, 108, 56}
		for i, title := range tradeColumns {
			t.trades.Cols = append(t.trades.Cols, kit.Col{Title: title, Width: unit.Dp(widths[i]), Right: i >= 4})
		}
		t.trades.Header, t.trades.SortBy, t.trades.RowHeight = true, -1, 2*testerTradeLine+1
	}
	t.trades.Selected = -1
	t.trades.Layout(gtx, th, len(t.cells), func(gtx layout.Context, row, col int, _ kit.RowState) layout.Dimensions {
		lines := &t.cells[row]
		c := th.Text
		if col == 6 {
			c = s.toneColor(textTone(lines[0][6]))
		}
		height := gtx.Constraints.Max.Y
		// Each line in the middle of its half of the row, or a value for the whole trade in the middle of both,
		// and in a column of numbers each line at the right.
		var calls [2]op.CallOp
		var dims [2]layout.Dimensions
		width := 0
		for k := range lines {
			rec := op.Record(gtx.Ops)
			dims[k] = th.Label(gtx, lines[k][col], kit.Body, c)
			calls[k] = rec.Stop()
			width = max(width, dims[k].Size.X)
		}
		right := t.trades.Cols[col].Right
		for k := range lines {
			y := k*height/2 + (height/2-dims[k].Size.Y)/2
			if lines[1][col] == "" {
				if k == 1 {
					break
				}
				y = (height - dims[k].Size.Y) / 2
			}
			x := 0
			if right {
				x = width - dims[k].Size.X
			}
			at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			calls[k].Add(gtx.Ops)
			at.Pop()
		}
		return layout.Dimensions{Size: image.Pt(width, height)}
	})
}

// showTrade shows trade i's entry bar on the chart the shell works on.
func (s *Shell) showTrade(i int) {
	run := s.slot.strat.run
	if run == nil || run.Result == nil {
		return
	}
	list := listedTrades(run.Result)
	if i < 0 || i >= len(list) {
		return
	}
	s.chart.GoToNearest(list[i].EntryTime)
	s.cfg.Wake()
}

// exportTrades saves the report's trades as today's CSV, under today's name ("BTCUSDT-1h-trades.csv"),
// through the binary's Files, and says where the file went.
func (s *Shell) exportTrades() {
	run := s.testerRun()
	if run == nil || run.Result == nil || !s.hasFiles() {
		return
	}
	name := ticker(run.Symbol) + "-" + run.Tf + "-trades.csv"
	data := []byte(backtest.TradesCSV(listedTrades(run.Result)))
	files := s.cfg.Files
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
		defer cancel()
		where, err := files.Save(ctx, name, data)
		if err != nil {
			s.Toast("The trades weren't saved: "+err.Error(), kit.Failure, 0)
			return
		}
		s.Toast("Saved "+where, kit.Info, 0)
	}()
}
