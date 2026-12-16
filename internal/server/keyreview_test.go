package server

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/providers"
	"tradecraft/internal/store"
)

// A paired browser asks for a test as often as it likes, and the host's quota isn't spent on it.
func TestAPairedBrowsersTestsAreFew(t *testing.T) {
	var mu sync.Mutex
	asked, code := 0, 401
	s := sourcesServer(t, func(*http.Request) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		asked++
		return code, "[]"
	})
	host.do(s, "PUT", "/api/sources/fmp", `{"fields":{"apiKey":"`+madeUp+`"}}`, "x-qt", "1")
	c := pairedLaptop(t, s)
	test := func(c *caller) string {
		return rowOf(t, c.do(s, "POST", "/api/sources/fmp/test", "", "x-qt", "1", "Origin", "http://pi.local:3777").Body.Bytes()).State
	}
	for range 12 {
		if st := test(c); st != "refused" {
			t.Errorf("the row says %s", st)
		}
	}
	if asked != 1 {
		t.Errorf("%d requests for a key that was refused", asked)
	}
	code = 200
	w := host.do(s, "POST", "/api/sources/fmp/test", "", "x-qt", "1")
	if st := rowOf(t, w.Body.Bytes()).State; st != "works" || asked != 2 {
		t.Errorf("the host's test: %s, %d requests", st, asked)
	}
	for range 12 {
		test(c)
	}
	if asked != 2 {
		t.Errorf("%d requests for a key that was just tried", asked)
	}
}

// The keys are opened before the program listens or has a window. What may wait for the user to unlock the
// keychain comes after that: the keys of a feeds.json serve from the file until they are moved.
func TestOpeningTheKeysMovesNothing(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	defer func() { store.DataDir = old; providers.SetKeys(nil) }()
	feeds := filepath.Join(store.DataDir, "feeds.json")
	os.WriteFile(feeds, []byte(`{"oanda":{"token":"`+madeUp+`"}}`), 0o644)
	k := OpenKeys()
	defer k.Close()
	if _, err := os.Stat(feeds); err != nil {
		t.Fatalf("it waited for the store: %v", err)
	}
	providers.SetKeys(k)
	if v, from, _ := providers.KeyValue("oanda", "token"); v != madeUp || from != keys.FromFeeds {
		t.Errorf("the key is from %q", from)
	}
}

func TestLimitsSayWhatTheyCount(t *testing.T) {
	s := sourcesServer(t, fine)
	r, err := s.sources.Row("tiingo")
	if err != nil {
		t.Fatal(err)
	}
	want := []SourceLimit{{N: 50, Per: 3600, What: "requests"}, {N: 1000, Per: 86400, What: "requests"}, {N: 500, Per: 30 * 86400, What: "symbols"}, {N: 1_000_000_000, Per: 30 * 86400, What: "bytes"}}
	if !slices.Equal(r.Usage.Limits, want) {
		t.Errorf("%+v", r.Usage.Limits)
	}
}

// A setting stored beside a key that only feeds.json has takes the key along: the two are never mixed from two
// places, so on its own it would do nothing.
func TestASettingTakesTheFilesKeyAlong(t *testing.T) {
	s := sourcesServer(t, func(*http.Request) (int, string) { return 200, `{"bars":{}}` })
	// A file from after the import: that stays the user's.
	os.WriteFile(filepath.Join(store.DataDir, "feeds.json.imported"), []byte(`{}`), 0o600)
	os.WriteFile(filepath.Join(store.DataDir, "feeds.json"), []byte(`{"alpaca":{"keyId":"made-up-id","secretKey":"`+madeUp+`"}}`), 0o644)
	w := host.do(s, "PUT", "/api/sources/alpaca", `{"fields":{"feed":"sip"}}`, "x-qt", "1")
	r := rowOf(t, w.Body.Bytes())
	for _, f := range r.Fields {
		if f.From != keys.FromFile || f.Masked == "" {
			t.Errorf("%+v", f)
		}
	}
	if v, _, _ := providers.KeyValue("alpaca", "feed"); v != "sip" {
		t.Errorf("the feed is %q", v)
	}
}

// A login that is under way while the key is removed leaves no token behind.
func TestNoLoginOutlivesItsKey(t *testing.T) {
	asked, answer := make(chan struct{}), make(chan struct{})
	s := sourcesServer(t, func(r *http.Request) (int, string) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			close(asked)
			<-answer
			return 200, `{"access_token":"made-up-day-token"}`
		}
		return 200, "{}"
	})
	host.do(s, "PUT", "/api/sources/upstox", `{"fields":{"api_key":"`+madeUp+`","api_secret":"made-up-app-secret"}}`, "x-qt", "1")
	var wg sync.WaitGroup
	wg.Go(func() { host.do(s, "POST", "/api/sources/upstox/login", `{"paste":"a-code"}`, "x-qt", "1") })
	<-asked
	wg.Go(func() { host.do(s, "DELETE", "/api/sources/upstox", "", "x-qt", "1") })
	time.Sleep(50 * time.Millisecond)
	close(answer)
	wg.Wait()
	if b, _ := os.ReadFile(filepath.Join(store.DataDir, keys.File)); strings.Contains(string(b), "made-up-day-token") {
		t.Errorf("the key is gone and the token is there: %s", b)
	}
}

// A login that asks for the listener while the server stops doesn't open it again.
func TestNoListenerAfterStop(t *testing.T) {
	s := upstoxServer(t)
	w, err := instance.Acquire(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Stop(&http.Server{Handler: s}, w); err != nil {
		t.Fatal(err)
	}
	s.startUpstoxLogin()
	if at := s.oauth.address(); at != "" {
		t.Errorf("it listens on %s", at)
	}
}

// The browser that TradeCraft opens isn't given the keys in its environment.
func TestTheBrowserGetsNoKeys(t *testing.T) {
	t.Setenv("TC_KEY_FINNHUB_KEY", madeUp)
	cmd := browser("http://127.0.0.1:1/")
	if len(cmd.Environ()) < 2 || slices.ContainsFunc(cmd.Environ(), func(v string) bool { return strings.Contains(v, madeUp) }) {
		t.Errorf("%d variables, the key among them", len(cmd.Environ()))
	}
}

// A key that works is tried again for a paired browser every ten minutes at most: FMP allows 250 requests a day.
func TestAWorkingKeyIsTriedRarelyForAPairedBrowser(t *testing.T) {
	asked, code := 0, 200
	s := sourcesServer(t, func(*http.Request) (int, string) { asked++; return code, "[]" })
	host.do(s, "PUT", "/api/sources/fmp", `{"fields":{"apiKey":"`+madeUp+`"}}`, "x-qt", "1")
	c := pairedLaptop(t, s)
	after := func(d time.Duration) int {
		s.sources.mu.Lock()
		s.sources.tested["fmp"] = time.Now().Add(-d)
		s.sources.mu.Unlock()
		n := asked
		c.do(s, "POST", "/api/sources/fmp/test", "", "x-qt", "1", "Origin", "http://pi.local:3777")
		return asked - n
	}
	if n := after(time.Minute); n != 0 {
		t.Errorf("%d requests a minute after it worked", n)
	}
	if n := after(11 * time.Minute); n != 1 {
		t.Errorf("%d requests after eleven minutes", n)
	}
	// One that couldn't be tried is tried again sooner.
	code = 500
	host.do(s, "POST", "/api/sources/fmp/test", "", "x-qt", "1")
	code = 200
	if n := after(time.Minute); n != 1 {
		t.Errorf("%d requests a minute after a failure", n)
	}
}

// An import that stored the keys and couldn't finish doesn't say that the file was renamed.
func TestAnUnfinishedImportDoesntSayItMoved(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	defer func() { store.DataDir = old; providers.SetKeys(nil) }()
	s := reopen(t)
	k := OpenKeys()
	defer k.Close()
	feeds := filepath.Join(store.DataDir, "feeds.json")
	// Alpaca's are stored, and OANDA's can't be.
	os.WriteFile(feeds, []byte(`{"alpaca":{"keyId":"made-up-id","secretKey":"`+madeUp+`"},"oanda":{"token":"`+strings.Repeat("k", 3000)+`"}}`), 0o644)
	var logged lockedBuffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	s.importFeeds(k, store.DataDir)
	if !strings.Contains(logged.String(), "stay there") || strings.Contains(logged.String(), "feeds.json.imported") {
		t.Errorf("logged %q", logged.String())
	}
}

// Only a web address is given to the system's browser, and Windows opens it without cmd's start.
func TestTheBrowserOpensOnlyWebAddresses(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux"} {
		for _, bad := range []string{"file:///Applications/Calculator.app", "-a Calculator", "/news-flow/", "javascript:alert(1)", "ms-settings:", "https://u@example.com/", "https:///x"} {
			if argv := browserArgs(goos, bad); argv != nil {
				t.Errorf("%s: %q is opened with %q", goos, bad, argv)
			}
		}
		argv := browserArgs(goos, "https://example.com/a?x=1&y=2")
		if len(argv) == 0 || argv[len(argv)-1] != "https://example.com/a?x=1&y=2" {
			t.Errorf("%s: a web address is opened with %q", goos, argv)
		}
		if goos == "windows" && len(argv) > 0 && strings.EqualFold(argv[0], "cmd") {
			t.Errorf("Windows opens it with %q", argv)
		}
	}
}
