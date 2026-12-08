package webclient

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxAddress is how long a symbol or an interval in the page's address may be, in bytes. The longest there
// is, a spread of two symbols, is far below. Anybody can make a link to the page, and what it asks for is
// saved.
const maxAddress = 200

// ParseAddress is the symbol and the interval that the query of the page's address asks for, as they are
// written there, and "" for what it doesn't have: "?symbol=BINANCE%3ABTCUSDT&interval=4h", with or without
// the question mark. Of a name that is there twice the last one counts, as on tradingview.com and in the
// server's API. A value that nobody could have typed, with a control character or longer than maxAddress, is
// no value.
func ParseAddress(query string) (symbol, interval string) {
	q, _ := url.ParseQuery(strings.TrimPrefix(query, "?")) // with an error, what could be read
	last := func(name string) string {
		vs := q[name]
		if len(vs) == 0 {
			return ""
		}
		v := strings.TrimSpace(vs[len(vs)-1])
		if len(v) > maxAddress || !utf8.ValidString(v) || strings.ContainsFunc(v, func(r rune) bool { return !unicode.IsPrint(r) }) {
			return ""
		}
		return v
	}
	return last("symbol"), last("interval")
}

// FormatAddress is the page's address that opens symbol on the interval tf:
// "/app?symbol=BINANCE%3ABTCUSDT&interval=4h". The names are tradingview.com's, the interval is TradeCraft's
// own spelling.
func FormatAddress(symbol, tf string) string {
	return "/app?symbol=" + url.QueryEscape(symbol) + "&interval=" + url.QueryEscape(tf)
}
