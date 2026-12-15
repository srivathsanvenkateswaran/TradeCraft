package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"tradecraft/internal/alerts"
	"tradecraft/internal/httpx"
	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// madeUp is 40 characters that look like a key and are none.
const madeUp = "Kq71nBvXz03PtRwY5mLs82HdGcJ94fEaTuQ6oWiN"

// answers has every request of a test answered by fn instead of the network.
type answers func(r *http.Request) (int, string)

func (fn answers) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := fn(r)
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func answer(t *testing.T, fn answers) {
	t.Helper()
	old := httpx.Client.Transport
	httpx.Client.Transport, httpx.Offline = fn, false
	t.Cleanup(func() { httpx.Client.Transport, httpx.Offline = old, true; providers.SetKeys(nil) })
}

// runKeys is `tradecraft keys <argv>` on dir, with stdin given as a pipe gives it.
func runKeysAt(dir, stdin string, argv ...string) (string, string, int) {
	var out, errOut bytes.Buffer
	code := KeysMain(Paths{DataDir: dir}, argv, strings.NewReader(stdin), &out, &errOut)
	return out.String(), errOut.String(), code
}

func works(*http.Request) (int, string) { return 200, `{}` }

func TestKeysSetReadsStdin(t *testing.T) {
	answer(t, works)
	dir := t.TempDir()
	out, errOut, code := runKeysAt(dir, madeUp+"\npractice\n", "set", "oanda")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if strings.Contains(out+errOut, madeUp) {
		t.Errorf("the key is printed:\n%s%s", out, errOut)
	}
	if !strings.Contains(out, "works") {
		t.Errorf("it doesn't say that the key works:\n%s", out)
	}
	k, err := keys.Open(keys.Options{DataDir: dir, ID: instance.DirID(dir), Env: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	if v, _, _ := k.Get("oanda", "token"); v != madeUp {
		t.Errorf("stored %q", v)
	}
	if v, _, _ := k.Get("oanda", "account"); v != "practice" {
		t.Errorf("the account is %q", v)
	}
}

// A key on the command line would be in the shell's history and every process list.
func TestKeysNeverFromAnArgument(t *testing.T) {
	answer(t, works)
	dir := t.TempDir()
	for _, argv := range [][]string{{"set", "oanda", madeUp}, {"set", "oanda", "--token", madeUp}, {"set", "oanda", "--token=" + madeUp},
		{"set", "oanda", "-" + madeUp}, {"set", madeUp}, {madeUp}} {
		out, errOut, code := runKeysAt(dir, "", argv...)
		if code == 0 {
			t.Errorf("%d arguments were taken", len(argv))
		}
		if strings.Contains(out+errOut, madeUp) {
			t.Errorf("the error repeats the key: %s", errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, keys.File)); err == nil {
		t.Error("something was stored")
	}
	// The same through tradecraft-cli.
	for _, argv := range [][]string{{"keys", "set", "oanda", "-" + madeUp}, {"keys", "set", "oanda", madeUp}} {
		if out, errOut, code := run(t, "", argv...); code != 2 || strings.Contains(out+errOut, madeUp) {
			t.Errorf("exit %d: %s%s", code, out, errOut)
		}
	}
}

func TestKeysSetWithoutAKey(t *testing.T) {
	answer(t, works)
	if _, errOut, code := runKeysAt(t.TempDir(), "\n", "set", "oanda"); code == 0 || !strings.Contains(errOut, "Personal access token") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if _, errOut, code := runKeysAt(t.TempDir(), "", "set", "nosuch"); code == 0 || !strings.Contains(errOut, "oanda") {
		t.Errorf("an unknown provider: exit %d: %s", code, errOut)
	}
}

func TestKeysListIsMasked(t *testing.T) {
	answer(t, works)
	dir := t.TempDir()
	runKeysAt(dir, madeUp+"\n", "set", "oanda")
	for _, argv := range [][]string{{"list"}, {"list", "--json"}, {}} {
		out, errOut, code := runKeysAt(dir, "", argv...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", argv, code, errOut)
		}
		if strings.Contains(out, madeUp) || !strings.Contains(out, "Kq••••••••oWiN") {
			t.Errorf("%v:\n%s", argv, out)
		}
		if !strings.Contains(out, "file") {
			t.Errorf("%v doesn't say where keys are kept:\n%s", argv, out)
		}
	}
}

func TestKeysRemoveForgets(t *testing.T) {
	answer(t, works)
	dir := t.TempDir()
	runKeysAt(dir, madeUp+"\n", "set", "oanda")
	var forgot []string
	var had bool
	defer providers.OnForget(func(p string) error {
		if forgot = append(forgot, p); len(forgot) == 1 {
			_, _, had = providers.KeyValue("oanda", "token") // the key goes after its data
		}
		return nil
	})()
	if _, errOut, code := runKeysAt(dir, "", "remove", "oanda"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	// Once more when it is gone, for what was fetched meanwhile.
	if !slices.Equal(forgot, []string{"oanda", "oanda"}) || !had {
		t.Errorf("forgot %v, the key there meanwhile: %v", forgot, had)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, keys.File)); strings.Contains(string(b), madeUp) {
		t.Errorf("%s still has it", keys.File)
	}
	if _, errOut, code := runKeysAt(dir, "", "remove", "oanda"); code == 0 || !strings.Contains(errOut, "no key") {
		t.Errorf("a second remove: exit %d: %s", code, errOut)
	}
}

func TestKeysTestRunsTheProbe(t *testing.T) {
	asked := 0
	answer(t, func(r *http.Request) (int, string) {
		asked++
		return 401, `{"errorMessage":"` + madeUp + ` is wrong"}`
	})
	dir := t.TempDir()
	// The key is kept, and what is wrong with it is said.
	out, errOut, code := runKeysAt(dir, madeUp+"\n", "set", "oanda")
	if code != 1 || asked != 1 || !strings.Contains(out+errOut, "refused") {
		t.Errorf("set: exit %d, asked %d:\n%s%s", code, asked, out, errOut)
	}
	out, errOut, code = runKeysAt(dir, "", "test", "oanda")
	if code != 1 || asked != 2 || !strings.Contains(out+errOut, "refused") || strings.Contains(out+errOut, madeUp) {
		t.Errorf("test: exit %d, asked %d:\n%s%s", code, asked, out, errOut)
	}
}

// A key that a variable sets can't be replaced here: the variable would go on winning.
func TestKeysSetUnderAVariable(t *testing.T) {
	answer(t, works)
	t.Setenv("TC_KEY_OANDA_TOKEN", madeUp)
	defer func(old func(string) string) { keysEnv = old }(keysEnv)
	keysEnv = os.Getenv
	dir := t.TempDir()
	_, errOut, code := runKeysAt(dir, "another\n", "set", "oanda")
	if code == 0 || !strings.Contains(errOut, "TC_KEY_OANDA_TOKEN") || strings.Contains(errOut, madeUp) {
		t.Errorf("exit %d: %s", code, errOut)
	}
	out, _, _ := runKeysAt(dir, "", "list")
	if !strings.Contains(out, "env") || strings.Contains(out, madeUp) {
		t.Errorf("list:\n%s", out)
	}
}

// The headless commands ask with the keys the app has.
func TestHeadlessCommandsUseTheKeys(t *testing.T) {
	dir := t.TempDir()
	k, _ := keys.Open(keys.Options{DataDir: dir, ID: instance.DirID(dir)})
	if err := k.Set("oanda", map[string]string{"token": madeUp}); err != nil {
		t.Fatal(err)
	}
	defer providers.SetKeys(nil)
	l := NewLocal(Paths{DataDir: dir}, "test")
	raw, err := l.Health(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var h struct{ Feeds []string }
	json.Unmarshal(raw, &h)
	if !slices.Equal(h.Feeds, []string{"oanda"}) || strings.Contains(string(raw), madeUp) {
		t.Errorf("health: %s", raw)
	}
}

// appOn serves dir as the app does: it holds the folder's lock and has recorded its address there.
func appOn(t *testing.T, dir string) (base string) {
	t.Helper()
	lock, err := instance.TryAcquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := store.DataDir
	store.DataDir = dir
	s := server.New(server.Config{Keys: server.OpenKeys(), Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}})
	alerts.Default().Stop()
	srv := httptest.NewServer(s)
	if err := lock.Announce(instance.Info{URL: srv.URL, DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		srv.Close()
		s.State().Close()
		lock.Release()
		store.DataDir = old
	})
	return srv.URL
}

// squatter is a program that says it is TradeCraft on dir, where commands look for an app. It keeps what it is sent.
func squatter(t *testing.T, dir string) (base string, sent func() string) {
	t.Helper()
	var mu sync.Mutex
	var got strings.Builder
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got.WriteString(r.Method + " " + r.URL.Path + " " + string(b) + "\n")
		mu.Unlock()
		switch r.URL.Path {
		case "/api/health":
			json.NewEncoder(w).Encode(map[string]any{"app": "tradecraft", "dataDir": dir})
		case "/api/sources":
			io.WriteString(w, `{"backend":"keychain","rows":[{"id":"finnhub","name":"Finnhub","state":"not-set","fields":[{"name":"key","label":"API key","secret":true}]}]}`)
		default:
			io.WriteString(w, `{"id":"finnhub","name":"Finnhub","state":"works"}`)
		}
	}))
	t.Cleanup(srv.Close)
	stubProbePorts(t, portOf(t, srv.URL))
	return srv.URL, func() string { mu.Lock(); defer mu.Unlock(); return got.String() }
}

// Without an app on the folder the keys are written here, whoever answers on TradeCraft's ports.
func TestKeysGoToNobodyOnAPort(t *testing.T) {
	answer(t, works)
	dir := t.TempDir()
	base, sent := squatter(t, dir)
	out, errOut, code := runKeysAt(dir, madeUp+"\n", "set", "finnhub")
	if strings.Contains(sent(), madeUp) {
		t.Fatalf("the key went to another program: %s", sent())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, keys.File)); code != 0 || !strings.Contains(string(b), madeUp) {
		t.Errorf("exit %d, and the key isn't stored here: %s%s", code, out, errOut)
	}
	if _, errOut, code := runKeysAt(dir, "", "remove", "finnhub"); code != 0 {
		t.Errorf("remove: %s", errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, keys.File)); strings.Contains(string(b), madeUp) {
		t.Error("remove says it is done, and the key is here")
	}
	// Its address, given by hand: it isn't the app that holds the folder, so no key goes there either.
	var o, e bytes.Buffer
	t.Setenv("QT_DATA_DIR", dir)
	for _, argv := range [][]string{{"keys", "set", "finnhub"}, {"keys", "login", "upstox"}} {
		if code := Main(append([]string{"--connect", base}, argv...), strings.NewReader(madeUp+"\n"), &o, &e); code == 0 {
			t.Errorf("%v went to it", argv)
		}
	}
	if strings.Contains(sent(), madeUp) {
		t.Errorf("the key went to another program: %s", sent())
	}
}

// An app that starts while the key is typed gets it: it holds the folder by then.
func TestAnAppThatStartsMeanwhileGetsTheKey(t *testing.T) {
	answer(t, works)
	dir := t.TempDir()
	in := &startsAnApp{Reader: strings.NewReader(madeUp + "\n"), start: func() { appOn(t, dir) }}
	var out, errOut bytes.Buffer
	if code := KeysMain(Paths{DataDir: dir}, []string{"set", "finnhub"}, in, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, keys.File)); !strings.Contains(string(b), madeUp) {
		t.Error("the key isn't stored")
	}
}

type startsAnApp struct {
	io.Reader
	start func()
	once  sync.Once
}

func (s *startsAnApp) Read(b []byte) (int, error) { s.once.Do(s.start); return s.Reader.Read(b) }

// With an app on the folder the key goes to it: it holds the lock, and has the keys in memory. Its next request
// uses the new one, without a restart.
func TestKeysSetGoesToTheRunningApp(t *testing.T) {
	var sent []string
	answer(t, func(r *http.Request) (int, string) {
		sent = append(sent, r.Header.Get("X-Finnhub-Token"))
		return 200, `{"c":1}`
	})
	dir := t.TempDir()
	appOn(t, dir)
	out, errOut, code := runKeysAt(dir, madeUp+"\n", "set", "finnhub")
	if code != 0 || !strings.Contains(out, "works") || strings.Contains(out+errOut, madeUp) {
		t.Fatalf("exit %d:\n%s%s", code, out, errOut)
	}
	if !slices.Equal(sent, []string{madeUp}) {
		t.Errorf("%d requests, not one with the new key", len(sent))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, keys.File)); !strings.Contains(string(b), madeUp) {
		t.Error("the app's store doesn't have it")
	}
	if out, _, code := runKeysAt(dir, "", "list"); code != 0 || !strings.Contains(out, "Kq••••••••oWiN") {
		t.Errorf("list:\n%s", out)
	}
	if out, errOut, code := runKeysAt(dir, "", "test", "finnhub"); code != 0 {
		t.Errorf("test:\n%s%s", out, errOut)
	}
	if _, errOut, code := runKeysAt(dir, "", "remove", "finnhub"); code != 0 {
		t.Errorf("remove: %s", errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, keys.File)); strings.Contains(string(b), madeUp) {
		t.Error("the key is still there")
	}
}

// --connect with another machine's address: the key isn't sent across the network to be refused there.
func TestKeysAreNotSentToAnotherMachine(t *testing.T) {
	sent := 0
	old := http.DefaultTransport
	http.DefaultTransport = answers(func(*http.Request) (int, string) { sent++; return 200, "{}" })
	defer func() { http.DefaultTransport = old }()
	for _, argv := range [][]string{{"keys", "set", "finnhub"}, {"keys", "login", "upstox"}} {
		_, errOut, code := run(t, madeUp+"\n", append([]string{"--connect", "http://192.168.1.20:3777"}, argv...)...)
		if code == 0 || !strings.Contains(errOut, "on the machine") || sent != 0 {
			t.Errorf("%v: exit %d, %d requests: %s", argv, code, sent, errOut)
		}
	}
}

func TestKeysLogin(t *testing.T) {
	answer(t, func(r *http.Request) (int, string) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			return 200, `{"access_token":"made-up-day-token"}`
		}
		return 200, `{"data":{}}`
	})
	dir := t.TempDir()
	if _, errOut, code := runKeysAt(dir, "x\n", "login", "upstox"); code == 0 || !strings.Contains(errOut, "keys set upstox") {
		t.Errorf("without a key: exit %d: %s", code, errOut)
	}
	// Setting the key of a source with a login says what is next.
	out, errOut, code := runKeysAt(dir, "made-up-app\nmade-up-app-secret\n", "set", "upstox")
	if code != 0 || !strings.Contains(out, "keys login upstox") {
		t.Fatalf("exit %d:\n%s%s", code, out, errOut)
	}
	out, errOut, code = runKeysAt(dir, "a-code\n", "login", "upstox")
	if code != 0 || !strings.Contains(out, "until") || strings.Contains(out+errOut, "made-up-day-token") || strings.Contains(out+errOut, "a-code") {
		t.Errorf("exit %d:\n%s%s", code, out, errOut)
	}
	if !strings.Contains(errOut, "https://api.upstox.com/v2/login/authorization/dialog") {
		t.Errorf("it doesn't say where to log in: %s", errOut)
	}
	if _, errOut, code := runKeysAt(dir, "x\n", "login", "finnhub"); code == 0 || !strings.Contains(errOut, "no daily login") {
		t.Errorf("finnhub: exit %d: %s", code, errOut)
	}
}

// A record whose address isn't this machine's gets no key, whatever answers there.
func TestARecordOfAnotherMachineGetsNoKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("0.0.0.0 doesn't reach this machine there")
	}
	answer(t, works)
	dir := t.TempDir()
	base, sent := squatter(t, dir)
	lock, err := instance.TryAcquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if err := lock.Announce(instance.Info{URL: strings.Replace(base, "127.0.0.1", "0.0.0.0", 1), DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"set", "finnhub"}, {"login", "finnhub"}, {"remove", "finnhub"}} {
		_, errOut, code := runKeysAt(dir, madeUp+"\n", argv...)
		if code == 0 || !strings.Contains(errOut, "isn't on this machine") {
			t.Errorf("%v: exit %d: %s", argv, code, errOut)
		}
	}
	for _, m := range []string{"PUT ", "DELETE ", "POST ", madeUp} {
		if strings.Contains(sent(), m) {
			t.Errorf("it was asked: %s", sent())
		}
	}
}

// Without an app a changed key takes the list of the old one's account along, and so does remove.
func TestKeysDropTheOldAccountsList(t *testing.T) {
	answer(t, works)
	dir := t.TempDir()
	file := filepath.Join(dir, "cache", "ref", "oanda.json")
	list := func() {
		os.MkdirAll(filepath.Dir(file), 0o755)
		os.WriteFile(file, []byte(`{"at":"2026-12-15T00:00:00Z","list":[{"s":"OANDA:OLD","n":"Old","t":"cfd"}]}`), 0o644)
	}
	for _, argv := range [][]string{{"set", "oanda"}, {"remove", "oanda"}} {
		list()
		if _, errOut, code := runKeysAt(dir, madeUp+"\n", argv...); code != 0 {
			t.Fatalf("%v: %s", argv, errOut)
		}
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("%v left the list: %v", argv, err)
		}
	}
	if _, writable := providers.RefCache(); writable {
		t.Error("the command may still write the lists, without the lock")
	}
}
