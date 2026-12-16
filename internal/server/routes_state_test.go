package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/instance"
	"tradecraft/internal/server"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
	"tradecraft/internal/ta"
)

func TestStateRoutes(t *testing.T) {
	_, do := testServer(t)
	if st, b := do("GET", "/api/state", ""); st != 200 || string(b) != "{}" {
		t.Fatalf("%d %s", st, b)
	}
	put := func(body string) {
		t.Helper()
		if st, b := do("PUT", "/api/state", body); st != 200 || string(b) != `{"ok":true}` {
			t.Fatalf("%d %s", st, b)
		}
	}
	put(`{"watchlists":{"Main":["BINANCE:BTCUSDT"]},"layout":"2v"}`)
	put(`{"layout":"4"}`)
	put(`{"drawings":{"A":[{"id":"1"}]}}`)
	put(`{"drawings":{"B":[]}}`)
	want := []byte(`{"watchlists":{"Main":["BINANCE:BTCUSDT"]},"layout":"4","drawings":{"A":[{"id":"1"}],"B":[]}}`)
	_, got := do("GET", "/api/state", "")
	onDisk, _ := os.ReadFile(filepath.Join(store.DataDir, "state.json"))
	for _, b := range [][]byte{got, onDisk} {
		if same, _ := state.SameJSON(want, b); !same {
			t.Fatalf("%s", b)
		}
	}
	if st, b := do("PUT", "/api/state", `[1]`); st != 400 || errorOf(b) != "The request body must be a JSON object" {
		t.Fatalf("%d %s", st, b)
	}
}

// The browser saves with PATCH, which an earlier TradeCraft doesn't have: its PUT would replace all
// drawings by the few that are sent. /api/health says the same in advance, and which data folder it has.
func TestWhatTheBrowserAsksBeforeItSaves(t *testing.T) {
	_, do := testServer(t)
	for _, body := range []string{`{"drawings":{"A":[]},"layout":"4"}`, `{"drawings":{"B":[]}}`} {
		if st, b := do("PATCH", "/api/state", body); st != 200 || string(b) != `{"ok":true}` {
			t.Fatalf("%d %s", st, b)
		}
	}
	_, got := do("GET", "/api/state", "")
	if same, _ := state.SameJSON([]byte(`{"layout":"4","drawings":{"A":[],"B":[]}}`), got); !same {
		t.Errorf("%s", got)
	}

	var h struct {
		DrawingsBySymbol bool
		DataDirID        string
	}
	if _, b := do("GET", "/api/health", ""); json.Unmarshal(b, &h) != nil || !h.DrawingsBySymbol || h.DataDirID != instance.DirID(store.DataDir) {
		t.Errorf("%s", b)
	}
	// Any web page can send this, so the server must not look at a path from it.
	if _, b := do("GET", "/api/health?dataDir="+url.QueryEscape(store.DataDir), ""); strings.Contains(string(b), "sameDataDir") {
		t.Errorf("%s", b)
	}
}

// A state that can't be read is not an empty one: the browser would save its defaults over it.
func TestStateThatCannotBeRead(t *testing.T) {
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	if err := os.Mkdir(filepath.Join(store.DataDir, "state.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	s := newServer(t, server.Config{})
	if s.State() != nil {
		t.Error("State isn't nil")
	}
	if line := out.String(); !strings.Contains(line, "state.json") || !strings.Contains(line, "nothing is saved") || strings.Count(line, "\n") != 1 {
		t.Errorf("the terminal says %q", line)
	}
	for _, method := range []string{"GET", "PUT", "PATCH"} {
		if st, b := send(s, method, "/api/state", "1"); st != 500 || !strings.Contains(errorOf(b), "state.json") {
			t.Errorf("%s: %d %s", method, st, b)
		}
	}
}

// The server uses the store it is given, so that the desktop's changes and the browser's meet there.
func TestStateOfTheProcess(t *testing.T) {
	st, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var origins []string
	st.Subscribe(func(c state.Change) { origins = append(origins, c.Origin) })
	s := newServer(t, server.Config{State: st})
	if s.State() != st {
		t.Error("State isn't the store from the Config")
	}
	if code, b := send(s, "PUT", "/api/state", "1"); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	if got := string(st.Raw()); got != `{"layout":"4"}` || len(origins) != 1 || origins[0] != "http" {
		t.Errorf("%s, changed by %v", got, origins)
	}
}

// A change says the id of the page that made it on that page's own stream only, where the page skips it.
// Every other stream hears "http": an id that all heard could be used by any of them.
func TestAStateChangeIsAnEvent(t *testing.T) {
	srv, st := newTestServer(t)
	ev, other := events(t, srv, "k3j9x2"), events(t, srv)
	patch(t, srv, `{"layout":"2"}`, "x-tc-client", "k3j9x2")
	if e := next(t, ev); e.Type != "state" || e.Data != `{"origin":"http:k3j9x2","keys":["layout"]}` {
		t.Fatalf("%+v", e)
	}
	if e := next(t, other); e.Type != "state" || e.Data != `{"origin":"http","keys":["layout"]}` {
		t.Fatalf("another stream heard %+v", e)
	}
	st.Update("desktop", func(s *state.State) { active := 1; s.Active = &active })
	if e := next(t, ev); e.Type != "state" || e.Data != `{"origin":"desktop","keys":["active"]}` {
		t.Fatalf("%+v", e)
	}
	patch(t, srv, `{"watchlists":{"Main":[]},"panes":[]}`)
	if e := next(t, ev); e.Data != `{"origin":"http","keys":["panes","watchlists"]}` {
		t.Fatalf("%+v", e)
	}
	ask(t, srv, "PUT", "/api/state", `{"layout":"4"}`, 200, "x-tc-client", "A-z_9")
	if e := next(t, ev); e.Data != `{"origin":"http","keys":["layout"]}` {
		t.Fatalf("another page's change came as %+v", e)
	}
}

func TestABadClientIdIsNoId(t *testing.T) {
	srv, _ := newTestServer(t)
	ev := events(t, srv, strings.Repeat("x", 32))
	for i, c := range []struct{ id, origin string }{
		{"a b", "http"},
		{"", "http"},
		{"a:b", "http"},
		{"é", "http"},
		{strings.Repeat("x", 33), "http"},
		{strings.Repeat("x", 40), "http"},
		{strings.Repeat("x", 32), "http:" + strings.Repeat("x", 32)},
	} {
		patch(t, srv, fmt.Sprintf(`{"active":%d}`, i), "x-tc-client", c.id)
		if e, want := next(t, ev), fmt.Sprintf(`{"origin":"%s","keys":["active"]}`, c.origin); e.Data != want {
			t.Errorf("%q: %+v", c.id, e)
		}
	}
}

func TestAPatchThatChangesNothingIsNoEvent(t *testing.T) {
	srv, _ := newTestServer(t)
	patch(t, srv, `{"layout":"2","drawings":{"A":[],"B":[]}}`)
	ev := events(t, srv)
	patch(t, srv, `{}`)
	patch(t, srv, `{"layout":"2","drawings":{"B":[]}}`)
	ask(t, srv, "PATCH", "/api/state", `[1]`, 400)
	patch(t, srv, `{"active":1}`)
	if e := next(t, ev); e.Data != `{"origin":"http","keys":["active"]}` {
		t.Fatalf("%+v", e)
	}
}

// A page that asks for an event's keys gets that change or a later one, and the last event it hears is of
// the last change.
func TestEventsFollowTheChanges(t *testing.T) {
	srv, st := newTestServer(t)
	ev := events(t, srv)
	const each = 20
	var made []string
	var wg sync.WaitGroup
	for g := range 3 {
		wg.Go(func() {
			for range each {
				st.Update(fmt.Sprint("g", g), func(s *state.State) {
					n := len(made) + 1
					made = append(made, fmt.Sprint("g", g))
					s.Active = &n
				})
			}
		})
	}
	var heard []string
	for n := 1; n <= 3*each; n++ {
		var e struct{ Origin string }
		json.Unmarshal([]byte(next(t, ev).Data), &e)
		heard = append(heard, e.Origin)
		var got struct{ Active int }
		if b := ask(t, srv, "GET", "/api/state?keys=active", "", 200); json.Unmarshal(b, &got) != nil || got.Active < n {
			t.Fatalf("after event %d the state is %s", n, b)
		}
	}
	wg.Wait()
	if fmt.Sprint(heard) != fmt.Sprint(made) {
		t.Errorf("made %v\nheard %v", made, heard)
	}
}

func TestStateKeys(t *testing.T) {
	srv, _ := newTestServer(t)
	const all = `{"layout":"1","panes":[],"settings":{"theme":"dark"}}`
	patch(t, srv, all)
	for query, want := range map[string]string{
		"?keys=layout,nothing":        `{"layout":"1"}`,
		"?keys=settings%2Clayout":     `{"layout":"1","settings":{"theme":"dark"}}`,
		"?keys=layout&keys=panes":     `{"layout":"1","panes":[]}`,
		"?keys=":                      `{}`,
		"?keys":                       `{}`,
		"":                            all,
		"?other=layout":               all,
		"?keys=layout,layout,,panes,": `{"layout":"1","panes":[]}`,
	} {
		got := ask(t, srv, "GET", "/api/state"+query, "", 200)
		if same, _ := state.SameJSON([]byte(want), got); !same {
			t.Errorf("%q: %s", query, got)
		}
	}
}

func TestCustomIndicatorChangeIsAnEvent(t *testing.T) {
	srv, _ := newTestServer(t)
	t.Cleanup(func() { ta.Unregister("custom:event-test"); ta.Unregister("custom:signal-event") })
	ev := events(t, srv)
	heard := func(what string) {
		t.Helper()
		if e := next(t, ev); e.Type != "indicators" || e.Data != "{}" {
			t.Fatalf("%s: %+v", what, e)
		}
	}
	const good = `{"name":"Event test","code":"export default { name: 'E', calc: (bars, p, ta) => ({ value: ta.source(bars) }) };"}`
	ask(t, srv, "POST", "/api/custom", good, 200)
	heard("saved")
	ask(t, srv, "POST", "/api/custom", `{"name":"Event test","code":"export default { name: 'E' };"}`, 400)
	ask(t, srv, "POST", "/api/custom", `{"name":"Event test","code":"1"}`, 400)
	patch(t, srv, `{"layout":"2"}`)
	if e := next(t, ev); e.Type != "state" {
		t.Fatalf("after two refused ones: %+v", e)
	}
	ask(t, srv, "DELETE", "/api/custom/event-test.js", "", 200)
	heard("deleted")
	ask(t, srv, "POST", "/api/import/signal?name=event", "time,position\n2026-10-14,1\n2026-10-15,0\n", 200)
	heard("a signal file, which is saved as a custom indicator")
	patch(t, srv, `{"layout":"4"}`)
	if e := next(t, ev); e.Type != "state" {
		t.Fatalf("an event too many: %+v", e)
	}
}

func TestRaise(t *testing.T) {
	const noWindow = "TradeCraft is running without a window"
	s := newServer(t, server.Config{})
	if st, b := send(s, "POST", "/api/raise", "1"); st != 409 || errorOf(b) != noWindow {
		t.Errorf("no Raise: %d %s", st, b)
	}
	calls, raised := 0, true
	s = newServer(t, server.Config{Raise: func() bool { calls++; return raised }})
	if st, _ := send(s, "POST", "/api/raise", ""); st != 403 || calls != 0 {
		t.Errorf("without x-qt: %d, %d calls", st, calls)
	}
	if st, b := send(s, "POST", "/api/raise", "1"); st != 200 || string(b) != `{"ok":true}` || calls != 1 {
		t.Errorf("%d %s, %d calls", st, b, calls)
	}
	raised = false
	if st, b := send(s, "POST", "/api/raise", "1"); st != 409 || errorOf(b) != noWindow {
		t.Errorf("Raise returns false: %d %s", st, b)
	}
}

// newServer is server.New without a running alert checker.
func newServer(t *testing.T, cfg server.Config) *server.Server {
	t.Helper()
	cfg.Web = fstest.MapFS{"index.html": {Data: []byte("ok")}}
	s := server.New(cfg)
	alerts.Default().Stop()
	t.Cleanup(func() { s.Hub().Close(); <-s.Hub().Done() })
	return s
}

// newTestServer is a server on a temp data folder behind httptest, with its store. It takes custom
// indicators, and no alert checker runs.
func newTestServer(t *testing.T) (*httptest.Server, *state.Store) {
	t.Helper()
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	s := newServer(t, server.Config{CustomDir: t.TempDir()})
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		srv.Close()
		if err := s.State().Close(); err != nil {
			t.Error(err)
		}
	})
	return srv, s.State()
}

// ask sends a request with the x-qt header and the given other ones, by name and value, and returns the
// reply, which must have the status.
func ask(t *testing.T, srv *httptest.Server, method, path, body string, status int, header ...string) []byte {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	req.Header.Set("x-qt", "1")
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != status {
		t.Fatalf("%s %s %s: %d %s", method, path, body, res.StatusCode, b)
	}
	return b
}

// patch sends PATCH /api/state, which must work.
func patch(t *testing.T, srv *httptest.Server, body string, header ...string) {
	t.Helper()
	ask(t, srv, "PATCH", "/api/state", body, 200, header...)
}

// send asks s directly, with a layout as the body and xqt as the x-qt header.
func send(s *server.Server, method, path, xqt string) (int, []byte) {
	r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(`{"layout":"4"}`))
	r.RemoteAddr = "127.0.0.1:50000" // the host; httptest's default is another machine
	if xqt != "" {
		r.Header.Set("x-qt", xqt)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Code, w.Body.Bytes()
}

// Two browser tabs read the drawings, and both send their list of the same symbol. The second is told
// that the drawings changed, instead of replacing the first one's.
func TestDrawingsAreSavedOnlyOverTheOnesThatWereRead(t *testing.T) {
	_, do := testServer(t)
	if st, b := do("PATCH", "/api/state", `{"layout":"1","drawings":{"A":[{"id":"a"}]}}`); st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	read := func() (rev string) {
		t.Helper()
		var d struct {
			Rev      string
			Drawings json.RawMessage
		}
		st, b := do("GET", "/api/state/drawings", "")
		if st != 200 || json.Unmarshal(b, &d) != nil || d.Rev == "" {
			t.Fatalf("%d %s", st, b)
		}
		_, all := do("GET", "/api/state", "")
		var whole struct{ Drawings json.RawMessage }
		if json.Unmarshal(all, &whole) != nil || !bytes.Equal(whole.Drawings, d.Drawings) {
			t.Fatalf("the drawings are %s in %s", d.Drawings, all)
		}
		return d.Rev
	}
	rev := read()
	if st, b := do("PATCH", "/api/state?drawingsRev="+rev, `{"drawings":{"A":[{"id":"a"},{"id":"x"}]}}`); st != 200 || string(b) != `{"ok":true}` {
		t.Fatalf("the first tab: %d %s", st, b)
	}
	st, b := do("PATCH", "/api/state?drawingsRev="+rev, `{"layout":"4","drawings":{"A":[{"id":"a"},{"id":"y"}]}}`)
	if st != 409 || !strings.Contains(errorOf(b), "drawings changed") {
		t.Fatalf("the second tab: %d %s", st, b)
	}
	_, got := do("GET", "/api/state", "")
	if same, _ := state.SameJSON([]byte(`{"layout":"1","drawings":{"A":[{"id":"a"},{"id":"x"}]}}`), got); !same {
		t.Fatalf("after the refused patch: %s", got)
	}
	if st, b := do("PATCH", "/api/state?drawingsRev="+read(), `{"drawings":{"A":[{"id":"a"},{"id":"x"},{"id":"y"}]}}`); st != 200 {
		t.Fatalf("the second tab again: %d %s", st, b)
	}
	// Without the revision a patch is taken as before.
	if st, b := do("PATCH", "/api/state", `{"drawings":{"B":[]}}`); st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	_, got = do("GET", "/api/state", "")
	if same, _ := state.SameJSON([]byte(`{"layout":"1","drawings":{"A":[{"id":"a"},{"id":"x"},{"id":"y"}],"B":[]}}`), got); !same {
		t.Errorf("%s", got)
	}
	var h struct{ DrawingsRev bool }
	if _, b := do("GET", "/api/health", ""); json.Unmarshal(b, &h) != nil || !h.DrawingsRev {
		t.Errorf("health: %s", b)
	}
}

// A page numbers its PATCHes with ?n=. The answer says which the server took, one that comes after a later
// one is refused with "late", an empty body asks, and /api/health says that the server knows all this.
func TestPatchesWithNumbers(t *testing.T) {
	srv, _ := newTestServer(t)
	var health struct{ PatchNumbers bool }
	if err := json.Unmarshal(ask(t, srv, "GET", "/api/health", "", 200), &health); err != nil || !health.PatchNumbers {
		t.Errorf("health: %+v, %v", health, err)
	}
	page := []string{"x-tc-client", "pageone"}
	got := ask(t, srv, "PATCH", "/api/state?n=1", `{"layout":"2v"}`, 200, page...)
	if same, _ := state.SameJSON(got, []byte(`{"ok":true,"taken":{"from":1,"top":1,"patches":[{"n":1}],"unknown":[0,0]}}`)); !same {
		t.Errorf("the answer is %s", got)
	}
	ask(t, srv, "PATCH", "/api/state?n=3", `{"layout":"4","after":{"1":{"layout":"8"},"2":{"layout":"6"}}}`, 200, page...)
	got = ask(t, srv, "PATCH", "/api/state?n=2", `{"layout":"late"}`, 409, page...)
	var refused struct {
		Error string
		Late  bool
		Taken json.RawMessage
	}
	if err := json.Unmarshal(got, &refused); err != nil || !refused.Late || refused.Error == "" {
		t.Errorf("the late PATCH: %s", got)
	}
	if same, _ := state.SameJSON(refused.Taken, []byte(`{"from":1,"top":3,"patches":[{"n":1},{"n":3}],"unknown":[0,0]}`)); !same {
		t.Errorf("the late PATCH's answer says of the numbers: %s", got)
	}
	got = ask(t, srv, "PATCH", "/api/state?n=4", `{}`, 200, page...)
	if same, _ := state.SameJSON(got, []byte(`{"ok":true,"taken":{"from":1,"top":4,"patches":[{"n":1},{"n":3}],"unknown":[0,0]}}`)); !same {
		t.Errorf("the answer to the question is %s", got)
	}
	if got := ask(t, srv, "GET", "/api/state?keys=layout", "", 200); string(got) != `{"layout":"8"}` {
		t.Errorf("the state is %s", got)
	}
	// Another page's numbers are its own, and a PATCH without a number or without an id has none.
	ask(t, srv, "PATCH", "/api/state?n=1", `{"layout":"1"}`, 200, "x-tc-client", "pagetwo")
	for _, plain := range [][]string{{"/api/state", "x-tc-client", "pageone"}, {"/api/state?n=1"}, {"/api/state?n=0", "x-tc-client", "pageone"}, {"/api/state?n=x", "x-tc-client", "pageone"}} {
		if got := ask(t, srv, "PATCH", plain[0], `{"layout":"3"}`, 200, plain[1:]...); string(got) != `{"ok":true}` {
			t.Errorf("%q: %s", plain, got)
		}
	}
	ask(t, srv, "PATCH", "/api/state?n=1", `{"after":{"1":{}}}`, 400)
}
