package customjs

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// loadErr loads code and returns the load or format error.
func loadErr(t *testing.T, code string) error {
	t.Helper()
	f := filepath.Join(t.TempDir(), "x.js")
	os.WriteFile(f, []byte(code), 0o644)
	_, err := Register(f, "custom:test-errors")
	ta.Unregister("custom:test-errors")
	return err
}

func shortTimeout(t *testing.T, d time.Duration) {
	old := Timeout
	Timeout = d
	t.Cleanup(func() { Timeout = old })
}

func TestLoadErrors(t *testing.T) {
	cases := []struct{ code, want string }{
		{"export default { name: 'a', calc(){ return 1 } ", `^Expected "}" but found end of file \(line 1, column 48\)$`},
		{"export default {\n  name: 'a',,\n};", `^Expected identifier but found "," \(line 2, column 13\)$`},
		{"const x = 1;\n", `it needs a .name. \(text\)\n- it needs a .calc\(bars, p, ta\). function$`},
		{"import fs from 'node:fs';\nexport default {};", `^Cannot find module 'node:fs' imported from .*x\.js: custom indicators run without Node`},
		{"import x from './missing.js';\nexport default {};", `^Cannot find module '.*missing\.js' imported from .*x\.js$`},
		{"undefinedName.foo = 1;\nexport default {};", `^undefinedName is not defined$`},
		{"total = 0; // strict mode, as an ES module in Node\nexport default {};", `^total is not defined$`},
		{"throw new Error('nope at load');", `^nope at load$`},
		{"export default { name: 'x', calc: (b) => { throw new Error('boom'); } };", `calc\(\) stopped with an error on test bars: boom$`},
		{"export default { name: 'x', calc: (b) => { throw 'boom'; } };", `calc\(\) stopped with an error on test bars: undefined$`},
		{"export default { name: 'x', calc: (b) => ({ value: b.map((x) => x.nope.y) }) };", `stopped with an error on test bars: Cannot read properties of undefined \(reading 'y'\)$`},
		{"const f = (n) => f(n + 1) + 1;\nexport default { name: 'x', calc: () => f(0) };", `stopped with an error on test bars: Maximum call stack size exceeded$`},
		{"const x = await Promise.resolve(1);\nexport default {};", `^Top-level await is currently not supported`},
	}
	for _, c := range cases {
		err := loadErr(t, c.code)
		if err == nil {
			t.Errorf("%q loaded", c.code)
			continue
		}
		if !regexp.MustCompile(c.want).MatchString(err.Error()) {
			t.Errorf("%q:\n got  %q\n want %s", c.code, err.Error(), c.want)
		}
	}
}

func TestModuleForms(t *testing.T) {
	bars := ta.TrialBars(50)
	cases := map[string]string{
		"esm":          "export default { name: 'x', calc: (b, p, ta) => ({ value: ta.source(b) }) };",
		"commonjs":     "module.exports = { name: 'x', calc: (b, p, ta) => ({ value: ta.source(b) }) };",
		"exports-as":   "const def = { name: 'x', calc: (b, p, ta) => ({ value: ta.source(b) }) };\nexport { def as default };",
		"comment-says": "// export default is below\nconst s = 'export default';\nexport default { name: s, calc: (b, p, ta) => ({ value: ta.source(b) }) };",
		"newer-syntax": "class K { #k = 1; static z = 2; get k() { return this.#k; } }\nexport default { name: 'x', calc: (b, p, ta) => ({ value: b.map((x) => x?.close ?? new K().k) }) };",
		"async-gen":    "async function* g() { yield 1; }\nexport default { name: 'x', g, calc: (b, p, ta) => ({ value: ta.source(b) }) };",
	}
	for name, code := range cases {
		d := registerCode(t, "custom:test-form-"+name, code)
		r := compute(t, d.ID, bars, nil)
		if i, ok := sameSeries(r.Get("value"), closes(bars)); !ok {
			t.Errorf("%s: differs at %d", name, i)
		}
	}
}

func TestRelativeImport(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "lib.js"), []byte("export const double = (s) => s.map((v) => v * 2);\nexport default 1;"), 0o644)
	f := filepath.Join(dir, "uses-lib.js")
	os.WriteFile(f, []byte("import { double } from './lib.js';\nexport default { name: 'x', calc: (b, p, ta) => ({ value: double(ta.source(b)) }) };"), 0o644)
	d := register(t, f, "custom:test-import")
	bars := ta.TrialBars(20)
	r := compute(t, d.ID, bars, nil)
	if r.Get("value")[3] != 2*bars[3].Close {
		t.Errorf("value[3] = %v", r.Get("value")[3])
	}
}

func TestCalcErrorsAtComputeTime(t *testing.T) {
	// Fine on the 300 trial bars, throws on longer ones.
	d := registerCode(t, "custom:test-throws-later", "export default { name: 'x', calc(b) { if (b.length > 300) throw new RangeError('too many bars: ' + b.length); return { value: b.map((x) => x.close) }; } };")
	_, err := ta.Compute(d.ID, synth(400), nil)
	if err == nil || err.Error() != "too many bars: 400" {
		t.Fatalf("err = %v", err)
	}
	// The runtime is still usable after a thrown error.
	if _, err := ta.Compute(d.ID, synth(100), nil); err != nil {
		t.Fatal(err)
	}
	// An unknown built-in through ta.compute fails with the JS message.
	d2 := registerCode(t, "custom:test-unknown-compute", "export default { name: 'x', calc(b, p, ta) { return p.id ? ta.compute(p.id, b) : { value: b.map((x) => x.close) }; } };")
	if _, err := ta.Compute(d2.ID, synth(10), map[string]any{"id": "nope"}); err == nil || err.Error() != "Unknown indicator: nope" {
		t.Fatalf("err = %v", err)
	}
}

func TestEndlessLoopIsStopped(t *testing.T) {
	shortTimeout(t, 200*time.Millisecond)
	// at load
	start := time.Now()
	err := loadErr(t, "while (true) {}\nexport default {};")
	if err == nil || err.Error() != "the file ran for more than 200ms and was stopped (an endless loop?)" {
		t.Fatalf("top level: %v", err)
	}
	// in the trial run
	err = loadErr(t, "export default { name: 'x', calc() { for (;;) {} } };")
	if err == nil || !strings.HasSuffix(err.Error(), "calc() stopped with an error on test bars: calc() ran for more than 200ms and was stopped (an endless loop?)") {
		t.Fatalf("trial run: %v", err)
	}
	// on real bars, after it loaded
	d := registerCode(t, "custom:test-loop-later", "export default { name: 'x', calc(b) { while (b.length > 300) {} return { value: b.map((x) => x.close) }; } };")
	_, err = ta.Compute(d.ID, synth(400), nil)
	if err == nil || err.Error() != "calc() ran for more than 200ms and was stopped (an endless loop?)" {
		t.Fatalf("compute: %v", err)
	}
	// and the indicator still works afterwards (on a fresh runtime)
	if _, err := ta.Compute(d.ID, synth(100), nil); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

func TestConcurrentCompute(t *testing.T) {
	d := register(t, trendSignalsFile, "custom:test-concurrent")
	sets := [][]series.Candle{btc(t), synth(3000), ta.TrialBars(300), synth(500)}
	want := make([]*ta.Result, len(sets))
	for i, b := range sets {
		want[i] = compute(t, d.ID, b, nil)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for k := 0; k < 5; k++ {
				i := (g + k) % len(sets)
				r, err := ta.Compute(d.ID, sets[i], nil)
				if err != nil {
					errs <- err
					return
				}
				for key, s := range want[i].Series {
					if j, ok := sameSeries(r.Get(key), s); !ok {
						errs <- fmt.Errorf("goroutine %d set %d %s differs at %d", g, i, key, j)
						return
					}
				}
				if len(r.Markers) != len(want[i].Markers) {
					errs <- fmt.Errorf("goroutine %d set %d: %d markers", g, i, len(r.Markers))
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// A custom indicator that computes another custom one, and itself recursively, through ta.compute.
func TestNestedCompute(t *testing.T) {
	registerCode(t, "custom:test-inner", "export default { name: 'in', inputs: [{ key: 'n', type: 'int', default: 3 }], calc: (b, p, ta) => ({ value: ta.sma(ta.source(b), p.n) }) };")
	d := registerCode(t, "custom:test-outer", "export default { name: 'out', calc: (b, p, ta) => ({ value: ta.compute('custom:test-inner', b, { n: 5 }).value, rsi: ta.compute('rsi', b).value }) };")
	bars := btc(t)
	r := compute(t, d.ID, bars, nil)
	if i, ok := sameSeries(r.Get("value"), ta.SMA(closes(bars), 5)); !ok {
		t.Errorf("differs at %d", i)
	}
	if i, ok := sameSeries(r.Get("rsi"), compute(t, "rsi", bars, nil).Get("value")); !ok {
		t.Errorf("rsi differs at %d", i)
	}
	// Endless self-recursion through compute ends with an error instead of hanging.
	shortTimeout(t, 300*time.Millisecond)
	self := registerCode(t, "custom:test-self", "export default { name: 'self', calc: (b, p, ta) => p.go ? ta.compute('custom:test-self', b, { go: 1 }) : { value: b.map((x) => x.close) } };")
	_, err := ta.Compute(self.ID, synth(10), map[string]any{"go": 1})
	if err == nil {
		t.Fatal("self recursion returned")
	}
}

// Module state is per runtime, and `this` is the definition, as `def.calc(...)` makes it in Node.
func TestThisIsTheDefinition(t *testing.T) {
	d := registerCode(t, "custom:test-this", "export default { name: 'x', k: 2, scale(v) { return v * this.k; }, calc(b) { return { value: b.map((x) => this.scale(x.close)), id: [this.id === 'custom:test-this' ? 1 : 0] }; } };")
	bars := ta.TrialBars(10)
	r := compute(t, d.ID, bars, nil)
	if r.Get("value")[0] != 2*bars[0].Close || r.Get("id")[0] != 1 {
		t.Errorf("%v %v", r.Get("value")[0], r.Get("id"))
	}
}

func TestParamsReachCalc(t *testing.T) {
	d := registerCode(t, "custom:test-params", `export default {
  name: 'x',
  inputs: [{ key: 'b', type: 'int', default: 1 }, { key: 'a', type: 'select', options: ['x', 'y'], default: 'x' }],
  calc(bars, p) {
    const keys = Object.keys(p).join(',');
    return { value: bars.map(() => p.b), keys: [keys === 'b,a,extra' || keys === 'b,a' ? 1 : 0], isStr: [typeof p.a === 'string' ? 1 : 0], extra: [p.extra ?? -1] };
  },
};`)
	r := compute(t, d.ID, ta.TrialBars(5), map[string]any{"b": 7, "extra": 2.5})
	if r.Get("value")[0] != 7 || r.Get("keys")[0] != 1 || r.Get("isStr")[0] != 1 || r.Get("extra")[0] != 2.5 {
		t.Errorf("%v", r.Raw())
	}
}

func TestResultShapes(t *testing.T) {
	// NaN and null both come back as NaN; barColors null keeps a bar's colour; markers keep their fields.
	d := registerCode(t, "custom:test-shapes", `export default {
  name: 'x', outputs: [{ key: 'value', kind: 'histogram' }],
  calc: (b) => ({
    value: b.map((x, i) => (i === 0 ? NaN : i === 1 ? null : x.close)),
    colors: b.map(() => '#123456'),
    barColors: b.map((x, i) => (i % 2 ? '#f00' : null)),
    markers: [{ time: b[2].time, position: 'inBar', shape: 'circle', text: 'hi' }],
    extendBars: 3,
  }),
};`)
	bars := ta.TrialBars(5)
	r := compute(t, d.ID, bars, nil)
	v := r.Get("value")
	if !math.IsNaN(v[0]) || !math.IsNaN(v[1]) || v[2] != bars[2].Close {
		t.Errorf("value %v", v)
	}
	if len(r.Colors) != 5 || r.BarColors[0] != "" || r.BarColors[1] != "#f00" || r.ExtendBars == nil || *r.ExtendBars != 3 {
		t.Errorf("%+v", r)
	}
	if len(r.Markers) != 1 || r.Markers[0] != (ta.Marker{Time: bars[2].Time, Position: "inBar", Shape: "circle", Text: "hi"}) {
		t.Errorf("markers %+v", r.Markers)
	}
}
