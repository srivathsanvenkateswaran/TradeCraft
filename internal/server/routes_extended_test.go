package server_test

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// GET /api/candles with eth=1: the pre- and post-market bars too, for the "Extended trading hours" setting.
func TestCandlesWithExtendedHours(t *testing.T) {
	_, do := testServer(t)
	var mu sync.Mutex
	var asked []string
	online(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: 500, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("down")), Request: r}
		if r.URL.Host == "query1.finance.yahoo.com" && strings.Contains(r.URL.Path, "/chart/") {
			mu.Lock()
			asked = append(asked, r.URL.RawQuery)
			mu.Unlock()
			res.StatusCode = 200
			res.Header.Set("Content-Type", "application/json")
			res.Body = io.NopCloser(bytes.NewBufferString(`{"chart":{"result":[{"meta":{"gmtoffset":-18000},
				"timestamp":[1797238800,1797239100],"indicators":{"quote":[{"open":[1,2],"high":[1,2],"low":[1,2],"close":[1,2],"volume":[1,2]}]}}]}}`))
		}
		return res, nil
	}))
	for _, c := range []struct{ query, want string }{
		{"&eth=1", "includePrePost=true"},
		{"", "includePrePost=false"},
		{"&eth=0", ""}, // the request without it, whose answer is kept
		{"&eth=1&end=1797300000", "includePrePost=true"},
	} {
		mu.Lock()
		asked = nil
		mu.Unlock()
		if code, b := do("GET", "/api/candles?symbol=US:ZZEXT&tf=5m&limit=50"+c.query, ""); code != 200 {
			t.Fatalf("%q: %d %s", c.query, code, b)
		}
		mu.Lock()
		got := strings.Join(asked, " ")
		mu.Unlock()
		if !strings.Contains(got, c.want) || c.want == "" && got != "" {
			t.Errorf("%q: Yahoo was asked %q, want %s", c.query, got, c.want)
		}
	}
}
