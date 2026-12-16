package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Yahoo counts the volume of India's indices in thousands of shares: ^NSEI's day of 15 Dec 2026 came as
// 267900 where tradingview.com has 267.88 M, ^BSESN's as 12200 against 12.17 M and ^NSEBANK's as 241500
// against 241.49 M, and so on every day of 2 to 15 Dec. A stock's volume is in shares (RELIANCE.NS 15662739).
// A chart of one of the three indices from Yahoo has the shares.
func TestYahooIndiaIndexVolumeIsInShares(t *testing.T) {
	const day15 = 1797305400 // 15 Dec 2026 09:15 in Kolkata
	answer := func(volume float64) func(r *http.Request) (*http.Response, error) {
		return func(r *http.Request) (*http.Response, error) {
			quote := map[string]any{"open": []float64{26017.2, 25791.15}, "high": []float64{26050.2, 25880.4}, "low": []float64{25815.25, 25637},
				"close": []float64{25900.6, 25666.7}, "volume": []float64{volume, 0}}
			res := map[string]any{"meta": map[string]any{"gmtoffset": 19800, "exchangeTimezoneName": "Asia/Kolkata"},
				"timestamp": []int64{day15, day15 + 86400}, "indicators": map[string]any{"quote": []any{quote}}}
			return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
		}
	}
	for _, c := range []struct {
		symbol, yahoo string
		sent, want    float64
	}{
		{"NSE:NIFTY", "%5ENSEI", 267900, 267900000},
		{"NSE:BANKNIFTY", "%5ENSEBANK", 241500, 241500000},
		{"BSE:SENSEX", "%5EBSESN", 12200, 12200000},
		{"NSE:RELIANCE", "RELIANCE.NS", 15662739, 15662739},
	} {
		resetState()
		setHandler(answer(c.sent))
		ch, err := GetCandles(context.Background(), c.symbol, "1D", 100)
		if err != nil {
			t.Fatalf("%s: %v", c.symbol, err)
		}
		if urls := requestsTo("query1.finance.yahoo.com"); len(urls) == 0 || !strings.Contains(urls[0], "/"+c.yahoo+"?") {
			t.Fatalf("%s: Yahoo requests %v, want one for %s", c.symbol, urls, c.yahoo)
		}
		if len(ch.Candles) != 2 || ch.Candles[0].Volume != c.want || ch.Candles[1].Volume != 0 {
			t.Errorf("%s: bars %+v, want two with volumes %v and 0", c.symbol, ch.Candles, c.want)
		}
		// Asked again, the answer kept from the first isn't scaled twice.
		if ch, err = GetCandles(context.Background(), c.symbol, "1D", 100); err != nil || len(ch.Candles) != 2 || ch.Candles[0].Volume != c.want {
			t.Errorf("%s asked again: %+v (%v), want the first volume %v", c.symbol, ch.Candles, err, c.want)
		}
	}
}
