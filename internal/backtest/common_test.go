package backtest_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
)

// refDir is quant-terminal, the Node reference implementation, from this package's folder.
var refDir = filepath.Join("..", "..", "quant-terminal")

var (
	fixtureOnce sync.Once
	fixture     []series.Candle
)

// btc is the 1000 daily BTC bars the JS tests use (quant-terminal/test/fixtures/btc-1d.json).
func btc(t testing.TB) []series.Candle {
	fixtureOnce.Do(func() {
		b, err := os.ReadFile(filepath.Join(refDir, "test", "fixtures", "btc-1d.json"))
		if err == nil {
			json.Unmarshal(b, &fixture)
		}
	})
	if len(fixture) == 0 {
		t.Fatal("couldn't read quant-terminal/test/fixtures/btc-1d.json")
	}
	return fixture
}

// obj decodes a JSON object literal, keeping its key order.
func obj(t testing.TB, s string) *backtest.Object {
	t.Helper()
	v, err := backtest.Decode([]byte(s))
	if err != nil {
		t.Fatalf("bad JSON %s: %v", s, err)
	}
	o, ok := v.(*backtest.Object)
	if !ok {
		t.Fatalf("not an object: %s", s)
	}
	return o
}

// with copies a strategy and sets keys from a JSON object (the JS { ...s, ...patch }).
func with(t testing.TB, s *backtest.Object, patch string) *backtest.Object {
	t.Helper()
	c := s.Clone()
	p := obj(t, patch)
	for _, k := range p.Keys() {
		v, _ := p.Get(k)
		c.Set(k, v)
	}
	return c
}

func mustBacktest(t testing.TB, bars []series.Candle, s any, opt backtest.Options) *backtest.Result {
	t.Helper()
	r, err := backtest.Backtest(bars, s, opt)
	if err != nil {
		t.Fatalf("backtest: %v", err)
	}
	return r
}

// lcg is a small deterministic random source for synthetic bars.
type lcg struct{ seed uint64 }

func (l *lcg) next() float64 {
	l.seed = l.seed*6364136223846793005 + 1442695040888963407
	return float64(l.seed>>11) / (1 << 53)
}

// walk makes n bars of a random walk starting at start, step seconds apart.
func walk(n int, start, step int64, seed uint64, price float64) []series.Candle {
	r := &lcg{seed}
	out := make([]series.Candle, n)
	for i := range out {
		o := price
		c := o * (1 + (r.next()-0.5)*0.04)
		h := math.Max(o, c) * (1 + r.next()*0.015)
		l := math.Min(o, c) * (1 - r.next()*0.015)
		out[i] = series.Candle{Time: start + int64(i)*step, Open: round4(o), High: round4(h), Low: round4(l), Close: round4(c), Volume: round4(100 + r.next()*1000)}
		price = c
	}
	return out
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// subBarsOf splits each bar into k lower-timeframe bars on a path through its high and low,
// skipping every skip-th bar (0: none), so some bars have no sub-bars.
func subBarsOf(bars []series.Candle, k int, skip int, seed uint64) []series.Candle {
	r := &lcg{seed}
	var out []series.Candle
	for i, b := range bars {
		if skip > 0 && i%skip == skip-1 {
			continue
		}
		step := int64(86400)
		if i+1 < len(bars) {
			step = bars[i+1].Time - b.Time
		}
		// open -> first extreme -> second extreme -> close, spread over k pieces
		first, second := b.High, b.Low
		if r.next() < 0.5 {
			first, second = b.Low, b.High
		}
		pts := []float64{b.Open, first, second, b.Close}
		prev := b.Open
		for j := 0; j < k; j++ {
			f := float64(j+1) / float64(k) * 3
			seg := int(math.Min(2, math.Floor(f-1e-9)))
			w := f - float64(seg)
			p := round4(pts[seg] + (pts[seg+1]-pts[seg])*w)
			out = append(out, series.Candle{
				Time: b.Time + int64(j)*step/int64(k), Open: prev, High: math.Max(prev, p), Low: math.Min(prev, p), Close: p, Volume: 1,
			})
			prev = p
		}
	}
	return out
}
