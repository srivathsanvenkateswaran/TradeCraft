package marketinfo

import (
	"testing"

	"tradecraft/internal/providers"
)

// TradingView's details call NSE:NIFTY an Index (TradingView Desktop, 16 Dec 2026), where TradeCraft said
// "Stock": India's indices are in the class of India's stocks, whose sources serve them. A fund named after
// an index is still a share.
func TestIndiaIndicesAreIndices(t *testing.T) {
	for id, want := range map[string]string{
		"NSE:NIFTY": "index", "NSE:BANKNIFTY": "index", "BSE:SENSEX": "index", "NSE:INDIAVIX": "index",
		"NSE:RELIANCE": "stock", "NSE:NIFTYBEES": "stock", "BSE:500325": "stock", "US:AAPL": "stock",
	} {
		class := providers.INStock
		if id == "US:AAPL" {
			class = providers.USStock
		}
		if got := typeOf(providers.Symbol{ID: id}, class); got != want {
			t.Errorf("%s is %q, want %q", id, got, want)
		}
	}
}
