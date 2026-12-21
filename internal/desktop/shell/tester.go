package shell

import (
	"context"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The Strategy Tester: a tab of the bottom panel, in the strip while the active chart has a strategy and
// opened when one is added (overview, decision 3). It shows that chart's report (strategy_run.go); another
// chart made active shows its own, and each desktop tab has its own panel.
//
// The overview is one page that scrolls, as TradingView's is: the chart in a card with a switch between the
// equity, the cumulative PnL and the drawdown, four cards with the key numbers, All metrics, which opens a
// table with a column for all trades, for the long ones and for the short ones, then Performance analysis
// and Trades analysis. The head's switch shows the list of trades in its place. The head has that switch,
// the range the run covers, the capital, the settings button and, TradeCraft's own, the strategy's menu,
// the quant checks, the PTQ check and the export. The page and the list are in testerpage.go.

// testerTabID is the Strategy Tester's tab of the bottom panel.
const testerTabID = "tester"

// testerViews is what the head shows: the overview's page, the list of trades and the quant checks.
var testerViews = []string{"Overview", "List of trades", "Quant checks"}

const (
	viewReport = iota
	viewTrades
	viewQuant
)

// The head's lengths in dp: TradingView's toolbar (measurements 49.13).
const (
	testerPad   = 12 // (P) between TradeCraft's own controls of the head
	testerHeadH = 52 // the head's row, with its controls' middle 25 from its top
	tlHeadMid   = 25
	tlButton    = 38 // one of its buttons, with corners of 10
)

// The head's own words.
const (
	testerSettingsName = "Strategy settings"
	testerExportName   = "Export"
	exportTradesRow    = "Export trades (CSV)"
	buyHoldName        = "Buy & hold"
	tlCapitalName      = "Initial capital"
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
	views    [2]kit.Area
	quant    kit.Button
	capital  kit.Area
	strategy kit.Select // the head's menu: the chart's strategy, then the others there are
	menu     []testerChoice
	menuFor  string // the strategy the menu was made for, and the saved ones' count
	settings kit.Area
	hold     kit.Checkbox
	holdSet  bool
	export   kit.Select
	ptq      kit.Button

	page        kit.ScrollArea // the overview's page
	curve       int            // which of tlCurves the chart shows
	curves      tlSegments
	more        kit.Area // the All metrics button
	metricsOpen bool
	perfTab     tlSegments
	perfBy      tlSegments
	bySide      bool // Profits and losses by side, not by signal
	distTab     tlSegments
	distSides   tlSegments
	distSide    int // the distribution of all trades, of the long ones or of the short ones

	rowsFor    *strategyRun // the run the rows below were made of
	cards      []summaryCard
	metricRows []reportRow
	bars       [2][]tlBar     // Profits and losses by signal and by side
	dist       [3]tlDist      // the returns of all trades, of the long ones and of the short ones
	lines      []tradeLine    // the list of trades, newest first
	empty      string         // what the report says under "No trades to report"
	expanded   map[int64]bool // the trades whose orders show, by their entry's time
	flat       []tradeAt      // the list's rows: a trade's, then its orders while it is expanded
	list       kit.ScrollArea
	rowAreas   map[tradeAt]*kit.Area
	cols       tlListCols // the list's columns as of the last frame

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
	p := tlPen{s, gtx}
	c := s.tlColors()
	mid := dp(tlHeadMid)
	hgtx := gtx
	hgtx.Constraints = layout.Constraints{Max: image.Pt(size.X, head)}
	t.recalculating = run != nil && !run.key.sameReport(st.want)

	// At the right, TradeCraft's own: the export, the PTQ check when the binary has PTQ, and the quant checks.
	right := size.X - dp(tlSide)
	putRight := func(w layout.Widget) {
		m := op.Record(gtx.Ops)
		d := w(hgtx)
		call := m.Stop()
		right -= d.Size.X
		at := op.Offset(image.Pt(right, mid-d.Size.Y/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		at.Pop()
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
	t.quant.Kind, t.quant.Label, t.quant.On = kit.Segment, testerViews[viewQuant], t.view == viewQuant
	putRight(func(gtx layout.Context) layout.Dimensions { return t.quant.Layout(gtx, th) })

	// At the left, as TradingView's toolbar has them: the switch between the overview and the list of trades,
	// two tabs of 28 with an icon each on a track of 65 by 34.
	x := dp(tlSide)
	track := image.Rect(x, mid-dp(tlSegH)/2, x+dp(65), mid+dp(tlSegH)/2)
	kit.Fill(gtx, track, dp(8), c.track)
	for i, ic := range [...]*icons.Icon{icons.TypeLine, icons.Watchlist} {
		a := &t.views[i]
		a.Label, a.On = testerViews[i], t.view == i
		a.Tip = kit.Tip{Name: testerViews[i], Side: kit.Above}
		r := image.Rect(0, 0, dp(tlSegTab), dp(tlSegTab)).Add(image.Pt(track.Min.X+dp(tlSegPad)+i*dp(tlSegTab+tlSegPad), track.Min.Y+dp(tlSegPad)))
		col := th.Text
		if a.On {
			kit.Fill(gtx, r, dp(5), th.Bg)
			col = th.Strong
		} else if a.Hovered() {
			col = th.Strong
		}
		p.icon(ic, r.Min.X+dp(5), r.Min.Y+dp(5), 18, col)
		p.area(a, r, 5)
	}
	x = track.Max.X + dp(6)
	// The range the run covers, after a calendar, and the capital it started with, which opens the settings.
	// Where the head is too narrow for them they are left out, the range first.
	span := runSpan(run, s.shown.UTC)
	capital := ""
	if run != nil {
		capital = tlCompact(backtest.Num(backtest.Prop(backtest.Settings(run.Strategy), "initialCapital")))
	}
	t.strategy.Size, t.strategy.Tip = kit.Compact, kit.Tip{Name: "Strategy", Side: kit.Above}
	m := op.Record(gtx.Ops)
	sd := t.strategy.Layout(hgtx, th)
	menu := m.Stop()
	rest := dp(6) + 1 + dp(6) + dp(tlButton) + dp(6) + sd.Size.X + dp(testerPad)
	spanW, capitalW := 0, 0
	if capital != "" {
		capitalW = dp(10) + p.width(capital, 14, font.Normal) + dp(10)
		if x+dp(4)+capitalW+rest > right {
			capitalW = 0
		}
	}
	if span != "" {
		spanW = dp(42) + p.width(span, 14, font.Normal) + dp(10)
		if x+spanW+dp(4)+capitalW+rest > right {
			spanW = 0
		}
	}
	if spanW > 0 {
		p.icon(icons.Calendar, x+dp(10)+dp(4), mid-dp(10), 20, th.Text)
		p.text(x+dp(42), mid-dp(9), span, 14, font.Normal, 18, th.Text, false)
		x += spanW + dp(4)
	}
	if capitalW > 0 {
		r := image.Rect(x, mid-dp(tlButton)/2, x+capitalW, mid+dp(tlButton)/2)
		t.capital.Label, t.capital.Tip = tlCapitalName, kit.Tip{Name: tlCapitalName, Side: kit.Above}
		if t.capital.Hovered() {
			kit.Fill(gtx, r, dp(10), th.Hover)
		}
		p.text(x+dp(10), mid-dp(9), capital, 14, font.Normal, 18, th.Text, false)
		p.area(&t.capital, r, 10)
		x += capitalW
	}
	// A line, then the settings.
	x += dp(6)
	kit.Fill(gtx, image.Rect(x, mid-dp(14), x+max(1, dp(1)), mid+dp(14)), 0, th.Border)
	x += max(1, dp(1)) + dp(6)
	gear := image.Rect(x, mid-dp(tlButton)/2, x+dp(tlButton), mid+dp(tlButton)/2)
	t.settings.Label, t.settings.Tip = testerSettingsName, kit.Tip{Name: testerSettingsName, Side: kit.Above}
	if t.settings.Hovered() {
		kit.Fill(gtx, gear, dp(10), th.Hover)
	}
	p.icon(icons.Settings, gear.Min.X+dp(9), gear.Min.Y+dp(9), 20, th.Text)
	p.area(&t.settings, gear, 10)
	x = gear.Max.X + dp(6)
	// TradeCraft's own: the strategy's menu, and the cue of a run in flight where there is room for it.
	at := op.Offset(image.Pt(x, mid-sd.Size.Y/2)).Push(gtx.Ops)
	menu.Add(gtx.Ops)
	at.Pop()
	x += sd.Size.X + dp(testerPad)
	if t.recalculating && x+p.width(testerRecalculating, 14, font.Normal)+dp(testerPad) <= right {
		p.text(x, mid-dp(9), testerRecalculating, 14, font.Normal, 18, th.Muted, false)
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
	if t.quant.Clicked(gtx) {
		if t.view == viewQuant {
			t.view = viewReport
		} else {
			t.view = viewQuant
		}
	}
	if t.strategy.Changed(gtx) {
		if k := t.strategy.Value; k > 0 && k < len(t.menu) && t.menu[k].strat != nil {
			s.addStrategy(t.menu[k].name, t.menu[k].strat)
		}
		t.strategy.Value = 0
	}
	if (t.settings.Clicked(gtx) || t.capital.Clicked(gtx)) && uid != nil {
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
}

// tlCompact is an amount as TradingView's toolbar writes the capital: "100 K", "1.5 M", "950".
func tlCompact(v float64) string {
	switch a := math.Abs(v); {
	case a >= 1e6:
		return backtest.NumString(backtest.Round(v/1e6, 2)) + " M"
	case a >= 1e3:
		return backtest.NumString(backtest.Round(v/1e3, 2)) + " K"
	}
	return backtest.NumString(backtest.Round(v, 2))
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
	t.cards, t.metricRows = summaryCards(run), metricRows(run)
	t.bars = [2][]tlBar{tlBreakdown(run.Result, false), tlBreakdown(run.Result, true)}
	for i, side := range [...]string{"", "long", "short"} {
		t.dist[i] = tlDistribution(sideOf(run.Result.Trades, side))
	}
	t.rowAreas = nil
	t.empty = tlNoTradesMore
	if n := backtest.UnfilledNote(run.Result.Stats.Unfilled, len(run.Result.Trades) > 0 || run.Result.Open != nil, backtest.PointValueOf(run.Symbol)); n != "" {
		t.empty = n // a futures contract worth more than the order size
	}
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
