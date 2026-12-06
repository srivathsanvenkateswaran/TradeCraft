package ta

import (
	"testing"

	"tradecraft/internal/series"
)

// 50,000 bars: the most one chart loads (series.MaxBars).
var benchBars = synthBars(series.MaxBars, 1767571200, 900, 7, 0, 0)

func benchCompute(b *testing.B, id string, params map[string]any) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Compute(id, benchBars, params); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSMA(b *testing.B)        { benchCompute(b, "sma", nil) }
func BenchmarkEMA(b *testing.B)        { benchCompute(b, "ema", nil) }
func BenchmarkRSI(b *testing.B)        { benchCompute(b, "rsi", nil) }
func BenchmarkBollinger(b *testing.B)  { benchCompute(b, "bb", nil) }
func BenchmarkMACD(b *testing.B)       { benchCompute(b, "macd", nil) }
func BenchmarkDMI(b *testing.B)        { benchCompute(b, "dmi", nil) }
func BenchmarkSupertrend(b *testing.B) { benchCompute(b, "supertrend", nil) }
func BenchmarkIchimoku(b *testing.B)   { benchCompute(b, "ichimoku", nil) }
func BenchmarkDonchian200(b *testing.B) {
	benchCompute(b, "donchian", map[string]any{"length": 200})
}
func BenchmarkCCI(b *testing.B)        { benchCompute(b, "cci", nil) }
func BenchmarkConnorsRSI(b *testing.B) { benchCompute(b, "crsi", nil) }
func BenchmarkRCI(b *testing.B)        { benchCompute(b, "rci", nil) }
func BenchmarkZigZag(b *testing.B)     { benchCompute(b, "zigzag", nil) }
func BenchmarkVWAP(b *testing.B)       { benchCompute(b, "vwap", nil) }
func BenchmarkPivots(b *testing.B)     { benchCompute(b, "pivots", map[string]any{"period": "day"}) }

// BenchmarkAllBuiltins computes every built-in once with its defaults.
func BenchmarkAllBuiltins(b *testing.B) {
	defs := All()[:builtinCount]
	b.ReportAllocs()
	for b.Loop() {
		for _, d := range defs {
			if _, err := Compute(d.ID, benchBars, nil); err != nil {
				b.Fatal(err)
			}
		}
	}
}
