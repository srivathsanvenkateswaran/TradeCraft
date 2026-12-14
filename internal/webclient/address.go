package webclient

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"tradecraft/internal/desktop/layouts"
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
//
// path is the address's path. A layout's page is /app/chart/<id>/ (the slash at the end may be left out), and
// layout is its id: 1 to 32 letters and digits, and "" for any other path (decision 24).
func ParseAddress(path, query string) (layout, symbol, interval string) {
	layout = LayoutOfPath(path)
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
	return layout, last("symbol"), last("interval")
}

// chartPrefix is where a layout's page is: TradingView's /chart/<id>/ under /app.
const chartPrefix = "/app/chart/"

// LayoutOfPath is the layout id of a path /app/chart/<id>/ or /app/chart/<id>, "" for any other: one whose id
// isn't 1 to 32 letters and digits.
func LayoutOfPath(path string) string {
	id, ok := strings.CutPrefix(path, chartPrefix)
	if !ok {
		return ""
	}
	if id = strings.TrimSuffix(id, "/"); !layouts.ValidID(id) {
		return ""
	}
	return id
}

// Address is what the page shows in the address bar as its shell moves from layout to layout. The query it
// was opened with stays while the page is on the layout it was opened at, or, opened without one, on the
// layout its first change made, as TradingView keeps its query on /chart/<id>/. Once the page has moved to
// another layout the query is gone: a reload there mustn't put the query's symbol into that layout.
type Address struct {
	Opened, Query string // the path and the query the page was opened at

	home  string // the layout the query belongs to, once known
	moved bool   // the page has been on another layout
}

// Show is the address for path, a layout's page that the shell has moved to.
func (a *Address) Show(path string) string {
	l := LayoutOfPath(path)
	if a.home == "" {
		a.home = LayoutOfPath(a.Opened)
		if a.home == "" {
			a.home = l
		}
	}
	if l != a.home {
		a.moved = true
	}
	if a.moved {
		return path
	}
	return path + a.Query
}

// LayoutPath is the address of layout id's page, and "/app/" for none.
func LayoutPath(id string) string {
	if id == "" {
		return "/app/"
	}
	return chartPrefix + id + "/"
}
