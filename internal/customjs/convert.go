package customjs

import (
	"encoding/json"
	"math"
	"reflect"
	"sort"
	"strconv"

	"github.com/dop251/goja"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Conversions between Go values and the runtime's JS values.

// barsJS builds the JS bars array: plain objects { time, open, high, low, close, volume }.
func (rt *jsRuntime) barsJS(bars []series.Candle) goja.Value {
	vm := rt.vm
	items := make([]any, len(bars))
	for i, b := range bars {
		o := vm.NewObject()
		o.Set("time", b.Time)
		o.Set("open", b.Open)
		o.Set("high", b.High)
		o.Set("low", b.Low)
		o.Set("close", b.Close)
		o.Set("volume", b.Volume)
		items[i] = o
	}
	return vm.NewArray(items...)
}

// paramsJS builds the params object. JS builds it as {...defaults, ...params}, so the indicator's
// inputs come first, in their order, then any other keys (sorted here).
func (rt *jsRuntime) paramsJS(p ta.Params) goja.Value {
	o := rt.vm.NewObject()
	done := make(map[string]bool, len(rt.m.inputKeys))
	for _, k := range rt.m.inputKeys {
		if v, ok := p[k]; ok && !done[k] {
			o.Set(k, rt.toJS(v))
			done[k] = true
		}
	}
	keys := make([]string, 0, len(p))
	for k := range p {
		if !done[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		o.Set(k, rt.toJS(p[k]))
	}
	return o
}

// toJS converts a plain Go value (numbers, strings, bools, nil, lists and string-keyed maps, as
// ta.Result.Raw and params hold them) into real JS values: arrays and objects, not Go wrappers.
func (rt *jsRuntime) toJS(v any) goja.Value {
	vm := rt.vm
	switch x := v.(type) {
	case nil:
		return goja.Null()
	case goja.Value:
		return x
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return vm.ToValue(x.String())
		}
		return vm.ToValue(f)
	case []float64:
		return rt.floatsJS(x)
	case []bool:
		items := make([]any, len(x))
		for i, b := range x {
			items[i] = b
		}
		return vm.NewArray(items...)
	case []string:
		items := make([]any, len(x))
		for i, s := range x {
			items[i] = s
		}
		return vm.NewArray(items...)
	case []any:
		items := make([]any, len(x))
		for i, e := range x {
			items[i] = rt.toJS(e)
		}
		return vm.NewArray(items...)
	case []map[string]any:
		items := make([]any, len(x))
		for i, e := range x {
			items[i] = rt.toJS(e)
		}
		return vm.NewArray(items...)
	case map[string]any:
		o := vm.NewObject()
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			o.Set(k, rt.toJS(x[k]))
		}
		return o
	case ta.Params:
		return rt.toJS(map[string]any(x))
	}
	return vm.ToValue(v)
}

// detach is v, a value that Export made, with the typed arrays in it copied. Export gives a typed array as a
// slice of the runtime's own memory, which the next call may write to; lists, objects and Maps it makes
// anew, so they are changed in place. seen has the lists and objects that were gone through: one may
// contain itself.
func detach(v any, seen map[uintptr]bool) any {
	switch x := v.(type) {
	case nil, bool, string, int64, float64:
		return v
	case []any:
		if len(x) > 0 && !visit(x, seen) {
			return v
		}
		for i, e := range x {
			x[i] = detach(e, seen)
		}
		return v
	case map[string]any:
		if !visit(x, seen) {
			return v
		}
		for k, e := range x {
			x[k] = detach(e, seen)
		}
		return v
	case [][2]any: // a Map
		if len(x) > 0 && !visit(x, seen) {
			return v
		}
		for i, e := range x {
			x[i] = [2]any{detach(e[0], seen), detach(e[1], seen)}
		}
		return v
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice {
		return v
	}
	out := reflect.MakeSlice(rv.Type(), rv.Len(), rv.Len())
	reflect.Copy(out, rv)
	return out.Interface()
}

// visit reports whether the list or object v is new to seen, and puts it there.
func visit(v any, seen map[uintptr]bool) bool {
	p := reflect.ValueOf(v).Pointer()
	if seen[p] {
		return false
	}
	seen[p] = true
	return true
}

// floatsJS is a JS array of numbers (NaN stays NaN).
func (rt *jsRuntime) floatsJS(s []float64) goja.Value {
	items := make([]any, len(s))
	for i, v := range s {
		items[i] = v
	}
	return rt.vm.NewArray(items...)
}

// boolsJS is a JS array of booleans.
func (rt *jsRuntime) boolsJS(s []bool) goja.Value {
	items := make([]any, len(s))
	for i, v := range s {
		items[i] = v
	}
	return rt.vm.NewArray(items...)
}

// typeErrorReading is the TypeError V8 throws for reading a property of undefined or null.
func (rt *jsRuntime) typeErrorReading(v goja.Value, prop string) *goja.Object {
	what := "undefined"
	if goja.IsNull(v) {
		what = "null"
	}
	return rt.vm.NewTypeError("Cannot read properties of %s (reading '%s')", what, prop)
}

func isNullish(v goja.Value) bool { return v == nil || goja.IsUndefined(v) || goja.IsNull(v) }

// series reads a JS array of numbers as a Go series. Anything that isn't a number (undefined, null, a
// string) is NaN: the helpers all treat a non-number as a missing value.
func (rt *jsRuntime) series(v goja.Value) []float64 {
	if isNullish(v) {
		panic(rt.typeErrorReading(v, "length"))
	}
	switch x := v.Export().(type) {
	case []any:
		out := make([]float64, len(x))
		for i, e := range x {
			out[i] = number(e)
		}
		return out
	case []float64:
		return x
	case []float32:
		out := make([]float64, len(x))
		for i, e := range x {
			out[i] = float64(e)
		}
		return out
	}
	// An array-like object: read length and indexes.
	o, ok := v.(*goja.Object)
	if !ok {
		return nil
	}
	n := lengthOf(o)
	out := make([]float64, n)
	for i := range out {
		out[i] = number(o.Get(strconv.Itoa(i)).Export())
	}
	return out
}

// number is a series value: a JS number as is, anything else NaN.
func number(e any) float64 {
	switch n := e.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	case int:
		return float64(n)
	}
	return math.NaN()
}

func lengthOf(o *goja.Object) int {
	l := o.Get("length")
	if l == nil {
		return 0
	}
	f := l.ToFloat()
	if math.IsNaN(f) || f <= 0 {
		return 0
	}
	return int(min(f, 1<<31))
}

// candles reads a JS bars array. A missing field reads as NaN (a missing volume as 0, as source() does).
func (rt *jsRuntime) candles(v goja.Value) []series.Candle {
	if isNullish(v) {
		panic(rt.typeErrorReading(v, "map"))
	}
	o, ok := v.(*goja.Object)
	if !ok {
		return nil
	}
	n := lengthOf(o)
	out := make([]series.Candle, n)
	for i := range out {
		e := o.Get(strconv.Itoa(i))
		if isNullish(e) {
			panic(rt.typeErrorReading(e, "high"))
		}
		b := e.ToObject(rt.vm)
		t := field(b, "time")
		if !math.IsNaN(t) && !math.IsInf(t, 0) {
			out[i].Time = int64(t)
		}
		out[i].Open = field(b, "open")
		out[i].High = field(b, "high")
		out[i].Low = field(b, "low")
		out[i].Close = field(b, "close")
		if vol := b.Get("volume"); !isNullish(vol) {
			out[i].Volume = vol.ToFloat()
		}
	}
	return out
}

func field(o *goja.Object, k string) float64 {
	v := o.Get(k)
	if v == nil {
		return math.NaN()
	}
	return v.ToFloat()
}
