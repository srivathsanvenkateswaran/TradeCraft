package webclient

import (
	"strings"
	"testing"
)

func TestParseAddress(t *testing.T) {
	for _, c := range []struct{ query, symbol, interval string }{
		{"?symbol=BINANCE%3ABTCUSDT&interval=4h", "BINANCE:BTCUSDT", "4h"},
		{"symbol=US:AAPL", "US:AAPL", ""},
		{"?interval=240", "", "240"},
		{"?symbol=&interval=", "", ""},
		{"", "", ""},
		{"?", "", ""},
		{"?symbol=SPREAD%3ABINANCE%3ABTCUSDT%20%2F%20BINANCE%3AETHUSDT", "SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT", ""},
		{"?symbol=A&symbol=B", "B", ""}, // the last one, as the server's lastQuery
		{"?symbol=%20aapl+&interval=1D&theme=dark", "aapl", "1D"},
		{"?symbol=%zz&interval=1h", "", "1h"}, // what can't be read is left out, and the rest counts
		{"?symbol=A%0AB", "", ""},
		{"?symbol=A%E2%80%AEB", "", ""}, // a character that turns the direction of the text round
		{"?symbol=%FF", "", ""},
		{"?interval=1h&symbol=" + strings.Repeat("A", maxAddress), strings.Repeat("A", maxAddress), "1h"},
		{"?interval=1h&symbol=" + strings.Repeat("A", maxAddress+1), "", "1h"},
	} {
		if l, s, i := ParseAddress("/app", c.query); l != "" || s != c.symbol || i != c.interval {
			t.Errorf("%q: %q %q", c.query, s, i)
		}
	}
}

func TestParseAddressReadsTheLayout(t *testing.T) {
	for _, c := range []struct{ path, query, layout, symbol string }{
		{"/app/chart/AbCd1234/", "", "AbCd1234", ""},
		{"/app/chart/AbCd1234", "?symbol=X", "AbCd1234", "X"},
		{"/app/", "?symbol=X", "", "X"},
		{"/app", "", "", ""},
		{"/app/chart/", "", "", ""},
	} {
		if l, s, _ := ParseAddress(c.path, c.query); l != c.layout || s != c.symbol {
			t.Errorf("%s%s: %q %q", c.path, c.query, l, s)
		}
	}
}

func TestAnOddLayoutIdIsNone(t *testing.T) {
	for _, path := range []string{"/app/chart/a-b/", "/app/chart/../x/", "/app/chart/" + strings.Repeat("a", 33) + "/",
		"/app/chart/a b/", "/app/chart/ab/cd/", "/app/chart/é/", "/app/x/AbCd/", "/app/chart//"} {
		if l, _, _ := ParseAddress(path, ""); l != "" {
			t.Errorf("%s: %q", path, l)
		}
	}
	if l, _, _ := ParseAddress("/app/chart/"+strings.Repeat("a", 32)+"/", ""); l != strings.Repeat("a", 32) {
		t.Errorf("32 letters are %q", l)
	}
}
