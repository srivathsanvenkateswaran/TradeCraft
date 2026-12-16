package webclient

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/httpx"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/internal/ta"
)

// binance is the network with one exchange on it, whose symbols have 50 daily bars. Nothing else answers.
// A symbol with SLOW in its name is answered after slowAnswer, as a polled source answers.
type binance struct{}

// slowAnswer is how long the network takes for a symbol with SLOW in its name.
const slowAnswer = 400 * time.Millisecond

func (binance) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.Contains(r.URL.RawQuery, "SLOW") {
		select {
		case <-time.After(slowAnswer):
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	}
	res := &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("no network in tests")), Request: r}
	if strings.HasSuffix(r.URL.Path, "/api/v3/klines") {
		rows := make([][]any, 50)
		for i := range rows {
			rows[i] = []any{time.Now().UnixMilli() - int64(len(rows)-i)*86400000, "1", "2", "0.5", "1.5", "10"}
		}
		b, _ := json.Marshal(rows)
		res.StatusCode, res.Body = 200, io.NopCloser(strings.NewReader(string(b)))
	}
	return res, nil
}

// useNet puts the network above in, for all of the package's tests.
var useNet sync.Once

// realServer is a client of TradeCraft's own server, with a data folder of its own, the custom indicator
// files given and the network above.
func realServer(t *testing.T, custom map[string]string) *Client {
	t.Helper()
	c, _ := clientAndServer(t, custom)
	return c
}

func clientAndServer(t *testing.T, custom map[string]string) (*Client, *server.Server) {
	t.Helper()
	// The network is put in once and stays, as in the server's tests: a provider that asks several hosts
	// at once returns with the first answer, and the requests to the others are still on their way when
	// the test ends, so the test can't take the transport out again under them.
	useNet.Do(func() { httpx.Client.Transport, httpx.Offline = binance{}, false })
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	dir := t.TempDir()
	for name, code := range custom {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := server.New(server.Config{Web: fstest.MapFS{}, CustomDir: dir})
	alerts.Default().Stop()
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		srv.Close()
		s.State().Close()
		for name := range custom {
			ta.Unregister("custom:" + strings.TrimSuffix(name, ".js"))
		}
	})
	return &Client{Fetch: httpFetcher{srv.URL, "testpage"}}, s
}

// The bottom bar hides the range tabs that a symbol's history doesn't fill by Chart.Reached.
func TestReachedComesThroughTheServer(t *testing.T) {
	c := realServer(t, nil)
	got, err := c.Candles(context.Background(), "BINANCE:WEBAUSDT", "1D", 288)
	if err != nil || got.Symbol != "BINANCE:WEBAUSDT" || got.Provider != "Binance" || len(got.Candles) != 50 || !got.Reached {
		t.Errorf("all 50 bars of 288: %+v, %v", got, err)
	}
	got, err = c.Candles(context.Background(), "BINANCE:WEBBUSDT", "1D", 20)
	if err != nil || len(got.Candles) != 20 || got.Reached {
		t.Errorf("the last 20 bars of 50: %d bars, reached %v, %v", len(got.Candles), got.Reached, err)
	}
}

func TestCustomIndicatorOnTheServer(t *testing.T) {
	c := realServer(t, map[string]string{"web-half.js": `export default {
		name: "Half", overlay: false,
		inputs: [{ key: "by", label: "Divide by", type: "float", default: 2 }],
		calc: (bars, p) => ({
			value: bars.map((b) => b.close / p.by),
			markers: [{ time: bars[0].time, position: "aboveBar", shape: "circle", color: "#fff", text: "A" }],
		}),
	};`})
	defs, err := c.Indicators(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	d := defs[len(defs)-1]
	if d.ID != "custom:web-half" || d.Name != "Half" || d.Overlay || len(d.Inputs) != 1 || d.Inputs[0].Default != 2.0 {
		t.Fatalf("%+v", d)
	}
	// In this process the custom indicator is registered as well, so Compute would run it here. A page
	// doesn't have it.
	bars := testBars(4)
	bars[1].Open, bars[1].High, bars[1].Low, bars[1].Close = math.NaN(), math.NaN(), math.NaN(), math.NaN()
	for _, params := range []map[string]any{nil, {"by": 4.0}} {
		got, err := c.computeOnServer(context.Background(), d.ID, bars, params, ta.On{Tf: "1h"})
		if err != nil {
			t.Fatal(err)
		}
		want, err := ta.Compute(d.ID, bars, params)
		if err != nil {
			t.Fatal(err)
		}
		if g, w := mustJSON(t, got), mustJSON(t, want); g != w || len(got.Markers) != 1 || !math.IsNaN(got.Series["value"][1]) {
			t.Errorf("%v: %s, want %s", params, g, w)
		}
	}
	if _, err := c.Compute(context.Background(), "custom:gone", bars, nil, ta.On{}); err == nil || err.Error() != "Unknown custom indicator: custom:gone" {
		t.Errorf("%v", err)
	}
}
