package shell

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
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
	"tradecraft/internal/state"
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
	// runTimeout bounds one run: a custom indicator that a server computes may not answer.
	runTimeout = loadTimeout
)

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

	// The list of indicators from Data.Indicators, by id. asked counts IndicatorsChanged; the list is as of
	// defsAsOf of them, and asked again by a run that finds it older.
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
	defsAsk       chan struct{}
	defsAskFor    uint64
	defsFailedFor uint64

	// Bars of other timeframes, by symbol and timeframe, for the chart that was loaded last.
	mtfMu sync.Mutex
	mtf   map[mtfKey]*mtfBarsOf

	ctx    context.Context // ended by Close: the other timeframes' loads
	cancel context.CancelFunc

	tip legendTip // the tooltip of the legend button under the pointer

	// volumeRow is whether the volume, while it is off, keeps its legend row with Show: it was hidden with
	// the row's button in this window. A volume turned on from anywhere ends it.
	volumeRow bool

	// What the last run was started with, for the rows of a run that fails as a whole.
	runSpecs []indicators.Spec
	runTf    string
}

// studyRun is a run's result: the chart's studies, computed on the display bars of the chart's Generation
// gen.
type studyRun struct {
	studies []chart.Study
	gen     uint64
}

// mtfKey is another timeframe's bars of a symbol.
type mtfKey struct{ symbol, tf string }

// mtfBarsOf is what came for an mtfKey. at is zero until the first load of it ended. cancel ends the load
// in flight.
type mtfBarsOf struct {
	bars    []series.Candle
	err     error
	at      time.Time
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

// initStudies sets up what runs the indicators. New calls it.
func (s *Shell) initStudies() {
	st := &s.studies
	st.runs.Timeout, st.runs.Wake = runTimeout, s.cfg.Wake
	st.mtf = map[mtfKey]*mtfBarsOf{}
	st.ctx, st.cancel = context.WithCancel(context.Background())
	// The list is asked for at once, since the picker and addIndicator's toast read it. What goes wrong is
	// said by the first run that needs it.
	go s.indicatorDefs(st.ctx, false)
	for i := range s.defaultUIDs {
		s.defaultUIDs[i] = s.nextUID()
	}
	s.prefs.view(func(p *Prefs) { s.chart.LegendCollapsed = p.LegendCollapsed })
	s.onBars(s.onLiveBars)
}

// stopStudies cancels the run in flight and the other timeframes' loads. Close calls it.
func (s *Shell) stopStudies() {
	s.studies.runs.Stop()
	s.studies.cancel()
}

// IndicatorsChanged says that the list of indicators changed: a custom one was saved or deleted. The list
// is asked of Data.Indicators again, and a run starts at the next frame, which it asks for. It may be
// called on any goroutine.
func (s *Shell) IndicatorsChanged() {
	st := &s.studies
	st.asked.Add(1)
	st.rerun.Store(true)
	s.cfg.Wake()
	// The list is asked for now, not only by a run, which a chart without indicators doesn't start: the
	// picker and the toasts read it. Its frame shows what changed.
	go func() {
		s.indicatorDefs(st.ctx, false)
		if st.ctx.Err() == nil {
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
		if !e.loading && !e.at.IsZero() && now.Sub(e.at) > mtfMaxAge {
			s.loadMTF(k, e)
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
	if !ok {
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
	for i := range out {
		out[i].Err = "Couldn't compute it: " + err.Error()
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
	if d := s.chart.Data(); d != nil {
		raw = slices.Clone(d.Bars)
		if d.Symbol != "" {
			symbol = d.Symbol
		}
		if d.Tf != "" {
			tf = d.Tf
		}
	}
	typ, gen := s.chart.Type(), s.chart.Generation()
	st.runSpecs, st.runTf = specs, tf
	data := s.cfg.Data
	var each func()
	if s.cfg.Web {
		each = yieldToPage
	}
	mtf := s.mtfFor(symbol)
	st.runs.Start("indicators", func(ctx context.Context) (*studyRun, error) {
		lib := &dataLib{ctx: ctx, data: data, defs: s.indicatorDefs(ctx, true)}
		bars := chart.DisplayBars(typ, raw)
		res, err := indicators.Run(ctx, lib, specs, bars, tf, mtf, each)
		if err != nil {
			return nil, err
		}
		return &studyRun{studies: studiesOf(lib, specs, res, tf, gen), gen: gen}, nil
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
}

func (l *dataLib) Get(id string) (ta.Def, bool) {
	d, ok := l.defs[id]
	return d, ok
}

func (l *dataLib) Compute(id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
	return l.data.Compute(l.ctx, id, bars, params)
}

// indicatorDefs is the list of indicators by id, asked of Data when the shell has none or was told that
// they changed since. When Data can't say, the list the shell had stays, which may be none, and the
// error is logged if report is true. It runs on a goroutine of its own.
func (s *Shell) indicatorDefs(ctx context.Context, report bool) map[string]ta.Def {
	st := &s.studies
	want := st.asked.Load()
	st.defsMu.Lock()
	for {
		if st.defsOK && st.defsAsOf >= want {
			defer st.defsMu.Unlock()
			return st.defs
		}
		wait := st.defsAsk
		if wait == nil || st.defsAskFor < want {
			break
		}
		// Somebody is asking: a run, the picker or IndicatorsChanged. Its answer is this one's too. If it
		// has none (its context may have ended), this one asks itself.
		st.defsMu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			st.defsMu.Lock()
			defer st.defsMu.Unlock()
			return st.defs
		}
		st.defsMu.Lock()
	}
	asking := make(chan struct{})
	st.defsAsk, st.defsAskFor = asking, want
	st.defsMu.Unlock()
	list, err := s.cfg.Data.Indicators(ctx)
	st.defsMu.Lock()
	defer st.defsMu.Unlock()
	if st.defsAsk == asking {
		st.defsAsk = nil
	}
	close(asking)
	if err != nil {
		if ctx.Err() == nil {
			st.defsFailedFor = want + 1
			if report {
				logf("shell: the list of indicators couldn't be read: %v", err)
			}
		}
		return st.defs
	}
	defs := make(map[string]ta.Def, len(list))
	inOrder := make([]ta.Def, 0, len(list))
	for _, d := range list {
		if _, ok := defs[d.ID]; !ok {
			defs[d.ID] = d
			inOrder = append(inOrder, d)
		}
	}
	if !st.defsOK || want >= st.defsAsOf {
		st.defs, st.defsOK, st.defsAsOf = defs, true, want
		st.defsList, st.defsVersion = inOrder, st.defsVersion+1
	}
	return st.defs
}

// defName is the name of indicator id as the list has it, or id while the list doesn't have it.
func (s *Shell) defName(id string) string {
	st := &s.studies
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
		if e == nil {
			e = &mtfBarsOf{}
			st.mtf[k] = e
			s.loadMTF(k, e)
		}
		if e.at.IsZero() {
			return nil, nil, false
		}
		return e.bars, e.err, true
	}
}

// loadMTF loads e's bars on a goroutine. What e had stays until they come. The caller holds mtfMu.
func (s *Shell) loadMTF(k mtfKey, e *mtfBarsOf) {
	st, data, now := &s.studies, s.cfg.Data, s.cfg.Now
	ctx, cancel := context.WithTimeout(st.ctx, loadTimeout)
	e.loading, e.cancel = true, cancel
	go func() {
		ch, err := data.Candles(ctx, k.symbol, k.tf, mtfBars)
		cancel()
		var bars []series.Candle
		if err == nil {
			bars, _ = cleanBars(slices.Clone(ch.Candles))
		}
		st.mtfMu.Lock()
		current := st.mtf[k] == e
		if current {
			e.bars, e.err, e.at, e.loading = bars, err, now(), false
		}
		st.mtfMu.Unlock()
		if current && st.ctx.Err() == nil {
			st.rerun.Store(true)
			s.cfg.Wake()
		}
	}()
}

// forgetMTF drops the other timeframes' bars, as the browser does when it loads a chart, and cancels their
// loads in flight.
func (s *Shell) forgetMTF() {
	st := &s.studies
	st.mtfMu.Lock()
	defer st.mtfMu.Unlock()
	for _, e := range st.mtf {
		if e.loading {
			e.cancel()
		}
	}
	clear(st.mtf)
}

// studiesOf turns a run's results into the chart's studies, with their markers and bar colours, in the
// specs' order. An indicator the list doesn't have isn't one: it has no row and draws nothing, as in the
// browser. One that is hidden, failed, waiting or has nothing to draw keeps the pane it would have
// (wouldBePanes), where its row stays.
func studiesOf(lib indicators.Lib, specs []indicators.Spec, res []indicators.Result, tf string, gen uint64) []chart.Study {
	panes := wouldBePanes(lib, specs, res)
	colors := colorCache{}
	out := make([]chart.Study, 0, len(res))
	for i := range res {
		r := &res[i]
		if !r.Known {
			continue
		}
		d, _ := lib.Get(r.Spec.ID)
		st := chart.Study{
			ID: r.Spec.UID, Name: indicators.ShortName(d), Args: indicators.LegendArgs(lib, r.Spec, specs, tf), Precision: indicators.Precision(d),
			Pane: panes[i], Levels: r.Levels, NoAutoscale: r.NoAutoscale, VolumeFormat: r.VolumeFormat,
			Hidden: r.Spec.Hidden, Err: r.Err, Pending: r.Pending, Generation: gen,
		}
		for _, l := range r.Lines {
			sr := chart.Series{Label: l.Label, Width: float32(l.Width), Values: l.Values, Color: outputColor(l.Color, l.Kind, colors)}
			switch {
			case l.Kind == "histogram":
				sr.Kind = chart.HistogramSeries
				if r.Colors != nil {
					sr.Colors = make([]color.NRGBA, len(r.Colors))
					for k, c := range r.Colors {
						sr.Colors[k], _ = colors.parse(c)
					}
				}
			case l.Dots:
				sr.Kind = chart.DotsSeries
			default:
				sr.Kind, sr.Breaks = chart.LineSeries, r.Breaks
			}
			st.Series = append(st.Series, sr)
		}
		// Run gives markers and bar colours only to an indicator that is drawn and has no tf, not even the
		// chart's, as the browser takes them.
		if len(r.Markers) > 0 {
			st.Markers = make([]chart.Marker, len(r.Markers))
			for k, m := range r.Markers {
				// A marker without a colour is drawn in the line's default, (P): the browser hands
				// Lightweight Charts none, and its canvas keeps whatever it drew last.
				st.Markers[k] = chart.Marker{Time: m.Time, Position: m.Position, Shape: m.Shape, Text: m.Text,
					Color: outputColor(m.Color, "", colors)}
			}
		}
		st.Profile = profileOf(r)
		if r.BarColors != nil {
			st.BarColors = make([]color.NRGBA, len(r.BarColors))
			for k, c := range r.BarColors {
				if c != "" { // null in the browser: the bar keeps its colour
					st.BarColors[k], _ = colors.parse(c)
				}
			}
		}
		out = append(out, st)
	}
	return out
}

// profileOf is the volume profile a result asks the chart for, or nil. Run gives one only to an indicator
// that is drawn. Rows are truncated as the browser's rows | 0 does it, and a time that isn't a number is
// 0, as its from || 0.
func profileOf(r *indicators.Result) *chart.Profile {
	switch {
	case r.Profile != nil:
		p := r.Profile
		return &chart.Profile{Kind: chart.Visible, Rows: jsInt(p.Rows), Width: p.Width, ValueArea: p.ValueArea}
	case r.Session != nil:
		p := r.Session
		return &chart.Profile{Kind: chart.Sessions, Period: p.Period, Rows: jsInt(p.Rows), Width: p.Width, ValueArea: p.ValueArea}
	case r.Range != nil:
		p := r.Range
		return &chart.Profile{Kind: chart.FixedRange, From: int64(jsInt(p.From)), To: int64(jsInt(p.To)),
			Rows: jsInt(p.Rows), Width: p.Width, ValueArea: p.ValueArea}
	}
	return nil
}

// jsInt is v truncated towards 0, and 0 for what isn't a finite number or is too large to be a time.
func jsInt(v float64) int {
	if math.IsNaN(v) || math.Abs(v) > 1<<52 {
		return 0
	}
	return int(v)
}

// wouldBePanes is the chart pane of each result. A drawn one has the pane Run gave it. One that isn't
// drawn has the pane it would have: its parent's when it is built on another indicator, else the price
// pane for an overlay and a new pane otherwise, as TradingView keeps a hidden indicator's pane with its
// row. Panes are numbered from 1 in the order Run computes in, which is the order Run numbers them in,
// and a pane that Run gave to the children of a hidden indicator is that one's.
func wouldBePanes(lib indicators.Lib, specs []indicators.Spec, res []indicators.Result) []int {
	out := make([]int, len(res))
	const price = "0"
	keyOf := map[string]string{} // a result's pane, by uid: price, "run <n>" or "uid <uid>"
	runKey := map[int]string{}   // Run's pane number to its key
	number := map[string]int{}   // a key's pane number
	parent := func(sp indicators.Spec) (string, bool) {
		src, _ := sp.Params["source"].(string)
		if !strings.HasPrefix(src, "ind:") {
			return "", false
		}
		parts := strings.Split(src, ":")
		return keyOf[parts[1]], keyOf[parts[1]] != ""
	}
	for _, i := range indicators.Order(specs) {
		r := &res[i]
		if !r.Known {
			continue
		}
		pk, onParent := parent(r.Spec)
		var key string
		switch {
		case r.Pane == 0:
			key = price
		case r.Pane > 0:
			if key = runKey[r.Pane]; key == "" {
				key = "run " + strconv.Itoa(r.Pane)
				if onParent && pk != price {
					key = pk
				}
				runKey[r.Pane] = key
			}
		case onParent:
			key = pk
		default:
			if d, _ := lib.Get(r.Spec.ID); d.Overlay {
				key = price
			} else {
				key = "uid " + r.Spec.UID
			}
		}
		keyOf[r.Spec.UID] = key
		if key != price && number[key] == 0 {
			number[key] = len(number) + 1
		}
		out[i] = number[key]
	}
	return out
}

// sameIndicators is whether a and b compute and show the same: their keys besides the ones the shell
// doesn't read are equal.
func sameIndicators(a, b []state.Indicator) bool {
	return slices.EqualFunc(a, b, func(x, y state.Indicator) bool {
		str := func(p, q *string) bool { return p == nil && q == nil || p != nil && q != nil && *p == *q }
		hid := func(p *bool) bool { return p != nil && *p }
		return str(x.UID, y.UID) && str(x.ID, y.ID) && str(x.TF, y.TF) && hid(x.Hidden) == hid(y.Hidden) &&
			bytes.Equal(x.Params, y.Params) && bytes.Equal(x.Colors, y.Colors)
	})
}

// legendEvents does what was clicked in the legend: Hide and Remove change the state, the title opens
// symbol search, the collapse button hides the rows on the price pane, Settings opens the indicator's
// settings (Task 42). The volume's row has the buttons of an indicator's.
func (s *Shell) legendEvents() {
	for _, e := range s.chart.LegendEvents() {
		switch e.Act {
		case chart.ActTitle:
			if s.header.onSymbol != nil {
				s.header.onSymbol()
			}
		case chart.ActCollapse:
			s.setLegendCollapsed(!s.chart.LegendCollapsed)
		case chart.ActHide:
			if e.Study == chart.LegendVolume {
				s.toggleVolume()
			} else {
				s.toggleIndicator(e.Study)
			}
		case chart.ActRemove:
			if e.Study == chart.LegendVolume {
				s.removeVolume()
			} else {
				s.removeIndicator(e.Study)
			}
		case chart.ActSettings:
			if e.Study != chart.LegendVolume && s.openIndicatorSettings != nil {
				s.openIndicatorSettings(e.Study)
			}
		}
	}
}

// legendTooltip shows the tooltip of the legend button under the pointer: its name, as TradingView's.
// chartAt is where the chart is in the window.
func (s *Shell) legendTooltip(gtx layout.Context, chartAt image.Point) {
	act, r, ok := s.chart.LegendHover()
	t := &s.studies.tip
	if !ok {
		t.spot = nil
		return
	}
	r = r.Add(chartAt)
	if t.spot == nil || t.act != act || t.r != r {
		*t = legendTip{act: act, r: r, spot: &kit.Spot{}}
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	t.spot.Layout(gtx, s.th, r.Size(), true, kit.Tip{Name: s.chart.LegendTip()})
}

// changeIndicators changes the indicators of the pane on screen with fn, in one State.Update. Each entry
// keeps the keys fn doesn't set, also those the shell doesn't know.
func (s *Shell) changeIndicators(fn func(inds []state.Indicator) []state.Indicator) {
	s.change(func(_ *state.State, p *state.Pane) { p.Indicators = fn(p.Indicators) })
}

// addIndicator adds indicator id with its default inputs to the pane on screen, after the others, and says
// so as the browser does: "Added <name>". One with a time input isn't announced: its anchor is asked for
// next, which says where to click (web/js/app.js, the Indicators dialog's click). It returns the new
// entry's uid.
func (s *Shell) addIndicator(id string) (uid string) {
	uid = s.nextUID()
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		u, i := uid, id
		return append(inds, state.Indicator{UID: &u, ID: &i, Params: json.RawMessage(`{}`)})
	})
	if d, ok := s.indicatorDef(id); !ok || !slices.ContainsFunc(d.Inputs, func(in ta.Input) bool { return in.Type == "time" }) {
		s.host.Toast("Added "+s.defName(id), kit.Info)
	}
	return uid
}

// removeIndicator takes the indicator uid off the pane on screen, and only that entry: one built on it
// then says that its source is missing, as in the browser.
func (s *Shell) removeIndicator(uid string) {
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		return slices.DeleteFunc(inds, func(in state.Indicator) bool { return in.UID != nil && *in.UID == uid })
	})
}

// toggleIndicator hides the indicator uid, or shows it when it is hidden. As the browser does, it writes
// hidden false when it shows it again.
func (s *Shell) toggleIndicator(uid string) {
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		for i := range inds {
			if in := &inds[i]; in.UID != nil && *in.UID == uid {
				h := !(in.Hidden != nil && *in.Hidden)
				in.Hidden = &h
			}
		}
		return inds
	})
}

// setIndicator gives the indicator uid new inputs, colours and timeframe, as the browser's settings
// dialog does when it is applied: params and colors are replaced, and tf "" is the chart's, which takes
// the key away. Its other keys stay.
func (s *Shell) setIndicator(uid string, params map[string]any, colors map[string]string, tf string) {
	p, err := json.Marshal(params)
	if err != nil || params == nil {
		p = json.RawMessage(`{}`)
	}
	c, err := json.Marshal(colors)
	if err != nil || colors == nil {
		c = json.RawMessage(`{}`)
	}
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		for i := range inds {
			if in := &inds[i]; in.UID != nil && *in.UID == uid {
				in.Params, in.Colors, in.TF = p, c, nil
				if tf != "" {
					t := tf
					in.TF = &t
				}
			}
		}
		return inds
	})
}

// toggleVolume hides the volume, keeping its legend row with Show, or shows it again.
func (s *Shell) toggleVolume() {
	show := !s.shown.Volume
	s.setVolume(show, !show)
}

// removeVolume takes the volume and its legend row away. The browser's settings show it again.
func (s *Shell) removeVolume() { s.setVolume(false, false) }

// setVolume writes the browser's settings.volume, the only volume setting the state has. That the row of a
// hidden volume stays with Show is the window's alone (studies.volumeRow): the state reads the same in the
// window and the browser, whatever happened before.
func (s *Shell) setVolume(show, keepRow bool) {
	s.studies.volumeRow = keepRow
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.Volume = &show
	})
}

// setLegendCollapsed hides the legend's rows on the price pane, or shows them, and remembers it in the
// preferences.
func (s *Shell) setLegendCollapsed(on bool) {
	s.chart.LegendCollapsed = on
	s.prefs.change(func(p *Prefs) bool {
		if p.LegendCollapsed == on {
			return false
		}
		p.LegendCollapsed = on
		return true
	})
}
