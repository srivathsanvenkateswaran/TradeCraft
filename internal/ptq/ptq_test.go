package ptq_test

// Ported from quant-terminal/test/ptq.test.js: the server routes against a fake PTQ. The
// translation tests are in translate_test.go.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/ptq"
	"tradecraft/internal/server"
)

type seenReq struct {
	method, url, auth, ctype string
	body                     any
}

type fakePTQ struct {
	mu         sync.Mutex
	seen       []seenReq
	killSwitch map[string]any
	// override answers a path with a status and a raw body.
	override map[string][2]any
}

func (f *fakePTQ) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	var body any
	if len(b) > 0 {
		json.Unmarshal(b, &body)
	}
	f.mu.Lock()
	f.seen = append(f.seen, seenReq{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), r.Header.Get("Content-Type"), body})
	ov, hasOv := f.override[r.URL.Path]
	f.mu.Unlock()
	send := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if s, ok := v.(string); ok {
			io.WriteString(w, s)
			return
		}
		json.NewEncoder(w).Encode(v)
	}
	if hasOv {
		send(ov[0].(int), ov[1])
		return
	}
	p := r.URL.Path
	switch {
	case p == "/api/health":
		send(200, map[string]any{"ok": true, "version": "9.9.9", "engine": "real"})
	case p == "/api/markets":
		send(200, map[string]any{"items": []any{
			map[string]any{"id": "BITGET:SPOT:BTCUSDT", "history": map[string]any{"status": "available"}},
			map[string]any{"id": "YAHOO:STOCKS:AAPL", "history": map[string]any{"status": "available"}},
			map[string]any{"id": "YAHOO:FX:EURUSD=X", "history": map[string]any{"status": "missing", "reason": "no data yet"}},
		}})
	case p == "/api/strategies" && r.Method == "POST":
		send(200, body)
	case p == "/api/backtest/run":
		send(200, map[string]any{"id": "bt_1", "provenance": "real-engine", "metrics": map[string]any{"netReturnPct": 4.2, "sharpe": 0.6, "trades": 30, "maxDrawdownPct": 5}})
	case p == "/api/backtest/bt_1/validate":
		send(200, map[string]any{"verdict": "block", "pboPct": 71, "deflatedSharpe": 0.5, "gates": []any{map[string]any{"key": "pbo", "label": "Overfitting (PBO)", "value": "71%", "pass": false}}})
	case p == "/api/portfolio":
		send(200, map[string]any{"connected": false, "positions": []any{}, "message": "No broker connected"})
	case p == "/api/execution/strategy-arms":
		send(200, []any{})
	case p == "/api/autopilot":
		send(200, map[string]any{"running": true})
	case p == "/api/journal":
		entries := make([]any, 70)
		for i := range entries {
			entries[i] = map[string]any{"n": i}
		}
		send(200, entries)
	case p == "/api/execution/kill-switch" && r.Method == "POST":
		f.mu.Lock()
		f.killSwitch = map[string]any{"engaged": body.(map[string]any)["engaged"]}
		ks := f.killSwitch
		f.mu.Unlock()
		send(200, ks)
	case p == "/api/execution/kill-switch":
		f.mu.Lock()
		ks := f.killSwitch
		f.mu.Unlock()
		send(200, ks)
	case regexp.MustCompile(`^/api/execution/strategy-arms/.+/disarm$`).MatchString(p):
		send(200, map[string]any{"ok": true})
	default:
		send(404, map[string]any{"error": "not in fake"})
	}
}

func (f *fakePTQ) requests() []seenReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]seenReq(nil), f.seen...)
}

func (f *fakePTQ) set(path string, status int, body any) {
	f.mu.Lock()
	if f.override == nil {
		f.override = map[string][2]any{}
	}
	if body == nil {
		delete(f.override, path)
	} else {
		f.override[path] = [2]any{status, body}
	}
	f.mu.Unlock()
}

var (
	fake *fakePTQ
	base string
)

func TestMain(m *testing.M) {
	fake = &fakePTQ{killSwitch: map[string]any{"engaged": false}}
	fs := httptest.NewServer(fake)
	ptq.URL = fs.URL
	home, _ := os.MkdirTemp("", "tc-ptq-")
	exp := float64(time.Now().Add(time.Hour).UnixMilli())
	b, _ := json.Marshal(map[string]any{"key": "TOS-x", "lease": "lease-token", "exp": exp})
	os.WriteFile(filepath.Join(home, "license.json"), b, 0o644)
	os.Setenv("PTQ_HOME", home)
	srv := httptest.NewServer(server.New(server.Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}}))
	base = srv.URL
	code := m.Run()
	srv.Close()
	fs.Close()
	os.RemoveAll(home)
	os.Exit(code)
}

type reply struct {
	status int
	ctype  string
	body   string
}

func (r reply) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatalf("not a JSON object: %q", r.body)
	}
	return m
}

func do(t *testing.T, method, path, body string, qt bool) reply {
	t.Helper()
	req, _ := http.NewRequest(method, base+path, strings.NewReader(body))
	if qt {
		req.Header.Set("x-qt", "1")
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return reply{res.StatusCode, res.Header.Get("Content-Type"), string(b)}
}

func TestStatusReportsConnectionAndForwardsLease(t *testing.T) {
	s := do(t, "GET", "/api/ptq/status", "", false).json(t)
	if s["connected"] != true || s["licensed"] != true || s["version"] != "9.9.9" || s["engine"] != "real" {
		t.Fatalf("status %v", s)
	}
	if s["url"] != ptq.URL || s["site"] != ptq.Site || s["leaseExpires"] == nil {
		t.Fatalf("status %v", s)
	}
	if _, ok := s["reason"]; ok {
		t.Fatal("a connected status has no reason")
	}
	for _, r := range fake.requests() {
		if r.url == "/api/health" {
			if r.auth != "Bearer lease-token" || r.ctype != "" {
				t.Fatalf("health request %+v", r)
			}
			return
		}
	}
	t.Fatal("health not called")
}

func TestKillSwitchOnlyEngages(t *testing.T) {
	r := do(t, "POST", "/api/ptq/kill-switch", `{"engaged":false}`, true)
	if r.status != 200 || r.json(t)["engaged"] != true {
		t.Fatalf("%+v", r)
	}
	fake.mu.Lock()
	engaged := fake.killSwitch["engaged"]
	fake.mu.Unlock()
	if engaged != true {
		t.Fatal("PTQ's stop isn't engaged")
	}
	if r := do(t, "POST", "/api/ptq/kill-switch", "", false); r.status != 403 {
		t.Fatalf("without x-qt: %d", r.status)
	}
}

func TestNoRouteArmsOrOrders(t *testing.T) {
	for _, p := range []string{"/api/ptq/arm", "/api/ptq/strategies/x/arm", "/api/ptq/execution/submit", "/api/ptq/order", "/api/ptq/arms/x/arm", "/api/ptq/kill-switch/release"} {
		if r := do(t, "POST", p, "{}", true); r.status != 404 {
			t.Errorf("%s: %d", p, r.status)
		}
	}
	for _, r := range fake.requests() {
		if (strings.HasSuffix(r.url, "arm") || strings.Contains(r.url, "submit")) && !strings.Contains(r.url, "disarm") {
			t.Errorf("PTQ was asked %s %s", r.method, r.url)
		}
		if r.method == "POST" && r.url == "/api/execution/kill-switch" && r.body.(map[string]any)["engaged"] != true {
			t.Errorf("the stop was released")
		}
	}
}

func TestOverview(t *testing.T) {
	o := do(t, "GET", "/api/ptq/overview", "", false).json(t)
	if o["autopilot"].(map[string]any)["running"] != true || o["portfolio"].(map[string]any)["connected"] != false {
		t.Fatalf("overview %v", o)
	}
	if _, ok := o["arms"].([]any); !ok {
		t.Fatalf("arms %v", o["arms"])
	}
	if j := o["journal"].([]any); len(j) != 50 || j[49].(map[string]any)["n"] != 49.0 {
		t.Fatalf("journal keeps the latest 50: %d", len(j))
	}
	links := o["links"].(map[string]any)
	if links["app"] != ptq.URL || links["journal"] != ptq.URL+"/journal" || links["integrations"] != ptq.URL+"/integrations" {
		t.Fatalf("links %v", links)
	}
	// A part that fails is reported in place, with its code.
	fake.set("/api/autopilot", 500, map[string]any{"error": "autopilot crashed"})
	defer fake.set("/api/autopilot", 0, nil)
	o = do(t, "GET", "/api/ptq/overview", "", false).json(t)
	if a := o["autopilot"].(map[string]any); a["error"] != "autopilot crashed" || a["code"] != "ptq" {
		t.Fatalf("failed part %v", a)
	}
}

func TestDisarm(t *testing.T) {
	r := do(t, "POST", "/api/ptq/arms/strat%20a(1)/disarm", "", true)
	if r.status != 200 || r.json(t)["ok"] != true {
		t.Fatalf("%+v", r)
	}
	reqs := fake.requests()
	last := reqs[len(reqs)-1]
	if last.method != "POST" || last.url != "/api/execution/strategy-arms/strat%20a(1)/disarm" || last.ctype != "application/json" {
		t.Fatalf("disarm request %+v", last)
	}
	if m, ok := last.body.(map[string]any); !ok || len(m) != 0 {
		t.Fatalf("disarm body %v", last.body)
	}
	// The path is decoded before matching, as in the Node app: an encoded slash isn't an id.
	if r := do(t, "POST", "/api/ptq/arms/a%2Fb/disarm", "", true); r.status != 404 || r.json(t)["error"] != "Unknown endpoint" {
		t.Fatalf("%+v", r)
	}
	if r := do(t, "GET", "/api/ptq/arms/x/disarm", "", false); r.status != 404 {
		t.Fatalf("GET disarm: %d", r.status)
	}
}

func TestErrorShapes(t *testing.T) {
	cases := []struct {
		status int
		body   any
		want   int
		code   string
		msg    string
	}{
		{401, map[string]any{"error": "lease expired"}, 401, "licence", "Your PTQ licence lease has run out. Open PTQ or run `ptq status` to refresh it, then try again."},
		{401, map[string]any{}, 401, "licence", "PTQ needs your licence on this computer. Run `ptq activate <your key>`, then try again."},
		{402, map[string]any{"error": "balance 0"}, 402, "credits", "PTQ couldn't charge this run: balance 0"},
		{402, map[string]any{}, 402, "credits", "PTQ couldn't charge this run: out of credits"},
		{402, map[string]any{"error": "Run REFUSED: engine 422: {\"detail\":\nbad}"}, 400, "ptq", "Run REFUSED: its engine can't run these settings."},
		{500, map[string]any{"error": "boom"}, 502, "ptq", "boom"},
		{503, "not json", 502, "ptq", "PTQ answered HTTP 503"},
		{404, map[string]any{"error": 42}, 400, "ptq", "42"},
		{409, map[string]any{"error": []any{"a", nil, 1.5}}, 400, "ptq", "a,,1.5"},
		{402, map[string]any{"error": map[string]any{"a": 1}}, 402, "credits", "PTQ couldn't charge this run: [object Object]"},
		{402, map[string]any{"error": "service unavailable"}, 400, "ptq", "service unavailable"},
		{402, map[string]any{"error": nil}, 402, "credits", "PTQ couldn't charge this run: out of credits"},
	}
	defer fake.set("/api/execution/kill-switch", 0, nil)
	for _, c := range cases {
		fake.set("/api/execution/kill-switch", c.status, c.body)
		_, err := ptq.EngageKillSwitch(context.Background())
		var pe *ptq.Error
		if !errors.As(err, &pe) || pe.Status != c.want || pe.Code != c.code || pe.Msg != c.msg {
			t.Errorf("%d %v: got %#v", c.status, c.body, err)
			continue
		}
		r := do(t, "POST", "/api/ptq/kill-switch", "", true)
		if r.status != c.want || r.json(t)["error"] != c.msg {
			t.Errorf("route %d %v: %+v", c.status, c.body, r)
		}
	}
	// A null error body would throw in JavaScript before any of the checks.
	fake.set("/api/execution/kill-switch", 400, "null")
	if r := do(t, "POST", "/api/ptq/kill-switch", "", true); r.status != 500 || r.json(t)["error"] != "Cannot read properties of null (reading 'error')" {
		t.Errorf("null body: %+v", r)
	}
	// A JSON string reply is sent on as plain text, as the Node app's send() does.
	fake.set("/api/execution/kill-switch", 200, `"engaged"`)
	if r := do(t, "POST", "/api/ptq/kill-switch", "", true); r.status != 200 || r.body != "engaged" || !strings.HasPrefix(r.ctype, "text/plain") {
		t.Errorf("string reply: %+v", r)
	}
}

func TestTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	defer slow.Close()
	saved := ptq.URL
	ptq.URL = slow.URL
	defer func() { ptq.URL = saved }()
	_, err := ptq.Call(context.Background(), "GET", "/health", nil, 50*time.Millisecond)
	var pe *ptq.Error
	if !errors.As(err, &pe) || pe.Status != 504 || pe.Code != "timeout" || pe.Msg != "PTQ took too long to answer. It may still be working: check PTQ itself." {
		t.Fatalf("got %#v", err)
	}
}

// With PTQ not running, status says so plainly.
func TestNotRunning(t *testing.T) {
	saved := ptq.URL
	ptq.URL = "http://127.0.0.1:9" // nothing listens on the discard port
	defer func() { ptq.URL = saved }()
	r := do(t, "GET", "/api/ptq/status", "", false)
	s := r.json(t)
	if r.status != 200 || s["connected"] != false || !strings.Contains(s["reason"].(string), "ptq serve") {
		t.Fatalf("%+v", r)
	}
	if _, ok := s["version"]; ok {
		t.Fatal("no version when not connected")
	}
	r = do(t, "POST", "/api/ptq/kill-switch", "", true)
	if r.status != 503 || r.json(t)["error"] != "PTQ isn't running on this computer. Start it with `ptq serve`, then try again." {
		t.Fatalf("%+v", r)
	}
	o := do(t, "GET", "/api/ptq/overview", "", false).json(t)
	if p := o["portfolio"].(map[string]any); p["code"] != "not_running" {
		t.Fatalf("overview part %v", p)
	}
}

func TestResolveInstrument(t *testing.T) {
	ctx := context.Background()
	for sym, want := range map[string]string{
		"BINANCE:BTCUSDT":  "BITGET:SPOT:BTCUSDT",
		"KRAKEN:XBT-USD":   "BITGET:SPOT:BTCUSDT",
		"BYBIT:BTCUSDT.P":  "BITGET:SPOT:BTCUSDT",
		"COINBASE:BTC-USD": "BITGET:SPOT:BTCUSDT",
		"US:AAPL":          "YAHOO:STOCKS:AAPL",
	} {
		got, err := ptq.ResolveInstrument(ctx, sym)
		if err != nil || got.ID != want {
			t.Errorf("%s: %+v %v", sym, got, err)
		}
	}
	asked := map[string]bool{}
	for _, r := range fake.requests() {
		asked[r.url] = true
	}
	for _, u := range []string{"/api/markets?q=AAPL&assetClass=equities&limit=50", "/api/markets?q=BTCUSDT&assetClass=crypto&limit=50"} {
		if !asked[u] {
			t.Errorf("never asked %s", u)
		}
	}
	for sym, msg := range map[string]string{
		"NSE:INFY":         "PTQ can't test NSE:INFY from here. Use a crypto pair, a US stock or a forex pair.",
		"US:MSFT":          "PTQ's market list has no YAHOO:STOCKS:MSFT, so it can't test this symbol.",
		"FX:EURUSD":        "PTQ has no price history for YAHOO:FX:EURUSD=X (no data yet).",
		"BINANCE:ETHFDUSD": "PTQ's market list has no BITGET:SPOT:ETHUSDT, so it can't test this symbol.",
	} {
		_, err := ptq.ResolveInstrument(ctx, sym)
		var pe *ptq.Error
		if !errors.As(err, &pe) || pe.Msg != msg || pe.Status != 422 || pe.Code != "instrument" {
			t.Errorf("%s: %v", sym, err)
		}
	}
}

func TestLeaseInfo(t *testing.T) {
	saved := os.Getenv("PTQ_HOME")
	defer os.Setenv("PTQ_HOME", saved)
	home := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // no ~/.ptq to fall back to
	os.Setenv("PTQ_HOME", home)
	file := filepath.Join(home, "license.json")
	for _, c := range []struct {
		json      string
		lease     string // "-" for none
		exp       string // "-" for none
		activated bool
	}{
		{`{"key":"K","lease":"L","exp":1700000000000}`, "L", "1.7e+12", true},
		{`{"lease":5,"exp":"123","key":""}`, "-", "123", false},
		{`{"lease":"","exp":0,"key":1}`, "", "-", true},
		{`{"exp":"soon"}`, "-", "-", false},
		{`{"exp":[42]}`, "-", "42", false},
		{`"just a string"`, "-", "-", false},
	} {
		os.WriteFile(file, []byte(c.json), 0o644)
		l := ptq.LeaseInfo()
		lease, exp := "-", "-"
		if l.Lease != nil {
			lease = *l.Lease
		}
		if l.Exp != nil {
			exp = fmt.Sprint(*l.Exp)
		}
		if lease != c.lease || exp != c.exp || l.Activated != c.activated {
			t.Errorf("%s: lease %q exp %s activated %v", c.json, lease, exp, l.Activated)
		}
	}
	// null and broken files are skipped.
	for _, bad := range []string{"null", "{broken"} {
		os.WriteFile(file, []byte(bad), 0o644)
		if l := ptq.LeaseInfo(); l.Lease != nil || l.Exp != nil || l.Activated {
			t.Errorf("%s: %+v", bad, l)
		}
	}
	// Unlicensed status: licensed false, leaseExpires null.
	os.Remove(file)
	r := do(t, "GET", "/api/ptq/status", "", false)
	if !strings.Contains(r.body, `"licensed":false,"leaseExpires":null,"connected":true`) {
		t.Fatalf("%s", r.body)
	}
	for _, req := range fake.requests()[len(fake.requests())-1:] {
		if req.auth != "" {
			t.Fatalf("no lease, but sent %q", req.auth)
		}
	}
}

func TestEncodeURIComponent(t *testing.T) {
	if got := ptq.EncodeURIComponent("a b/c?d=é&x~!*'()_-.:@+$,;#"); got != "a%20b%2Fc%3Fd%3D%C3%A9%26x~!*'()_-.%3A%40%2B%24%2C%3B%23" {
		t.Fatal(got)
	}
}
