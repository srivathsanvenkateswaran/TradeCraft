package providers

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"sync"

	"tradecraft/internal/httpx"
	"tradecraft/internal/imports"
)

// SearchResult is one row of GET /api/search.
type SearchResult struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Exchange string `json:"exchange"`
}

var (
	csvPrefix     = regexp.MustCompile(`^CSV:`)
	cmePrefix     = regexp.MustCompile(`^CME(_MINI)?:`)
	frontSuffix   = regexp.MustCompile(`1!?$`)
	derivPrefix   = regexp.MustCompile(`^DERIV:?`)
	binancePrefix = regexp.MustCompile(`^BINANCE:`)
	perpSuffix    = regexp.MustCompile(`[-/]?(\.P|PERP)$`)
	upperOnly     = regexp.MustCompile(`^[A-Z]+$`)
)

// Search lists symbols matching q: your files, futures, metals, Deriv, crypto on each exchange,
// forex, then Nasdaq's and Yahoo's own lookups. At most 30, no repeats.
func Search(ctx context.Context, q string) []SearchResult {
	ctx = detach(ctx)
	query := strings.ToUpper(strings.TrimSpace(q))
	results := []SearchResult{}
	if query == "" {
		return results
	}
	indexFirst, indexMore, indexLate := searchIndices(query)
	results = append(results, indexFirst...)
	for _, f := range imports.ListImports() {
		if f.Error == "" && (strings.Contains(f.Name, csvPrefix.ReplaceAllString(query, "")) || query == "CSV") {
			results = append(results, SearchResult{f.Symbol, "Your file, " + commas(f.Bars) + " " + f.Tf + " bars", "your data", "CSV"})
		}
	}
	if strings.HasPrefix(query, "OANDA:") && jsLen(query) > 6 {
		results = append(results, SearchResult{query, "From your OANDA token", "your feed", "OANDA"})
	}
	root := frontSuffix.ReplaceAllString(cmePrefix.ReplaceAllString(query, ""), "")
	for _, t := range futureOrder {
		f := Futures[t]
		if (jsLen(root) >= 2 && strings.HasPrefix(t, root)) || (jsLen(query) >= 4 && strings.Contains(strings.ToUpper(f.Name), query)) {
			results = append(results, SearchResult{"CME:" + t + "1!", f.Name, "futures", "CME"})
		}
	}
	for _, t := range metalOrder {
		m := metals[t]
		if jsLen(query) >= 2 && (strings.HasPrefix(t, strings.Replace(query, "/", "", 1)) || strings.HasPrefix(m.word, query)) {
			results = append(results, SearchResult{"FX:" + t, m.name, "commodity", "FX"})
		}
	}
	// Deriv: its synthetic indices by ticker or name ("vol 75", "boom", "R_75"); everything Deriv lists with DERIV:.
	dq := derivPrefix.ReplaceAllString(query, "")
	wantDeriv := strings.HasPrefix(query, "DERIV") || derivBareRe.MatchString(dq) || derivSearchRe.MatchString(dq)
	if wantDeriv {
		words := strings.Replace(dq, "VOLATILITY", "VOL", 1)
		n := 0
		for _, d := range derivSymbols(ctx).order {
			if n == 12 {
				break
			}
			if (strings.HasPrefix(query, "DERIV") || d.market == "synthetic_index") &&
				(dq == "" || strings.HasPrefix(d.key, dq) || strings.Contains(strings.Replace(strings.ToUpper(d.name), "VOLATILITY", "VOL", 1), words)) {
				typ := d.market
				if typ == "synthetic_index" {
					typ = "synthetic index"
				}
				results = append(results, SearchResult{"DERIV:" + d.key, d.name, typ, "Deriv"})
				n++
			}
		}
	}
	bin := binanceSymbolMap(ctx)
	coin := perpSuffix.ReplaceAllString(binancePrefix.ReplaceAllString(query, ""), "")
	var hits []string
	for _, t := range bin.order {
		if strings.HasPrefix(t, coin) || bin.m[t].base == coin {
			hits = append(hits, t)
		}
	}
	usdtFirst := func(t string) int {
		if bin.m[t].quote == "USDT" {
			return -1
		}
		return 0
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if d := usdtFirst(a) - usdtFirst(b); d != 0 {
			return d < 0
		}
		return jsLen(a) < jsLen(b)
	})
	hits = hits[:min(8, len(hits))]
	cryptoHits := make([]SearchResult, len(hits))
	for i, t := range hits {
		s := bin.m[t]
		cryptoHits[i] = SearchResult{"BINANCE:" + t, s.base + " / " + s.quote, "crypto", "Binance"}
	}
	// The same coin on Coinbase's and Kraken's own feeds, the way TradingView lists one row per
	// exchange, straight after the main Binance pair.
	var feeds []SearchResult
	var bases []string
	seenBase := map[string]bool{}
	for _, h := range cryptoHits {
		b, _, _ := strings.Cut(h.Name, " / ")
		if !seenBase[b] {
			seenBase[b] = true
			bases = append(bases, b)
		}
	}
	bases = bases[:min(3, len(bases))]
	if len(bases) > 0 && !httpx.Offline {
		var cb map[string]bool
		var kr map[string]string
		var wg sync.WaitGroup
		wg.Go(func() { cb = coinbaseProducts(ctx) })
		wg.Go(func() { kr = krakenPairs(ctx) })
		wg.Wait()
		for _, b := range bases {
			if cb[b+"-USD"] {
				feeds = append(feeds, SearchResult{"COINBASE:" + b + "-USD", b + " / USD", "crypto", "Coinbase"})
			}
			if alt, ok := kr[b+"USD"]; ok {
				feeds = append(feeds, SearchResult{"KRAKEN:" + alt, b + " / USD", "crypto", "Kraken"})
			}
		}
	}
	// The perpetual future for the same coin, as TradingView lists BTCUSDT.P under BTCUSDT.
	if len(bases) > 0 {
		perps := perpSymbols(ctx)
		for _, b := range bases {
			if perps[b+"USDT"] {
				feeds = append(feeds, SearchResult{"BINANCE:" + b + "USDT.P", b + " / USDT perpetual", "futures", "Binance"})
			}
		}
	}
	perpFirst := coin != binancePrefix.ReplaceAllString(query, "")
	isPerp := func(f SearchResult) bool { return strings.HasSuffix(f.Symbol, ".P") }
	if perpFirst {
		for _, f := range feeds {
			if isPerp(f) {
				results = append(results, f)
			}
		}
	}
	results = append(results, cryptoHits[:min(1, len(cryptoHits))]...)
	for _, f := range feeds {
		if !perpFirst || !isPerp(f) {
			results = append(results, f)
		}
	}
	if len(cryptoHits) > 1 {
		results = append(results, cryptoHits[1:]...)
	}
	fxq := strings.Replace(query, "/", "", 1)
	for _, a := range fiat {
		for _, b := range fiat {
			if a != b && strings.HasPrefix(a+b, fxq) {
				results = append(results, SearchResult{"FX:" + a + b, a + " / " + b, "forex", "FX"})
			}
		}
	}
	if !httpx.Offline {
		// The lookups of the catalogue's chain, asked at once, their answers kept in the chain's order.
		chain := append(ChainFor(USStock, Catalogue, true), ChainFor(Economic, Catalogue, true)...)
		found := make([][]SearchResult, len(chain))
		var wg sync.WaitGroup
		for i, p := range chain {
			if look := lookups[p.ID()]; look != nil && (p.ID() != "yahoo" || YahooAvailable()) {
				wg.Go(func() { found[i] = look(ctx, q) })
			}
		}
		wg.Wait()
		// The listings whose ticker is the query first, as TradingView lists NSE:RELIANCE before Reliance,
		// Inc.'s RS: in the chain's order, then the indices the query starts, then the rest.
		var listed []SearchResult
		for _, f := range found {
			listed = append(listed, f...)
		}
		sort.SliceStable(listed, func(i, j int) bool {
			return tickerIs(listed[i], query) && !tickerIs(listed[j], query)
		})
		n := 0
		for n < len(listed) && tickerIs(listed[n], query) {
			n++
		}
		results = append(results, listed[:n]...)
		results = append(results, indexMore...)
		indexMore = nil
		results = append(results, listed[n:]...)
		// Then what the providers of the user's keys list.
		for _, c := range Catalogues() {
			results = append(results, c.search(ctx, query)...)
		}
	}
	results = append(results, indexMore...) // offline: after the rest
	results = append(results, indexLate...)
	seen := map[string]bool{}
	out := results[:0]
	for _, r := range results {
		if !seen[r.Symbol] {
			seen[r.Symbol] = true
			out = append(out, r)
		}
	}
	return out[:min(30, len(out))]
}

// tickerIs is whether r's ticker is query (in capitals): NSE:RELIANCE's is RELIANCE.
func tickerIs(r SearchResult, query string) bool {
	_, t, _ := strings.Cut(r.Symbol, ":")
	return t == query
}

// lookups are the symbol searches of the catalogue's chain, by provider id.
var lookups = map[string]func(ctx context.Context, q string) []SearchResult{
	"nasdaq": nasdaqLookup,
	"yahoo":  yahooLookup,
	"fred":   fredLookup,
}

func nasdaqLookup(ctx context.Context, q string) []SearchResult {
	var j struct {
		Data []struct {
			Symbol      string `json:"symbol"`
			Name        string `json:"name"`
			Asset       string `json:"asset"`
			SubCategory string `json:"subCategory"`
			Exchange    string `json:"exchange"`
		} `json:"data"`
	}
	if getJSON(ctx, "https://api.nasdaq.com/api/autocomplete/slookup/10?search="+encodeURIComponent(q), NQ, &j) != nil {
		return nil
	}
	out := make([]SearchResult, 0, len(j.Data))
	for _, r := range j.Data {
		typ := r.Asset
		if typ == "" {
			typ = r.SubCategory
		}
		if typ == "" {
			typ = "stock"
		}
		// Nasdaq lists some of the indices TradeCraft knows by TradingView's symbol: US:NDX is NASDAQ:NDX.
		if x := worldIndexBy[r.Symbol]; x != nil && strings.EqualFold(typ, "index") {
			out = append(out, SearchResult{x.id, x.name, "index", x.exchange})
			continue
		}
		ex := r.Exchange
		if ex == "" {
			ex = "US"
		}
		out = append(out, SearchResult{"US:" + r.Symbol, r.Name, strings.ToLower(typ), ex})
	}
	return out
}

func yahooLookup(ctx context.Context, q string) []SearchResult {
	var j struct {
		Quotes []struct {
			Symbol    string `json:"symbol"`
			Shortname string `json:"shortname"`
			Longname  string `json:"longname"`
			QuoteType string `json:"quoteType"`
			ExchDisp  string `json:"exchDisp"`
		} `json:"quotes"`
	}
	if err := getJSON(ctx, "https://query1.finance.yahoo.com/v1/finance/search?q="+encodeURIComponent(q)+"&quotesCount=8&newsCount=0", yahooHeaders, &j); err != nil {
		yahooFailed(err)
		return nil
	}
	var out []SearchResult
	for _, r := range j.Quotes {
		if r.Symbol == "" || upperOnly.MatchString(r.Symbol) || r.QuoteType == "CRYPTOCURRENCY" {
			continue
		}
		// An index TradeCraft knows by TradingView's name is that symbol (^GSPC is SP:SPX), and a share of India's
		// exchanges is NSE:X or BSE:X, named in full, as TradingView lists them.
		if x := worldIndexBy["YAHOO:"+r.Symbol]; x != nil {
			out = append(out, SearchResult{x.id, x.name, "index", x.exchange})
			continue
		}
		if id := indiaID(Symbol{ID: "YAHOO:" + r.Symbol, Exchange: "YAHOO", Ticker: r.Symbol}); id != "YAHOO:"+r.Symbol && r.QuoteType == "EQUITY" {
			name := r.Longname
			if name == "" {
				name = r.Shortname
			}
			ex, _, _ := strings.Cut(id, ":")
			out = append(out, SearchResult{id, name, "stock", ex})
			continue
		}
		name := r.Shortname
		if name == "" {
			name = r.Longname
		}
		if name == "" {
			name = r.Symbol
		}
		ex := r.ExchDisp
		if ex == "" {
			ex = "Yahoo"
		}
		out = append(out, SearchResult{"YAHOO:" + r.Symbol, name, strings.ToLower(r.QuoteType), ex})
	}
	return out
}
