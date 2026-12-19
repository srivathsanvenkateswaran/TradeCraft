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
// The report is one page that scrolls: four cards with the key numbers, the equity chart, then All metrics,
// Performance and Trades analysis as tables with a column for all trades, for the long ones and for the short
// ones. The head's switch shows the list of trades in its place, or the quant checks. The head has the
// strategy's menu, its settings button, the switch, the range the run covers, Buy & hold and the export.
//
// The lengths, the names and the colours here are TradeCraft's own, in the kit's sizes: the page's order of
// parts is the usual one for a strategy report, and none of it is a measurement of another product.

// testerTabID is the Strategy Tester's tab of the bottom panel.
const testerTabID = "tester"

// testerViews is what the head's switch shows: the report's page, the list of trades and the quant checks.
var testerViews = []string{"Report", "List of trades", "Quant checks"}

const (
	viewReport = iota
	viewTrades
	viewQuant
)

// The report's lengths in dp, TradeCraft's own.
const (
	testerPad      = 12  // at the body's sides, and between the head's controls
	testerHeadH    = 44  // the head's row
	testerCardW    = 196 // a card of the report: its width at most, and testerCardH high
	testerCardH    = 68
	testerCardGap  = 8
	testerCardR    = 6   // its corners
	testerNote     = 28  // the line under the cards that says the costs and the fills
	testerEquity   = 200 // the equity chart
	testerTitleH   = 40  // a section's title
	testerHeadRow  = 28  // a table's row of titles
	testerRow      = 30  // a table's row, with the line above it
	testerValues   = 104 // a column of numbers
	testerBinsH    = 120 // the distribution of returns under Trades analysis
	testerBinsMax  = 28  // how wide one of its columns is at most
	testerTradeRow = 44  // a row of the list of trades, with the line above it
	testerGear     = 28  // the settings button
)

// The sections' titles.
const (
	metricsTitle     = "All metrics"
	performanceTitle = "Performance"
	analysisTitle    = "Trades analysis"
	noTrades         = "This run made no trades"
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
	view     int // one of testerViews
	views    [3]kit.Button
	strategy kit.Select // the head's menu: the chart's strategy, then the others there are
	menu     []testerChoice
	menuFor  string // the strategy the menu was made for, and the saved ones' count
	settings kit.Button
	hold     kit.Checkbox
	holdSet  bool
	export   kit.Select
	ptq      kit.Button

	page         kit.ScrollArea // the report's page
	trades       kit.Table
	rowsFor      *strategyRun // the run the rows below were made of
	cards        []summaryCard
	metricRows   []reportRow
	perfRows     []reportRow
	analysisRows []reportRow
	bins         []pnlBin
	lines        []tradeLine    // the list of trades, newest first
	expanded     map[int64]bool // the trades whose orders show, by their entry's time
	flat         []tradeAt      // the list's rows: a trade's, then its orders while it is expanded

	equity equityChart

	quantRun    kit.Button
	quantScroll kit.List

	// recalculating is whether the report shown is waiting for a run for other settings, another strategy or
	// a moved replay cut, as of the last frame.
	recalculating bool
}

// tradeAt is a row of the list of trades: line's own with order -1, or one of its orders.
type tradeAt struct{ line, order int }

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

// layoutTester draws the tab's body: the head, and under it the report's page, the list of trades or the
// quant checks, as the head's switch says.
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
	// The switch: one row of choices, without room between them.
	for i := range t.views {
		b := &t.views[i]
		b.Kind, b.Label, b.On = kit.Segment, testerViews[i], t.view == i
		w := put(func(gtx layout.Context) layout.Dimensions { return b.Layout(gtx, th) })
		if i < len(t.views)-1 && w > 0 {
			x -= dp(testerPad)
		}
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
	// Between them, in the room that is left: the run's range, Buy & hold and the cue of a run in flight.
	// Where not all fit the range goes first, then the cue; each keeps its place.
	t.recalculating = run != nil && !run.key.sameReport(st.want)
	type part struct {
		call  op.CallOp
		dims  layout.Dimensions
		there bool
	}
	measure := func(on bool, w layout.Widget) part {
		if !on {
			return part{}
		}
		m := op.Record(gtx.Ops)
		d := w(hgtx)
		return part{m.Stop(), d, true}
	}
	span := runSpan(run, s.shown.UTC)
	parts := [...]part{
		measure(span != "", func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, span, kit.Body, th.Muted) }),
		measure(true, func(gtx layout.Context) layout.Dimensions { return t.hold.Layout(gtx, th) }),
		measure(t.recalculating, func(gtx layout.Context) layout.Dimensions {
			return th.Label(gtx, testerRecalculating, kit.Body, th.Muted)
		}),
	}
	room := right - x
	for _, k := range [...]int{1, 2, 0} { // by what matters most
		if p := &parts[k]; p.there {
			if w := p.dims.Size.X + dp(testerPad); w <= room {
				room -= w
			} else {
				p.there = false
			}
		}
	}
	for _, p := range parts {
		if p.there {
			at := op.Offset(image.Pt(x, (head-p.dims.Size.Y)/2)).Push(gtx.Ops)
			p.call.Add(gtx.Ops)
			at.Pop()
			x += p.dims.Size.X + dp(testerPad)
		}
	}

	// The body.
	body := image.Rect(0, head, size.X, size.Y)
	if body.Dy() <= 0 {
		return layout.Dimensions{Size: size}
	}
	defer clip.Rect(body).Push(gtx.Ops).Pop()
	defer op.Offset(body.Min).Push(gtx.Ops).Pop()
	bgtx := gtx
	bgtx.Constraints = layout.Exact(body.Size())
	switch {
	case t.view == viewQuant:
		s.layoutQuantTab(bgtx, run)
	case run == nil:
		s.testerMessage(bgtx, testerRunning, th.Muted)
	case run.Err != nil:
		s.testerMessage(bgtx, run.Err.Error(), th.Down)
	default:
		s.testerRows(run)
		if t.view == viewTrades {
			s.layoutTrades(bgtx)
		} else {
			s.layoutReport(bgtx, run)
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
	for i := range t.views {
		if t.views[i].Clicked(gtx) {
			t.view = i
		}
	}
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
	for {
		i, ok := t.trades.Clicked(gtx)
		if !ok {
			break
		}
		s.tradeClicked(i)
	}
}

// tradeClicked does what a click on row i of the list of trades asks: a trade's row shows or hides its orders
// and shows its entry's bar on the chart, an order's row shows that order's bar.
func (s *Shell) tradeClicked(i int) {
	t := &s.tester
	if i < 0 || i >= len(t.flat) {
		return
	}
	at := t.flat[i]
	l := &t.lines[at.line]
	if at.order >= 0 {
		s.chart.GoToNearest(l.Orders[at.order].Time)
		s.cfg.Wake()
		return
	}
	if t.expanded == nil {
		t.expanded = map[int64]bool{}
	}
	if key := l.Trade.EntryTime; t.expanded[key] {
		delete(t.expanded, key)
	} else {
		t.expanded[key] = true
	}
	t.flatten()
	s.showTrade(l.N - 1)
}

// flatten makes the list's rows of its trades and of the orders of those that are expanded.
func (t *testerTab) flatten() {
	t.flat = t.flat[:0]
	for i := range t.lines {
		t.flat = append(t.flat, tradeAt{i, -1})
		if t.expanded[t.lines[i].Trade.EntryTime] {
			for k := range t.lines[i].Orders {
				t.flat = append(t.flat, tradeAt{i, k})
			}
		}
	}
}

// testerRows makes the report's rows of run, once for each run.
func (s *Shell) testerRows(run *strategyRun) {
	t := &s.tester
	if t.rowsFor == run {
		return
	}
	t.rowsFor = run
	t.cards, t.metricRows, t.perfRows, t.analysisRows = summaryCards(run), metricRows(run), performanceRows(run), tradesAnalysisRows(run)
	t.bins = pnlBins(run.Result.Trades)
	list := listedTrades(run.Result)
	n := len(list)
	t.lines = make([]tradeLine, n)
	for i := range t.lines { // newest first
		k := n - 1 - i
		t.lines[i] = tradeRow(list[k], k+1, run.Result.Open != nil && k == n-1, run.Tf, s.shown.UTC)
	}
	t.flatten()
}

// openSignal is an open trade's exit signal in the export.
const openSignal = "Open"

// listedTrades is the list's trades, oldest first: the closed ones, then the open one, if there is one, with
// its exit's signal saying it is open.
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

// textAt writes text in the middle of a row h high at y: from x on, or up to x when right is set.
func (s *Shell) textAt(gtx layout.Context, x, y, h int, text string, st kit.TextStyle, col color.NRGBA, right bool) layout.Dimensions {
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, h)}
	m := op.Record(gtx.Ops)
	d := s.th.Label(lgtx, text, st, col)
	c := m.Stop()
	if right {
		x -= d.Size.X
	}
	at := op.Offset(image.Pt(x, y+(h-d.Size.Y)/2)).Push(gtx.Ops)
	c.Add(gtx.Ops)
	at.Pop()
	return d
}

// layoutReport draws the report's page, which scrolls: the cards, the line that says the run's costs and
// fills, the equity chart, and the three tables with the distribution of returns after the last.
func (s *Shell) layoutReport(gtx layout.Context, run *strategyRun) {
	t := &s.tester
	t.equity.show(s, run, t.hold.Value)
	height := s.reportPage(gtx, run, 0, false)
	t.page.Layout(gtx, s.th, height, func(pgtx layout.Context, top int) {
		pgtx.Constraints.Max = image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
		s.reportPage(pgtx, run, top, true)
	})
}

// reportPage is the page's height in device pixels, and draws the parts of it that are in view from top
// when draw is set.
func (s *Shell) reportPage(gtx layout.Context, run *strategyRun, top int, draw bool) int {
	t, th := &s.tester, s.th
	dp := gtx.Dp
	width, view := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	pad := dp(testerPad)
	inner := max(0, width-2*pad)
	seen := func(y, h int) bool { return draw && y+h > top && y < top+view }

	// The cards: four in a row where they fit, each as wide as the room gives it up to testerCardW.
	y := dp(8)
	gap, cardH := dp(testerCardGap), dp(testerCardH)
	perRow := 4
	for perRow > 1 && (inner-(perRow-1)*gap)/perRow < dp(120) {
		perRow /= 2
	}
	cardW := min(dp(testerCardW), max(0, (inner-(perRow-1)*gap)/perRow))
	for i, c := range t.cards {
		r := image.Rect(0, 0, cardW, cardH).Add(image.Pt(pad+(i%perRow)*(cardW+gap), y+(i/perRow)*(cardH+gap)))
		if !seen(r.Min.Y, cardH) {
			continue
		}
		kit.Border(gtx, r, dp(testerCardR), th.Border)
		cgtx := gtx
		cgtx.Constraints.Max.X = cardW - 2*pad
		at := op.Offset(r.Min.Add(image.Pt(pad, dp(10)))).Push(gtx.Ops)
		line := th.Label(cgtx, c.Label, kit.Small, th.Muted).Size.Y
		v := op.Offset(image.Pt(0, line+dp(6))).Push(gtx.Ops)
		d := th.Label(cgtx, c.Value, kit.Large, s.toneColor(c.Tone))
		if c.Sub != "" {
			sgtx := cgtx
			sgtx.Constraints.Max.X = max(0, cardW-2*pad-d.Size.X-dp(8))
			m := op.Record(gtx.Ops)
			sd := th.Label(sgtx, c.Sub, kit.Small, s.toneColor(c.Tone))
			call := m.Stop()
			sub := op.Offset(image.Pt(d.Size.X+dp(8), d.Size.Y-sd.Size.Y-dp(1))).Push(gtx.Ops)
			call.Add(gtx.Ops)
			sub.Pop()
		}
		v.Pop()
		at.Pop()
	}
	rows := (len(t.cards) + perRow - 1) / perRow
	y += rows*cardH + max(0, rows-1)*gap

	// The run's bars, costs and fills.
	if h := dp(testerNote); seen(y, h) {
		note := run.Result.Stats.FeesAndSlippage
		if f := run.Result.Stats.Fills; f != "" {
			note += " · " + f
		}
		note = strconv.Itoa(len(run.Bars)) + " bars · " + note
		if run.Note != "" {
			note += " · " + run.Note
		}
		ngtx := gtx
		ngtx.Constraints.Max.X = inner
		s.textAt(ngtx, pad, y, h, note, kit.Small, th.Muted, false)
	}
	y += dp(testerNote)

	// The equity chart.
	if h := dp(testerEquity); seen(y, h) {
		egtx := gtx
		egtx.Constraints = layout.Exact(image.Pt(width, h))
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		cl := clip.Rect{Max: egtx.Constraints.Max}.Push(gtx.Ops)
		t.equity.Layout(egtx)
		cl.Pop()
		at.Pop()
	}
	y += dp(testerEquity)

	// The tables.
	title, headRow, row, values := dp(testerTitleH), dp(testerHeadRow), dp(testerRow), dp(testerValues)
	values = min(values, inner/4)
	right := func(k int) int { return width - pad - (2-k)*values }
	table := func(name string, list []reportRow) {
		if seen(y, title) {
			s.textAt(gtx, pad, y, title, name, kit.Emphasis, th.Text, false)
		}
		y += title
		if seen(y, headRow) {
			for k, c := range [...]string{"All", "Long", "Short"} {
				s.textAt(gtx, right(k), y, headRow, c, kit.Small, th.Muted, true)
			}
		}
		y += headRow
		for _, r := range list {
			if seen(y, row) {
				kit.Fill(gtx, image.Rect(pad, y, width-pad, y+1), 0, th.Border)
				lgtx := gtx
				lgtx.Constraints.Max.X = max(0, inner-3*values)
				s.textAt(lgtx, pad, y+1, row-1, r.Label, kit.Body, th.Text, false)
				for k, v := range [...]string{r.All, r.Long, r.Short} {
					s.textAt(gtx, right(k), y+1, row-1, v, kit.Body, s.toneColor(textTone(v)), true)
				}
			}
			y += row
		}
		if draw {
			kit.Fill(gtx, image.Rect(pad, y, width-pad, y+1), 0, th.Border)
		}
	}
	table(metricsTitle, t.metricRows)
	table(performanceTitle, t.perfRows)
	table(analysisTitle, t.analysisRows)

	// The distribution of the trades' returns: losses in the down colour, gains in the up colour.
	if len(t.bins) > 0 {
		if seen(y, title) {
			s.textAt(gtx, pad, y, title, binsTitle, kit.Small, th.Muted, false)
		}
		y += title
		height := dp(testerBinsH)
		if seen(y, height+dp(24)) {
			most := 0
			for _, b := range t.bins {
				most = max(most, b.Count)
			}
			w := min(dp(testerBinsMax), max(2, inner/len(t.bins)))
			every := max(1, (dp(40)+w-1)/w) // a label under every column that has the room
			for i, b := range t.bins {
				col := th.Up
				if b.To <= 0 {
					col = th.Down
				}
				if b.Count > 0 {
					h := max(1, height*b.Count/max(most, 1))
					kit.Fill(gtx, image.Rect(pad+i*w+1, y+height-h, pad+(i+1)*w-1, y+height), 0, col)
				}
				if i%every == 0 {
					s.textAt(gtx, pad+i*w, y+height+dp(4), dp(16), backtest.NumString(b.From), kit.Tiny, th.Muted, false)
				}
			}
			kit.Fill(gtx, image.Rect(pad, y+height, pad+len(t.bins)*w, y+height+1), 0, th.Border)
		}
		y += height + dp(24)
	}
	return y + pad
}

// layoutTrades draws the list of trades: a row for each trade, the newest first, and under an expanded one
// its orders.
func (s *Shell) layoutTrades(gtx layout.Context) {
	t, th := &s.tester, s.th
	if len(t.lines) == 0 {
		s.testerMessage(gtx, noTrades, th.Muted)
		return
	}
	if len(t.trades.Cols) == 0 {
		widths := []int{124, 84, 0, 0, 132, 124, 96}
		for i, title := range tradeColumns {
			t.trades.Cols = append(t.trades.Cols, kit.Col{Title: title, Width: unit.Dp(widths[i]), Right: i >= 4})
		}
		t.trades.Header, t.trades.SortBy, t.trades.RowHeight = true, -1, testerTradeRow
	}
	t.trades.Selected = -1
	dp := gtx.Dp
	t.trades.Layout(gtx, th, len(t.flat), func(gtx layout.Context, row, col int, _ kit.RowState) layout.Dimensions {
		at := t.flat[row]
		l := &t.lines[at.line]
		gtx.Constraints.Min = image.Point{}
		if at.order >= 0 {
			// An order: what it did, when, its signal, how much it traded and its price, in the muted colour.
			o := l.Orders[at.order]
			text := [...]string{"", o.Side, o.When, o.Signal, o.Qty, o.Price, ""}[col]
			if col == 0 || text == "" {
				return layout.Dimensions{}
			}
			return th.Label(gtx, text, kit.Small, th.Muted)
		}
		text := l.Cells[col]
		switch col {
		case 0:
			// The mark that says whether the orders show, then the number and the side.
			mark := icons.ChevronRight
			if t.expanded[l.Trade.EntryTime] {
				mark = icons.ChevronDown
			}
			box := dp(16)
			h := max(box, th.Measure(gtx, text, kit.Body).Y)
			ic := op.Offset(image.Pt(0, (h-box)/2)).Push(gtx.Ops)
			mark.Draw(gtx, 16, th.Muted)
			ic.Pop()
			lgtx := gtx
			lgtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-box-dp(6))
			d := s.textAt(lgtx, box+dp(6), 0, h, text, kit.Body, th.Text, false)
			return layout.Dimensions{Size: image.Pt(box+dp(6)+d.Size.X, h)}
		case 1:
			// The status on a tint of its colour.
			tn := th.Muted
			switch text {
			case statusWin:
				tn = th.Up
			case statusLoss:
				tn = th.Down
			}
			size := th.Measure(gtx, text, kit.Small)
			r := image.Rect(0, 0, size.X+dp(12), size.Y+dp(4))
			kit.Fill(gtx, r, dp(4), color.NRGBA{R: tn.R, G: tn.G, B: tn.B, A: 0x2e})
			s.textAt(gtx, dp(6), 0, r.Dy(), text, kit.Small, tn, false)
			return layout.Dimensions{Size: r.Size()}
		case 4:
			// The quantity over the entry's value.
			m := op.Record(gtx.Ops)
			a := th.Label(gtx, text, kit.Body, th.Text)
			ca := m.Stop()
			m = op.Record(gtx.Ops)
			b := th.Label(gtx, l.Value, kit.Small, th.Muted)
			cb := m.Stop()
			w := max(a.Size.X, b.Size.X)
			st := op.Offset(image.Pt(w-a.Size.X, 0)).Push(gtx.Ops)
			ca.Add(gtx.Ops)
			st.Pop()
			st = op.Offset(image.Pt(w-b.Size.X, a.Size.Y)).Push(gtx.Ops)
			cb.Add(gtx.Ops)
			st.Pop()
			return layout.Dimensions{Size: image.Pt(w, a.Size.Y+b.Size.Y)}
		case 5, 6:
			return th.Label(gtx, text, kit.Body, s.toneColor(textTone(text)))
		}
		return th.Label(gtx, text, kit.Body, th.Text)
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
