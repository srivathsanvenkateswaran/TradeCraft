package shell

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// A strategy's run, which belongs to its chart (overview, "Per process, per tab, per chart").
//
// It runs where the interface runs (decision 15): backtest.Backtest on a goroutine, on a copy of the
// chart's raw bars, never on Heikin Ashi's or Renko's (P), in replay on the bars up to the cut. What it is
// run for is a key: the study and its params, the chart's data and its first and last bar, and the cut. A
// frame that finds another key than the last run's starts a run, which cancels the one in flight, and a
// result for another key than the frame's is dropped. A forming bar's updates leave the key as it is, so
// on a live chart the report is run again when a bar has closed and the next one opened, once (P:
// TradingView's default calculates at a bar's close). The run is on all the bars there are then, the
// forming one too, as POST /api/backtest and today's browser tester run it.
//
// A chart in a hidden tab or behind a maximized one has no frames, so it starts no run until it shows.

// strategyRun is a run's result.
type strategyRun struct {
	Result *backtest.Result
	Bars   []series.Candle // what it ran on
	Err    error           // why there is no Result: the engine's sentence, as the server's reply has it
	Ver    uint64          // the chart's count of reports when it landed

	// Symbol and Tf are whose bars they are, Name the strategy's, Strategy its JSON as the engine took it
	// and Sub the lower interval's bars the bar magnifier walked, for the quant checks and the PTQ check.
	Symbol, Tf, Name string
	Strategy         *backtest.Object
	Sub              []series.Candle
	// Note is something the report says beside its numbers: the bar magnifier had no lower interval.
	Note string

	key   runKey
	marks bool          // its trades are drawn on the chart (marksKey)
	took  time.Duration // from the run's start to its result, the lower bars' load included
}

// runKey is what a run is for.
type runKey struct {
	uid, id, params string
	symbol, tf      string
	data            *chart.Data // the chart's data, which a load replaces
	n               int
	first, last     int64 // the first and the last bar's time
	replay          bool
	end             int64         // the cut
	forming         series.Candle // the bar that forms at the cut, with its values so far
}

// sameReport is whether a run for k and one for o make the same report but for the bars a live chart adds
// at a close: the same strategy, settings, symbol, interval and replay cut.
func (k runKey) sameReport(o runKey) bool {
	return k.uid == o.uid && k.id == o.id && k.params == o.params && k.symbol == o.symbol && k.tf == o.tf && k.replay == o.replay && k.end == o.end
}

// strategySlot is what a chart keeps of its strategy.
type strategySlot struct {
	runs loader.Loader[*strategyRun]
	// want is what the last run was started for, and due whether the frame's key is another and its run
	// couldn't start yet. starts counts the runs.
	want   runKey
	due    bool
	starts int
	// run is the report: the last result that landed, for the strategy the chart has. ver counts them.
	run *strategyRun
	ver uint64
	// The trade marks the chart has from it, and the legend row's arguments for the params they were made of.
	marksOwner string
	marksRun   *strategyRun
	argsFor    string
	argsOK     bool
	args       string
	// quant is the report's quant checks (quanttab.go).
	quant quantTab
}

// busy is whether a run is in flight, has a result that wasn't taken, or is due.
func (st *strategySlot) busy() bool { return st.due || st.runs.Busy() }

// strategyGate, when set, is waited for by a run before it computes. Tests use it.
var strategyGate chan struct{}

// strategyKey is what the strategy would be run for now, with the bars, and whether the chart has what a
// run needs: bars that aren't being loaded, and in replay its cut.
func (s *Shell) strategyKey(ind state.Indicator) (key runKey, bars []series.Candle, ready bool) {
	d := s.chart.Data()
	if d == nil || s.loading {
		return key, nil, false
	}
	key = runKey{uid: *ind.UID, id: *ind.ID, params: string(ind.Params), symbol: s.shown.Symbol, tf: s.shown.TF, data: d}
	if d.Symbol != "" {
		key.symbol = d.Symbol
	}
	if d.Tf != "" {
		key.tf = d.Tf
	}
	bars = d.Bars
	if s.replay.on {
		r, has := s.chart.Replay()
		if !has {
			return key, nil, false
		}
		key.replay, key.end = true, r.End
		if r.Forming != nil {
			key.forming = *r.Forming
		}
		bars = cutBars(bars, r)
	}
	if key.n = len(bars); key.n > 0 {
		key.first, key.last = bars[0].Time, bars[key.n-1].Time
	}
	return key, bars, true
}

// takeStrategy takes the run that ended. Its result is the chart's report when it is for what the chart
// shows now; one for bars, rules or a cut that have changed since is dropped, as the run for those is on
// its way. A chart without a strategy has no report and no run.
func (s *Shell) takeStrategy(sl *slot, ind state.Indicator, has bool) {
	st := &sl.strat
	if !has {
		if st.run != nil || st.want != (runKey{}) {
			st.runs.Stop()
			st.run, st.want, st.due = nil, runKey{}, false
			st.ver++
		}
		return
	}
	if run := st.run; run != nil {
		// Another strategy's report, or another symbol's or interval's: its trades aren't these bars'.
		d := s.chart.Data()
		other := d != nil && (d.Symbol != "" && d.Symbol != run.key.symbol || d.Tf != "" && d.Tf != run.key.tf)
		if run.key.uid != *ind.UID || run.key.id != *ind.ID || other {
			st.run = nil
			st.ver++
		}
	}
	r, ok := st.runs.Take()
	if !ok || r.Val == nil {
		return
	}
	if key, _, ready := s.strategyKey(ind); !ready || key != r.Val.key {
		return
	}
	st.ver++
	r.Val.Ver, r.Val.took = st.ver, r.Took
	st.run = r.Val
	if r.Val.Err != nil {
		logf("shell: the strategy %s didn't run: %v", r.Val.Name, r.Val.Err)
	}
}

// startStrategy starts the run that is due, at the end of a frame.
func (s *Shell) startStrategy(sl *slot, ind state.Indicator, has bool) {
	st := &sl.strat
	if !has {
		st.due = false
		return
	}
	if s.histForStrategy() {
		st.due = true // it runs on the whole history, once that has come
		return
	}
	key, _, ready := s.strategyKey(ind)
	if !ready {
		st.due = true
		return
	}
	st.due = false
	if key == st.want {
		return
	}
	s.runStrategy(sl, *ind.UID)
}

// runStrategy starts a run of the strategy study key of sl's chart on the bars it shows, in place of the one
// in flight. It does nothing while the chart has no bars to run on.
func (s *Shell) runStrategy(sl *slot, key string) {
	if s.slot != sl {
		s.onSlot(sl, func() { s.runStrategy(sl, key) })
		return
	}
	ind, has := s.strategyStudy()
	if !has || *ind.UID != key {
		return
	}
	k, bars, ready := s.strategyKey(ind)
	if !ready {
		return
	}
	st := &sl.strat
	if st.runs.Wake == nil {
		st.runs.Timeout, st.runs.Wake = runTimeout, s.cfg.Wake
		sl.strategies.stop = func() { // closeSlot ends them (slot_stage4.go)
			st.runs.Stop()
			st.quant.runs.Stop()
		}
	}
	st.want = k
	st.starts++
	in := strategyInput{key: k, bars: slices.Clone(bars), params: slices.Clone(ind.Params), name: strategyName(ind), web: s.cfg.Web,
		short: (s.histShort || s.histLimited) && !s.replay.on}
	data, gate := s.cfg.Data, strategyGate
	st.runs.Start("strategy", func(ctx context.Context) (*strategyRun, error) {
		if gate != nil {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return backtestRun(ctx, data, in), nil
	})
}

// strategyInput is what a run takes with it to its goroutine.
type strategyInput struct {
	key    runKey
	bars   []series.Candle
	params []byte
	name   string
	web    bool
	short  bool // the chart's source has older bars that didn't load (hist_more.go)
}

// backtestRun is the run: the strategy decoded, the bar magnifier's lower bars loaded, and the engine's
// result or its error. It reads nothing of the shell.
func backtestRun(ctx context.Context, data Data, in strategyInput) (run *strategyRun) {
	run = &strategyRun{Bars: in.bars, Symbol: in.key.symbol, Tf: in.key.tf, Name: in.name, key: in.key, marks: true}
	if in.short {
		run.Note = histShortNote
	}
	defer func() {
		if p := recover(); p != nil {
			run.Result, run.Err = nil, fmt.Errorf("The strategy couldn't be run: %v", p)
		}
	}()
	strat, err := strategyObject(state.Indicator{Params: in.params})
	if err != nil {
		run.Err = err
		return run
	}
	run.Strategy = strat
	if v, ok := strat.Get(marksKey); ok && v == false {
		run.marks = false
	}
	if len(in.bars) < 2 {
		run.Err = errors.New("Not enough bars to test on")
		return run
	}
	// The bar magnifier's bars, asked for as POST /api/backtest and today's tester ask.
	if v, _ := strat.Get("intrabar"); v == "magnifier" {
		tf, err := series.ParseTf(in.key.tf)
		if err != nil {
			run.Err = err
			return run
		}
		first, last := in.bars[0].Time, in.bars[len(in.bars)-1].Time
		span := last - first + tf.Seconds
		if m, ok := backtest.MagnifierTf(tf.Seconds, span, 0); ok {
			ch, err := data.Candles(ctx, in.key.symbol, m.Tf, int(math.Ceil(float64(span)/float64(m.Seconds)))+10)
			if err != nil {
				run.Err = fmt.Errorf("The bar magnifier's %s bars didn't load: %w", m.Tf, err)
				return run
			}
			for _, c := range ch.Candles {
				if c.Time >= first && c.Time < last+tf.Seconds {
					run.Sub = append(run.Sub, c)
				}
			}
		} else {
			run.Note = joinNote(run.Note, "This chart is as fine as the bar magnifier goes, so fills follow the OHLC path.")
		}
	}
	run.Result, run.Err = backtest.Backtest(in.bars, strat, backtest.Options{SubBars: run.Sub, Symbol: in.key.symbol, Tf: in.key.tf,
		Ctx: engineCtx(ctx, in.web), Compute: dataCompute(ctx, data)})
	if err := ctx.Err(); err != nil {
		run.Result, run.Err = nil, err
		if errors.Is(err, context.DeadlineExceeded) {
			run.Err = errors.New("The run took too long and was stopped")
		}
	}
	return run
}

// dataCompute is the engine's way to an indicator its own registry doesn't have: Data.Compute, which in a
// page asks the server for a custom indicator or an imported signal, as a run of the chart's indicators does.
// The built-in ones are the engine's own either way, so their numbers don't depend on it.
func dataCompute(ctx context.Context, data Data) backtest.ComputeFunc {
	return func(id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
		return data.Compute(ctx, id, bars, params, on)
	}
}

// engineCtx is the context a run gives the engine. In a browser page it also hands the page back to its
// event loop every few milliseconds, as a run of the indicators does between two of them (yieldToPage):
// the page has one thread, and the engine asks its context between two indicators and two bars.
func engineCtx(ctx context.Context, web bool) context.Context {
	if !web {
		return ctx
	}
	return &yieldingCtx{Context: ctx, last: time.Now()}
}

// yieldEvery is how long a run in a page computes between two yields.
const yieldEvery = 8 * time.Millisecond

// yieldingCtx is a context whose Err lets the page draw when yieldEvery has passed since it last did. One
// goroutine asks it.
type yieldingCtx struct {
	context.Context
	n    int
	last time.Time
}

func (c *yieldingCtx) Err() error {
	if c.n++; c.n&31 == 0 {
		if now := time.Now(); now.Sub(c.last) >= yieldEvery {
			yieldToPage()
			c.last = time.Now()
		}
	}
	return c.Context.Err()
}

// StrategyReport is the active chart's strategy's report, once its run has landed: how long the run took,
// on how many bars, and how many trades it made. The page's measurement of a backtest reads it
// (docs/web-perf.md). It is for the goroutine that lays the shell out.
func (s *Shell) StrategyReport() (took time.Duration, bars, trades int, ok bool) {
	run := s.cur().strat.run
	if run == nil || run.Result == nil {
		return 0, 0, 0, false
	}
	return run.took, len(run.Bars), len(run.Result.Trades), true
}

// StrategyBusy is whether the active chart's strategy is being run, or is about to be.
func (s *Shell) StrategyBusy() bool { return s.cur().strat.busy() }

// joinNote is the report's note a with b after it.
func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	return a + " · " + b
}
