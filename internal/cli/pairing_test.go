package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/web"
)

// pairingApp is a running TradeCraft on its own data folder that answers to pi.local too, and a client for
// pairing browsers with it as a machine on the network would (by that name).
func pairingApp(t *testing.T) (ts *httptest.Server, dir string, pair func() string) {
	t.Helper()
	dir = t.TempDir()
	old := store.DataDir
	store.DataDir = dir
	t.Cleanup(func() { store.DataDir = old })
	srv := server.New(server.Config{Web: web.Files, CustomDir: t.TempDir(), HostNames: []string{"pi.local"},
		ShowCode: func(string, time.Time) {}})
	alerts.Default().Stop()
	ts = httptest.NewServer(srv)
	t.Cleanup(func() {
		ts.Close()
		srv.State().Close()
	})
	pair = func() string {
		t.Helper()
		before := map[string]bool{}
		for _, b := range srv.Pairing().Browsers() {
			before[b.ID] = true
		}
		code, _ := srv.Pairing().Code()
		req, _ := http.NewRequest("POST", ts.URL+"/pair", strings.NewReader(url.Values{"code": {code}}.Encode()))
		req.Host = "pi.local"
		req.Header.Set("Origin", "http://pi.local")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0) Chrome/130.0 Safari/537.36")
		res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 303 {
			t.Fatalf("pairing: %d", res.StatusCode)
		}
		for _, b := range srv.Pairing().Browsers() {
			if !before[b.ID] {
				return b.ID
			}
		}
		t.Fatal("no new browser")
		return ""
	}
	return ts, dir, pair
}

func runIn(t *testing.T, dir string, argv ...string) (string, string, int) {
	t.Helper()
	t.Setenv("QT_DATA_DIR", dir)
	var out, errOut bytes.Buffer
	code := Main(append([]string{"--root", repoRoot}, argv...), strings.NewReader(""), &out, &errOut)
	return out.String(), errOut.String(), code
}

var codeLine = regexp.MustCompile(`Pairing code: [2-9A-Z]{4}-[2-9A-Z]{4} \(until \d\d:\d\d\)`)

// Connected, pairing shows the code and the paired browsers, and revokes them.
func TestPairingCommandConnected(t *testing.T) {
	ts, dir, pair := pairingApp(t)
	first, second := pair(), pair()
	out, errOut, code := runIn(t, dir, "--connect", ts.URL, "pairing")
	if code != 0 || !codeLine.MatchString(out) || !strings.Contains(out, first) || !strings.Contains(out, second) ||
		!strings.Contains(out, "Chrome on Windows") {
		t.Fatalf("pairing: %d %s %s", code, out, errOut)
	}
	if out, errOut, code := runIn(t, dir, "--connect", ts.URL, "pairing", "revoke", first); code != 0 || !strings.Contains(out, "Revoked 1") {
		t.Fatalf("revoke: %d %s %s", code, out, errOut)
	}
	out, _, _ = runIn(t, dir, "--connect", ts.URL, "--json", "pairing")
	var got struct{ Browsers []server.Browser }
	if json.Unmarshal([]byte(out), &got) != nil || len(got.Browsers) != 1 || got.Browsers[0].ID != second {
		t.Fatalf("after revoke: %s", out)
	}
	if _, errOut, code := runIn(t, dir, "--connect", ts.URL, "pairing", "revoke", "nobody"); code != 1 || !strings.Contains(errOut, "nobody") {
		t.Errorf("an unknown id: %d %s", code, errOut)
	}
	if out, _, code := runIn(t, dir, "--connect", ts.URL, "pairing", "revoke", "all"); code != 0 || !strings.Contains(out, "Revoked 1") {
		t.Errorf("revoke all: %d %s", code, out)
	}
	if _, errOut, code := runIn(t, dir, "pairing", "revoke"); code != 2 || !strings.Contains(errOut, "id") {
		t.Errorf("no id: %d %s", code, errOut)
	}
}

// pairing shows a pause after wrong codes, and pairing resume lifts it.
func TestPairingCommandResumes(t *testing.T) {
	ts, dir, _ := pairingApp(t)
	for i := 0; i < 5; i++ { // one address, as every visitor through a proxy is
		req, _ := http.NewRequest("POST", ts.URL+"/pair", strings.NewReader("code=AAAA-AAAA"))
		req.Host = "pi.local"
		req.Header.Set("Origin", "http://pi.local")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	out, errOut, code := runIn(t, dir, "--connect", ts.URL, "pairing")
	if code != 0 || !strings.Contains(out, "127.0.0.1 is paused until") || !strings.Contains(out, "pairing resume") {
		t.Fatalf("pairing: %d %s %s", code, out, errOut)
	}
	if out, errOut, code := runIn(t, dir, "--connect", ts.URL, "pairing", "resume"); code != 0 || !strings.Contains(out, "resumed") {
		t.Fatalf("resume: %d %s %s", code, out, errOut)
	}
	if out, _, _ := runIn(t, dir, "--connect", ts.URL, "pairing"); strings.Contains(out, "paused") {
		t.Errorf("after resume: %s", out)
	}
	if _, errOut, code := runIn(t, t.TempDir(), "pairing", "resume"); code != 1 || !strings.Contains(errOut, "isn't running") {
		t.Errorf("resume without the app: %d %s", code, errOut)
	}
}

// Headless, pairing goes to the app on the data folder when one runs.
func TestPairingCommandFindsTheApp(t *testing.T) {
	ts, dir, pair := pairingApp(t)
	id := pair()
	old := probePorts
	port := strings.TrimPrefix(ts.URL, "http://127.0.0.1:")
	probePorts = func() []int { p, _ := json.Number(port).Int64(); return []int{int(p)} }
	t.Cleanup(func() { probePorts = old })
	out, errOut, code := runIn(t, dir, "pairing")
	if code != 0 || !codeLine.MatchString(out) || !strings.Contains(out, id) {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
}

// With no app running, pairing lists the file and revokes in it, under the data folder's lock.
func TestPairingCommandWithoutTheApp(t *testing.T) {
	dir := t.TempDir()
	file := `{"browsers":[{"id":"a1b2c3","name":"Firefox on Linux","address":"192.168.1.9","paired":"2026-12-01T10:00:00Z","lastSeen":"2026-12-02T10:00:00Z","hash":"00"},
	{"id":"d4e5f6","name":"Safari on iPhone","address":"192.168.1.10","paired":"2026-12-01T10:00:00Z","lastSeen":"2026-12-02T10:00:00Z","hash":"01"}]}`
	if err := os.WriteFile(filepath.Join(dir, "pairing.json"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runIn(t, dir, "pairing")
	if code != 0 || codeLine.MatchString(out) || !strings.Contains(out, "a1b2c3") || !strings.Contains(out, "Safari on iPhone") ||
		!strings.Contains(out, "isn't running") {
		t.Fatalf("list: %d %s %s", code, out, errOut)
	}
	if out, errOut, code := runIn(t, dir, "pairing", "revoke", "a1b2c3"); code != 0 || !strings.Contains(out, "Revoked 1") {
		t.Fatalf("revoke: %d %s %s", code, out, errOut)
	}
	list, err := server.ListFile(dir)
	if err != nil || len(list) != 1 || list[0].ID != "d4e5f6" {
		t.Fatalf("left %+v %v", list, err)
	}
}

// A TradeCraft on another machine answers the CLI only as it answers a browser that isn't paired; the
// error says to run the CLI there.
func TestRemoteOnAnotherMachine(t *testing.T) {
	ts, _, _ := pairingApp(t)
	far := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "pi.local"
		ts.Config.Handler.ServeHTTP(w, r)
	}))
	defer far.Close()
	_, err := NewRemote(far.URL).Health(context.Background())
	if err == nil || !strings.Contains(err.Error(), "on that machine") {
		t.Errorf("%v", err)
	}
}

// hostPairingApp is pairingApp's server with -host-pairing.
func hostPairingApp(t *testing.T) (ts *httptest.Server, dir string, srv *server.Server) {
	t.Helper()
	dir = t.TempDir()
	old := store.DataDir
	store.DataDir = dir
	t.Cleanup(func() { store.DataDir = old })
	srv = server.New(server.Config{Web: web.Files, CustomDir: t.TempDir(), HostNames: []string{"pi.local"}, HostPairing: true,
		ShowCode: func(string, time.Time) {}, ShowHostCode: func(string, time.Time) {}})
	alerts.Default().Stop()
	ts = httptest.NewServer(srv)
	t.Cleanup(func() {
		ts.Close()
		srv.State().Close()
	})
	return ts, dir, srv
}

var hostCodeLine = regexp.MustCompile(`Host code: ([2-9A-Z]{4}(?:-[2-9A-Z]{4}){3}) \(until \d\d:\d\d\)`)

// pairing host-code prints the host code, on the host only, and says why there is none without -host-pairing.
func TestPairingHostCode(t *testing.T) {
	ts, dir, srv := hostPairingApp(t)
	out, errOut, code := runIn(t, dir, "--connect", ts.URL, "pairing", "host-code")
	m := hostCodeLine.FindStringSubmatch(out)
	if code != 0 || m == nil || !strings.Contains(out, "/pair") {
		t.Fatalf("pairing host-code: %d %s %s", code, out, errOut)
	}
	if live, _ := srv.Pairing().HostCode(); live != m[1] {
		t.Errorf("printed %s, the server has %s", m[1], live)
	}
	out, _, code = runIn(t, dir, "--connect", ts.URL, "--json", "pairing", "host-code")
	var got struct {
		Code  string
		Until time.Time
	}
	if code != 0 || json.Unmarshal([]byte(out), &got) != nil || got.Code != m[1] || got.Until.IsZero() {
		t.Errorf("--json: %d %s", code, out)
	}
	// From another machine the server refuses it, as a browser that isn't paired.
	far := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "pi.local"
		ts.Config.Handler.ServeHTTP(w, r)
	}))
	defer far.Close()
	if out, errOut, code := runIn(t, dir, "--connect", far.URL, "pairing", "host-code"); code == 0 || hostCodeLine.MatchString(out) {
		t.Errorf("from another machine: %d %s %s", code, out, errOut)
	}
	// Without -host-pairing.
	plain, plainDir, _ := pairingApp(t)
	if out, errOut, code := runIn(t, plainDir, "--connect", plain.URL, "pairing", "host-code"); code != 1 || !strings.Contains(errOut, "-host-pairing") {
		t.Errorf("without -host-pairing: %d %s %s", code, out, errOut)
	}
	// Without a running server there is nothing to make it.
	if _, errOut, code := runIn(t, t.TempDir(), "pairing", "host-code"); code != 1 || !strings.Contains(errOut, "isn't running") {
		t.Errorf("without the app: %d %s", code, errOut)
	}
}

// PairingMain is `tradecraft-server pairing …`, on the data folder the server would use.
func TestPairingMain(t *testing.T) {
	ts, dir, _ := hostPairingApp(t)
	old := probePorts
	port := strings.TrimPrefix(ts.URL, "http://127.0.0.1:")
	probePorts = func() []int { p, _ := json.Number(port).Int64(); return []int{int(p)} }
	t.Cleanup(func() { probePorts = old })
	var out, errOut bytes.Buffer
	if code := PairingMain(Paths{Root: repoRoot, DataDir: dir}, []string{"host-code"}, &out, &errOut); code != 0 || !hostCodeLine.MatchString(out.String()) {
		t.Errorf("host-code: %d %s %s", code, out.String(), errOut.String())
	}
	out.Reset()
	if code := PairingMain(Paths{Root: repoRoot, DataDir: dir}, nil, &out, &errOut); code != 0 || !codeLine.MatchString(out.String()) {
		t.Errorf("list: %d %s %s", code, out.String(), errOut.String())
	}
	errOut.Reset()
	if code := PairingMain(Paths{Root: repoRoot, DataDir: dir}, []string{"what"}, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "host-code") {
		t.Errorf("an unknown command: %d %s", code, errOut.String())
	}
}
