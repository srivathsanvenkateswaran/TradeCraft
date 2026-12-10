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
		bars, err := binanceCandles(ctx, "NEWUSDT", "1D", tc.limit, false, 0)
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
		if _, err := coinbaseCandles(ctx, "NEW-USD", "1D", tc.limit, 0); err != nil {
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
		if _, err := yahooCandles(ctx, "NEW", tc.tf, 3000, false, 0); err != nil {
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

// Coinbase leaves out the candles of periods without a trade, so on bars within the day an empty window
// is a quiet spell, not the product's start: only a daily window of 300 days without a trade says that.
func TestCoinbaseQuietIntradayIsNoStart(t *testing.T) {
	for _, tc := range []struct {
		tf     string
		g      int64
		ranOut bool
	}{{"1m", 60, false}, {"5m", 300, false}, {"15m", 900, false}, {"1h", 3600, false}, {"1D", 86400, true}} {
		resetState()
		now := time.Now().Unix()
		// Bars for the last 100 periods, then a gap of 700 periods without trades (two whole windows of
		// 300), then older bars.
		setHandler(func(r *http.Request) (*http.Response, error) {
			end, _ := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
			start, _ := time.Parse(time.RFC3339, r.URL.Query().Get("start"))
			var rows [][6]float64
			for at := end.Unix() - tc.g; at >= start.Unix(); at -= tc.g {
				age := (now - at) / tc.g
				if age < 100 || (age >= 800 && tc.tf != "1D") {
					rows = append(rows, [6]float64{float64(at), 0.5, 2, 1, 1.5, 10})
				}
			}
			return jsonResp(r, 200, rows), nil
		})
		ctx, d := trackDepth(context.Background())
		if _, err := coinbaseCandles(ctx, "QUIET-USD", tc.tf, 3000, 0); err != nil {
			t.Fatalf("%s: %v", tc.tf, err)
		}
		if d.ranOut != tc.ranOut {
			t.Errorf("%s with a window without trades: ran out %v, want %v", tc.tf, d.ranOut, tc.ranOut)
		}
	}
}

func TestBybitSaysWhenItRanOut(t *testing.T) {
	for _, tc := range []struct {
		name   string
		has    int
		limit  int
		ranOut bool
	}{
		{"a young symbol: a short page", 100, 288, true},
		{"an old symbol: every page full", 5000, 288, false},
		{"over two pages, the second short", 1500, 3000, true},
		{"over two pages, the second empty", 1000, 3000, true},
	} {
		resetState()
		now := time.Now().UnixMilli()
		born := now - int64(tc.has)*86400000
		setHandler(func(r *http.Request) (*http.Response, error) {
			n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			end := now
			if e := r.URL.Query().Get("end"); e != "" {
				end, _ = strconv.ParseInt(e, 10, 64)
			}
			var list [][]string // newest first
			for at := end - end%86400000; at >= born && len(list) < n; at -= 86400000 {
				list = append(list, []string{strconv.FormatInt(at, 10), "1", "2", "0.5", "1.5", "10", "15"})
			}
			return jsonResp(r, 200, map[string]any{"retCode": 0, "retMsg": "OK", "result": map[string]any{"list": list}}), nil
		})
		ctx, d := trackDepth(context.Background())
		bars, err := bybitCandles(ctx, "NEWUSDT", "1D", tc.limit, 0)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if d.ranOut != tc.ranOut {
			t.Errorf("%s: ran out %v with %d bars, want %v", tc.name, d.ranOut, len(bars), tc.ranOut)
		}
	}
}

func TestBloFinSaysWhenItRanOut(t *testing.T) {
	for _, tc := range []struct {
		name     string
		has      int
		limit    int
		shortBy1 bool // BloFin's page that comes one short
		ranOut   bool
	}{
		{"a young symbol: an empty page after its bars", 100, 288, false, true},
		{"an old symbol: every page full", 5000, 288, false, false},
		{"a page one short is not the end", 5000, 288, true, false},
	} {
		resetState()
		now := time.Now().UnixMilli()
		born := now - int64(tc.has)*86400000
		setHandler(func(r *http.Request) (*http.Response, error) {
			n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			end := now
			if a := r.URL.Query().Get("after"); a != "" {
				end, _ = strconv.ParseInt(a, 10, 64)
				end--
			}
			if tc.shortBy1 && n > 1 {
				n--
			}
			var data [][]string // newest first
			for at := end - end%86400000; at >= born && len(data) < n; at -= 86400000 {
				data = append(data, []string{strconv.FormatInt(at, 10), "1", "2", "0.5", "1.5", "10", "10"})
			}
			return jsonResp(r, 200, map[string]any{"code": "0", "msg": "", "data": data}), nil
		})
		ctx, d := trackDepth(context.Background())
		bars, err := blofinCandles(ctx, "NEWUSDT", "1D", tc.limit)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if d.ranOut != tc.ranOut {
			t.Errorf("%s: ran out %v with %d bars, want %v", tc.name, d.ranOut, len(bars), tc.ranOut)
		}
	}
}

func TestNasdaqSaysWhenItRanOut(t *testing.T) {
	day := int64(86400)
	now := time.Now().Unix()
	for _, tc := range []struct {
		name    string
		history int // daily rows, newest first from yesterday; 0 is none
		ranOut  bool
	}{
		{"daily bars that start two years back", 2 * 365, true},
		{"daily bars that fill the ten years", 3700, false},
		{"no history, only today's session", 0, false},
	} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/historical") {
				var rows []map[string]string
				for i := 1; i <= tc.history; i++ {
					d := time.Unix(now-int64(i)*day, 0).UTC().Format("01/02/2006")
					rows = append(rows, map[string]string{"date": d, "open": "$1", "high": "$2", "low": "$0.5", "close": "$1.5", "volume": "10"})
				}
				if rows == nil {
					return jsonResp(r, 200, map[string]any{"data": map[string]any{"tradesTable": map[string]any{"rows": []any{}}}}), nil
				}
				return jsonResp(r, 200, map[string]any{"data": map[string]any{"tradesTable": map[string]any{"rows": rows}}}), nil
			}
			if strings.HasSuffix(r.URL.Path, "/chart") {
				noon := time.Unix(now, 0).UTC().Truncate(24 * time.Hour).Add(15 * time.Hour).UnixMilli() // 15:00, in the session
				return jsonResp(r, 200, map[string]any{"data": map[string]any{"chart": []map[string]any{{"x": noon, "y": 1.5}, {"x": noon + 60000, "y": 1.6}}, "volume": "100"}}), nil
			}
			return status(r, 404, "not mocked"), nil
		})
		ctx, d := trackDepth(context.Background())
		bars, err := nasdaqCandles(ctx, "NEW", "1D", 3000)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if d.ranOut != tc.ranOut {
			t.Errorf("%s: ran out %v with %d bars, want %v", tc.name, d.ranOut, len(bars), tc.ranOut)
		}
	}
}

// A source in the chain that serves another instrument than the one asked for (a -USD pair for a USDT
// one, PAXG for gold, a perpetual on another exchange) says nothing of the asked symbol's history.
func TestAStandInSourceReachesNothing(t *testing.T) {
	// Binance blocked, Coinbase serves BTC-USD for BINANCE:BTCUSDT and runs out on a daily window.
	resetState()
	born := time.Now().Unix() - 200*86400
	setMode(binanceBlocked)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if m, ok := modeFor(r.URL.Host).(int); ok {
			return status(r, m, "blocked"), nil
		}
		if r.URL.Host != "api.exchange.coinbase.com" {
			return status(r, 404, "not mocked"), nil
		}
		end, _ := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
		n := max(0, min(300, int((end.Unix()-born)/86400)))
		rows := make([][6]float64, n)
		for i := range rows {
			rows[i] = [6]float64{float64(end.Unix() - int64(i+1)*86400), 0.5, 2, 1, 1.5, 10}
		}
		return jsonResp(r, 200, rows), nil
	})
	if r := candles(t, "BINANCE:YOUNGUSDT", "1D", 1000); r.Provider != "Coinbase" || len(r.Candles) == 0 || r.Reached {
		t.Errorf("Coinbase's YOUNG-USD for BINANCE:YOUNGUSDT: %s, %d bars, reached %v; want Coinbase and not reached", r.Provider, len(r.Candles), r.Reached)
	}
	// Asked for on Coinbase itself, the same bars do reach the first.
	if r := candles(t, "COINBASE:YOUNG-USD", "1D", 1000); !r.Reached {
		t.Errorf("COINBASE:YOUNG-USD: reached %v, want true", r.Reached)
	}
}
