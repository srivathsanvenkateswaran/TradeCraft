package customjs

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// The repo root, quant-terminal (the Node reference app) and its test fixture, from this package.
var (
	repoRoot = filepath.Join("..", "..")
	refDir   = filepath.Join(repoRoot, "quant-terminal")
)

var (
	fixtureOnce sync.Once
	fixture     []series.Candle
)

// btc is the 1000 daily BTC bars the JS tests use (quant-terminal/test/fixtures/btc-1d.json).
func btc(t testing.TB) []series.Candle {
	fixtureOnce.Do(func() {
		b, err := os.ReadFile(filepath.Join(refDir, "test", "fixtures", "btc-1d.json"))
		if err != nil {
			return
		}
		json.Unmarshal(b, &fixture)
	})
	if len(fixture) == 0 {
		t.Fatal("couldn't read quant-terminal/test/fixtures/btc-1d.json")
	}
	return fixture
}

// synth is n made-up bars with a trend and waves, deterministic.
func synth(n int) []series.Candle {
	out := make([]series.Candle, n)
	seed := uint64(7)
	rnd := func() float64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return float64(seed>>11) / (1 << 53)
	}
	price := 100.0
	for i := range out {
		open := price
		price = math.Max(1, price*(1+(rnd()-0.5)*0.03+0.0001*math.Sin(float64(i)/50)))
		high := math.Max(open, price) * (1 + rnd()*0.01)
		low := math.Min(open, price) * (1 - rnd()*0.01)
		out[i] = series.Candle{Time: 1600000000 + int64(i)*3600, Open: open, High: high, Low: low, Close: price, Volume: math.Round(1000 + rnd()*9000)}
	}
	return out
}

// register loads a file as id for the test, unregistering it afterwards.
func register(t testing.TB, path, id string) ta.Def {
	t.Helper()
	d, err := Register(path, id)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	t.Cleanup(func() { ta.Unregister(id) })
	return d
}

// registerCode registers JS source as id.
func registerCode(t testing.TB, id, code string) ta.Def {
	t.Helper()
	spec, err := LoadSource(filepath.Join(t.TempDir(), strings.TrimPrefix(id, "custom:")+".js"), id, code)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	d, err := ta.RegisterSpec(spec)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	t.Cleanup(func() { ta.Unregister(id) })
	return d
}

// problems loads JS source and returns ta.Problems for it (the format check with the trial run).
func problems(t testing.TB, code string) []string {
	t.Helper()
	spec, err := LoadSource(filepath.Join(t.TempDir(), "x.js"), "custom:x", code)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return ta.Problems(spec, true)
}

func compute(t testing.TB, id string, bars []series.Candle, params map[string]any) *ta.Result {
	t.Helper()
	r, err := ta.Compute(id, bars, params)
	if err != nil {
		t.Fatalf("compute %s: %v", id, err)
	}
	return r
}

// sameSeries reports where two series differ: NaN equals NaN, numbers to 1e-9 relative.
func sameSeries(a, b []float64) (int, bool) {
	if len(a) != len(b) {
		return -1, false
	}
	for i := range a {
		x, y := a[i], b[i]
		if math.IsNaN(x) || math.IsNaN(y) {
			if math.IsNaN(x) != math.IsNaN(y) {
				return i, false
			}
			continue
		}
		if math.IsInf(x, 0) || math.IsInf(y, 0) {
			if x != y {
				return i, false
			}
			continue
		}
		if math.Abs(x-y) > 1e-9*math.Max(1, math.Abs(y)) {
			return i, false
		}
	}
	return 0, true
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol*math.Max(1, math.Abs(b)) }

func closes(bars []series.Candle) []float64 { return ta.Source(bars, "close") }
