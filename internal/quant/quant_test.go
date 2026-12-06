package quant_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/quant"
	"tradecraft/internal/series"
)

// Ported from quant-terminal/test/quant.test.js. TestParityWithJS in internal/backtest compares
// whole reports with the JS.

var (
	fixtureOnce sync.Once
	fixture     []series.Candle
)

func btc(t testing.TB) []series.Candle {
	fixtureOnce.Do(func() {
		b, err := os.ReadFile(filepath.Join("..", "..", "quant-terminal", "test", "fixtures", "btc-1d.json"))
		if err == nil {
			json.Unmarshal(b, &fixture)
		}
	})
	if len(fixture) == 0 {
		t.Fatal("couldn't read quant-terminal/test/fixtures/btc-1d.json")
	}
	return fixture
}

func obj(t testing.TB, s string) *backtest.Object {
	t.Helper()
	v, err := backtest.Decode([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*backtest.Object)
}

func with(s *backtest.Object, kv ...any) *backtest.Object {
	c := s.Clone()
	for i := 0; i+1 < len(kv); i += 2 {
		c.Set(kv[i].(string), kv[i+1])
	}
	return c
}

func checks(t testing.TB, bars []series.Candle, s any, runs int) *quant.Checks {
	t.Helper()
	r, err := quant.QuantChecks(bars, s, quant.Options{MCRuns: runs})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNormalHelpers(t *testing.T) {
	if math.Abs(quant.NormCdf(0)-0.5) >= 1e-7 {
		t.Error("normCdf(0)")
	}
	if math.Abs(quant.NormCdf(1.96)-0.9750021) >= 1e-6 {
		t.Error("normCdf(1.96)")
	}
	if math.Abs(quant.NormInv(0.975)-1.959964) >= 1e-6 {
		t.Error("normInv(0.975)")
	}
	for _, p := range []float64{0.001, 0.2, 0.5, 0.8, 0.999} {
		if math.Abs(quant.NormCdf(quant.NormInv(p))-p) >= 1e-6 {
			t.Errorf("normCdf(normInv(%v))", p)
		}
	}
	// The JS values, to the bit.
	for _, c := range []struct{ got, want float64 }{
		{quant.NormInv(0.01), -2.326347874388028}, {quant.NormInv(0.5), 0}, {quant.NormInv(0.99), 2.326347874388028},
		{quant.NormCdf(-1.3), 0.09680055242003593},
	} {
		if c.got != c.want {
			t.Errorf("got %v, JS gives %v", c.got, c.want)
		}
	}
	if !math.IsInf(quant.NormInv(0), -1) || !math.IsInf(quant.NormInv(1), 1) {
		t.Error("normInv at 0 and 1")
	}
}

// seeded is the JS tests' Park-Miller generator, centred on zero.
func seeded(s int64) func() float64 {
	return func() float64 {
		s = (s * 16807) % 2147483647
		return float64(s)/2147483647 - 0.5
	}
}

func TestPSR(t *testing.T) {
	steady := make([]float64, 500)
	for i := range steady {
		steady[i] = 0.002 + 0.001*math.Sin(float64(i))
	}
	if p, ok := quant.PSR(steady, 0); !ok || p <= 0.999 {
		t.Errorf("a strong steady series: %v", p)
	}
	r := seeded(42)
	noise := make([]float64, 2000)
	for i := range noise {
		noise[i] = r() * 0.02
	}
	if p, ok := quant.PSR(noise, 0); !ok || p <= 0.05 || p >= 0.95 {
		t.Errorf("noise PSR %v", p)
	}
	if _, ok := quant.PSR(steady[:9], 0); ok {
		t.Error("PSR needs 10 values")
	}
}

func TestExpectedMaxSharpeGrowsWithTrials(t *testing.T) {
	if !(quant.ExpectedMaxSharpe(100, 0.01) > quant.ExpectedMaxSharpe(10, 0.01)) {
		t.Error("more trials, higher expected best")
	}
	if quant.ExpectedMaxSharpe(1, 0.01) != 0 {
		t.Error("one trial")
	}
}

func TestPBO(t *testing.T) {
	const T = 400
	good := make([]float64, T)
	for i := range good {
		good[i] = 0.01 + 0.002*math.Sin(float64(i))
	}
	matrix := [][]float64{good}
	for k := 0; k < 5; k++ {
		o := make([]float64, T)
		for i := range o {
			o[i] = 0.001 * math.Sin(float64(i*(k+2)))
		}
		matrix = append(matrix, o)
	}
	if p := quant.PBO(matrix, 8); p == nil || p.PBO >= 0.1 {
		t.Errorf("a variant better everywhere is not overfit: %+v", p)
	}
	r := seeded(7)
	noise := make([][]float64, 12)
	for k := range noise {
		noise[k] = make([]float64, T)
		for i := range noise[k] {
			noise[k][i] = r()
		}
	}
	if p := quant.PBO(noise, 8); p == nil || p.PBO <= 0.2 || p.PBO >= 0.8 {
		t.Errorf("noise PBO %+v", p)
	}
	if quant.PBO([][]float64{good}, 8) != nil {
		t.Error("needs at least two variants")
	}
}

func TestMonteCarloIsReproducibleAndOrdered(t *testing.T) {
	trades := []float64{5, -2, 3, -1, 8, -4, 2, 1, -3, 6}
	a, b := quant.MonteCarlo(trades, 0, 7), quant.MonteCarlo(trades, 0, 7)
	if *a != *b {
		t.Error("not reproducible")
	}
	if !(a.P5 <= a.P50 && a.P50 <= a.P95) || a.LossProb < 0 || a.LossProb > 100 {
		t.Errorf("%+v", a)
	}
	// The JS PRNG, replicated exactly: these are the JS results.
	for _, c := range []struct {
		runs int
		seed uint32
		want string
	}{
		{2000, 7, `{"runs":2000,"p5":-5.517327485157775,"p50":14.186178406662764,"p95":40.0191968326163,"ddP50":5.910000000000005,"ddP95":12.41113600000001,"lossProb":12.55}`},
		{300, 11, `{"runs":300,"p5":-5.495107017645773,"p50":16.087008334312046,"p95":40.14747278329467,"ddP50":5.890600000000013,"ddP95":12.44562154227713,"lossProb":11.333333333333332}`},
	} {
		got, _ := jsonx.Marshal(quant.MonteCarlo(trades, c.runs, c.seed))
		if string(got) != c.want {
			t.Errorf("monteCarlo(runs %d, seed %d)\n got %s\n  js %s", c.runs, c.seed, got, c.want)
		}
	}
	if quant.MonteCarlo(trades[:4], 0, 7) != nil {
		t.Error("needs 5 trades")
	}
}

func TestQuantChecksOnARealStrategy(t *testing.T) {
	r := checks(t, btc(t), backtest.Example("EMA cross (9/21)"), 300)
	if len(r.Variants) != 25 {
		t.Errorf("%d variants: two lengths x five settings", len(r.Variants))
	}
	var keys []string
	for _, g := range r.Gates {
		keys = append(keys, g.Key)
	}
	sort.Strings(keys)
	if want := []string{"cost", "dsr", "pbo", "robust", "wf"}; !equal(keys, want) {
		t.Errorf("gates %v", keys)
	}
	if r.PBO == nil || r.PBO.PBO < 0 || r.PBO.PBO > 1 || r.PBO.Splits != 70 {
		t.Errorf("pbo %+v", r.PBO)
	}
	if r.WalkForward == nil || len(r.WalkForward.Folds) != 5 {
		t.Errorf("walk-forward %+v", r.WalkForward)
	}
	if !(float64(r.DSR) <= float64(r.PSR)+1e-12) {
		t.Errorf("deflating for 25 tries can only lower the probability: dsr %v psr %v", r.DSR, r.PSR)
	}
	if len(r.Tunables) != 2 || r.Tunables[0].Label != "Exponential Moving Average length" || !equalF(r.Tunables[0].Values, []float64{5, 7, 9, 11, 13}) {
		t.Errorf("tunables %+v", r.Tunables)
	}
}

func TestStrategyWithoutTunablesStillGetsTheChecks(t *testing.T) {
	s := obj(t, `{"indicators":{},"entryLong":[{"left":"close","op":"crossesAbove","right":30000}],"exitLong":[{"left":"close","op":"crossesBelow","right":30000}]}`)
	r := checks(t, btc(t), s, 100)
	if len(r.Variants) != 1 {
		t.Errorf("%d variants", len(r.Variants))
	}
	hasCost := false
	for _, g := range r.Gates {
		hasCost = hasCost || g.Key == "cost"
	}
	if !hasCost || r.PBO != nil {
		t.Errorf("gates %+v, pbo %+v", r.Gates, r.PBO)
	}
	b, _ := jsonx.Marshal(r.Variants)
	if string(b) == "" || !regexp.MustCompile(`^\[\{"values":\[\],"isBase":true,`).Match(b) {
		t.Errorf("variants %s", b)
	}
}

func TestMonteCarloScalesByPositionSizeAndCostStressAddsSlippage(t *testing.T) {
	bars := btc(t)
	strat := with(backtest.Example("EMA cross (9/21)"), "slippagePct", 0.0)
	full := checks(t, bars, with(strat, "positionPct", 100.0), 300)
	part := checks(t, bars, with(strat, "positionPct", 20.0), 300)
	if !(math.Abs(float64(part.MonteCarlo.DdP50)) < math.Abs(float64(full.MonteCarlo.DdP50))*0.4) {
		t.Errorf("20%% sizing gives a much smaller drawdown: %v vs %v", part.MonteCarlo.DdP50, full.MonteCarlo.DdP50)
	}
	noCost := checks(t, bars, with(strat, "feePct", 0.0), 100)
	if !(noCost.CostStress < noCost.Base.NetPct) {
		t.Error("stress still costs something with zero fees and slippage")
	}
	for _, g := range noCost.Gates {
		if g.Key == "cost" && !regexp.MustCompile(`0\.05% slippage`).MatchString(g.Value) {
			t.Errorf("cost gate %q", g.Value)
		}
	}
}

func TestStringSettingsAreNeverTheBase(t *testing.T) {
	// JS compares a varied value (a number) to the base with ===, so a length given as "9" never
	// matches: every variant is a neighbour, and the base string is reported as given.
	s := obj(t, `{"indicators":{"fast":{"id":"ema","params":{"length":"9"}},"slow":{"id":"ema","params":{"length":21}}},"entryLong":[{"left":"fast","op":"crossesAbove","right":"slow"}],"exitLong":[{"left":"fast","op":"crossesBelow","right":"slow"}]}`)
	r := checks(t, btc(t), s, 100)
	for _, v := range r.Variants {
		if v.IsBase {
			t.Fatalf("variant %v is the base", v.Values)
		}
	}
	if r.Tunables[0].Base != "9" {
		t.Errorf("base %#v", r.Tunables[0].Base)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalF(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
