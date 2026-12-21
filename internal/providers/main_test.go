package providers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// A fake network for the ported Node tests: no live calls. Each test file sets handler.

type call struct {
	host, url string
	headers   http.Header
}

var (
	netMu   sync.Mutex
	calls   []call
	handler func(r *http.Request) (*http.Response, error)
)

type fakeRT struct{}

func (fakeRT) RoundTrip(r *http.Request) (*http.Response, error) {
	netMu.Lock()
	calls = append(calls, call{r.URL.Host, r.URL.String(), r.Header.Clone()})
	h := handler
	netMu.Unlock()
	if h == nil {
		return status(r, 404, "not mocked"), nil
	}
	return h(r)
}

func resetCalls() {
	netMu.Lock()
	calls = nil
	netMu.Unlock()
}

func callList() []call {
	netMu.Lock()
	defer netMu.Unlock()
	return append([]call(nil), calls...)
}

func setHandler(h func(r *http.Request) (*http.Response, error)) {
	netMu.Lock()
	handler = h
	netMu.Unlock()
}

func status(r *http.Request, code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(bytes.NewBufferString(body)), Request: r}
}

func jsonResp(r *http.Request, code int, v any) *http.Response {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	res := status(r, code, "")
	res.Body = io.NopCloser(bytes.NewReader(b))
	res.Header.Set("Content-Type", "application/json")
	return res
}

// drop holds the request open until its deadline, like a firewall that silently drops packets.
func drop(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

var btc []series.Candle

// realTransport is httpx.Client's own transport, which TestMain put aside for fakeRT; the proxy tests put it back.
var realTransport http.RoundTripper

func TestMain(m *testing.M) {
	go watchTests()
	httpx.Timeout = 300 * time.Millisecond
	realTransport = httpx.Client.Transport
	httpx.Client.Transport = fakeRT{}
	FixtureDir = filepath.Join("..", "..", "quant-terminal", "test", "fixtures")
	dir, err := os.MkdirTemp("", "tc-providers-")
	if err != nil {
		panic(err)
	}
	store.DataDir = dir
	raw, err := fixture("btc-1d.json")
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(raw, &btc); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// resetState gives a test file the fresh process the Node suite ran in.
func resetState() {
	httpx.SetProxy(nil) // which forgets the hosts that were down
	httpx.Shared = httpx.NewCache(400)
	binanceHostIdx.Store(0)
	binanceKnownGood.Store(false)
	yahooDownUntil.Store(0)
	usTickersMu.Lock()
	usTickers = nil
	usTickersMu.Unlock()
	binanceSymsMu.Lock()
	binanceSymsLast = nil
	binanceSymsMu.Unlock()
	nqClass.Clear()
	derivHours.Clear()
	olderMismatch.Clear()
	restMu.Lock()
	clear(resting)
	restMu.Unlock()
	feedMu.Lock()
	feedMemo.path = ""
	feedMu.Unlock()
	resetCalls()
	dayCloses.mu.Lock()
	dayCloses.m = nil
	dayCloses.mu.Unlock()
	// An extended-hours quote's daily bars load in the background (sessCloses): a test's loads end before the
	// next test, whose requests they would otherwise share the sources' budget with, and none is kept.
	for end := time.Now().Add(5 * time.Second); sessCloses.Busy() > 0 && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	sessCloses.mu.Lock()
	clear(sessCloses.m)
	sessCloses.mu.Unlock()
	setHandler(nil)
}
