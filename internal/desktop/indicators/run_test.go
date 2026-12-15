package indicators

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// testBars is n deterministic bars of step seconds from start: a wave with a drift, so that RSI and
// MACD move both ways.
func testBars(n int, start, step int64) []series.Candle {
	out := make([]series.Candle, n)
	seed := uint64(7)
	price := 100.0
	for i := range out {
		seed = seed*6364136223846793005 + 1442695040888963407
		r := float64(seed>>11) / float64(1<<53)
		price += math.Sin(float64(i)/9)*1.5 + (r-0.5)*2
		o := price - (r-0.5)*1.2
		out[i] = series.Candle{
			Time: start + int64(i)*step, Open: o, Close: price,
			High: math.Max(o, price) + r, Low: math.Min(o, price) - (1 - r), Volume: 1000 + r*500,
		}
	}
	return out
}

// sameFloats compares two series, NaN equal to NaN.
func sameFloats(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] && !(math.IsNaN(a[i]) && math.IsNaN(b[i])) {
			return false
		}
	}
	return true
}

func lineOf(t *testing.T, r Result, key string) Line {
	t.Helper()
	for _, l := range r.Lines {
		if l.Key == key {
			return l
		}
	}
	t.Fatalf("%s: no line %q in %+v", r.Spec.UID, key, r.Lines)
	return Line{}
}

func spec(uid, id string, params map[string]any) Spec {
	if params == nil {
		params = map[string]any{}
	}
	return Spec{UID: uid, ID: id, Params: params}
}

// run is Run with no deadline and no hook.
func run(lib Lib, specs []Spec, bars []series.Candle, chartTf string, mtf MTF) []Result {
	res, err := Run(context.Background(), lib, specs, bars, chartTf, mtf, nil)
	if err != nil {
		panic(err)
	}
	return res
}

func noMTF(string) ([]series.Candle, error, bool) {
	return nil, errors.New("no other timeframes here"), true
}

func TestComputeMatchesTa(t *testing.T) {
	bars := testBars(300, 1_700_000_000, 3600)
	res := run(Registry{}, []Spec{spec("e", "ema", map[string]any{"length": 21.0})}, bars, "1h", noMTF)
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	want, err := ta.Compute("ema", bars, map[string]any{"length": 21.0})
	if err != nil {
		t.Fatal(err)
	}
	l := lineOf(t, r, "value")
	if !sameFloats(l.Values, want.Get("value")) {
		t.Errorf("EMA 21 differs from ta.Compute")
	}
	if !r.Known || r.Err != "" || r.Pending || r.Pane != 0 || r.Name != "EMA 21" {
		t.Errorf("result: known %v err %q pending %v pane %d name %q", r.Known, r.Err, r.Pending, r.Pane, r.Name)
	}
	if l.Kind != "line" || l.Color != "#2962ff" || l.Width != 1 || l.Label == "" || l.Dots {
		t.Errorf("line: %+v", l)
	}
}

func TestTheSpecsColourWins(t *testing.T) {
	bars := testBars(100, 0, 60)
	sp := spec("r", "rsi", nil)
	sp.Colors = map[string]string{"ma": "#123456"}
	r := run(Registry{}, []Spec{sp}, bars, "1m", noMTF)[0]
	if c := lineOf(t, r, "ma").Color; c != "#123456" {
		t.Errorf("ma colour %q", c)
	}
	if c := lineOf(t, r, "value").Color; c != "#7e57c2" {
		t.Errorf("value colour %q", c)
	}
	if !slices.Equal(r.Levels, []float64{30, 50, 70}) {
		t.Errorf("levels %v", r.Levels)
	}
}

// fakeLib has one indicator, x, and records what it was asked.
type fakeLib struct {
	asked []string
	defs  map[string]ta.Def
	calc  map[string]func(bars []series.Candle, params map[string]any) (*ta.Result, error)
}

func (f *fakeLib) Get(id string) (ta.Def, bool) {
	f.asked = append(f.asked, "get "+id)
	d, ok := f.defs[id]
	return d, ok
}

func (f *fakeLib) Compute(id string, bars []series.Candle, params map[string]any, _ string) (*ta.Result, error) {
	f.asked = append(f.asked, "compute "+id)
	return f.calc[id](bars, params)
}

func xLib() *fakeLib {
	return &fakeLib{
		defs: map[string]ta.Def{"x": {ID: "x", Name: "Thing (X)", Outputs: []ta.Output{{Key: "value", Label: "X", Kind: "line", Color: "#00ff00"}}}},
		calc: map[string]func([]series.Candle, map[string]any) (*ta.Result, error){
			"x": func(bars []series.Candle, _ map[string]any) (*ta.Result, error) {
				v := make([]float64, len(bars))
				for i := range v {
					v[i] = float64(i)
				}
				return ta.NewResult().Set("value", v), nil
			},
		},
	}
}

func TestRunUsesTheLib(t *testing.T) {
	lib := xLib()
	bars := testBars(10, 0, 60)
	res := run(lib, []Spec{spec("a", "x", nil), spec("b", "ema", nil)}, bars, "1m", noMTF)
	if got := lineOf(t, res[0], "value").Values; !sameFloats(got, []float64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}) {
		t.Errorf("x: %v", got)
	}
	if res[0].Pane != 1 || res[0].Name != "X" {
		t.Errorf("x: pane %d name %q", res[0].Pane, res[0].Name)
	}
	if res[1].Known {
		t.Errorf("ema is known though the lib doesn't have it")
	}
	for _, a := range lib.asked {
		if a != "get x" && a != "get ema" && a != "compute x" {
			t.Errorf("asked %q", a)
		}
	}
	if !slices.Contains(lib.asked, "compute x") {
		t.Errorf("x wasn't computed: %v", lib.asked)
	}
}

func TestOrderFollowsSources(t *testing.T) {
	bars := testBars(200, 0, 3600)
	specs := []Spec{
		spec("s", "sma", map[string]any{"length": 5.0, "source": "ind:r:value"}),
		spec("r", "rsi", map[string]any{"length": 14.0}),
	}
	res := run(Registry{}, specs, bars, "1h", noMTF)
	if res[0].Spec.UID != "s" || res[1].Spec.UID != "r" {
		t.Fatalf("results aren't in the specs' order")
	}
	if res[0].Err != "" {
		t.Fatalf("SMA of the RSI: %s", res[0].Err)
	}
	close := make([]float64, len(bars))
	for i, b := range bars {
		close[i] = b.Close
	}
	if !sameFloats(lineOf(t, res[0], "value").Values, ta.SMA(ta.RSI(close, 14), 5)) {
		t.Errorf("SMA listed first isn't the SMA of the RSI")
	}

	// Two that name each other: both fail, and Run returns.
	loop := []Spec{
		spec("a", "sma", map[string]any{"source": "ind:b:value"}),
		spec("b", "sma", map[string]any{"source": "ind:a:value"}),
	}
	for _, r := range run(Registry{}, loop, bars, "1h", noMTF) {
		if r.Err != "Its source indicator is missing" || r.Pane != -1 || len(r.Lines) != 0 {
			t.Errorf("%s: err %q pane %d lines %d", r.Spec.UID, r.Err, r.Pane, len(r.Lines))
		}
	}
}

func TestIndicatorOnIndicator(t *testing.T) {
	bars := testBars(200, 0, 3600)
	specs := []Spec{
		spec("r", "rsi", map[string]any{"length": 14.0}),
		spec("s", "sma", map[string]any{"length": 5.0, "source": "ind:r:value"}),
	}
	res := run(Registry{}, specs, bars, "1h", noMTF)
	close := make([]float64, len(bars))
	for i, b := range bars {
		close[i] = b.Close
	}
	if !sameFloats(lineOf(t, res[1], "value").Values, ta.SMA(ta.RSI(close, 14), 5)) {
		t.Errorf("SMA 5 of RSI 14 differs from ta.SMA(ta.RSI(close, 14), 5)")
	}
	if res[1].Name != "SMA 5 on RSI 14 14" || res[1].Pane != 1 || res[1].Levels != nil {
		t.Errorf("SMA: name %q pane %d levels %v", res[1].Name, res[1].Pane, res[1].Levels)
	}
	if specs[1].Params["source"] != "ind:r:value" {
		t.Errorf("Run changed the spec's params: %v", specs[1].Params)
	}

	// An RSI of the RSI sits in its pane without drawing the levels a second time.
	rr := run(Registry{}, append(specs[:1:1], spec("rr", "rsi", map[string]any{"source": "ind:r:value"})), bars, "1h", noMTF)
	if rr[1].Pane != 1 || rr[1].Levels != nil {
		t.Errorf("RSI of RSI: pane %d levels %v", rr[1].Pane, rr[1].Levels)
	}
}

func TestMissingSource(t *testing.T) {
	bars := testBars(50, 0, 60)
	specs := []Spec{
		spec("gone", "custom:gone", nil),
		spec("a", "sma", map[string]any{"source": "ind:nobody:value"}),
		spec("b", "sma", map[string]any{"source": "ind:gone:value"}),
		spec("c", "ema", nil),
	}
	res := run(Registry{}, specs, bars, "1m", noMTF)
	for _, r := range res[1:3] {
		if r.Err != "Its source indicator is missing" || r.Pane != -1 || !r.Known {
			t.Errorf("%s: err %q pane %d", r.Spec.UID, r.Err, r.Pane)
		}
	}
	if !strings.HasSuffix(res[1].Name, " on (missing)") {
		t.Errorf("name %q", res[1].Name)
	}
	if res[3].Err != "" || res[3].Pane != 0 {
		t.Errorf("EMA: err %q pane %d", res[3].Err, res[3].Pane)
	}
}

func TestPanes(t *testing.T) {
	bars := testBars(200, 0, 3600)
	panes := func(specs ...Spec) []int {
		var out []int
		for _, r := range run(Registry{}, specs, bars, "1h", noMTF) {
			out = append(out, r.Pane)
		}
		return out
	}
	hidden := spec("h", "rsi", nil)
	hidden.Hidden = true
	got := panes(
		spec("e", "ema", nil),
		spec("r", "rsi", nil),
		spec("m", "macd", nil),
		spec("s", "sma", map[string]any{"source": "ind:r:value"}),
		hidden,
		spec("r2", "rsi", nil),
	)
	if want := []int{0, 1, 2, 1, -1, 3}; !slices.Equal(got, want) {
		t.Errorf("panes %v, want %v", got, want)
	}
	if got := panes(hidden, spec("m", "macd", nil)); !slices.Equal(got, []int{-1, 1}) {
		t.Errorf("after a hidden RSI: %v", got)
	}
	// Built on a hidden indicator, one goes to the pane the hidden one would have had, as on
	// TradingView (the browser version puts an overlay on the price pane instead), and draws no levels.
	hiddenMACD := spec("hm", "macd", nil)
	hiddenMACD.Hidden = true
	hiddenEMA := spec("he", "ema", nil)
	hiddenEMA.Hidden = true
	onRSI := spec("s", "sma", map[string]any{"source": "ind:h:value"})
	for _, c := range []struct {
		name  string
		specs []Spec
		want  []int
	}{
		{"SMA of a hidden RSI", []Spec{hidden, onRSI}, []int{-1, 1}},
		{"EMA of a hidden MACD's hist", []Spec{hiddenMACD, spec("e", "ema", map[string]any{"source": "ind:hm:hist"})}, []int{-1, 1}},
		{"SMA of a hidden EMA", []Spec{hiddenEMA, spec("s", "sma", map[string]any{"source": "ind:he:value"})}, []int{-1, 0}},
		// Panes are numbered in the order of computing: the MACD is computed before the two built on
		// the RSI, and the RSI's pane is given out when the first of them asks for it.
		{"two on one hidden RSI share its pane", []Spec{hidden, onRSI, spec("s2", "ema", map[string]any{"source": "ind:h:value"}), spec("m", "macd", nil)}, []int{-1, 2, 2, 1}},
		{"an own-pane indicator first", []Spec{hidden, spec("m", "macd", nil), onRSI}, []int{-1, 1, 2}},
		{"on a hidden one built on a visible RSI", []Spec{spec("r", "rsi", nil), func() Spec {
			x := spec("hs", "sma", map[string]any{"source": "ind:r:value"})
			x.Hidden = true
			return x
		}(), spec("e", "ema", map[string]any{"source": "ind:hs:value"})}, []int{1, -1, 1}},
	} {
		if got := panes(c.specs...); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	rr := run(Registry{}, []Spec{hidden, spec("rr", "rsi", map[string]any{"source": "ind:h:value"})}, bars, "1h", noMTF)
	if rr[1].Pane != 1 || rr[1].Levels != nil {
		t.Errorf("RSI of a hidden RSI: pane %d levels %v", rr[1].Pane, rr[1].Levels)
	}
	// The hidden one is still computed: its values are there for the legend.
	r := run(Registry{}, []Spec{hidden}, bars, "1h", noMTF)[0]
	if len(r.Lines) != 2 || len(r.Lines[0].Values) != len(bars) {
		t.Errorf("hidden RSI lines: %+v", r.Lines)
	}
}

func TestUnknownIndicator(t *testing.T) {
	res := run(Registry{}, []Spec{spec("i1", "custom:gone", map[string]any{"x": 1.0}), spec("r", "rsi", nil)}, testBars(50, 0, 60), "1m", noMTF)
	r := res[0]
	if r.Known || r.Pane != -1 || r.Err != "" || r.Pending || r.Lines != nil || r.Spec.ID != "custom:gone" {
		t.Errorf("unknown: %+v", r)
	}
	if res[1].Pane != 1 {
		t.Errorf("the RSI after it: pane %d", res[1].Pane)
	}
}

func TestACalcThatFails(t *testing.T) {
	lib := xLib()
	lib.defs["bad"] = ta.Def{ID: "bad", Name: "Bad", Outputs: []ta.Output{{Key: "value"}}}
	lib.defs["boom"] = ta.Def{ID: "boom", Name: "Boom", Outputs: []ta.Output{{Key: "value"}}}
	lib.calc["bad"] = func([]series.Candle, map[string]any) (*ta.Result, error) {
		return nil, errors.New("length must be positive")
	}
	lib.calc["boom"] = func([]series.Candle, map[string]any) (*ta.Result, error) { panic("index out of range") }
	res := run(lib, []Spec{spec("b", "bad", nil), spec("p", "boom", nil), spec("x", "x", nil)}, testBars(10, 0, 60), "1m", noMTF)
	if res[0].Err != "length must be positive" || res[0].Pane != -1 {
		t.Errorf("bad: err %q pane %d", res[0].Err, res[0].Pane)
	}
	if res[1].Err != "index out of range" || res[1].Pane != -1 {
		t.Errorf("boom: err %q pane %d", res[1].Err, res[1].Pane)
	}
	if res[2].Err != "" || res[2].Pane != 1 || len(res[2].Lines) != 1 {
		t.Errorf("x after them: %+v", res[2])
	}
}

// fourHours builds 4h bars from 1h bars that start on a 4h boundary.
func fourHours(h []series.Candle) []series.Candle {
	var out []series.Candle
	for i := 0; i < len(h); i += 4 {
		b := h[i]
		for _, x := range h[i+1 : min(i+4, len(h))] {
			b.High, b.Low, b.Close, b.Volume = math.Max(b.High, x.High), math.Min(b.Low, x.Low), x.Close, b.Volume+x.Volume
		}
		out = append(out, b)
	}
	return out
}

func TestHigherTimeframe(t *testing.T) {
	start := int64(1_700_006_400) // a multiple of 4h
	hour := testBars(4*60+2, start, 3600)
	four := fourHours(hour) // the last 4h bar is forming: two of its four hours
	var asked []string
	mtf := func(tf string) ([]series.Candle, error, bool) {
		asked = append(asked, tf)
		return four, nil, true
	}
	sp := spec("r", "rsi", map[string]any{"length": 14.0, "source": "close", "maLength": 14.0})
	sp.TF = "4h"
	now := func(string) int64 { return hour[len(hour)-1].Time + 3600 }
	results, err := RunAsOf(context.Background(), Registry{}, []Spec{sp}, hour, "1h", mtf, Times{AsOf: now}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := results[0]
	if !slices.Equal(asked, []string{"4h"}) {
		t.Errorf("asked for %v", asked)
	}
	if r.Err != "" || r.Pending || r.Name != "RSI 14 14 (4h)" || r.Pane != 1 {
		t.Fatalf("result: err %q pending %v name %q pane %d", r.Err, r.Pending, r.Name, r.Pane)
	}
	want, _ := ta.Compute("rsi", four, sp.Params)
	got := lineOf(t, r, "value").Values
	if len(got) != len(hour) {
		t.Fatalf("%d values for %d bars", len(got), len(hour))
	}
	for i, b := range hour {
		w, j := math.NaN(), -1
		if end := b.Time + 3600 - start; end%(4*3600) == 0 { // the hour that closes a 4h bar
			j = int(end/(4*3600)) - 1
			w = want.Get("value")[j]
		}
		if !sameFloats([]float64{got[i]}, []float64{w}) {
			t.Fatalf("hour %d: %v, want 4h bar %d's %v", i, got[i], j, w)
		}
	}
}

func TestMarkersAndBarColoursOnlyOnTheChartsTimeframe(t *testing.T) {
	bars := testBars(8, 0, 3600)
	lib := xLib()
	lib.defs["m"] = ta.Def{ID: "m", Name: "Marks", Overlay: true, Outputs: []ta.Output{}}
	lib.calc["m"] = func(b []series.Candle, _ map[string]any) (*ta.Result, error) {
		r := ta.NewResult()
		r.Markers = []ta.Marker{{Time: b[0].Time, Position: "aboveBar", Shape: "arrowDown"}}
		r.BarColors = make([]string, len(b))
		r.BarColors[1] = "#ff0000"
		return r, nil
	}
	plain := spec("a", "m", nil)
	sameTf := spec("b", "m", nil)
	sameTf.TF = "1h"
	other := spec("c", "m", nil)
	other.TF = "4h"
	mtf := func(string) ([]series.Candle, error, bool) { return fourHours(bars), nil, true }
	res := run(lib, []Spec{plain, sameTf, other}, bars, "1h", mtf)
	if len(res[0].Markers) != 1 || res[0].BarColors[1] != "#ff0000" || res[0].Pane != 0 {
		t.Errorf("no TF: %+v", res[0])
	}
	// As in the browser, any TF set keeps them off, even the chart's own.
	for _, r := range res[1:] {
		if r.Markers != nil || r.BarColors != nil || r.Pane != -1 {
			t.Errorf("%s with a TF: markers %v bar colours %v pane %d", r.Spec.UID, r.Markers, r.BarColors, r.Pane)
		}
	}
}

func TestLowerTimeframeIsAnError(t *testing.T) {
	called := false
	mtf := func(string) ([]series.Candle, error, bool) { called = true; return nil, nil, true }
	sp := spec("r", "rsi", nil)
	sp.TF = "1h"
	r := run(Registry{}, []Spec{sp}, testBars(50, 0, 4*3600), "4h", mtf)[0]
	if r.Err != "Pick a timeframe at or above the chart's (4h)" || r.Pane != -1 {
		t.Errorf("err %q pane %d", r.Err, r.Pane)
	}
	if called {
		t.Errorf("the bars of a shorter timeframe were asked for")
	}
}

func TestPendingUntilTheBarsCome(t *testing.T) {
	bars := testBars(80, 1_700_006_400, 3600)
	sp := spec("r", "rsi", nil)
	sp.TF = "4h"
	child := spec("s", "sma", map[string]any{"source": "ind:r:value"})
	var ready bool
	var loadErr error
	mtf := func(string) ([]series.Candle, error, bool) {
		if !ready {
			return nil, nil, false
		}
		return fourHours(bars), loadErr, true
	}
	res := run(Registry{}, []Spec{sp, child}, bars, "1h", mtf)
	if r := res[0]; !r.Pending || r.Err != "" || r.Pane != -1 || r.Lines != nil {
		t.Errorf("loading: %+v", r)
	}
	if res[1].Err != "Its source indicator is missing" {
		t.Errorf("child while loading: %q", res[1].Err)
	}
	ready = true
	res = run(Registry{}, []Spec{sp, child}, bars, "1h", mtf)
	if r := res[0]; r.Pending || r.Err != "" || r.Pane != 1 || len(r.Lines) != 2 {
		t.Errorf("loaded: %+v", r)
	}
	if res[1].Err != "" || res[1].Pane != 1 {
		t.Errorf("child once loaded: err %q pane %d", res[1].Err, res[1].Pane)
	}
	loadErr = errors.New("No data for 4h")
	if r := run(Registry{}, []Spec{sp}, bars, "1h", mtf)[0]; r.Err != "No data for 4h" || r.Pending {
		t.Errorf("failed load: %+v", r)
	}
}

func TestNoBarsComputesNothing(t *testing.T) {
	lib := xLib()
	r := run(lib, []Spec{spec("a", "x", nil)}, nil, "1h", noMTF)[0]
	if !r.Known || r.Pane != -1 || r.Lines != nil || r.Name != "X" || slices.Contains(lib.asked, "compute x") {
		t.Errorf("no bars: %+v, asked %v", r, lib.asked)
	}
}

func TestExtendedLines(t *testing.T) {
	bars := testBars(120, 0, 86400)
	r := run(Registry{}, []Spec{spec("i", "ichimoku", nil)}, bars, "1D", noMTF)[0]
	if r.Err != "" || r.Extend <= 0 {
		t.Fatalf("ichimoku: err %q extend %d", r.Err, r.Extend)
	}
	for _, l := range r.Lines {
		if len(l.Values) != len(bars)+r.Extend {
			t.Errorf("%s: %d values, want %d", l.Key, len(l.Values), len(bars)+r.Extend)
		}
	}
	raw, _ := ta.Compute("ichimoku", bars, nil)
	longest := 0
	for _, v := range raw.Series {
		longest = max(longest, len(v))
	}
	if r.Extend != longest-len(bars) {
		t.Errorf("extend %d, want %d", r.Extend, longest-len(bars))
	}
}

func TestHistogramsKeepTheirColours(t *testing.T) {
	bars := testBars(100, 0, 3600)
	r := run(Registry{}, []Spec{spec("m", "macd", nil)}, bars, "1h", noMTF)[0]
	raw, _ := ta.Compute("macd", bars, nil)
	if l := lineOf(t, r, "hist"); l.Kind != "histogram" {
		t.Errorf("hist kind %q", l.Kind)
	}
	if !reflect.DeepEqual(r.Colors, raw.Colors) {
		t.Errorf("histogram colours differ")
	}
}

func TestLevelsAreACopy(t *testing.T) {
	r := run(Registry{}, []Spec{spec("r", "rsi", nil)}, testBars(50, 0, 60), "1m", noMTF)[0]
	r.Levels[0] = -1
	if d, _ := ta.Get("rsi"); d.Levels[0] != 30 {
		t.Errorf("the registry's levels changed: %v", d.Levels)
	}
}

func TestRunStopsWhenTheContextEnds(t *testing.T) {
	lib := xLib()
	specs := []Spec{spec("a", "x", nil), spec("b", "x", nil), spec("c", "x", nil)}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	res, err := Run(ctx, lib, specs, testBars(10, 0, 60), "1m", noMTF, func() {
		calls++
		if calls == 1 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || res != nil {
		t.Errorf("res %v err %v", res, err)
	}
	if computes := slices.Index(lib.asked, "compute x"); computes < 0 || slices.Contains(lib.asked[computes+1:], "compute x") {
		t.Errorf("computed after the cancel: %v", lib.asked)
	}
	if calls != 1 {
		t.Errorf("hook called %d times", calls)
	}

	calls = 0
	if _, err := Run(context.Background(), lib, specs, testBars(10, 0, 60), "1m", noMTF, func() { calls++ }); err != nil || calls != 3 {
		t.Errorf("err %v, hook called %d times for 3 indicators", err, calls)
	}
}

// A context that ends while the last indicator is computed ends the run as it does before any other: no
// results and the context's error, not a result whose last indicator has that error.
func TestTheContextEndingDuringTheLastIndicator(t *testing.T) {
	lib := xLib()
	ctx, cancel := context.WithCancel(context.Background())
	calc := lib.calc["x"]
	n := 0
	lib.calc["x"] = func(bars []series.Candle, p map[string]any) (*ta.Result, error) {
		if n++; n == 2 {
			cancel()
			return nil, ctx.Err()
		}
		return calc(bars, p)
	}
	res, err := Run(ctx, lib, []Spec{spec("a", "x", nil), spec("b", "x", nil)}, testBars(10, 0, 60), "1m", noMTF, nil)
	if !errors.Is(err, context.Canceled) || res != nil {
		t.Errorf("res %v err %v", res, err)
	}
}
