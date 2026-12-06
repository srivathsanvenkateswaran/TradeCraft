package quant_test

import (
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/quant"
	"tradecraft/internal/series"
)

// tenYears is 3650 daily bars of a random walk from mulberry32(42), the same bars
// testdata/bench.mjs builds for timing the JS:
//
//	node internal/quant/testdata/bench.mjs quant-terminal/public/lib
func tenYears() []series.Candle {
	a := uint32(42)
	rand := func() float64 {
		a += 0x6d2b79f5
		t := a
		t = (t ^ (t >> 15)) * (t | 1)
		t ^= t + (t^(t>>7))*(t|61)
		return float64(t^(t>>14)) / 4294967296
	}
	bars := make([]series.Candle, 3650)
	price := 100.0
	for i := range bars {
		o := price
		c := o * (1 + float64((rand()-0.5)*0.04))
		h := max(o, c) * (1 + float64(rand()*0.015))
		l := min(o, c) * (1 - float64(rand()*0.015))
		bars[i] = series.Candle{Time: 1500000000 + int64(i)*86400, Open: o, High: h, Low: l, Close: c, Volume: 1000}
		price = c
	}
	return bars
}

func benchStrategies() map[string]*backtest.Object {
	return map[string]*backtest.Object{
		"EMA":  backtest.Example("EMA cross (9/21)"),
		"MACD": backtest.Example("MACD + 200 EMA trend filter"),
	}
}

func BenchmarkBacktest10y(b *testing.B) {
	bars := tenYears()
	for name, s := range benchStrategies() {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if _, err := backtest.Backtest(bars, s, backtest.Options{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkQuantChecks10y(b *testing.B) {
	bars := tenYears()
	for name, s := range benchStrategies() {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if _, err := quant.QuantChecks(bars, s, quant.Options{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
