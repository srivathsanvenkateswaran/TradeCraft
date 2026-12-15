package ta

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"tradecraft/internal/series"
)

// The custom indicator format (docs/custom-indicators.md) is checked before an indicator loads, so a
// malformed file is refused with every problem named instead of breaking a chart later.
//
// The checks run on a Spec: the definition as a JS object exported to Go (goja's Value.Export gives
// exactly this), so a JS file gets the same messages as in the Node app. Def.Spec converts a Go Def.

// Spec is an indicator definition as plain JS-like values: map[string]any objects, []any lists,
// numbers (any Go numeric type), strings, bools and nil. "calc" is a CalcFunc or a RawCalcFunc.
type Spec = map[string]any

// RawCalcFunc is a calc that returns the JS result object as plain values (a JS function wrapped by
// the goja adapter): map[string]any with []any lists, numbers, strings and nil. ResultFromRaw turns it
// into a Result.
type RawCalcFunc func(bars []series.Candle, p Params) (any, error)

var (
	inputTypes      = []string{"int", "float", "select", "source", "time"}
	priceFields     = []string{"close", "open", "high", "low", "hl2", "hlc3", "ohlc4", "hlcc4", "volume"}
	markerPositions = []string{"aboveBar", "belowBar", "inBar"}
	markerShapes    = []string{"arrowUp", "arrowDown", "circle", "square"}
	keyRe           = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
)

// PriceFields are the values a "source" input can take.
func PriceFields() []string { return slices.Clone(priceFields) }

// TrialBars are n made-up daily bars, the same every time, for the trial run.
func TrialBars(n int) []series.Candle {
	out := make([]series.Candle, n)
	price, seed := 100.0, 42.0
	rand := func() float64 {
		seed = math.Mod(seed*16807, 2147483647)
		return seed / 2147483647
	}
	for i := range out {
		open := price
		price = jsMax(1, price*(1+float64((rand()-0.5)*0.04)))
		high := jsMax(open, price) * (1 + float64(rand()*0.01))
		low := jsMin(open, price) * (1 - float64(rand()*0.01))
		out[i] = series.Candle{
			Time: 1577836800 + int64(i)*86400, Open: open, High: high, Low: low, Close: price,
			Volume: jsRound(1000 + float64(rand()*9000)),
		}
	}
	return out
}

// Problems lists everything wrong with a definition, in the JS wording; empty when it is fine. With run
// set (the JS default) a definition that passes the static checks is also run on 300 test bars, and calc
// must return one value per bar for every output.
func Problems(spec any, run bool) []string {
	def, ok := spec.(map[string]any)
	if !ok {
		return []string{"the file must `export default { name, calc(bars, p, ta) { ... } }`"}
	}
	problems := []string{}
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	name, isStr := def["name"].(string)
	switch {
	case !isStr || strings.TrimSpace(name) == "":
		add("it needs a `name` (text)")
	case len(utf16.Encode([]rune(name))) > 80:
		add("its `name` is longer than 80 characters")
	}
	if !isCalc(def["calc"]) {
		add("it needs a `calc(bars, p, ta)` function")
	}
	if v, set := def["overlay"]; set && !isUndefined(v) {
		if _, ok := v.(bool); !ok {
			add("`overlay` must be true or false")
		}
	}

	inputsV := def["inputs"]
	var inputs []any
	if inputsV == nil {
		inputs = []any{}
	} else if l, ok := asList(inputsV); ok {
		inputs = l
	} else {
		add("`inputs` must be a list")
	}
	seen := map[string]bool{}
	for k, raw := range inputs {
		inp, _ := raw.(map[string]any)
		key, keyIsStr := inp["key"].(string)
		at := fmt.Sprintf("input %d", k+1)
		if keyIsStr {
			at = fmt.Sprintf("input %q", key)
		}
		if inp == nil {
			add("%s: must be an object like { key, type, default }", at)
			continue
		}
		if !keyIsStr || !keyRe.MatchString(key) {
			add("%s: `key` must be letters, digits or _ and start with a letter", at)
		} else if seen[key] {
			add("%s: the key is used twice", at)
		}
		if keyIsStr {
			seen[key] = true
		}
		typ, _ := inp["type"].(string)
		if !slices.Contains(inputTypes, typ) {
			add("%s: `type` must be one of %s", at, strings.Join(inputTypes, ", "))
			continue
		}
		d := inp["default"]
		if typ == "int" && !isInteger(d) {
			add("%s: an int input needs a whole-number default", at)
		}
		if typ == "float" && !isFinite(d) {
			add("%s: a float input needs a number default", at)
		}
		if typ == "time" && !(isFinite(d) && num(d) >= 0) {
			add("%s: a time input's default is a bar time in seconds, or 0", at)
		}
		if typ == "select" {
			opts, ok := asList(inp["options"])
			allStr := ok && len(opts) > 0
			for _, o := range opts {
				if _, s := o.(string); !s {
					allStr = false
				}
			}
			if !allStr {
				add("%s: a select input needs `options`, a list of text choices", at)
			} else if ds, ok := d.(string); !ok || !slices.Contains(opts, any(ds)) {
				add("%s: its default must be one of its options", at)
			}
		}
		if typ == "source" {
			if key != "source" || !keyIsStr {
				add("%s: a source input's key must be \"source\"", at)
			}
			if ds, ok := d.(string); !ok || !slices.Contains(priceFields, ds) {
				add("%s: a source input's default must be one of %s", at, strings.Join(priceFields, ", "))
			}
		}
		for _, m := range []string{"min", "max"} {
			if v, set := inp[m]; set && !isUndefined(v) && !isFinite(v) {
				add("%s: `%s` must be a number", at, m)
			}
		}
	}

	outputs, ok := asList(def["outputs"])
	if !ok || len(outputs) == 0 {
		add("`outputs` must be a list with at least one output")
		outputs = nil
	}
	outKeys := map[string]bool{}
	for k, raw := range outputs {
		o, _ := raw.(map[string]any)
		key, keyIsStr := o["key"].(string)
		at := fmt.Sprintf("output %d", k+1)
		if keyIsStr {
			at = fmt.Sprintf("output %q", key)
		}
		if o == nil {
			add("%s: must be an object like { key, kind, color }", at)
			continue
		}
		if !keyIsStr || !keyRe.MatchString(key) {
			add("%s: `key` must be letters, digits or _ and start with a letter", at)
		} else if outKeys[key] {
			add("%s: the key is used twice", at)
		}
		if keyIsStr {
			outKeys[key] = true
		}
		if v, set := o["kind"]; set && !isUndefined(v) {
			if s, _ := v.(string); s != "line" && s != "histogram" {
				add("%s: `kind` must be \"line\" or \"histogram\"", at)
			}
		}
		if v, set := o["color"]; set && !isUndefined(v) {
			if s, ok := v.(string); !ok || strings.TrimSpace(s) == "" {
				add("%s: `color` must be a colour like #2962ff", at)
			}
		}
		if v, set := o["lineWidth"]; set && !isUndefined(v) {
			if !(isInteger(v) && num(v) >= 1 && num(v) <= 4) {
				add("%s: `lineWidth` must be 1, 2, 3 or 4", at)
			}
		}
	}
	if v, set := def["levels"]; set && !isUndefined(v) {
		l, ok := asList(v)
		for _, x := range l {
			if !isFinite(x) {
				ok = false
			}
		}
		if !ok {
			add("`levels` must be a list of numbers")
		}
	}

	// A trial run on test bars: calc must return one value per bar for every output.
	if run && len(problems) == 0 {
		bars := TrialBars(300)
		p := Params{}
		for _, raw := range inputs {
			inp := raw.(map[string]any)
			p[inp["key"].(string)] = inp["default"]
		}
		res, err := callRaw(def["calc"], bars, p)
		if err != nil {
			add("calc() stopped with an error on test bars: %s", err.Error())
			return problems
		}
		obj, isObj := res.(map[string]any)
		if _, isList := res.([]any); isList {
			obj, isObj = map[string]any{}, true // an array is an object in JS, just one without these keys
		}
		if !isObj || obj == nil {
			add("calc() must return an object, like { value: [...] }")
			return problems
		}
		for _, raw := range outputs {
			key := raw.(map[string]any)["key"].(string)
			v, ok := asList(obj[key])
			switch {
			case !ok:
				add("output %q: calc() returned no list for it. Return { %s: [...] }", key, key)
			case len(v) != len(bars):
				add("output %q: calc() returned %d values, but there are %d bars. Return one value per bar (NaN where there isn't one)", key, len(v), len(bars))
			default:
				for _, x := range v {
					if !isUndefined(x) && !isNumber(x) {
						add("output %q: every value must be a number (or NaN/null)", key)
						break
					}
				}
			}
		}
		if bc, set := obj["barColors"]; set && !isUndefined(bc) {
			l, ok := asList(bc)
			ok = ok && len(l) == len(bars)
			for _, c := range l {
				if _, s := c.(string); !s && !isUndefined(c) {
					ok = false
				}
			}
			if !ok {
				add("barColors: return one colour per bar (%d), like \"#26a69a\", or null to keep a bar's normal colour", len(bars))
			}
		}
		if ms, set := obj["markers"]; set && !isUndefined(ms) {
			l, ok := asList(ms)
			for _, raw := range l {
				m, _ := raw.(map[string]any)
				pos, _ := m["position"].(string)
				shape, _ := m["shape"].(string)
				if m == nil || !isFinite(m["time"]) || !slices.Contains(markerPositions, pos) || !slices.Contains(markerShapes, shape) {
					ok = false
				}
			}
			if !ok {
				add("markers: each needs a time in seconds, a position (%s) and a shape (%s)",
					strings.Join(markerPositions, ", "), strings.Join(markerShapes, ", "))
			}
		}
	}
	return problems
}

// Validate is Problems as an error listing them all (JS validateIndicator).
func Validate(spec any, run bool) error {
	problems := Problems(spec, run)
	if len(problems) == 0 {
		return nil
	}
	return errors.New("This indicator doesn't follow the format (docs/custom-indicators.md):\n- " + strings.Join(problems, "\n- "))
}

// RegisterSpec registers a custom indicator given as a JS-like object (from the goja adapter), with the
// JS registerIndicator defaults: group "Custom", overlay true, no inputs, one orange "value" line.
func RegisterSpec(spec Spec) (Def, error) {
	id, _ := spec["id"].(string)
	if id == "" {
		return Def{}, errors.New("A custom indicator needs an id")
	}
	full := Spec{"group": "Custom", "overlay": true, "inputs": []any{}}
	label := spec["name"]
	if s, _ := label.(string); s == "" {
		label = id
	}
	full["outputs"] = []any{map[string]any{"key": "value", "label": label, "kind": "line", "color": "#ff9800"}}
	for k, v := range spec {
		full[k] = v
	}
	if err := Validate(full, true); err != nil {
		return Def{}, err
	}
	def := DefFromSpec(full)
	put(def)
	return def, nil
}

// DefFromSpec converts a definition that passed Problems into a Def. Its calc's raw results go through
// ResultFromRaw.
func DefFromSpec(spec Spec) Def {
	d := Def{Inputs: []Input{}, Outputs: []Output{}}
	d.ID, _ = spec["id"].(string)
	d.Name, _ = spec["name"].(string)
	d.Group, _ = spec["group"].(string)
	d.Overlay, _ = spec["overlay"].(bool)
	d.NoAutoscale, _ = spec["noAutoscale"].(bool)
	d.VolumeFormat, _ = spec["volumeFormat"].(bool)
	ins, _ := asList(spec["inputs"])
	for _, raw := range ins {
		m, _ := raw.(map[string]any)
		in := Input{Default: m["default"]}
		in.Key, _ = m["key"].(string)
		in.Label, _ = m["label"].(string)
		in.Type, _ = m["type"].(string)
		if f, ok := toNumber(in.Default); ok && isNumber(in.Default) {
			in.Default = f
		}
		if opts, ok := asList(m["options"]); ok {
			for _, o := range opts {
				s, _ := o.(string)
				in.Options = append(in.Options, s)
			}
		}
		if isFinite(m["min"]) {
			in.Min = fp(num(m["min"]))
		}
		if isFinite(m["max"]) {
			in.Max = fp(num(m["max"]))
		}
		d.Inputs = append(d.Inputs, in)
	}
	outs, _ := asList(spec["outputs"])
	for _, raw := range outs {
		m, _ := raw.(map[string]any)
		var o Output
		o.Key, _ = m["key"].(string)
		o.Label, _ = m["label"].(string)
		o.Kind, _ = m["kind"].(string)
		o.Color, _ = m["color"].(string)
		o.Dots, _ = m["dots"].(bool)
		if d, _ := m["dash"].(string); d == "dashed" || d == "dotted" {
			o.Dash = d
		}
		if isInteger(m["lineWidth"]) {
			o.LineWidth = int(num(m["lineWidth"]))
		}
		d.Outputs = append(d.Outputs, o)
	}
	if lv, ok := asList(spec["levels"]); ok {
		for _, x := range lv {
			d.Levels = append(d.Levels, num(x))
		}
	}
	calc := spec["calc"]
	d.Calc = func(bars []series.Candle, p Params) (*Result, error) {
		if c := typedCalc(calc); c != nil {
			return c(bars, p)
		}
		raw, err := callRaw(calc, bars, p)
		if err != nil {
			return nil, err
		}
		return ResultFromRaw(raw)
	}
	return d
}

// Spec returns the definition as a JS-like object, for Problems.
func (d Def) Spec() Spec {
	s := Spec{"id": d.ID, "name": d.Name, "group": d.Group, "overlay": d.Overlay}
	if d.NoAutoscale {
		s["noAutoscale"] = true
	}
	if d.VolumeFormat {
		s["volumeFormat"] = true
	}
	if d.Calc != nil {
		s["calc"] = d.Calc
	}
	ins := make([]any, len(d.Inputs))
	for i, in := range d.Inputs {
		m := map[string]any{"key": in.Key, "type": in.Type, "default": in.Default}
		if in.Label != "" {
			m["label"] = in.Label
		}
		if in.Options != nil {
			opts := make([]any, len(in.Options))
			for j, o := range in.Options {
				opts[j] = o
			}
			m["options"] = opts
		}
		if in.Min != nil {
			m["min"] = *in.Min
		}
		if in.Max != nil {
			m["max"] = *in.Max
		}
		ins[i] = m
	}
	s["inputs"] = ins
	outs := make([]any, len(d.Outputs))
	for i, o := range d.Outputs {
		m := map[string]any{"key": o.Key}
		if o.Label != "" {
			m["label"] = o.Label
		}
		if o.Kind != "" {
			m["kind"] = o.Kind
		}
		if o.Color != "" {
			m["color"] = o.Color
		}
		if o.LineWidth != 0 {
			m["lineWidth"] = o.LineWidth
		}
		if o.Dash != "" {
			m["dash"] = o.Dash
		}
		if o.Dots {
			m["dots"] = true
		}
		outs[i] = m
	}
	s["outputs"] = outs
	if d.Levels != nil {
		lv := make([]any, len(d.Levels))
		for i, x := range d.Levels {
			lv[i] = x
		}
		s["levels"] = lv
	}
	return s
}

// Raw returns the result as the JS object would look exported to Go: series as []any of float64, ""
// bar colours as nil, markers as objects. Problems checks a typed calc's result through it.
func (r *Result) Raw() map[string]any {
	out := map[string]any{}
	for k, s := range r.Series {
		l := make([]any, len(s))
		for i, v := range s {
			l[i] = v
		}
		out[k] = l
	}
	if r.Markers != nil {
		l := make([]any, len(r.Markers))
		for i, m := range r.Markers {
			mm := map[string]any{"time": m.Time, "position": m.Position, "shape": m.Shape}
			if m.Color != "" {
				mm["color"] = m.Color
			}
			if m.Text != "" {
				mm["text"] = m.Text
			}
			l[i] = mm
		}
		out["markers"] = l
	}
	if r.Colors != nil {
		l := make([]any, len(r.Colors))
		for i, c := range r.Colors {
			l[i] = c
		}
		out["colors"] = l
	}
	if r.BarColors != nil {
		l := make([]any, len(r.BarColors))
		for i, c := range r.BarColors {
			if c != "" {
				l[i] = c
			}
		}
		out["barColors"] = l
	}
	if r.Breaks != nil {
		l := make([]any, len(r.Breaks))
		for i, b := range r.Breaks {
			l[i] = b
		}
		out["breaks"] = l
	}
	if r.ExtendBars != nil {
		out["extendBars"] = *r.ExtendBars
	}
	if r.VolumeProfile != nil {
		out["volumeProfile"] = map[string]any{"rows": r.VolumeProfile.Rows, "width": r.VolumeProfile.Width, "valueArea": r.VolumeProfile.ValueArea}
	}
	if r.SessionProfile != nil {
		sp := r.SessionProfile
		out["sessionProfile"] = map[string]any{"period": sp.Period, "rows": sp.Rows, "width": sp.Width, "valueArea": sp.ValueArea}
	}
	if r.RangeProfile != nil {
		rp := r.RangeProfile
		out["rangeProfile"] = map[string]any{"from": rp.From, "to": rp.To, "rows": rp.Rows, "width": rp.Width, "valueArea": rp.ValueArea}
	}
	for k, v := range r.Extra {
		out[k] = v
	}
	return out
}

// ResultFromRaw converts a JS result object (plain values) into a Result: every list of numbers (nil and
// non-numbers as NaN) is a series, and the known keys go to their fields. Anything else lands in Extra.
func ResultFromRaw(raw any) (*Result, error) {
	obj, ok := raw.(map[string]any)
	if !ok {
		if _, isList := raw.([]any); isList {
			return NewResult(), nil
		}
		return nil, errors.New("calc() must return an object, like { value: [...] }")
	}
	r := NewResult()
	for k, v := range obj {
		switch k {
		case "markers":
			l, ok := asList(v)
			if !ok {
				break
			}
			r.Markers = make([]Marker, 0, len(l))
			for _, x := range l {
				m, _ := x.(map[string]any)
				mk := Marker{Time: int64(num(m["time"]))}
				mk.Position, _ = m["position"].(string)
				mk.Shape, _ = m["shape"].(string)
				mk.Color, _ = m["color"].(string)
				switch t := m["text"].(type) {
				case string:
					mk.Text = t
				case nil:
				default:
					if isNumber(t) {
						mk.Text = jsString(num(t))
					} else {
						mk.Text = fmt.Sprint(t)
					}
				}
				r.Markers = append(r.Markers, mk)
			}
			continue
		case "colors", "barColors":
			l, ok := asList(v)
			if !ok {
				break
			}
			cs := make([]string, len(l))
			for i, x := range l {
				cs[i], _ = x.(string)
			}
			if k == "colors" {
				r.Colors = cs
			} else {
				r.BarColors = cs
			}
			continue
		case "breaks":
			l, ok := asList(v)
			if !ok {
				break
			}
			r.Breaks = make([]bool, len(l))
			for i, x := range l {
				r.Breaks[i] = truthy(x)
			}
			continue
		case "extendBars":
			if isFinite(v) {
				eb := int(num(v))
				r.ExtendBars = &eb
				continue
			}
		}
		if l, ok := asList(v); ok && allNumeric(l) {
			s := make([]float64, len(l))
			for i, x := range l {
				if f, ok := toNumber(x); ok && isNumber(x) {
					s[i] = f
				} else {
					s[i] = nan
				}
			}
			r.Series[k] = s
			continue
		}
		if r.Extra == nil {
			r.Extra = map[string]any{}
		}
		r.Extra[k] = v
	}
	return r, nil
}

// ---------- JS value helpers ----------

func isCalc(v any) bool {
	switch v.(type) {
	case CalcFunc, RawCalcFunc, func([]series.Candle, Params) (*Result, error), func([]series.Candle, Params) (any, error):
		return v != nil && !isNilFunc(v)
	}
	return false
}

func isNilFunc(v any) bool {
	switch f := v.(type) {
	case CalcFunc:
		return f == nil
	case RawCalcFunc:
		return f == nil
	case func([]series.Candle, Params) (*Result, error):
		return f == nil
	case func([]series.Candle, Params) (any, error):
		return f == nil
	}
	return true
}

func typedCalc(v any) CalcFunc {
	switch f := v.(type) {
	case CalcFunc:
		return f
	case func([]series.Candle, Params) (*Result, error):
		return f
	}
	return nil
}

// callRaw runs a calc and returns its result as plain values; a panic becomes an error.
func callRaw(calc any, bars []series.Candle, p Params) (res any, err error) {
	defer func() {
		if r := recover(); r != nil {
			res = nil
			if e, ok := r.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("%v", r)
			}
		}
	}()
	if c := typedCalc(calc); c != nil {
		r, err := c(bars, p)
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, nil
		}
		return r.Raw(), nil
	}
	switch f := calc.(type) {
	case RawCalcFunc:
		return f(bars, p)
	case func([]series.Candle, Params) (any, error):
		return f(bars, p)
	}
	return nil, errors.New("calc is not a function")
}

// asList returns v as a list when it is one ([]any, or a typed slice of numbers or strings).
func asList(v any) ([]any, bool) {
	switch l := v.(type) {
	case []any:
		return l, true
	case []float64:
		out := make([]any, len(l))
		for i, x := range l {
			out[i] = x
		}
		return out, true
	case []int:
		out := make([]any, len(l))
		for i, x := range l {
			out[i] = x
		}
		return out, true
	case []string:
		out := make([]any, len(l))
		for i, x := range l {
			out[i] = x
		}
		return out, true
	case []map[string]any:
		out := make([]any, len(l))
		for i, x := range l {
			out[i] = x
		}
		return out, true
	}
	return nil, false
}

// allNumeric reports whether every item is a number or nil (a series, as opposed to colours).
func allNumeric(l []any) bool {
	for _, x := range l {
		if x != nil && !isNumber(x) {
			return false
		}
	}
	return true
}

// isUndefined is JS `v == null`. Go has no undefined; a missing map key reads as nil.
func isUndefined(v any) bool { return v == nil }

func num(v any) float64 {
	f, _ := toNumber(v)
	return f
}

// isFinite is Number.isFinite: a number (not a numeric string) that is not NaN or ±Infinity.
func isFinite(v any) bool {
	if !isNumber(v) {
		return false
	}
	f := num(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

// isInteger is Number.isInteger.
func isInteger(v any) bool { return isFinite(v) && num(v) == math.Trunc(num(v)) }

// truthy is JS truthiness for a plain value.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	}
	if isNumber(v) {
		f := num(v)
		return f != 0 && !math.IsNaN(f)
	}
	return true
}
