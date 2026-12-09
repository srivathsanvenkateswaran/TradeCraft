package series

import "testing"

func TestDecimals(t *testing.T) {
	bars := func(n int, prices ...float64) []Candle {
		var out []Candle
		for i := range n {
			p := prices[i%len(prices)]
			out = append(out, Candle{Time: int64(i), Open: p, High: p, Low: p, Close: p})
		}
		return out
	}
	f32 := func(p float32) float64 { return float64(p) }
	for _, tc := range []struct {
		name, symbol string
		bars         []Candle
		want         int
		ok           bool
	}{
		{"two", "BINANCE:BTCUSDT", bars(100, 47467.05, 47467, 47000.1), 2, true},
		{"none", "BITSTAMP:BTCUSD", bars(100, 47414, 47415), 0, true},
		{"eight", "BINANCE:PEPEUSDT", bars(100, 0.00000372, 0.0000037), 8, true},
		{"float32 prices", "US:AAPL", bars(100, f32(353.3), f32(353.27), f32(1.1)), 2, true},
		{"a rate that was worked out", "X:Y", bars(100, 1.08, 1.08695650100708), 0, false},
		{"one that isn't like the others", "X:Y", append(bars(99, 1.23, 4.5), bars(1, 1.23456)...), 2, true},
		{"only the last 300 bars count", "X:Y", append(bars(1, 1.23456), bars(300, 1.23)...), 2, true},
		{"a few bars", "X:Y", bars(5, 1.5), 2, true},
		{"a few bars with more", "X:Y", bars(5, 1.5, 1.505), 3, true},
		{"no bars", "X:Y", nil, 0, false},
		{"a currency", "FX:EURUSD", bars(100, 1.08695650100708), 5, true},
		{"yen", "FX:USDJPY", nil, 3, true},
		{"gold", "FX:XAUUSD", bars(100, 3769.85), 2, true},
	} {
		if n, ok := Decimals(tc.symbol, tc.bars); n != tc.want || ok != tc.ok {
			t.Errorf("%s: %d, %v, want %d, %v", tc.name, n, ok, tc.want, tc.ok)
		}
	}
}
