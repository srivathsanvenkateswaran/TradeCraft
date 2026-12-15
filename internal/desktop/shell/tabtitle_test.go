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
		{"FX:EURUSD", Quote{Price: 1.0832, ChangePct: 0}, "1.08320", "0%", 0, true},
		{"X:LOW", Quote{Price: 0.00001234, ChangePct: 2}, signed(priceText("X:LOW", 0.00001234)), "2%", 1, true},
		{"X:FLAT", Quote{Price: 5, ChangePct: 1.234}, "5.00", "1.23%", 1, true},
		// Float32-sized prices from a source (Yahoo) are written as the watchlist writes them, not with the float's noise.
		{"US:AAPL", Quote{Price: 189.83999634, ChangePct: 1}, "189.84", "1%", 1, true},
		{"YAHOO:RELIANCE.NS", Quote{Price: 1287.40002441, ChangePct: 1}, "1,287.4", "1%", 1, true},
		{"YAHOO:^NSEI", Quote{Price: 24538.19921875, ChangePct: 1}, "24,538.20", "1%", 1, true},
		{"FX:USDJPY", Quote{Price: 157.3, ChangePct: 1}, "157.300", "1%", 1, true},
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

// The tab, the watchlist and the page's title write a price one way: the tab's price of a quote is the watchlist's
// text of it.
func TestTheTabAndTheWatchlistWriteOnePrice(t *testing.T) {
	for _, sym := range []string{"US:AAPL", "FX:USDJPY", "YAHOO:^NSEI", "BINANCE:BTCUSDT", "X:LOW"} {
		for _, p := range []float64{189.83999634, 157.3, 24538.19921875, 47447.47, 0.00001234, 5} {
			got, _ := QuoteTab(sym, Quote{Price: p})
			if want := signed(priceText(sym, p)); got.Price != want {
				t.Errorf("%s %v: the tab has %q, the watchlist %q", sym, p, got.Price, want)
			}
		}
	}
}
