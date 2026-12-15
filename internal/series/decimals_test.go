package series

import (
	"math"
	"testing"
)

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
		{"a share with parts of a cent in a tenth of its prices", "US:AAPL", append(bars(90, 349.76, 350.5), bars(10, 350.9199)...), 2, true},
		{"a share whose last price isn't one", "US:AAPL", append(bars(99, 350.9199), bars(1, math.NaN())...), 2, true},
		{"a share under a dollar", "US:AUID", bars(100, 0.41, 0.398), 4, true},
		{"one that fell under it", "US:AUID", append(bars(99, 1.25), bars(1, 0.5)...), 4, true},
		{"a share without bars", "US:AAPL", nil, 0, false},
		{"NSE, whose weeks have half steps", "YAHOO:RELIANCE.NS", bars(100, 1323.8, 1327.15), 1, true},
		{"NSE in round prices", "YAHOO:HDFCBANK.NS", bars(100, 870.5), 2, true},
		{"BSE", "YAHOO:RELIANCE.BO", bars(100, 1330, 1341.4), 2, true},
	} {
		if n, ok := Decimals(tc.symbol, tc.bars); n != tc.want || ok != tc.ok {
			t.Errorf("%s: %d, %v, want %d, %v", tc.name, n, ok, tc.want, tc.ok)
		}
	}
}

// The rows are from tradingview.com (measurements file, section 29.1).
func TestMarketDecimals(t *testing.T) {
	for _, tc := range []struct {
		symbol string
		price  float64
		want   int
		ok     bool
	}{
		{"NSE:TCS", 950, 2, true}, {"NSE:TCS", 3200, 1, true}, {"NSE:MRF", 140000, 0, true},
		{"BSE:TCS", 3200, 2, true}, {"NSE:TCS", math.NaN(), 0, false},
		{"NSE:NIFTYBEES", 280, 2, true}, {"NSE:BANKNIFTY1", 560, 2, true}, {"NSE:NIFTYIETF", 280, 2, true}, // funds
		{"NSE:NIFTYIT", 35000, 0, false}, {"NSE:NIFTY50", 25000, 0, false}, {"NSE:INDIAVIX", 14, 0, false},
		{"BSE:SENSEX", 82000, 0, false}, {"BSE:BANKEX", 62000, 0, false},
		{"NSE:NIFTY", 25000, 0, false}, {"NSE:BANKNIFTY", 52000, 0, false}, // as YAHOO:^NSEI
		{"US:BRK.A", 866780, 2, true}, {"US:AAPL", 354.05, 2, true}, {"US:PLUG", 1.13, 2, true}, {"US:X", 1, 2, true},
		{"US:AUID", 0.3987, 4, true}, {"US:X", 0.9999, 4, true}, {"US:X", math.NaN(), 0, false},
		{"YAHOO:IFCI.NS", 56.32, 2, true}, {"YAHOO:HDFCBANK.NS", 870.9, 2, true}, {"YAHOO:RELIANCE.NS", 1327.1, 1, true}, {"YAHOO:HAL.NS", 5505, 1, true},
		{"YAHOO:DIXON.NS", 13666, 0, true}, {"YAHOO:BOSCHLTD.NS", 56475, 0, true}, {"YAHOO:X.NS", math.NaN(), 0, false},
		{"YAHOO:FORCEMOT.BO", 24174.75, 2, true},
		{"FX:EURUSD", math.NaN(), 5, true}, {"FX:USDJPY", 150, 3, true}, {"FX:XAUUSD", 3769, 0, false},
		{"BINANCE:BTCUSDT", 47000, 0, false}, {"YAHOO:VOD.L", 109.05, 0, false}, {"YAHOO:^NSEI", 25000, 0, false},
		{"SPREAD:US:A - US:B", 3, 0, false}, {"SPREAD:US:A / YAHOO:RELIANCE.NS", 3, 0, false},
	} {
		if n, ok := MarketDecimals(tc.symbol, tc.price); n != tc.want || ok != tc.ok {
			t.Errorf("%s at %v: %d, %v, want %d, %v", tc.symbol, tc.price, n, ok, tc.want, tc.ok)
		}
	}
}
