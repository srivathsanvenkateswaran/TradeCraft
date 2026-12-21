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
	"tradecraft/internal/paths"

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

// From another project's folder, with no checkout above the binary, FindPaths finds the installed home (in
// the test's config folder, TestMain's pathsEnv) instead of adopting that project.
func TestFindPathsFromForeignFolder(t *testing.T) {
	t.Setenv("QT_DATA_DIR", "")
	t.Setenv("TRADECRAFT_ROOT", "")
	t.Cleanup(func() { store.DataDir = testData })
	foreign := foreignProject(t)
	t.Chdir(filepath.Join(foreign, "sub"))
	p := FindPaths("")
	if p.Kind != paths.Installed || strings.HasPrefix(p.Root, foreign) || p.Problem != "" {
		t.Fatalf("FindPaths = %+v; want the installed home, not the foreign project", p)
	}

	// A headless backend on those paths doesn't load the foreign folder's custom JS, and writes nothing there.
	l := NewLocal(p, version.Short())
	l.FindApp = func(context.Context, string) string { return "" }
	if _, err := Compute(context.Background(), l, p, "custom:evil", "btc", "1D", nil, 50, 1); err == nil {
		t.Errorf("custom:evil ran from the foreign project")
	}
	if _, err := os.Stat(filepath.Join(foreign, "data")); err == nil {
		t.Errorf("a data folder appeared in the foreign project")
	}

	// From inside the checkout, the checkout is the root.
	t.Chdir(filepath.Join(repoRoot, "internal"))
	if p := FindPaths(""); p.Root != repoRoot || p.DataDir != filepath.Join(repoRoot, "data") {
		t.Errorf("inside the checkout: %+v", p)
	}
	// QT_DATA_DIR names the data folder, and keeps its cache in it.
	t.Chdir(foreign)
	t.Setenv("QT_DATA_DIR", testData)
	if p := FindPaths(""); p.DataDir != testData || p.CacheDir != filepath.Join(testData, "cache") {
		t.Errorf("QT_DATA_DIR without a checkout: %+v", p)
	}
	// An explicit root must exist.
	missing := filepath.Join(foreign, "missing")
	if p := FindPaths(missing); p.Root != "" || !strings.Contains(p.Problem, "there is no folder") {
		t.Errorf("--root missing: %+v", p)
	}
	_, errOut, code := run(t, "", "--root", missing, "health")
	if code != 2 || !strings.Contains(errOut, "there is no folder") {
		t.Errorf("Main --root missing: %d %s", code, errOut)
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
	if n := where.Note("Added"); !strings.Contains(n, "running at "+ts.URL) {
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
	if n := where.Note("Added"); !strings.Contains(n, "No TradeCraft app was running") || strings.Contains(n, "restarts") {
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

// extBackend has a US stock in pre-market beside a crypto pair.
type extBackend struct{ *Local }

func (extBackend) Quotes(ctx context.Context, s []string) (json.RawMessage, error) {
	return json.RawMessage(`{"US:AAPL":{"price":337.76,"changePct":2.7469,"volume":146212119,"prevClose":328.73,"extPrice":337.67,"extChangePct":-0.0266,"session":"pre"},"BINANCE:BTCUSDT":{"price":45000,"changePct":-1.2,"volume":1}}`), nil
}

// The table has a US stock's regular close and change, and its pre-market trade in a column of its own, as
// --json has it.
func TestQuoteTableShowsTheExtendedTrade(t *testing.T) {
	var out, errOut bytes.Buffer
	e := &env{ctx: context.Background(), b: extBackend{testLocal()}, paths: testPaths(), out: &out, errOut: &errOut}
	if err := runQuote(e, args{pos: []string{"aapl", "btc"}}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"EXT HOURS", "337.76", "+2.75%", "337.67 -0.03% pre"} {
		if !strings.Contains(got, want) {
			t.Errorf("the table has no %q:\n%s", want, got)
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
