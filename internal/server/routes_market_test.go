package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// binanceRows is the network with Binance on it, which has these daily rows [open, high, low, close, volume]
// for every symbol. Nothing else answers.
type binanceRows [][5]string

func (rows binanceRows) RoundTrip(r *http.Request) (*http.Response, error) {
	res := &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("no network in tests")), Request: r}
	if strings.HasSuffix(r.URL.Path, "/api/v3/klines") {
		out := make([][]any, len(rows))
		for i, v := range rows {
			out[i] = []any{time.Now().UnixMilli() - int64(len(rows)-i)*86400000, v[0], v[1], v[2], v[3], v[4]}
		}
		b, _ := json.Marshal(out)
		res.StatusCode, res.Body = 200, io.NopCloser(strings.NewReader(string(b)))
	}
	return res, nil
}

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

// online has the providers ask net instead of serving the fixture.
func online(t *testing.T, net http.RoundTripper) {
	useTestNet.Do(func() { httpx.Client.Transport = testNet })
	testNet.set(net)
	httpx.Offline = false // testServer puts Offline back
	t.Cleanup(func() { testNet.set(nil) })
}

// A bar that isn't all numbers doesn't cost the chart, as JSON has no NaN: one without a price is left out,
// and a volume there isn't is 0, which is what web/js/chart.js and the indicators make of a missing one.
func TestCandlesThatArentNumbers(t *testing.T) {
	_, do := testServer(t)
	online(t, binanceRows{
		{"1", "2", "0.5", "1.5", "10"},
		{"1", "2", "0.5", "1.6", "n/a"},
		{"1", "n/a", "0.5", "1.7", "10"},
		{"1", "2", "0.5", "1.8", "30"},
	})
	const path = "/api/candles?symbol=BINANCE:ODDAUSDT&tf=1D&limit=100"
	st, b := do("GET", path, "")
	var ch series.Chart
	if err := json.Unmarshal(b, &ch); st != 200 || err != nil || len(ch.Candles) != 3 {
		t.Fatalf("%d %s", st, b)
	}
	for i, want := range []struct{ close, volume float64 }{{1.5, 10}, {1.6, 0}, {1.8, 30}} {
		if c := ch.Candles[i]; c.Close != want.close || c.Volume != want.volume {
			t.Errorf("bar %d: %+v, want %+v", i, c, want)
		}
	}
	if strings.Contains(string(b), "null") {
		t.Errorf("%s", b)
	}
	// The bars the cache shares with the desktop's window are as they were.
	shared, err := providers.LoadCandles(context.Background(), "BINANCE:ODDAUSDT", "1D", 100)
	if err != nil || len(shared.Candles) != 4 || !math.IsNaN(shared.Candles[1].Volume) || !math.IsNaN(shared.Candles[2].High) || shared.Candles[3].Close != 1.8 {
		t.Errorf("in the cache: %+v, %v", shared.Candles, err)
	}
	if _, again := do("GET", path, ""); string(again) != string(b) {
		t.Errorf("asked again: %s", again)
	}
}

// Bars of which none has a price are a fault of the data, not a market without any.
func TestCandlesWithoutAnyPrice(t *testing.T) {
	_, do := testServer(t)
	online(t, binanceRows{{"n/a", "n/a", "n/a", "n/a", "1"}, {"n/a", "n/a", "n/a", "n/a", "2"}})
	if st, b := do("GET", "/api/candles?symbol=BINANCE:ODDBUSDT&tf=1D&limit=100", ""); st != 502 || errorOf(b) != "2 bars had no price" {
		t.Errorf("%d %s", st, b)
	}
}
