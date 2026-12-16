package webclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
)

// Older bars in the page: GET /api/candles with end=.

func TestCandlesBeforeAsksWithEnd(t *testing.T) {
	want := series.Chart{Symbol: "BINANCE:BTCUSDT", Tf: "1h", Provider: "Binance", Candles: testBars(3), Notes: []string{}, Reached: true}
	c := serve(t, map[string]any{"/api/candles?end=1700010800&limit=100&symbol=BINANCE%3ABTCUSDT&tf=1h": want})
	got, err := c.CandlesBefore(context.Background(), "BINANCE:BTCUSDT", "1h", 1700010800, 100)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestNoHistoryFromTheServer(t *testing.T) {
	for _, tc := range []struct {
		body      string
		noHistory bool
	}{
		{`{"error":"this data source can't give older bars","noHistory":true}`, true},
		{`{"error":"The two symbols have no bars at the same times"}`, false}, // a 422 of another kind
	} {
		c := serveFunc(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(422)
			io.WriteString(w, tc.body)
		})
		_, err := c.CandlesBefore(context.Background(), "KRAKEN:XBTUSD", "1h", 1700010800, 100)
		if err == nil || errors.Is(err, shell.ErrNoHistory) != tc.noHistory {
			t.Errorf("%s: %v, want ErrNoHistory %v", tc.body, err, tc.noHistory)
		}
	}
}

// Against TradeCraft's own server: Binance's bars before the end, and Kraken's answer as the shell's error.
// The test network's Binance sends its last 50 bars whatever it is asked, so of the 20 the provider keeps,
// those before the end are what is left.
func TestCandlesBeforeFromTheServer(t *testing.T) {
	c := realServer(t, nil)
	end := time.Now().Add(-10 * 24 * time.Hour).Unix()
	ch, err := c.CandlesBefore(context.Background(), "BINANCE:BTCUSDT", "1D", end, 20)
	if err != nil || len(ch.Candles) == 0 {
		t.Fatalf("%d bars, %v", len(ch.Candles), err)
	}
	for _, b := range ch.Candles {
		if b.Time >= end {
			t.Fatalf("a bar at %d, not before %d", b.Time, end)
		}
	}
	if _, err := c.CandlesBefore(context.Background(), "KRAKEN:XBTUSD", "1D", end, 20); !errors.Is(err, shell.ErrNoHistory) {
		t.Errorf("Kraken: %v, want shell.ErrNoHistory", err)
	}
}

// A request made with series.WithExtended asks the server with eth=1, in a load and in a page before a time;
// one without it is the address it always was.
func TestCandlesPassExtendedHours(t *testing.T) {
	want := series.Chart{Symbol: "US:AAPL", Tf: "5m", Provider: "Yahoo", Candles: testBars(3), Notes: []string{}}
	c := serve(t, map[string]any{
		"/api/candles?eth=1&limit=100&symbol=US%3AAAPL&tf=5m":                want,
		"/api/candles?end=1700010800&eth=1&limit=100&symbol=US%3AAAPL&tf=5m": want,
	})
	ext := series.WithExtended(context.Background())
	if got, err := c.Candles(ext, "US:AAPL", "5m", 100); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("a load: %+v, %v", got, err)
	}
	if got, err := c.CandlesBefore(ext, "US:AAPL", "5m", 1700010800, 100); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("a page: %+v, %v", got, err)
	}
}
