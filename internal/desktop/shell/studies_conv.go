package shell

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/indicators"
)

// What a run's results become on the chart: its studies, their panes, colours, markers and profiles.

// studiesOf turns a run's results into the chart's studies, with their markers and bar colours, in the
// specs' order. An indicator the list doesn't have isn't one: it has no row and draws nothing, as in the
// browser. One that is hidden, failed, waiting or has nothing to draw keeps the pane it would have
// (wouldBePanes), where its row stays.
func studiesOf(lib indicators.Lib, specs []indicators.Spec, res []indicators.Result, tf string, gen uint64) []chart.Study {
	panes := wouldBePanes(lib, specs, res)
	colors := colorCache{}
	precision := precisionsOf(lib, res)
	out := make([]chart.Study, 0, len(res))
	for i := range res {
		r := &res[i]
		if !r.Known {
			continue
		}
		d, _ := lib.Get(r.Spec.ID)
		st := chart.Study{
			ID: r.Spec.UID, Name: indicators.ShortName(d), Args: indicators.LegendArgs(lib, r.Spec, specs, tf), Precision: precision[r.Spec.UID],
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
				sr.Kind, sr.Breaks, sr.Through = chart.LineSeries, r.Breaks, r.Through
				switch l.Dash {
				case "dashed":
					sr.Dash = dash.Dashed(float64(l.Width))
				case "dotted":
					sr.Dash = dash.Dotted(float64(l.Width))
				}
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

// precisionsOf is each result's decimals, by uid: the indicator's own (indicators.Precision), or, when that
// is the symbol's, its parent's, as TradingView formats a moving average on the RSI like the RSI. A chain
// takes its root's.
func precisionsOf(lib indicators.Lib, res []indicators.Result) map[string]int {
	by := make(map[string]*indicators.Result, len(res))
	for i := range res {
		by[res[i].Spec.UID] = &res[i]
	}
	out := make(map[string]int, len(res))
	var of func(r *indicators.Result, depth int) int
	of = func(r *indicators.Result, depth int) int {
		d, _ := lib.Get(r.Spec.ID)
		if p := indicators.Precision(d); p != 0 || depth > len(res) {
			return p
		}
		src, _ := r.Spec.Params["source"].(string)
		if parts := strings.Split(src, ":"); len(parts) > 1 && parts[0] == "ind" {
			if par := by[parts[1]]; par != nil && par.Known {
				return of(par, depth+1)
			}
		}
		return 0
	}
	for i := range res {
		out[res[i].Spec.UID] = of(&res[i], 0)
	}
	return out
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
