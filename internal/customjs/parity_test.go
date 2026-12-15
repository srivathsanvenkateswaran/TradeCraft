package customjs

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tradecraft/internal/imports"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// The same indicator files run here and in node (as server.js runs them: import, registerIndicator,
// compute), on the same bars and params; every key of every result must agree. Skipped without node.

type nodeCase struct {
	File   string         `json:"file"`
	Set    string         `json:"set"`
	Params map[string]any `json:"params"`
}

type nodeBench struct {
	File   string         `json:"file"`
	Set    string         `json:"set"`
	Params map[string]any `json:"params"`
	Runs   int            `json:"runs"`
}

type nodeOut struct {
	Results []map[string]any `json:"results"`
	Bench   *struct {
		NsPerOp float64 `json:"nsPerOp"`
	} `json:"bench"`
}

// runNode runs testdata/run.mjs; ok is false when node or quant-terminal isn't here.
func runNode(t testing.TB, sets map[string][]series.Candle, cases []nodeCase, bench *nodeBench) (nodeOut, bool) {
	node, err := exec.LookPath("node")
	if err != nil {
		return nodeOut{}, false
	}
	// The browser copy: TradeCraft recoloured it, and the Go engine follows it.
	lib, _ := filepath.Abs(filepath.Join(repoRoot, "web", "lib", "indicators.js"))
	if _, err := os.Stat(lib); err != nil {
		return nodeOut{}, false
	}
	dir := t.TempDir()
	in, _ := json.Marshal(map[string]any{"barSets": sets, "cases": cases, "bench": bench})
	inFile, outFile := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.json")
	if err := os.WriteFile(inFile, in, 0o644); err != nil {
		t.Fatal(err)
	}
	script, _ := filepath.Abs(filepath.Join("testdata", "run.mjs"))
	cmd := exec.Command(node, script, lib, inFile, outFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	b, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	var res nodeOut
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	return res, true
}

// canon turns a result value from either side into one comparable shape: numbers float64 (NaN and
// ±Infinity included), booleans in number lists 1/0, null/undefined nil.
func canon(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		switch x {
		case "NaN":
			return math.NaN()
		case "Infinity":
			return math.Inf(1)
		case "-Infinity":
			return math.Inf(-1)
		case "undefined":
			return nil
		}
		return x
	case bool:
		if x {
			return 1.0
		}
		return 0.0
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = canon(e)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			out[k] = canon(e)
		}
		return out
	}
	return v
}

// diff describes the first difference between two canonical values, or "".
func diff(path string, a, b any) string {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		if !ok {
			return fmt.Sprintf("%s: %v vs %v", path, a, b)
		}
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			if !(math.IsNaN(x) && math.IsNaN(y)) && x != y {
				return fmt.Sprintf("%s: %v vs %v", path, x, y)
			}
			return ""
		}
		if math.Abs(x-y) > 1e-9*math.Max(1, math.Abs(y)) {
			return fmt.Sprintf("%s: %v vs %v", path, x, y)
		}
		return ""
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return fmt.Sprintf("%s: list of %d vs %v", path, len(x), describe(b))
		}
		for i := range x {
			if d := diff(fmt.Sprintf("%s[%d]", path, i), x[i], y[i]); d != "" {
				return d
			}
		}
		return ""
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			return fmt.Sprintf("%s: object vs %v", path, describe(b))
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			if d := diff(path+"."+k, x[k], y[k]); d != "" {
				return d
			}
		}
		return ""
	}
	if !reflect.DeepEqual(a, b) {
		return fmt.Sprintf("%s: %v vs %v", path, a, b)
	}
	return ""
}

func describe(v any) string {
	if l, ok := v.([]any); ok {
		return fmt.Sprintf("list of %d", len(l))
	}
	return fmt.Sprintf("%T %v", v, v)
}

// signalFile writes a generated signal indicator (imports.SignalIndicatorSource) for bars.
func signalFile(t testing.TB, bars []series.Candle) string {
	var csv strings.Builder
	csv.WriteString("time,position")
	pos := []string{"0", "1", "-1", "flat", "long", "short"}
	for i := 0; i < len(bars); i += 37 {
		fmt.Fprintf(&csv, "\n%d,%s", bars[i].Time, pos[(i/37)%len(pos)])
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
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestParityWithNode(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	sets := map[string][]series.Candle{"btc": btc(t), "trial": ta.TrialBars(300), "synth": synth(2000)}
	helpers, _ := filepath.Abs(filepath.Join("testdata", "helpers.js"))
	files := map[string]string{
		"ema-ribbon":    emaRibbonFile,
		"trend-signals": trendSignalsFile,
		"template":      templateFile,
		"alert-example": alertExampleFile,
		"helpers":       helpers,
		"signal":        signalFile(t, sets["synth"]),
	}
	paramSets := map[string][]map[string]any{
		"ema-ribbon":    {{}, {"fast": 3, "slow": 50}},
		"trend-signals": {{}, {"fast": 5, "slow": 13, "impulse": 1, "gap": 0}},
		"template":      {{}, {"average": "EMA", "length": 10, "mult": 1.5, "source": "hl2"}},
		"alert-example": {{}, {"fast": 4, "slow": 30, "rsiLength": 7}},
		"helpers":       {{}, {"source": "hlc3"}},
		"signal":        {{}},
	}
	var cases []nodeCase
	for name, f := range files {
		abs, _ := filepath.Abs(f)
		for _, set := range []string{"btc", "trial", "synth"} {
			for _, p := range paramSets[name] {
				cases = append(cases, nodeCase{abs, set, p})
			}
		}
	}
	out, ok := runNode(t, sets, cases, nil)
	if !ok {
		t.Skip("node or quant-terminal is not here")
	}
	ids := map[string]string{}
	for i, c := range cases {
		id, seen := ids[c.File]
		if !seen {
			id = fmt.Sprintf("custom:go-%d", len(ids))
			register(t, c.File, id)
			ids[c.File] = id
		}
		r, err := ta.Compute(id, sets[c.Set], c.Params)
		if err != nil {
			t.Fatalf("%s %s %v: %v", filepath.Base(c.File), c.Set, c.Params, err)
		}
		want := canon(out.Results[i])
		if d := diff("", canon(r.Raw()), want); d != "" {
			t.Errorf("%s on %s %v: %s", filepath.Base(c.File), c.Set, c.Params, d)
		}
	}
}

// The format check gives the same messages as the Node app for files it refuses.
func TestLoadErrorsMatchNode(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	srcs := map[string]string{
		"no-export.js":     "const x = { name: 'x', calc: (b) => ({ value: b.map((x) => x.close) }) };",
		"short.js":         "export default { name: 'Broken', calc: (bars) => ({ value: bars.slice(5).map((b) => b.close) }) };",
		"throws.js":        "export default { name: 'T', calc() { throw new Error('boom'); } };",
		"throws-str.js":    "export default { name: 'T', calc() { throw 'boom'; } };",
		"undef-prop.js":    "export default { name: 'T', calc(bars) { return { value: bars.map((b) => b.nope.x) }; } };",
		"bad-inputs.js":    "export default { name: '', inputs: [{ key: 'length', type: 'int', default: 2.5 }, { key: 'src', type: 'source', default: 'close' }], outputs: [{ key: 'v', kind: 'area' }], calc: 5 };",
		"bad-markers.js":   "export default { name: 'M', calc: (bars) => ({ value: bars.map((b) => b.close), markers: [{ time: bars[0].time, position: 'top', shape: 'arrowUp' }] }) };",
		"named-only.js":    "export const name = 'x'; export function calc() { return {}; }",
		"this-helper.js":   "export default { name: 'H', k: 3, mult(v) { return v * this.k; }, calc(bars) { return { value: bars.map((b) => this.mult(b.close)) }; } };",
		"not-object.js":    "export default 42;",
		"bad-return.js":    "export default { name: 'R', calc: () => 7 };",
		"unknown-ind.js":   "export default { name: 'U', calc: (bars, p, ta) => ta.compute('nope', bars) };",
		"bar-colors.js":    "export default { name: 'C', calc: (bars) => ({ value: bars.map((b) => b.close), barColors: bars.slice(1).map(() => '#fff') }) };",
		"levels.js":        "export default { name: 'L', levels: ['70'], calc: (bars) => ({ value: bars.map((b) => b.close) }) };",
		"too-long.js":      "export default { name: '" + strings.Repeat("x", 81) + "', calc: (bars) => ({ value: bars.map((b) => b.close) }) };",
		"bad-overlay.js":   "export default { name: 'O', overlay: 'yes', calc: (bars) => ({ value: bars.map((b) => b.close) }) };",
		"select.js":        "export default { name: 'S', inputs: [{ key: 'ma', type: 'select', options: ['SMA'], default: 'EMA' }], calc: (bars) => ({ value: bars.map((b) => b.close) }) };",
		"dup-output.js":    "export default { name: 'D', outputs: [{ key: 'a' }, { key: 'a' }], calc: (b) => ({ a: b.map(() => 1) }) };",
		"type-error.js":    "export default { name: 'E', calc(bars) { return { value: bars.map((b) => b.close.toFixed()) }; }, };",
		"null-calc.js":     "export default { name: 'N', calc: null };",
		"top-level.js":     "throw new Error('nope at load');\nexport default {};",
		"recursion.js":     "function f(n) { return f(n + 1) + 1; }\nexport default { name: 'R', calc: () => f(0) };",
		"string-values.js": "export default { name: 'S', calc: (bars) => ({ value: bars.map((b) => String(b.close)) }) };",
	}
	var cases []nodeCase
	var names []string
	for name, code := range srcs {
		f := filepath.Join(dir, name)
		os.WriteFile(f, []byte(code), 0o644)
		names = append(names, name)
	}
	sort.Strings(names)
	for _, n := range names {
		cases = append(cases, nodeCase{filepath.Join(dir, n), "trial", map[string]any{}})
	}
	out, ok := runNode(t, map[string][]series.Candle{"trial": ta.TrialBars(300)}, cases, nil)
	if !ok {
		t.Skip("node or quant-terminal is not here")
	}
	for i, c := range cases {
		name := filepath.Base(c.File)
		_, err := Register(c.File, "custom:"+strings.TrimSuffix(name, ".js"))
		ta.Unregister("custom:" + strings.TrimSuffix(name, ".js"))
		nodeErr, refused := out.Results[i]["loadError"].(string)
		switch {
		case refused && err == nil:
			t.Errorf("%s: node refused it (%q), Go loaded it", name, nodeErr)
		case !refused && err != nil:
			t.Errorf("%s: node loaded it, Go refused it: %v", name, err)
		case refused && name == "recursion.js":
			// V8 says "Maximum call stack size exceeded" too, but its trial run message is the same only
			// up to there.
			if !strings.Contains(err.Error(), "Maximum call stack size exceeded") {
				t.Errorf("%s: %v", name, err)
			}
		case refused && err.Error() != nodeErr:
			t.Errorf("%s:\n go:   %q\n node: %q", name, err.Error(), nodeErr)
		}
	}
}
