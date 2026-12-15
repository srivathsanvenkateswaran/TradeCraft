package ta

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"tradecraft/internal/series"
)

// refDir is quant-terminal, the Node reference implementation, from this package's folder.
var refDir = filepath.Join("..", "..", "quant-terminal")

var (
	fixtureOnce sync.Once
	fixture     []series.Candle
)

// btc is the 1000 generated daily bars the JS tests use (quant-terminal/test/fixtures/btc-1d.json).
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

func col(bars []series.Candle, f func(series.Candle) float64) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		out[i] = f(b)
	}
	return out
}

// near is the JS tests' near(a, b, tol): |a - b| <= tol * max(1, |b|).
func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol*math.Max(1, math.Abs(b)) }

// same is near for series with holes: nothing is the same as nothing.
func same(a, b, tol float64) bool { return math.IsNaN(a) && math.IsNaN(b) || near(a, b, tol) }

func ok(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func mustCompute(t testing.TB, id string, bars []series.Candle, params map[string]any) *Result {
	t.Helper()
	r, err := Compute(id, bars, params)
	if err != nil {
		t.Fatalf("compute %s: %v", id, err)
	}
	return r
}

// lcg is a small deterministic random source for synthetic bars.
type lcg struct{ seed uint64 }

func (r *lcg) next() float64 {
	r.seed = (r.seed*6364136223846793005 + 1442695040888963407)
	return float64(r.seed>>11) / (1 << 53)
}

// synthBars makes n random-walk bars every step seconds from start. Every zeroEvery-th bar (if > 0)
// has no volume, and every flatEvery-th (if > 0) has high == low == open == close.
func synthBars(n int, start, step int64, seed uint64, zeroEvery, flatEvery int) []series.Candle {
	r := &lcg{seed}
	out := make([]series.Candle, n)
	price := 100.0
	for i := range out {
		open := price
		price = math.Max(1, price*(1+(r.next()-0.5)*0.03))
		high := math.Max(open, price) * (1 + r.next()*0.01)
		low := math.Min(open, price) * (1 - r.next()*0.01)
		vol := math.Round(100 + r.next()*900)
		if zeroEvery > 0 && i%zeroEvery == 0 {
			vol = 0
		}
		if flatEvery > 0 && i%flatEvery == 0 {
			open, high, low = price, price, price
		}
		out[i] = series.Candle{Time: start + int64(i)*step, Open: open, High: high, Low: low, Close: price, Volume: vol}
	}
	return out
}

// hand builds bars from highs and lows only (the JS tests' hand()).
func hand(highs, lows []float64) []series.Candle {
	out := make([]series.Candle, len(highs))
	for i, h := range highs {
		out[i] = series.Candle{Time: 1700000000 + int64(i)*86400, Open: (h + lows[i]) / 2, High: h, Low: lows[i], Close: (h + lows[i]) / 2, Volume: 1}
	}
	return out
}

// closesToBars makes flat bars at the given closes, a day apart.
func closesToBars(cs []float64) []series.Candle {
	out := make([]series.Candle, len(cs))
	for i, c := range cs {
		out[i] = series.Candle{Time: 1700000000 + int64(i)*86400, Open: c, High: c, Low: c, Close: c, Volume: 1}
	}
	return out
}

// fallBars is a price that falls from ten million to 3 from one bar to the next, as one adjusted for heavy reverse
// splits does.
func fallBars() []series.Candle {
	out := synthBars(400, 1767571200, 86400, 5, 0, 0)
	for i := range out {
		k := 0.03
		if i < 150 {
			k = 1e5
		}
		b := &out[i]
		b.Open, b.High, b.Low, b.Close = b.Open*k, b.High*k, b.Low*k, b.Close*k
	}
	return out
}
