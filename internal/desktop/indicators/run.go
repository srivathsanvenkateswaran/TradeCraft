package indicators

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Lib is the indicators that can be computed: ta's registry on the desktop, shell.Data in the shell.
// Custom JavaScript indicators are computed behind it (by internal/customjs, in the server), never here.
type Lib interface {
	Get(id string) (ta.Def, bool)
	// Compute is on bars of the symbol and the interval on says.
	Compute(id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error)
}

// Registry is internal/ta's own: every built-in indicator, and what was registered since.
type Registry struct{}

// Get is ta.Get.
func (Registry) Get(id string) (ta.Def, bool) { return ta.Get(id) }

// Compute is ta.ComputeOn.
func (Registry) Compute(id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error) {
	return ta.ComputeOn(id, bars, params, on)
}

// Line is one output of an indicator, ready to draw.
type Line struct {
	Key, Label string
	Kind       string // "line" or "histogram"
	Color      string // the spec's colour for the key, else the output's
	Width      int
	Dash       string // "dashed" or "dotted"; "" is solid
	Dots       bool
	Values     []float64 // one per bar, and Extend more
}

// Result is one indicator after a run.
type Result struct {
	Spec  Spec
	Known bool   // the lib has the indicator
	Name  string // "EMA 21", "SMA 5 on RSI 14 14", "RSI 14 14 (1D)"; "" when not Known
	// Pane is 0 for the price pane and 1 on for the panes below it, numbered in the order the
	// indicators were computed. It is -1 when the indicator draws nothing: not known, hidden, failed,
	// waiting, or with nothing to draw. A hidden indicator's Lines are still there for the legend. One
	// built on another indicator shares its pane, and draws no levels, even when that one is hidden.
	Pane         int
	Lines        []Line
	Colors       []string // histogram colours by bar
	Breaks       []bool   // a line starts again at bar i
	Through      []bool   // a line goes through bar i, which has no value of its own (OnChart)
	Extend       int      // how many values the lines have past the last bar
	Levels       []float64
	NoAutoscale  bool
	VolumeFormat bool
	Markers      []ta.Marker // only when drawn, and only without a TF
	BarColors    []string    // the same
	Profile      *ta.VolumeProfileSettings
	Session      *ta.SessionProfileSettings
	Range        *ta.RangeProfileSettings
	Err          string
	Pending      bool // waiting for another timeframe's bars
}

// MTF gives the bars of another timeframe: ready false while they are loading. Asked for a timeframe
// it hasn't loaded, it starts that load and answers ready false, as chart.js's loadMtf does; the caller
// runs again when the bars have come.
type MTF func(tf string) (bars []series.Candle, err error, ready bool)

// Times is what the calculations and MapToChart have to know of bars beside them.
type Times struct {
	// Symbol is whose bars they are. Its exchange's trading days are the days of VWAP, pivots and the rest.
	Symbol string
	// AsOf is the moment, in Unix seconds, MTF's bars of tf are from: the last one of them has closed only when
	// it ended by then. It is asked before the bars are. nil is now.
	AsOf func(tf string) int64
	// Late is how late MTF's bars of tf are (Bars.Late), asked after them, and ChartLate the chart's. nil is 0.
	Late      func(tf string) int64
	ChartLate int64
}

const missingSource = "Its source indicator is missing"

// Run is RunAsOf with another timeframe's bars from now.
func Run(ctx context.Context, lib Lib, specs []Spec, bars []series.Candle, chartTf string, mtf MTF, each func()) ([]Result, error) {
	return RunAsOf(ctx, lib, specs, bars, chartTf, mtf, Times{}, each)
}

// RunAsOf computes specs on bars, the bars the chart type shows, as chart.js's renderIndicators does. An
// indicator whose source is another's output ("ind:<uid>:<key>") is computed after it. One with a TF
// other than the chart's is computed on mtf's bars and mapped back with MapToChart; one built on
// such an indicator reads the last value there was on each bar. A calc that fails
// or panics gives that indicator Err and the others still run. Results are in the specs' order.
//
// RunAsOf stops before the next indicator once ctx is done (a newer run has started) and returns ctx's
// error with no results, also when ctx ended while the last one was computed. each, when not nil, is
// called after every indicator; the browser build uses it to yield to the page.
func RunAsOf(ctx context.Context, lib Lib, specs []Spec, bars []series.Candle, chartTf string, mtf MTF, when Times, each func()) ([]Result, error) {
	out := make([]Result, len(specs))
	computed := map[string]*ta.Result{} // chart.js's indResults, by uid
	paneOf := map[string]int{}
	paneIdx := 0
	// A hidden indicator draws nothing, but one built on it goes to the pane it would have had, as on
	// TradingView: paneFor gives that pane the first time it is asked for, and the same one after.
	type hiddenSpec struct {
		overlay bool
		sp      Spec
	}
	hidden := map[string]hiddenSpec{}
	var paneFor func(uid string, depth int) (int, bool)
	paneFor = func(uid string, depth int) (int, bool) {
		if p, ok := paneOf[uid]; ok {
			return p, true
		}
		h, ok := hidden[uid]
		if !ok || depth > len(specs) {
			return 0, false
		}
		var p int
		if puid, _, ok := h.sp.parentRef(); ok {
			if pp, ok := paneFor(puid, depth+1); ok {
				paneOf[uid] = pp
				return pp, true
			}
		}
		if !h.overlay {
			paneIdx++
			p = paneIdx
		}
		paneOf[uid] = p
		return p, true
	}
	n := len(bars)
	one := func(i int) {
		sp := specs[i]
		r := &out[i]
		r.Spec, r.Pane = sp, -1
		d, ok := lib.Get(sp.ID)
		if !ok {
			return
		}
		r.Known = true
		r.Name = ShortName(d)
		if label := ParamsLabel(lib, sp, specs, chartTf); label != "" {
			r.Name += " " + label
		}
		r.NoAutoscale, r.VolumeFormat = d.NoAutoscale, d.VolumeFormat
		if n == 0 {
			computed[sp.UID] = ta.NewResult()
			return
		}
		on, pending, err := compute(lib, sp, bars, chartTf, mtf, when, computed)
		res := on.Shown
		delete(computed, sp.UID)
		switch {
		case pending:
			r.Pending = true
			return
		case err != nil:
			r.Err = err.Error()
			return
		}
		computed[sp.UID] = on.Known
		r.Through = on.Through
		r.Lines, r.Extend = lines(d, sp, res, n)
		r.Colors, r.Breaks = res.Colors, res.Breaks
		if sp.Hidden {
			if len(r.Lines) > 0 {
				hidden[sp.UID] = hiddenSpec{overlay: d.Overlay, sp: sp}
			}
			return
		}
		if sp.TF == "" {
			r.Markers, r.BarColors = res.Markers, res.BarColors
		}
		r.Profile, r.Session, r.Range = res.VolumeProfile, res.SessionProfile, res.RangeProfile
		if len(r.Lines) == 0 {
			if len(r.Markers) > 0 || r.BarColors != nil || r.Profile != nil || r.Session != nil || r.Range != nil {
				r.Pane = 0
			}
			return
		}
		parentPane, onParent := -1, false
		if uid, _, ok := sp.parentRef(); ok {
			parentPane, onParent = paneFor(uid, 0)
		}
		switch {
		case onParent:
			r.Pane = parentPane
		case d.Overlay:
			r.Pane = 0
		default:
			paneIdx++
			r.Pane = paneIdx
		}
		paneOf[sp.UID] = r.Pane
		if !onParent {
			r.Levels = slices.Clone(d.Levels)
		}
	}
	for _, i := range Order(specs) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		one(i)
		if each != nil {
			each()
		}
	}
	// A context that ended during the last indicator ends the run as before any other.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Order is the order Run computes specs in, as indices into specs: by how many indicators each is built
// on, a stable sort as chart.js's, so a source comes before what is built on it. A cycle stops the count.
// Panes are numbered in this order.
func Order(specs []Spec) []int {
	byUID := make(map[string]int, len(specs))
	for i, sp := range specs {
		byUID[sp.UID] = i // new Map(entries): a repeated uid is the last one's
	}
	depth := make([]int, len(specs))
	for i := range specs {
		seen := map[string]bool{}
		for x := specs[i]; ; {
			uid, _, ok := x.parentRef()
			if !ok || seen[x.UID] {
				break
			}
			seen[x.UID] = true
			p, ok := byUID[uid]
			if !ok {
				break
			}
			depth[i]++
			x = specs[p]
		}
	}
	idx := make([]int, len(specs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return depth[idx[a]] < depth[idx[b]] })
	return idx
}

// compute is chart.js's computeIndicator: on another timeframe's bars, on another indicator's output,
// or on the chart's bars.
func compute(lib Lib, sp Spec, bars []series.Candle, chartTf string, mtf MTF, when Times, computed map[string]*ta.Result) (on OnChart, pending bool, err error) {
	uid, key, onParent := sp.parentRef()
	if sp.TF != "" && sp.TF != chartTf {
		ht, err := series.ParseTf(sp.TF)
		if err != nil {
			return OnChart{}, false, err
		}
		ct, err := series.ParseTf(chartTf)
		if err != nil {
			return OnChart{}, false, err
		}
		if ht.Seconds < ct.Seconds {
			return OnChart{}, false, fmt.Errorf("Pick a timeframe at or above the chart's (%s)", chartTf)
		}
		if mtf == nil {
			return OnChart{}, true, nil
		}
		at := time.Now().Unix()
		if when.AsOf != nil {
			at = when.AsOf(sp.TF)
		}
		hb, err, ready := mtf(sp.TF)
		switch {
		case !ready:
			return OnChart{}, true, nil
		case err != nil:
			return OnChart{}, false, err
		case len(hb) == 0:
			return same(ta.NewResult()), false, nil
		}
		params := sp.Params
		if onParent {
			params = withSource(params, "close")
		}
		res, err := call(lib, sp.ID, hb, params, ta.On{Symbol: when.Symbol, Tf: sp.TF})
		if err != nil {
			return OnChart{}, false, err
		}
		higher, shown := Bars{List: hb, Tf: sp.TF, Symbol: when.Symbol}, Bars{List: bars, Tf: chartTf, Late: when.ChartLate, Symbol: when.Symbol}
		if when.Late != nil {
			higher.Late = when.Late(sp.TF)
		}
		return MapToChart(res, higher, shown, !sp.Live, at), false, nil
	}
	if onParent {
		var vals []float64
		var ok bool
		if pr := computed[uid]; pr != nil {
			vals, ok = pr.Series[key]
		}
		if !ok {
			return OnChart{}, false, errors.New(missingSource)
		}
		synth := make([]series.Candle, len(bars))
		for i, b := range bars {
			v := math.NaN()
			if i < len(vals) {
				v = vals[i]
			}
			b.Open, b.High, b.Low, b.Close = v, v, v, v
			synth[i] = b
		}
		res, err := call(lib, sp.ID, synth, withSource(sp.Params, "close"), ta.On{Symbol: when.Symbol, Tf: chartTf})
		return same(res), false, err
	}
	res, err := call(lib, sp.ID, bars, sp.Params, ta.On{Symbol: when.Symbol, Tf: chartTf})
	return same(res), false, err
}

// same is a result on the chart's own bars.
func same(res *ta.Result) OnChart { return OnChart{Shown: res, Known: res} }

// call is lib.Compute with a panic turned into an error, as chart.js's try/catch around the calc.
func call(lib Lib, id string, bars []series.Candle, params map[string]any, on ta.On) (res *ta.Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			res, err = nil, fmt.Errorf("%v", p)
		}
	}()
	res, err = lib.Compute(id, bars, params, on)
	if err == nil && res == nil {
		res = ta.NewResult()
	}
	return res, err
}

// withSource is a copy of params with the source set.
func withSource(params map[string]any, src string) map[string]any {
	out := make(map[string]any, len(params)+1)
	for k, v := range params {
		out[k] = v
	}
	out["source"] = src
	return out
}

// lines are the outputs res has, in the order the chart shows them (Shown), each padded with NaN to the longest so
// that every line has n values and extend more.
func lines(d ta.Def, sp Spec, res *ta.Result, n int) ([]Line, int) {
	var out []Line
	longest := n
	for _, o := range Shown(d).Outputs {
		vals, ok := res.Series[o.Key]
		if !ok {
			continue
		}
		longest = max(longest, len(vals))
		kind := "line"
		if o.Kind == "histogram" {
			kind = "histogram"
		}
		color := o.Color
		if c := sp.Colors[o.Key]; c != "" {
			color = c
		}
		width := o.LineWidth
		if width == 0 {
			width = 1
		}
		dash := o.Dash
		if st := sp.Styles[o.Key]; st != (LineStyle{}) {
			if st.Width > 0 {
				width = st.Width
			}
			if st.Dash == "solid" {
				dash = ""
			} else if st.Dash != "" {
				dash = st.Dash
			}
		}
		out = append(out, Line{Key: o.Key, Label: o.Label, Kind: kind, Color: color, Width: width, Dash: dash, Dots: o.Dots, Values: vals})
	}
	for i := range out {
		if len(out[i].Values) < longest {
			v := make([]float64, longest)
			copy(v, out[i].Values)
			for j := len(out[i].Values); j < longest; j++ {
				v[j] = math.NaN()
			}
			out[i].Values = v
		}
	}
	return out, longest - n
}
