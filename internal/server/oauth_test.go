package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/keys"
	"tradecraft/internal/providers"
	"tradecraft/internal/store"
)

// upstoxServer is a server with an Upstox app's key, whose login listener takes a free port.
func upstoxServer(t *testing.T) *Server {
	t.Helper()
	old := oauthAddr
	oauthAddr = "127.0.0.1:0"
	t.Cleanup(func() { oauthAddr = old })
	s := sourcesServer(t, func(r *http.Request) (int, string) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			b, _ := io.ReadAll(r.Body)
			f, _ := url.ParseQuery(string(b))
			if f.Get("code") != "the-code" {
				return 401, `{}`
			}
			return 200, `{"access_token":"made-up-day-token"}`
		}
		return 200, `{"data":{}}`
	})
	w := host.do(s, "PUT", "/api/sources/upstox", `{"fields":{"api_key":"`+madeUp+`","api_secret":"made-up-app-secret"}}`, "x-qt", "1")
	if r := rowOf(t, w.Body.Bytes()); w.Code != 200 || r.State != "expired" || r.Login == nil || r.Login.Redirect != providers.UpstoxRedirect || r.Login.Kind != "browser" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return s
}

type loginAnswer struct {
	URL       string
	Listening bool
	Row       *SourceRow
}

func login(t *testing.T, s *Server, body string) (int, loginAnswer, string) {
	t.Helper()
	w := host.do(s, "POST", "/api/sources/upstox/login", body, "x-qt", "1")
	var a loginAnswer
	json.Unmarshal(w.Body.Bytes(), &a)
	return w.Code, a, w.Body.String()
}

func stateOf(t *testing.T, a loginAnswer) string {
	t.Helper()
	u, err := url.Parse(a.URL)
	if err != nil || u.Query().Get("state") == "" {
		t.Fatalf("the login's address is %q", a.URL)
	}
	return u.Query().Get("state")
}

func TestUpstoxLoginOpensAndClosesTheListener(t *testing.T) {
	s := upstoxServer(t)
	if s.oauth.address() != "" {
		t.Fatal("it listens before a login")
	}
	code, a, body := login(t, s, `{}`)
	if code != 200 || !a.Listening || strings.Contains(body, "made-up-app-secret") {
		t.Fatalf("%d %s", code, body)
	}
	at := "http://" + s.oauth.address()
	if !strings.HasPrefix(at, "http://127.0.0.1:") {
		t.Fatalf("it listens on %s", at)
	}
	get := func(path string) (int, string) {
		res, err := http.Get(at + path)
		if err != nil {
			return 0, err.Error()
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	// Nothing else is there, and an address that isn't this login's neither logs in nor closes it.
	for path, want := range map[string]int{"/": 404, "/api/sources": 404, "/oauth/upstox": 400, "/oauth/upstox?code=the-code&state=not-ours": 400} {
		if st, _ := get(path); st != want {
			t.Errorf("%s: %d, want %d", path, st, want)
		}
	}
	// A name somebody points at this machine isn't answered.
	req, _ := http.NewRequest("GET", at+"/oauth/upstox?code=the-code&state="+stateOf(t, a), nil)
	req.Host = "evil.example"
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 404 {
		t.Errorf("another Host: %v, %v", res, err)
	}
	st, page := get("/oauth/upstox?code=the-code&state=" + stateOf(t, a))
	if st != 200 || strings.Contains(page, "the-code") || strings.Contains(page, "made-up-day-token") {
		t.Errorf("%d %s", st, page)
	}
	waitClosed(t, s)
	row, _ := s.sources.Row("upstox")
	if row.Login.Expires == nil || !row.Login.Expires.After(time.Now()) || row.State == "expired" {
		t.Errorf("%+v", row)
	}
}

func waitClosed(t *testing.T, s *Server) {
	t.Helper()
	for range 200 {
		if s.oauth.address() == "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the listener is still open")
}

func TestTheUnusedListenerCloses(t *testing.T) {
	old := oauthWait
	oauthWait = 50 * time.Millisecond
	defer func() { oauthWait = old }()
	s := upstoxServer(t)
	if _, a, _ := login(t, s, `{}`); !a.Listening {
		t.Fatal("not listening")
	}
	waitClosed(t, s)
}

// The listener's port taken by something else: the login goes on with the pasted address.
func TestUpstoxPaste(t *testing.T) {
	s := upstoxServer(t)
	oauthAddr = "127.0.0.1:not-a-port"
	code, a, body := login(t, s, `{}`)
	if code != 200 || a.Listening || a.URL == "" {
		t.Fatalf("%d %s", code, body)
	}
	if code, _, body := login(t, s, `{"paste":"`+providers.UpstoxRedirect+`?code=the-code&state=other"}`); code != 400 {
		t.Errorf("another login's address: %d %s", code, body)
	}
	code, a, body = login(t, s, `{"paste":"`+providers.UpstoxRedirect+`?code=the-code&state=`+stateOf(t, a)+`"}`)
	if code != 200 || a.Row == nil || a.Row.Login.Expires == nil || strings.Contains(body, "made-up-day-token") {
		t.Errorf("%d %s", code, body)
	}
	// A new key ends the old one's login.
	w := host.do(s, "PUT", "/api/sources/upstox", `{"fields":{"api_key":"another-made-up-key"}}`, "x-qt", "1")
	if r := rowOf(t, w.Body.Bytes()); r.State != "expired" {
		t.Errorf("%s", w.Body)
	}
	if w := host.do(s, "POST", "/api/sources/finnhub/login", `{}`, "x-qt", "1"); w.Code != 400 {
		t.Errorf("a source without a login: %d %s", w.Code, w.Body)
	}
}

// Angel One's code of the day: taken on the host only, sent once, kept nowhere and in no answer.
func TestAngelOneLoginIsHostOnly(t *testing.T) {
	var bodies []string
	s := sourcesServer(t, func(r *http.Request) (int, string) {
		if strings.HasSuffix(r.URL.Path, "/loginByPassword") {
			b, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(b))
			return 200, `{"status":true,"data":{"jwtToken":"made-up-day-token","feedToken":"made-up-feed"}}`
		}
		return 200, `{"status":true,"data":{}}`
	})
	w := host.do(s, "PUT", "/api/sources/angelone", `{"fields":{"apiKey":"`+madeUp+`","clientCode":"A1234567","pin":"made-up-pin"}}`, "x-qt", "1")
	if r := rowOf(t, w.Body.Bytes()); w.Code != 200 || r.Login == nil || r.Login.Kind != "code" || r.State != "expired" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	const code = "604182"
	c := pairedLaptop(t, s)
	if w := c.do(s, "POST", "/api/sources/angelone/login", `{"totp":"`+code+`"}`, "x-qt", "1"); w.Code != 403 || len(bodies) != 0 {
		t.Errorf("from a paired page: %d, %d logins", w.Code, len(bodies))
	}
	if w := host.do(s, "POST", "/api/sources/angelone/login", `{}`, "x-qt", "1"); w.Code != 400 {
		t.Errorf("without a code: %d", w.Code)
	}
	w = host.do(s, "POST", "/api/sources/angelone/login", `{"totp":"`+code+`"}`, "x-qt", "1")
	var a loginAnswer
	json.Unmarshal(w.Body.Bytes(), &a)
	if w.Code != 200 || a.Row == nil || a.Row.Login.Expires == nil || len(bodies) != 1 {
		t.Fatalf("%d %s, %d logins", w.Code, w.Body, len(bodies))
	}
	for _, secret := range []string{code, "made-up-day-token", "made-up-pin", "made-up-feed"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("the answer has %s", secret)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(store.DataDir, keys.File)); strings.Contains(string(b), code) {
		t.Error("the code is stored")
	}
}
