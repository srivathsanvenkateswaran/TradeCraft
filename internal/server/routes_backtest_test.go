package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/httpx"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/providers"
	"tradecraft/internal/quant"
	"tradecraft/internal/series"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// testServer runs the real server offline (every symbol serves the BTC daily fixture, as
// QT_OFFLINE=1 does for the Node tests) with a fresh data folder and the alert loop stopped.
func testServer(t *testing.T) (*httptest.Server, func(method, path, body string) (int, []byte)) {
	t.Helper()
	httpx.Offline = true
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	t.Cleanup(func() { httpx.Offline = false; store.DataDir = oldDir })
	m := alerts.Default()
	m.Load()
	s := server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}, Root: root})
	m.Stop() // checks run when the tests ask
	// The paper engine's orders subscribe the hub, whose pollers read the sources' globals: they end first.
	t.Cleanup(func() { s.Hub().Close(); <-s.Hub().Done() })
	t.Cleanup(func() {
		// The manager is the process's: alerts left on would be subscribed by the next test's server.
		for _, a := range m.List() {
			id, _ := a.Get("id")
			m.Remove(id.(string))
		}
	})
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	do := func(method, path, body string) (int, []byte) {
		t.Helper()
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, rd)
		if method != "GET" {
			req.Header.Set("x-qt", "1")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, b
	}
	return srv, do
}

func errorOf(b []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	json.Unmarshal(b, &e)
	return e.Error
}

func TestBacktestRoute(t *testing.T) {
	srv, do := testServer(t)
	ema, _ := backtest.Marshal(backtest.Example("EMA cross (9/21)"))
	req, _ := http.NewRequest("POST", srv.URL+"/api/backtest", strings.NewReader(`{}`))
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 403 {
		t.Errorf("no x-qt header: %d", res.StatusCode)
	}
	for body, want := range map[string]string{
		`{}`:                                 "Send { symbol, tf, strategy: { indicators, entryLong, exitLong, ... } }",
		`{"symbol":"BTCUSDT"}`:               "Send { symbol, tf, strategy: { indicators, entryLong, exitLong, ... } }",
		`{"symbol":"BTCUSDT","strategy":[]}`: "Send { symbol, tf, strategy: { indicators, entryLong, exitLong, ... } }",
		`[1]`:                                "The request body must be a JSON object",
		`{"symbol":`:                         "The request body isn't valid JSON",
		`{"symbol":"BTCUSDT","strategy":{"entryLong":[{"left":"nope","op":">","right":1}]}}`: `Unknown operand "nope". Define it under indicators or use a price field or number.`,
	} {
		if st, b := do("POST", "/api/backtest", body); st != 400 || errorOf(b) != want {
			t.Errorf("%s: %d %s", body, st, b)
		}
	}
	if st, b := do("POST", "/api/backtest", `{"symbol":"BTCUSDT","tf":"7x","strategy":{}}`); st != 400 || !strings.Contains(errorOf(b), "Bad timeframe") {
		t.Errorf("bad timeframe: %d %s", st, b)
	}

	st, b := do("POST", "/api/backtest", `{"symbol":"BTCUSDT","limit":"300","strategy":`+string(ema)+`}`)
	if st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	// The same test run directly on the same bars gives the same stats and trades, in the JS shape.
	chart, err := providers.GetCandles(context.Background(), "BTCUSDT", "1D", 300)
	if err != nil {
		t.Fatal(err)
	}
	direct, _ := backtest.Backtest(chart.Candles, backtest.Example("EMA cross (9/21)"), backtest.Options{})
	stats, _ := jsonx.Marshal(direct.Stats)
	trades, _ := jsonx.Marshal(direct.Trades)
	open, _ := jsonx.Marshal(direct.Open)
	want := fmt.Sprintf(`{"symbol":"%s","tf":"1D","provider":"fixture","bars":300,"from":%d,"to":%d,"stats":%s,"trades":%s,"openTrade":%s}`,
		chart.Symbol, chart.Candles[0].Time, chart.Candles[len(chart.Candles)-1].Time, stats, trades, open)
	if string(b) != want {
		t.Errorf("\n got %s\nwant %s", clip(b), clip([]byte(want)))
	}

	// equity and quant checks on request
	st, b = do("POST", "/api/backtest", `{"symbol":"BTCUSDT","equity":1,"quantChecks":true,"strategy":`+string(ema)+`}`)
	if st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	var r struct {
		Bars        int               `json:"bars"`
		Equity      []json.RawMessage `json:"equity"`
		QuantChecks map[string]json.RawMessage
	}
	json.Unmarshal(b, &r)
	if len(r.Equity) != r.Bars {
		t.Errorf("%d equity points for %d bars", len(r.Equity), r.Bars)
	}
	q, _ := quant.QuantChecks(mustCandles(t, "BTCUSDT", "1D", 1500), backtest.Example("EMA cross (9/21)"), quant.Options{})
	if string(r.QuantChecks["passed"]) != fmt.Sprint(q.Passed) || string(r.QuantChecks["total"]) != "5" {
		t.Errorf("quantChecks %s", b[strings.Index(string(b), `"quantChecks"`):])
	}
	if i := strings.Index(string(b), `"quantChecks":{"passed":`); i < 0 || !strings.Contains(string(b[i:]), `,"total":5,"gates":[{"label":"Walk-forward","value":"`) {
		t.Errorf("quantChecks shape: %s", clip(b[strings.Index(string(b), `"quantChecks"`):]))
	}
	wf, _ := jsonx.Marshal(q.WalkForward)
	mc, _ := jsonx.Marshal(q.MonteCarlo)
	if !strings.HasSuffix(string(b), `"walkForward":`+string(wf)+`,"monteCarlo":`+string(mc)+`}}`) {
		t.Errorf("walkForward/monteCarlo differ from QuantChecks")
	}

	// the bar magnifier fetches lower-timeframe bars and says how many bars they covered
	mag := with(t, backtest.Example("EMA cross (9/21)"), `{"intrabar":"magnifier","stopLossPct":2}`)
	ms, _ := backtest.Marshal(mag)
	st, b = do("POST", "/api/backtest", `{"symbol":"BTCUSDT","limit":200,"strategy":`+string(ms)+`}`)
	if st != 200 || !strings.Contains(string(b), `"fills":"Bar magnifier: lower-timeframe bars inside `) {
		t.Errorf("magnifier: %d %s", st, clip(b))
	}
}

func mustCandles(t *testing.T, symbol, tf string, limit int) []series.Candle {
	t.Helper()
	c, err := providers.GetCandles(context.Background(), symbol, tf, limit)
	if err != nil {
		t.Fatal(err)
	}
	return c.Candles
}

func with(t *testing.T, s *backtest.Object, patch string) *backtest.Object {
	t.Helper()
	v, err := backtest.Decode([]byte(patch))
	if err != nil {
		t.Fatal(err)
	}
	c := s.Clone()
	p := v.(*backtest.Object)
	for _, k := range p.Keys() {
		x, _ := p.Get(k)
		c.Set(k, x)
	}
	return c
}

func clip(b []byte) string {
	if len(b) > 400 {
		return string(b[:400]) + "..."
	}
	return string(b)
}

func TestScanRoute(t *testing.T) {
	_, do := testServer(t)
	for _, body := range []string{`{}`, `{"symbols":"BTCUSDT"}`, `{"symbols":[],"rules":{}}`} {
		if st, b := do("POST", "/api/scan", body); st != 400 || errorOf(b) != "Send { symbols: [...], rules: [...] }" {
			t.Errorf("%s: %d %s", body, st, b)
		}
	}
	if st, b := do("POST", "/api/scan", `{"symbols":["BTCUSDT"],"rules":null}`); st != 200 || !strings.HasPrefix(string(b), `[{"symbol":"BTCUSDT","pass":true,"passes":[],"close":`) {
		t.Errorf("no rules: %d %s", st, b)
	}
	st, b := do("POST", "/api/scan", `{"symbols":["BTCUSDT","A B?C","ETHUSDT"],"tf":"1D","indicators":{"rsi":{"id":"rsi"}},
		"rules":[{"left":"close","op":">","right":1},{"left":"rsi","op":"<","right":0}]}`)
	if st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	var rows []map[string]any
	json.Unmarshal(b, &rows)
	if len(rows) != 3 || rows[0]["symbol"] != "BTCUSDT" || rows[0]["pass"] != false || fmt.Sprint(rows[0]["passes"]) != "[true false]" || rows[0]["close"] == nil {
		t.Errorf("rows %s", b)
	}
	if rows[1]["symbol"] != "A B?C" || rows[1]["error"] == nil || len(rows[1]) != 2 {
		t.Errorf("a bad symbol is an error row: %v", rows[1])
	}
	if rows[2]["symbol"] != "ETHUSDT" {
		t.Errorf("rows keep their order: %v", rows[2])
	}
	_, b = do("POST", "/api/scan", `{"symbols":["BTCUSDT"],"rules":[{"left":"nope","op":">","right":1}]}`)
	if string(b) != `[{"symbol":"BTCUSDT","error":"Unknown operand \"nope\". Define it under indicators or use a price field or number."}]` {
		t.Errorf("error rows: %s", b)
	}
	// a symbol is echoed as it was sent
	if _, b = do("POST", "/api/scan", `{"symbols":[7],"rules":[]}`); !strings.HasPrefix(string(b), `[{"symbol":7,`) {
		t.Errorf("symbol 7: %s", b)
	}
	many := make([]string, 160)
	for i := range many {
		many[i] = `"BTCUSDT"`
	}
	_, b = do("POST", "/api/scan", `{"symbols":[`+strings.Join(many, ",")+`],"rules":[]}`)
	json.Unmarshal(b, &rows)
	if len(rows) != 150 {
		t.Errorf("%d rows, the cap is 150", len(rows))
	}
}

// A futures contract's backtest counts its point value: ES's trades are in contracts of 50 a point, a
// fiftieth of the units the same bars give a symbol of 1 a point, for the same money.
func TestBacktestRouteCountsPointValue(t *testing.T) {
	_, do := testServer(t)
	ema, _ := backtest.Marshal(backtest.Example("EMA cross (9/21)"))
	type reply struct {
		Symbol string `json:"symbol"`
		Stats  struct {
			NetProfit float64 `json:"netProfit"`
			Fees      string  `json:"feesAndSlippage"`
		} `json:"stats"`
		Trades []struct {
			Qty        float64 `json:"qty"`
			PnL        float64 `json:"pnl"`
			PointValue float64 `json:"pointValue"`
		} `json:"trades"`
	}
	run := func(symbol string) reply {
		st, b := do("POST", "/api/backtest", `{"symbol":"`+symbol+`","limit":300,"strategy":`+string(ema)+`}`)
		if st != 200 {
			t.Fatalf("%s: %d %s", symbol, st, b)
		}
		var r reply
		json.Unmarshal(b, &r)
		return r
	}
	es, us := run("CME_MINI:ES1!"), run("NASDAQ:AAPL")
	if !strings.HasSuffix(es.Symbol, ":ES1!") || len(es.Trades) == 0 || len(es.Trades) != len(us.Trades) {
		t.Fatalf("ES %+v, AAPL %+v", es, us)
	}
	if es.Trades[0].PointValue != 50 || us.Trades[0].PointValue != 0 {
		t.Errorf("point values %v and %v", es.Trades[0].PointValue, us.Trades[0].PointValue)
	}
	if q := es.Trades[0].Qty * 50; q < us.Trades[0].Qty*(1-1e-9) || q > us.Trades[0].Qty*(1+1e-9) {
		t.Errorf("ES's first trade is %v contracts, AAPL's %v shares", es.Trades[0].Qty, us.Trades[0].Qty)
	}
	if !strings.Contains(es.Stats.Fees, "50 a point") {
		t.Errorf("the costs line is %q", es.Stats.Fees)
	}
}
