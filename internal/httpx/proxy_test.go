package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// countingProxy is an HTTP proxy that answers every request itself with "via proxy" and keeps what it was
// asked for: the absolute URL of a plain request, the host of a CONNECT.
type countingProxy struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func newCountingProxy(t *testing.T) *countingProxy {
	t.Helper()
	p := &countingProxy{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		if r.Method == http.MethodConnect {
			p.seen = append(p.seen, "CONNECT "+r.Host)
		} else {
			p.seen = append(p.seen, r.URL.String())
		}
		p.mu.Unlock()
		if r.Method == http.MethodConnect {
			http.Error(w, "no tunnels here", http.StatusBadGateway)
			return
		}
		w.Write([]byte("via proxy"))
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *countingProxy) requests() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.seen...)
}

// proxyOf is a proxy function for the server's URL.
func proxyOf(t *testing.T, raw string) func(*http.Request) (*url.URL, error) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return http.ProxyURL(u)
}

// setProxy sets the proxy for a test and puts the environment's back at its end.
func setProxy(t *testing.T, fn func(*http.Request) (*url.URL, error)) {
	t.Helper()
	SetProxy(fn)
	t.Cleanup(func() { SetProxy(nil) })
}

func TestRequestsGoThroughTheProxy(t *testing.T) {
	proxy := newCountingProxy(t)
	setProxy(t, proxyOf(t, proxy.URL))
	got, err := Get(context.Background(), "http://data.example.test/v1/klines?symbol=BTCUSDT", nil)
	if err != nil || string(got) != "via proxy" {
		t.Fatalf("Get through the proxy: %q, %v", got, err)
	}
	if seen := proxy.requests(); len(seen) != 1 || seen[0] != "http://data.example.test/v1/klines?symbol=BTCUSDT" {
		t.Errorf("the proxy saw %v", seen)
	}
}

// The webhooks share Client.Transport, so a proxy set afterwards reaches the transport they hold.
func TestAWebhookGoesThroughTheProxy(t *testing.T) {
	proxy := newCountingProxy(t)
	hook := &http.Client{Transport: Client.Transport} // as alerts/webhook.go and server.go make theirs
	setProxy(t, proxyOf(t, proxy.URL))
	res, err := hook.Post("http://hooks.example.test/T000/B000", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if seen := proxy.requests(); len(seen) != 1 || seen[0] != "http://hooks.example.test/T000/B000" {
		t.Errorf("the proxy saw %v", seen)
	}
}

func TestClearingTheProxyGoesDirect(t *testing.T) {
	proxy := newCountingProxy(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("direct")) }))
	t.Cleanup(origin.Close)
	// An address that the proxy is asked for and answers for, and one that is direct. 127.0.0.1 is the
	// origin's, which only a direct request reaches as itself.
	setProxy(t, proxyOf(t, proxy.URL))
	if got, err := Get(context.Background(), origin.URL+"/x", nil); err != nil || string(got) != "via proxy" {
		t.Fatalf("with the proxy: %q, %v", got, err)
	}
	SetProxy(nil)
	if got, err := Get(context.Background(), origin.URL+"/x", nil); err != nil || string(got) != "direct" {
		t.Fatalf("after clearing it: %q, %v", got, err)
	}
	if n := len(proxy.requests()); n != 1 {
		t.Errorf("the proxy saw %d requests, wanted the one before it was cleared", n)
	}
}

// A proxy that doesn't answer makes the hosts it was asked for look down; clearing it must not leave them
// skipped for the minute.
func TestClearingTheProxyForgetsTheHostsItMadeLookDown(t *testing.T) {
	dead := proxyOf(t, "http://127.0.0.1:1")
	setProxy(t, dead)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	t.Cleanup(origin.Close)
	u, _ := url.Parse(origin.URL)
	if _, err := Get(context.Background(), origin.URL, nil); err == nil {
		t.Fatal("a dead proxy answered")
	}
	if !isDown(u.Host) {
		t.Fatal("the host wasn't marked down by the failed request")
	}
	SetProxy(nil)
	if isDown(u.Host) {
		t.Error("the host is still skipped after the proxy was cleared")
	}
	if got, err := Get(context.Background(), origin.URL, nil); err != nil || string(got) != "ok" {
		t.Errorf("direct again: %q, %v", got, err)
	}
}

func TestAProxyThatRefusesSaysSo(t *testing.T) {
	// A port nothing listens on: grab one and let it go.
	l := httptest.NewServer(nil)
	addr := l.Listener.Addr().String()
	l.Close()
	setProxy(t, proxyOf(t, "http://"+addr))
	_, err := Get(context.Background(), "http://data.example.test/x", nil)
	if err == nil {
		t.Fatal("a closed proxy answered")
	}
	msg := err.Error()
	for _, want := range []string{"data.example.test", "proxy", "http://" + addr} {
		if !strings.Contains(msg, want) {
			t.Errorf("the message %q doesn't say %q", msg, want)
		}
	}
	if e, ok := err.(*Error); !ok || !e.Upstream {
		t.Errorf("the error is %T, wanted an upstream *Error", err)
	}
}

func TestAProxysPasswordIsNotInTheMessage(t *testing.T) {
	l := httptest.NewServer(nil)
	addr := l.Listener.Addr().String()
	l.Close()
	setProxy(t, proxyOf(t, "http://user:hunter2@"+addr))
	_, err := Get(context.Background(), "http://data.example.test/x", nil)
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("the message is %v", err)
	}
}

// The environment's proxy applies while none is set, as before. The environment is read once per process, so
// this runs the check in a process of its own that starts with HTTP_PROXY set.
func TestTheEnvironmentStillCounts(t *testing.T) {
	if os.Getenv("HTTPX_ENV_CHILD") == "1" {
		got, err := Get(context.Background(), "http://data.example.test/env", nil)
		if err != nil || string(got) != "via proxy" {
			t.Fatalf("in the child: %q, %v", got, err)
		}
		return
	}
	proxy := newCountingProxy(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestTheEnvironmentStillCounts$")
	cmd.Env = append(os.Environ(), "HTTPX_ENV_CHILD=1", "HTTP_PROXY="+proxy.URL, "http_proxy="+proxy.URL, "REQUEST_METHOD=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the child failed: %v\n%s", err, out)
	}
	if seen := proxy.requests(); len(seen) != 1 || seen[0] != "http://data.example.test/env" {
		t.Errorf("the proxy from HTTP_PROXY saw %v", seen)
	}
}
