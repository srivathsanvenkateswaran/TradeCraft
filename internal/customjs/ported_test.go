package customjs

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/imports"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Ported from quant-terminal/test/indicators.test.js (the custom indicator parts) and imports.test.js
// (a signal runs as an indicator), with the indicators written in JS and run through the loader.

func TestCustomIndicatorsCanBeRegisteredAndComputed(t *testing.T) {
	bars := btc(t)
	registerCode(t, "custom:test", "export default { name: 'Test', calc: (b, p, ta) => ({ value: ta.sma(ta.source(b), 3) }) };")
	v := compute(t, "custom:test", bars, nil).Get("value")
	c := closes(bars)
	if !near(v[2], (c[0]+c[1]+c[2])/3, 1e-6) {
		t.Errorf("v[2] = %v", v[2])
	}
}

func TestMalformedCustomIndicatorIsRefused(t *testing.T) {
	good := map[string]string{
		"name":    "'Ok'",
		"inputs":  "[{ key: 'length', type: 'int', default: 14 }]",
		"outputs": "[{ key: 'value', kind: 'line', color: '#2962ff' }]",
		"calc":    "(bars, p, ta) => ({ value: ta.sma(ta.source(bars), p.length) })",
	}
	// src writes `export default { ...good, ...over }`.
	src := func(over map[string]string) string {
		var b strings.Builder
		b.WriteString("export default {")
		for _, k := range []string{"name", "inputs", "outputs", "calc", "levels"} {
			v, ok := over[k]
			if !ok {
				v, ok = good[k]
			}
			if ok {
				fmt.Fprintf(&b, " %s: %s,", k, v)
			}
		}
		b.WriteString(" };")
		return b.String()
	}
	if p := problems(t, src(nil)); len(p) != 0 {
		t.Fatalf("good: %v", p)
	}
	cases := []struct {
		over map[string]string
		re   string
	}{
		{map[string]string{"calc": "undefined"}, "needs a `calc\\(bars, p, ta\\)` function"},
		{map[string]string{"name": "''"}, "needs a `name`"},
		{map[string]string{"inputs": "[{ key: 'length', type: 'int', default: 2.5 }]"}, `input "length": an int input needs a whole-number default`},
		{map[string]string{"inputs": "[{ key: 'ma', type: 'select', options: ['SMA'], default: 'EMA' }]"}, `input "ma": its default must be one of its options`},
		{map[string]string{"inputs": "[{ key: 'src', type: 'source', default: 'close' }]"}, `a source input's key must be "source"`},
		{map[string]string{"inputs": "[{ key: 'on', type: 'bool', default: true }]"}, "`type` must be one of int, float, select, source, time"},
		{map[string]string{"outputs": "[{ key: 'value', kind: 'area' }]"}, "`kind` must be \"line\" or \"histogram\""},
		{map[string]string{"outputs": "[{ key: 'a' }, { key: 'a' }]", "calc": "(b) => ({ a: b.map(() => 1) })"}, `output "a": the key is used twice`},
		{map[string]string{"calc": "(bars) => ({ value: bars.slice(1).map((b) => b.close) })"}, `output "value": calc\(\) returned 299 values, but there are 300 bars`},
		{map[string]string{"calc": "() => ({})"}, `output "value": calc\(\) returned no list for it`},
		{map[string]string{"calc": "() => { throw new Error('boom'); }"}, `calc\(\) stopped with an error on test bars: boom`},
		{map[string]string{"calc": "(bars) => ({ value: bars.map((b) => b.close), markers: [{ time: bars[0].time, position: 'top', shape: 'arrowUp' }] })"}, "markers: each needs"},
		{map[string]string{"levels": "['70']"}, "`levels` must be a list of numbers"},
		{map[string]string{"calc": "(bars) => ({ value: bars.map((b) => b.close), barColors: bars.slice(1).map(() => '#fff') })"}, "barColors: return one colour per bar"},
	}
	for _, c := range cases {
		p := strings.Join(problems(t, src(c.over)), "\n")
		if !regexp.MustCompile(c.re).MatchString(p) {
			t.Errorf("%v: %q does not match %s", c.over, p, c.re)
		}
	}
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.js")
	os.WriteFile(broken, []byte(src(map[string]string{"calc": "() => ({})"})), 0o644)
	_, err := Register(broken, "custom:test-broken")
	if err == nil || !regexp.MustCompile(`doesn't follow the format \(docs/custom-indicators\.md\):\n- output "value"`).MatchString(err.Error()) {
		t.Fatalf("err = %v", err)
	}
	if _, ok := ta.Get("custom:test-broken"); ok {
		t.Error("a refused indicator is not registered")
	}
	if d := registerCode(t, "custom:test-ok", src(nil)); d.ID != "custom:test-ok" {
		t.Errorf("id %s", d.ID)
	}
}

// From the RSI Candle Colours test: custom indicators can colour candles the same way.
func TestCustomBarColors(t *testing.T) {
	code := "export default { name: 'Up red', outputs: [{ key: 'value' }], calc: (b) => ({ value: b.map((x) => x.close), barColors: b.map((x) => (x.close > x.open ? '#f00' : null)) }) };"
	if p := problems(t, code); len(p) != 0 {
		t.Fatal(p)
	}
	d := registerCode(t, "custom:test-up-red", code)
	bars := btc(t)
	r := compute(t, d.ID, bars, nil)
	for i, b := range bars {
		want := ""
		if b.Close > b.Open {
			want = "#f00"
		}
		if r.BarColors[i] != want {
			t.Fatalf("bar %d: %q", i, r.BarColors[i])
		}
	}
}

// minute is 600 1-minute bars, as imports.test.js makes them.
func minuteBars() []series.Candle {
	t0 := time.Date(2026, 10, 14, 13, 30, 0, 0, time.UTC).Unix()
	out := make([]series.Candle, 600)
	for i := range out {
		c := 60000 + 50*math.Sin(float64(i)/20) + float64(i)
		out[i] = series.Candle{Time: t0 + int64(i)*60, Open: c - 3, High: c + 10, Low: c - 10, Close: c, Volume: float64(1 + i%7)}
	}
	return out
}

// From imports.test.js: a signal becomes a valid indicator, each bar taking the position set by its close.
func TestSignalRunsAsIndicator(t *testing.T) {
	minute := minuteBars()
	var csv strings.Builder
	csv.WriteString("time,position")
	for _, kp := range [][2]int{{0, 0}, {10, 1}, {17, -1}, {22, 0}} {
		fmt.Fprintf(&csv, "\n%d,%d", minute[kp[0]].Time, kp[1])
	}
	sig, err := imports.ParseSignals(csv.String())
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "signal-test.js")
	src, err := imports.SignalIndicatorSource("TEST", sig)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(f, []byte(src), 0o644)
	spec, err := Load(f, "custom:signal-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := ta.Validate(spec, true); err != nil {
		t.Fatal(err)
	}
	d := register(t, f, "custom:signal-test")
	if d.Name != "Signal: TEST" || d.Overlay || len(d.Levels) != 1 {
		t.Errorf("%+v", d)
	}
	bars := minute[:30]
	pos := compute(t, d.ID, bars, nil).Get("position")
	for i, want := range map[int]float64{9: 0, 10: 1, 16: 1, 17: -1, 22: 0} {
		if pos[i] != want {
			t.Errorf("pos[%d] = %v, want %v", i, pos[i], want)
		}
	}
	// 5-minute bars: bar 2 covers minutes 10-14 (long by its close), bar 3 covers 15-19 (short by its close).
	five := series.Resample(bars, series.MustParseTf("5m"))
	got := compute(t, d.ID, five, nil).Get("position")
	want := []float64{0, 0, 1, -1, 0, 0}
	if i, ok := sameSeries(got, want); !ok {
		t.Errorf("5m positions %v differ at %d", got, i)
	}
}
