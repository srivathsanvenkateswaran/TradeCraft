package financials

import "testing"

// A US symbol's address has the exchange it lists on, as tradingview.com's, and reads back as TradeCraft's
// US symbol; every other symbol's has its own id's exchange.
func TestAddressesHaveTheRealExchange(t *testing.T) {
	for _, c := range []struct{ symbol, exchange, addr string }{
		{"US:AAPL", "NASDAQ", "/symbols/NASDAQ-AAPL/financials-overview/"},
		{"US:AAPL", "NASDAQ-GS", "/symbols/NASDAQ-AAPL/financials-overview/"},
		{"US:IBM", "NYSE", "/symbols/NYSE-IBM/financials-overview/"},
		{"US:SPY", "NYSE Arca", "/symbols/NYSE-SPY/financials-overview/"},
		{"US:BRK.B", "nyse", "/symbols/NYSE-BRK_2EB/financials-overview/"},
		{"BINANCE:BTCUSDT", "Binance", "/symbols/BINANCE-BTCUSDT/financials-overview/"},
		{"NSE:RELIANCE", "NSE", "/symbols/NSE-RELIANCE/financials-overview/"},
	} {
		if got := Addr(c.symbol, c.exchange); got != c.addr {
			t.Errorf("%s on %q is at %q, want %q", c.symbol, c.exchange, got, c.addr)
		}
		if got, ok := SymbolOf(c.addr); !ok || got != c.symbol {
			t.Errorf("%q reads as %q (%v), want %s", c.addr, got, ok, c.symbol)
		}
	}
	for addr, want := range map[string]string{"/symbols/AMEX-SPY/financials-overview/": "US:SPY", "/symbols/US-AAPL/financials-overview/": "US:AAPL",
		"symbols/NASDAQ-AAPL/financials-overview": "US:AAPL"} {
		if got, ok := SymbolOf(addr); !ok || got != want {
			t.Errorf("%q reads as %q (%v), want %s", addr, got, ok, want)
		}
	}
	for _, bad := range []string{"/symbols/", "/symbols/NASDAQ-AAPL/", "/symbols/NASDAQ-AAPL/technicals/", "/symbols/AAPL/financials-overview/", "/screener/"} {
		if s, ok := SymbolOf(bad); ok {
			t.Errorf("%q reads as %q", bad, s)
		}
	}
}

// While the exchange isn't known a US symbol's address has US, which is the same page's.
func TestAnUnknownExchangeKeepsUS(t *testing.T) {
	for _, ex := range []string{"", "  ", "?"} {
		if got := Addr("US:AAPL", ex); got != "/symbols/US-AAPL/financials-overview/" {
			t.Errorf("with the exchange %q the address is %q", ex, got)
		}
	}
}

// A symbol without an exchange in its id has an address that reads back as it, and an exchange that isn't a
// US one leaves a US symbol's address at US: "OTHER-X" would be another symbol.
func TestOddSymbolsAddresses(t *testing.T) {
	for _, c := range []struct{ symbol, exchange, addr string }{
		{"BTCUSD", "", "/symbols/-BTCUSD/financials-overview/"},
		{"US:X", "OTHER", "/symbols/US-X/financials-overview/"},
		{"US:X", "Cboe BZX", "/symbols/CBOE-X/financials-overview/"},
	} {
		if got := Addr(c.symbol, c.exchange); got != c.addr {
			t.Errorf("%s on %q is at %q, want %q", c.symbol, c.exchange, got, c.addr)
		}
		if got, ok := SymbolOf(c.addr); !ok || got != c.symbol {
			t.Errorf("%q reads as %q (%v), want %s", c.addr, got, ok, c.symbol)
		}
	}
}
