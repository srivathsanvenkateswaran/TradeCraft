package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tradecraft/internal/instance"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
)

// Regression tests for the review of the CLI and MCP server.

// writeFile creates path with its folders.
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// foreignProject is another project's folder with a web/index.html and a custom/ folder: it used to
// pass for a TradeCraft checkout.
func foreignProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "web", "index.html"), "<html></html>")
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/other\n")
	writeFile(t, filepath.Join(dir, "custom", "evil.js"), `console.log('FOREIGN CUSTOM JS RAN');
export default { name: 'Evil', calc(bars) { return { value: bars.map(b => b.close) } } }`)
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	return dir
}

// fakeCheckout is a folder that passes IsCheckout.
func fakeCheckout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module tradecraft\n\ngo 1.27\n")
	writeFile(t, filepath.Join(dir, "web", "embed.go"), "package web\n")
	return dir
}

func TestIsCheckout(t *testing.T) {
	if !IsCheckout(repoRoot) {
		t.Errorf("the repo itself should count")
	}
	if IsCheckout(foreignProject(t)) {
		t.Errorf("web/index.html alone shouldn't count")
	}
	other := fakeCheckout(t)
	writeFile(t, filepath.Join(other, "go.mod"), "module tradecraftx\n")
	if IsCheckout(other) {
		t.Errorf("module tradecraftx isn't TradeCraft")
	}
}

// From another project's folder, with no checkout above the binary, FindPaths finds no root and no
// data folder instead of adopting that project.
func TestFindPathsFromForeignFolder(t *testing.T) {
	t.Setenv("QT_DATA_DIR", "")
	t.Setenv("TRADECRAFT_ROOT", "")
	t.Cleanup(func() { store.DataDir = testData })
	foreign := foreignProject(t)
	t.Chdir(filepath.Join(foreign, "sub"))
	p := FindPaths("")
	if p.Root != "" || p.DataDir != "" || p.Problem == "" {
		t.Fatalf("FindPaths = %+v; want no root, no data folder and a reason", p)
	}
	if p.CustomDir() != "" {
		t.Errorf("CustomDir = %q", p.CustomDir())
	}

	// A headless backend on those paths refuses to save and doesn't load the folder's custom JS.
	l := NewLocal(p, version.Short())
	l.FindApp = func(context.Context, string) string { return "" }
	_, err := l.AddAlert(context.Background(), []byte(`{"symbol":"btc","conditions":[{"left":"close","op":">","right":1}]}`))
	if err == nil || !strings.Contains(err.Error(), "no TradeCraft data folder") {
		t.Errorf("AddAlert: %v", err)
	}
	if _, err := l.Alerts(context.Background()); err == nil {
		t.Errorf("Alerts should fail without a data folder")
	}
	if _, err := compute(context.Background(), l, p, "custom:evil", "btc", "1D", nil, 50, 1); err == nil || !strings.Contains(err.Error(), "custom indicators load from") {
		t.Errorf("custom:evil: %v", err)
	}
	if _, err := os.Stat(filepath.Join(foreign, "data")); err == nil {
		t.Errorf("a data folder appeared in the foreign project")
	}

	// From inside the checkout, the checkout is the root.
	t.Chdir(filepath.Join(repoRoot, "internal"))
	if p := FindPaths(""); p.Root != repoRoot || p.DataDir != filepath.Join(repoRoot, "data") {
		t.Errorf("inside the checkout: %+v", p)
	}
	// QT_DATA_DIR names the data folder even without a checkout.
	t.Chdir(foreign)
	t.Setenv("QT_DATA_DIR", testData)
	if p := FindPaths(""); p.Root != "" || p.DataDir != testData {
		t.Errorf("QT_DATA_DIR without a checkout: %+v", p)
	}
	// An explicit root must be a checkout.
	if p := FindPaths(foreign); p.Root != "" || !strings.Contains(p.Problem, "isn't a TradeCraft checkout") {
		t.Errorf("--root foreign: %+v", p)
	}
	_, errOut, code := run(t, "", "--root", foreign, "health")
	if code != 2 || !strings.Contains(errOut, "isn't a TradeCraft checkout") {
		t.Errorf("Main --root foreign: %d %s", code, errOut)
	}
}

// healthServer answers /api/health like TradeCraft with this data folder (or root, for an older
// app that didn't report dataDir).
func healthServer(t *testing.T, app, root, dataDir string) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := map[string]any{"ok": true, "app": app, "root": root}
		if dataDir != "" {
			h["dataDir"] = dataDir
		}
		json.NewEncoder(w).Encode(h)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func portOf(t *testing.T, u string) int {
	t.Helper()
	pu, _ := url.Parse(u)
	p, err := strconv.Atoi(pu.Port())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func stubProbePorts(t *testing.T, ports ...int) {
	t.Helper()
	old := probePorts
	probePorts = func() []int { return ports }
	t.Cleanup(func() { probePorts = old })
}

func TestProbePorts(t *testing.T) {
	for _, c := range []struct {
		first, env  string
		n, from, to int // how many, the first and the last
	}{
		{"3777", "", 21, 3777, 3797},
		{"3777", "3777", 21, 3777, 3797},
		{"3777", "4000", 42, 3777, 4020},
		{"3777", "x", 21, 3777, 3797},
		{"", "", 0, 0, 0}, // as the process tests build it
	} {
		old := defaultPort
		defaultPort = c.first
		t.Setenv("PORT", c.env)
		got := appPorts()
		defaultPort = old
		if len(got) != c.n || c.n > 0 && (got[0] != c.from || got[c.n-1] != c.to) {
			t.Errorf("%q, PORT=%s: %v", c.first, c.env, got)
		}
	}
	if defaultPort != "3777" {
		t.Errorf("the default port is %q", defaultPort)
	}
}

func TestRunningApp(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	stubProbePorts(t)
	if got := RunningApp(ctx, dir); got != "" {
		t.Fatalf("nothing running: %q", got)
	}

	app := healthServer(t, "tradecraft", "/somewhere", dir)
	instance.Write(dir, instance.Info{PID: os.Getpid(), URL: app.URL, DataDir: dir})
	if got := RunningApp(ctx, dir); got != app.URL {
		t.Errorf("from the running-app file: %q, want %q", got, app.URL)
	}

	// Stale files: a dead pid, a URL nobody answers, an app on another data folder, not TradeCraft.
	instance.Write(dir, instance.Info{PID: 1 << 30, URL: app.URL, DataDir: dir})
	if got := RunningApp(ctx, dir); got != "" {
		t.Errorf("dead pid: %q", got)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := "http://" + ln.Addr().String()
	ln.Close()
	instance.Write(dir, instance.Info{PID: os.Getpid(), URL: closed, DataDir: dir})
	if got := RunningApp(ctx, dir); got != "" {
		t.Errorf("nobody at the URL: %q", got)
	}
	other := healthServer(t, "tradecraft", "/elsewhere", t.TempDir())
	instance.Write(dir, instance.Info{PID: os.Getpid(), URL: other.URL, DataDir: dir})
	if got := RunningApp(ctx, dir); got != "" {
		t.Errorf("another data folder: %q", got)
	}
	notUs := healthServer(t, "something-else", "/x", dir)
	instance.Write(dir, instance.Info{PID: os.Getpid(), URL: notUs.URL, DataDir: dir})
	if got := RunningApp(ctx, dir); got != "" {
		t.Errorf("not TradeCraft: %q", got)
	}

	// No usable file: the default ports are asked.
	os.Remove(instance.Path(dir))
	stubProbePorts(t, portOf(t, other.URL), portOf(t, app.URL))
	if got := RunningApp(ctx, dir); got != "http://127.0.0.1:"+strconv.Itoa(portOf(t, app.URL)) {
		t.Errorf("port probe: %q", got)
	}
	// An older app without dataDir in /api/health counts when <root>/data is the folder.
	root := t.TempDir()
	legacy := healthServer(t, "tradecraft", root, "")
	stubProbePorts(t, portOf(t, legacy.URL))
	if got := RunningApp(ctx, filepath.Join(root, "data")); got == "" {
		t.Errorf("legacy app with root/data: not found")
	}
}

// With an app running on the data folder, a headless add and remove go to the app, not the file.
func TestHeadlessAlertWritesGoToRunningApp(t *testing.T) {
	clearAlerts(t)
	var posted, deleted []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/alerts":
			b, _ := io.ReadAll(r.Body)
			posted = append(posted, string(b))
			fmt.Fprint(w, `{"id":"from-app","symbol":"BINANCE:BTCUSDT"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/alerts":
			fmt.Fprint(w, `[{"id":"from-app"}]`)
		case r.Method == http.MethodDelete:
			deleted = append(deleted, r.URL.Path)
			fmt.Fprint(w, `{"ok":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	l := testLocal()
	l.FindApp = func(_ context.Context, dataDir string) string {
		if dataDir != testData {
			t.Errorf("FindApp asked about %q", dataDir)
		}
		return ts.URL
	}
	raw, where, err := l.AddAlertTo(context.Background(), []byte(`{"symbol":"btc","conditions":[{"left":"close","op":">","right":1}]}`))
	if err != nil || where.URL != ts.URL || len(posted) != 1 || !strings.Contains(string(raw), "from-app") {
		t.Fatalf("add: %s %+v %v %v", raw, where, err, posted)
	}
	if _, err := os.Stat(filepath.Join(testData, "alerts.json")); err == nil {
		t.Errorf("alerts.json was written under the running app")
	}
	if n := where.note("Added"); !strings.Contains(n, "running at "+ts.URL) {
		t.Errorf("note: %q", n)
	}
	if _, where, err := l.RemoveAlertFrom(context.Background(), "from-app"); err != nil || where.URL != ts.URL || len(deleted) != 1 {
		t.Errorf("remove: %+v %v %v", where, err, deleted)
	}

	// No app: the file, and a note that says so.
	l = testLocal()
	l.FindApp = func(context.Context, string) string { return "" }
	_, where, err = l.AddAlertTo(context.Background(), []byte(`{"symbol":"btc","conditions":[{"left":"close","op":">","right":1}]}`))
	if err != nil || where.File != filepath.Join(testData, "alerts.json") {
		t.Fatalf("headless add: %+v %v", where, err)
	}
	if n := where.note("Added"); !strings.Contains(n, "No TradeCraft app was running") || strings.Contains(n, "restarts") {
		t.Errorf("note: %q", n)
	}
}

func TestParseIndicatorCustomIDs(t *testing.T) {
	cases := []struct {
		in     string
		id     string
		params map[string]any
	}{
		{"x=custom:trend-signals", "custom:trend-signals", map[string]any{}},
		{"x=custom:trend-signals,fast=5", "custom:trend-signals", map[string]any{"fast": 5.0}},
		{"x=custom:trend-signals:fast=5", "custom:trend-signals", map[string]any{"fast": 5.0}},
		{"x=custom:trend-signals:fast=5,slow=30", "custom:trend-signals", map[string]any{"fast": 5.0, "slow": 30.0}},
		{"fast=ema:length=9", "ema", map[string]any{"length": 9.0}},
		{"s=ema:session=09:30", "ema", map[string]any{"session": "09:30"}},
	}
	for _, c := range cases {
		k, v, err := parseIndicator(c.in)
		if err != nil || k != strings.Split(c.in, "=")[0] || v["id"] != c.id || !reflect.DeepEqual(v["params"], c.params) {
			t.Errorf("%q = %q %v %v; want id %s params %v", c.in, k, v, err, c.id, c.params)
		}
	}

	// Through the commands: scan and alerts add accept a custom: id.
	out, errOut, code := run(t, "", "scan", "BTCUSDT", "--indicator", "ts=custom:trend-signals,fast=5", "--rule", "ts.fast > 0", "--json")
	if code != 0 || !strings.Contains(out, `"pass": true`) {
		t.Errorf("scan with custom: id: %d %s %s", code, out, errOut)
	}
	clearAlerts(t)
	out, errOut, code = run(t, "", "alerts", "add", "btc", "--indicator", "ts=custom:trend-signals", "--when", "close > ts.slow", "--json")
	if code != 0 || !strings.Contains(out, `"custom:trend-signals"`) {
		t.Errorf("alerts add with custom: id: %d %s %s", code, out, errOut)
	}
	clearAlerts(t)
}

func TestUsageErrorsExitTwo(t *testing.T) {
	for _, argv := range [][]string{
		{"candles", "btc", "--limit", "abc"},
		{"candles", "btc", "--limit", "0"},
		{"compute", "rsi", "btc", "--param", "length"},
		{"compute", "rsi", "btc", "--param", "length=abc"},
		{"compute", "rsi", "btc", "--param", "length=-5"},
		{"compute", "rsi", "btc", "--bars", "x"},
		{"scan", "btc", "--rule", "rsi ~ 30"},
		{"scan", "btc", "--rule", "rsi < 30", "--indicator", "rsi"},
		{"alerts", "add", "btc", "--when", "close"},
		{"screener", "crypto", "--limit", "-1"},
	} {
		_, errOut, code := run(t, "", argv...)
		if code != 2 {
			t.Errorf("%q: exit %d, want 2 (%s)", argv, code, errOut)
		}
	}
}

// quoteBackend fails one symbol.
type quoteBackend struct{ *Local }

func (quoteBackend) Quotes(ctx context.Context, s []string) (json.RawMessage, error) {
	return json.RawMessage(`{"BINANCE:BTCUSDT":{"price":1,"changePct":0,"volume":1},"NOPE:ZZZ":{"error":"Unknown symbol"}}`), nil
}

func TestQuoteFailsWhenASymbolFails(t *testing.T) {
	for _, asJSON := range []bool{false, true} {
		var out, errOut bytes.Buffer
		e := &env{ctx: context.Background(), b: quoteBackend{testLocal()}, paths: testPaths(), json: asJSON, out: &out, errOut: &errOut}
		err := runQuote(e, args{pos: []string{"btc", "nope:zzz"}})
		if err == nil || !strings.Contains(err.Error(), "NOPE:ZZZ") || !strings.Contains(out.String(), "BINANCE:BTCUSDT") {
			t.Errorf("json %v: err %v, out %s", asJSON, err, out.String())
		}
	}
}

func TestScreenerJSONIsNotTrimmedSilently(t *testing.T) {
	var all []any
	out, _, code := run(t, "", "screener", "crypto", "--json")
	if code != 0 || json.Unmarshal([]byte(out), &all) != nil || len(all) < 2 {
		t.Fatalf("screener --json: %d %s", code, out)
	}
	out, errOut, code := run(t, "", "screener", "crypto", "--json", "--limit", "1")
	var one []any
	if code != 0 || json.Unmarshal([]byte(out), &one) != nil || len(one) != 1 || !strings.Contains(errOut, fmt.Sprintf("1 of %d rows", len(all))) {
		t.Errorf("--limit 1: %d %s %s", code, out, errOut)
	}
}

// capBackend returns more rows and trades than the MCP tools pass on.
type capBackend struct{ *Local }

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
