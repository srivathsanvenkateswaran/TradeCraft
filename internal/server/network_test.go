package server

import (
	"errors"
	"net/http"
	"sync"
	"testing"

	"tradecraft/internal/httpx"
)

// network is the providers' network for this package's tests. It is put in once and stays: a provider that
// asks several hosts at once returns with the first answer, and the requests to the others are still on
// their way when the test ends, so the test can't take the transport out again under them.
type network struct {
	mu  sync.Mutex
	now http.RoundTripper // what the running test chose, or nil
}

func (n *network) set(rt http.RoundTripper) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.now = rt
}

func (n *network) RoundTrip(r *http.Request) (*http.Response, error) {
	n.mu.Lock()
	rt := n.now
	n.mu.Unlock()
	if rt != nil {
		return rt.RoundTrip(r)
	}
	// Between tests only a test's own server on this machine answers: a request that outlived its test
	// doesn't reach the real exchange.
	if h := r.URL.Hostname(); h == "127.0.0.1" || h == "localhost" || h == "::1" {
		return http.DefaultTransport.RoundTrip(r)
	}
	return nil, errors.New("no network in tests")
}

var (
	testNet    = &network{}
	useTestNet sync.Once
)

// Online has the providers ask net instead of serving the fixture. The tests in package server_test use it
// too.
func Online(t *testing.T, net http.RoundTripper) {
	useTestNet.Do(func() { httpx.Client.Transport = testNet })
	testNet.set(net)
	httpx.Offline = false // testServer puts Offline back
	t.Cleanup(func() { testNet.set(nil) })
}
