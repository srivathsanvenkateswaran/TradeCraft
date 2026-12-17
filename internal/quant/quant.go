// Package quant is a Go port of quant-terminal/public/lib/quant.js: checks on a strategy tester
// result that ask whether the backtest is real, or luck and overfitting.
//
//   - walk-forward: pick the best settings on the past only, then score them on the next stretch
//   - probability of backtest overfitting (PBO) by combinatorially symmetric cross-validation
//   - probabilistic and deflated Sharpe ratio (Bailey & Lopez de Prado)
//   - cost stress: double the commission (at least 0.1%) and triple the slippage (at least 0.05% a side)
//   - Monte Carlo: reshuffle the trades thousands of times (seeded, same PRNG as the JS)
//   - parameter robustness: do nearby settings hold up, or is it one lucky number?
//
// Products that feed an addition are written float64(a*b) so they aren't fused into an FMA, which
// keeps results equal to the JS. Pow (skew and kurtosis) can differ from V8's by an ulp.
package quant

import (
	"context"
	"errors"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"tradecraft/internal/backtest"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// ---------- maths ----------

// NormCdf is the standard normal CDF (Abramowitz & Stegun 7.1.26 on erf, about 1e-7).
func NormCdf(x float64) float64 {
	t := 1 / (1 + (0.3275911*math.Abs(x))/math.Sqrt2)
	p := float64(1.061405429*t) - 1.453152027
	p = float64(p*t) + 1.421413741
	p = float64(p*t) - 0.284496736
	p = float64(p*t) + 0.254829592
	y := 1 - float64(p*t*jsExp(-(x*x)/2))
	if x >= 0 {
		return (1 + y) / 2
	}
	return (1 - y) / 2
}

var (
	invA = [6]float64{-39.69683028665376, 220.9460984245205, -275.9285104469687, 138.357751867269, -30.66479806614716, 2.506628277459239}
	invB = [5]float64{-54.47609879822406, 161.5858368580409, -155.6989798598866, 66.80131188771972, -13.28068155288572}
	invC = [6]float64{-0.007784894002430293, -0.3223964580411365, -2.400758277161838, -2.549732539343734, 4.374664141464968, 2.938163982698783}
	invD = [4]float64{0.007784695709041462, 0.3224671290700398, 2.445134137142996, 3.754408661907416}
)

// horner evaluates ((c0*q + c1)*q + c2)... without fusing.
func horner(q float64, c ...float64) float64 {
	v := c[0]
	for _, k := range c[1:] {
		v = float64(v*q) + k
	}
	return v
}

// NormInv is the inverse normal CDF (Acklam's rational approximation, about 1e-9).
func NormInv(p float64) float64 {
	if p <= 0 {
		return math.Inf(-1)
	}
	if p >= 1 {
		return math.Inf(1)
	}
	lo := 0.02425 // a variable, so 1 - lo rounds like JS instead of being folded exactly
	hi := 1 - lo
	c, d := invC[:], invD[:]
	if p < lo {
		q := math.Sqrt(-2 * jsLog(p))
		return horner(q, c...) / (float64(horner(q, d...)*q) + 1)
	}
	if p > hi {
		q := math.Sqrt(-2 * jsLog(1-p))
		return -horner(q, c...) / (float64(horner(q, d...)*q) + 1)
	}
	q := p - 0.5
	r := q * q
	return (horner(r, invA[:]...) * q) / (float64(horner(r, invB[:]...)*r) + 1)
}

// Moments are a sample's mean, standard deviation (population), skew and kurtosis.
type Moments struct{ Mean, SD, Skew, Kurt float64 }

// MomentsOf computes the moments of r.
func MomentsOf(r []float64) Moments {
	n := float64(len(r))
	sum := 0.0
	for _, x := range r {
		sum += x
	}
	mean := sum / n
	var m2, m3, m4 float64
	for _, x := range r {
		d := x - mean
		m2 += float64(d * d)
		m3 += float64(d * d * d)
		m4 += float64(d * d * d * d)
	}
	m2 /= n
	m3 /= n
	m4 /= n
	sd := math.Sqrt(m2)
	m := Moments{Mean: mean, SD: sd, Skew: 0, Kurt: 3}
	if sd > 0 {
		m.Skew = m3 / math.Pow(sd, 3)
		m.Kurt = m4 / math.Pow(sd, 4)
	}
	return m
}

// Sharpe is the per-period Sharpe ratio; ok is false (JS null) for fewer than 2 values or no spread.
func Sharpe(r []float64) (float64, bool) {
	return sharpeOfParts(r)
}

// sharpeOfParts is Sharpe of the parts joined end to end, summed in the same order MomentsOf would
// sum the joined slice, without joining them.
func sharpeOfParts(parts ...[]float64) (float64, bool) {
	n, sum := 0, 0.0
	for _, p := range parts {
		n += len(p)
		for _, x := range p {
			sum += x
		}
	}
	if n < 2 {
		return 0, false
	}
	mean := sum / float64(n)
	m2 := 0.0
	for _, p := range parts {
		for _, x := range p {
			d := x - mean
			m2 += float64(d * d)
		}
	}
	sd := math.Sqrt(m2 / float64(n))
	if sd > 0 {
		return mean / sd, true
	}
	return 0, false
}

// sharpeOr is sharpe(r) ?? def.
func sharpeOr(r []float64, def float64) float64 {
	if s, ok := Sharpe(r); ok {
		return s
	}
	return def
}

// PSR is the probability the true per-period Sharpe beats benchmark, given the sample's skew and
// kurtosis; ok is false (JS null) for fewer than 10 values or no spread.
func PSR(r []float64, benchmark float64) (float64, bool) {
	if len(r) < 10 {
		return 0, false
	}
	m := MomentsOf(r)
	if !(m.SD > 0) {
		return 0, false
	}
	sr := m.Mean / m.SD
	denom := math.Sqrt(math.Max(1e-12, 1-float64(m.Skew*sr)+float64(((m.Kurt-1)/4)*sr*sr)))
	return NormCdf(((sr - benchmark) * math.Sqrt(float64(len(r)-1))) / denom), true
}

// ExpectedMaxSharpe is the best Sharpe expected from n tries of pure noise with this variance of Sharpes.
func ExpectedMaxSharpe(n, variance float64) float64 {
	if n < 2 || !(variance > 0) {
		return 0
	}
	g := 0.5772156649015329 // a variable, so 1 - g rounds like JS
	return math.Sqrt(variance) * (float64((1-g)*NormInv(1-1/n)) + float64(g*NormInv(1-1/(n*math.E))))
}

// PBOResult is the probability of backtest overfitting and how many splits it came from.
type PBOResult struct {
	PBO    jsonx.F `json:"pbo"`
	Splits int     `json:"splits"`
}

// indexOfMax is arr.indexOf(Math.max(...arr)): -1 when arr is empty or holds NaN.
func indexOfMax(arr []float64) int {
	best := -1
	for i, v := range arr {
		if math.IsNaN(v) {
			return -1
		}
		if best < 0 || v > arr[best] {
			best = i
		}
	}
	return best
}

// PBO splits the history into blocks (8 when 0), tries every half/half split, picks the best variant
// on one half and sees where it ranks on the other. nil (JS null) for fewer than 2 variants or too
// little history.
func PBO(matrix [][]float64, blocks int) *PBOResult {
	if blocks == 0 {
		blocks = 8
	}
	V, T := len(matrix), 0
	if V > 0 {
		T = len(matrix[0])
	}
	if V < 2 || T < blocks*5 {
		return nil
	}
	size := T / blocks
	parts := make([][]float64, blocks/2)
	sharpeOf := func(r []float64, ids []int) float64 {
		parts = parts[:0]
		for _, b := range ids {
			parts = append(parts, r[min(b*size, len(r)):min((b+1)*size, len(r))])
		}
		if s, ok := sharpeOfParts(parts...); ok {
			return s
		}
		return math.Inf(-1)
	}
	var combos [][]int
	var pick func(start int, chosen []int)
	pick = func(start int, chosen []int) {
		if len(chosen) == blocks/2 {
			combos = append(combos, append([]int(nil), chosen...))
			return
		}
		for b := start; b < blocks; b++ {
			pick(b+1, append(chosen, b))
		}
	}
	pick(0, nil)
	below, counted := 0, 0
	isS, oosS := make([]float64, V), make([]float64, V)
	for _, is := range combos {
		in := make([]bool, blocks)
		for _, b := range is {
			in[b] = true
		}
		var oos []int
		for b := 0; b < blocks; b++ {
			if !in[b] {
				oos = append(oos, b)
			}
		}
		for k, r := range matrix {
			isS[k] = sharpeOf(r, is)
			oosS[k] = sharpeOf(r, oos)
		}
		best := indexOfMax(isS)
		rank := 1 // 1 = worst
		if best >= 0 {
			for _, s := range oosS {
				if s < oosS[best] {
					rank++
				}
			}
		}
		w := float64(rank) / float64(V+1)
		counted++
		if jsLog(w/(1-w)) <= 0 {
			below++
		}
	}
	return &PBOResult{PBO: jsonx.F(float64(below) / float64(counted)), Splits: counted}
}

// mulberry32, the JS rng(seed), so the same strategy always shows the same Monte Carlo.
func rng(seed uint32) func() float64 {
	a := seed
	return func() float64 {
		a += 0x6d2b79f5
		t := a
		t = (t ^ (t >> 15)) * (t | 1)
		t ^= t + (t^(t>>7))*(t|61)
		return float64(t^(t>>14)) / 4294967296
	}
}

// MonteCarloResult is the spread of outcomes over reshuffled trades, all in percent.
type MonteCarloResult struct {
	Runs     int     `json:"runs"`
	P5       jsonx.F `json:"p5"`
	P50      jsonx.F `json:"p50"`
	P95      jsonx.F `json:"p95"`
	DdP50    jsonx.F `json:"ddP50"`
	DdP95    jsonx.F `json:"ddP95"`
	LossProb jsonx.F `json:"lossProb"`
}

// MonteCarlo resamples the trades (percent returns) with replacement runs times (2000 when 0), seeded
// (the JS default seed is 7). nil (JS null) for fewer than 5 trades.
func MonteCarlo(tradePcts []float64, runs int, seed uint32) *MonteCarloResult {
	if len(tradePcts) < 5 {
		return nil
	}
	if runs == 0 {
		runs = 2000
	}
	rand := rng(seed)
	finals, dds := make([]float64, runs), make([]float64, runs)
	n := float64(len(tradePcts))
	for k := 0; k < runs; k++ {
		eq, peak, dd := 1.0, 1.0, 0.0
		for range tradePcts {
			eq = float64(eq * (1 + tradePcts[int(math.Floor(rand()*n))]/100))
			peak = math.Max(peak, eq)
			dd = math.Max(dd, (peak-eq)/peak)
		}
		finals[k] = (eq - 1) * 100
		dds[k] = dd * 100
	}
	q := func(arr []float64, p float64) float64 {
		s := append([]float64(nil), arr...)
		sort.Float64s(s)
		return s[min(len(s)-1, int(math.Floor(p*float64(len(s)))))]
	}
	losses := 0
	for _, x := range finals {
		if x < 0 {
			losses++
		}
	}
	return &MonteCarloResult{
		Runs: runs, P5: jsonx.F(q(finals, 0.05)), P50: jsonx.F(q(finals, 0.5)), P95: jsonx.F(q(finals, 0.95)),
		DdP50: jsonx.F(q(dds, 0.5)), DdP95: jsonx.F(q(dds, 0.95)),
		LossProb: jsonx.F((float64(losses) / float64(runs)) * 100),
	}
}

// ---------- the checks ----------

func perBar(equity []backtest.Point) []float64 {
	if len(equity) < 2 {
		return []float64{}
	}
	out := make([]float64, len(equity)-1)
	for i := range out {
		out[i] = equity[i+1].Value/equity[i].Value - 1
	}
	return out
}

func periodsPerYear(bars []series.Candle) float64 {
	if len(bars) > 1 {
		return (365 * 86400 * float64(len(bars)-1)) / float64(bars[len(bars)-1].Time-bars[0].Time)
	}
	return 252
}

// tunable is one whole-number setting the checks vary.
type tunable struct {
	key, param, label string
	base              any // as given: a numeric string stays a string, as in JS
}

var parenSuffix = regexp.MustCompile(` \(.*\)$`)

var errNullSpec = errors.New("Cannot read properties of null (reading 'id')")

// tunables finds up to two whole-number settings to vary (indicator lengths and the like), in the
// order the indicators were written.
func tunables(strategy any) ([]tunable, error) {
	var out []tunable
	inds := backtest.Prop(strategy, "indicators")
	if !backtest.Truthy(inds) {
		return nil, nil
	}
	var keys []string
	switch x := inds.(type) {
	case *backtest.Object:
		keys = x.Keys()
	case map[string]any:
		keys = backtest.ToObject(x).Keys()
	}
	for _, key := range keys {
		spec := backtest.Prop(inds, key)
		if spec == nil {
			return nil, errNullSpec
		}
		def, ok := ta.Get(backtest.String(backtest.Prop(spec, "id")))
		if !ok {
			continue
		}
		params := backtest.Prop(spec, "params")
		defaults := ta.Defaults(def.ID)
		for _, in := range def.Inputs {
			if in.Type != "int" {
				continue
			}
			var v any = backtest.Undefined
			if d, ok := defaults[in.Key]; ok {
				v = d
			}
			if backtest.Truthy(params) && backtest.IsObject(params) {
				if pv := backtest.Prop(params, in.Key); pv != backtest.Undefined {
					v = pv
				}
			}
			if !(backtest.Num(v) >= 2) {
				continue
			}
			out = append(out, tunable{
				key: key, param: in.Key, base: v,
				label: parenSuffix.ReplaceAllString(def.Name, "") + " " + strings.ToLower(in.Label),
			})
			if len(out) == 2 {
				return out, nil
			}
		}
	}
	return out, nil
}

type setting struct {
	tunable
	value float64
}

// withParams is a copy of the strategy with these settings in its indicators' params.
func withParams(strategy any, settings []setting) *backtest.Object {
	s := backtest.ToObject(strategy)
	inds, _ := s.Get("indicators")
	for _, st := range settings {
		spec, _ := backtest.Prop(inds, st.key).(*backtest.Object)
		if spec == nil {
			continue
		}
		p := &backtest.Object{}
		if old := backtest.Prop(spec, "params"); backtest.Truthy(old) {
			if o, ok := old.(*backtest.Object); ok {
				p = o.Clone()
			}
		}
		p.Set(st.param, st.value)
		spec.Set("params", p)
	}
	return s
}

// Variant is one combination of settings tried.
type Variant struct {
	Values  []float64 `json:"values"`
	IsBase  bool      `json:"isBase"`
	Sharpe  jsonx.F   `json:"sharpe"` // annualised; null without spread
	NetPct  jsonx.F   `json:"netPct"`
	Trades  int       `json:"trades"`
	returns []float64
	sharpe  float64
	hasSR   bool
}

// Tunable is a setting the checks varied.
type Tunable struct {
	Label  string    `json:"label"`
	Base   any       `json:"base"`
	Values []float64 `json:"values"`
}

// Fold is one walk-forward test window.
type Fold struct {
	From          int64     `json:"from"`
	To            int64     `json:"to"`
	Chosen        []float64 `json:"chosen"`
	TestSharpe    jsonx.F   `json:"testSharpe"`
	TestReturnPct jsonx.F   `json:"testReturnPct"`
}

// WalkForward is the anchored walk-forward result.
type WalkForward struct {
	Folds         []Fold  `json:"folds"`
	OOSSharpe     jsonx.F `json:"oosSharpe"`
	ISSharpe      jsonx.F `json:"isSharpe"`
	Efficiency    jsonx.F `json:"efficiency"`
	PositiveFolds int     `json:"positiveFolds"`
}

// RobustParam is one varied setting in the robustness report.
type RobustParam struct {
	Label  string    `json:"label"`
	Values []float64 `json:"values"`
	Base   any       `json:"base"`
}

// Robustness is the share of neighbouring settings that keep at least half the base Sharpe.
type Robustness struct {
	Share  jsonx.F       `json:"share"`
	Params []RobustParam `json:"params"`
}

// Gate is one pass/fail check.
type Gate struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
	Pass  bool   `json:"pass"`
}

// Base is the strategy as given.
type Base struct {
	Sharpe jsonx.F `json:"sharpe"`
	NetPct jsonx.F `json:"netPct"`
	Trades int     `json:"trades"`
}

// Checks is the quantChecks report.
type Checks struct {
	Base        Base              `json:"base"`
	Variants    []Variant         `json:"variants"`
	Tunables    []Tunable         `json:"tunables"`
	WalkForward *WalkForward      `json:"walkForward"`
	PBO         *PBOResult        `json:"pbo"`
	PSR         jsonx.F           `json:"psr"`
	DSR         jsonx.F           `json:"dsr"`
	SR0         jsonx.F           `json:"sr0"`
	Trials      int               `json:"trials"`
	CostStress  jsonx.F           `json:"costStress"`
	Robustness  *Robustness       `json:"robustness"`
	MonteCarlo  *MonteCarloResult `json:"monteCarlo"`
	Gates       []Gate            `json:"gates"`
	Passed      int               `json:"passed"`
}

// Options are QuantChecks' extras.
type Options struct {
	MCRuns  int             // Monte Carlo runs; 2000 when 0
	SubBars []series.Candle // lower-timeframe bars for the magnifier
	Symbol  string          // whose bars they are, for the indicators that begin with its trading days
	Tf      string          // the bars' interval, "1D" for one, for the indicators that go by it
	Ctx     context.Context // ends the checks early, with its error; nil never does
	// Compute is backtest.Options.Compute: asked for the indicators the registry doesn't have.
	Compute backtest.ComputeFunc
}

func nullable(v float64, ok bool) jsonx.F {
	if !ok {
		return jsonx.F(math.NaN())
	}
	return jsonx.F(v)
}

// QuantChecks runs the checks on a strategy over bars. Each variant's returns come from one full
// backtest: signals only use past bars, so slicing them is look-ahead free.
func QuantChecks(bars []series.Candle, strategy any, opt Options) (*Checks, error) {
	if opt.MCRuns == 0 {
		opt.MCRuns = 2000
	}
	bo := backtest.Options{SubBars: opt.SubBars, Symbol: opt.Symbol, Tf: opt.Tf, Ctx: opt.Ctx, Compute: opt.Compute}
	ppy := periodsPerYear(bars)
	ann := math.Sqrt(ppy)
	base, err := backtest.Backtest(bars, strategy, bo)
	if err != nil {
		return nil, err
	}
	baseR := perBar(base.Equity)
	tun, err := tunables(strategy)
	if err != nil {
		return nil, err
	}
	mult := []float64{0.6, 0.8, 1, 1.2, 1.4}
	axes := make([][]float64, len(tun))
	for k, t := range tun {
		b := backtest.Num(t.base)
		var vals []float64
		for _, m := range mult {
			v := math.Max(2, backtest.MathRound(float64(b*m)))
			dup := false
			for _, x := range vals {
				if x == v || math.IsNaN(x) && math.IsNaN(v) {
					dup = true
				}
			}
			if !dup {
				vals = append(vals, v)
			}
		}
		axes[k] = vals
	}
	var grid [][]float64
	switch len(tun) {
	case 0:
		grid = [][]float64{{}}
	case 1:
		for _, v := range axes[0] {
			grid = append(grid, []float64{v})
		}
	default:
		for _, a := range axes[0] {
			for _, b := range axes[1] {
				grid = append(grid, []float64{a, b})
			}
		}
	}
	variants := make([]Variant, 0, len(grid))
	for _, vals := range grid {
		settings := make([]setting, len(tun))
		isBase := true
		for k, t := range tun {
			settings[k] = setting{t, vals[k]}
			if !backtest.StrictEqual(vals[k], t.base) {
				isBase = false
			}
		}
		r := base
		if !isBase {
			if r, err = backtest.Backtest(bars, withParams(strategy, settings), bo); err != nil {
				return nil, err
			}
		}
		ret := perBar(r.Equity)
		sr, ok := Sharpe(ret)
		variants = append(variants, Variant{
			Values: vals, IsBase: isBase, returns: ret, sharpe: sr, hasSR: ok,
			NetPct: r.Stats.NetProfitPct, Trades: r.Stats.TotalTrades,
		})
	}
	matrix := make([][]float64, len(variants))
	for k, v := range variants {
		matrix[k] = v.returns
	}
	gates := []Gate{}

	// walk-forward: anchored, 5 test windows after the first 30% of history
	var wf *WalkForward
	if len(variants) > 1 && len(baseR) > 100 {
		T := len(baseR)
		start := int(math.Floor(float64(T) * 0.3))
		const folds = 5
		size := (T - start) / folds
		var oos []float64
		isChosen := make([]float64, 0, folds)
		rows := make([]Fold, 0, folds)
		trainS := make([]float64, len(matrix))
		for k := 0; k < folds; k++ {
			s := start + k*size
			e := s + size
			if k == folds-1 {
				e = T
			}
			for j, r := range matrix {
				trainS[j] = sharpeOr(r[:s], math.Inf(-1))
			}
			best := indexOfMax(trainS)
			if best < 0 {
				return nil, errors.New("Cannot read properties of undefined (reading 'slice')")
			}
			test := matrix[best][s:e]
			oos = append(oos, test...)
			isChosen = append(isChosen, trainS[best])
			growth := 1.0
			for _, x := range test {
				growth = float64(growth * (1 + x))
			}
			rows = append(rows, Fold{
				From: bars[s+1].Time, To: bars[e].Time, Chosen: variants[best].Values,
				TestSharpe:    jsonx.F(sharpeOr(test, 0) * ann),
				TestReturnPct: jsonx.F((growth - 1) * 100),
			})
		}
		oosS := sharpeOr(oos, 0) * ann
		sumIS := 0.0
		for _, x := range isChosen {
			sumIS += x
		}
		isS := (sumIS / folds) * ann
		wf = &WalkForward{Folds: rows, OOSSharpe: jsonx.F(oosS), ISSharpe: jsonx.F(isS), Efficiency: jsonx.F(math.NaN())}
		if isS > 0 {
			wf.Efficiency = jsonx.F(oosS / isS)
		}
		for _, r := range rows {
			if r.TestReturnPct > 0 {
				wf.PositiveFolds++
			}
		}
		gates = append(gates, Gate{Key: "wf", Label: "Walk-forward",
			Value: backtest.ToFixed(oosS, 2) + " Sharpe on data the settings were never picked on (needs above 0)",
			Pass:  oosS > 0})
	}

	// overfitting
	var overfit *PBOResult
	if len(variants) > 2 {
		overfit = PBO(matrix, 8)
	}
	if overfit != nil {
		gates = append(gates, Gate{Key: "pbo", Label: "Overfitting (PBO)",
			Value: backtest.ToFixed(float64(overfit.PBO)*100, 1) + "% chance the best-looking settings are below average on unseen data (needs under 50%)",
			Pass:  overfit.PBO < 0.5})
	}

	// Sharpe significance
	var srs []float64
	for _, v := range variants {
		if v.hasSR {
			srs = append(srs, v.sharpe)
		}
	}
	varSr := 0.0
	if len(srs) > 1 {
		sd := MomentsOf(srs).SD
		varSr = sd * sd * (float64(len(srs)) / float64(len(srs)-1))
	}
	sr0 := ExpectedMaxSharpe(float64(max(len(srs), 1)), varSr)
	probSharpe, psrOK := PSR(baseR, 0)
	deflated, dsrOK := PSR(baseR, sr0)
	if dsrOK {
		plural := "s"
		if len(srs) == 1 {
			plural = ""
		}
		gates = append(gates, Gate{Key: "dsr", Label: "Deflated Sharpe",
			Value: backtest.ToFixed(deflated, 3) + " probability the edge is real after " + strconv.Itoa(len(srs)) + " version" + plural + " tried (needs above 0.95)",
			Pass:  deflated > 0.95})
	}

	// costs
	orDefault := func(k string, d float64) float64 {
		v := backtest.Prop(strategy, k)
		if backtest.IsNullish(v) {
			return d
		}
		return backtest.Num(v)
	}
	// Double the commission and triple the slippage, each at least a floor, so that a strategy without costs
	// (TradingView's defaults) is still stressed.
	stressFee := math.Max(orDefault("feePct", 0)*2, 0.1)
	stressSlip := math.Max(orDefault("slippagePct", 0)*3, 0.05)
	stressedStrategy := backtest.ToObject(strategy)
	if stressedStrategy == nil {
		stressedStrategy = &backtest.Object{}
	}
	stressedStrategy.Set("feePct", stressFee)
	stressedStrategy.Set("slippagePct", stressSlip)
	stressedStrategy.Set("spreadPct", orDefault("spreadPct", 0)*2)
	stressed, err := backtest.Backtest(bars, stressedStrategy, bo)
	if err != nil {
		return nil, err
	}
	net := float64(stressed.Stats.NetProfitPct)
	sign := ""
	if math.IsNaN(net) || net >= 0 { // null >= 0 is true in JS
		sign = "+"
	}
	netText := "null"
	if !math.IsNaN(net) {
		netText = backtest.NumString(net)
	}
	spreadText := ""
	if backtest.Truthy(backtest.Prop(strategy, "spreadPct")) {
		spreadText = " and double the spread"
	}
	gates = append(gates, Gate{Key: "cost", Label: "Cost stress",
		Value: sign + netText + "% with " + backtest.NumString(backtest.StrNum(backtest.ToFixed(stressFee, 3))) + "% commission and " +
			backtest.NumString(backtest.StrNum(backtest.ToFixed(stressSlip, 3))) + "% slippage a side" + spreadText + " (needs above 0)",
		Pass: net > 0})

	// robustness: share of neighbouring settings that keep at least half the base Sharpe
	var robust *Robustness
	if len(variants) > 1 {
		b := 0.0
		for _, v := range variants {
			if v.IsBase {
				if v.hasSR {
					b = v.sharpe
				}
				break
			}
		}
		ok, others := 0, 0
		for _, v := range variants {
			if v.IsBase {
				continue
			}
			others++
			if v.hasSR && b > 0 && v.sharpe >= b*0.5 {
				ok++
			}
		}
		share := (float64(ok) / float64(others)) * 100
		params := make([]RobustParam, len(tun))
		for k, t := range tun {
			params[k] = RobustParam{Label: t.label, Values: axes[k], Base: t.base}
		}
		robust = &Robustness{Share: jsonx.F(share), Params: params}
		gates = append(gates, Gate{Key: "robust", Label: "Nearby settings",
			Value: backtest.ToFixed(share, 0) + "% of nearby settings keep at least half the Sharpe (needs 60%+)",
			Pass:  share >= 60})
	}

	// a trade's % is on the money in it; the account only moves by the share positionPct put in
	sizePct := orDefault("positionPct", 100)
	pcts := make([]float64, len(base.Trades))
	for k, t := range base.Trades {
		pcts[k] = (t.PnLPct * sizePct) / 100
	}
	mc := MonteCarlo(pcts, opt.MCRuns, 7)

	out := &Checks{
		Base: Base{
			Sharpe: jsonx.F(sharpeOr(baseR, 0) * ann),
			NetPct: base.Stats.NetProfitPct,
			Trades: base.Stats.TotalTrades,
		},
		Variants:    variants,
		Tunables:    make([]Tunable, len(tun)),
		WalkForward: wf,
		PBO:         overfit,
		PSR:         nullable(probSharpe, psrOK),
		DSR:         nullable(deflated, dsrOK),
		SR0:         jsonx.F(sr0 * ann),
		Trials:      len(srs),
		CostStress:  stressed.Stats.NetProfitPct,
		Robustness:  robust,
		MonteCarlo:  mc,
		Gates:       gates,
	}
	for k := range out.Variants {
		v := &out.Variants[k]
		v.Sharpe = nullable(v.sharpe*ann, v.hasSR)
		if v.Values == nil {
			v.Values = []float64{}
		}
	}
	for k, t := range tun {
		out.Tunables[k] = Tunable{Label: t.label, Base: t.base, Values: axes[k]}
	}
	for _, g := range gates {
		if g.Pass {
			out.Passed++
		}
	}
	return out, nil
}
