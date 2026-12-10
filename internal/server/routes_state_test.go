package server_test

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/instance"
	"tradecraft/internal/server"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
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
	return s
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
