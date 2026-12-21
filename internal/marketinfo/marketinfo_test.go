package marketinfo_test

// Ported from quant-terminal/test/market-info.test.js (coin financials against a fake
// network), plus the calendars, news and statements against the same fake.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/marketinfo"
	"tradecraft/internal/server"
)

var (
	seenMu sync.Mutex
	seen   []string
	base   string // the TradeCraft server
)

const solRows = `[
 {"symbol":"sol","name":"Sol Imposter","market_cap":1000},
 {"symbol":"sol","name":"Solana","market_cap":41383786864,"market_cap_rank":7,"fully_diluted_valuation":44600406602,"total_volume":4195492514,"current_price":69.96,"price_change_percentage_24h":-10.95669,"circulating_supply":591573675.7,"total_supply":637554667.4,"max_supply":null,"ath":293.31,"ath_date":"2025-01-19T03:15:27.000Z","ath_change_percentage":-76.1498}
]`

func rssFeed(items ...string) string {
	return `<?xml version="1.0"?><rss><channel><title>Feed</title>` + strings.Join(items, "\n") + `</channel></rss>`
}

func rssItem(title, date, desc string) string {
	return "<item>\n<title><![CDATA[" + title + "]]></title>\n<link>https://example.com/" + strings.ReplaceAll(strings.ToLower(title), " ", "-") +
		"</link>\n<pubDate>" + date + "</pubDate>\n<description><![CDATA[" + desc + "]]></description>\n</item>"
}

func fakeNetwork(w http.ResponseWriter, r *http.Request) {
	seenMu.Lock()
	seen = append(seen, r.URL.RequestURI())
	seenMu.Unlock()
	q := r.URL.Query()
	send := func(s string) { w.Header().Set("Content-Type", "application/json"); io.WriteString(w, s) }
	switch p := r.URL.Path; {
	case p == "/api/v3/coins/markets":
		if q.Get("symbols") == "sol" {
			send(solRows)
		} else {
			send(`[]`)
		}
	case p == "/api/calendar/earnings":
		send(`{"data":{"rows":[
		 {"time":"time-after-hours","symbol":"TOL","name":"Toll Brothers, Inc.","marketCap":"$13,265,481,700","fiscalQuarterEnding":"Oct/2026","epsForecast":"$4.88","lastYearEPS":"$4.58"},
		 {"time":"time-pre-market","symbol":"MOMO","name":"Hello Group Inc. ","marketCap":"N/A","fiscalQuarterEnding":"Sep/2026","epsForecast":"","lastYearEPS":"$0.29"},
		 {"time":"time-not-supplied","symbol":"` + q.Get("date") + `"}]}}`)
	case p == "/api/calendar/dividends":
		send(`{"data":{"calendar":{"rows":[{"companyName":"Alphabet Inc.","symbol":"GOOGL","dividend_Ex_Date":"12/07/2026","payment_Date":"12/14/2026","record_Date":"12/07/2026","dividend_Rate":0.22,"indicated_Annual_Dividend":0.88}]}}}`)
	case p == "/api/news/topic/articlebysymbol":
		switch q.Get("q") {
		case "aapl|stocks":
			send(`{"data":{"rows":[
			 {"title":"Apple up","created":"Dec 6, 2026","ago":"5 hours ago","publisher":"Barchart","url":"/articles/apple-up","description":"S&P","related_symbols":["nvda|stocks","aapl|stocks"]},
			 {"title":"Apple elsewhere","created":"nonsense","publisher":"Reuters","url":"https://reuters.com/x","related_symbols":["aapl|stocks"]}]}}`)
		case "spy|stocks":
			// What Nasdaq really answers a stocks query for an ETF: its latest headlines of any company,
			// among them a market wrap that tags the ETF by its own class.
			send(`{"data":{"rows":[
			 {"title":"Novartis misses","created":"Dec 5, 2026","url":"/articles/nvs","related_symbols":["nvs|stocks"]},
			 {"title":"Stocks finish higher","created":"Dec 5, 2026","url":"/articles/wrap","related_symbols":["spy|etf","qqq|etf","aapl|stocks"]}]}}`)
		case "spy|etf":
			send(`{"data":{"rows":[{"title":"SPY flat","created":"Dec 5, 2026","url":"/articles/spy","related_symbols":["spy|etf"]}]}}`)
		default:
			send(`{"data":{"rows":[]}}`)
		}
	case p == "/rss/a":
		io.WriteString(w, rssFeed(
			rssItem("Bitcoin tops $100K", "Sun, 06 Dec 2026 10:40:00 +0000", "<p>BTC &amp; friends &#8217;rally&#039;</p>"),
			rssItem("Ether ETF flows", "Sun, 06 Dec 2026 07:40:00 +0000", "Ethereum funds"),
			rssItem("", "Sun, 06 Dec 2026 07:40:00 +0000", "no title, skipped"),
		))
	case p == "/rss/b":
		io.WriteString(w, rssFeed(
			rssItem("Why bitcoin miners sell", "Sat, 05 Dec 2026 17:01:02 +0000", "Miners"),
			rssItem("Solana outage", "not a date", "SOL halts"),
			rssItem("BTC treasury firms", "Sat, 05 Dec 2026 16:01:02 +0000", strings.Repeat("é", 300)),
		))
	case p == "/rss/down":
		w.WriteHeader(503)
	case p == "/api/company/AAPL/financials":
		send(`{"data":{"incomeStatementTable":{"headers":{"value1":"Period Ending:","value2":"9/27/2026","value3":"9/28/2025"},
		 "rows":[{"value1":"Total Revenue","value2":"$416,161,000","value3":"$391,035,000"},{"value1":"Net Income","value2":"$112,010,000"}]},
		 "balanceSheetTable":null,"cashFlowTable":{"headers":{"value1":"x"}},"financialRatiosTable":{"headers":{"value1":"Period Ending:","value2":"9/27/2026"},"rows":[]}}}`)
	case p == "/api/quote/AAPL/summary":
		send(`{"data":{"summaryData":{"Exchange":{"label":"Exchange","value":"NASDAQ-GS"},"Sector":{"label":"Sector","value":"Technology"},"OneYrTarget":{"label":"1 Year Target","value":"N/A"},"Blank":{"label":"Blank","value":""}}}}`)
	case p == "/api/analyst/AAPL/earnings-date":
		send(`{"data":{"reportText":"  Earnings announcement*\n for AAPL:   Jan 29, 2027 "}}`)
	case strings.HasPrefix(p, "/api/company/"), strings.HasPrefix(p, "/api/quote/"), strings.HasPrefix(p, "/api/analyst/"):
		w.WriteHeader(404)
	default:
		w.WriteHeader(451)
	}
}

func TestMain(m *testing.M) {
	fake := httptest.NewServer(http.HandlerFunc(fakeNetwork))
	marketinfo.NasdaqAPI = fake.URL
	marketinfo.CoinGeckoAPI = fake.URL
	marketinfo.CryptoFeeds = []marketinfo.Feed{{URL: fake.URL + "/rss/a", Name: "A"}, {URL: fake.URL + "/rss/b", Name: "B"}, {URL: fake.URL + "/rss/down", Name: "Down"}}
	srv := httptest.NewServer(server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}}))
	base = srv.URL
	code := m.Run()
	srv.Close()
	fake.Close()
	os.Exit(code)
}

func get(t *testing.T, path string) (int, string) {
	t.Helper()
	res, err := http.Get(base + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := jsonx.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCoinOf(t *testing.T) {
	for in, want := range map[string]string{
		"SOLUSDT": "SOL", "SOL-USD": "SOL", "BTCUSDT.P": "BTC", "ETHBTC": "ETH", "BTC": "BTC",
		"btctusd": "BTC", "SOL/EUR": "SOL", "USDT": "USDT", ".P": "",
	} {
		if got := marketinfo.CoinOf(in); got != want {
			t.Errorf("CoinOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCoinFinancials(t *testing.T) {
	f, err := marketinfo.GetFinancials(context.Background(), "BINANCE:SOLUSDT", "annual")
	if err != nil {
		t.Fatal(err)
	}
	if f.Kind != "crypto" || f.Coin != "SOL" || f.Source != "CoinGecko" || f.Symbol != "BINANCE:SOLUSDT" {
		t.Fatalf("%+v", f)
	}
	stat := map[string]any{}
	for _, s := range f.Stats {
		stat[s.Label.(string)] = s.Value
	}
	for label, want := range map[string]string{
		"Name": "Solana", "Market cap": "$41.38B", "Max supply": "No cap", "From all-time high": "-76.1%",
		"Market cap rank": "#7", "Fully diluted value": "$44.60B", "24h volume": "$4.20B", "Price": "$69.96",
		"24h change": "-11.0%", "Circulating supply": "591,573,676", "Total supply": "637,554,667",
		"All-time high": "$293.31 (2025-01-19)",
	} {
		if stat[label] != want {
			t.Errorf("%s: %v, want %s", label, stat[label], want)
		}
	}
	if _, ok := stat["All-time low"]; ok {
		t.Error("no ATL in the data, so no ATL stat")
	}
	seenMu.Lock()
	found := false
	for _, s := range seen {
		found = found || strings.Contains(s, "symbols=sol")
	}
	seenMu.Unlock()
	if !found {
		t.Error("CoinGecko wasn't asked for sol")
	}
	want := `{"symbol":"BINANCE:SOLUSDT","frequency":"annual","kind":"crypto","coin":"SOL","stats":[{"label":"Name","value":"Solana"},{"label":"Market cap rank","value":"#7"},{"label":"Market cap","value":"$41.38B"},{"label":"Fully diluted value","value":"$44.60B"},{"label":"24h volume","value":"$4.20B"},{"label":"Price","value":"$69.96"},{"label":"24h change","value":"-11.0%"},{"label":"Circulating supply","value":"591,573,676"},{"label":"Total supply","value":"637,554,667"},{"label":"Max supply","value":"No cap"},{"label":"All-time high","value":"$293.31 (2025-01-19)"},{"label":"From all-time high","value":"-76.1%"}],"nextEarnings":"","income":null,"balance":null,"cashflow":null,"ratios":null,"note":"Coins don't file income statements or balance sheets, so these are the coin's market stats in US dollars.","source":"CoinGecko"}`
	if got := asJSON(t, f); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	// An unknown coin is a 404, and the route passes on errors with their status.
	if code, body := get(t, "/api/financials?symbol=BINANCE:ZZZUSDT"); code != 404 || body != `{"error":"CoinGecko has no stats for ZZZ."}` {
		t.Fatalf("%d %s", code, body)
	}
}

func TestCompanyFinancials(t *testing.T) {
	code, body := get(t, "/api/financials?symbol=US:AAPL")
	want := `{"symbol":"US:AAPL","frequency":"annual","stats":[{"label":"Exchange","value":"NASDAQ-GS"},{"label":"Sector","value":"Technology"}],"nextEarnings":"Earnings announcement* for AAPL: Jan 29, 2027","income":{"periods":["9/27/2026","9/28/2025"],"rows":[{"label":"Total Revenue","values":["$416,161,000","$391,035,000"]},{"label":"Net Income","values":["$112,010,000",""]}]},"balance":null,"cashflow":null,"ratios":{"periods":["9/27/2026"],"rows":[]},"note":"Statement figures are in thousands of US dollars, as Nasdaq reports them.","source":"Nasdaq"}`
	if code != 200 || body != want {
		t.Fatalf("%d\ngot  %s\nwant %s", code, body, want)
	}
	// frequency is only defaulted when left out; quarterly asks Nasdaq for frequency=2.
	if _, body := get(t, "/api/financials?symbol=US:AAPL&frequency=quarterly"); !strings.Contains(body, `"frequency":"quarterly"`) {
		t.Fatal(body)
	}
	// As in the Node app, the cache is per Nasdaq frequency (1 or 2), so an empty frequency
	// shares the annual entry and shows the frequency it was first fetched with.
	if _, body := get(t, "/api/financials?symbol=US:AAPL&frequency="); !strings.Contains(body, `"frequency":"annual"`) {
		t.Fatal(body)
	}
	seenMu.Lock()
	asked := strings.Join(seen, " ")
	seenMu.Unlock()
	if !strings.Contains(asked, "/api/company/AAPL/financials?frequency=2") {
		t.Fatal(asked)
	}
	for path, want := range map[string]string{
		"/api/financials?symbol=US:SPY":      `404 {"error":"Nasdaq has no financials for SPY (ETFs and funds don't file them)."}`,
		"/api/financials?symbol=FX:EURUSD":   `422 {"error":"Financial statements are for US-listed stocks."}`,
		"/api/financials":                    `400 {"error":"Empty symbol"}`,
		"/api/financials?symbol=YAHOO:^FTSE": `422 {"error":"Financial statements are for US-listed stocks."}`,
	} {
		if code, body := get(t, path); strings.TrimSpace(strings.Join([]string{itoa(code), body}, " ")) != want {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestEarningsAndDividends(t *testing.T) {
	code, body := get(t, "/api/earnings?days=1")
	if code != 200 {
		t.Fatal(code, body)
	}
	var rows []map[string]any
	json.Unmarshal([]byte(body), &rows)
	if len(rows) != 3 {
		t.Fatalf("%s", body)
	}
	date := rows[0]["date"].(string)
	want := `[{"date":"` + date + `","symbol":"US:TOL","ticker":"TOL","name":"Toll Brothers, Inc.","when":"After the close","marketCap":13265481700,"epsForecast":"$4.88","quarter":"Oct/2026","lastYearEps":"$4.58"},` +
		`{"date":"` + date + `","symbol":"US:MOMO","ticker":"MOMO","name":"Hello Group Inc. ","when":"Before the open","marketCap":null,"epsForecast":"","quarter":"Sep/2026","lastYearEps":"$0.29"},` +
		`{"date":"` + date + `","symbol":"US:` + date + `","ticker":"` + date + `","when":"Time not given","marketCap":null,"epsForecast":"","quarter":"","lastYearEps":""}]`
	if body != want {
		t.Fatalf("got  %s\nwant %s", body, want)
	}
	if wd := mustDate(t, date).Weekday(); wd == time.Saturday || wd == time.Sunday {
		t.Fatalf("%s is a weekend", date)
	}
	// Number(q.days) || 5, clamped to 1..10 weekdays.
	for q, days := range map[string]int{"": 5, "days=0": 5, "days=abc": 5, "days=2.5": 3, "days=-4": 1, "days=99": 10, "days=0x2": 2, "days=Infinity": 10} {
		_, body := get(t, "/api/dividends?"+q)
		var rows []map[string]any
		json.Unmarshal([]byte(body), &rows)
		if len(rows) != days {
			t.Errorf("%q: %d days, want %d", q, len(rows), days)
		}
		if days == 1 && body != `[{"date":"`+rows[0]["date"].(string)+`","symbol":"US:GOOGL","ticker":"GOOGL","name":"Alphabet Inc.","exDate":"12/07/2026","payDate":"12/14/2026","recordDate":"12/07/2026","amount":0.22,"annual":0.88}]` {
			t.Errorf("dividend row %s", body)
		}
	}
}

func mustDate(t *testing.T, s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestParseRSS(t *testing.T) {
	items := marketinfo.ParseRSS(rssFeed(
		rssItem("Bitcoin &amp;lt;3", "Sun, 06 Dec 2026 10:40:00 +0000", "<b>bold</b> &quot;q&quot; &apos;a&#39; &#8217;"),
		`<item><title type="html">Plain</title><link>https://x</link><pubDate>Thu, 01 Jan 1970 00:00:00 GMT</pubDate></item>`,
		`<item attr="1"><title>not an item tag match</title></item>`,
	), "S")
	got := asJSON(t, items)
	want := `[{"title":"Bitcoin <3","url":"https://example.com/bitcoin-<3","source":"S","time":1796553600000,"summary":"bold \"q\" 'a' &#8217;"},` +
		`{"title":"Plain","url":"https://x","source":"S","time":null,"summary":""}]`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestNews(t *testing.T) {
	type news struct {
		Items []map[string]any
		Note  string
	}
	read := func(path string) (news, string) {
		_, body := get(t, path)
		var n news
		json.Unmarshal([]byte(body), &n)
		return n, body
	}
	// Three or more headlines mention bitcoin: just those, newest first. The failing feed adds nothing.
	n, _ := read("/api/news?symbol=BINANCE:BTCUSDT")
	if n.Note != "Headlines mentioning BTC" || len(n.Items) != 3 {
		t.Fatalf("%+v", n)
	}
	titles := []string{}
	for _, it := range n.Items {
		titles = append(titles, it["title"].(string))
	}
	if strings.Join(titles, "|") != "Bitcoin tops $100K|Why bitcoin miners sell|BTC treasury firms" {
		t.Fatal(titles)
	}
	if s := n.Items[2]["summary"].(string); len([]rune(s)) != 280 {
		t.Fatalf("summary is cut to 280: %d", len([]rune(s)))
	}
	if _, ok := n.Items[0]["ago"]; ok {
		t.Fatal("crypto headlines have no ago")
	}
	// Few mention SOL: the latest crypto headlines instead, undated ones last.
	n, _ = read("/api/news?symbol=COINBASE:SOL-USD")
	if n.Note != "Few headlines mention SOL right now, so these are the latest crypto headlines" || len(n.Items) != 5 || n.Items[4]["time"] != nil {
		t.Fatalf("%+v", n)
	}
	// A US stock: Nasdaq's headlines, relative links made absolute, dates read as local time.
	n, body := read("/api/news?symbol=US:AAPL")
	local := time.Date(2026, 12, 6, 0, 0, 0, 0, time.Local).UnixMilli()
	want := `{"items":[{"title":"Apple up","url":"https://www.nasdaq.com/articles/apple-up","source":"Barchart","time":` + itoa(int(local)) + `,"ago":"5 hours ago","summary":"S&P"},` +
		`{"title":"Apple elsewhere","url":"https://reuters.com/x","source":"Reuters","time":null,"summary":""}],"note":"Headlines for AAPL from Nasdaq"}`
	if body != want {
		t.Fatalf("got  %s\nwant %s", body, want)
	}
	// An ETF falls through to Nasdaq's etf class; a symbol with no news says so.
	if n, _ = read("/api/news?symbol=US:SPY"); n.Note != "Headlines for SPY from Nasdaq" || len(n.Items) != 1 || n.Items[0]["title"] != "SPY flat" {
		t.Fatalf("%+v", n)
	}
	if _, body = read("/api/news?symbol=US:ZZZZ"); body != `{"items":[],"note":"No headlines found for ZZZZ"}` {
		t.Fatal(body)
	}
	if _, body = read("/api/news?symbol=FX:EURUSD"); body != `{"items":[],"note":"Headlines are available for crypto and US stocks."}` {
		t.Fatal(body)
	}
	if code, body := get(t, "/api/news"); code != 400 || body != `{"error":"Empty symbol"}` {
		t.Fatal(code, body)
	}
	seenMu.Lock()
	asked := strings.Join(seen, " ")
	seenMu.Unlock()
	if !regexp.MustCompile(`q=spy%7Cstocks&offset=0&limit=30&fallback=true`).MatchString(asked) {
		t.Fatal(asked)
	}
}

func TestOffline(t *testing.T) {
	httpx.Offline = true
	defer func() { httpx.Offline = false }()
	for path, want := range map[string]string{
		"/api/earnings":                   `[]`,
		"/api/dividends":                  `[]`,
		"/api/news?symbol=BTC":            `{"items":[],"note":""}`,
		"/api/financials?symbol=US:AAPL":  `null`,
		"/api/financials?symbol=nonsense": `null`,
	} {
		if code, body := get(t, path); code != 200 || body != want {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
}
