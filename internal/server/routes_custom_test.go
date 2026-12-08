package server

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/ta"
)

// The custom indicator and signal import routes, through the real server. Ported from
// quant-terminal/test/server.test.js (custom indicators) and imports.test.js (signal import).

type testServer struct {
	t   *testing.T
	url string
	dir string
}

func newCustomServer(t *testing.T, files map[string]string) *testServer {
	return newCustomServerWith(t, files, Config{})
}

// newCustomServerWith is newCustomServer with cfg's other fields.
func newCustomServerWith(t *testing.T, files map[string]string, cfg Config) *testServer {
	dir := t.TempDir()
	for name, code := range files {
		os.WriteFile(filepath.Join(dir, name), []byte(code), 0o644)
	}
	cfg.Web, cfg.CustomDir = fstest.MapFS{"index.html": {Data: []byte("ok")}}, dir
	srv := httptest.NewServer(New(cfg))
	t.Cleanup(func() {
		srv.Close()
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			ta.Unregister("custom:" + strings.TrimSuffix(e.Name(), ".js"))
		}
	})
	return &testServer{t, srv.URL, dir}
}

func (s *testServer) do(method, path, body string) (int, string) {
	req, _ := http.NewRequest(method, s.url+path, strings.NewReader(body))
	req.Header.Set("x-qt", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (s *testServer) json(method, path, body string, out any) int {
	st, b := s.do(method, path, body)
	if err := json.Unmarshal([]byte(b), out); err != nil {
		s.t.Fatalf("%s %s: %v: %s", method, path, err, b)
	}
	return st
}

func saveBody(name, code string) string {
	b, _ := json.Marshal(map[string]string{"name": name, "code": code})
	return string(b)
}

type customEntry struct {
	File  string  `json:"file"`
	ID    string  `json:"id"`
	Mtime float64 `json:"mtime"`
	Error *string `json:"error"`
}

func TestCustomFilesLoadAtStartup(t *testing.T) {
	s := newCustomServer(t, map[string]string{
		"route-ok.js":     "export default { name: 'Route ok', inputs: [{ key: 'n', type: 'int', default: 4 }], calc: (b, p, ta) => ({ value: ta.sma(ta.source(b), p.n) }) };",
		"route-broken.js": "export default { name: 'Broken' };",
		"notes.txt":       "not an indicator",
	})
	var list []customEntry
	s.json("GET", "/api/custom", "", &list)
	if len(list) != 2 || list[0].File != "route-broken.js" || list[1].File != "route-ok.js" {
		t.Fatalf("%+v", list)
	}
	if list[0].ID != "custom:route-broken" || list[0].Error == nil || *list[0].Error != "This indicator doesn't follow the format (docs/custom-indicators.md):\n- it needs a `calc(bars, p, ta)` function" {
		t.Errorf("broken: %+v", list[0])
	}
	st, _ := os.Stat(filepath.Join(s.dir, "route-ok.js"))
	if list[1].Error != nil || math.Abs(list[1].Mtime-float64(st.ModTime().UnixNano())/1e6) > 1e-3 {
		t.Errorf("ok: %+v", list[1])
	}
	// The raw shape: error is null, not missing.
	_, raw := s.do("GET", "/api/custom", "")
	if !strings.Contains(raw, `"id":"custom:route-ok","mtime":`) || !strings.HasSuffix(raw, `"error":null}]`) {
		t.Errorf("raw: %s", raw)
	}
	// GET /api/indicators lists it after the built-ins, with its inputs.
	var inds []ta.Summary
	s.json("GET", "/api/indicators", "", &inds)
	last := inds[len(inds)-1]
	if last.ID != "custom:route-ok" || last.Name != "Route ok" || len(last.Inputs) != 1 || last.Inputs[0].Default != 4.0 || len(last.Outputs) != 1 || last.Outputs[0] != "value" {
		t.Errorf("%+v", last)
	}
	for _, d := range inds {
		if d.ID == "custom:route-broken" {
			t.Error("a broken file is not an indicator")
		}
	}
}

func TestMalformedCustomIndicatorIsRefusedOnSave(t *testing.T) {
	s := newCustomServer(t, nil)
	save := func(code string) (int, map[string]any) {
		var out map[string]any
		st := s.json("POST", "/api/custom", saveBody("Test format check", code), &out)
		return st, out
	}
	broken := "export default { name: 'Broken', calc: (bars) => ({ value: bars.slice(5).map((b) => b.close) }) };"
	st, r := save(broken)
	if st != 400 || !strings.Contains(r["error"].(string), "calc() returned 295 values, but there are 300 bars") || r["file"] != "test-format-check.js" {
		t.Fatalf("%d %v", st, r)
	}
	var list []customEntry
	s.json("GET", "/api/custom", "", &list)
	if len(list) != 0 {
		t.Fatalf("a refused new file is not kept: %+v", list)
	}
	good := "export default { name: 'Fine', calc: (bars, p, ta) => ({ value: ta.source(bars) }) };"
	if st, r := save(good); st != 200 || r["ok"] != true || r["file"] != "test-format-check.js" || r["id"] != "custom:test-format-check" {
		t.Fatalf("%d %v", st, r)
	}
	if st, _ := save(broken); st != 400 {
		t.Fatalf("broken over good: %d", st)
	}
	_, kept := s.do("GET", "/custom/test-format-check.js", "")
	if kept != good {
		t.Errorf("the working version stays: %q", kept)
	}
	s.json("GET", "/api/custom", "", &list)
	if len(list) != 1 || list[0].Error != nil {
		t.Errorf("%+v", list)
	}
	// and the working version is still the one that computes
	if _, err := ta.Compute("custom:test-format-check", ta.TrialBars(10), nil); err != nil {
		t.Error(err)
	}
	st, body := s.do("DELETE", "/api/custom/test-format-check.js", "")
	if st != 200 || body != `{"ok":true}` {
		t.Errorf("delete: %d %s", st, body)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "test-format-check.js")); !os.IsNotExist(err) {
		t.Error("the file is still there")
	}
	if _, ok := ta.Get("custom:test-format-check"); ok {
		t.Error("a deleted indicator is unregistered")
	}
	if st, _ := s.do("DELETE", "/api/custom/never-there.js", ""); st != 200 {
		t.Errorf("deleting a missing file: %d", st)
	}
}

// The desktop app's window hears of each custom indicator that was saved or deleted, and not of a save that
// failed.
func TestCustomChangedIsCalled(t *testing.T) {
	var changed atomic.Int32
	s := newCustomServerWith(t, nil, Config{CustomChanged: func() { changed.Add(1) }})
	good := "export default { name: 'Changes', calc: (bars, p, ta) => ({ value: ta.source(bars) }) };"
	if st, body := s.do("POST", "/api/custom", saveBody("Changes", good)); st != 200 {
		t.Fatalf("save: %d %s", st, body)
	}
	if n := changed.Load(); n != 1 {
		t.Errorf("after a save CustomChanged was called %d times", n)
	}
	broken := "export default { name: 'Broken', calc: (bars) => ({ value: bars.slice(5).map((b) => b.close) }) };"
	for _, code := range []string{broken, "no export here"} {
		if st, _ := s.do("POST", "/api/custom", saveBody("Changes", code)); st != 400 {
			t.Fatalf("a bad save: %d", st)
		}
	}
	if n := changed.Load(); n != 1 {
		t.Errorf("after two saves that failed CustomChanged was called %d times in all", n)
	}
	if st, body := s.do("DELETE", "/api/custom/changes.js", ""); st != 200 {
		t.Fatalf("delete: %d %s", st, body)
	}
	if n := changed.Load(); n != 2 {
		t.Errorf("after a delete CustomChanged was called %d times in all", n)
	}
}

func TestSaveNamesPineScriptAndAcceptsModuleExports(t *testing.T) {
	s := newCustomServer(t, nil)
	var out map[string]any
	st := s.json("POST", "/api/custom", saveBody("Test paste kinds", "//@version=5\nindicator(\"My RSI\")\nplot(ta.rsi(close, 14))"), &out)
	if st != 400 || !strings.HasPrefix(out["error"].(string), "This is Pine Script.") {
		t.Fatalf("%d %v", st, out)
	}
	if _, has := out["file"]; has {
		t.Error("a Pine refusal has no file")
	}
	st = s.json("POST", "/api/custom", saveBody("x", "study('x')"), &out)
	if st != 400 || !strings.HasPrefix(out["error"].(string), "This is Pine Script.") {
		t.Fatalf("%d %v", st, out)
	}
	st = s.json("POST", "/api/custom", saveBody("x", "const x = 1;"), &out)
	if st != 400 || !strings.HasPrefix(out["error"].(string), "The file must `export default { name, calc(bars, params, ta) { ... } }`.") {
		t.Fatalf("%d %v", st, out)
	}
	cjs := "module.exports = { name: 'CJS', calc: (bars, p, ta) => ({ value: ta.source(bars) }) };"
	st = s.json("POST", "/api/custom", saveBody("Test paste kinds", cjs), &out)
	if st != 200 || out["id"] != "custom:test-paste-kinds" {
		t.Fatalf("%d %v", st, out)
	}
	saved, _ := os.ReadFile(filepath.Join(s.dir, "test-paste-kinds.js"))
	if string(saved) != "export default { name: 'CJS', calc: (bars, p, ta) => ({ value: ta.source(bars) }) };" {
		t.Errorf("saved as %q", saved)
	}
	// A syntax error is refused with its place in the file.
	st = s.json("POST", "/api/custom", saveBody("Test syntax", "export default { name: 'x', calc() { return {; } };"), &out)
	if st != 400 || !strings.Contains(out["error"].(string), "(line 1, column") || out["file"] != "test-syntax.js" {
		t.Fatalf("%d %v", st, out)
	}
}

func TestSaveNaming(t *testing.T) {
	cases := map[string]string{
		`"Test double close"`:                "test-double-close.js",
		`"  --Ünïcode & Co!-- "`:             "n-code-co.js",
		`""`:                                 "indicator.js",
		`5`:                                  "5.js",
		`null`:                               "null.js",
		`["a", "b"]`:                         "a-b.js",
		`{"a": 1}`:                           "object-object.js",
		`"` + strings.Repeat("ab", 40) + `"`: strings.Repeat("ab", 30) + ".js",
	}
	s := newCustomServer(t, nil)
	code := "export default { name: 'Double close', calc: (bars, p, ta) => ({ value: ta.source(bars).map((v) => v * 2) }) };"
	codeJSON, _ := json.Marshal(code)
	for name, want := range cases {
		var out map[string]any
		st := s.json("POST", "/api/custom", fmt.Sprintf(`{"name": %s, "code": %s}`, name, codeJSON), &out)
		if st != 200 || out["file"] != want {
			t.Errorf("name %s: %d %v, want %s", name, st, out, want)
		}
	}
	var out map[string]any
	if st := s.json("POST", "/api/custom", fmt.Sprintf(`{"code": %s}`, codeJSON), &out); st != 200 || out["file"] != "undefined.js" {
		t.Errorf("no name: %d %v", st, out)
	}
	if st := s.json("POST", "/api/custom", `{"name": "x", "code": 0}`, &out); st != 400 || !strings.HasPrefix(out["error"].(string), "The file must") {
		t.Errorf("code 0: %d %v", st, out)
	}
	if st, _ := s.do("POST", "/api/custom", "{nope"); st != 400 {
		t.Errorf("bad JSON: %d", st)
	}
}

func TestImportSignalRoute(t *testing.T) {
	s := newCustomServer(t, nil)
	t0 := time.Date(2026, 10, 14, 13, 30, 0, 0, time.UTC).Unix()
	var csv strings.Builder
	csv.WriteString("time,position")
	for _, kp := range [][2]int64{{0, 0}, {100, 1}, {300, -1}, {450, 0}} {
		fmt.Fprintf(&csv, "\n%s,%d", time.Unix(t0+kp[0]*60, 0).UTC().Format("2006-01-02T15:04:05.000Z"), kp[1])
	}
	st, body := s.do("POST", "/api/import/signal?name=test%20v10", csv.String())
	if st != 200 {
		t.Fatalf("%d %s", st, body)
	}
	want := fmt.Sprintf(`{"ok":true,"name":"TEST_V10","id":"custom:signal-test_v10","file":"signal-test_v10.js","rows":4,"changes":4,"from":%d,"to":%d,"strategy":{"indicators":{"signal":{"id":"custom:signal-test_v10"}},"entryLong":[{"left":"signal","op":">","right":0}],"exitLong":[{"left":"signal","op":"<=","right":0}],"entryShort":[{"left":"signal","op":"<","right":0}],"exitShort":[{"left":"signal","op":">=","right":0}]}}`, t0, t0+450*60)
	if body != want {
		t.Errorf("\n got  %s\n want %s", body, want)
	}
	// It is an indicator now: long from minute 100's close, short from 300's, flat from 450's.
	d, ok := ta.Get("custom:signal-test_v10")
	if !ok || d.Name != "Signal: TEST_V10" {
		t.Fatalf("%+v", d)
	}
	bars := ta.TrialBars(600)
	for i := range bars {
		bars[i].Time = t0 + int64(i)*60
	}
	r, err := ta.Compute(d.ID, bars, nil)
	if err != nil {
		t.Fatal(err)
	}
	pos := r.Get("position")
	for i, want := range map[int]float64{99: 0, 100: 1, 299: 1, 300: -1, 450: 0, 599: 0} {
		if pos[i] != want {
			t.Errorf("position[%d] = %v, want %v", i, pos[i], want)
		}
	}
	var list []customEntry
	s.json("GET", "/api/custom", "", &list)
	if len(list) != 1 || list[0].File != "signal-test_v10.js" {
		t.Errorf("%+v", list)
	}
	// A bad file is refused and leaves nothing behind.
	var out map[string]any
	if st := s.json("POST", "/api/import/signal?name=broken", "time,position\n2026-10-14,9\n", &out); st != 400 || !strings.HasPrefix(out["error"].(string), `Row 2: the position "9"`) {
		t.Errorf("%d %v", st, out)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "signal-broken.js")); !os.IsNotExist(err) {
		t.Error("signal-broken.js was kept")
	}
	if st := s.json("POST", "/api/import/signal", "time,position\n", &out); st != 400 || out["error"] != "Give the file a name made of letters or digits" {
		t.Errorf("%d %v", st, out)
	}
	// Without the app header, refused.
	req, _ := http.NewRequest("POST", s.url+"/api/import/signal?name=x", strings.NewReader(csv.String()))
	res, _ := http.DefaultClient.Do(req)
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Errorf("no x-qt: %d", res.StatusCode)
	}
}
