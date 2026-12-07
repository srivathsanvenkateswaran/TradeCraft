package indicators

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/ta"
)

// lastBrackets is chart.js's /\(([^)]+)\)$/: the brackets that end the name.
var lastBrackets = regexp.MustCompile(`\(([^)]+)\)$`)

// ShortName is the name the legend shows: the text in the brackets that end the name, up to " / "
// ("Exponential Moving Average (EMA)" is "EMA"), else the whole name.
func ShortName(d ta.Def) string {
	if m := lastBrackets.FindStringSubmatch(d.Name); m != nil {
		if s, _, _ := strings.Cut(m[1], " / "); s != "" {
			return s
		}
	}
	return d.Name
}

// ParamsLabel is chart.js's indicatorParamsLabel, what follows the short name in the legend
// ("14 on RSI 14 (1D)"): the values of the inputs that aren't sources, separated by spaces, then what
// the indicator is built on, then its timeframe when it isn't the chart's. A time input shows its date,
// or "latest" for the key "to" and "pick a bar" for another while it is 0. lib gives the definitions;
// it is "" for an indicator lib doesn't have. all is the pane's specs, where a parent is looked for.
//
// The brief's signature has no lib: the label needs each input's type and default, and in the shell the
// definitions come from shell.Data, which ta's registry doesn't hold for a custom indicator.
func ParamsLabel(lib Lib, sp Spec, all []Spec, chartTf string) string {
	return paramsLabel(lib, sp, all, chartTf, map[string]bool{sp.UID: true})
}

func paramsLabel(lib Lib, sp Spec, all []Spec, chartTf string, seen map[string]bool) string {
	d, ok := lib.Get(sp.ID)
	if !ok {
		return ""
	}
	var nums []string
	for _, in := range d.Inputs {
		if in.Type == "source" {
			continue
		}
		v, ok := sp.Params[in.Key]
		if !ok || v == nil { // JS: params[key] ?? default
			v = in.Default
		}
		if in.Type != "time" {
			nums = append(nums, jsValue(v))
			continue
		}
		switch t, ok := number(v); {
		case ok && t != 0 && !math.IsNaN(t):
			nums = append(nums, time.Unix(int64(t), 0).Format("2 Jan 2006"))
		case in.Key == "to":
			nums = append(nums, "latest")
		default:
			nums = append(nums, "pick a bar")
		}
	}
	label := strings.Join(nums, " ")
	if uid, _, ok := sp.parentRef(); ok {
		var pd ta.Def
		var found bool
		var parent Spec
		for _, x := range all {
			if x.UID == uid {
				parent = x
				pd, found = lib.Get(x.ID)
				break
			}
		}
		switch {
		case !found:
			label += " on (missing)"
		case seen[parent.UID]:
			// Indicators built on each other read one round: the browser would recurse until its
			// stack ran out.
			label += " on " + ShortName(pd)
		default:
			seen[parent.UID] = true
			label += " on " + ShortName(pd) + " " + paramsLabel(lib, parent, all, chartTf, seen)
		}
	}
	if sp.TF != "" && sp.TF != chartTf {
		label += " (" + sp.TF + ")"
	}
	return label
}

// jsValue is String(v) for what a param can hold.
func jsValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "" // Array.join writes null and undefined as ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	}
	if f, ok := number(v); ok {
		return jsString(f)
	}
	return fmt.Sprint(v)
}

// number reads a param that holds a number: float64 from JSON, or an int a Go caller put there.
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

// jsString formats a number as JavaScript's String(n) does.
func jsString(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0:
		return "0"
	}
	if a := math.Abs(v); a < 1e-6 || a >= 1e21 {
		// JS writes 1.5e-7 and 1e+21; Go pads the exponent to two digits.
		s := strconv.FormatFloat(v, 'e', -1, 64)
		mant, exp, _ := strings.Cut(s, "e")
		sign := exp[:1]
		exp = strings.TrimLeft(exp[1:], "0")
		return mant + "e" + sign + exp
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
