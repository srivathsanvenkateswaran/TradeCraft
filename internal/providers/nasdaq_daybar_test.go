package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// dayBarNasdaq answers Nasdaq's history (yesterday's row) and today's minutes (New York's wall clock written
// as UTC), and Yahoo with yahoo when it isn't nil.
func dayBarNasdaq(today time.Time, minutes [][3]float64, yahoo func(r *http.Request) (*http.Response, error)) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Host == "api.nasdaq.com" && strings.HasSuffix(r.URL.Path, "/historical"):
			d := today.Add(-24 * time.Hour).Format("01/02/2006")
			return jsonResp(r, 200, map[string]any{"data": map[string]any{"tradesTable": map[string]any{"rows": []map[string]string{
				{"date": d, "open": "$332.21", "high": "$333.38", "low": "$327.63", "close": "$327.68", "volume": "39,990,610"}}}}}), nil
		case r.URL.Host == "api.nasdaq.com" && strings.HasSuffix(r.URL.Path, "/chart"):
			pts := make([]map[string]any, len(minutes))
			for i, m := range minutes {
				pts[i] = map[string]any{"x": today.Add(time.Duration(m[0])*time.Hour + time.Duration(m[1])*time.Minute).UnixMilli(), "y": m[2]}
			}
			return jsonResp(r, 200, map[string]any{"data": map[string]any{"chart": pts, "volume": "1"}}), nil
		case r.URL.Host == "query1.finance.yahoo.com" && yahoo != nil:
			return yahoo(r)
		}
		return status(r, 404, "not mocked"), nil
	}
}

// yahooDayAnswer is Yahoo's last two days for a US stock: yesterday's and today's forming bar.
func yahooDayAnswer(r *http.Request, today time.Time) *http.Response {
	open := today.Add(14*time.Hour + 30*time.Minute).Unix()
	quote := map[string]any{"open": []float64{332.21, 326.575}, "high": []float64{333.38, 327.315}, "low": []float64{327.63, 323.2},
		"close": []float64{327.68, 326.05}, "volume": []float64{39915900, 9100000}}
	res := map[string]any{"meta": map[string]any{"gmtoffset": -18000, "exchangeTimezoneName": "America/New_York"},
		"timestamp": []int64{open - 86400, open + 2700}, "indicators": map[string]any{"quote": []any{quote}}}
	return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}})
}

func todaysBar(t *testing.T, ctx context.Context, ticker string, today time.Time) series.Candle {
	t.Helper()
	bars, err := nasdaqCandles(ctx, ticker, "1D", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) != 2 || bars[1].Time != today.Unix() {
		t.Fatalf("bars %+v, want yesterday's and today's", bars)
	}
	return bars[1]
}

// Nasdaq's minutes are regular-session trades, and Yahoo's day can be a minute or two older than they are:
// a minute's price above Yahoo's high or below its low, that isn't the last price, is the bar's high or low.
func TestNasdaqDayBarKeepsTheMinutesHighAndLow(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	resetState()
	setHandler(dayBarNasdaq(today, [][3]float64{{9, 30, 325.0}, {10, 10, 327.9}, {10, 11, 322.9}, {10, 12, 326.0}},
		func(r *http.Request) (*http.Response, error) { return yahooDayAnswer(r, today), nil }))
	b := todaysBar(t, context.Background(), "AAPL", today)
	if b.Open != 326.575 || b.High != 327.9 || b.Low != 322.9 || b.Close != 326.0 {
		t.Errorf("today's bar %+v, want Yahoo's open 326.575, the minutes' high 327.9 and low 322.9 and the last price 326.0", b)
	}
}

// A Yahoo that doesn't answer holds a US daily chart up for yahooDayWait at most, and isn't asked again for
// a minute: the chart has the bar Nasdaq's minutes make.
func TestNasdaqDayBarDoesNotWaitOnASlowYahoo(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	defer func(w time.Duration) { yahooDayWait = w }(yahooDayWait)
	yahooDayWait = 200 * time.Millisecond
	resetState()
	setHandler(dayBarNasdaq(today, [][3]float64{{9, 30, 325.0}, {10, 10, 327.9}, {10, 12, 326.0}},
		func(r *http.Request) (*http.Response, error) {
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-time.After(5 * time.Second):
			}
			return yahooDayAnswer(r, today), nil
		}))
	start := time.Now()
	b := todaysBar(t, context.Background(), "AAPL", today)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the chart waited %v on Yahoo, want about %v", took, yahooDayWait)
	}
	if b.Open != 325.0 || b.High != 327.9 || b.Low != 325.0 || b.Close != 326.0 {
		t.Errorf("today's bar %+v, want the minutes' 325, 327.9, 325, 326", b)
	}
	start = time.Now()
	todaysBar(t, context.Background(), "AAPL", today)
	if took := time.Since(start); took > yahooDayWait/2 {
		t.Errorf("the second chart waited %v on Yahoo, want no wait within a minute of a failure", took)
	}
	if urls := requestsTo("query1.finance.yahoo.com"); len(urls) != 1 {
		t.Errorf("Yahoo asked %d times, want once: %v", len(urls), urls)
	}
}

// An error from Yahoo is kept a minute too.
func TestNasdaqDayBarKeepsYahoosFailureAMinute(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	resetState()
	setHandler(dayBarNasdaq(today, [][3]float64{{9, 30, 325.0}, {10, 12, 326.0}},
		func(r *http.Request) (*http.Response, error) { return status(r, 500, "down"), nil }))
	todaysBar(t, context.Background(), "AAPL", today)
	todaysBar(t, context.Background(), "AAPL", today)
	if urls := requestsTo("query1.finance.yahoo.com"); len(urls) != 1 {
		t.Errorf("Yahoo asked %d times, want once: %v", len(urls), urls)
	}
}

// Alerts and background work don't spend Yahoo's requests on the day's open, high and low, nor does
// anything while Yahoo rests.
func TestNasdaqDayBarSkipsYahooForAlertsAndWhileItRests(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	yahoo := func(r *http.Request) (*http.Response, error) { return yahooDayAnswer(r, today), nil }
	for _, p := range []Priority{PriorityAlerts, PriorityScreener, PriorityBackfill} {
		resetState()
		setHandler(dayBarNasdaq(today, [][3]float64{{9, 30, 325.0}, {10, 12, 326.0}}, yahoo))
		if b := todaysBar(t, WithPriority(context.Background(), p), "AAPL", today); b.Open != 325.0 {
			t.Errorf("priority %d: today's bar %+v, want the minutes' open 325", p, b)
		}
		if urls := requestsTo("query1.finance.yahoo.com"); len(urls) != 0 {
			t.Errorf("priority %d asked Yahoo %v", p, urls)
		}
	}
	resetState()
	setHandler(dayBarNasdaq(today, [][3]float64{{9, 30, 325.0}, {10, 12, 326.0}}, yahoo))
	yahooDownUntil.Store(time.Now().Add(time.Minute).UnixMilli())
	todaysBar(t, context.Background(), "AAPL", today)
	if urls := requestsTo("query1.finance.yahoo.com"); len(urls) != 0 {
		t.Errorf("a resting Yahoo was asked %v", urls)
	}
	yahooDownUntil.Store(0)
}

// Yahoo writes a class share with a hyphen: BRK.B is BRK-B there.
func TestNasdaqDayBarAsksYahooForItsFormOfTheTicker(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	resetState()
	setHandler(dayBarNasdaq(today, [][3]float64{{9, 30, 325.0}, {10, 12, 326.0}},
		func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/BRK-B") {
				return yahooDayAnswer(r, today), nil
			}
			return status(r, 404, "no such symbol"), nil
		}))
	if b := todaysBar(t, context.Background(), "BRK.B", today); b.Open != 326.575 {
		t.Errorf("today's bar %+v, want Yahoo's open 326.575", b)
	}
	for in, want := range map[string]string{"BRK.B": "BRK-B", "BF/B": "BF-B", "AAPL": "AAPL", "brk.a": "BRK-A"} {
		if got := yahooUS(in); got != want {
			t.Errorf("yahooUS(%q) = %q, want %q", in, got, want)
		}
	}
}
