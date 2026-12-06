package quant_test

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tradecraft/internal/quant"
)

// TestMathParityWithJS checks the fdlibm log and exp against node's Math.log and Math.exp over
// spread-out, tiny, huge and special inputs, and NormCdf/NormInv against the JS quant.js. exp and
// normCdf must match to the bit; log, and normInv built on it, may be one ulp off on up to 1 in
// 2,000 inputs (see fdlibm.go). Skipped when node isn't installed.
func TestMathParityWithJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	lib, _ := filepath.Abs(filepath.Join("..", "..", "quant-terminal", "public", "lib", "quant.js"))
	if _, err := os.Stat(lib); err != nil {
		t.Skip("quant-terminal is not here")
	}
	var xs []float64
	seed := uint64(1)
	next := func() float64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return float64(seed>>11) / (1 << 53)
	}
	for i := 0; i < 4000; i++ {
		xs = append(xs, next()*2, next()*50-25, math.Pow(10, next()*600-300), next()*1500-750)
	}
	xs = append(xs, 0, 1, -1, 0.5, 2, 1e-310, 5e-324, 709.78, 709.79, -745.2, 0.01, 0.010000000000000009, 1+1e-9, 1-1e-9, math.MaxFloat64)
	var ps []float64
	for i := 0; i < 3000; i++ {
		ps = append(ps, next(), next()*0.05, 1-next()*0.05)
	}
	in, _ := json.Marshal(map[string]any{"xs": xs, "ps": ps})
	dir := t.TempDir()
	inFile, script := filepath.Join(dir, "in.json"), filepath.Join(dir, "math.mjs")
	os.WriteFile(inFile, in, 0o644)
	os.WriteFile(script, []byte(`
import { readFileSync } from "node:fs";
const Q = await import(process.argv[2]);
const { xs, ps } = JSON.parse(readFileSync(process.argv[3], "utf8"));
const enc = (v) => (Number.isFinite(v) ? v : String(v));
console.log(JSON.stringify({
  log: xs.map((x) => enc(Math.log(x))), exp: xs.map((x) => enc(Math.exp(x))),
  inv: ps.map((p) => enc(Q.normInv(p))), cdf: xs.map((x) => enc(Q.normCdf(x))),
}));
`), 0o644)
	out, err := exec.Command(node, script, "file://"+lib, inFile).Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var js map[string][]any
	if err := json.Unmarshal(out, &js); err != nil {
		t.Fatal(err)
	}
	num := func(v any) float64 {
		switch x := v.(type) {
		case float64:
			return x
		case string:
			switch x {
			case "Infinity":
				return math.Inf(1)
			case "-Infinity":
				return math.Inf(-1)
			}
		}
		return math.NaN()
	}
	same := func(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }
	ulps := func(a, b float64) uint64 {
		x, y := math.Float64bits(a), math.Float64bits(b)
		if x > y {
			return x - y
		}
		return y - x
	}
	check := func(name string, ins []float64, f func(float64) float64, allowed int) {
		off := 0
		for i, x := range ins {
			got, want := f(x), num(js[name][i])
			if same(got, want) {
				continue
			}
			if ulps(got, want) > 1 || math.Signbit(got) != math.Signbit(want) {
				t.Errorf("%s(%v) = %v, JS gives %v", name, x, got, want)
			}
			off++
		}
		if off > allowed {
			t.Errorf("%s: %d of %d are an ulp off (at most %d may be)", name, off, len(ins), allowed)
		}
		t.Logf("%s: %d of %d match to the bit", name, len(ins)-off, len(ins))
	}
	exact := 0
	if runtime.GOARCH != "arm64" {
		exact = len(xs) / 2000 // the contraction model is checked on arm64
	}
	check("log", xs, quant.JSLog, len(xs)/2000)
	check("exp", xs, quant.JSExp, exact)
	check("inv", ps, quant.NormInv, len(ps)/2000)
	check("cdf", xs, quant.NormCdf, exact)
}
