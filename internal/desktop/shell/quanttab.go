package shell

import (
	"context"
	"errors"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/quant"
)

// The Quant checks tab of the Strategy Tester: ours, after TradingView's tabs (overview, decision 16). It
// is today's "Bonus: quant checks" box: a button runs quant.QuantChecks on the report's bars, rules and
// lower bars, here where the interface runs (decision 15), on a goroutine, and the tab shows the gates, the
// walk-forward, the nearby settings and the Monte Carlo in today's words. The checks belong to the report
// they were run on: a new run of the strategy drops them.

// The tab's own words, today's.
const (
	quantHint    = "The checks quant desks run before they trust a backtest: walk-forward, overfitting (PBO), deflated Sharpe, cost stress, nearby settings, and a Monte Carlo of these trades. It re-runs this strategy about 25 times with nearby settings, here on your computer."
	quantRunName = "Run quant checks"
	quantRunning = "Checking…"
	quantAgain   = "Run again"
	quantNoTune  = "Walk-forward, overfitting and nearby settings need a whole-number setting to vary, like an indicator's length, so they don't run on fixed rules or an imported signal."
)

// quantTimeout bounds the checks: about 25 runs of the strategy.
const quantTimeout = 10 * time.Minute

// quantGate, when set, is waited for by the checks before they compute. Tests use it.
var quantGate chan struct{}

// quantTab is a chart's quant checks: the run under way, and the result for the report it was run on.
type quantTab struct {
	runs  loader.Loader[*quant.Checks]
	of    *strategyRun // the report the checks under way, or the result, are of
	res   *quant.Checks
	err   error
	lines []quantLine
}

// quantLine is a line of the tab: a heading, a sentence, or a row of cells.
type quantLine struct {
	cells   []string
	heading bool
	tone    tone // of a sentence, or of a row's last cell
	muted   bool
}

// pctText is today's fmtPct: a return with its sign and two decimals.
func pctText(v jsonx.F) string {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return noValue
	}
	s := backtest.ToFixed(f, 2) + "%"
	if f >= 0 {
		s = "+" + s
	}
	return s
}

// fixed is a number with d decimals, or a dash.
func fixed(v jsonx.F, d int) string {
	if f := float64(v); !math.IsNaN(f) && !math.IsInf(f, 0) {
		return backtest.ToFixed(f, d)
	}
	return noValue
}

// thousands is n with commas.
func thousands(n int) string { return strings.TrimSuffix(money(float64(n)), ".00") }

// quantLines is the checks as the tab's lines, in today's order and words (web/js/quantui.js).
func quantLines(q *quant.Checks) []quantLine {
	if q == nil {
		return nil
	}
	total := len(q.Gates)
	verdict, vt := "Some checks failed. Part of this result may be luck or tuned to the past.", toneNone
	switch {
	case q.Passed == total:
		verdict, vt = "It holds up on every check here. Paper trade it next before any real money.", toneUp
	case q.Passed == 0:
		verdict, vt = "It failed every check. The backtest result is most likely luck or tuned to the past.", toneDown
	case float64(q.Passed) < float64(total)/2:
		vt = toneDown
	}
	lines := []quantLine{
		{cells: []string{"Passed " + strconv.Itoa(q.Passed) + " of " + strconv.Itoa(total) + " checks"}, heading: true, tone: vt},
		{cells: []string{verdict}},
	}
	for _, g := range q.Gates {
		l := quantLine{cells: []string{g.Label, g.Value, "Fail"}, tone: toneDown}
		if g.Pass {
			l.cells[2], l.tone = "Pass", toneUp
		}
		lines = append(lines, l)
	}
	if wf := q.WalkForward; wf != nil {
		month := func(t int64) string {
			if t == 0 {
				return ""
			}
			return time.Unix(t, 0).UTC().Format("Jan 2006")
		}
		lines = append(lines, quantLine{cells: []string{"Walk-forward"}, heading: true},
			quantLine{cells: []string{"For each stretch, the settings that had done best up to then, then how they did on the stretch itself. " +
				strconv.Itoa(wf.PositiveFolds) + " of " + strconv.Itoa(len(wf.Folds)) + " stretches made money."}, muted: true},
			quantLine{cells: []string{"Stretch", "Settings picked", "Return", "Sharpe"}, muted: true})
		for _, f := range wf.Folds {
			chosen := make([]string, len(f.Chosen))
			for i, c := range f.Chosen {
				chosen[i] = backtest.NumString(c)
			}
			picked := strings.Join(chosen, " / ")
			if picked == "" {
				picked = "as set"
			}
			lines = append(lines, quantLine{cells: []string{month(f.From) + " to " + month(f.To), picked, pctText(f.TestReturnPct), fixed(f.TestSharpe, 2)}, tone: toneOf(f.TestReturnPct)})
		}
	}
	nums := func(vs []float64) []string {
		out := make([]string, len(vs))
		for i, v := range vs {
			out[i] = backtest.NumString(v)
		}
		return out
	}
	switch len(q.Tunables) {
	case 2:
		a, b := q.Tunables[0], q.Tunables[1]
		lines = append(lines, quantLine{cells: []string{"Nearby settings"}, heading: true},
			quantLine{cells: []string{"Net return for each pair of settings. A real edge is a broad patch of gains, not one lucky square. Marked with *: yours."}, muted: true},
			quantLine{cells: append([]string{a.Label + " \\ " + b.Label}, nums(b.Values)...), muted: true})
		for _, va := range a.Values {
			row := []string{backtest.NumString(va)}
			for _, vb := range b.Values {
				cell := pctText(0)
				for _, v := range q.Variants {
					if len(v.Values) == 2 && v.Values[0] == va && v.Values[1] == vb {
						if cell = pctText(v.NetPct); v.IsBase {
							cell += " *"
						}
						break
					}
				}
				row = append(row, cell)
			}
			lines = append(lines, quantLine{cells: row})
		}
	case 1:
		a := q.Tunables[0]
		head, row := []string{a.Label}, []string{"Net return"}
		for _, v := range q.Variants {
			h := ""
			if len(v.Values) > 0 {
				h = backtest.NumString(v.Values[0])
			}
			if v.IsBase {
				h += " (yours)"
			}
			head, row = append(head, h), append(row, pctText(v.NetPct))
		}
		lines = append(lines, quantLine{cells: []string{"Nearby settings"}, heading: true}, quantLine{cells: head, muted: true}, quantLine{cells: row})
	}
	if mc := q.MonteCarlo; mc != nil {
		lines = append(lines, quantLine{cells: []string{"Monte Carlo"}, heading: true},
			quantLine{cells: []string{"Reshuffling these " + strconv.Itoa(q.Base.Trades) + " trades " + thousands(mc.Runs) + " times: the worst 5% of runs ended at " + pctText(mc.P5) +
				", the middle at " + pctText(mc.P50) + ", the best 5% at " + pctText(mc.P95) + ". The usual worst drop was " + fixed(mc.DdP50, 1) + "%, and 1 run in 20 fell " +
				fixed(mc.DdP95, 1) + "% or more. " + fixed(mc.LossProb, 0) + "% of runs ended down."}})
	}
	if len(q.Tunables) == 0 {
		lines = append(lines, quantLine{cells: []string{quantNoTune}, muted: true})
	}
	psr := "n/a"
	if s := fixed(q.PSR, 3); s != noValue {
		psr = s
	}
	lines = append(lines, quantLine{cells: []string{"Probabilistic Sharpe " + psr + "; the best Sharpe " + strconv.Itoa(q.Trials) + " random versions would be expected to show is " +
		fixed(q.SR0, 2) + ". These checks use past prices only: passing them doesn't mean a strategy will make money."}, muted: true})
	return lines
}

// runQuant starts the quant checks of the chart the shell works on, on its report.
func (s *Shell) runQuant() {
	st := &s.slot.strat
	run, q := st.run, &st.quant
	if run == nil || run.Result == nil || run.Strategy == nil {
		return
	}
	if q.runs.Wake == nil {
		q.runs.Timeout, q.runs.Wake = quantTimeout, s.cfg.Wake
	}
	q.of, q.res, q.err, q.lines = run, nil, nil, nil
	data, web, gate := s.cfg.Data, s.cfg.Web, quantGate
	q.runs.Start("quant checks", func(ctx context.Context) (res *quant.Checks, err error) {
		defer func() {
			if p := recover(); p != nil {
				res, err = nil, errors.New("The checks couldn't be run")
			}
		}()
		if gate != nil {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		res, err = quant.QuantChecks(run.Bars, run.Strategy, quant.Options{SubBars: run.Sub, Symbol: run.Symbol, Tf: run.Tf,
			Ctx: engineCtx(ctx, web), Compute: dataCompute(ctx, data)})
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return res, err
	})
}

// takeQuant takes the checks that ended, and drops those of a report the chart doesn't have any more.
func (s *Shell) takeQuant(sl *slot) {
	st := &sl.strat
	q := &st.quant
	if q.of != nil && q.of != st.run {
		q.runs.Stop()
		q.of, q.res, q.err, q.lines = nil, nil, nil, nil
		return
	}
	if r, ok := q.runs.Take(); ok {
		q.res, q.err = r.Val, r.Err
		q.lines = quantLines(r.Val)
		if errors.Is(r.Err, context.DeadlineExceeded) {
			q.err = errors.New("The checks took too long and were stopped")
		}
	}
}

// layoutQuantTab draws the tab for the report run: the hint and the button, and under them the checks'
// lines once they have run.
func (s *Shell) layoutQuantTab(gtx layout.Context, run *strategyRun) {
	th, dp := s.th, gtx.Dp
	q, t := &s.slot.strat.quant, &s.tester
	size := gtx.Constraints.Max
	pad := dp(testerPad)
	busy := q.runs.Pending() != ""
	if t.quantRun.Clicked(gtx) && !busy {
		s.runQuant()
		busy = q.runs.Pending() != ""
	}
	t.quantScroll.RowHeight, t.quantScroll.Selected = 26, -1
	lines := q.lines
	t.quantRun.Label, t.quantRun.Size, t.quantRun.Disabled = quantRunName, kit.Compact, busy || run == nil || run.Result == nil
	switch {
	case busy:
		t.quantRun.Label = quantRunning
	case q.res != nil || q.err != nil:
		t.quantRun.Label = quantAgain
	}
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad), size.Y)}
	y := dp(8)
	at := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
	y += th.Wrapped(lgtx, quantHint, kit.Small, th.Muted).Size.Y + dp(8)
	at.Pop()
	at = op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
	y += t.quantRun.Layout(lgtx, th).Size.Y + dp(10)
	at.Pop()
	if q.err != nil {
		at = op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		th.Wrapped(lgtx, q.err.Error(), kit.Body, th.Down)
		at.Pop()
		return
	}
	if len(lines) == 0 || size.Y <= y {
		return
	}
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	rgtx := gtx
	rgtx.Constraints = layout.Exact(image.Pt(size.X, size.Y-y))
	t.quantScroll.Layout(rgtx, th, len(lines), func(gtx layout.Context, i int, _ kit.RowState) layout.Dimensions {
		l := lines[i]
		col := th.Text
		if l.muted {
			col = th.Muted
		}
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		if len(l.cells) == 1 {
			style := kit.Body
			if l.heading {
				style = kit.Emphasis
				if l.tone != toneNone {
					col = s.toneColor(l.tone)
				}
			}
			return th.Label(cgtx, l.cells[0], style, col)
		}
		// A row: the first cell has the room the others leave, each of the others a column.
		colW := min(gtx.Dp(quantCol), gtx.Constraints.Max.X/(len(l.cells)+1))
		first := gtx.Constraints.Max.X - colW*(len(l.cells)-1)
		gate := len(l.cells) == 3 // a check: its name, what it found, and Pass or Fail at the right
		for k, cell := range l.cells {
			x, w := 0, first
			if k > 0 {
				x, w = first+(k-1)*colW, colW
			}
			if gate {
				mark := gtx.Dp(quantMark)
				name := (gtx.Constraints.Max.X - mark) * 3 / 10
				x, w = []int{0, name, gtx.Constraints.Max.X - mark}[k], []int{name, gtx.Constraints.Max.X - mark - name, mark}[k]
			}
			c := col
			if k == len(l.cells)-1 && l.tone != toneNone {
				c = s.toneColor(l.tone)
			} else if k > 0 && !l.muted {
				if tn := textTone(cell); tn != toneNone && strings.HasSuffix(strings.TrimSuffix(cell, " *"), "%") {
					c = s.toneColor(tn)
				}
			}
			cgtx.Constraints.Max.X = max(0, w-gtx.Dp(8))
			cat := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			th.Label(cgtx, cell, kit.Body, c)
			cat.Pop()
		}
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(18))}
	})
}

// quantCol is a column of a row of the tab, and quantMark a check's Pass or Fail, in dp (P).
const (
	quantCol  = 130
	quantMark = 56
)
