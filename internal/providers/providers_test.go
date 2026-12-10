package providers

// Provider fallbacks with a fake network: no live calls. Each case is a real bug found by
// blocking hosts: Binance blocked made "BTCUSDT" resolve to a US stock, and a firewall that
// silently drops Binance cost a full timeout on every chart. Port of
// quant-terminal/test/providers.test.js, plus Go-only checks of the JavaScript number rules.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// mode is host -> "drop" | "dns" | status code, "*" for every host.
var (
	modeMu sync.Mutex
	mode   = map[string]any{}
)

func setMode(m map[string]any) {
	modeMu.Lock()
	mode = m
	modeMu.Unlock()
}

func modeFor(host string) any {
	modeMu.Lock()
	defer modeMu.Unlock()
	if m, ok := mode[host]; ok {
		return m
	}
	return mode["*"]
}

// baseHandler is the Node suite's fetch mock: blocked hosts per mode, Coinbase serving the
// fixture, 404 for everything else.
func baseHandler(r *http.Request) (*http.Response, error) {
	switch m := modeFor(r.URL.Host).(type) {
	case string:
		if m == "drop" {
			return drop(r)
		}
		if m == "dns" {
			return nil, &net.DNSError{Err: "no such host", Name: r.URL.Host, IsNotFound: true}
		}
	case int:
		return status(r, m, "blocked"), nil
	}
	if r.URL.Host == "api.exchange.coinbase.com" {
		end, _ := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
		var older []series.Candle
		for _, b := range btc {
			if b.Time < end.Unix() {
				older = append(older, b)
			}
		}
		older = older[max(0, len(older)-300):]
		rows := make([][6]float64, 0, len(older))
		for i := len(older) - 1; i >= 0; i-- {
			b := older[i]
			rows = append(rows, [6]float64{float64(b.Time), b.Low, b.High, b.Open, b.Close, b.Volume})
		}
		return jsonResp(r, 200, rows), nil
	}
	return status(r, 404, "not mocked"), nil
}

var binanceBlocked = map[string]any{"api.binance.com": 451, "data-api.binance.vision": 451, "api.binance.us": 451}

func TestProvidersBinanceBlockedStillCrypto(t *testing.T) {
	resetState()
	setHandler(baseHandler)
	setMode(binanceBlocked)
	ctx := context.Background()
	for _, s := range []string{"BTCUSDT", "btc", "ETH-USD", "SOL/USDT"} {
		if r, err := Resolve(ctx, s); err != nil || r.Exchange != "BINANCE" {
			t.Errorf("%s -> %+v %v", s, r, err)
		}
	}
	if r, _ := Resolve(ctx, "AAPL"); r.Exchange != "US" {
		t.Errorf("AAPL -> %+v", r)
	}
	r := candles(t, "BTCUSDT", "1D", 100)
	if r.Provider != "Coinbase" || len(r.Candles) != 100 {
		t.Fatalf("provider %q, %d bars", r.Provider, len(r.Candles))
	}
}

func TestProvidersDroppedHostCostsOneTimeout(t *testing.T) {
	setMode(map[string]any{"api.binance.com": "drop", "data-api.binance.vision": "drop", "api.binance.us": "drop"})
	start := time.Now()
	a := candles(t, "BINANCE:ETHUSDT", "1D", 50)
	if a.Provider != "Coinbase" {
		t.Fatalf("provider %q", a.Provider)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("first fallback took %v (three hosts should time out together)", d)
	}
	start = time.Now()
	resetCalls()
	b := candles(t, "BINANCE:SOLUSDT", "1D", 50)
	if b.Provider != "Coinbase" {
		t.Fatalf("provider %q", b.Provider)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("second chart took %v; it should skip the dead hosts", d)
	}
	for _, c := range callList() {
		if strings.Contains(c.host, "binance") {
			t.Fatal("a Binance call while it is marked down")
		}
	}
}

func TestProvidersNetworkFailuresAreUpstream(t *testing.T) {
	setMode(map[string]any{"*": "dns"})
	_, err := EconomicCalendar(context.Background())
	if err == nil || !isUpstream(err) {
		t.Fatalf("err = %v, want an upstream error", err)
	}
}

func TestProvidersFallbackNoteIsPlainWords(t *testing.T) {
	// A Skool member saw "Using Kraken (Yahoo: query1.finance.yahoo.com returned HTTP 429)" on a chart.
	setMode(binanceBlocked)
	r := candles(t, "BTCUSDT", "1D", 100)
	text := strings.Join(r.Notes, " ")
	if !strings.Contains(text, "Binance isn't answering right now, so this chart uses Coinbase.") {
		t.Fatalf("notes %q", r.Notes)
	}
	for _, bad := range []string{"HTTP", ".com", "returned"} {
		if strings.Contains(text, bad) {
			t.Fatalf("notes mention %q: %q", bad, r.Notes)
		}
	}
}

func TestKrakenPairMap(t *testing.T) {
	m := krakenPairMap([]byte(`{
		"XXBTZUSD": {"altname": "XBTUSD", "wsname": "XBT/USD", "status": "online"},
		"XDGUSD": {"altname": "XDGUSD", "wsname": "XDG/USD", "status": "online"},
		"SOLUSD": {"altname": "SOLUSD", "wsname": "SOL/USD", "status": "online"},
		"OLDUSD": {"altname": "OLDUSD", "wsname": "OLD/USD", "status": "delisted"}}`))
	want := map[string]string{"BTCUSD": "XBTUSD", "DOGEUSD": "XDGUSD", "SOLUSD": "SOLUSD"}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("got %v", m)
	}
}

func TestGoldFallsBackWhenYahooBarsStop(t *testing.T) {
	// A YouTube viewer saw gold 9 hours behind on US Thanksgiving: Yahoo's GC=F bars stopped at
	// 04:58 UTC while its last trade was 14:24 UTC.
	now := time.Now().Unix()
	last := now - 9*3600
	yahoo := map[string]any{"chart": map[string]any{"result": []any{map[string]any{
		"meta":       map[string]any{"regularMarketTime": now - 60, "gmtoffset": 0, "currentTradingPeriod": map[string]any{"regular": map[string]any{"start": last - 3540}}},
		"timestamp":  []int64{last - 120, last - 60, last},
		"indicators": map[string]any{"quote": []any{map[string]any{"open": []int{1, 2, 3}, "high": []int{1, 2, 3}, "low": []int{1, 2, 3}, "close": []int{1, 2, 3}, "volume": []int{0, 0, 0}}}},
	}}}}
	setMode(binanceBlocked)
	resetCalls()
	asked := false
	setHandler(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Host, "finance.yahoo.com") {
			asked = true
			return jsonResp(r, 200, yahoo), nil
		}
		return baseHandler(r)
	})
	defer setHandler(baseHandler)
	r := candles(t, "XAUUSD", "1m", 50)
	if !asked {
		t.Fatal("Yahoo wasn't asked first")
	}
	if r.Provider != "Coinbase" || !hasNote(r.Notes, "PAXG") {
		t.Fatalf("provider %q, notes %q", r.Provider, r.Notes)
	}
}

func TestGoldResolvesAndFallsBackWhenYahooDown(t *testing.T) {
	setMode(map[string]any{"query1.finance.yahoo.com": 429, "query2.finance.yahoo.com": 429})
	ctx := context.Background()
	for _, c := range [][2]string{
		{"XAUUSD", "FX:XAUUSD"}, {"xau/usd", "FX:XAUUSD"}, {"FX:XAUUSD", "FX:XAUUSD"}, {"XAGUSD", "FX:XAGUSD"},
		{"^FTSE", "YAHOO:^FTSE"}, {"YAHOO:^FTSE", "YAHOO:^FTSE"},
	} {
		if s, err := Resolve(ctx, c[0]); err != nil || s.ID != c[1] {
			t.Errorf("%s -> %s %v, want %s", c[0], s.ID, err, c[1])
		}
	}
	if s, _ := Resolve(ctx, "GOLD"); s.Exchange != "US" {
		t.Errorf("GOLD -> %+v; Barrick's ticker stays a stock", s)
	}
	resetCalls()
	r, err := GetCandles(ctx, "XAUUSD", "1D", 50)
	tried := false
	for _, c := range callList() {
		tried = tried || strings.Contains(c.host, "binance") || strings.Contains(c.host, "coinbase")
	}
	if !tried {
		t.Fatal("gold didn't try the PAXG token feeds after Yahoo")
	}
	if err == nil && !hasNote(r.Notes, "PAXG") {
		t.Fatalf("notes %q", r.Notes)
	}
}

func kline(b series.Candle, cols ...any) []any {
	row := []any{b.Time * 1000, jsNumString(b.Open), jsNumString(b.High), jsNumString(b.Low), jsNumString(b.Close)}
	return append(row, cols...)
}

func TestBybitAndBloFinPerpetuals(t *testing.T) {
	// A YouTube comment: "Bybit perpetual are not an option, or BloFin perpetual?"
	ctx := context.Background()
	for _, c := range [][2]string{
		{"BYBIT:BTCUSDT.P", "BYBIT:BTCUSDT.P"}, {"bybit:eth.p", "BYBIT:ETHUSDT.P"},
		{"BLOFIN:SOLUSDT.P", "BLOFIN:SOLUSDT.P"}, {"blofin:btcperp", "BLOFIN:BTCUSDT.P"},
	} {
		if s, err := Resolve(ctx, c[0]); err != nil || s.ID != c[1] {
			t.Errorf("%s -> %s %v, want %s", c[0], s.ID, err, c[1])
		}
	}
	if KindOf("BLOFIN:BTCUSDT.P") != "crypto" {
		t.Error("BloFin isn't crypto")
	}
	var hosts []string
	var mu sync.Mutex
	setHandler(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		hosts = append(hosts, r.URL.Host)
		mu.Unlock()
		q := r.URL.Query()
		switch r.URL.Host {
		case "api.bybit.com":
			if q.Get("symbol") != "ETHUSDT" {
				panic("Bybit symbol " + q.Get("symbol"))
			}
			var list []any
			for i := len(btc) - 1; i >= len(btc)-60; i-- {
				list = append(list, kline(btc[i], jsNumString(btc[i].Volume)))
			}
			return jsonResp(r, 200, map[string]any{"retCode": 0, "result": map[string]any{"list": list}}), nil
		case "openapi.blofin.com":
			if q.Get("instId") != "SOL-USDT" {
				panic("BloFin instId " + q.Get("instId"))
			}
			after := math.Inf(1)
			if v, err := strconv.ParseFloat(q.Get("after"), 64); err == nil && v != 0 {
				after = v
			}
			var older []series.Candle
			for _, b := range btc {
				if float64(b.Time*1000) < after {
					older = append(older, b)
				}
			}
			n, _ := strconv.Atoi(q.Get("limit"))
			older = older[max(0, len(older)-n):]
			var data []any
			for i := len(older) - 1; i >= 0; i-- {
				data = append(data, kline(older[i], "1", jsNumString(older[i].Volume)))
			}
			return jsonResp(r, 200, map[string]any{"code": "0", "msg": "success", "data": data}), nil
		}
		return baseHandler(r)
	})
	defer setHandler(baseHandler)
	y := candles(t, "BYBIT:ETHUSDT.P", "1D", 50)
	if y.Provider != "Bybit" || len(y.Candles) != 50 {
		t.Fatalf("Bybit: provider %q, %d bars", y.Provider, len(y.Candles))
	}
	b := candles(t, "BLOFIN:SOLUSDT.P", "1D", 50)
	if b.Provider != "BloFin" || len(b.Candles) != 50 {
		t.Fatalf("BloFin: provider %q, %d bars", b.Provider, len(b.Candles))
	}
	if got := b.Candles[len(b.Candles)-1]; got != btc[len(btc)-1] {
		t.Fatalf("last bar %+v, want %+v", got, btc[len(btc)-1])
	}
	for _, h := range hosts {
		if h == "fapi.binance.com" {
			t.Fatal("an exchange prefix fell back to Binance")
		}
	}
}

func TestBinancePerpetualsFallBackToBybit(t *testing.T) {
	// A YouTube comment: "only spot trading is available in the list, and futures are not there".
	ctx := context.Background()
	for _, c := range [][2]string{
		{"BTCUSDT.P", "BINANCE:BTCUSDT.P"}, {"btc.p", "BINANCE:BTCUSDT.P"},
		{"ETHPERP", "BINANCE:ETHUSDT.P"}, {"BINANCE:SOLUSDT.P", "BINANCE:SOLUSDT.P"},
	} {
		if s, err := Resolve(ctx, c[0]); err != nil || s.ID != c[1] {
			t.Errorf("%s -> %s %v, want %s", c[0], s.ID, err, c[1])
		}
	}
	setHandler(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Host == "fapi.binance.com" && modeFor("fapi.binance.com") != 451 {
			if q.Get("symbol") != "BTCUSDT" {
				panic("futures symbol " + q.Get("symbol"))
			}
			n, _ := strconv.Atoi(q.Get("limit"))
			var rows []any
			for _, b := range btc[len(btc)-n:] {
				rows = append(rows, kline(b, jsNumString(b.Volume)))
			}
			return jsonResp(r, 200, rows), nil
		}
		if r.URL.Host == "api.bybit.com" {
			if q.Get("category") != "linear" {
				panic("Bybit category " + q.Get("category"))
			}
			var list []any
			for i := len(btc) - 1; i >= len(btc)-60; i-- {
				list = append(list, kline(btc[i], jsNumString(btc[i].Volume)))
			}
			return jsonResp(r, 200, map[string]any{"retCode": 0, "result": map[string]any{"list": list}}), nil
		}
		return baseHandler(r)
	})
	defer setHandler(baseHandler)
	setMode(map[string]any{})
	a := candles(t, "BTCUSDT.P", "1D", 50)
	if a.Provider != "Binance futures" || len(a.Candles) != 50 {
		t.Fatalf("provider %q, %d bars", a.Provider, len(a.Candles))
	}
	setMode(map[string]any{"fapi.binance.com": 451})
	b := candles(t, "BINANCE:BTCUSDT.P", "1W", 5)
	if b.Provider != "Bybit" {
		t.Fatalf("provider %q", b.Provider)
	}
	if !hasNote(b.Notes, `Binance futures isn't answering right now, so this chart uses Bybit\.`) {
		t.Fatalf("notes %q", b.Notes)
	}
}

// fakeDeriv answers Deriv's socket messages from memory.
type fakeDeriv struct {
	mu   *sync.Mutex
	sent *[]map[string]any
}

func (f fakeDeriv) close() {}

func (f fakeDeriv) ask(ctx context.Context, msg any) ([]byte, error) {
	raw, _ := json.Marshal(msg)
	var m map[string]any
	json.Unmarshal(raw, &m)
	f.mu.Lock()
	*f.sent = append(*f.sent, m)
	f.mu.Unlock()
	if m["active_symbols"] != nil {
		return json.Marshal(map[string]any{"active_symbols": []any{
			map[string]any{"underlying_symbol": "stpRNG", "underlying_symbol_name": "Step Index 100", "market": "synthetic_index"},
			map[string]any{"underlying_symbol": "R_75", "underlying_symbol_name": "Volatility 75 Index", "market": "synthetic_index"},
		}})
	}
	count := int(m["count"].(float64))
	last := int64(3600 * 10000)
	if e, ok := m["end"].(float64); ok {
		last = int64(e) + 1 - 3600
	}
	candles := make([]any, count)
	for i := range candles {
		epoch := last - int64(count-1-i)*3600
		candles[i] = map[string]any{"epoch": epoch, "open": 1, "high": 2, "low": 0.5, "close": 1.5}
	}
	return json.Marshal(map[string]any{"candles": candles})
}

func TestDerivPagesBack2000AtATime(t *testing.T) {
	var sent []map[string]any
	var mu sync.Mutex
	prev := newDerivConn
	newDerivConn = func() derivConn { return fakeDeriv{&mu, &sent} }
	defer func() { newDerivConn = prev }()
	ctx := context.Background()
	for _, s := range []string{"R_75", "1hz100v", "BOOM1000", "deriv:stpRNG"} {
		if r, err := Resolve(ctx, s); err != nil || r.Exchange != "DERIV" {
			t.Errorf("%s -> %+v %v", s, r, err)
		}
	}
	r := candles(t, "STPRNG", "1h", 4500)
	if r.Provider != "Deriv" || len(r.Candles) != 4500 {
		t.Fatalf("provider %q, %d bars", r.Provider, len(r.Candles))
	}
	for i := 1; i < len(r.Candles); i++ {
		if r.Candles[i].Time-r.Candles[i-1].Time != 3600 {
			t.Fatalf("pages don't join at bar %d", i)
		}
	}
	var counts []float64
	var first map[string]any
	for _, m := range sent {
		if m["ticks_history"] != nil {
			if first == nil {
				first = m
			}
			counts = append(counts, m["count"].(float64))
		}
	}
	if !reflect.DeepEqual(counts, []float64{2000, 2000, 500}) {
		t.Fatalf("page sizes %v", counts)
	}
	if first["ticks_history"] != "stpRNG" {
		t.Fatalf("sent %v; Deriv's own mixed-case name should go", first["ticks_history"])
	}
	if hits := Search(ctx, "vol 75"); len(hits) == 0 || hits[0].Symbol != "DERIV:R_75" {
		t.Fatalf("search: %v", hits)
	}
}

func TestIndiaSparkQuotes(t *testing.T) {
	if len(NSETickers) < 100 {
		t.Fatalf("%d NSE tickers", len(NSETickers))
	}
	found := false
	for _, r := range NSETickers {
		found = found || (r.Ticker == "RELIANCE" && r.Sector == "Energy")
	}
	if !found {
		t.Fatal("RELIANCE isn't in Energy")
	}
	rows := parseSpark([]byte(`{"spark":{"result":[
		{"symbol":"INFY.NS","response":[{"meta":{"regularMarketPrice":1130,"regularMarketChangePercent":2.41,"regularMarketVolume":14495556,"longName":"Infosys Limited"}}]},
		{"symbol":"GONE.NS","response":[{"meta":{}}]}]}}`))
	want := []sparkRow{{"INFY.NS", "Infosys Limited", 1130, 2.41, 14495556}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %+v", rows)
	}
}

func TestIndianTickersMayContainAmpersand(t *testing.T) {
	ctx := context.Background()
	if s, err := Resolve(ctx, "YAHOO:M&M.NS"); err != nil || s.ID != "YAHOO:M&M.NS" {
		t.Fatalf("M&M.NS -> %+v %v", s, err)
	}
	_, err := Resolve(ctx, "US:A&B")
	if err == nil || err.Error() != `"US:A&B" isn't a symbol` || errStatus(err) != 400 {
		t.Fatalf("US:A&B -> %v", err)
	}
}

func TestYahooFormingBarKeepsItsOpenTime(t *testing.T) {
	// Yahoo stamps the last 1m bar with the latest trade time (seen 25 Nov 2026), so every poll
	// looked like a new candle and the chart only caught up on refresh.
	const start = 1795617000 // 9:30 ET
	chart := func(ts ...int64) []byte {
		return []byte(fmt.Sprintf(`{"chart":{"result":[{"meta":{"currentTradingPeriod":{"regular":{"start":%d}}},
			"timestamp":[%d,%d,%d],"indicators":{"quote":[{"open":[1,2,3],"high":[1,2,3],"low":[1,2,3],"close":[1,2,3],"volume":[1,1,1]}]}}]}}`,
			start, ts[0], ts[1], ts[2]))
	}
	bars, err := parseYahoo(chart(start, start+60, start+131), "1m")
	if err != nil {
		t.Fatal(err)
	}
	var times []int64
	for _, b := range bars {
		times = append(times, b.Time)
	}
	if !reflect.DeepEqual(times, []int64{start, start + 60, start + 120}) {
		t.Fatalf("1m times %v", times)
	}
	h, _ := parseYahoo(chart(start, start+3600, start+4000), "1h")
	var got [][2]float64
	for _, b := range h {
		got = append(got, [2]float64{float64(b.Time), b.Close})
	}
	if !reflect.DeepEqual(got, [][2]float64{{start, 1}, {start + 3600, 3}}) {
		t.Fatalf("1h bars %v", got)
	}
}

// ---------- Go-only: offline mode and JavaScript number rules ----------

func TestOfflineServesFixtures(t *testing.T) {
	httpx.Offline = true
	defer func() { httpx.Offline = false }()
	ctx := context.Background()
	r := candles(t, "BTCUSDT", "1W", 20)
	if r.Provider != "fixture" || r.Symbol != "BINANCE:BTCUSDT" || len(r.Candles) != 20 || r.Notes == nil {
		t.Fatalf("offline chart: %q %q %d bars", r.Provider, r.Symbol, len(r.Candles))
	}
	rows, err := CryptoScreener(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(rows); !strings.Contains(string(raw), `"BINANCE:ETHUSDT"`) {
		t.Fatalf("crypto screener %s", raw)
	}
	if cal, err := EconomicCalendar(ctx); err != nil || cal == nil || len(cal) != 0 {
		t.Fatalf("calendar %v %v", cal, err)
	}
	q := GetQuotes(ctx, []string{"btc", "ETHUSDT"})
	if b, _ := json.Marshal(q); !strings.Contains(string(b), `"BINANCE:BTCUSDT":{"price":`) {
		t.Fatalf("quotes %s", b)
	}
}

// Offline mode serves the generated daily bars of btc-1d.json for every symbol.
func TestOfflineServesTheDailyFixture(t *testing.T) {
	httpx.Offline = true
	defer func() { httpx.Offline = false }()
	r := candles(t, "BTCUSDT", "1D", 1000)
	if r.Provider != "fixture" || len(r.Candles) != 1000 {
		t.Fatalf("offline chart: %q %d bars", r.Provider, len(r.Candles))
	}
	raw, err := os.ReadFile(filepath.Join(FixtureDir, "btc-1d.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want []struct {
		Time  int64
		Close float64
	}
	if err := json.Unmarshal(raw, &want); err != nil || len(want) != 1000 {
		t.Fatalf("fixture: %d rows, %v", len(want), err)
	}
	for i, c := range r.Candles {
		if c.Time != want[i].Time || c.Close != want[i].Close {
			t.Fatalf("bar %d: %d %v, want %d %v", i, c.Time, c.Close, want[i].Time, want[i].Close)
		}
	}
}

func TestJSNumberRules(t *testing.T) {
	for s, want := range map[string]float64{
		"": 0, "  42 ": 42, "1e3": 1000, "0x1A": 26, ".5": 0.5, "5.": 5, "-0.25": -0.25,
		"Infinity": math.Inf(1), "1e400": math.Inf(1),
	} {
		if got := jsNumber(s); got != want {
			t.Errorf("Number(%q) = %v, want %v", s, got, want)
		}
	}
	for _, s := range []string{"abc", "1,000", "inf", "NaN", "1_000", "0x"} {
		if got := jsNumber(s); !math.IsNaN(got) {
			t.Errorf("Number(%q) = %v, want NaN", s, got)
		}
	}
	for in, want := range map[string]float64{`"$1,234.50"`: 1234.5, `"-1.2%"`: -1.2, `"N/A"`: 0, `null`: 0, `12`: 12, `"12abc"`: 12} {
		if got := nqNum(json.RawMessage(in)); got != want {
			t.Errorf("num(%s) = %v, want %v", in, got, want)
		}
	}
	for v, want := range map[float64]string{7: "7", 1.5: "1.5", 1e-7: "1e-7", 1e21: "1e+21", -0.0: "0", 123456789012: "123456789012"} {
		if got := jsNumString(v); got != want {
			t.Errorf("String(%v) = %q, want %q", v, got, want)
		}
	}
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567"} {
		if got := commas(n); got != want {
			t.Errorf("toLocaleString(%d) = %q, want %q", n, got, want)
		}
	}
	for s, want := range map[string]int{"": 1500, "abc": 1500, "0": 1500, "-5": 10, "3": 10, "250": 250, "250.9": 250, "1e9": 50000, "Infinity": 50000} {
		if got := ParseLimit(s); got != want {
			t.Errorf("limit %q = %d, want %d", s, got, want)
		}
	}
}

func TestScanRowsReadsKlinesInPlace(t *testing.T) {
	raw := []byte(`[[1700000000000,"1.5","2","0.5","1.25","10",1,"x",[1,2],{"a":"]"}],[],["oops"], [3,null,true,false,"  7 "]]`)
	var rows [][]float64
	if err := scanRows(raw, 6, func(v []float64) { rows = append(rows, append([]float64(nil), v...)) }); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 || rows[0][0] != 1700000000000 || rows[0][4] != 1.25 || rows[0][5] != 10 {
		t.Fatalf("rows %v", rows)
	}
	if !math.IsNaN(rows[1][0]) || !math.IsNaN(rows[2][0]) || rows[3][1] != 0 || rows[3][2] != 1 || rows[3][4] != 7 || !math.IsNaN(rows[3][5]) {
		t.Fatalf("edge rows %v", rows[1:])
	}
	if err := scanRows([]byte(`[[1,2`), 2, func([]float64) {}); err == nil {
		t.Fatal("truncated JSON accepted")
	}
	if err := scanRows([]byte(`{"code":-1121}`), 2, func([]float64) { t.Fatal("row from an object") }); err != nil {
		t.Fatal(err)
	}
}

func TestNewYorkClock(t *testing.T) {
	// 2026-10-14 09:30 written as if UTC is 13:30 UTC (EDT); 2026-12-14 09:30 is 14:30 UTC (EST).
	edt := time.Date(2026, 10, 14, 9, 30, 0, 0, time.UTC).UnixMilli()
	est := time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC).UnixMilli()
	if got := nyWallToUtc(edt); got != edt+4*3600e3 {
		t.Errorf("EDT %d", got)
	}
	if got := nyWallToUtc(est); got != est+5*3600e3 {
		t.Errorf("EST %d", got)
	}
	if !inUsSession(time.Date(2026, 12, 14, 14, 30, 0, 0, time.UTC).Unix()) || inUsSession(time.Date(2026, 12, 14, 14, 29, 0, 0, time.UTC).Unix()) {
		t.Error("session edges in EST")
	}
}

func TestErrorsCarryNodeStatuses(t *testing.T) {
	ctx := context.Background()
	for raw, want := range map[string]string{
		"":                            "Empty symbol",
		"BTC/ETH*2":                   "Use one operator per spread, like BTCUSDT/ETHUSDT",
		"2 + 3":                       "A spread needs at least one symbol",
		strings.Repeat("Z", 50) + "!": `"` + strings.Repeat("Z", 40) + `" isn't a symbol`,
	} {
		_, err := Resolve(ctx, raw)
		if err == nil || err.Error() != want || errStatus(err) != 400 {
			t.Errorf("%q -> %v", raw, err)
		}
	}
	_, err := GetCandles(ctx, "BTCUSDT", "7x", 10)
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != 400 || he.Upstream {
		t.Errorf("bad timeframe -> %#v", err)
	}
	if _, err := GetSpread(ctx, "FX:EURUSD"); errStatus(err) != 400 {
		t.Errorf("spread on forex -> %v", err)
	}
}
