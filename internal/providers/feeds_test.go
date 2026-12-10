package providers

// Your own data keys (data/feeds.json), with a fake network: no live calls and no real keys.
// Port of quant-terminal/test/feeds.test.js.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

var feedKeys = map[string]string{
	"keyId":     "PKTESTKEYID",
	"secretKey": "TESTSECRET",
	"apiKey":    "POLYTESTKEY",
	"token":     "OANDATESTTOKEN",
}

var feedStamp = time.Now()

func writeFeeds(t *testing.T, obj any) {
	t.Helper()
	if obj == nil {
		os.Remove(FeedsFile())
		return
	}
	b, _ := json.Marshal(obj)
	if err := os.WriteFile(FeedsFile(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	feedStamp = feedStamp.Add(5 * time.Second) // a clearly newer mtime, whatever the file system's clock resolution
	os.Chtimes(FeedsFile(), feedStamp, feedStamp)
}

// 5-minute bars for one day, 08:00 to 19:55 New York (EDT, UTC-4): pre-market, the session, after hours.
var feedDay = time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC).Unix()

func fiveMin() []int64 {
	out := make([]int64, 144)
	for i := range out {
		out[i] = feedDay + 12*3600 + int64(i)*300
	}
	return out
}

func feedBar(k int) map[string]any {
	return map[string]any{"o": 100 + float64(k), "h": 101 + float64(k), "l": 99 + float64(k), "c": 100.5 + float64(k), "v": 1000 + k}
}

func iso(sec int64) string { return isoTime(time.Unix(sec, 0)) }

var (
	alpacaStatus         = 200
	polygonFuturesStatus = 200
	oandaStatus          = 200
)

func feedsHandler(r *http.Request) (*http.Response, error) {
	u := r.URL
	q := u.Query()
	switch {
	case u.Host == "data.alpaca.markets":
		if alpacaStatus != 200 {
			return jsonResp(r, alpacaStatus, map[string]string{"message": "forbidden."}), nil
		}
		sym := q.Get("symbols")
		var rows []map[string]any
		if q.Get("timeframe") == "1Day" {
			for i := range 30 {
				b := feedBar(i)
				b["t"] = iso(feedDay - int64(i)*86400 + 4*3600)
				rows = append(rows, b)
			}
		} else {
			for i, t := range fiveMin() {
				b := feedBar(i)
				b["t"] = iso(t)
				rows = append(rows, b)
			}
			slices.Reverse(rows)
		}
		if q.Get("sort") != "desc" {
			panic("Alpaca asked without sort=desc")
		}
		page2 := q.Get("page_token") == "p2"
		half := (len(rows) + 1) / 2
		body := map[string]any{"bars": map[string]any{sym: rows[:half]}, "next_page_token": "p2"}
		if page2 {
			body = map[string]any{"bars": map[string]any{sym: rows[half:]}, "next_page_token": nil}
		}
		return jsonResp(r, 200, body), nil
	case u.Host == "api.massive.com" && strings.HasPrefix(u.Path, "/futures/"):
		if polygonFuturesStatus != 200 {
			return jsonResp(r, polygonFuturesStatus, map[string]string{"status": "NOT_AUTHORIZED"}), nil
		}
		if q.Get("sort") != "window_start.desc" {
			panic("futures asked without window_start.desc")
		}
		var rows []map[string]any
		for i, t := range fiveMin() {
			rows = append(rows, map[string]any{"window_start": t * 1e9, "open": 20000 + i, "high": 20001 + i, "low": 19999 + i, "close": 20000.5 + float64(i), "volume": 50})
		}
		slices.Reverse(rows)
		return jsonResp(r, 200, map[string]any{"results": rows, "status": "OK"}), nil
	case u.Host == "api-fxpractice.oanda.com" || u.Host == "api-fxtrade.oanda.com":
		if oandaStatus != 200 {
			return jsonResp(r, oandaStatus, map[string]string{"errorMessage": "Insufficient authorization"}), nil
		}
		times := fiveMin()
		if q.Get("granularity") == "D" {
			times = []int64{feedDay, feedDay + 86400, feedDay + 2*86400, feedDay + 3*86400, feedDay + 4*86400}
		}
		var candles []map[string]any
		for i, t := range times {
			candles = append(candles, map[string]any{
				"time": strings.Replace(iso(t), ".000Z", ".000000000Z", 1), "complete": true, "volume": 12,
				"mid": map[string]string{"o": fmt.Sprint(2000 + i), "h": fmt.Sprint(2001 + i), "l": fmt.Sprint(1999 + i), "c": fmt.Sprint(2000.5 + float64(i))},
			})
		}
		return jsonResp(r, 200, map[string]any{"candles": candles}), nil
	case u.Host == "query1.finance.yahoo.com":
		ts := fiveMin()
		fill := func(v float64) []float64 {
			out := make([]float64, len(ts))
			for i := range out {
				out[i] = v
			}
			return out
		}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{map[string]any{
			"meta":       map[string]any{"gmtoffset": -14400},
			"timestamp":  ts,
			"indicators": map[string]any{"quote": []any{map[string]any{"open": fill(25000), "high": fill(25010), "low": fill(24990), "close": fill(25005), "volume": fill(7)}}},
		}}}}), nil
	case u.Host == "api.massive.com":
		var rows []map[string]any
		for i, t := range fiveMin() {
			b := feedBar(i)
			b["t"] = t * 1000
			rows = append(rows, b)
		}
		slices.Reverse(rows)
		return jsonResp(r, 200, map[string]any{"results": rows, "status": "OK"}), nil
	}
	return status(r, 404, "not mocked"), nil
}

// leaks lists calls that carried a key to a host it doesn't belong to.
func leaks() []string {
	own := map[string][]string{
		"data.alpaca.markets":      {feedKeys["keyId"], feedKeys["secretKey"]},
		"api.massive.com":          {feedKeys["apiKey"]},
		"api-fxpractice.oanda.com": {feedKeys["token"]},
		"api-fxtrade.oanda.com":    {feedKeys["token"]},
	}
	var out []string
	for _, c := range callList() {
		h, _ := json.Marshal(c.headers)
		carries := string(h) + c.url
		for _, k := range feedKeys {
			if strings.Contains(carries, k) && !slices.Contains(own[c.host], k) {
				out = append(out, c.host)
			}
		}
	}
	return out
}

func noLeaks(t *testing.T) {
	t.Helper()
	if l := leaks(); len(l) > 0 {
		t.Fatalf("keys sent to the wrong host: %v", l)
	}
}

func candles(t *testing.T, symbol, tf string, limit int) series.Chart {
	t.Helper()
	ch, err := GetCandles(context.Background(), symbol, tf, limit)
	if err != nil {
		t.Fatalf("%s %s: %v", symbol, tf, err)
	}
	return ch
}

func hasNote(notes []string, re string) bool {
	m := regexp.MustCompile(re)
	for _, n := range notes {
		if m.MatchString(n) {
			return true
		}
	}
	return false
}

func TestFeedsNoFileMeansPublicSourcesOnly(t *testing.T) {
	resetState()
	setHandler(feedsHandler)
	writeFeeds(t, nil)
	if got := FeedsConfigured(); len(got) != 0 || got == nil {
		t.Fatalf("configured = %#v", got)
	}
	if n := len(stockChain(context.Background(), "AAPL", "1D", 100, 0)); n != 0 {
		t.Fatalf("stock chain has %d links", n)
	}
}

func TestFeedsAlpacaTakesOverStocks(t *testing.T) {
	writeFeeds(t, map[string]any{"alpaca": map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"]}})
	resetCalls()
	r := candles(t, "US:AAPL", "5m", 50)
	if r.Provider != "Alpaca (IEX)" || len(r.Candles) != 50 {
		t.Fatalf("provider %q, %d bars", r.Provider, len(r.Candles))
	}
	for i, b := range r.Candles {
		if !inUsSession(b.Time) {
			t.Fatalf("bar %d at %d is outside the session", i, b.Time)
		}
		if i > 0 && b.Time <= r.Candles[i-1].Time {
			t.Fatal("bars aren't ascending")
		}
	}
	if last := r.Candles[len(r.Candles)-1].Time; last != feedDay+19*3600+55*60 {
		t.Fatalf("last bar %d, want 15:55 New York", last)
	}
	if !hasNote(r.Notes, "IEX") {
		t.Fatalf("notes %q don't say it's the IEX feed", r.Notes)
	}
	var alpaca []call
	for _, c := range callList() {
		if c.host == "data.alpaca.markets" {
			alpaca = append(alpaca, c)
		}
	}
	if len(alpaca) != 2 {
		t.Fatalf("%d Alpaca calls, want 2 (follows next_page_token)", len(alpaca))
	}
	if alpaca[0].headers.Get("APCA-API-KEY-ID") != feedKeys["keyId"] {
		t.Fatal("key id not in the header")
	}
	for _, c := range alpaca {
		if strings.Contains(c.url, feedKeys["secretKey"]) || strings.Contains(c.url, feedKeys["keyId"]) {
			t.Fatal("a key went in the URL")
		}
	}
	noLeaks(t)
	if b, _ := json.Marshal(FeedsConfigured()); string(b) != `["alpaca"]` {
		t.Fatalf("health lists %s", b)
	}
}

func TestFeedsDailyBarsLandOnUTCMidnight(t *testing.T) {
	r := candles(t, "US:MSFT", "1D", 20)
	if r.Provider != "Alpaca (IEX)" {
		t.Fatalf("provider %q", r.Provider)
	}
	for _, b := range r.Candles {
		if b.Time%86400 != 0 {
			t.Fatalf("bar at %d isn't UTC midnight", b.Time)
		}
	}
	if last := r.Candles[len(r.Candles)-1].Time; last != feedDay {
		t.Fatalf("last bar %d, want %d", last, feedDay)
	}
}

func TestFeedsWeeklyFromDailyBars(t *testing.T) {
	r := candles(t, "US:NVDA", "1W", 3)
	if r.Provider != "Alpaca (IEX)" || len(r.Candles) < 3 {
		t.Fatalf("provider %q, %d bars", r.Provider, len(r.Candles))
	}
}

func TestFeedsRefusedAlpacaFallsBackToPolygon(t *testing.T) {
	writeFeeds(t, map[string]any{
		"alpaca":  map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"]},
		"polygon": map[string]string{"apiKey": feedKeys["apiKey"]},
	})
	alpacaStatus = 401
	defer func() { alpacaStatus = 200 }()
	resetCalls()
	r := candles(t, "US:TSLA", "15m", 10)
	if r.Provider != "Polygon" || len(r.Candles) == 0 {
		t.Fatalf("provider %q, %d bars", r.Provider, len(r.Candles))
	}
	for _, b := range r.Candles {
		if !inUsSession(b.Time) {
			t.Fatal("bar outside the session")
		}
	}
	if !slices.Contains(r.Notes, "Alpaca refused your key, so this chart uses Polygon.") {
		t.Fatalf("notes %q", r.Notes)
	}
	if regexp.MustCompile(`HTTP|401|\.com`).MatchString(strings.Join(r.Notes, " ")) {
		t.Fatalf("notes aren't plain words: %q", r.Notes)
	}
	var poly *call
	for _, c := range callList() {
		if c.host == "api.massive.com" {
			poly = &c
			break
		}
	}
	if poly == nil || poly.headers.Get("Authorization") != "Bearer "+feedKeys["apiKey"] {
		t.Fatal("Polygon key not in the Authorization header")
	}
	if strings.Contains(poly.url, feedKeys["apiKey"]) {
		t.Fatal("the Polygon key went in the URL")
	}
	noLeaks(t)
	// A refused key rests for a minute instead of being asked again on every chart.
	resetCalls()
	candles(t, "US:AMD", "15m", 10)
	for _, c := range callList() {
		if c.host == "data.alpaca.markets" {
			t.Fatal("Alpaca asked again while resting")
		}
	}
}

func TestFeedsBrokenFileLeavesPublicSources(t *testing.T) {
	os.WriteFile(FeedsFile(), []byte("{ not json"), 0o644)
	feedStamp = feedStamp.Add(5 * time.Second)
	os.Chtimes(FeedsFile(), feedStamp, feedStamp)
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	if got := FeedsConfigured(); len(got) != 0 {
		t.Fatalf("configured = %v", got)
	}
	if !strings.Contains(buf.String(), "feeds.json") {
		t.Fatalf("log %q doesn't mention feeds.json", buf.String())
	}
}

// ---------- CME futures (NQ, MNQ, ES, MES) ----------

func TestFrontContractRolls(t *testing.T) {
	at := func(s string) string {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return frontContract("NQ", tm)
	}
	for _, c := range [][2]string{
		{"2026-10-15T12:00:00Z", "NQZ6"},
		{"2026-12-09T12:00:00Z", "NQZ6"},
		{"2026-12-10T14:00:00Z", "NQH7"}, // Dec 2026 expires Fri 18th, so it rolls Thu 10th
		{"2027-03-12T12:00:00Z", "NQM7"},
	} {
		if got := at(c[0]); got != c[1] {
			t.Errorf("%s: %s, want %s", c[0], got, c[1])
		}
	}
	if got := frontContract("MNQ", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)); got != "MNQH6" {
		t.Errorf("MNQ Jan 2026: %s", got)
	}
}

func TestFuturesResolveAndSearch(t *testing.T) {
	ctx := context.Background()
	for _, c := range [][2]string{
		{"NQ", "CME:NQ1!"}, {"nq1!", "CME:NQ1!"}, {"MNQ", "CME:MNQ1!"},
		{"CME_MINI:NQ1!", "CME:NQ1!"}, {"CME:ES1!", "CME:ES1!"}, {"MES1!", "CME:MES1!"},
	} {
		s, err := Resolve(ctx, c[0])
		if err != nil || s.ID != c[1] {
			t.Errorf("%s -> %s %v, want %s", c[0], s.ID, err, c[1])
		}
	}
	if got := Search(ctx, "MNQ"); got[0].Symbol != "CME:MNQ1!" {
		t.Errorf("MNQ search: %v", got)
	}
	es := Search(ctx, "ES")
	if es[0].Symbol != "CME:ES1!" || es[0].Type != "futures" {
		t.Errorf("ES search: %v", es[0])
	}
}

func TestFuturesWithoutKeyAreDelayed(t *testing.T) {
	writeFeeds(t, nil)
	r := candles(t, "NQ1!", "5m", 30)
	if r.Provider != "Yahoo (delayed)" || len(r.Candles) != 30 {
		t.Fatalf("provider %q, %d bars", r.Provider, len(r.Candles))
	}
	if !hasNote(r.Notes, "^Delayed about 10 minutes") {
		t.Fatalf("notes %q", r.Notes)
	}
}

func TestFuturesWithPolygonKeyChartFrontContract(t *testing.T) {
	writeFeeds(t, map[string]any{"polygon": map[string]string{"apiKey": feedKeys["apiKey"]}})
	resetCalls()
	r := candles(t, "CME:MNQ1!", "15m", 20)
	contract := frontContract("MNQ", time.Now())
	if r.Provider != "Polygon "+contract || len(r.Candles) == 0 || len(r.Candles) > 20 {
		t.Fatalf("provider %q, %d bars", r.Provider, len(r.Candles))
	}
	if !hasNote(r.Notes, regexp.QuoteMeta("Front contract "+contract)) {
		t.Fatalf("notes %q", r.Notes)
	}
	var c *call
	for _, x := range callList() {
		if strings.Contains(x.url, "/futures/v1/aggs/") {
			c = &x
			break
		}
	}
	if c == nil || !strings.Contains(c.url, "/futures/v1/aggs/"+contract+"?") {
		t.Fatalf("futures call %+v", c)
	}
	if c.headers.Get("Authorization") != "Bearer "+feedKeys["apiKey"] {
		t.Fatal("Polygon key not in the header")
	}
	noLeaks(t)
}

func TestFuturesPlanWithoutFuturesFallsBack(t *testing.T) {
	polygonFuturesStatus = 403
	defer func() { polygonFuturesStatus = 200 }()
	r := candles(t, "CME:ES1!", "1h", 20)
	if r.Provider != "Yahoo (delayed)" {
		t.Fatalf("provider %q", r.Provider)
	}
	if !slices.Contains(r.Notes, "Your Polygon plan doesn't include this, so this chart uses Yahoo (delayed).") {
		t.Fatalf("notes %q", r.Notes)
	}
}

func TestOandaTokenChartsOandaSymbols(t *testing.T) {
	writeFeeds(t, map[string]any{"oanda": map[string]string{"token": feedKeys["token"]}})
	resetCalls()
	r := candles(t, "OANDA:NAS100_USD", "5m", 30)
	if r.Provider != "OANDA" || len(r.Candles) != 30 || r.Candles[0].Close == 0 {
		t.Fatalf("provider %q, %d bars", r.Provider, len(r.Candles))
	}
	if !hasNote(r.Notes, "not exchange data") {
		t.Fatalf("notes %q", r.Notes)
	}
	var c *call
	for _, x := range callList() {
		if x.host == "api-fxpractice.oanda.com" {
			c = &x
			break
		}
	}
	if c == nil || !strings.Contains(c.url, "/v3/instruments/NAS100_USD/candles?") {
		t.Fatalf("OANDA call %+v", c)
	}
	if c.headers.Get("Authorization") != "Bearer "+feedKeys["token"] {
		t.Fatal("token not in the header")
	}
	noLeaks(t)
}

func TestOandaLiveAccountUsesLiveServer(t *testing.T) {
	writeFeeds(t, map[string]any{"oanda": map[string]string{"token": feedKeys["token"], "account": "live"}})
	resetCalls()
	r := candles(t, "OANDA:XAU_USD", "1D", 5)
	var c *call
	for _, x := range callList() {
		if x.host == "api-fxtrade.oanda.com" {
			c = &x
			break
		}
	}
	if c == nil || !strings.Contains(c.url, "dailyAlignment=0") || !strings.Contains(c.url, "alignmentTimezone=UTC") {
		t.Fatalf("OANDA call %+v", c)
	}
	if r.Candles[0].Time%86400 != 0 {
		t.Fatal("daily bar isn't on UTC midnight")
	}
}

func TestOandaGoesFirstForForexAndMetals(t *testing.T) {
	writeFeeds(t, map[string]any{"oanda": map[string]string{"token": feedKeys["token"]}})
	resetCalls()
	fx := candles(t, "EURUSD", "15m", 10)
	if fx.Provider != "OANDA" {
		t.Fatalf("provider %q", fx.Provider)
	}
	found := false
	for _, x := range callList() {
		found = found || strings.Contains(x.url, "/v3/instruments/EUR_USD/candles?")
	}
	if !found {
		t.Fatal("EUR_USD not asked for")
	}
	gold := candles(t, "XAUUSD", "15m", 10)
	if gold.Provider != "OANDA" || hasNote(gold.Notes, "backed by real gold") {
		t.Fatalf("gold: provider %q, notes %q", gold.Provider, gold.Notes)
	}
}

func TestOandaRefusedFallsBack(t *testing.T) {
	writeFeeds(t, map[string]any{"oanda": map[string]string{"token": feedKeys["token"]}})
	oandaStatus = 401
	defer func() { oandaStatus = 200 }()
	r := candles(t, "GBPUSD", "1h", 10)
	if r.Provider == "OANDA" || !hasNote(r.Notes, "^OANDA refused your key") {
		t.Fatalf("provider %q, notes %q", r.Provider, r.Notes)
	}
}

func TestOandaSymbolsWithoutToken(t *testing.T) {
	writeFeeds(t, nil)
	_, err := GetCandles(context.Background(), "OANDA:SPX500_USD", "1h", 10)
	if err == nil || !strings.Contains(err.Error(), "need your own OANDA token") || errStatus(err) != 400 {
		t.Fatalf("err = %v", err)
	}
}
