package providers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/httpx"
)

// A load of many bars, as an alert or a scan with a long period asks for, is shared by those who ask at once
// but isn't kept in the request cache, where it would hold its memory until other loads push it out.
func TestABigLoadIsntKept(t *testing.T) {
	freshBinance(t)
	resetState()
	now := time.Now().UnixMilli()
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
		return jsonResp(r, 200, klines(n, end)), nil
	})
	for _, limit := range []int{400, 8000} {
		if ch, err := GetCandles(context.Background(), "BINANCE:BTCUSDT", "1D", limit); err != nil || len(ch.Candles) != limit {
			t.Fatalf("%d bars: %d, %v", limit, len(ch.Candles), err)
		}
	}
	keys := strings.Join(httpx.Shared.Keys(), " ")
	if !strings.Contains(keys, ":1D:400") || strings.Contains(keys, ":1D:8000") {
		t.Errorf("kept: %s", keys)
	}
}
