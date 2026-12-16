package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/providers"
	"tradecraft/internal/store"
)

// madeUp is 40 characters that look like a key and are none.
const madeUp = "Jw58rTbNq03ZyXcK7vLmP92HsDfG61aEuQ4oRiMt"

type upstream func(r *http.Request) (int, string)

func (fn upstream) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := fn(r)
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// sourcesServer is a server on a fresh data folder whose providers are answered by fn.
func sourcesServer(t *testing.T, fn upstream) *Server {
	t.Helper()
	old, offline := httpx.Client.Transport, httpx.Offline
	httpx.Client.Transport, httpx.Offline = fn, false
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	s := reopen(t, OpenKeys())
	t.Cleanup(func() {
		store.DataDir = oldDir
		httpx.Client.Transport, httpx.Offline = old, offline
		for _, p := range providers.All() {
			providers.KeyChanged(p.ID())
		}
		providers.SetKeys(nil)
		s.oauth.close()
	})
	return s
}

// lockedBuffer is a log that can be read while a goroutine still writes it.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func fine(*http.Request) (int, string) { return 200, `{"c":1}` }

type sourcesAnswer struct {
	Backend string
	Host    bool
	Rows    []SourceRow
}

func rowsOf(t *testing.T, c *caller, s *Server) sourcesAnswer {
	t.Helper()
	w := c.do(s, "GET", "/api/sources", "")
	var a sourcesAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &a); w.Code != 200 || err != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return a
}

func rowOf(t *testing.T, b []byte) SourceRow {
	t.Helper()
	var r SourceRow
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return r
}

func TestSourcesListsEveryProvider(t *testing.T) {
	s := sourcesServer(t, fine)
	a := rowsOf(t, &host, s)
	var ids []string
	for _, r := range a.Rows {
		ids = append(ids, r.ID)
		if r.Name == "" || r.Adds == "" || r.SignUp == "" || len(r.Fields) == 0 || r.State != "not-set" || len(r.Usage.Limits) == 0 || !slices.Contains(groups, r.Group) {
			t.Errorf("%+v", r)
		}
		for _, f := range r.Fields {
			if f.Label == "" || f.Masked != "" || !strings.HasPrefix(f.Env, "TC_KEY_") {
				t.Errorf("%s: %+v", r.ID, f)
			}
		}
	}
	if want := []string{"alpaca", "finnhub", "massive", "tiingo", "upstox", "angelone", "oanda", "coingecko", "sec", "fmp", "fred"}; !slices.Equal(ids, want) {
		t.Errorf("the rows are %v, want %v", ids, want)
	}
	if !a.Host || a.Backend != "file" {
		t.Errorf("host %v, backend %q", a.Host, a.Backend)
	}
}

func TestPutProbesAndAnswersTheRow(t *testing.T) {
	asked := 0
	code := 200
	s := sourcesServer(t, func(r *http.Request) (int, string) { asked++; return code, `{"c":1}` })
	w := host.do(s, "PUT", "/api/sources/finnhub", `{"fields":{"key":"`+madeUp+`"}}`, "x-qt", "1")
	if r := rowOf(t, w.Body.Bytes()); w.Code != 200 || r.State != "works" || r.Fields[0].Masked != "Jw••••••••RiMt" || r.Fields[0].From != "file" || asked != 1 {
		t.Errorf("%d %s, asked %d", w.Code, w.Body, asked)
	}
	// Kept in this folder's file, for its owner only.
	b, err := os.ReadFile(filepath.Join(store.DataDir, keys.File))
	if err != nil || !bytes.Contains(b, []byte(madeUp)) {
		t.Errorf("%s: %v", keys.File, err)
	}
	// One that is refused is kept and said to be.
	code = 401
	w = host.do(s, "PUT", "/api/sources/finnhub", `{"fields":{"key":"`+madeUp+`"}}`, "x-qt", "1")
	if r := rowOf(t, w.Body.Bytes()); w.Code != 200 || r.State != "refused" || r.Message == "" {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	code = 200
	if w = host.do(s, "POST", "/api/sources/finnhub/test", "", "x-qt", "1"); rowOf(t, w.Body.Bytes()).State != "works" {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	for body, want := range map[string]int{`{"fields":{"nosuch":"x"}}`: 400, `{"fields":{}}`: 400, `{"fields":{"key":""}}`: 400,
		`{"fields":{"key":123}}`: 400, `not json`: 400, `{"fields":{"key":"` + strings.Repeat("k", 70<<10) + `"}}`: 413} {
		if w := host.do(s, "PUT", "/api/sources/finnhub", body, "x-qt", "1"); w.Code != want {
			t.Errorf("%.40s: %d %s", body, w.Code, w.Body)
		}
	}
	if w := host.do(s, "PUT", "/api/sources/nosuch", `{"fields":{"key":"x"}}`, "x-qt", "1"); w.Code != 404 {
		t.Errorf("an unknown source: %d", w.Code)
	}
}

// pairedLaptop is a browser on another machine that the owner let in.
func pairedLaptop(t *testing.T, s *Server) *caller {
	t.Helper()
	c := laptop
	if w := c.pair(s, code(t, s), "/"); w.Code != 303 {
		t.Fatalf("pairing: %d", w.Code)
	}
	return &c
}

func TestSourcesAreMaskedForAPairedPage(t *testing.T) {
	s := sourcesServer(t, fine)
	host.do(s, "PUT", "/api/sources/finnhub", `{"fields":{"key":"`+madeUp+`"}}`, "x-qt", "1")
	c := pairedLaptop(t, s)
	a := rowsOf(t, c, s)
	if a.Host {
		t.Error("the paired page is told that it is the host")
	}
	i := slices.IndexFunc(a.Rows, func(r SourceRow) bool { return r.ID == "finnhub" })
	if a.Rows[i].Fields[0].Masked != "Jw••••••••RiMt" {
		t.Errorf("%+v", a.Rows[i])
	}
	if w := c.do(s, "GET", "/api/sources", ""); strings.Contains(w.Body.String(), madeUp) {
		t.Error("the key is in the answer")
	}
}

func TestAKeyFromAPairedBrowserIsRefused(t *testing.T) {
	asked := 0
	s := sourcesServer(t, func(*http.Request) (int, string) { asked++; return 200, "{}" })
	paired := pairedLaptop(t, s)
	unpaired := phone
	proxied := host
	for _, a := range []struct{ method, path, body string }{
		{"PUT", "/api/sources/finnhub", `{"fields":{"key":"` + madeUp + `"}}`},
		{"DELETE", "/api/sources/finnhub", ""},
		{"POST", "/api/sources/upstox/login", `{}`},
		{"POST", "/api/sources/upstox/login", `{"paste":"` + madeUp + `"}`},
		{"PUT", "/api/sources/sec/contact", `{"contact":"` + madeUp + `"}`},
	} {
		w := paired.do(s, a.method, a.path, a.body, "x-qt", "1", "Origin", "http://pi.local:3777")
		if w.Code != 403 || !strings.Contains(w.Body.String(), "keys") || strings.Contains(w.Body.String(), "custom indicators") {
			t.Errorf("%s %s from a paired browser: %d %s", a.method, a.path, w.Code, w.Body)
		}
		if w := unpaired.do(s, a.method, a.path, a.body, "x-qt", "1", "Origin", "http://pi.local:3777"); w.Code != 401 {
			t.Errorf("%s %s unpaired: %d", a.method, a.path, w.Code)
		}
		// Through a proxy on this machine it isn't the host either.
		if w := proxied.do(s, a.method, a.path, a.body, "x-qt", "1", "X-Forwarded-For", "192.168.1.9"); w.Code == 200 {
			t.Errorf("%s %s through a proxy: %d", a.method, a.path, w.Code)
		}
		// A page of another site, open in the host's own browser, can't send x-qt without asking first, and
		// its Origin isn't this server.
		for _, h := range [][]string{nil, {"Origin", "https://evil.example"}, {"x-qt", "1", "Origin", "https://evil.example"}, {"x-qt", "1", "Origin", "null"}} {
			if w := host.do(s, a.method, a.path, a.body, h...); w.Code != 403 {
				t.Errorf("%s %s from another site (%v): %d", a.method, a.path, h, w.Code)
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(store.DataDir, keys.File)); err == nil {
		t.Errorf("something was stored: %s", b)
	}
	if asked != 0 {
		t.Errorf("%d requests upstream", asked)
	}
	// What another site may ask its preflight for isn't granted, and a read's answer isn't shared with it.
	for _, m := range []string{"OPTIONS", "GET"} {
		w := host.do(s, m, "/api/sources", "", "Origin", "https://evil.example", "Access-Control-Request-Method", "PUT", "Access-Control-Request-Headers", "x-qt")
		for k := range w.Header() {
			if strings.HasPrefix(k, "Access-Control-") {
				t.Errorf("%s answers %s", m, k)
			}
		}
	}
	rebound := caller{addr: "127.0.0.1:51000", host: "evil.example:3777"}
	if w := rebound.do(s, "GET", "/api/sources", ""); w.Code != 403 {
		t.Errorf("a name somebody points at this machine: %d", w.Code)
	}
}

func TestDeleteForgets(t *testing.T) {
	s := sourcesServer(t, fine)
	host.do(s, "PUT", "/api/sources/finnhub", `{"fields":{"key":"`+madeUp+`"}}`, "x-qt", "1")
	var forgot []string
	defer providers.OnForget(func(p string) error { forgot = append(forgot, p); return nil })()
	w := host.do(s, "DELETE", "/api/sources/finnhub", "", "x-qt", "1")
	if r := rowOf(t, w.Body.Bytes()); w.Code != 200 || r.State != "not-set" || r.Fields[0].Masked != "" || !slices.Equal(slices.Compact(slices.Clone(forgot)), []string{"finnhub"}) {
		t.Errorf("%d %s, forgot %v", w.Code, w.Body, forgot)
	}
	if b, _ := os.ReadFile(filepath.Join(store.DataDir, keys.File)); bytes.Contains(b, []byte(madeUp)) {
		t.Error("the file still has it")
	}
	if w := host.do(s, "DELETE", "/api/sources/finnhub", "", "x-qt", "1"); w.Code != 404 {
		t.Errorf("again: %d", w.Code)
	}
}

func TestSecContactIsHostOnly(t *testing.T) {
	var agent string
	s := sourcesServer(t, func(r *http.Request) (int, string) { agent = r.UserAgent(); return 200, "{}" })
	c := pairedLaptop(t, s)
	const contact = "made-up.person@contact.example"
	if w := c.do(s, "PUT", "/api/sources/sec/contact", `{"contact":"`+contact+`"}`, "x-qt", "1"); w.Code != 403 {
		t.Errorf("from a paired page: %d", w.Code)
	}
	w := host.do(s, "PUT", "/api/sources/sec/contact", `{"contact":"`+contact+`"}`, "x-qt", "1")
	if r := rowOf(t, w.Body.Bytes()); w.Code != 200 || r.State != "works" || strings.Contains(w.Body.String(), contact) || !strings.HasSuffix(agent, contact) {
		t.Errorf("%d %s, asked as %q", w.Code, w.Body, agent)
	}
	// An empty one stops asking the SEC.
	w = host.do(s, "PUT", "/api/sources/sec/contact", `{"contact":""}`, "x-qt", "1")
	if r := rowOf(t, w.Body.Bytes()); w.Code != 200 || r.State != "not-set" {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// No route repeats a key: not the sources', not health, not the state, not an error, not the files.
func TestNoKeyInAnyAnswer(t *testing.T) {
	var code atomic.Int32 // read by a catalogue's fetch too, which goes on after its request
	code.Store(200)
	s := sourcesServer(t, func(r *http.Request) (int, string) {
		// A provider that repeats what it was sent.
		b, _ := json.Marshal(r.Header)
		return int(code.Load()), `{"error":"` + madeUp + `","url":"` + r.URL.String() + `","h":` + string(b) + `}`
	})
	var logged lockedBuffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	var said strings.Builder
	ask := func(method, path, body string) {
		w := host.do(s, method, path, body, "x-qt", "1")
		said.WriteString(method + " " + strings.ReplaceAll(path, madeUp, "…") + ": " + w.Body.String() + "\n")
		for k, v := range w.Header() {
			said.WriteString(k + ": " + strings.Join(v, ",") + "\n")
		}
	}
	for _, c := range []int32{200, 401, 403, 429, 500} {
		code.Store(c)
		providers.SetLimiter(providers.NewLimiter(nil)) // with room for the whole round
		for _, r := range NewSources(s.sources.keys).Rows() {
			fields := map[string]string{}
			for _, f := range r.Fields {
				fields[f.Name] = madeUp // in the settings' fields too, where a key may be pasted by mistake
			}
			b, _ := json.Marshal(map[string]any{"fields": fields})
			ask("PUT", "/api/sources/"+r.ID, string(b))
			for _, f := range r.Fields {
				if len(f.Options) > 0 {
					fields[f.Name] = f.Options[0]
				}
			}
			b, _ = json.Marshal(map[string]any{"fields": fields})
			ask("PUT", "/api/sources/"+r.ID, string(b))
			ask("POST", "/api/sources/"+r.ID+"/test", "")
		}
		for _, p := range []string{"/api/sources", "/api/health", "/api/state", "/api/candles?symbol=FRED:GDP&tf=1D",
			"/api/candles?symbol=US:AAPL&tf=1D", "/api/candles?symbol=OANDA:EUR_USD&tf=1D", "/api/quotes?symbols=US:AAPL,FRED:GDP",
			"/api/search?q=reliance", "/secrets.json", "/data/secrets.json", "/custom/../data/secrets.json",
			"/custom/..%2f..%2fsecrets.json", "/app/secrets.json", "/api/secrets.json"} {
			ask("GET", p, "")
		}
		ask("POST", "/api/sources/upstox/login", `{"paste":"`+madeUp+`"}`)
	}
	ask("GET", "/api/probe", "") // once: Forex Factory allows two requests in five minutes
	ask("PUT", "/api/sources/finnhub", `{"fields":{"`+madeUp+`":"x"}}`)
	ask("PUT", "/api/sources/"+madeUp, `{"fields":{"key":"x"}}`)
	ask("DELETE", "/api/sources/finnhub", "")
	if strings.Contains(said.String(), madeUp) {
		for _, l := range strings.Split(said.String(), "\n") {
			if strings.Contains(l, madeUp) {
				t.Errorf("%.600s", l)
			}
		}
	}
	if strings.Contains(logged.String(), madeUp) {
		t.Errorf("logged: %s", logged.String())
	}
	if b, _ := os.ReadFile(filepath.Join(store.DataDir, "state.json")); bytes.Contains(b, []byte(madeUp)) {
		t.Error("state.json has the key")
	}
	if b, _ := os.ReadFile(filepath.Join(store.DataDir, "usage.json")); bytes.Contains(b, []byte(madeUp)) {
		t.Error("usage.json has the key")
	}
}

// The keys of a feeds.json go into the store at the start, and serve.
func TestTheServerImportsFeedsOnce(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	defer func() { store.DataDir = old }()
	os.WriteFile(filepath.Join(store.DataDir, "feeds.json"), []byte(`{"oanda":{"token":"`+madeUp+`","account":"live"}}`), 0o644)
	var logged lockedBuffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	s := reopen(t, OpenKeys())
	defer providers.SetKeys(nil)
	var f []SourceField
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		a := rowsOf(t, &host, s)
		i := slices.IndexFunc(a.Rows, func(r SourceRow) bool { return r.ID == "oanda" })
		f = a.Rows[i].Fields
		if f[0].Masked == "" || f[1].Masked != "live" {
			t.Fatalf("meanwhile the key isn't there: %+v", f)
		}
		if _, err := os.Stat(filepath.Join(store.DataDir, "feeds.json.imported")); err == nil && f[0].From == "file" {
			break
		}
	}
	if f[0].From != "file" {
		t.Errorf("%+v", f)
	}
	time.Sleep(50 * time.Millisecond) // the line comes after the file is renamed
	log.SetOutput(os.Stderr)
	if !strings.Contains(logged.String(), "feeds.json.imported") || strings.Contains(logged.String(), madeUp) {
		t.Errorf("logged %q", logged.String())
	}
	h := host.do(s, "GET", "/api/health", "")
	if !strings.Contains(h.Body.String(), `"keyStore":{"backend":"file"}`) {
		t.Errorf("health: %s", h.Body)
	}
}

// The desktop app keeps its proxy's password beside the keys. It is no source: no route shows or changes it.
func TestTheProxyIsNoSource(t *testing.T) {
	s := sourcesServer(t, fine)
	if err := s.sources.keys.Set("proxy", map[string]string{"password": madeUp, "for": "me@host:1080"}); err != nil {
		t.Fatal(err)
	}
	if w := host.do(s, "GET", "/api/sources", ""); strings.Contains(w.Body.String(), "proxy") || strings.Contains(w.Body.String(), madeUp) {
		t.Errorf("%s", w.Body)
	}
	for _, a := range [][2]string{{"PUT", `{"fields":{"password":"x"}}`}, {"DELETE", ""}} {
		if w := host.do(s, a[0], "/api/sources/proxy", a[1], "x-qt", "1"); w.Code != 404 {
			t.Errorf("%s: %d", a[0], w.Code)
		}
	}
	if v, _, _ := s.sources.keys.Get("proxy", "password"); v != madeUp {
		t.Error("it changed")
	}
}

// A server that wasn't given a key store leaves the data folder alone, as one without the counts' file does.
func TestAServerWithoutKeysLeavesTheFolderAlone(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	defer func() { store.DataDir = old }()
	feeds := filepath.Join(store.DataDir, "feeds.json")
	os.WriteFile(feeds, []byte(`{"oanda":{"token":"`+madeUp+`"}}`), 0o644)
	s := reopen(t)
	if w := host.do(s, "PUT", "/api/sources/finnhub", `{"fields":{"key":"`+madeUp+`"}}`, "x-qt", "1"); w.Code != 500 || strings.Contains(w.Body.String(), madeUp) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(feeds); err != nil {
		t.Errorf("feeds.json was moved: %v", err)
	}
	if files, _ := filepath.Glob(filepath.Join(store.DataDir, "secrets.json*")); len(files) > 0 {
		t.Errorf("wrote %q", files)
	}
}

// The programs open the keys under the folder's lock, and Stop closes them before it frees the folder.
func TestStopClosesTheKeys(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	defer func() { store.DataDir = old; providers.SetKeys(nil) }()
	w, err := instance.Acquire(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	k := OpenKeys()
	s := New(Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}, Keys: k})
	if err := k.Set("fred", map[string]string{"key": madeUp}); err != nil {
		t.Fatal(err)
	}
	if v, _, _ := providers.KeyValue("fred", "key"); v != madeUp {
		t.Error("the providers don't read the program's keys")
	}
	if err := s.Stop(&http.Server{Handler: s}, w); err != nil {
		t.Fatal(err)
	}
	if k.Set("fred", map[string]string{"key": "later"}) == nil {
		t.Error("the keys are written after Stop")
	}
	if dir, writable := providers.RefCache(); writable {
		t.Errorf("catalogues are still written to %s", dir)
	}
}

// The host's own app logs in through SourceLogin, which is the login route: a provider without a daily login
// is refused in the route's words, and Angel One without today's code is asked for it.
func TestSourceLoginIsTheRoutes(t *testing.T) {
	s := sourcesServer(t, fine)
	if _, _, err := s.SourceLogin(t.Context(), "finnhub", ""); err == nil || !strings.Contains(err.Error(), "no daily login") {
		t.Errorf("a login of Finnhub: %v", err)
	}
	if _, _, err := s.SourceLogin(t.Context(), "angelone", ""); err == nil || !strings.Contains(err.Error(), "Type today's code") {
		t.Errorf("Angel One without a code: %v", err)
	}
	if s.Sources() != s.sources {
		t.Error("Sources isn't the server's own")
	}
}
