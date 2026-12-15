package shell

import (
	"math"
	"testing"
)

// A tab's quote is written as the title writes it: the price with as many decimals as it needs, at least 2, the
// day's change without a sign and its direction (35.5).
func TestTabQuoteWritesThePriceAndChange(t *testing.T) {
	for _, tc := range []struct {
		sym      string
		q        Quote
		price    string
		change   string
		dir      int
		quotable bool
	}{
		{"NSE:NIFTY", Quote{Price: 24538.2, ChangePct: -1.06}, "24,538.20", "1.06%", -1, true},
		{"X:ONE", Quote{Price: 247.99, ChangePct: 0.4}, "247.99", "0.4%", 1, true},
		{"FX:EURUSD", Quote{Price: 1.0832, ChangePct: 0}, "1.0832", "0%", 0, true},
		{"X:LOW", Quote{Price: 0.00001234, ChangePct: 2}, "0.00001234", "2%", 1, true},
		{"X:FLAT", Quote{Price: 5, ChangePct: 1.234}, "5.00", "1.23%", 1, true},
		{"X:ERR", Quote{Err: "no data"}, "", "", 0, false},
		{"X:NAN", Quote{Price: math.NaN()}, "", "", 0, false},
	} {
		p, ok := QuoteTab(tc.sym, tc.q)
		if ok != tc.quotable || p.Price != tc.price || p.Change != tc.change || p.Dir != tc.dir {
			t.Errorf("%s: %+v (%v), want %q %q %d", tc.sym, p, ok, tc.price, tc.change, tc.dir)
		}
	}
	// A spread is named as the title names it, so that a tab finds its own quote.
	if p, _ := QuoteTab("SPREAD:BINANCE:BTCUSDT BINANCE:ETHUSDT", Quote{Price: 1}); p.Symbol != "BTCUSDTETHUSDT" || p.Symbol != TabSymbol("SPREAD:BINANCE:BTCUSDT BINANCE:ETHUSDT") {
		t.Errorf("a spread's symbol is %q", p.Symbol)
	}
}
