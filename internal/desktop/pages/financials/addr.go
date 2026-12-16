// Package financials is a symbol's financials page (measurements 32.12): its statements, yearly and
// quarterly, and its key figures, at tradingview.com's address for them under /app,
// /symbols/NASDAQ-AAPL/financials-overview/. Only this one of tradingview.com's symbol pages is built.
package financials

import (
	"slices"
	"strings"

	"tradecraft/internal/desktop/pages"
)

// Prefix is the symbol pages' address, and suffix this page's part after the symbol's.
const (
	Prefix = "/symbols/"
	suffix = "financials-overview"
)

// usExchanges are the exchange names in an address that are TradeCraft's US symbols: the id US:AAPL says no
// exchange, and NASDAQ:AAPL would be taken for another symbol.
var usExchanges = []string{"US", "NASDAQ", "NYSE", "AMEX", "ARCA", "BATS", "CBOE", "OTC", "IEX"}

// shortExchange is an exchange as tradingview.com's addresses name it: a listing's "NASDAQ-GS" and "NYSE Arca"
// are NASDAQ and NYSE. It is "" for a name without a letter at its start.
func shortExchange(ex string) string {
	ex = strings.ToUpper(strings.TrimSpace(ex))
	for i := 0; i < len(ex); i++ {
		if ex[i] < 'A' || ex[i] > 'Z' {
			return ex[:i]
		}
	}
	return ex
}

// Addr is the address of symbol's financials. A US symbol's has the exchange it lists on, as
// tradingview.com's (overview, decision 2), and US while exchange isn't known; every other symbol's has its
// id's own exchange.
//
// A symbol without an exchange in its id ("BTCUSD") has an empty one ("-BTCUSD"), and an exchange that isn't
// one of usExchanges keeps US: "OTHER-X" would read back as another symbol.
func Addr(symbol, exchange string) string {
	prefix, ticker, ok := strings.Cut(symbol, ":")
	if !ok {
		prefix, ticker = "", symbol
	}
	if prefix == "US" {
		if ex := shortExchange(exchange); slices.Contains(usExchanges, ex) {
			prefix = ex
		}
	}
	return Prefix + pages.Slug(prefix, ticker) + "/" + suffix + "/"
}

// SymbolOf is the symbol whose financials are at addr, and whether addr is such an address. A US exchange
// reads as TradeCraft's US symbol.
func SymbolOf(addr string) (symbol string, ok bool) {
	parts := strings.Split(strings.Trim(pages.Clean(addr), "/"), "/")
	if len(parts) != 3 || "/"+parts[0]+"/" != Prefix || parts[2] != suffix {
		return "", false
	}
	prefix, ticker, ok := pages.Unslug(parts[1])
	if !ok {
		return "", false
	}
	if prefix == "" {
		return ticker, true
	}
	if slices.Contains(usExchanges, prefix) {
		prefix = "US"
	}
	return prefix + ":" + ticker, true
}
