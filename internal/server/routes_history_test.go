package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/jsonx"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// GET /api/candles with end=: the bars before a time, for replay and compare.

// roundTripFunc is a RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func chartOf(t *testing.T, b []byte) series.Chart {
	t.Helper()
	var ch series.Chart
	if err := json.Unmarshal(b, &ch); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return ch
}

func TestCandlesWithEnd(t *testing.T) {
	_, do := testServer(t)
	code, b := do("GET", "/api/candles?symbol=BTCUSDT&tf=1D&limit=30", "")
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	latest := chartOf(t, b).Candles
	end := latest[20].Time
	code, b = do("GET", fmt.Sprintf("/api/candles?symbol=BTCUSDT&tf=1D&limit=10&end=%d", end), "")
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	ch := chartOf(t, b)
	if len(ch.Candles) != 10 || ch.Provider != "fixture" {
		t.Fatalf("%d bars from %s", len(ch.Candles), ch.Provider)
	}
	for i, c := range ch.Candles {
		if c != latest[10+i] {
			t.Fatalf("bar %d: %+v, want %+v", i, c, latest[10+i])
		}
	}
}

func TestCandlesWithoutEndIsUnchanged(t *testing.T) {
	_, do := testServer(t)
	want, err := providers.GetCandles(context.Background(), "BTCUSDT", "1h", 200)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, _ := jsonx.Marshal(want)
	for _, q := range []string{"", "&end="} {
		code, b := do("GET", "/api/candles?symbol=BTCUSDT&tf=1h&limit=200"+q, "")
		if code != 200 || string(b) != string(wantJSON) {
			t.Errorf("%q: %d, the answer isn't GetCandles':\n%.200s\n%.200s", q, code, b, wantJSON)
		}
	}
}

func TestNoHistoryIs422(t *testing.T) {
	_, do := testServer(t)
	online(t, nil) // no network: Kraken can't take an end time, which is known before any request
	code, b := do("GET", "/api/candles?symbol=KRAKEN:XBTUSD&tf=1D&limit=100&end=1600000000", "")
	var reply struct {
		Error     string `json:"error"`
		NoHistory bool   `json:"noHistory"`
	}
	if err := json.Unmarshal(b, &reply); err != nil {
		t.Fatal(err)
	}
	if code != 422 || !reply.NoHistory || reply.Error != providers.ErrNoHistory.Error() {
		t.Errorf("%d %s, want 422 with noHistory", code, b)
	}
}

func TestABadEndIsA400(t *testing.T) {
	_, do := testServer(t)
	for _, end := range []string{"abc", "1e30", "-5", "1600000000.5", "99999999999999999999"} {
		code, b := do("GET", "/api/candles?symbol=BTCUSDT&tf=1D&limit=10&end="+end, "")
		if code != 400 || errorOf(b) == "" {
			t.Errorf("end=%s: %d %s, want a 400", end, code, b)
		}
	}
}

// A page asked for with end= is for one page of one chart: when the page goes away, so do the requests for it,
// where a load without end goes on for the others that share it through the cache.
func TestAnEndPageStopsWhenThePageGoesAway(t *testing.T) {
	srv, _ := testServer(t)
	started, ended := make(chan struct{}, 3), make(chan error, 3)
	online(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		started <- struct{}{}
		<-r.Context().Done()
		ended <- r.Context().Err()
		return nil, r.Context().Err()
	}))
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/candles?symbol=BINANCE:SLOWUSDT&tf=1D&limit=10&end=1600000000", nil)
	go func() {
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the server didn't ask Binance")
	}
	cancel()
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("the request to Binance went on after the page went away")
	}
}

// The classic page asks for the exchange's days with the bars; nobody else's answer has them.
func TestCandlesWithDays(t *testing.T) {
	_, do := testServer(t)
	type dated struct {
		series.Chart
		Days   []ta.TradeDay
		Closes []int64
	}
	get := func(q string) (out dated, body string) {
		code, b := do("GET", "/api/candles?limit=200&"+q, "")
		if err := json.Unmarshal(b, &out); code != 200 || err != nil {
			t.Fatalf("%s: %d %v %.200s", q, code, err, b)
		}
		return out, string(b)
	}
	if d, _ := get("symbol=US:AAPL&tf=1h&days=1"); len(d.Days) == 0 || len(d.Closes) != 0 || d.Symbol != "US:AAPL" {
		t.Errorf("a stock's hours: %d days, %d closes", len(d.Days), len(d.Closes))
	}
	// The fixture's days are of 2022, which no table covers: when they closed isn't said (ta's TestCloses has some).
	if d, _ := get("symbol=US:AAPL&tf=1D&days=1"); len(d.Days) != 0 || len(d.Closes) != 0 {
		t.Errorf("a stock's days: %d days, %d closes", len(d.Days), len(d.Closes))
	}
	for _, q := range []string{"symbol=US:AAPL&tf=1h", "symbol=BTCUSDT&tf=1h&days=1", "symbol=BTCUSDT&tf=1D&days=1"} {
		if _, b := get(q); strings.Contains(b, `"days"`) || strings.Contains(b, `"closes"`) {
			t.Errorf("%s has days: %.200s", q, b[len(b)-200:])
		}
	}
}
