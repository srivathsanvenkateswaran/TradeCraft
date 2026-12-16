package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// Nasdaq's history table has no row for today until after the close, and its chart of the day is one price
// a minute, so a day's bar made from it has the first, the highest and the lowest of those prices and not
// the day's open, high and low: AAPL on 16 Dec 2026 at 15:15 UTC was 325.0852, 327.06, 323.48 where
// tradingview.com and Yahoo's day had 326.58, 327.31, 323.20. Today's bar takes its open, high and low from
// Yahoo's day when Yahoo has it, and keeps Nasdaq's last price and volume.
func TestNasdaqTodaysBarHasTheDaysOpenHighAndLow(t *testing.T) {
	now := time.Now().UTC()
	today := now.Truncate(24 * time.Hour)
	point := func(h, m int, y float64) map[string]any {
		return map[string]any{"x": today.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute).UnixMilli(), "y": y}
	}
	nasdaq := func(r *http.Request) (*http.Response, bool) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/historical"):
			d := today.Add(-24 * time.Hour).Format("01/02/2006")
			return jsonResp(r, 200, map[string]any{"data": map[string]any{"tradesTable": map[string]any{"rows": []map[string]string{
				{"date": d, "open": "$332.21", "high": "$333.38", "low": "$327.63", "close": "$327.68", "volume": "39,990,610"}}}}}), true
		case strings.HasSuffix(r.URL.Path, "/chart"):
			// New York's wall clock written as UTC: 09:30, 09:35, 10:10 and 10:15.
			return jsonResp(r, 200, map[string]any{"data": map[string]any{"chart": []map[string]any{
				point(9, 30, 325.0852), point(9, 35, 323.48), point(10, 10, 327.06), point(10, 15, 326.31)}, "volume": "8,634,378"}}), true
		}
		return nil, false
	}
	yahooDay := func(r *http.Request) *http.Response {
		open := today.Add(14*time.Hour + 30*time.Minute).Unix()
		quote := map[string]any{"open": []float64{332.21, 326.575}, "high": []float64{333.38, 327.315}, "low": []float64{327.63, 323.2},
			"close": []float64{327.68, 326.05}, "volume": []float64{39915900, 9100000}}
		res := map[string]any{"meta": map[string]any{"gmtoffset": -18000, "exchangeTimezoneName": "America/New_York"},
			"timestamp": []int64{open - 86400, open + 2700}, "indicators": map[string]any{"quote": []any{quote}}}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}})
	}
	bar := func(t *testing.T) series.Candle {
		t.Helper()
		bars, err := nasdaqCandles(context.Background(), "AAPL", "1D", 100)
		if err != nil {
			t.Fatal(err)
		}
		if len(bars) != 2 || bars[1].Time != today.Unix() {
			t.Fatalf("bars %+v, want yesterday's and today's", bars)
		}
		return bars[1]
	}

	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		if res, ok := nasdaq(r); ok {
			return res, nil
		}
		if r.URL.Host == "query1.finance.yahoo.com" && strings.HasSuffix(r.URL.Path, "/AAPL") {
			return yahooDay(r), nil
		}
		return status(r, 404, "not mocked"), nil
	})
	if b := bar(t); b.Open != 326.575 || b.High != 327.315 || b.Low != 323.2 || b.Close != 326.31 || b.Volume != 8634378 {
		t.Errorf("today's bar %+v, want Yahoo's open 326.575, high 327.315 and low 323.2 with Nasdaq's last price 326.31 and volume 8634378", b)
	}
	if urls := requestsTo("query1.finance.yahoo.com"); len(urls) != 1 || query(t, urls[0], "interval") != "1d" || query(t, urls[0], "range") != "5d" {
		t.Errorf("Yahoo requests %v, want one for the last days", urls)
	}

	// Without Yahoo the bar is the one the minutes make.
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		if res, ok := nasdaq(r); ok {
			return res, nil
		}
		return status(r, 500, "down"), nil
	})
	if b := bar(t); b.Open != 325.0852 || b.High != 327.06 || b.Low != 323.48 || b.Close != 326.31 || b.Volume != 8634378 {
		t.Errorf("without Yahoo today's bar is %+v, want the minutes' 325.0852, 327.06, 323.48, 326.31", b)
	}

	// A last price outside Yahoo's range, which is a little older or newer, is the high or the low.
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/chart") && r.URL.Host == "api.nasdaq.com" {
			return jsonResp(r, 200, map[string]any{"data": map[string]any{"chart": []map[string]any{point(9, 30, 325.0852), point(10, 15, 327.5)}, "volume": "1"}}), nil
		}
		if res, ok := nasdaq(r); ok {
			return res, nil
		}
		if r.URL.Host == "query1.finance.yahoo.com" {
			return yahooDay(r), nil
		}
		return status(r, 404, "not mocked"), nil
	})
	if b := bar(t); b.Open != 326.575 || b.High != 327.5 || b.Low != 323.2 || b.Close != 327.5 {
		t.Errorf("with a last price over Yahoo's high today's bar is %+v, want its high 327.5", b)
	}
}
