package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tradecraft/internal/cli"
	"tradecraft/internal/httpx"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
	"tradecraft/web"
)

// Offline on the bundled fixtures, as package cli's tests.

var repoRoot, testData string

func TestMain(m *testing.M) {
	httpx.Offline = true // read from QT_OFFLINE when the package loads, before TestMain runs
	os.Setenv("QT_OFFLINE", "1")
	os.Unsetenv("TRADECRAFT_URL")
	os.Unsetenv("TRADECRAFT_ROOT")
	wd, _ := os.Getwd()
	repoRoot = filepath.Clean(filepath.Join(wd, "..", "..", ".."))
	dir, err := os.MkdirTemp("", "tradecraft-mcp-test")
	if err != nil {
		panic(err)
	}
	testData = dir
	os.Setenv("QT_DATA_DIR", dir)
	store.DataDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func testPaths() cli.Paths { return cli.Paths{Root: repoRoot, DataDir: testData} }

// testLocal finds no app: the user's own may listen on the ports it would ask.
func testLocal() *cli.Local {
	l := cli.NewLocal(testPaths(), version.Short())
	l.FindApp = func(context.Context, string) string { return "" }
	return l
}

func clearAlerts(t *testing.T) {
	t.Helper()
	os.Remove(filepath.Join(testData, "alerts.json"))
	os.Remove(filepath.Join(testData, "alert-log.json"))
}

const emaCross = `{
  "indicators": { "fast": { "id": "ema", "params": { "length": 9 } }, "slow": { "id": "ema", "params": { "length": 21 } } },
  "entryLong": [{ "left": "fast", "op": "crossesAbove", "right": "slow" }],
  "exitLong": [{ "left": "fast", "op": "crossesBelow", "right": "slow" }],
  "stopLossPct": 5, "feePct": 0.1, "slippagePct": 0.05
}`

// connectMCP starts the MCP server on in-memory pipes and returns a connected client session
// (the client's Connect runs initialize).
func connectMCP(t *testing.T, b cli.Backend) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := NewMCPServer(b, testPaths()).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call runs a tool and decodes its JSON text into out. It fails the test on a tool error.
func call(t *testing.T, cs *mcp.ClientSession, name string, args any, out any) {
	t.Helper()
	text, isErr := callRaw(t, cs, name, args)
	if isErr {
		t.Fatalf("%s: tool error: %s", name, text)
	}
	if out != nil {
		if err := json.Unmarshal([]byte(text), out); err != nil {
			t.Fatalf("%s: %v in %s", name, err, text)
		}
	}
}

func callRaw(t *testing.T, cs *mcp.ClientSession, name string, args any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(res.Content) != 1 {
		t.Fatalf("%s: %d content blocks", name, len(res.Content))
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("%s: content is %T", name, res.Content[0])
	}
	return tc.Text, res.IsError
}

func TestMCPInitializeAndListTools(t *testing.T) {
	cs := connectMCP(t, testLocal())
	init := cs.InitializeResult()
	if init.ServerInfo.Name != "tradecraft" || init.Instructions == "" || init.Capabilities.Tools == nil {
		t.Fatalf("initialize: %+v", init)
	}
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if tool.Description == "" || tool.InputSchema == nil {
			t.Errorf("%s has no description or schema", tool.Name)
		}
		if s, _ := tool.InputSchema.(map[string]any); s["type"] != "object" {
			t.Errorf("%s: schema type %v", tool.Name, s["type"])
		}
		writes := tool.Name == "alerts_add" || tool.Name == "alerts_remove"
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint == writes {
			t.Errorf("%s: readOnlyHint should be %v", tool.Name, !writes)
		}
		for _, banned := range []string{"ptq", "order", "arm", "kill", "trade"} {
			if strings.Contains(tool.Name, banned) {
				t.Errorf("tool %s looks like it could trade", tool.Name)
			}
		}
	}
	sort.Strings(names)
	want := "alerts_add alerts_list alerts_remove backtest calendar compute_indicator financials get_candles get_quotes health list_indicators news resolve_symbol scan screener search_symbols"
	if strings.Join(names, " ") != want {
		t.Errorf("tools = %s\nwant    %s", strings.Join(names, " "), want)
	}
	// The raw tools still publish a useful schema.
	for _, tool := range res.Tools {
		if tool.Name == "backtest" {
			s := tool.InputSchema.(map[string]any)
			props := s["properties"].(map[string]any)
			if _, ok := props["strategy"]; !ok || !strings.Contains(tool.Description, "entryLong") {
				t.Errorf("backtest schema/description: %v", s)
			}
			req, _ := s["required"].([]any)
			if len(req) != 2 {
				t.Errorf("backtest required = %v, want symbol and strategy", req)
			}
		}
	}
}

func TestMCPMarketTools(t *testing.T) {
	cs := connectMCP(t, testLocal())

	var c cli.Candles
	call(t, cs, "get_candles", map[string]any{"symbol": "btc", "limit": 5}, &c)
	if c.Symbol != "BINANCE:BTCUSDT" || len(c.Rows) != 5 || len(c.Rows[0]) != 6 || c.Rows[4][0] != "2022-09-26" {
		t.Fatalf("get_candles: %+v", c)
	}
	call(t, cs, "get_candles", map[string]any{"symbol": "btc", "limit": 100000}, &c)
	if len(c.Rows) != 1000 {
		t.Errorf("get_candles caps at 1000 rows, got %d", len(c.Rows))
	}
	if _, isErr := callRaw(t, cs, "get_candles", map[string]any{"limit": 5}); !isErr {
		t.Error("get_candles without a symbol should be a tool error")
	}

	var q map[string]map[string]any
	call(t, cs, "get_quotes", map[string]any{"symbols": []string{"BTCUSDT"}}, &q)
	if len(q) != 1 {
		t.Errorf("get_quotes: %v", q)
	}

	var sym struct{ ID string }
	call(t, cs, "resolve_symbol", map[string]any{"symbol": "eth"}, &sym)
	if sym.ID != "BINANCE:ETHUSDT" {
		t.Errorf("resolve_symbol: %+v", sym)
	}

	var inds []cli.IndicatorSummary
	call(t, cs, "list_indicators", map[string]any{"query": "rsi"}, &inds)
	if len(inds) == 0 || inds[0].ID != "rsi" {
		t.Errorf("list_indicators: %+v", inds)
	}
	call(t, cs, "list_indicators", map[string]any{}, &inds)
	if len(inds) < 89 {
		t.Errorf("list_indicators lists %d, want at least the 89 built-ins", len(inds))
	}

	var comp cli.Computed
	call(t, cs, "compute_indicator", map[string]any{"indicator": "macd", "symbol": "btc", "params": map[string]any{"fast": 8}, "last": 4}, &comp)
	if len(comp.Rows) != 4 || comp.Params["fast"] != 8.0 || strings.Join(comp.Columns, ",") != "time,close,hist,macd,signal" {
		t.Errorf("compute_indicator: %+v", comp)
	}
	text, isErr := callRaw(t, cs, "compute_indicator", map[string]any{"indicator": "rsi", "symbol": "btc", "params": map[string]any{"len": 3}})
	if !isErr || !strings.Contains(text, "its inputs are length") {
		t.Errorf("unknown input: %v %s", isErr, text)
	}

	var scr struct {
		Total int              `json:"total"`
		Rows  []map[string]any `json:"rows"`
	}
	call(t, cs, "screener", map[string]any{"universe": "crypto", "sortBy": "volume", "limit": 1}, &scr)
	if scr.Total != 2 || len(scr.Rows) != 1 || scr.Rows[0]["ticker"] != "BTCUSDT" {
		t.Errorf("screener: %+v", scr)
	}
	if _, isErr := callRaw(t, cs, "screener", map[string]any{"universe": "moon"}); !isErr {
		t.Error("screener moon should be a tool error")
	}

	var cal struct {
		Kind string `json:"kind"`
		Rows []any  `json:"rows"`
	}
	call(t, cs, "calendar", map[string]any{}, &cal)
	if cal.Kind != "economic" || cal.Rows == nil {
		t.Errorf("calendar: %+v", cal)
	}

	var h map[string]any
	call(t, cs, "health", map[string]any{}, &h)
	if h["mode"] != "headless" || h["ok"] != true {
		t.Errorf("health: %v", h)
	}
}

func TestMCPBacktestAndScan(t *testing.T) {
	cs := connectMCP(t, testLocal())
	var strategy map[string]any
	json.Unmarshal([]byte(emaCross), &strategy)

	var bt cli.BacktestSummary
	call(t, cs, "backtest", map[string]any{"symbol": "btc", "strategy": strategy, "quantChecks": true, "maxTrades": 3}, &bt)
	if bt.Symbol != "BINANCE:BTCUSDT" || bt.Bars != 1000 || len(bt.Trades) != 3 || bt.TotalTrades < 3 || len(bt.QuantChecks) == 0 {
		t.Fatalf("backtest: %+v", bt)
	}
	if bt.Trades[0].Entry == "" || !strings.Contains(bt.Note, "last 3 of") {
		t.Errorf("trades: %+v, note %q", bt.Trades, bt.Note)
	}
	var stats map[string]any
	json.Unmarshal(bt.Stats, &stats)
	if _, ok := stats["netProfitPct"]; !ok {
		t.Errorf("stats: %v", stats)
	}

	// A strategy sent as a JSON string works too; a broken one is a tool error, not a crash.
	call(t, cs, "backtest", map[string]any{"symbol": "btc", "strategy": emaCross, "maxTrades": 0}, &bt)
	if len(bt.Trades) != 0 || bt.TotalTrades == 0 {
		t.Errorf("string strategy, maxTrades 0: %+v", bt)
	}
	text, isErr := callRaw(t, cs, "backtest", map[string]any{"symbol": "btc", "strategy": map[string]any{"entryLong": []any{map[string]any{"left": "nope", "op": ">", "right": 1}}}})
	if !isErr || text == "" {
		t.Errorf("bad strategy: %v %s", isErr, text)
	}
	if _, isErr := callRaw(t, cs, "backtest", map[string]any{"strategy": strategy}); !isErr {
		t.Error("backtest without a symbol should be a tool error")
	}

	var rows []cli.ScanRow
	call(t, cs, "scan", map[string]any{
		"symbols":    []string{"btc", "eth"},
		"indicators": map[string]any{"rsi": map[string]any{"id": "rsi", "params": map[string]any{"length": 14}}},
		"rules":      []any{map[string]any{"left": "rsi", "op": "<", "right": 101}},
	}, &rows)
	if len(rows) != 2 || !rows[0].Pass {
		t.Errorf("scan: %+v", rows)
	}
	var passing struct {
		Checked int   `json:"checked"`
		Passing []any `json:"passing"`
	}
	call(t, cs, "scan", map[string]any{"symbols": []string{"btc"}, "rules": []any{map[string]any{"left": "close", "op": ">", "right": 1e9}}, "onlyPassing": true}, &passing)
	if passing.Checked != 1 || len(passing.Passing) != 0 {
		t.Errorf("onlyPassing: %+v", passing)
	}
}

func TestMCPAlertTools(t *testing.T) {
	clearAlerts(t)
	cs := connectMCP(t, testLocal())
	var added struct {
		Alert struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		} `json:"alert"`
		Note string `json:"note"`
	}
	call(t, cs, "alerts_add", map[string]any{
		"symbol": "btc", "tf": "1h", "message": "test",
		"conditions": []any{map[string]any{"left": "close", "op": "crossesAbove", "right": 100000}},
	}, &added)
	if added.Alert.ID == "" || added.Alert.Message != "test" || !strings.Contains(added.Note, testData) {
		t.Fatalf("alerts_add: %+v", added)
	}
	text, isErr := callRaw(t, cs, "alerts_add", map[string]any{"symbol": "btc", "conditions": []any{map[string]any{"left": "close", "op": "~", "right": 1}}})
	if !isErr {
		t.Errorf("bad op should be a tool error: %s", text)
	}

	var list []map[string]any
	call(t, cs, "alerts_list", map[string]any{}, &list)
	if len(list) != 1 || list[0]["id"] != added.Alert.ID {
		t.Fatalf("alerts_list: %v", list)
	}
	var withHistory struct {
		Alerts  []any `json:"alerts"`
		History []any `json:"history"`
	}
	call(t, cs, "alerts_list", map[string]any{"history": true}, &withHistory)
	if len(withHistory.Alerts) != 1 || withHistory.History == nil {
		t.Errorf("alerts_list history: %+v", withHistory)
	}

	if text, isErr := callRaw(t, cs, "alerts_remove", map[string]any{"id": "nope"}); !isErr || !strings.Contains(text, "No alert") {
		t.Errorf("remove unknown: %v %s", isErr, text)
	}
	call(t, cs, "alerts_remove", map[string]any{"id": added.Alert.ID}, nil)
	call(t, cs, "alerts_list", map[string]any{}, &list)
	if len(list) != 0 {
		t.Errorf("after remove: %v", list)
	}
}

// TestRemoteBackend runs the same operations against a real TradeCraft server over HTTP.
func TestRemoteBackend(t *testing.T) {
	clearAlerts(t)
	srv := server.New(server.Config{Web: web.Files, CustomDir: testPaths().CustomDir(), Root: repoRoot})
	var sawWrite bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Header.Get("x-qt") == "1" {
			sawWrite = true
		}
		srv.ServeHTTP(w, r)
	}))
	defer ts.Close()
	b := cli.NewRemote(ts.URL)
	ctx := context.Background()

	c, err := cli.LoadCandles(ctx, b, "btc", "1D", 3)
	if err != nil || len(c.Candles) != 3 || c.Provider != "fixture" {
		t.Fatalf("candles: %v %+v", err, c)
	}
	raw, err := b.Backtest(ctx, cli.ObjJSON("symbol", "btc", "strategy", json.RawMessage(emaCross)))
	if err != nil {
		t.Fatal(err)
	}
	if s, err := cli.SummarizeBacktest(raw, 1); err != nil || s.Bars != 1000 {
		t.Fatalf("backtest: %v %+v", err, s)
	}
	if !sawWrite {
		t.Error("POST went without the x-qt header")
	}
	if _, err := b.Backtest(ctx, []byte(`{"symbol":"btc"}`)); err == nil || !strings.Contains(err.Error(), "Send { symbol") {
		t.Errorf("API errors come back as errors: %v", err)
	}

	cs := connectMCP(t, b)
	var h map[string]any
	call(t, cs, "health", map[string]any{}, &h)
	if h["mode"] != ts.URL || h["app"] != "tradecraft" {
		t.Errorf("health: %v", h)
	}
	var added map[string]any
	call(t, cs, "alerts_add", map[string]any{"symbol": "btc", "conditions": []any{map[string]any{"left": "close", "op": ">", "right": 1}}}, &added)
	id, _ := added["id"].(string)
	if id == "" {
		t.Fatalf("alerts_add over HTTP: %v", added)
	}
	call(t, cs, "alerts_remove", map[string]any{"id": id}, nil)
	var list []any
	call(t, cs, "alerts_list", map[string]any{}, &list)
	if len(list) != 0 {
		t.Errorf("alerts after remove: %v", list)
	}
}

// capBackend returns more rows and trades than the MCP tools pass on.
type capBackend struct{ *cli.Local }

func (capBackend) Screener(ctx context.Context, u string) (json.RawMessage, error) {
	var rows []map[string]any
	for i := range 300 {
		rows = append(rows, map[string]any{"ticker": fmt.Sprint("T", i), "changePct": float64(i)})
	}
	return json.Marshal(rows)
}

func (capBackend) Calendar(ctx context.Context) (json.RawMessage, error) {
	var rows []map[string]any
	for i := range 300 {
		rows = append(rows, map[string]any{"title": fmt.Sprint("E", i), "impact": "High"})
	}
	return json.Marshal(rows)
}

func (capBackend) Backtest(ctx context.Context, body []byte) (json.RawMessage, error) {
	var trades []map[string]any
	for i := range 300 {
		trades = append(trades, map[string]any{"side": "long", "entryTime": 86400 * i, "exitTime": 86400*i + 1})
	}
	return json.Marshal(map[string]any{"symbol": "X", "tf": "1D", "bars": 1, "stats": map[string]any{}, "trades": trades})
}

func TestMCPOutputCaps(t *testing.T) {
	cs := connectMCP(t, capBackend{testLocal()})
	var sc struct {
		Total     int   `json:"total"`
		Truncated bool  `json:"truncated"`
		Rows      []any `json:"rows"`
	}
	call(t, cs, "screener", map[string]any{"universe": "crypto", "limit": 1000}, &sc)
	if len(sc.Rows) != 200 || sc.Total != 300 || !sc.Truncated {
		t.Errorf("screener: %d rows of %d, truncated %v", len(sc.Rows), sc.Total, sc.Truncated)
	}
	sc.Truncated = false
	call(t, cs, "calendar", map[string]any{"limit": 1000}, &sc)
	if len(sc.Rows) != 200 || sc.Total != 300 || !sc.Truncated {
		t.Errorf("calendar: %d rows of %d, truncated %v", len(sc.Rows), sc.Total, sc.Truncated)
	}
	var bt struct {
		TotalTrades int   `json:"totalTrades"`
		Truncated   bool  `json:"truncated"`
		Trades      []any `json:"trades"`
	}
	call(t, cs, "backtest", map[string]any{"symbol": "x", "strategy": json.RawMessage(emaCross), "maxTrades": 500}, &bt)
	if len(bt.Trades) != 200 || bt.TotalTrades != 300 || !bt.Truncated {
		t.Errorf("backtest: %d trades of %d, truncated %v", len(bt.Trades), bt.TotalTrades, bt.Truncated)
	}

	cs = connectMCP(t, testLocal())
	var c struct {
		Truncated bool  `json:"truncated"`
		Rows      []any `json:"rows"`
	}
	call(t, cs, "get_candles", map[string]any{"symbol": "btc", "limit": 5000}, &c)
	if len(c.Rows) != 1000 || !c.Truncated {
		t.Errorf("get_candles: %d rows, truncated %v", len(c.Rows), c.Truncated)
	}
}

func TestMCPRawToolsCheckRequiredFields(t *testing.T) {
	cs := connectMCP(t, testLocal())
	ind := map[string]any{"rsi": map[string]any{"id": "rsi"}}
	rule := map[string]any{"left": "close", "op": ">", "right": 1}
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"scan", map[string]any{"symbols": []string{"btc", "eth"}, "indicators": ind}, "rules"},
		{"scan", map[string]any{"symbols": []string{"btc"}, "rules": []any{}}, "rules"},
		{"scan", map[string]any{"symbols": []string{"btc"}, "rules": nil}, "rules"},
		{"scan", map[string]any{"rules": []any{rule}}, "symbols"},
		{"scan", map[string]any{"symbols": []string{"btc"}, "rules": []any{map[string]any{"left": "close", "op": ">"}}}, "right"},
		{"backtest", map[string]any{"symbol": "btc"}, "strategy"},
		{"backtest", map[string]any{"strategy": json.RawMessage(emaCross)}, "symbol"},
		{"backtest", map[string]any{"symbol": "btc", "strategy": json.RawMessage(emaCross), "limit": "many"}, "limit"},
		{"alerts_add", map[string]any{"symbol": "btc"}, "conditions"},
		{"alerts_add", map[string]any{"symbol": "btc", "conditions": []any{rule, rule, rule, rule, rule, rule}}, "conditions"},
	} {
		text, isErr := callRaw(t, cs, c.tool, c.args)
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s %v: error %v %s; want an error naming %s", c.tool, c.args, isErr, text, c.want)
		}
	}
	// A strategy sent as a JSON string still works.
	var bt map[string]any
	call(t, cs, "backtest", map[string]any{"symbol": "btc", "strategy": emaCross}, &bt)
}

func TestMCPComputeChecksParams(t *testing.T) {
	cs := connectMCP(t, testLocal())
	for _, c := range []struct {
		params map[string]any
		want   string
	}{
		{map[string]any{"length": "abc"}, "must be a number"},
		{map[string]any{"length": -5}, "at least 1"},
		{map[string]any{"length": 2.5}, "whole number"},
		{map[string]any{"source": "bogus"}, "must be one of"},
		{map[string]any{"source": 3}, "must be one of"},
		{map[string]any{"nope": 1}, `no input "nope"`},
	} {
		text, isErr := callRaw(t, cs, "compute_indicator", map[string]any{"indicator": "rsi", "symbol": "btc", "params": c.params, "last": 1})
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%v: %v %s; want %q", c.params, isErr, text, c.want)
		}
	}
	var res struct {
		Params map[string]any `json:"params"`
	}
	call(t, cs, "compute_indicator", map[string]any{"indicator": "rsi", "symbol": "btc", "params": map[string]any{"length": "21", "source": "hl2"}, "last": 1}, &res)
	if res.Params["length"] != 21.0 || res.Params["source"] != "hl2" {
		t.Errorf("numbers as text: %v", res.Params)
	}
}

func TestMCPWebhooksNeedOptIn(t *testing.T) {
	clearAlerts(t)
	rule := []any{map[string]any{"left": "close", "op": ">", "right": 1}}
	schemaHasWebhook := func(cs *mcp.ClientSession) bool {
		res, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range res.Tools {
			if tool.Name == "alerts_add" {
				b, _ := json.Marshal(tool.InputSchema)
				return strings.Contains(string(b), `"webhook"`)
			}
		}
		t.Fatal("no alerts_add tool")
		return false
	}

	t.Setenv(allowHooks, "")
	cs := connectMCP(t, testLocal())
	if schemaHasWebhook(cs) {
		t.Error("alerts_add offers a webhook without the opt-in")
	}
	text, isErr := callRaw(t, cs, "alerts_add", map[string]any{"symbol": "btc", "conditions": rule, "webhook": "https://example.com/hook"})
	if !isErr || !strings.Contains(text, allowHooks) {
		t.Errorf("webhook without opt-in: %v %s", isErr, text)
	}

	t.Setenv(allowHooks, "1")
	old := lookupIP
	lookupIP = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		switch host {
		case "hooks.example":
			return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
		case "intranet.example":
			return []net.IPAddr{{IP: net.ParseIP("10.1.2.3")}}, nil
		}
		return nil, fmt.Errorf("no such host")
	}
	defer func() { lookupIP = old }()
	cs = connectMCP(t, testLocal())
	if !schemaHasWebhook(cs) {
		t.Error("the opt-in should offer webhook")
	}
	for _, bad := range []string{
		"http://127.0.0.1:3777/api/shutdown", "http://localhost:3777/x", "http://[::1]/x", "http://10.0.0.5/x",
		"http://192.168.1.1/x", "http://172.16.0.1/x", "http://169.254.169.254/latest", "http://0.0.0.0:3777/",
		"http://100.64.0.1/", "https://intranet.example/hook", "ftp://example.com/x",
	} {
		if text, isErr := callRaw(t, cs, "alerts_add", map[string]any{"symbol": "btc", "conditions": rule, "webhook": bad}); !isErr {
			t.Errorf("%s accepted: %s", bad, text)
		}
	}
	for _, good := range []string{"https://hooks.example/abc", "https://93.184.216.34/hook"} {
		if text, isErr := callRaw(t, cs, "alerts_add", map[string]any{"symbol": "btc", "conditions": rule, "webhook": good}); isErr {
			t.Errorf("%s refused: %s", good, text)
		}
	}
	clearAlerts(t)
}
