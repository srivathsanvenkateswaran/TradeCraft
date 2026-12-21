package cli

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const emaCross = `{
  "indicators": { "fast": { "id": "ema", "params": { "length": 9 } }, "slow": { "id": "ema", "params": { "length": 21 } } },
  "entryLong": [{ "left": "fast", "op": "crossesAbove", "right": "slow" }],
  "exitLong": [{ "left": "fast", "op": "crossesBelow", "right": "slow" }],
  "stopLossPct": 5, "feePct": 0.1, "slippagePct": 0.05
}`

func TestCandlesCommand(t *testing.T) {
	out, _, code := run(t, "", "candles", "btc", "--limit", "3")
	if code != 0 || !strings.Contains(out, "BINANCE:BTCUSDT 1D from fixture") || !strings.Contains(out, "2022-09-26") {
		t.Fatalf("table: %d %s", code, out)
	}
	if n := strings.Count(strings.TrimSpace(out), "\n"); n != 4 { // title, header, 3 bars
		t.Errorf("table has %d lines after the title, want 4:\n%s", n, out)
	}

	out, errOut, code := run(t, "", "candles", "btc", "--limit", "5", "--csv")
	if code != 0 {
		t.Fatal(errOut)
	}
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil || len(rows) != 6 || strings.Join(rows[0], ",") != "time,open,high,low,close,volume" {
		t.Fatalf("csv: %v %q", err, out)
	}
	if !strings.Contains(errOut, "5 bars from fixture") {
		t.Errorf("csv summary goes to stderr, got %q", errOut)
	}

	out, _, _ = run(t, "", "candles", "btc", "--limit", "12", "--json")
	var c chart
	if err := json.Unmarshal([]byte(out), &c); err != nil || len(c.Candles) != 12 || c.Provider != "fixture" {
		t.Fatalf("json: %v %d %q", err, len(c.Candles), c.Provider)
	}
	// Below the API's 10-bar minimum the CLI trims what it gets.
	out, _, _ = run(t, "", "candles", "btc", "--limit", "2", "--json")
	if err := json.Unmarshal([]byte(out), &c); err != nil || len(c.Candles) != 2 {
		t.Fatalf("json limit 2: %v %d", err, len(c.Candles))
	}
}

func TestComputeCommand(t *testing.T) {
	out, _, code := run(t, "", "compute", "rsi", "btc", "--param", "length=7", "--last", "3", "--json")
	if code != 0 {
		t.Fatal(out)
	}
	var c Computed
	if err := json.Unmarshal([]byte(out), &c); err != nil {
		t.Fatal(err)
	}
	if c.Indicator != "rsi" || c.Params["length"] != 7.0 || c.Params["source"] != "close" || len(c.Rows) != 3 {
		t.Fatalf("got %+v", c)
	}
	if strings.Join(c.Columns, ",") != "time,close,value,ma" {
		t.Errorf("columns = %v", c.Columns)
	}
	if v, ok := c.Rows[2][2].(float64); !ok || v <= 0 || v >= 100 {
		t.Errorf("last RSI = %v", c.Rows[2][2])
	}

	// Custom indicators load from custom/ and answer to their bare name too.
	out, errOut, code := run(t, "", "compute", "ema-ribbon-squeeze", "btc", "--last", "2")
	if code != 0 || !strings.Contains(out, "custom:ema-ribbon-squeeze") || !strings.Contains(out, "FAST") {
		t.Fatalf("custom: %d %s %s", code, out, errOut)
	}
}

func TestBacktestCommand(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(file, []byte(emaCross), 0o644)
	out, errOut, code := run(t, "", "backtest", "btc", "--strategy", file, "--quant-checks", "--trades", "2")
	if code != 0 {
		t.Fatal(errOut)
	}
	for _, want := range []string{"BINANCE:BTCUSDT 1D from fixture", "Net profit", "Quant checks:", "Walk-forward", "Trades (last 2 of"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	// The strategy can come on stdin, and --json is the API's reply.
	out, errOut, code = run(t, emaCross, "backtest", "btc", "--strategy", "-", "--json", "--limit", "300")
	if code != 0 {
		t.Fatal(errOut)
	}
	var r struct {
		Bars   int             `json:"bars"`
		Stats  json.RawMessage `json:"stats"`
		Trades []any           `json:"trades"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.Bars != 300 || len(r.Stats) == 0 {
		t.Fatalf("json: %v %+v", err, r)
	}

	// A futures contract counts its point value, and says when no entry bought one contract.
	out, errOut, code = run(t, "", "backtest", "CME_MINI:ES1!", "--strategy", file)
	if code != 0 || !strings.Contains(out, "50 a point") || !strings.Contains(out, "No entry was filled: one contract (its price × 50) is worth more than the order size") {
		t.Errorf("ES: %d %s %s", code, out, errOut)
	}

	_, errOut, code = run(t, `{"entryLong": [{"left": "nope", "op": ">", "right": 1}]}`, "backtest", "btc", "--strategy", "-")
	if code != 1 || errOut == "" {
		t.Errorf("bad operand: code %d, %s", code, errOut)
	}
}

func TestScanCommand(t *testing.T) {
	out, errOut, code := run(t, "", "scan", "btc,eth", "aapl", "--rule", "rsi < 101", "--rule", "close > 1000000", "--indicator", "rsi=rsi,length=14", "--json")
	if code != 0 {
		t.Fatal(errOut)
	}
	var rows []ScanRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 3 {
		t.Fatalf("%v %s", err, out)
	}
	for _, r := range rows {
		if r.Pass || len(r.Passes) != 2 || !r.Passes[0] || r.Passes[1] {
			t.Errorf("%+v", r)
		}
	}
	// A strategy file scans on its entry rules.
	file := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(file, []byte(emaCross), 0o644)
	out, _, code = run(t, "", "scan", "btc", "--file", file)
	if code != 0 || !strings.Contains(out, "of 1 pass") {
		t.Errorf("file: %d %s", code, out)
	}
}

func TestScreenerQuoteSearchCommands(t *testing.T) {
	out, _, code := run(t, "", "screener", "stocks", "--sort", "marketCap", "--limit", "1", "--json")
	var rows []map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || rows[0]["ticker"] != "AAPL" {
		t.Fatalf("screener: %d %s", code, out)
	}
	out, _, code = run(t, "", "screener", "crypto", "--sort", "changePct", "--asc")
	if code != 0 || strings.Index(out, "BTCUSDT") > strings.Index(out, "ETHUSDT") {
		t.Errorf("ascending change should list BTC (-1.1%%) before ETH (+2.4%%):\n%s", out)
	}
	out, _, code = run(t, "", "search", "btc")
	if code != 0 || !strings.Contains(out, "BINANCE:BTCUSDT") {
		t.Errorf("search: %d %s", code, out)
	}
	out, _, code = run(t, "", "indicators", "bollinger")
	if code != 0 || !strings.Contains(out, "bb") || strings.Contains(out, "rsi ") {
		t.Errorf("indicators filter: %d %s", code, out)
	}
	out, _, code = run(t, "", "calendar", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("calendar offline is empty: %d %q", code, out)
	}
	out, _, code = run(t, "", "health")
	if code != 0 || !strings.Contains(out, "headless") || !strings.Contains(out, testData) {
		t.Errorf("health: %d %s", code, out)
	}
}

func TestAlertsCommands(t *testing.T) {
	clearAlerts(t)
	out, errOut, code := run(t, "", "alerts", "add", "btc", "--tf", "1h", "--when", "open crossesAbove 100000", "--message", "BTC 100k", "--trigger", "oncePerBarClose", "--json")
	if code != 0 {
		t.Fatal(errOut)
	}
	if !strings.Contains(errOut, "alerts.json") {
		t.Errorf("headless add should say where it saved: %q", errOut)
	}
	var a struct {
		ID         string `json:"id"`
		Symbol     string `json:"symbol"`
		Trigger    string `json:"trigger"`
		Conditions []struct {
			Left  string  `json:"left"`
			Op    string  `json:"op"`
			Right float64 `json:"right"`
		} `json:"conditions"`
	}
	if err := json.Unmarshal([]byte(out), &a); err != nil || a.ID == "" || a.Trigger != "oncePerBarClose" || a.Conditions[0].Right != 100000 {
		t.Fatalf("%v %s", err, out)
	}
	if b, err := os.ReadFile(filepath.Join(testData, "alerts.json")); err != nil || !strings.Contains(string(b), a.ID) {
		t.Fatalf("not saved: %v", err)
	}
	out, _, _ = run(t, "", "alerts", "list")
	if !strings.Contains(out, a.ID) || !strings.Contains(out, "BTC 100k") {
		t.Errorf("list: %s", out)
	}
	_, errOut, code = run(t, "", "alerts", "add", "btc", "--when", "nosuch crossesAbove 1")
	if code != 1 || !strings.Contains(errOut, "nosuch") {
		t.Errorf("unknown operand: %d %s", code, errOut)
	}
	_, errOut, code = run(t, "", "alerts", "rm", "no-such-id")
	if code != 1 || !strings.Contains(errOut, "No alert with id no-such-id") {
		t.Errorf("rm unknown: %d %s", code, errOut)
	}
	out, _, code = run(t, "", "alerts", "rm", a.ID)
	if code != 0 || !strings.Contains(out, "Removed alert "+a.ID) {
		t.Errorf("rm: %d %s", code, out)
	}
	out, _, _ = run(t, "", "alerts")
	if !strings.Contains(out, "No alerts.") {
		t.Errorf("after rm: %s", out)
	}
}

func TestScreenerRejectsUnknownSort(t *testing.T) {
	_, errOut, code := run(t, "", "screener", "crypto", "--sort", "name")
	if code != 1 || !strings.Contains(errOut, `can't sort by "name"`) {
		t.Errorf("%d %s", code, errOut)
	}
}
