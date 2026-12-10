//go:build !js

package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/httpx"
)

// connectProxy is an HTTP proxy that keeps the hosts it was asked to tunnel to and refuses every tunnel.
type connectProxy struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func newConnectProxy(t *testing.T) *connectProxy {
	t.Helper()
	p := &connectProxy{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.seen = append(p.seen, r.Method+" "+r.Host)
		p.mu.Unlock()
		http.Error(w, "no tunnels", http.StatusBadGateway)
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *connectProxy) requests() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.seen...)
}

// useRealTransport gives the shared client its own transport for a test, and a proxy to use it with.
func useRealTransport(t *testing.T, fn func(*http.Request) (*url.URL, error)) {
	t.Helper()
	httpx.Client.Transport = realTransport
	httpx.SetProxy(fn)
	t.Cleanup(func() {
		httpx.SetProxy(nil)
		httpx.Client.Transport = fakeRT{}
	})
}

// Deriv's socket is dialled with the shared client, so it takes the proxy that httpx.SetProxy set: the proxy is
// asked to tunnel to Deriv's host.
func TestDerivsSocketGoesThroughTheProxy(t *testing.T) {
	proxy := newConnectProxy(t)
	u, _ := url.Parse(proxy.URL)
	useRealTransport(t, http.ProxyURL(u))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := &wsConn{}
	err := c.open(ctx)
	if err == nil {
		t.Fatal("the proxy refused the tunnel and the socket opened")
	}
	if seen := proxy.requests(); len(seen) != 1 || seen[0] != "CONNECT api.derivws.com:443" {
		t.Errorf("the proxy saw %v", seen)
	}
}

func TestDerivsSocketNamesAProxyThatIsDown(t *testing.T) {
	l := httptest.NewServer(nil)
	addr := l.Listener.Addr().String()
	l.Close()
	u, _ := url.Parse("http://" + addr)
	useRealTransport(t, http.ProxyURL(u))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := (&wsConn{}).open(ctx)
	if err == nil || !strings.Contains(err.Error(), "Deriv") || !strings.Contains(err.Error(), "http://"+addr) {
		t.Errorf("the error is %v", err)
	}
}
