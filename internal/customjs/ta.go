package customjs

import (
	"math"

	"github.com/dop251/goja"

	"tradecraft/internal/ta"
)

// The `ta` object calc receives: the helpers of indicators.js `export const ta`, in its order, run by
// the Go implementations. Arguments follow the JS defaults (rsi(src) is rsi(src, 14) and so on).
//
// A window length works as it does in the JS, where what a non-integer does depends on the loop:
//   - strict (sum, sma, ema, rma, dema, tema, stdev, dev, vwma, rsi, atr and the ones built on them):
//     the JS counts values up to n with ===, so only an integer number gives values; undefined, NaN,
//     2.5, "14", null or true leave every value NaN.
//   - coerced (highest, lowest, linreg, change, alma): the JS only compares and subtracts, so n goes
//     through Number(): "14" works like 14 and null like 0. Fractions still give nothing.
//   - wma and hma: coerced, except a string, whose JS denominator n * (n + 1) concatenates ("14" + 1
//     is "141") and gives meaningless values; here a string length gives NaN.
// When the JS would give nothing but NaN, the helper returns that series directly. Zero and negative
// lengths go to the Go functions, which match the JS for them.

type jsFunc = func(goja.FunctionCall) goja.Value

type lenMode int

const (
	strictLen lenMode = iota
	coercedLen
	noStringLen
)

func (rt *jsRuntime) newTA() *goja.Object {
	vm := rt.vm
	o := vm.NewObject()
	set := func(name string, f jsFunc) { o.Set(name, f) }
	// series, n -> series
	window := func(f func([]float64, int) []float64, mode lenMode) jsFunc {
		return func(c goja.FunctionCall) goja.Value {
			src := rt.series(c.Argument(0))
			n, ok := length(c.Argument(1), 0, false, mode)
			if !ok {
				return rt.floatsJS(nanSeries(len(src)))
			}
			return rt.floatsJS(f(src, n))
		}
	}
	set("sma", window(ta.SMA, strictLen))
	set("ema", window(ta.EMA, strictLen))
	set("rma", window(ta.RMA, strictLen))
	set("wma", window(ta.WMA, noStringLen))
	set("vwma", func(c goja.FunctionCall) goja.Value {
		src, vol := rt.series(c.Argument(0)), rt.series(c.Argument(1))
		n, ok := length(c.Argument(2), 0, false, strictLen)
		if !ok {
			return rt.floatsJS(nanSeries(len(src)))
		}
		return rt.floatsJS(ta.VWMA(src, vol, n))
	})
	set("hma", window(ta.HMA, noStringLen))
	set("dema", window(ta.DEMA, strictLen))
	set("tema", window(ta.TEMA, strictLen))
	set("alma", func(c goja.FunctionCall) goja.Value {
		src := rt.series(c.Argument(0))
		n, ok := length(c.Argument(1), 0, false, coercedLen)
		if !ok || n > len(src) { // a window longer than the series gives nothing (and skips the weights)
			return rt.floatsJS(nanSeries(len(src)))
		}
		return rt.floatsJS(ta.ALMA(src, n, float(c.Argument(2), 0.85), float(c.Argument(3), 6)))
	})
	set("linreg", func(c goja.FunctionCall) goja.Value {
		src := rt.series(c.Argument(0))
		n, ok := length(c.Argument(1), 0, false, coercedLen)
		if !ok {
			return rt.floatsJS(nanSeries(len(src)))
		}
		return rt.floatsJS(ta.LinReg(src, n, float(c.Argument(2), 0)))
	})
	set("stdev", window(ta.Stdev, strictLen))
	set("dev", window(ta.Dev, strictLen))
	set("highest", window(ta.Highest, coercedLen))
	set("lowest", window(ta.Lowest, coercedLen))
	set("change", func(c goja.FunctionCall) goja.Value {
		src := rt.series(c.Argument(0))
		n, ok := length(c.Argument(1), 1, true, coercedLen)
		if !ok {
			return rt.floatsJS(nanSeries(len(src)))
		}
		return rt.floatsJS(ta.Change(src, n))
	})
	set("sum", window(ta.Sum, strictLen))
	set("rsi", func(c goja.FunctionCall) goja.Value {
		src := rt.series(c.Argument(0))
		n, ok := length(c.Argument(1), 14, true, strictLen)
		if !ok {
			return rt.floatsJS(nanSeries(len(src)))
		}
		return rt.floatsJS(ta.RSI(src, n))
	})
	set("atr", func(c goja.FunctionCall) goja.Value {
		bars := rt.candles(c.Argument(0))
		n, ok := length(c.Argument(1), 14, true, strictLen)
		if !ok {
			return rt.floatsJS(nanSeries(len(bars)))
		}
		return rt.floatsJS(ta.ATR(bars, n))
	})
	set("tr", func(c goja.FunctionCall) goja.Value {
		return rt.floatsJS(ta.TR(rt.candles(c.Argument(0))))
	})
	cross := func(over bool) jsFunc {
		return func(c goja.FunctionCall) goja.Value {
			a := rt.series(c.Argument(0))
			b := c.Argument(1)
			if o, isObj := b.(*goja.Object); isObj && o.ClassName() == "Array" {
				bs := rt.series(b)
				if over {
					return rt.boolsJS(ta.Crossover(a, bs))
				}
				return rt.boolsJS(ta.Crossunder(a, bs))
			}
			k := b.ToFloat() // a level to cross; undefined is NaN and never crosses
			if over {
				return rt.boolsJS(ta.CrossoverValue(a, k))
			}
			return rt.boolsJS(ta.CrossunderValue(a, k))
		}
	}
	set("crossover", cross(true))
	set("crossunder", cross(false))
	set("compute", rt.compute)
	set("source", func(c goja.FunctionCall) goja.Value {
		bars := rt.candles(c.Argument(0))
		field := "close"
		if s, ok := c.Argument(1).Export().(string); ok {
			field = s
		}
		return rt.floatsJS(ta.Source(bars, field))
	})
	set("macd", func(c goja.FunctionCall) goja.Value {
		src := rt.series(c.Argument(0))
		ema := func(s []float64, arg goja.Value, def int) []float64 {
			n, ok := length(arg, def, true, strictLen)
			if !ok {
				return nanSeries(len(s))
			}
			return ta.EMA(s, n)
		}
		// macdFrom, step by step, so each length is read as the JS reads it.
		f, sl := ema(src, c.Argument(1), 12), ema(src, c.Argument(2), 26)
		macd := make([]float64, len(f))
		for i, v := range f {
			macd[i] = v - sl[i]
		}
		sig := ema(macd, c.Argument(3), 9)
		hist := make([]float64, len(macd))
		for i, v := range macd {
			hist[i] = v - sig[i]
		}
		colors := make([]any, len(hist))
		for i, v := range hist {
			prev := 0.0
			if i > 0 {
				prev = hist[i-1]
			}
			switch {
			case v >= 0 && v >= prev:
				colors[i] = "#26a69a"
			case v >= 0:
				colors[i] = "#b2dfdb"
			case v <= prev:
				colors[i] = "#ef5350"
			default:
				colors[i] = "#ffcdd2"
			}
		}
		out := vm.NewObject()
		out.Set("macd", rt.floatsJS(macd))
		out.Set("signal", rt.floatsJS(sig))
		out.Set("hist", rt.floatsJS(hist))
		out.Set("colors", vm.NewArray(colors...))
		return out
	})
	set("supertrend", func(c goja.FunctionCall) goja.Value {
		bars := rt.candles(c.Argument(0))
		factor := float(c.Argument(1), 3)
		st, dir := nanSeries(len(bars)), nanSeries(len(bars))
		if n, ok := length(c.Argument(2), 10, true, strictLen); ok {
			r := ta.Supertrend(bars, factor, n)
			st, dir = r.St, r.Dir
		}
		out := vm.NewObject()
		out.Set("st", rt.floatsJS(st))
		out.Set("dir", rt.floatsJS(dir))
		return out
	})
	set("psar", func(c goja.FunctionCall) goja.Value {
		bars := rt.candles(c.Argument(0))
		return rt.floatsJS(ta.PSAR(bars, float(c.Argument(1), 0.02), float(c.Argument(2), 0.02), float(c.Argument(3), 0.2)))
	})
	set("dmi", func(c goja.FunctionCall) goja.Value {
		bars := rt.candles(c.Argument(0))
		plus, minus, adx := nanSeries(len(bars)), nanSeries(len(bars)), nanSeries(len(bars))
		diLen, okDI := length(c.Argument(1), 14, true, strictLen)
		adxLen, okADX := length(c.Argument(2), 14, true, strictLen)
		if okDI {
			if !okADX {
				adxLen = 1 // ADX is NaN either way; plus and minus don't depend on it
			}
			r := ta.DMI(bars, diLen, adxLen)
			plus, minus = r.Plus, r.Minus
			if okADX {
				adx = r.ADX
			}
		}
		out := vm.NewObject()
		out.Set("plus", rt.floatsJS(plus))
		out.Set("minus", rt.floatsJS(minus))
		out.Set("adx", rt.floatsJS(adx))
		return out
	})
	return o
}

// compute(id, bars, params = {}, interval): any indicator, built-in or custom, as its JS result object. interval
// is the bars' in seconds; left out, it is the chart's when there are as many bars as calc was given.
func (rt *jsRuntime) compute(c goja.FunctionCall) goja.Value {
	id := c.Argument(0).String()
	bars := rt.candles(c.Argument(1))
	params := map[string]any{}
	if p := c.Argument(2); !isNullish(p) { // {...defaults, ...params}: null spreads to nothing
		if m, ok := p.Export().(map[string]any); ok {
			params = m
		}
	}
	// The symbol is the chart's also for a part of its bars, or longer ones made from them.
	on := ta.On{Symbol: rt.on.Symbol}
	if v := c.Argument(3); !isNullish(v) {
		if f := v.ToFloat(); f > 0 && f < 1<<40 {
			on.Step = int64(f)
		}
	} else if len(bars) == rt.bars {
		on = rt.on
	}
	res, err := ta.ComputeOn(id, bars, params, on)
	if err != nil {
		panic(rt.vm.NewGoError(err))
	}
	return rt.toJS(res.Raw())
}

// length reads a window length (see the top of this file). def is used when the argument is undefined
// and the JS function has a default. ok is false when the JS would give nothing but NaN.
func length(v goja.Value, def int, hasDef bool, mode lenMode) (n int, ok bool) {
	if v == nil || goja.IsUndefined(v) {
		return def, hasDef
	}
	var f float64
	switch x := v.Export().(type) {
	case int64:
		f = float64(x)
	case float64:
		f = x
	case string:
		if mode != coercedLen {
			return 0, false
		}
		f = v.ToFloat()
	default: // null, booleans, objects
		if mode == strictLen {
			return 0, false
		}
		f = v.ToFloat()
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
		return 0, false
	}
	// Past the bar count every length gives the same all-NaN result; clamp so int stays sane.
	return int(max(min(f, math.MaxInt32), math.MinInt32)), true
}

// float reads a number argument with JS coercion (null is 0, "1.5" is 1.5); def when undefined.
func float(v goja.Value, def float64) float64 {
	if v == nil || goja.IsUndefined(v) {
		return def
	}
	return v.ToFloat()
}

func nanSeries(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}
