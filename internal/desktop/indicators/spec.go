// Package indicators computes a chart's indicators the way the browser's chart.js does: in the order
// their sources need, on another indicator's output or on a higher timeframe, and in which pane each
// one goes. It does the maths off the UI thread and knows nothing of drawing; it imports no Gio.
package indicators

import (
	"encoding/json"
	"strings"

	"tradecraft/internal/state"
)

// Spec is one indicator of a chart, read from the state's entry.
type Spec struct {
	UID, ID string
	Params  map[string]any // as JSON decodes them: numbers as float64, text as strings
	TF      string         // "" is the chart's
	// Live is whether bars of TF that haven't closed show: TradingView's "Wait for timeframe closes" off.
	Live   bool
	Hidden bool
	Colors map[string]string // output key to #rrggbb
	// Styles is an output's line width and style by output key (state.Indicator.Styles); an output that isn't
	// in it keeps its own.
	Styles map[string]LineStyle
}

// LineStyle is what a spec says of an output's line: its width in dp, 1 to 4, and its style, "solid", "dashed"
// or "dotted". 0 and "" leave the output's own.
type LineStyle struct {
	Width int
	Dash  string
}

// SpecsOf reads a pane's indicators. An indicator without uid or id is left out. Params that aren't a
// JSON object read as none, and colours that aren't strings are skipped. The entries themselves are
// not touched, so whatever else they hold stays in the state.
func SpecsOf(inds []state.Indicator) []Spec {
	out := make([]Spec, 0, len(inds))
	for _, in := range inds {
		if in.UID == nil || *in.UID == "" || in.ID == nil || *in.ID == "" {
			continue
		}
		sp := Spec{UID: *in.UID, ID: *in.ID, Params: map[string]any{}}
		if len(in.Params) > 0 {
			var p map[string]any
			if json.Unmarshal(in.Params, &p) == nil && p != nil {
				sp.Params = p
			}
		}
		if in.TF != nil {
			sp.TF = *in.TF
		}
		sp.Live = in.TFWait != nil && !*in.TFWait
		if in.Hidden != nil {
			sp.Hidden = *in.Hidden
		}
		if len(in.Colors) > 0 {
			var c map[string]any
			if json.Unmarshal(in.Colors, &c) == nil {
				for k, v := range c {
					if s, ok := v.(string); ok {
						if sp.Colors == nil {
							sp.Colors = map[string]string{}
						}
						sp.Colors[k] = s
					}
				}
			}
		}
		if in.Styles != nil {
			for _, k := range in.Styles.Keys() {
				ls, _ := in.Styles.Get(k)
				var st LineStyle
				if ls.Width != nil && *ls.Width >= 1 && *ls.Width <= 4 {
					st.Width = *ls.Width
				}
				if ls.Dash != nil && (*ls.Dash == "solid" || *ls.Dash == "dashed" || *ls.Dash == "dotted") {
					st.Dash = *ls.Dash
				}
				if st != (LineStyle{}) {
					if sp.Styles == nil {
						sp.Styles = map[string]LineStyle{}
					}
					sp.Styles[k] = st
				}
			}
		}
		out = append(out, sp)
	}
	return out
}

// source is the spec's source input, as chart.js reads it: String(params.source || "").
func (sp Spec) source() string {
	s, _ := sp.Params["source"].(string)
	return s
}

// parentRef splits a source "ind:<uid>:<key>" into the uid and the output key. ok is false for any
// other source. As chart.js's src.split(":"), a part past the third is dropped.
func (sp Spec) parentRef() (uid, key string, ok bool) {
	src := sp.source()
	if !strings.HasPrefix(src, "ind:") {
		return "", "", false
	}
	parts := strings.Split(src, ":")
	uid = parts[1]
	if len(parts) > 2 {
		key = parts[2]
	}
	return uid, key, true
}
