package providers

import "strings"

// worldIndex is one of the world's main stock indices, under the symbol, name and exchange tradingview.com's
// symbol search gives it (measured signed out on 21 Dec 2026 at symbol-search.tradingview.com and in the
// chart's dialog), and the free source its bars come from.
//
// Where TradingView lists the index itself (typespec "main") and a CFD of it, the index is the one here: DJ:DJI,
// not TVC:DJI, and CBOE:VIX, not TVC:VIX. Russell 2000 and Nikkei 225 have no "main" row there; their first
// rows, TVC:RUT and TVC:NI225, are. FTSE 100's is FTSE:UKX, the index's own exchange.
type worldIndex struct {
	id, name, exchange string
	yahoo              string   // Yahoo's code, which serves its bars
	also               []string // other tickers and ids that are the same index (TVC:SPX, N225)
	words              []string // names it is searched by, in capitals, besides its name and ticker
}

// worldIndices are in the order search lists them when one query matches several.
var worldIndices = []worldIndex{
	{id: "SP:SPX", name: "S&P 500", exchange: "SP", yahoo: "^GSPC", also: []string{"TVC:SPX"},
		words: []string{"S&P 500", "S&P500", "SP500", "S&P"}},
	{id: "NASDAQ:NDX", name: "NASDAQ-100 Index", exchange: "NASDAQ", yahoo: "^NDX",
		words: []string{"NASDAQ 100", "NASDAQ-100", "NASDAQ100"}},
	{id: "DJ:DJI", name: "Dow Jones Industrial Average", exchange: "DJ", yahoo: "^DJI", also: []string{"TVC:DJI"},
		words: []string{"DOW JONES", "DOW 30"}},
	{id: "TVC:RUT", name: "US Small Cap 2000 Index", exchange: "TVC", yahoo: "^RUT", also: []string{"FTSE:RUT"},
		words: []string{"RUSSELL 2000", "RUSSELL"}},
	{id: "CBOE:VIX", name: "CBOE Volatility Index", exchange: "CBOE", yahoo: "^VIX", also: []string{"TVC:VIX"},
		words: []string{"VOLATILITY"}},
	{id: "NSE:NIFTY", name: "Nifty 50 Index", exchange: "NSE", yahoo: "^NSEI", also: []string{"NIFTY50", "NSE:NIFTY50"},
		words: []string{"NIFTY 50", "NIFTY50"}},
	{id: "NSE:BANKNIFTY", name: "Nifty Bank Index", exchange: "NSE", yahoo: "^NSEBANK", also: []string{"NSE:NIFTYBANK"},
		words: []string{"NIFTY BANK", "BANK NIFTY"}},
	{id: "BSE:SENSEX", name: "BSE Sensex Index", exchange: "BSE", yahoo: "^BSESN", words: []string{"SENSEX"}},
	{id: "FTSE:UKX", name: "FTSE 100 Index", exchange: "FTSE", yahoo: "^FTSE", also: []string{"TVC:UKX", "FTSE"},
		words: []string{"FTSE 100", "FTSE100", "FTSE", "UK 100"}},
	{id: "XETR:DAX", name: "DAX Index", exchange: "XETR", yahoo: "^GDAXI", also: []string{"DAX40"},
		words: []string{"DAX 40", "DAX"}},
	{id: "TVC:NI225", name: "Japan 225 Index", exchange: "TVC", yahoo: "^N225", also: []string{"N225", "NIKKEI"},
		words: []string{"NIKKEI 225", "NIKKEI", "JAPAN 225"}},
	{id: "HSI:HSI", name: "Hang Seng Index", exchange: "HSI", yahoo: "^HSI", also: []string{"TVC:HSI"},
		words: []string{"HANG SENG"}},
}

// worldIndexBy is the index each id, ticker, other name and Yahoo code is: SP:SPX, SPX, TVC:SPX and YAHOO:^GSPC
// are all SP:SPX.
var worldIndexBy = func() map[string]*worldIndex {
	m := map[string]*worldIndex{}
	for i := range worldIndices {
		x := &worldIndices[i]
		_, tk, _ := strings.Cut(x.id, ":")
		for _, k := range append([]string{x.id, tk, "YAHOO:" + x.yahoo}, x.also...) {
			m[k] = x
		}
	}
	return m
}()

// worldIndexOf is the index that id (SP:SPX) is, or nil.
func worldIndexOf(id string) *worldIndex {
	if x := worldIndexBy[id]; x != nil && x.id == id {
		return x
	}
	return nil
}

// indexOf is the index whose bars s's are: SP:SPX's own, or an id saved before indices had TradingView's symbols
// (savedAsUS), US:SPX.
func indexOf(s Symbol) *worldIndex {
	if s.Exchange == "US" && savedAsUS[s.Ticker] {
		return worldIndexBy[s.Ticker]
	}
	return worldIndexOf(s.ID)
}

// savedAsUS are the index tickers that Resolve made US:<ticker> before indices had TradingView's symbols, which
// no US listing has and no source served. A watchlist or layout saved with US:SPX keeps its id and gets
// SP:SPX's bars, so that its watchlist row, whose quote is asked and answered under that id, has a price too.
// US:NDX isn't one: Nasdaq serves it as it always has. Nor is DAX: US:DAX is Global X's ETF.
var savedAsUS = map[string]bool{"SPX": true, "DJI": true, "RUT": true, "VIX": true, "UKX": true, "NI225": true, "HSI": true}

// resolveIndex is the index that what a person typed names (SPX, TVC:DJI, N225), in capitals without spaces.
// Yahoo's codes stay Yahoo's symbols (YAHOO:^GSPC, ^FTSE), as saved charts and lists have them.
func resolveIndex(input string) (Symbol, bool) {
	x := worldIndexBy[input]
	if x == nil || strings.HasPrefix(input, "YAHOO:") {
		return Symbol{}, false
	}
	ex, tk, _ := strings.Cut(x.id, ":")
	return sym(ex, tk), true
}

func isIndiaIndexID(id string) bool {
	return strings.HasPrefix(id, "NSE:") || strings.HasPrefix(id, "BSE:")
}

// searchIndices is the indices that query (in capitals) names, in the three places tradingview.com lists them
// (measured 21 Dec 2026). exact are those it names in full (SPX, TVC:DJI, S&P 500, NIKKEI), listed before
// anything else. ticker are those whose ticker, or another of its tickers, it starts (DJ, NIF, SEN, HS), listed
// after the listings whose ticker is the query. late are those whose name only it starts (NAS, RUS, HAN, DOW),
// which TradingView lists nowhere near the top: they go after everything else.
func searchIndices(query string) (exact, ticker, late []SearchResult) {
	q := strings.Join(strings.Fields(query), " ")
	if q == "" {
		return nil, nil, nil
	}
	for _, x := range worldIndices {
		_, tk, _ := strings.Cut(x.id, ":")
		row := SearchResult{x.id, x.name, "index", x.exchange}
		names := []string{tk}
		for _, a := range x.also {
			if _, t, ok := strings.Cut(a, ":"); ok {
				a = t
			}
			names = append(names, a)
		}
		full, starts, named := q == x.id || q == "YAHOO:"+x.yahoo, false, false
		for _, n := range names {
			full = full || n == q
			starts = starts || jsLen(q) >= 2 && strings.HasPrefix(n, q)
		}
		for _, w := range append(x.words, strings.ToUpper(x.name)) {
			full = full || w == q
			named = named || jsLen(q) >= 3 && strings.HasPrefix(w, q)
		}
		switch {
		case full:
			exact = append(exact, row)
		case starts:
			ticker = append(ticker, row)
		case named:
			late = append(late, row)
		}
	}
	return exact, ticker, late
}
