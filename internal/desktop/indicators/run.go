package indicators

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Lib is the indicators that can be computed: ta's registry on the desktop, shell.Data in the shell.
// Custom JavaScript indicators are computed behind it (by internal/customjs, in the server), never here.
type Lib interface {
	Get(id string) (ta.Def, bool)
	Compute(id string, bars []series.Candle, params map[string]any) (*ta.Result, error)
}

// Registry is internal/ta's own: every built-in indicator, and what was registered since.
type Registry struct{}

// Get is ta.Get.
func (Registry) Get(id string) (ta.Def, bool) { return ta.Get(id) }

// Compute is ta.Compute.
func (Registry) Compute(id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
	return ta.Compute(id, bars, params)
}

// Line is one output of an indicator, ready to draw.
type Line struct {
	Key, Label string
	Kind       string // "line" or "histogram"
	Color      string // the spec's colour for the key, else the output's
	Width      int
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
	// waiting, or with nothing to draw. A hidden indicator's Lines are still there for the legend.
	Pane         int
	Lines        []Line
	Colors       []string // histogram colours by bar
	Breaks       []bool   // a line starts again at bar i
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

// MTF gives the bars of another timeframe: ready false while they are loading.
type MTF func(tf string) (bars []series.Candle, err error, ready bool)

const missingSource = "Its source indicator is missing"

// Run computes specs on bars, the bars the chart type shows, as chart.js's renderIndicators does. An
// indicator whose source is another's output ("ind:<uid>:<key>") is computed after it. One with a TF
// other than the chart's is computed on mtf's bars and mapped back with MapToChart. A calc that fails
// or panics gives that indicator Err and the others still run. Results are in the specs' order.
func Run(lib Lib, specs []Spec, bars []series.Candle, chartTf string, mtf MTF) []Result {
	out := make([]Result, len(specs))
	computed := map[string]*ta.Result{} // chart.js's indResults, by uid
	paneOf := map[string]int{}
	paneIdx := 0
	n := len(bars)
	for _, i := range order(specs) {
		sp := specs[i]
		r := &out[i]
		r.Spec, r.Pane = sp, -1
		d, ok := lib.Get(sp.ID)
		if !ok {
			continue
		}
		r.Known = true
		r.Name = ShortName(d)
		if label := ParamsLabel(lib, sp, specs, chartTf); label != "" {
			r.Name += " " + label
		}
		r.NoAutoscale, r.VolumeFormat = d.NoAutoscale, d.VolumeFormat
		if n == 0 {
			computed[sp.UID] = ta.NewResult()
			continue
		}
		res, pending, err := compute(lib, sp, bars, chartTf, mtf, computed)
		delete(computed, sp.UID)
		switch {
		case pending:
			r.Pending = true
			continue
		case err != nil:
			r.Err = err.Error()
			continue
		}
		computed[sp.UID] = res
		r.Lines, r.Extend = lines(d, sp, res, n)
		r.Colors, r.Breaks = res.Colors, res.Breaks
		if sp.Hidden {
			continue
		}
		if sp.TF == "" {
			r.Markers, r.BarColors = res.Markers, res.BarColors
		}
		r.Profile, r.Session, r.Range = res.VolumeProfile, res.SessionProfile, res.RangeProfile
		if len(r.Lines) == 0 {
			if len(r.Markers) > 0 || r.BarColors != nil || r.Profile != nil || r.Session != nil || r.Range != nil {
				r.Pane = 0
			}
			continue
		}
		parentPane, onParent := -1, false
		if uid, _, ok := sp.parentRef(); ok {
			parentPane, onParent = paneOf[uid]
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
			r.Levels = d.Levels
		}
	}
	return out
}

// order is the order to compute specs in: by how many indicators each is built on, a stable sort as
// chart.js's, so a source comes before what is built on it. A cycle stops the count.
func order(specs []Spec) []int {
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
func compute(lib Lib, sp Spec, bars []series.Candle, chartTf string, mtf MTF, computed map[string]*ta.Result) (res *ta.Result, pending bool, err error) {
	uid, key, onParent := sp.parentRef()
	if sp.TF != "" && sp.TF != chartTf {
		ht, err := series.ParseTf(sp.TF)
		if err != nil {
			return nil, false, err
		}
		ct, err := series.ParseTf(chartTf)
		if err != nil {
			return nil, false, err
		}
		if ht.Seconds < ct.Seconds {
			return nil, false, fmt.Errorf("Pick a timeframe at or above the chart's (%s)", chartTf)
		}
		if mtf == nil {
			return nil, true, nil
		}
		hb, err, ready := mtf(sp.TF)
		switch {
		case !ready:
			return nil, true, nil
		case err != nil:
			return nil, false, err
		case len(hb) == 0:
			return ta.NewResult(), false, nil
		}
		params := sp.Params
		if onParent {
			params = withSource(params, "close")
		}
		res, err := call(lib, sp.ID, hb, params)
		if err != nil {
			return nil, false, err
		}
		return MapToChart(res, hb, sp.TF, bars, chartTf), false, nil
	}
	if onParent {
		var vals []float64
		var ok bool
		if pr := computed[uid]; pr != nil {
			vals, ok = pr.Series[key]
		}
		if !ok {
			return nil, false, errors.New(missingSource)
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
		res, err := call(lib, sp.ID, synth, withSource(sp.Params, "close"))
		return res, false, err
	}
	res, err = call(lib, sp.ID, bars, sp.Params)
	return res, false, err
}

// call is lib.Compute with a panic turned into an error, as chart.js's try/catch around the calc.
func call(lib Lib, id string, bars []series.Candle, params map[string]any) (res *ta.Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			res, err = nil, fmt.Errorf("%v", p)
		}
	}()
	res, err = lib.Compute(id, bars, params)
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

// lines are the outputs res has, in the definition's order, each padded with NaN to the longest so
// that every line has n values and extend more.
func lines(d ta.Def, sp Spec, res *ta.Result, n int) ([]Line, int) {
	var out []Line
	longest := n
	for _, o := range d.Outputs {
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
		out = append(out, Line{Key: o.Key, Label: o.Label, Kind: kind, Color: color, Width: width, Dots: o.Dots, Values: vals})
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
