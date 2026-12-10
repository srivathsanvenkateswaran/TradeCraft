package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tradecraft/internal/server"
	"tradecraft/web"
)

// connectMCP starts the MCP server on in-memory pipes and returns a connected client session
// (the client's Connect runs initialize).
func connectMCP(t *testing.T, b Backend) *mcp.ClientSession {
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

	var c Candles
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

	var inds []indicatorSummary
	call(t, cs, "list_indicators", map[string]any{"query": "rsi"}, &inds)
	if len(inds) == 0 || inds[0].ID != "rsi" {
		t.Errorf("list_indicators: %+v", inds)
	}
	call(t, cs, "list_indicators", map[string]any{}, &inds)
	if len(inds) < 89 {
		t.Errorf("list_indicators lists %d, want at least the 89 built-ins", len(inds))
	}

	var comp Computed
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

	var bt BacktestSummary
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

	var rows []scanRow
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
	b := NewRemote(ts.URL)
	ctx := context.Background()

	c, err := loadCandles(ctx, b, "btc", "1D", 3)
	if err != nil || len(c.Candles) != 3 || c.Provider != "fixture" {
		t.Fatalf("candles: %v %+v", err, c)
	}
	raw, err := b.Backtest(ctx, objJSON("symbol", "btc", "strategy", json.RawMessage(emaCross)))
	if err != nil {
		t.Fatal(err)
	}
	if s, err := summarizeBacktest(raw, 1); err != nil || s.Bars != 1000 {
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
