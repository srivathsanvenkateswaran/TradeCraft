package customjs

import (
	"path/filepath"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// The real indicator files, run through the loader and compared with the same formulas in Go.

var (
	emaRibbonFile    = filepath.Join(repoRoot, "custom", "ema-ribbon-squeeze.js")
	trendSignalsFile = filepath.Join(repoRoot, "custom", "trend-signals.js")
	templateFile     = filepath.Join(refDir, "docs", "indicator-template.js")
	alertExampleFile = filepath.Join(refDir, "docs", "alert-example.js")
)

// From indicators.test.js: the template and the bundled example follow the custom indicator format.
func TestTemplateAndBundledExampleFollowTheFormat(t *testing.T) {
	for _, f := range []string{templateFile, emaRibbonFile, trendSignalsFile, alertExampleFile} {
		spec, err := Load(f, "custom:x")
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if p := ta.Problems(spec, true); len(p) != 0 {
			t.Errorf("%s: %v", f, p)
		}
	}
}

func TestEMARibbonMatchesGo(t *testing.T) {
	bars := btc(t)
	d := register(t, emaRibbonFile, "custom:test-ema-ribbon")
	if d.Name != "EMA ribbon squeeze" || !d.Overlay || d.Group != "Custom" || len(d.Inputs) != 2 || d.Inputs[0].Default != 8.0 {
		t.Fatalf("definition: %+v", d)
	}
	r := compute(t, d.ID, bars, map[string]any{"fast": 5})
	c := closes(bars)
	fast, slow := ta.EMA(c, 5), ta.EMA(c, 34)
	if i, ok := sameSeries(r.Get("fast"), fast); !ok {
		t.Errorf("fast differs at %d", i)
	}
	if i, ok := sameSeries(r.Get("slow"), slow); !ok {
		t.Errorf("slow differs at %d", i)
	}
	up := ta.Crossover(fast, slow)
	var want []ta.Marker
	for i, b := range bars {
		if up[i] {
			want = append(want, ta.Marker{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: "#26a69a", Text: "Cross"})
		}
	}
	if len(want) == 0 || len(r.Markers) != len(want) {
		t.Fatalf("%d markers, want %d", len(r.Markers), len(want))
	}
	for i := range want {
		if r.Markers[i] != want[i] {
			t.Errorf("marker %d: %+v, want %+v", i, r.Markers[i], want[i])
		}
	}
}

func TestTemplateMatchesGo(t *testing.T) {
	bars := btc(t)
	d := register(t, templateFile, "custom:test-template")
	for _, params := range []map[string]any{{}, {"average": "EMA", "length": 10, "mult": 1.5, "source": "hl2"}} {
		r := compute(t, d.ID, bars, params)
		p := ta.Defaults(d.ID)
		for k, v := range params {
			p[k] = v
		}
		src := ta.Source(bars, p.String("source"))
		basis := ta.SMA(src, p.Int("length"))
		if p.String("average") == "EMA" {
			basis = ta.EMA(src, p.Int("length"))
		}
		sd := ta.Stdev(src, p.Int("length"))
		upper, lower := make([]float64, len(basis)), make([]float64, len(basis))
		for i, b := range basis {
			upper[i] = b + p.Float("mult")*sd[i]
			lower[i] = b - p.Float("mult")*sd[i]
		}
		for k, want := range map[string][]float64{"basis": basis, "upper": upper, "lower": lower} {
			if i, ok := sameSeries(r.Get(k), want); !ok {
				t.Errorf("%v %s differs at %d", params, k, i)
			}
		}
		n := 0
		for i, bar := range bars {
			if i > 0 && bar.Close > upper[i] && !(bars[i-1].Close > upper[i-1]) {
				n++
			}
		}
		if n == 0 || len(r.Markers) != n {
			t.Errorf("%v: %d markers, want %d", params, len(r.Markers), n)
		}
	}
}

// From indicators.test.js: the trend signals example, run on hand-made bars.
func TestTrendSignalsExample(t *testing.T) {
	d := register(t, trendSignalsFile, "custom:test-trend-signals")
	closes := make([]float64, 0, 35)
	for i := 0; i < 30; i++ {
		closes = append(closes, 100)
	}
	closes = append(closes, 100, 130, 131, 132, 133)
	// flat, then a sharp rise: one buy cross, on a wide bar
	b := make([]series.Candle, len(closes))
	for i, c := range closes {
		b[i] = series.Candle{Time: 1e9 + int64(i)*60, Open: c, High: c + 1, Low: c - 1, Close: c, Volume: 1}
	}
	b[31].Open, b[31].Low, b[31].High = 100, 99, 131
	out := compute(t, d.ID, b, map[string]any{"fast": 3, "slow": 8, "impulse": 1.5, "gap": 0})
	var buys, sells, ls []ta.Marker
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

// The trend signals file on real bars against the same rules written in Go.
func TestTrendSignalsMatchesGo(t *testing.T) {
	bars := btc(t)
	d := register(t, trendSignalsFile, "custom:test-trend-signals")
	r := compute(t, d.ID, bars, nil)
	c := closes(bars)
	fast, slow := ta.EMA(c, 9), ta.EMA(c, 21)
	up, down := ta.Crossover(fast, slow), ta.Crossunder(fast, slow)
	atr := ta.ATR(bars, 14)
	var want []ta.Marker
	for i := 2; i < len(bars); i++ {
		b, a := bars[i], atr[i-1]
		wide := a > 0 && b.High-b.Low >= 1.5*a
		color := func(normal string) string {
			if wide {
				return "#ffffff"
			}
			return normal
		}
		if up[i] {
			want = append(want, ta.Marker{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: color("#fdd835"), Text: "B"})
		}
		if down[i] {
			want = append(want, ta.Marker{Time: b.Time, Position: "aboveBar", Shape: "arrowDown", Color: color("#ab47bc"), Text: "S"})
		}
		minGap := 0.0
		if a > 0 {
			minGap = a
		}
		minGap *= 0.1
		if b.High < bars[i-2].Low && bars[i-2].Low-b.High > minGap {
			want = append(want, ta.Marker{Time: b.Time, Position: "aboveBar", Shape: "square", Color: "#fdd835", Text: "L"})
		}
		if b.Low > bars[i-2].High && b.Low-bars[i-2].High > minGap {
			want = append(want, ta.Marker{Time: b.Time, Position: "belowBar", Shape: "square", Color: "#ab47bc", Text: "L"})
		}
	}
	for k, s := range map[string][]float64{"fast": fast, "slow": slow, "ema50": ta.EMA(c, 50), "ema100": ta.EMA(c, 100), "ema200": ta.EMA(c, 200)} {
		if i, ok := sameSeries(r.Get(k), s); !ok {
			t.Errorf("%s differs at %d", k, i)
		}
	}
	if len(r.Markers) != len(want) {
		t.Fatalf("%d markers, want %d", len(r.Markers), len(want))
	}
	for i := range want {
		if r.Markers[i] != want[i] {
			t.Errorf("marker %d: %+v, want %+v", i, r.Markers[i], want[i])
		}
	}
}

// From indicators.test.js: the alert example follows the format and computes its signals. (The JS test
// also runs an alert condition over it; that belongs to the backtest port.)
func TestAlertExampleMatchesGo(t *testing.T) {
	bars := btc(t)
	d := register(t, alertExampleFile, "custom:alert-example")
	if d.Overlay {
		t.Error("overlay: false is kept")
	}
	r := compute(t, d.ID, bars, map[string]any{})
	c := closes(bars)
	fast, slow, rsi := ta.EMA(c, 9), ta.EMA(c, 21), ta.RSI(c, 14)
	up, down := ta.Crossover(fast, slow), ta.Crossunder(fast, slow)
	buys := 0
	for i := range bars {
		buy, sell := 0.0, 0.0
		if up[i] && rsi[i] < 70 {
			buy = 1
			buys++
		}
		if down[i] && rsi[i] > 30 {
			sell = 1
		}
		if r.Get("buy")[i] != buy || r.Get("sell")[i] != sell {
			t.Fatalf("bar %d: buy %v sell %v, want %v %v", i, r.Get("buy")[i], r.Get("sell")[i], buy, sell)
		}
	}
	if buys == 0 {
		t.Error("the fixture has at least one buy signal")
	}
}
