package state

import (
	"slices"
	"testing"
)

func TestSymbolsSkipsSections(t *testing.T) {
	got := Symbols([]string{"###TECH", "US:AAPL", "US:MSFT", "###CRYPTO", "BINANCE:BTCUSDT", "US:AAPL"})
	if want := []string{"US:AAPL", "US:MSFT", "BINANCE:BTCUSDT"}; !slices.Equal(got, want) {
		t.Errorf("Symbols = %v, want %v", got, want)
	}
	if got := Symbols(nil); len(got) != 0 {
		t.Errorf("Symbols(nil) = %v", got)
	}
}
