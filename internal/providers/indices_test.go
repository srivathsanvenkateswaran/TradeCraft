package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"tradecraft/internal/series"
)

// What tradingview.com's symbol search listed first on 21 Dec 2026 (signed out, symbol-search.tradingview.com):
// SP:SPX "S&P 500" for SPX and for "s&p 500", DJ:DJI "Dow Jones Industrial Average" (the index; TVC:DJI, its
// CFD, comes before it there), NSE:RELIANCE "Reliance Industries Limited" for RELIANCE.

// indexSearchNet answers as Nasdaq's and Yahoo's lookups answered on 21 Dec 2026: Nasdaq has no index, and
// Yahoo lists the index by its own code and India's shares with its suffix.
func indexSearchNet(r *http.Request) (*http.Response, error) {
	q := strings.ToUpper(r.URL.Query().Get("search") + r.URL.Query().Get("q"))
	switch {
	case strings.Contains(r.URL.Host, "nasdaq.com") && strings.HasPrefix(r.URL.Path, "/api/autocomplete/"):
		rows := []map[string]string{}
		switch q {
		case "NDX":
			rows = append(rows, map[string]string{"symbol": "NDX", "name": "NASDAQ-100", "exchange": "", "asset": "INDEX"})
		case "SPX":
			rows = append(rows, map[string]string{"symbol": "SPXC", "name": "SPX Technologies, Inc.", "exchange": "NYSE", "asset": "STOCKS"})
		case "RELIANCE":
			rows = append(rows,
				map[string]string{"symbol": "RS", "name": "Reliance, Inc.", "exchange": "NYSE", "asset": "STOCKS"},
				map[string]string{"symbol": "XGPU", "name": "Reliance Global Group, Inc.", "exchange": "NASDAQ", "asset": "STOCKS"})
		}
		return jsonResp(r, 200, map[string]any{"data": rows}), nil
	case strings.Contains(r.URL.Host, "yahoo.com") && strings.HasPrefix(r.URL.Path, "/v1/finance/search"):
		quotes := []map[string]string{}
		switch q {
		case "SPX", "S&P 500":
			quotes = append(quotes, map[string]string{"symbol": "^GSPC", "shortname": "S&P 500", "quoteType": "INDEX", "exchDisp": "SNP"})
		case "RELIANCE":
			quotes = append(quotes,
				map[string]string{"symbol": "RELIANCE.NS", "shortname": "RELIANCE INDUSTRIES LTD", "longname": "Reliance Industries Limited", "quoteType": "EQUITY", "exchDisp": "NSE"},
				map[string]string{"symbol": "RELIANCE.BO", "shortname": "RELIANCE INDUSTRIES LTD.", "longname": "Reliance Industries Limited", "quoteType": "EQUITY", "exchDisp": "Bombay"})
		}
		return jsonResp(r, 200, map[string]any{"quotes": quotes}), nil
	}
	return status(r, 404, "not mocked"), nil
}

func TestSearchFindsTheWorldIndicesFirst(t *testing.T) {
	resetState()
	setHandler(indexSearchNet)
	t.Cleanup(resetState)
	ctx := context.Background()
	for _, c := range []struct{ q, id, name, exchange string }{
		{"SPX", "SP:SPX", "S&P 500", "SP"},
		{"spx", "SP:SPX", "S&P 500", "SP"},
		{"s&p 500", "SP:SPX", "S&P 500", "SP"},
		{"S&P", "SP:SPX", "S&P 500", "SP"},
		{"DJI", "DJ:DJI", "Dow Jones Industrial Average", "DJ"},
		{"dow jones", "DJ:DJI", "Dow Jones Industrial Average", "DJ"},
		{"NDX", "NASDAQ:NDX", "NASDAQ-100 Index", "NASDAQ"},
		{"nasdaq 100", "NASDAQ:NDX", "NASDAQ-100 Index", "NASDAQ"},
		{"RUT", "TVC:RUT", "US Small Cap 2000 Index", "TVC"},
		{"russell 2000", "TVC:RUT", "US Small Cap 2000 Index", "TVC"},
		{"DJ", "DJ:DJI", "Dow Jones Industrial Average", "DJ"}, // the start of its ticker, with nothing listed as DJ
		{"VI", "CBOE:VIX", "CBOE Volatility Index", "CBOE"},
		{"VIX", "CBOE:VIX", "CBOE Volatility Index", "CBOE"},
		{"NIFTY", "NSE:NIFTY", "Nifty 50 Index", "NSE"},
		{"nifty 50", "NSE:NIFTY", "Nifty 50 Index", "NSE"},
		{"SENSEX", "BSE:SENSEX", "BSE Sensex Index", "BSE"},
		{"BANKNIFTY", "NSE:BANKNIFTY", "Nifty Bank Index", "NSE"},
		{"FTSE", "FTSE:UKX", "FTSE 100 Index", "FTSE"},
		{"UKX", "FTSE:UKX", "FTSE 100 Index", "FTSE"},
		{"DAX", "XETR:DAX", "DAX Index", "XETR"},
		{"N225", "TVC:NI225", "Japan 225 Index", "TVC"},
		{"nikkei", "TVC:NI225", "Japan 225 Index", "TVC"},
		{"HSI", "HSI:HSI", "Hang Seng Index", "HSI"},
		{"hang seng", "HSI:HSI", "Hang Seng Index", "HSI"},
	} {
		got := Search(ctx, c.q)
		if len(got) == 0 {
			t.Errorf("%q: no results", c.q)
			continue
		}
		want := SearchResult{c.id, c.name, "index", c.exchange}
		if got[0] != want {
			t.Errorf("%q: first is %+v, want %+v", c.q, got[0], want)
		}
	}
	// Yahoo's and Nasdaq's own rows for the index are the same symbol, not a second one.
	for _, q := range []string{"SPX", "NDX"} {
		for _, r := range Search(ctx, q) {
			if r.Symbol == "YAHOO:^GSPC" || r.Symbol == "US:NDX" {
				t.Errorf("%s lists %s as well as the index", q, r.Symbol)
			}
		}
	}
}

func TestSearchListsIndiasSharesByTheirExchangeFirst(t *testing.T) {
	resetState()
	setHandler(indexSearchNet)
	t.Cleanup(resetState)
	got := Search(context.Background(), "RELIANCE")
	want := []SearchResult{
		{"NSE:RELIANCE", "Reliance Industries Limited", "stock", "NSE"},
		{"BSE:RELIANCE", "Reliance Industries Limited", "stock", "BSE"},
	}
	if len(got) < 4 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("RELIANCE: %+v, want %+v first, then Nasdaq's", got, want)
	}
	if got[2].Symbol != "US:RS" || got[3].Symbol != "US:XGPU" {
		t.Errorf("RELIANCE: Nasdaq's rows after India's in their order: %+v", got[2:])
	}
}

func TestIndicesResolve(t *testing.T) {
	resetState()
	t.Cleanup(resetState)
	ctx := context.Background()
	for _, c := range [][2]string{
		{"SPX", "SP:SPX"}, {"spx", "SP:SPX"}, {"SP:SPX", "SP:SPX"}, {"TVC:SPX", "SP:SPX"},
		{"DJI", "DJ:DJI"}, {"TVC:DJI", "DJ:DJI"}, {"NDX", "NASDAQ:NDX"}, {"RUT", "TVC:RUT"}, {"VIX", "CBOE:VIX"},
		{"TVC:VIX", "CBOE:VIX"}, {"UKX", "FTSE:UKX"}, {"TVC:UKX", "FTSE:UKX"}, {"DAX", "XETR:DAX"},
		{"N225", "TVC:NI225"}, {"NI225", "TVC:NI225"}, {"HSI", "HSI:HSI"},
		{"NIFTY", "NSE:NIFTY"}, {"BANKNIFTY", "NSE:BANKNIFTY"}, {"SENSEX", "BSE:SENSEX"},
		// Ids saved before indices had TradingView's symbols keep their ids and load the index (TestIndicesLoadFromYahoo).
		{"US:SPX", "US:SPX"}, {"US:NDX", "US:NDX"}, {"US:DAX", "US:DAX"},
		// What isn't an index stays as it was.
		{"YAHOO:^GSPC", "YAHOO:^GSPC"}, {"YAHOO:^FTSE", "YAHOO:^FTSE"}, {"AAPL", "US:AAPL"}, {"YAHOO:^STOXX50E", "YAHOO:^STOXX50E"}, {"YAHOO:^NSEI", "YAHOO:^NSEI"}, {"NSE:RELIANCE", "NSE:RELIANCE"},
	} {
		s, err := Resolve(ctx, c[0])
		if err != nil || s.ID != c[1] {
			t.Errorf("%s -> %q %v, want %s", c[0], s.ID, err, c[1])
		}
	}
}

// An index's bars come from Yahoo under Yahoo's code, and Nasdaq, which has none of them, isn't asked:
// US:SPX failed with "Nasdaq: Symbol not exists. | Yahoo: 404".
func TestIndicesLoadFromYahoo(t *testing.T) {
	ctx := context.Background()
	for id, code := range map[string]string{
		"SP:SPX": "%5EGSPC", "DJ:DJI": "%5EDJI",
		// Saved before indices had TradingView's symbols, when nothing could load them.
		"US:SPX": "%5EGSPC", "US:DJI": "%5EDJI", "US:RUT": "%5ERUT", "US:VIX": "%5EVIX", "US:UKX": "%5EFTSE",
		"US:NI225": "%5EN225", "US:HSI": "%5EHSI", "NASDAQ:NDX": "%5ENDX", "TVC:RUT": "%5ERUT", "CBOE:VIX": "%5EVIX",
		"FTSE:UKX": "%5EFTSE", "XETR:DAX": "%5EGDAXI", "TVC:NI225": "%5EN225", "HSI:HSI": "%5EHSI",
		"NSE:NIFTY": "%5ENSEI", "NSE:BANKNIFTY": "%5ENSEBANK", "BSE:SENSEX": "%5EBSESN",
	} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 500, "down"), nil })
		_, _ = GetCandles(ctx, id, "1D", 300)
		asked := false
		for _, c := range callList() {
			if strings.Contains(c.url, "query1.finance.yahoo.com/v8/finance/chart/"+code+"?") {
				asked = true
			}
			if strings.Contains(c.url, "api.nasdaq.com/api/quote/") && !strings.HasPrefix(id, "NSE:") && !strings.HasPrefix(id, "BSE:") {
				t.Errorf("%s asked Nasdaq: %s", id, c.url)
			}
		}
		if !asked {
			t.Errorf("%s didn't ask Yahoo for %s: %v", id, code, callList())
		}
	}
	resetState()
}

// tradingview.com, 21 Dec 2026: a query that only starts an index's name lists no index near the top (NAS: three
// NAS listings, then crypto; RUS: Russel Metals, RUSC; HAN: four HAN listings; DOW: DOW CFD, Dow Inc.; BAN: BAN
// and crypto), where one that starts its ticker does, after the listings of that ticker (NIF: NIU, NIF, then
// NSE:NIFTY; SEN: SEN, SEN, then BSE:SENSEX; HS: HS, HS, HS, then HSI:HSI).
func TestAnIndexWhoseNameTheQueryStartsComesLast(t *testing.T) {
	resetState()
	t.Cleanup(resetState)
	setHandler(func(r *http.Request) (*http.Response, error) {
		q := strings.ToUpper(r.URL.Query().Get("search"))
		if strings.Contains(r.URL.Host, "nasdaq.com") && q != "" {
			return jsonResp(r, 200, map[string]any{"data": []map[string]string{
				{"symbol": q, "name": q + " Corp.", "exchange": "NYSE", "asset": "STOCKS"},
				{"symbol": q + "X", "name": q + "X Inc.", "exchange": "NASDAQ", "asset": "STOCKS"},
			}}), nil
		}
		return indexSearchNet(r)
	})
	ctx := context.Background()
	for q, id := range map[string]string{"NAS": "NASDAQ:NDX", "RUS": "TVC:RUT", "HAN": "HSI:HSI", "DOW": "DJ:DJI"} {
		got := symbolsOf(Search(ctx, q))
		if len(got) < 3 || got[len(got)-1] != id {
			t.Errorf("%s: %v, want the listings and then %s last", q, got, id)
		}
	}
	for q, id := range map[string]string{"NIF": "NSE:NIFTY", "SEN": "BSE:SENSEX", "HS": "HSI:HSI"} {
		got := symbolsOf(Search(ctx, q))
		if len(got) < 3 || got[0] != "US:"+q || got[1] != id {
			t.Errorf("%s: %v, want US:%s and then %s", q, got, q, id)
		}
	}
}

// series.WorldIndices, which the paper account reads, is this table without India's indices.
func TestSeriesKnowsTheWorldIndices(t *testing.T) {
	n := 0
	for _, x := range worldIndices {
		if isIndiaIndexID(x.id) {
			if !series.IsIndex(x.id) {
				t.Errorf("series doesn't know %s as an index", x.id)
			}
			continue
		}
		n++
		if !series.WorldIndices[x.id] {
			t.Errorf("series.WorldIndices lacks %s", x.id)
		}
	}
	if n != len(series.WorldIndices) {
		t.Errorf("series.WorldIndices has %d, the table %d", len(series.WorldIndices), n)
	}
}
