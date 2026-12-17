package shell

import (
	"context"
	"errors"
	"image"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// The chart's indicators: what the pane on screen has in the state, computed off the UI thread and handed
// to the chart as studies, and the legend's buttons, which change the state.
//
// A run is started when the bars, the chart type or the pane's indicators change, when the list of
// indicators changed (IndicatorsChanged) and when another timeframe's bars came. The newest run wins, as
// with loads: starting one cancels the one in flight, and a Compute it was waiting for. The UI thread only
// copies the bars and hands the finished studies to the chart.

const (
	// liveRunEvery is how often live bars start a run at most: the browser's period (web/js/chart.js merge).
	liveRunEvery = 1500 * time.Millisecond
	// mtfBars is how many bars of another timeframe an indicator on it is computed on, as the browser asks.
	mtfBars = 2000
	// mtfMaxAge is how old another timeframe's bars may be while live bars come before they are fetched
	// again, as in the browser.
	mtfMaxAge = 60 * time.Second
	// mtfSettle is how long after a session's close its daily bar is taken for settled (closeDue).
	mtfSettle = 60 * time.Second
	// closeAgain is how long after that the bar is asked for once more: a source that was later than it says, or
	// corrected its last price, had an earlier one at the first time, and nothing else asks before the next session.
	closeAgain = 30 * time.Minute
	// mtfMaxWait is the longest wait before a source that fails is asked again (mtfBarsOf.wait).
	mtfMaxWait = 15 * time.Minute
	// unknownDelay is how late a source that doesn't say how late its prices are is taken to be at a close: the most
	// Yahoo names for an exchange here, for London, Tokyo and Sydney
	// (https://help.yahoo.com/kb/finance-for-web/sln2310.html).
	unknownDelay = 20 * time.Minute
	// defsRetryMost is the longest wait before the list of indicators is asked for again after it couldn't
	// be read.
	defsRetryMost = time.Minute
)

// defsRetryFirst is the first of those waits. Each is twice the one before it. Tests make it short.
var defsRetryFirst = 3 * time.Second

// runTimeout bounds one run, and one question for the list of indicators: a custom indicator that a server
// computes may not answer. Tests make it short.
var runTimeout = loadTimeout

// studies is the shell's part that runs the indicators.
type studies struct {
	runs loader.Loader[*studyRun]
	// due is whether a run is to start at the end of the frame, once no load is in flight; live whether
	// live bars came since the last run, which starts one liveRunEvery after the last.
	due, live bool
	lastRun   time.Time // the frame time the last run started
	// seenGen is the chart's Generation as runStudies last saw it. Another one means the display bars
	// under the studies moved (a rebuild that landed, a reload after a gap), which starts a run at once.
	seenGen uint64

	// rerun is set from any goroutine when the next frame is to start a run: the list of indicators
	// changed, or another timeframe's bars came.
	rerun atomic.Bool

	// studyDefs is the window's list of indicators, which every chart's studies share.
	*studyDefs

	// Bars of other timeframes, by symbol and timeframe, for the chart that was loaded last. mtfSymbol is
	// the symbol of the chart being loaded or shown: a run of another, which a newer one is about to
	// replace, starts no loads of its other timeframes.
	mtfMu     sync.Mutex
	mtf       map[mtfKey]*mtfBarsOf
	mtfSymbol string

	ctx    context.Context // ended by Close: the other timeframes' loads
	cancel context.CancelFunc

	tip legendTip // the tooltip of the legend button under the pointer

	// volumeRow is whether the volume, while it is off, keeps its legend row with Show: it was hidden with
	// the row's button in this window. A volume turned on from anywhere ends it. It isn't saved: the state
	// has only settings.volume, which the browser reads, so after a restart, or in the browser, a volume
	// that was hidden has no row, as one that was removed. TradingView keeps a hidden volume's row.
	volumeRow bool

	// What the last run was started with, for the rows of a run that fails as a whole.
	runSpecs []indicators.Spec
	runTf    string
}

// studyDefs is the list of indicators that every chart of the window runs its indicators with, asked of Data
// once for all of them.
type studyDefs struct {
	// The list of indicators from Data.Indicators, by id. asked counts IndicatorsChanged; the list is as of
	// defsAsOf of them, and asked again by a run that finds it older. While defsOK is false defs is nil or
	// the part of the list that came with an error: the built-in indicators, in a page whose server didn't
	// answer.
	asked    atomic.Uint64
	defsMu   sync.Mutex
	defs     map[string]ta.Def
	defsOK   bool
	defsAsOf uint64
	// defsList is the same list in the order Data gave it, for the Indicators dialog, and defsVersion counts
	// the lists there have been.
	defsList    []ta.Def
	defsVersion uint64
	// defsAsk is closed when the question to Data.Indicators that is in flight has its answer, for the
	// change number defsAskFor: whoever wants the list then waits for it instead of asking too.
	// defsFailedFor is the change number, plus 1, whose last question went wrong.
	defsAsk       *defsQuestion
	defsAskFor    uint64
	defsFailedFor uint64
	// defsMissed is whether a run may have gone without the whole list since it was last read, because it
	// couldn't be: the list starts a run when it comes. defsRetrying is whether retryDefs is asking for it.
	defsMissed, defsRetrying bool

	// defsCtx is ended by Close: the questions for the list, and the retries. reruns is the rerun flag of
	// each chart's studies, under defsMu, which a list that came late sets.
	defsCtx    context.Context
	defsCancel context.CancelFunc
	reruns     []*atomic.Bool
}

// rerunAll has every chart's studies start a run at the next frame. The caller holds defsMu.
func (d *studyDefs) rerunAll() {
	for _, r := range d.reruns {
		r.Store(true)
	}
}

// join adds the rerun flag of a chart's studies, and leave takes it out again.
func (d *studyDefs) join(r *atomic.Bool) {
	d.defsMu.Lock()
	d.reruns = append(d.reruns, r)
	d.defsMu.Unlock()
}

func (d *studyDefs) leave(r *atomic.Bool) {
	d.defsMu.Lock()
	d.reruns = slices.DeleteFunc(d.reruns, func(x *atomic.Bool) bool { return x == r })
	d.defsMu.Unlock()
}

// studyRun is a run's result: the chart's studies, computed on the display bars of the chart's Generation
// gen.
type studyRun struct {
	studies []chart.Study
	gen     uint64
	cut     *chart.Replay // the replay's cut it was computed on (replay.go), nil for all the bars
}

// mtfKey is another timeframe's bars of a symbol.
type mtfKey struct{ symbol, tf string }

// mtfBarsOf is what came for an mtfKey. at is zero until the first load of it ended. cancel ends the load
// in flight.
type mtfBarsOf struct {
	bars    []series.Candle
	late    int64 // series.Chart.Late of bars
	err     error
	fails   int // how many loads have failed since the last that didn't
	at      time.Time
	asked   time.Time     // when the load that brought bars started
	closes  int64         // when the session of the newest of bars closes, 0 when that isn't known (indicators.LastEnd)
	delay   time.Duration // how late bars' prices are (closeDelay): they are from this long before asked
	loading bool
	cancel  context.CancelFunc
}

// legendTip is the legend button whose tooltip shows: a Spot over it, made anew for each button, as a
// tooltip is placed once for what it hangs from.
type legendTip struct {
	act  chart.LegendAct
	r    image.Rectangle
	spot *kit.Spot
}

// initStudies sets up the window's list of indicators, and asks for it. New calls it, before the first slot is
// made.
func (s *Shell) initStudies() {
	d := &s.defs
	d.defsCtx, d.defsCancel = context.WithCancel(context.Background())
	// The list is asked for at once, since the picker and addIndicator's toast read it. What goes wrong is
	// said by the first run that needs it.
	go func() {
		ctx, cancel := context.WithTimeout(d.defsCtx, runTimeout)
		defer cancel()
		s.indicatorDefs(ctx, false)
	}()
	s.onBars(s.onLiveBars)
}

// stopStudies cancels the run in flight and the other timeframes' loads of the slot the shell works on.
func (s *Shell) stopStudies() {
	s.studies.runs.Stop()
	s.studies.cancel()
	s.defs.leave(&s.studies.rerun)
}

// IndicatorsChanged says that the list of indicators changed: a custom one was saved or deleted. The list
// is asked of Data.Indicators again, and a run starts at the next frame, which it asks for. It may be
// called on any goroutine.
func (s *Shell) IndicatorsChanged() {
	d := &s.defs
	d.asked.Add(1)
	d.defsMu.Lock()
	d.rerunAll()
	d.defsMu.Unlock()
	s.cfg.Wake()
	// The list is asked for now, not only by a run, which a chart without indicators doesn't start: the
	// picker and the toasts read it. Its frame shows what changed.
	go func() {
		ctx, cancel := context.WithTimeout(d.defsCtx, runTimeout) // a Data that never answers doesn't keep it
		defer cancel()
		s.indicatorDefs(ctx, false)
		if d.defsCtx.Err() == nil {
			s.cfg.Wake()
		}
	}()
}

// onLiveBars is what live bars do once the chart has them (PR 4's onBars calls it, on the UI thread): a
// run starts at most liveRunEvery after the last one, and another timeframe's bars older than mtfMaxAge
// are fetched again, as the browser does while its feed runs.
func (s *Shell) onLiveBars() {
	s.studies.live = true
	now := s.cfg.Now()
	st := &s.studies
	st.mtfMu.Lock()
	defer st.mtfMu.Unlock()
	for k, e := range st.mtf {
		if !e.loading && !e.at.IsZero() && now.Sub(e.at) > e.wait() {
			// Bars there are stay if this fails: an error in their place would stop closeDue asking at the close.
			s.loadMTF(st, k, e, e.bars != nil)
		}
	}
}

// takeStudies hands the result of the run that ended to the chart. A run that failed as a whole (its time
// ran out) gives the indicators it had a row with the error, so that none of them waits for values that
// won't come. Values for display bars that have moved since the run began start another run.
func (s *Shell) takeStudies() {
	st := &s.studies
	if st.rerun.Swap(false) {
		st.due = true
	}
	r, ok := st.runs.Take()
	if !ok || s.holdReplayRun(r.Val, r.Err) {
		return
	}
	if r.Err != nil {
		logf("shell: the indicators weren't computed: %v", r.Err)
		s.chart.SetStudies(s.failedStudies(r.Err))
		return
	}
	s.chart.SetStudies(r.Val.studies)
	if r.Val.gen != s.chart.Generation() {
		st.due = true
	}
}

// failedStudies is a study for each indicator of the last run that the list has, with the error err, no
// values and the pane it would have.
func (s *Shell) failedStudies(err error) []chart.Study {
	st := &s.studies
	st.defsMu.Lock()
	lib := &dataLib{defs: st.defs}
	st.defsMu.Unlock()
	res := make([]indicators.Result, len(st.runSpecs))
	for i, sp := range st.runSpecs {
		_, known := lib.Get(sp.ID)
		res[i] = indicators.Result{Spec: sp, Known: known, Pane: -1}
	}
	out := studiesOf(lib, st.runSpecs, res, st.runTf, 0)
	why := err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		why = "no answer in time" // a custom indicator's server, or one that runs too long
	}
	for i := range out {
		out[i].Err = "Couldn't compute it: " + why
	}
	return out
}

// runStudies starts the run that is due, at the end of a frame: once no load is in flight, whose bars
// start one anyway, at once when the chart's Generation changed, and after live bars once liveRunEvery
// has passed since the last run, for which it asks for a frame. It goes by s.loading, which is as of the start of the frame or a load started in it: a load
// that ended during the frame has a result that the next frame gives the chart.
func (s *Shell) runStudies(gtx layout.Context) {
	st := &s.studies
	if g := s.chart.Generation(); g != st.seenGen {
		st.seenGen, st.due = g, true // the bars under the studies moved: not throttled
	}
	if st.live && !st.due {
		if next := st.lastRun.Add(liveRunEvery); gtx.Now.Before(next) {
			gtx.Execute(op.InvalidateCmd{At: next})
		} else {
			st.due = true
		}
	}
	if !st.due || s.loading {
		return
	}
	st.due, st.live, st.lastRun = false, false, gtx.Now
	s.startRun()
}

// startRun starts a run of the pane's indicators on a copy of the chart's bars. Without indicators it
// takes the chart's studies away at once.
func (s *Shell) startRun() {
	st := &s.studies
	specs := indicators.SpecsOf(s.shown.Indicators)
	if len(specs) == 0 {
		st.runs.Stop()
		if len(s.chart.Studies()) > 0 {
			s.chart.SetStudies(nil)
		}
		return
	}
	symbol, tf := s.shown.Symbol, s.shown.TF
	var raw []series.Candle
	when := indicators.Times{}
	if d := s.chart.Data(); d != nil {
		raw, when.ChartLate = slices.Clone(d.Bars), d.Late
		if d.Symbol != "" {
			symbol = d.Symbol
		}
		if d.Tf != "" {
			tf = d.Tf
		}
	}
	when.Symbol = symbol
	typ, gen := s.chart.Type(), s.chart.Generation()
	st.runSpecs, st.runTf = specs, tf
	data, cfg := s.cfg.Data, &s.cfg
	var each func()
	if s.cfg.Web {
		each = yieldToPage
	}
	mtf := s.mtfFor(symbol)
	when.AsOf, when.Late = s.mtfAsOf(symbol), s.mtfLate(symbol)
	// In replay: the cut bars, and other intervals' finished by the cut.
	raw, mtf, when, cut := s.replayRun(raw, tf, mtf, when)
	st.runs.Start("indicators", func(ctx context.Context) (*studyRun, error) {
		lib := &dataLib{ctx: ctx, data: data, defs: s.indicatorDefs(ctx, true), cfg: cfg, symbol: symbol, tf: tf}
		bars := chart.DisplayBars(typ, raw)
		res, err := indicators.RunAsOf(ctx, lib, specs, bars, tf, mtf, when, each)
		if err != nil {
			return nil, err
		}
		return &studyRun{studies: studiesOf(lib, specs, res, tf, gen), gen: gen, cut: cut}, nil
	})
}

// yieldToPage lets the browser page draw between two indicators of a run: a goroutine that sleeps hands
// the page back to its event loop. A run of five indicators on 50,000 bars takes about 7 ms there.
func yieldToPage() { time.Sleep(time.Millisecond) }

// dataLib is the engine's Lib for one run: the definitions the shell has, and Data.Compute with the run's
// context, which a newer run cancels.
type dataLib struct {
	ctx  context.Context
	data Data
	defs map[string]ta.Def
	// What a study kind's Run is given (shellinit.go): the shell's Config and the chart's symbol and interval.
	cfg        *Config
	symbol, tf string
}

// Get is the definition of the indicator with the id: a registered kind's for an id with its prefix.
func (l *dataLib) Get(id string) (ta.Def, bool) {
	if k, ok := studyKindOf(id); ok {
		return kindDef(k, kindIndicator(id, nil)), true
	}
	d, ok := l.defs[id]
	return d, ok
}

// Compute is Data.Compute, or the kind's Run for a study of a registered kind.
func (l *dataLib) Compute(id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
	if k, ok := studyKindOf(id); ok {
		if k.Run == nil {
			return &ta.Result{}, nil // the kind runs on its own
		}
		res, err := k.Run(l.ctx, l.cfg, kindIndicator(id, params), l.symbol, l.tf, bars)
		if res == nil && err == nil {
			res = &ta.Result{}
		}
		return res, err
	}
	return l.data.Compute(l.ctx, id, bars, params, on)
}

// indicatorDefs is the list of indicators by id, asked of Data when the shell has none or was told that
// they changed since. When Data can't say, the list the shell had stays, and the error is logged if report
// is true. A shell without a list takes the part that came with the error. Either way the list is asked
// for again until it comes (retryDefs), and then starts a run. It runs on a goroutine of its own.
func (s *Shell) indicatorDefs(ctx context.Context, report bool) map[string]ta.Def {
	st := &s.defs
	want := st.asked.Load()
	st.defsMu.Lock()
	for {
		if st.defsOK && st.defsAsOf >= want {
			defer st.defsMu.Unlock()
			return st.defs
		}
		q := st.defsAsk
		if q == nil || st.defsAskFor < want {
			break
		}
		// Somebody is asking: a run, the picker or IndicatorsChanged. Its answer is this one's too. If Data
		// couldn't say, this one has the list there is, as the asker has: asking again at once would only
		// fail again, once for each that waited. If the asker has no answer because its context ended,
		// this one asks itself.
		st.defsMu.Unlock()
		if defsWaiting != nil {
			defsWaiting()
		}
		select {
		case <-q.done:
		case <-ctx.Done():
			st.defsMu.Lock()
			defer st.defsMu.Unlock()
			// A run whose time ran out goes without the list. When the question it waited for has its
			// answer after all, that starts a run.
			if !errors.Is(ctx.Err(), context.Canceled) {
				st.defsMissed = true
			}
			return st.defs
		}
		st.defsMu.Lock()
		if q.failed && st.defsFailedFor > want {
			defer st.defsMu.Unlock()
			return st.defs
		}
	}
	rerun := false
	defer func() { // after the lock is free and the waiters go on
		if rerun && st.defsCtx.Err() == nil {
			st.defsMu.Lock()
			st.rerunAll()
			st.defsMu.Unlock()
			s.cfg.Wake()
		}
	}()
	asking := &defsQuestion{done: make(chan struct{})}
	st.defsAsk, st.defsAskFor = asking, want
	st.defsMu.Unlock()
	// The waiters go on once the answer is stored, and also if Data.Indicators panics.
	defer func() {
		st.defsMu.Lock()
		if st.defsAsk == asking {
			st.defsAsk = nil
		}
		st.defsMu.Unlock()
		close(asking.done)
	}()
	list, err := s.cfg.Data.Indicators(ctx)
	st.defsMu.Lock()
	defer st.defsMu.Unlock()
	if err != nil {
		if ctx.Err() == nil {
			// Only raised: an older question that failed late doesn't hide a newer one's failure.
			st.defsFailedFor = max(st.defsFailedFor, want+1)
			asking.failed = true // read by the waiters once done is closed
			if report {
				logf("shell: the list of indicators couldn't be read: %v", err)
			}
		}
		if !errors.Is(ctx.Err(), context.Canceled) { // a newer run asks itself, and a closed shell doesn't
			st.defsMissed = true
			if !st.defsRetrying {
				st.defsRetrying = true
				go s.retryDefs()
			}
		}
		if st.defs == nil && len(list) > 0 {
			st.defs, st.defsList = byID(list)
			st.defsVersion++
		}
		return st.defs
	}
	if !st.defsOK || want >= st.defsAsOf {
		st.defs, st.defsList = byID(list)
		st.defsOK, st.defsAsOf = true, want
		st.defsVersion++
		rerun = st.defsMissed
		st.defsMissed = st.defsMissed && want < st.asked.Load()
	}
	return st.defs
}

// retryDefs asks for the list of indicators again after it couldn't be read, until the shell has the list as
// of the last change or is closed. Nothing else would: a chart without live bars starts no runs.
func (s *Shell) retryDefs() {
	st := &s.defs
	for wait := defsRetryFirst; ; wait = min(2*wait, defsRetryMost) {
		select {
		case <-st.defsCtx.Done():
			return
		case <-time.After(wait):
		}
		ctx, cancel := context.WithTimeout(st.defsCtx, runTimeout)
		s.indicatorDefs(ctx, false)
		cancel()
		st.defsMu.Lock()
		if st.defsOK && st.defsAsOf >= st.asked.Load() {
			st.defsRetrying = false
			st.defsMu.Unlock()
			return
		}
		st.defsMu.Unlock()
	}
}

// byID is list by id and in its order, without those whose id an earlier one has.
func byID(list []ta.Def) (map[string]ta.Def, []ta.Def) {
	defs := make(map[string]ta.Def, len(list))
	inOrder := make([]ta.Def, 0, len(list))
	for _, d := range list {
		if _, ok := defs[d.ID]; !ok {
			d = indicators.Shown(d) // the plots in TradingView's order and by its names (49.2)
			defs[d.ID] = d
			inOrder = append(inOrder, d)
		}
	}
	return defs, inOrder
}

// defsQuestion is a question to Data.Indicators in flight: done is closed when it has its answer, and failed
// says whether Data couldn't give one (not because its context ended). Those that waited for it read
// failed, so an older failure for the same change doesn't stand in for this one's.
type defsQuestion struct {
	done   chan struct{}
	failed bool
}

// defsWaiting, when set, is called by indicatorDefs when it waits for another's question. Tests use it.
var defsWaiting func()

// defName is the name of indicator id as the list has it, or id while the list doesn't have it.
func (s *Shell) defName(id string) string {
	st := &s.defs
	st.defsMu.Lock()
	defer st.defsMu.Unlock()
	if d, ok := st.defs[id]; ok {
		return d.Name
	}
	return id
}

// mtfFor is the engine's MTF for the chart of symbol: the bars of another timeframe once they came. Asked
// for a timeframe it hasn't, it starts loading mtfBars of them and answers that they aren't there yet; a
// run starts again when they come.
func (s *Shell) mtfFor(symbol string) indicators.MTF {
	st := &s.studies
	return func(tf string) ([]series.Candle, error, bool) {
		st.mtfMu.Lock()
		defer st.mtfMu.Unlock()
		k := mtfKey{symbol, tf}
		e := st.mtf[k]
		if e == nil && symbol != st.mtfSymbol {
			return nil, nil, false
		}
		if e == nil {
			e = &mtfBarsOf{}
			st.mtf[k] = e
			s.loadMTF(st, k, e, false)
		}
		if e.at.IsZero() {
			return nil, nil, false
		}
		return e.bars, e.err, true
	}
}

// wait is how long after the last load the next may start: mtfMaxAge, and twice as long after each failure in a row
// but the first, up to mtfMaxWait.
func (e *mtfBarsOf) wait() time.Duration {
	w := mtfMaxAge
	for k := 1; k < e.fails && w < mtfMaxWait; k++ {
		w *= 2
	}
	return min(w, mtfMaxWait)
}

// closeDelay is how far behind the market the daily and longer bars of a source may be: a bar asked for at the close
// of a session whose prices are ten minutes old isn't whole. Shorter bars are asked at the chart's own pace.
func closeDelay(tf string, f series.Freshness) time.Duration {
	if series.IsIntraday(tf) {
		return 0
	}
	switch f.Kind {
	case series.Delayed:
		return time.Duration(f.DelayMin) * time.Minute
	case series.UnknownDelay:
		return unknownDelay
	}
	return 0
}

// closeDue loads the daily and longer bars of e's symbol again once the session of the newest has closed, so that
// its value reaches the chart: no live bar comes after a close to do it (onLiveBars). It does so once more closeAgain
// later. It returns the time to look again, zero for none. The caller holds mtfMu.
func (s *Shell) closeDue(st *studies, k mtfKey, e *mtfBarsOf, now time.Time) time.Time {
	if e.loading || e.at.IsZero() || k.symbol != st.mtfSymbol {
		return time.Time{}
	}
	if e.closes == 0 {
		return time.Time{}
	}
	due := time.Unix(e.closes, 0).Add(mtfSettle + e.delay)
	if !e.asked.Before(due) {
		if due = due.Add(closeAgain); !e.asked.Before(due) {
			return time.Time{}
		}
	}
	if again := e.at.Add(e.wait()); e.fails > 0 && again.After(due) {
		due = again
	}
	if now.Before(due) {
		return due
	}
	s.loadMTF(st, k, e, true)
	return time.Time{}
}

// watchCloses does closeDue for every interval the chart's indicators are on, and asks for a frame at the next one.
// A replay goes by its own moment.
func (s *Shell) watchCloses(gtx layout.Context) {
	if s.replay.on {
		return
	}
	st, now := &s.studies, s.cfg.Now()
	st.mtfMu.Lock()
	defer st.mtfMu.Unlock()
	var next time.Time
	for k, e := range st.mtf {
		if at := s.closeDue(st, k, e, now); !at.IsZero() && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}
	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(next.Sub(now))})
	}
}

// mtfAsOf is the moment the bars mtfFor has are from, which tells whether the newest of them had closed.
func (s *Shell) mtfAsOf(symbol string) func(tf string) int64 {
	st := &s.studies
	return func(tf string) int64 {
		st.mtfMu.Lock()
		defer st.mtfMu.Unlock()
		if e := st.mtf[mtfKey{symbol, tf}]; e != nil && !e.at.IsZero() {
			return e.asked.Add(-e.delay).Unix()
		}
		return 0
	}
}

// mtfLate is how late the bars mtfFor has are (series.Chart.Late).
func (s *Shell) mtfLate(symbol string) func(tf string) int64 {
	st := &s.studies
	return func(tf string) int64 {
		st.mtfMu.Lock()
		defer st.mtfMu.Unlock()
		if e := st.mtf[mtfKey{symbol, tf}]; e != nil {
			return e.late
		}
		return 0
	}
}

// loadMTF loads e's bars of st, a chart's studies, on a goroutine. What e had stays until they come, and with
// quiet also when they don't. The caller
// holds mtfMu. It may run on a run's goroutine, so it reads nothing of the slot the shell works on.
func (s *Shell) loadMTF(st *studies, k mtfKey, e *mtfBarsOf, quiet bool) {
	data, now := s.bars(), s.cfg.Now
	ctx, cancel := context.WithTimeout(st.ctx, loadTimeout)
	e.loading, e.cancel = true, cancel
	asked := now()
	go func() {
		ch, err := data.Candles(ctx, k.symbol, k.tf, mtfBars)
		cancel()
		var bars []series.Candle
		if err == nil {
			bars, _ = cleanBars(slices.Clone(ch.Candles))
		}
		st.mtfMu.Lock()
		current := st.mtf[k] == e
		if current && err != nil {
			e.fails++
		} else if current {
			e.fails = 0
		}
		if current && err != nil && quiet {
			// The bars there are stay, with the values they gave: closeDue asks again.
			e.at, e.loading = now(), false
		} else if current {
			e.late, e.delay = ch.Late, closeDelay(k.tf, ch.Freshness)
			e.bars, e.err, e.at, e.asked, e.loading = bars, err, now(), asked, false
			e.closes, _ = indicators.LastEnd(indicators.Bars{List: bars, Tf: k.tf, Symbol: k.symbol})
		}
		st.mtfMu.Unlock()
		if current && st.ctx.Err() == nil {
			st.rerun.Store(true)
			s.cfg.Wake()
		}
	}()
}

// forgetMTF drops the other timeframes' bars, as the browser does when it loads a chart, and cancels their
// loads in flight. From then on only symbol's are loaded. A load calls it when it starts, so that a run
// of the old chart loads nothing more, and again with the symbol the bars came for, which Data may have
// resolved to another id.
func (s *Shell) forgetMTF(symbol string) {
	st := &s.studies
	st.mtfMu.Lock()
	defer st.mtfMu.Unlock()
	st.mtfSymbol = symbol
	for _, e := range st.mtf {
		if e.loading {
			e.cancel()
		}
	}
	clear(st.mtf)
}
