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
	if s, ok := shortNames[d.ID]; ok {
		return s
	}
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
	return paramsLabel(lib, sp, all, chartTf, map[string]bool{sp.UID: true}, false)
}

// LegendArgs is the inputs the legend shows after the short name: ParamsLabel with a price source among
// the inputs, in the definition's order, as TradingView's legend has "EMA 9 close" (measurements file,
// 20.3). A source that is another indicator stays " on" it, at the end.
func LegendArgs(lib Lib, sp Spec, all []Spec, chartTf string) string {
	return paramsLabel(lib, sp, all, chartTf, map[string]bool{sp.UID: true}, true)
}

func paramsLabel(lib Lib, sp Spec, all []Spec, chartTf string, seen map[string]bool, sources bool) string {
	nums, on, tf, ok := labelParts(lib, sp, all, chartTf, seen, sources)
	if !ok {
		return ""
	}
	label := strings.Join(nums, " ")
	if on != "" {
		label += " " + on
	}
	if tf != "" {
		label += " (" + tf + ")"
	}
	return label
}

// labelParts is what paramsLabel joins: the inputs' values, "on" and what the indicator is built on, and
// its timeframe when it isn't the chart's. ok is false for an indicator lib doesn't have.
func labelParts(lib Lib, sp Spec, all []Spec, chartTf string, seen map[string]bool, sources bool) (nums []string, on, tf string, ok bool) {
	d, ok := lib.Get(sp.ID)
	if !ok {
		return nil, "", "", false
	}
	inputs := d.Inputs
	var order []string
	if sources {
		order = legendOrder[sp.ID]
	}
	if order != nil {
		inputs = inputs[:0:0]
		for _, key := range order {
			if word, fixed := strings.CutPrefix(key, "="); fixed {
				inputs = append(inputs, ta.Input{Key: key, Type: "word", Default: word})
				continue
			}
			key, optional := strings.CutPrefix(key, "?")
			for _, in := range d.Inputs {
				if in.Key != key {
					continue
				}
				if v, has := sp.Params[key]; optional && (!has || v == nil || jsValue(v) == jsValue(in.Default)) {
					continue
				}
				inputs = append(inputs, in)
			}
		}
	}
	for _, in := range inputs {
		if sp.ID == "hv" && in.Key == "weekly" {
			continue // what 365 becomes on weekly charts is in the settings only
		}
		if in.Type == "word" {
			nums = append(nums, jsValue(in.Default))
			continue
		}
		if in.Type == "source" {
			if src := sourceOf(sp, in); sources && !strings.HasPrefix(src, "ind:") {
				nums = append(nums, src)
			}
			continue
		}
		v, ok := sp.Params[in.Key]
		if !ok || v == nil { // JS: params[key] ?? default
			v = in.Default
		}
		if in.Type != "time" {
			text := jsValue(v)
			if word, ok := legendWords[sp.ID][text]; ok && order != nil {
				text = word
			}
			nums = append(nums, text)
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
			on = "on (missing)"
		case seen[parent.UID]:
			// Indicators built on each other read one round: the browser would recurse until its
			// stack ran out.
			on = "on " + ShortName(pd)
		default:
			seen[parent.UID] = true
			on = "on " + ShortName(pd) + " " + paramsLabel(lib, parent, all, chartTf, seen, sources)
		}
	}
	if sp.TF != "" && sp.TF != chartTf {
		tf = sp.TF
	}
	return nums, on, tf, true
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

// sourceOf is the value of the source input in for sp: its param, else the input's default.
func sourceOf(sp Spec, in ta.Input) string {
	if v, ok := sp.Params[in.Key]; ok && v != nil {
		return jsValue(v)
	}
	return jsValue(in.Default)
}

// fixedPrecision is the indicators whose values TradingView prints with 2 decimals whatever the symbol's
// precision: scores and percentages in a pane of their own. The RSI's was measured (measurements file,
// 20.3); the others are the same kind of number and follow it (P). An indicator not here has the symbol's
// precision, as TradingView prints MACD's on BTCUSDT with its 2.
var fixedPrecision = map[string]int{
	"rsi": 2, "crsi": 2, "stoch": 2, "stochrsi": 2, "cci": 2, "willr": 2, "mfi": 2, "cmo": 2, "rci": 2,
	"uo": 2, "tsi": 2, "smiergodic": 2, "roc": 2, "ppo": 2, "bbpb": 2, "bbw": 2, "rvi": 2, "hv": 2,
	"dmi": 2, "adx": 2, "aroon": 2, "vortex": 2, "chop": 2, "mass": 2, "fisher": 2, "cmf": 2, "volosc": 2,
}

// Precision is how many decimals an indicator's values have (chart.Study.Precision, Ruling 1b-AD): 0 for
// the symbol's price precision, which every indicator on the price pane and every custom one has, or a
// fixed number for an oscillator.
func Precision(d ta.Def) int {
	if d.Overlay {
		return 0
	}
	return fixedPrecision[d.ID]
}
