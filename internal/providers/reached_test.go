package providers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A source says that it ran out of bars, which is what Chart.Reached comes from: the first bar is among
// those it sent. A page that is full, or a source's own cap, says nothing.

// klines is n Binance rows a day apart that end before endMs, newest last.
func klines(n int, endMs int64) [][]any {
	rows := make([][]any, n)
	for i := range rows {
		at := endMs - int64(n-i)*86400000
		rows[i] = []any{at, "1", "2", "0.5", "1.5", "10"}
	}
	return rows
}

// freshBinance gives Binance hosts that no earlier test has left marked as unreachable for a minute.
func freshBinance(t *testing.T) {
	old := binanceHosts
	binanceHosts = []string{"https://binance-a.test", "https://binance-b.test", "https://binance-c.test"}
	t.Cleanup(func() { binanceHosts = old })
}

func TestBinanceSaysWhenItRanOut(t *testing.T) {
	freshBinance(t)
	for _, tc := range []struct {
		name   string
		has    int // bars the symbol has
		limit  int
		ranOut bool
	}{
		{"a young symbol: a short page", 100, 288, true},
		{"an old symbol: every page full", 5000, 288, false},
		{"over two pages, the second short", 1500, 3000, true},
		{"exactly what was asked for and one more for the resampling", 289, 288, false},
		{"no bars at all", 0, 288, true},
	} {
		resetState()
		// The symbol's bars are a day apart from its first one; a request may come more than once.
		now := time.Now().UnixMilli()
		born := now - int64(tc.has)*86400000
		setHandler(func(r *http.Request) (*http.Response, error) {
			if !strings.Contains(r.URL.Path, "/klines") {
				return status(r, 404, "not mocked"), nil
			}
			n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			end := now
			if e := r.URL.Query().Get("endTime"); e != "" {
				end, _ = strconv.ParseInt(e, 10, 64)
				end++
			}
			return jsonResp(r, 200, klines(min(n, int((end-born)/86400000)), end)), nil
		})
		ctx, d := trackDepth(context.Background())
		bars, err := binanceCandles(ctx, "NEWUSDT", "1D", tc.limit, false)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if d.ranOut != tc.ranOut {
			t.Errorf("%s: ran out %v with %d bars, want %v", tc.name, d.ranOut, len(bars), tc.ranOut)
		}
	}
}

func TestKrakenSaysWhenItRanOut(t *testing.T) {
	for _, tc := range []struct {
		rows   int
		ranOut bool
	}{{720, false}, {300, true}} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) {
			rows := make([][]any, tc.rows)
			for i := range rows {
				rows[i] = []any{1700000000 + i*86400, "1", "2", "0.5", "1.5", "1.2", "10", 5}
			}
			return jsonResp(r, 200, map[string]any{"error": []string{}, "result": map[string]any{"XXBTZUSD": rows, "last": 1}}), nil
		})
		ctx, d := trackDepth(context.Background())
		bars, err := krakenCandles(ctx, "XBTUSD", "1D", 3000)
		if err != nil || len(bars) != tc.rows {
			t.Fatalf("%d rows: %d bars, %v", tc.rows, len(bars), err)
		}
		if d.ranOut != tc.ranOut {
			t.Errorf("%d rows of Kraken's 720: ran out %v, want %v", tc.rows, d.ranOut, tc.ranOut)
		}
	}
}

func TestCoinbaseSaysWhenItRanOut(t *testing.T) {
	for _, tc := range []struct {
		name   string
		has    int
		limit  int
		ranOut bool
	}{
		{"its cap of 1,500 bars", 5000, 3000, false},
		{"what was asked for", 5000, 600, false},
		{"a young product: an empty page", 450, 3000, true},
	} {
		resetState()
		born := time.Now().Unix() - int64(tc.has)*86400
		setHandler(func(r *http.Request) (*http.Response, error) {
			end, _ := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
			n := max(0, min(300, int((end.Unix()-born)/86400)))
			rows := make([][6]float64, n)
			for i := range rows {
				rows[i] = [6]float64{float64(end.Unix() - int64(i+1)*86400), 0.5, 2, 1, 1.5, 10}
			}
			return jsonResp(r, 200, rows), nil
		})
		ctx, d := trackDepth(context.Background())
		if _, err := coinbaseCandles(ctx, "NEW-USD", "1D", tc.limit); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if d.ranOut != tc.ranOut {
			t.Errorf("%s: ran out %v, want %v", tc.name, d.ranOut, tc.ranOut)
		}
	}
}

func TestYahooSaysWhenItRanOut(t *testing.T) {
	now := time.Now().Unix()
	day := int64(86400)
	for _, tc := range []struct {
		name   string
		tf     string
		first  int64 // the first bar's time
		ranOut bool
	}{
		{"weekly bars are the whole history (range=max)", "1W", now - 30*365*day, true},
		{"monthly bars too", "1M", now - 30*365*day, true},
		{"daily bars that start inside the 20 years asked for", "1D", now - 2*365*day, true},
		{"daily bars that fill the 20 years", "1D", now - 20*365*day, false},
		{"hourly bars: 730 days is Yahoo's depth, not the symbol's age", "1h", now - 100*day, false},
	} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) {
			body := fmt.Sprintf(`{"chart":{"result":[{"meta":{},"timestamp":[%d,%d],"indicators":{"quote":[{"open":[1,2],"high":[1,2],"low":[1,2],"close":[1,2],"volume":[1,1]}]}}]}}`,
				tc.first, now-day)
			res := status(r, 200, body)
			res.Header.Set("Content-Type", "application/json")
			return res, nil
		})
		ctx, d := trackDepth(context.Background())
		if _, err := yahooCandles(ctx, "NEW", tc.tf, 3000, false); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if d.ranOut != tc.ranOut {
			t.Errorf("%s: ran out %v, want %v", tc.name, d.ranOut, tc.ranOut)
		}
	}
}

// The chart says Reached when its source ran out and none of the bars were cut off for the limit, and a
// source that failed before the one that served leaves nothing behind.
func TestChartReached(t *testing.T) {
	freshBinance(t)
	serve := func(has int) {
		resetState()
		setMode(map[string]any{})
		setHandler(func(r *http.Request) (*http.Response, error) {
			if !strings.Contains(r.URL.Path, "/klines") {
				return status(r, 404, "not mocked"), nil
			}
			n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			return jsonResp(r, 200, klines(min(n, has), time.Now().UnixMilli())), nil
		})
	}
	serve(50)
	if r := candles(t, "BINANCE:NEWAUSDT", "1D", 288); !r.Reached || len(r.Candles) != 50 {
		t.Errorf("50 of 288 bars: reached %v with %d bars, want true", r.Reached, len(r.Candles))
	}
	serve(50)
	if r := candles(t, "BINANCE:NEWBUSDT", "1D", 20); r.Reached || len(r.Candles) != 20 {
		t.Errorf("the last 20 of 50 bars: reached %v with %d bars, want false: the first bar was cut off", r.Reached, len(r.Candles))
	}
	serve(100000)
	if r := candles(t, "BINANCE:OLDUSDT", "1D", 288); r.Reached {
		t.Error("288 of many bars: reached")
	}
	// Binance blocked, Coinbase serves 100 of its 1,500: its cap was hit, nothing was reached.
	resetState()
	setHandler(baseHandler)
	setMode(binanceBlocked)
	if r := candles(t, "BTCUSDT", "1D", 100); r.Provider != "Coinbase" || r.Reached {
		t.Errorf("%s served 100 bars: reached %v, want false", r.Provider, r.Reached)
	}
}
