package ta

// Port of quant-terminal/test/indicators.test.js.

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"

	"tradecraft/internal/series"
)

// Independent, deliberately naive versions of the textbook formulas.
func naiveEma(src []float64, n int) []float64 {
	out := make([]float64, len(src))
	var prev float64
	for i := range src {
		switch {
		case i < n-1:
			out[i] = math.NaN()
		case i == n-1:
			s := 0.0
			for _, v := range src[:n] {
				s += v
			}
			prev = s / float64(n)
			out[i] = prev
		default:
			prev = (src[i]-prev)*(2/float64(n+1)) + prev
			out[i] = prev
		}
	}
	return out
}

// naiveRsi is Wilder's original method: seed with simple averages, then smooth.
func naiveRsi(src []float64, n int) []float64 {
	out := nans(len(src))
	g, l := 0.0, 0.0
	for i := 1; i <= n; i++ {
		d := src[i] - src[i-1]
		g += math.Max(d, 0)
		l += math.Max(-d, 0)
	}
	g /= float64(n)
	l /= float64(n)
	out[n] = 100 - 100/(1+g/l)
	for i := n + 1; i < len(src); i++ {
		d := src[i] - src[i-1]
		g = (g*float64(n-1) + math.Max(d, 0)) / float64(n)
		l = (l*float64(n-1) + math.Max(-d, 0)) / float64(n)
		out[i] = 100 - 100/(1+g/l)
	}
	return out
}

func naiveAtr(b []series.Candle, n int) []float64 {
	trs := make([]float64, len(b))
	for i, x := range b {
		if i == 0 {
			trs[i] = x.High - x.Low
		} else {
			trs[i] = math.Max(x.High-x.Low, math.Max(math.Abs(x.High-b[i-1].Close), math.Abs(x.Low-b[i-1].Close)))
		}
	}
	out := nans(len(b))
	a := 0.0
	for _, v := range trs[:n] {
		a += v
	}
	a /= float64(n)
	out[n-1] = a
	for i := n; i < len(b); i++ {
		a = (a*float64(n-1) + trs[i]) / float64(n)
		out[i] = a
	}
	return out
}

func closes(bars []series.Candle) []float64 {
	return col(bars, func(b series.Candle) float64 { return b.Close })
}

func TestSMAMatchesAPlainAverage(t *testing.T) {
	c := closes(btc(t))
	s := SMA(c, 20)
	for _, i := range []int{19, 100, 999} {
		sum := 0.0
		for _, v := range c[i-19 : i+1] {
			sum += v
		}
		if !near(s[i], sum/20, 1e-6) {
			t.Errorf("sma[%d] = %v, want %v", i, s[i], sum/20)
		}
	}
	if !math.IsNaN(s[18]) {
		t.Errorf("sma[18] = %v, want NaN", s[18])
	}
}

func TestEMAIsSeededWithTheSMA(t *testing.T) {
	c := closes(btc(t))
	a, b := EMA(c, 21), naiveEma(c, 21)
	for _, i := range []int{20, 21, 500, 999} {
		if !near(a[i], b[i], 1e-6) {
			t.Errorf("i=%d %v vs %v", i, a[i], b[i])
		}
	}
}

func TestRSIMatchesWildersMethod(t *testing.T) {
	bars := btc(t)
	a := mustCompute(t, "rsi", bars, map[string]any{"length": 14}).Get("value")
	b := naiveRsi(closes(bars), 14)
	if !math.IsNaN(a[13]) {
		t.Errorf("rsi[13] = %v, want NaN", a[13])
	}
	for _, i := range []int{14, 15, 200, 999} {
		if !near(a[i], b[i], 1e-6) {
			t.Errorf("i=%d %v vs %v", i, a[i], b[i])
		}
	}
	for i, v := range a[14:] {
		if !(v >= 0 && v <= 100) {
			t.Errorf("rsi[%d] = %v is outside 0..100", i+14, v)
		}
	}
}

func TestATRUsesWilderSmoothing(t *testing.T) {
	bars := btc(t)
	a, b := ATR(bars, 14), naiveAtr(bars, 14)
	for _, i := range []int{13, 14, 500, 999} {
		if !near(a[i], b[i], 1e-6) {
			t.Errorf("i=%d %v vs %v", i, a[i], b[i])
		}
	}
}

func TestMACDLineAndHistogram(t *testing.T) {
	bars := btc(t)
	m := mustCompute(t, "macd", bars, nil)
	c := closes(bars)
	f, s := naiveEma(c, 12), naiveEma(c, 26)
	if !near(m.Get("macd")[999], f[999]-s[999], 1e-6) {
		t.Errorf("macd[999] = %v, want %v", m.Get("macd")[999], f[999]-s[999])
	}
	if !near(m.Get("hist")[999], m.Get("macd")[999]-m.Get("signal")[999], 1e-6) {
		t.Error("hist is not macd minus signal")
	}
}

func TestBollingerUsesPopulationStdev(t *testing.T) {
	bars := btc(t)
	r := mustCompute(t, "bb", bars, map[string]any{"length": 20, "mult": 2})
	w := closes(bars)[980:1000]
	mean := 0.0
	for _, v := range w {
		mean += v
	}
	mean /= 20
	sd := 0.0
	for _, v := range w {
		sd += (v - mean) * (v - mean)
	}
	sd = math.Sqrt(sd / 20)
	if !near(r.Get("basis")[999], mean, 1e-6) {
		t.Errorf("basis %v, want %v", r.Get("basis")[999], mean)
	}
	if !near(r.Get("upper")[999], mean+2*sd, 1e-5) {
		t.Errorf("upper %v, want %v", r.Get("upper")[999], mean+2*sd)
	}
}

func TestEveryBuiltinRunsOnRealData(t *testing.T) {
	bars := btc(t)
	all := All()
	for _, d := range all {
		if strings.HasPrefix(d.ID, "custom:") {
			continue
		}
		out := mustCompute(t, d.ID, bars, nil)
		for _, o := range d.Outputs {
			s, has := out.Series[o.Key]
			if !has {
				t.Errorf("%s.%s missing", d.ID, o.Key)
				continue
			}
			if len(s) < len(bars) {
				t.Errorf("%s.%s too short", d.ID, o.Key)
			}
			n := 0
			for _, v := range s[:len(bars)] {
				if ok(v) {
					n++
				}
			}
			// The Zig Zag's projected leg is there only when the newest bars make one.
			if n == 0 && d.ID+"."+o.Key != "zigzag.projected" {
				t.Errorf("%s.%s has no values", d.ID, o.Key)
			}
		}
	}
	if len(all) < 50 {
		t.Errorf("only %d indicators", len(all))
	}
}

func TestSupertrendFlipsAndStaysOnTheRightSide(t *testing.T) {
	bars := btc(t)
	r := mustCompute(t, "supertrend", bars, nil)
	dir := r.Get("direction")
	flips := 0
	for i := 1; i < len(dir); i++ {
		if dir[i] != dir[i-1] && ok(dir[i-1]) {
			flips++
		}
	}
	if flips <= 3 {
		t.Errorf("only %d flips", flips)
	}
	for i, b := range bars {
		if u := r.Get("up")[i]; ok(u) && !(u <= b.High*1.0001) {
			t.Errorf("up[%d] = %v is above the high %v", i, u, b.High)
		}
	}
}

func TestCustomIndicatorsCanBeRegisteredAndComputed(t *testing.T) {
	bars := btc(t)
	t.Cleanup(func() { Unregister("custom:test") })
	_, err := Register(Def{ID: "custom:test", Name: "Test", Calc: func(b []series.Candle, p Params) (*Result, error) {
		return NewResult().Set("value", SMA(Source(b, "close"), 3)), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	v := mustCompute(t, "custom:test", bars, nil).Get("value")
	c := closes(bars)
	if !near(v[2], (c[0]+c[1]+c[2])/3, 1e-6) {
		t.Errorf("v[2] = %v", v[2])
	}
}

// ---------- the JS custom indicator files, translated ----------
// The JS test imports these files and runs them. Until custom JS runs in goja, these are line-for-line
// Go translations, given as the plain objects the goja adapter will hand over (Spec), so they go
// through the same checks.

func floats(s []float64) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// docs/indicator-template.js
func templateSpec() Spec {
	return Spec{
		"name":    "My indicator",
		"overlay": true,
		"inputs": []any{
			map[string]any{"key": "length", "label": "Length", "type": "int", "default": 20, "min": 1},
			map[string]any{"key": "mult", "label": "Band width", "type": "float", "default": 2},
			map[string]any{"key": "source", "label": "Source", "type": "source", "default": "close"},
			map[string]any{"key": "average", "label": "Average", "type": "select", "options": []any{"SMA", "EMA"}, "default": "SMA"},
		},
		"outputs": []any{
			map[string]any{"key": "basis", "label": "Basis", "kind": "line", "color": "#2962ff"},
			map[string]any{"key": "upper", "label": "Upper", "kind": "line", "color": "#787b86"},
			map[string]any{"key": "lower", "label": "Lower", "kind": "line", "color": "#787b86"},
		},
		"calc": RawCalcFunc(func(bars []series.Candle, p Params) (any, error) {
			src := Source(bars, p.String("source"))
			basis := SMA(src, p.Int("length"))
			if p.String("average") == "EMA" {
				basis = EMA(src, p.Int("length"))
			}
			sd := Stdev(src, p.Int("length"))
			upper, lower := make([]float64, len(basis)), make([]float64, len(basis))
			for i, b := range basis {
				upper[i] = b + p.Float("mult")*sd[i]
				lower[i] = b - p.Float("mult")*sd[i]
			}
			markers := []any{}
			for i, bar := range bars {
				if i > 0 && bar.Close > upper[i] && !(bars[i-1].Close > upper[i-1]) {
					markers = append(markers, map[string]any{"time": bar.Time, "position": "aboveBar", "shape": "arrowDown", "color": "#f23645", "text": "Above band"})
				}
			}
			return map[string]any{"basis": floats(basis), "upper": floats(upper), "lower": floats(lower), "markers": markers}, nil
		}),
	}
}

// custom/ema-ribbon-squeeze.js
func emaRibbonSpec() Spec {
	return Spec{
		"name":    "EMA ribbon squeeze",
		"overlay": true,
		"inputs": []any{
			map[string]any{"key": "fast", "label": "Fast EMA", "type": "int", "default": 8},
			map[string]any{"key": "slow", "label": "Slow EMA", "type": "int", "default": 34},
		},
		"outputs": []any{
			map[string]any{"key": "fast", "label": "Fast", "kind": "line", "color": "#26a69a"},
			map[string]any{"key": "slow", "label": "Slow", "kind": "line", "color": "#ef5350"},
		},
		"calc": RawCalcFunc(func(bars []series.Candle, p Params) (any, error) {
			c := Source(bars, "close")
			fast, slow := EMA(c, p.Int("fast")), EMA(c, p.Int("slow"))
			up := Crossover(fast, slow)
			markers := []any{}
			for i, b := range bars {
				if up[i] {
					markers = append(markers, map[string]any{"time": b.Time, "position": "belowBar", "shape": "arrowUp", "color": "#26a69a", "text": "Cross"})
				}
			}
			return map[string]any{"fast": floats(fast), "slow": floats(slow), "markers": markers}, nil
		}),
	}
}

// custom/trend-signals.js
func trendSignalsCalc(bars []series.Candle, p Params) (*Result, error) {
	c := Source(bars, "close")
	fast, slow := EMA(c, p.Int("fast")), EMA(c, p.Int("slow"))
	up, down := Crossover(fast, slow), Crossunder(fast, slow)
	atr := ATR(bars, 14)
	markers := []Marker{}
	for i := 2; i < len(bars); i++ {
		b, a := bars[i], atr[i-1]
		wide := a > 0 && b.High-b.Low >= p.Float("impulse")*a
		color := func(normal string) string {
			if wide {
				return "#ffffff"
			}
			return normal
		}
		if up[i] {
			markers = append(markers, Marker{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: color("#fdd835"), Text: "B"})
		}
		if down[i] {
			markers = append(markers, Marker{Time: b.Time, Position: "aboveBar", Shape: "arrowDown", Color: color("#ab47bc"), Text: "S"})
		}
		minGap := 0.0
		if a > 0 {
			minGap = a
		}
		minGap *= p.Float("gap")
		if b.High < bars[i-2].Low && bars[i-2].Low-b.High > minGap {
			markers = append(markers, Marker{Time: b.Time, Position: "aboveBar", Shape: "square", Color: "#fdd835", Text: "L"})
		}
		if b.Low > bars[i-2].High && b.Low-bars[i-2].High > minGap {
			markers = append(markers, Marker{Time: b.Time, Position: "belowBar", Shape: "square", Color: "#ab47bc", Text: "L"})
		}
	}
	r := NewResult().Set("fast", fast).Set("slow", slow).Set("ema50", EMA(c, 50)).Set("ema100", EMA(c, 100)).Set("ema200", EMA(c, 200))
	r.Markers = markers
	return r, nil
}

func trendSignalsSpec() Spec {
	return Spec{
		"name":    "Trend signals",
		"overlay": true,
		"inputs": []any{
			map[string]any{"key": "fast", "label": "Fast EMA", "type": "int", "default": 9, "min": 1},
			map[string]any{"key": "slow", "label": "Slow EMA", "type": "int", "default": 21, "min": 2},
			map[string]any{"key": "impulse", "label": "Impulse bar (x ATR)", "type": "float", "default": 1.5, "min": 0},
			map[string]any{"key": "gap", "label": "Smallest gap (x ATR)", "type": "float", "default": 0.1, "min": 0},
		},
		"outputs": []any{
			map[string]any{"key": "fast", "label": "Fast EMA", "kind": "line", "color": "#fdd835"},
			map[string]any{"key": "slow", "label": "Slow EMA", "kind": "line", "color": "#ab47bc"},
			map[string]any{"key": "ema50", "label": "EMA 50", "kind": "line", "color": "#26a69a"},
			map[string]any{"key": "ema100", "label": "EMA 100", "kind": "line", "color": "#2962ff"},
			map[string]any{"key": "ema200", "label": "EMA 200", "kind": "line", "color": "#ef5350"},
		},
		"calc": CalcFunc(trendSignalsCalc),
	}
}

// docs/alert-example.js
func alertExampleSpec() Spec {
	return Spec{
		"name":    "EMA cross with RSI filter (alerts)",
		"overlay": false,
		"inputs": []any{
			map[string]any{"key": "fast", "label": "Fast EMA", "type": "int", "default": 9, "min": 1},
			map[string]any{"key": "slow", "label": "Slow EMA", "type": "int", "default": 21, "min": 1},
			map[string]any{"key": "rsiLength", "label": "RSI length", "type": "int", "default": 14, "min": 1},
		},
		"outputs": []any{
			map[string]any{"key": "buy", "label": "Buy signal", "kind": "histogram", "color": "#26a69a"},
			map[string]any{"key": "sell", "label": "Sell signal", "kind": "histogram", "color": "#ef5350"},
		},
		"calc": RawCalcFunc(func(bars []series.Candle, p Params) (any, error) {
			c := Source(bars, "close")
			fast, slow := EMA(c, p.Int("fast")), EMA(c, p.Int("slow"))
			rsi := RSI(c, p.Int("rsiLength"))
			up, down := Crossover(fast, slow), Crossunder(fast, slow)
			buy, sell, markers := make([]any, len(bars)), make([]any, len(bars)), []any{}
			for i, bar := range bars {
				buy[i], sell[i] = 0, 0
				if up[i] && rsi[i] < 70 {
					buy[i] = 1
				}
				if down[i] && rsi[i] > 30 {
					sell[i] = 1
				}
				if buy[i] == 1 {
					markers = append(markers, map[string]any{"time": bar.Time, "position": "belowBar", "shape": "arrowUp", "color": "#26a69a", "text": "Buy"})
				} else if sell[i] == 1 {
					markers = append(markers, map[string]any{"time": bar.Time, "position": "aboveBar", "shape": "arrowDown", "color": "#ef5350", "text": "Sell"})
				}
			}
			return map[string]any{"buy": buy, "sell": sell, "markers": markers}, nil
		}),
	}
}

func TestTemplateAndBundledExampleFollowTheFormat(t *testing.T) {
	if p := Problems(templateSpec(), true); len(p) != 0 {
		t.Errorf("template: %v", p)
	}
	if p := Problems(emaRibbonSpec(), true); len(p) != 0 {
		t.Errorf("ema-ribbon-squeeze: %v", p)
	}
}

func TestTrendSignalsExample(t *testing.T) {
	ex := trendSignalsSpec()
	if p := Problems(ex, true); len(p) != 0 {
		t.Fatalf("problems: %v", p)
	}
	closes := append(make([]float64, 30), 100, 130, 131, 132, 133)
	for i := 0; i < 30; i++ {
		closes[i] = 100
	}
	// flat, then a sharp rise: one buy cross, on a wide bar
	b := make([]series.Candle, len(closes))
	for i, c := range closes {
		b[i] = series.Candle{Time: 1e9 + int64(i)*60, Open: c, High: c + 1, Low: c - 1, Close: c, Volume: 1}
	}
	b[31].Open, b[31].Low, b[31].High = 100, 99, 131
	out, err := trendSignalsCalc(b, Params{"fast": 3, "slow": 8, "impulse": 1.5, "gap": 0})
	if err != nil {
		t.Fatal(err)
	}
	var buys, sells, ls []Marker
	for _, m := range out.Markers {
		switch m.Text {
		case "B":
			buys = append(buys, m)
		case "S":
			sells = append(sells, m)
		case "L":
			ls = append(ls, m)
		}
	}
	if len(buys) != 1 {
		t.Fatalf("%d buys, want 1", len(buys))
	}
	if buys[0].Color != "#ffffff" {
		t.Errorf("a cross on a bar 1.5x ATR wide is white, got %s", buys[0].Color)
	}
	if len(sells) != 0 {
		t.Errorf("%d sells, want 0", len(sells))
	}
	// bar 31 low 99 vs bar 29 high 101: no gap; bar 32 low 130 > bar 30 high 101: a gap up, purple L below
	found := false
	for _, m := range ls {
		if m.Time == b[32].Time && m.Position == "belowBar" && m.Color == "#ab47bc" {
			found = true
		}
	}
	if !found {
		t.Errorf("no purple L below bar 32: %+v", ls)
	}
	for i := 1; i < len(out.Markers); i++ {
		if out.Markers[i].Time < out.Markers[i-1].Time {
			t.Error("markers are not sorted by time")
		}
	}
}

// The JS test also runs an alert condition (backtest.js conditionFn: "sig.buy > 0") over the indicator
// and checks it fires on exactly the signal bars. conditionFn belongs to internal/backtest, which isn't
// ported yet; that assertion moves there. The rest is here.
func TestAlertExampleFollowsTheFormatAndComputes(t *testing.T) {
	bars := btc(t)
	ex := alertExampleSpec()
	if p := Problems(ex, true); len(p) != 0 {
		t.Fatalf("problems: %v", p)
	}
	ex["id"] = "custom:alert-example"
	t.Cleanup(func() { Unregister("custom:alert-example") })
	if _, err := RegisterSpec(ex); err != nil {
		t.Fatal(err)
	}
	out := mustCompute(t, "custom:alert-example", bars, map[string]any{})
	n := 0
	for _, v := range out.Get("buy") {
		if v == 1 {
			n++
		}
	}
	if n == 0 {
		t.Error("the fixture has at least one buy signal")
	}
}

func TestMalformedCustomIndicatorIsRefused(t *testing.T) {
	good := func() Spec {
		return Spec{
			"name":    "Ok",
			"inputs":  []any{map[string]any{"key": "length", "type": "int", "default": 14}},
			"outputs": []any{map[string]any{"key": "value", "kind": "line", "color": "#2962ff"}},
			"calc": RawCalcFunc(func(bars []series.Candle, p Params) (any, error) {
				return map[string]any{"value": floats(SMA(Source(bars, "close"), p.Int("length")))}, nil
			}),
		}
	}
	with := func(k string, v any) Spec {
		s := good()
		s[k] = v
		return s
	}
	raw := func(f func(bars []series.Candle) (any, error)) RawCalcFunc {
		return func(bars []series.Candle, _ Params) (any, error) { return f(bars) }
	}
	closesOf := func(bars []series.Candle) []any { return floats(Source(bars, "close")) }
	if p := Problems(good(), true); len(p) != 0 {
		t.Fatalf("good: %v", p)
	}
	cases := []struct {
		def Spec
		re  string
	}{
		{with("calc", nil), "needs a `calc\\(bars, p, ta\\)` function"},
		{with("name", ""), "needs a `name`"},
		{with("inputs", []any{map[string]any{"key": "length", "type": "int", "default": 2.5}}), `input "length": an int input needs a whole-number default`},
		{with("inputs", []any{map[string]any{"key": "ma", "type": "select", "options": []any{"SMA"}, "default": "EMA"}}), `input "ma": its default must be one of its options`},
		{with("inputs", []any{map[string]any{"key": "src", "type": "source", "default": "close"}}), `a source input's key must be "source"`},
		{with("inputs", []any{map[string]any{"key": "on", "type": "bool", "default": true}}), "`type` must be one of int, float, select, source, time"},
		{with("outputs", []any{map[string]any{"key": "value", "kind": "area"}}), "`kind` must be \"line\" or \"histogram\""},
		{func() Spec {
			s := with("outputs", []any{map[string]any{"key": "a"}, map[string]any{"key": "a"}})
			s["calc"] = raw(func(b []series.Candle) (any, error) {
				ones := make([]any, len(b))
				for i := range ones {
					ones[i] = 1
				}
				return map[string]any{"a": ones}, nil
			})
			return s
		}(), `output "a": the key is used twice`},
		{with("calc", raw(func(b []series.Candle) (any, error) { return map[string]any{"value": closesOf(b[1:])}, nil })),
			`output "value": calc\(\) returned 299 values, but there are 300 bars`},
		{with("calc", raw(func(b []series.Candle) (any, error) { return map[string]any{}, nil })), `output "value": calc\(\) returned no list for it`},
		{with("calc", raw(func(b []series.Candle) (any, error) { return nil, errors.New("boom") })), `calc\(\) stopped with an error on test bars: boom`},
		{with("calc", raw(func(b []series.Candle) (any, error) { panic(errors.New("boom")) })), `calc\(\) stopped with an error on test bars: boom`},
		{with("calc", raw(func(b []series.Candle) (any, error) {
			return map[string]any{"value": closesOf(b), "markers": []any{map[string]any{"time": b[0].Time, "position": "top", "shape": "arrowUp"}}}, nil
		})), "markers: each needs"},
		{with("levels", []any{"70"}), "`levels` must be a list of numbers"},
		{with("calc", raw(func(b []series.Candle) (any, error) {
			bc := make([]any, len(b)-1)
			for i := range bc {
				bc[i] = "#fff"
			}
			return map[string]any{"value": closesOf(b), "barColors": bc}, nil
		})), "barColors: return one colour per bar"},
	}
	for _, c := range cases {
		got := strings.Join(Problems(c.def, true), "\n")
		if !regexp.MustCompile(c.re).MatchString(got) {
			t.Errorf("want /%s/, got %q", c.re, got)
		}
	}

	broken := with("calc", raw(func(b []series.Candle) (any, error) { return map[string]any{}, nil }))
	broken["id"] = "custom:test-broken"
	_, err := RegisterSpec(broken)
	if err == nil || !regexp.MustCompile("doesn't follow the format \\(docs/custom-indicators\\.md\\):\n- output \"value\"").MatchString(err.Error()) {
		t.Errorf("registering a broken indicator: %v", err)
	}
	if _, has := Get("custom:test-broken"); has {
		t.Error("a refused indicator is not registered")
	}
	okSpec := good()
	okSpec["id"] = "custom:test-ok"
	t.Cleanup(func() { Unregister("custom:test-ok") })
	if d, err := RegisterSpec(okSpec); err != nil || d.ID != "custom:test-ok" {
		t.Errorf("registering a good indicator: %v %q", err, d.ID)
	}

	// The same through Register, for a Go definition.
	_, err = Register(Def{ID: "custom:test-broken-go", Name: "Broken", Calc: func([]series.Candle, Params) (*Result, error) { return NewResult(), nil }})
	if err == nil || !strings.Contains(err.Error(), "- output \"value\": calc() returned no list for it") {
		t.Errorf("registering a broken Go indicator: %v", err)
	}
	if _, has := Get("custom:test-broken-go"); has {
		t.Error("a refused Go indicator is not registered")
	}
	if _, err := Register(Def{Name: "No id"}); err == nil || err.Error() != "A custom indicator needs an id" {
		t.Errorf("no id: %v", err)
	}
}

func TestRSICandleColours(t *testing.T) {
	bars := btc(t)
	barColors := mustCompute(t, "rsibars", bars, nil).BarColors
	rsi := mustCompute(t, "rsi", bars, map[string]any{"maLength": 0}).Get("value")
	zones := []string{"#1565c0", "#26c6da", "#ef9a9a", "#a5d6a7", "#ff9800", "#d500f9"}
	if len(barColors) != len(bars) {
		t.Fatalf("%d colours for %d bars", len(barColors), len(bars))
	}
	if barColors[0] != "" {
		t.Errorf("bar 0 colour %q, want none (null)", barColors[0])
	}
	seen := map[string]bool{}
	for i, v := range rsi {
		if !ok(v) {
			if barColors[i] != "" {
				t.Errorf("bar %d has colour %q without an RSI", i, barColors[i])
			}
			continue
		}
		z := 5
		switch {
		case v < 20:
			z = 0
		case v < 30:
			z = 1
		case v < 50:
			z = 2
		case v < 70:
			z = 3
		case v < 80:
			z = 4
		}
		if barColors[i] != zones[z] {
			t.Errorf("bar %d rsi %v: %q, want %q", i, v, barColors[i], zones[z])
		}
		seen[barColors[i]] = true
	}
	if len(seen) < 4 {
		t.Errorf("fixture should cross several zones, saw %d", len(seen))
	}
	// custom indicators can colour candles the same way
	okSpec := Spec{
		"name":    "Up red",
		"outputs": []any{map[string]any{"key": "value"}},
		"calc": RawCalcFunc(func(b []series.Candle, _ Params) (any, error) {
			bc := make([]any, len(b))
			for i, x := range b {
				if x.Close > x.Open {
					bc[i] = "#f00"
				}
			}
			return map[string]any{"value": floats(Source(b, "close")), "barColors": bc}, nil
		}),
	}
	if p := Problems(okSpec, true); len(p) != 0 {
		t.Errorf("problems: %v", p)
	}
}
