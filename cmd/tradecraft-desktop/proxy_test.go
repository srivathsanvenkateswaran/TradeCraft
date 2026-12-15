package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/httpx"
	"tradecraft/internal/store"
)

// recordingProxy is an HTTP proxy that answers a plain request itself and refuses a tunnel, and keeps what it
// was asked for.
type recordingProxy struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func newRecordingProxy(t *testing.T) *recordingProxy {
	t.Helper()
	p := &recordingProxy{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		if r.Method == http.MethodConnect {
			p.seen = append(p.seen, "CONNECT "+r.Host)
		} else {
			p.seen = append(p.seen, r.Method+" "+r.URL.String())
		}
		p.mu.Unlock()
		if r.Method == http.MethodConnect {
			http.Error(w, "no tunnels", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *recordingProxy) requests() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.seen...)
}

// withProxy applies a proxy for a test and the environment's again after it.
func withProxy(t *testing.T, raw string) {
	t.Helper()
	if err := applyProxy(raw); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { applyProxy("") })
}

func TestProxyFuncKinds(t *testing.T) {
	for _, ok := range []string{"http://h:8080", "https://h", "socks5://u:p@h:1080", "HTTP://H:3128", "  http://h:8080  "} {
		fn, err := proxyFunc(ok)
		if err != nil || fn == nil {
			t.Errorf("%q was refused: %v", ok, err)
			continue
		}
		got, err := fn(&http.Request{URL: &url.URL{Scheme: "https", Host: "data.example.test"}})
		if err != nil || got == nil || got.Hostname() == "" {
			t.Errorf("%q gives the proxy %v, %v", ok, got, err)
		}
	}
	// The scheme and host come out in the lower case that Go's transport looks for.
	fn, _ := proxyFunc("HTTP://Proxy.Example:8080")
	if got, _ := fn(&http.Request{URL: &url.URL{Scheme: "https", Host: "x"}}); got.Scheme != "http" {
		t.Errorf("the scheme is %q", got.Scheme)
	}
	for _, bad := range []string{"ftp://h", "h:8080", "http://", "http:///path", "://h", "socks4://h:1080", "http://h:99999", "http://h:abc", "http://h:0", "localhost", "http://[::1"} {
		fn, err := proxyFunc(bad)
		if err == nil || fn != nil {
			t.Errorf("%q was accepted", bad)
			continue
		}
		if !strings.Contains(err.Error(), "http://host:8080") {
			t.Errorf("the message for %q doesn't show a URL that works: %v", bad, err)
		}
	}
	if fn, err := proxyFunc(""); fn != nil || err != nil {
		t.Errorf("an empty URL is %v, %v, wanted none and no error", fn != nil, err)
	}
	if fn, err := proxyFunc("   "); fn != nil || err != nil {
		t.Errorf("a blank URL is %v, %v, wanted none and no error", fn != nil, err)
	}
}

func TestApplyProxyLeavesTheOldOneForABadURL(t *testing.T) {
	proxy := newRecordingProxy(t)
	withProxy(t, proxy.URL)
	if err := applyProxy("ftp://nope"); err == nil {
		t.Fatal("a URL that isn't a proxy was applied")
	}
	if _, err := httpx.Get(context.Background(), "http://data.example.test/still", nil); err != nil {
		t.Logf("(the proxy answers 204) %v", err)
	}
	if seen := proxy.requests(); len(seen) != 1 || seen[0] != "GET http://data.example.test/still" {
		t.Errorf("the proxy saw %v, wanted the request after the refused change", seen)
	}
}

// Every way the process reaches out takes the proxy: a provider's request, a live socket, and an alert's
// webhook through the app's own server. (Deriv's socket is checked in internal/providers.)
func TestRequestsGoThroughTheProxy(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	proxy := newRecordingProxy(t)
	withProxy(t, proxy.URL)

	// A provider's request: the proxy is asked to tunnel to the provider's host, and refuses.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := (&providerData{}).Candles(ctx, "BINANCE:BTCUSDT", "1h", 10); err == nil {
		t.Error("the proxy refused every tunnel and the candles loaded")
	}
	var tunnels []string
	for _, r := range proxy.requests() {
		if strings.HasPrefix(r, "CONNECT ") {
			tunnels = append(tunnels, r)
		}
	}
	if len(tunnels) == 0 {
		t.Errorf("the proxy was asked for no tunnel: %v", proxy.requests())
	}

	// A live socket.
	before := len(proxy.requests())
	if c, err := live.Dial(ctx, "ws://stream.example.test/ws/btcusdt@kline_1h"); err == nil {
		c.Close()
		t.Error("the proxy answered 204 and the socket opened")
	}
	if seen := proxy.requests()[before:]; len(seen) != 1 || seen[0] != "GET http://stream.example.test/ws/btcusdt@kline_1h" {
		t.Errorf("the socket's dial reached the proxy as %v", seen)
	}
}

func TestAWebhookGoesThroughTheProxy(t *testing.T) {
	home := tempHome(t)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	proxy := newRecordingProxy(t)
	withProxy(t, proxy.URL)
	req, _ := http.NewRequest(http.MethodPost, d.info.URL+"/api/webhook-test", strings.NewReader(`{"url":"http://hooks.example.test/T000"}`))
	req.Header.Set("x-qt", "1")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if seen := proxy.requests(); len(seen) != 1 || seen[0] != "POST http://hooks.example.test/T000" {
		t.Errorf("the proxy saw %v (the test's answer was HTTP %d)", seen, res.StatusCode)
	}
}

func TestClearingTheProxyGoesDirect(t *testing.T) {
	proxy := newRecordingProxy(t)
	withProxy(t, proxy.URL)
	httpx.Get(context.Background(), "http://data.example.test/a", nil)
	if n := len(proxy.requests()); n != 1 {
		t.Fatalf("with the proxy set it saw %d requests, wanted 1", n)
	}
	if err := applyProxy(""); err != nil {
		t.Fatal(err)
	}
	httpx.Get(context.Background(), "http://data.example.test/b", nil) // fails: nothing is at that name
	if n := len(proxy.requests()); n != 1 {
		t.Errorf("after clearing the field the proxy saw %d requests, wanted still 1", n)
	}
}

// A request to this machine isn't sent to the proxy: an alert's webhook to a program here would fail there.
func TestLoopbackDoesntGoThroughTheProxy(t *testing.T) {
	proxy := newRecordingProxy(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("direct")) }))
	t.Cleanup(origin.Close)
	withProxy(t, proxy.URL)
	if got, err := httpx.Get(context.Background(), origin.URL+"/hook", nil); err != nil || string(got) != "direct" {
		t.Errorf("a request to 127.0.0.1: %q, %v", got, err)
	}
	if n := len(proxy.requests()); n != 0 {
		t.Errorf("the proxy saw %v", proxy.requests())
	}
	fn, _ := proxyFunc(proxy.URL)
	for host, want := range map[string]bool{
		"localhost": true, "LOCALHOST": true, "127.0.0.1": true, "127.1.2.3": true, "[::1]": true, "app.localhost": true,
		"example.com": false, "128.0.0.1": false, "10.0.0.1": false, "localhost.example.com": false,
	} {
		got, _ := fn(&http.Request{URL: &url.URL{Scheme: "http", Host: host}})
		if (got == nil) != want {
			t.Errorf("%s: bypass %v, want %v", host, got == nil, want)
		}
	}
}

func TestAProxyThatRefusesSaysSo(t *testing.T) {
	l := httptest.NewServer(nil)
	addr := l.Listener.Addr().String()
	l.Close()
	withProxy(t, "http://"+addr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := httpx.Get(ctx, "http://data.example.test/x", nil)
	if err == nil || !strings.Contains(err.Error(), "the proxy http://"+addr+" didn't answer") {
		t.Errorf("the load's error is %v", err)
	}
}
