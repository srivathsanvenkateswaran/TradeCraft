package providers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// extDay is Monday 14 December 2026 at midnight UTC; New York is five hours behind it.
var extDay = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC).Unix()

// yahooExtended answers Yahoo's chart with one bar at each of stamps, and says that the regular session of
// the day starts at 09:30 New York.
func yahooExtended(stamps []int64) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		px := make([]float64, len(stamps))
		for i := range px {
			px[i] = 100 + float64(i)
		}
		quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": px}
		res := map[string]any{
			"meta": map[string]any{"gmtoffset": -18000, "exchangeTimezoneName": "America/New_York",
				"currentTradingPeriod": map[string]any{"regular": map[string]any{"start": extDay + 14*3600 + 1800}}},
			"timestamp": stamps, "indicators": map[string]any{"quote": []any{quote}}}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
	}
}

// yahooAsked is the requests Yahoo's chart got, without the host.
func yahooAsked() []string {
	var out []string
	for _, u := range requestsTo("query1.finance.yahoo.com") {
		out = append(out, u[strings.Index(u, "/chart/")+len("/chart/"):])
	}
	return out
}

// A request with the option asks Yahoo for the pre- and post-market bars, in a load and in a page before a
// time, and is kept apart from the request without it: the two have different bars.
func TestExtendedHoursAsksForPrePost(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	stamps := []int64{extDay + 9*3600, extDay + 9*3600 + 300, extDay + 14*3600 + 1800, extDay + 14*3600 + 2100}
	setHandler(yahooExtended(stamps))
	ext := series.WithExtended(context.Background())

	resetCalls()
	ch, err := LoadCandles(ext, "US:AAPL", "5m", 300)
	if err != nil {
		t.Fatal(err)
	}
	if got := yahooAsked(); len(got) != 1 || got[0] != "AAPL?interval=5m&range=60d&includePrePost=true" {
		t.Fatalf("with extended hours Yahoo was asked %q, want one request with includePrePost=true", got)
	}
	if len(ch.Candles) != 4 || ch.Candles[0].Time != stamps[0] {
		t.Fatalf("the chart has %d bars from %d, want the 4 that Yahoo sent from 04:00 New York", len(ch.Candles), ch.Candles[0].Time)
	}

	// The same chart without it is another request, and not the kept answer of the first.
	resetCalls()
	if _, err := LoadCandles(context.Background(), "US:AAPL", "5m", 300); err != nil {
		t.Fatal(err)
	}
	if got := yahooAsked(); len(got) != 1 || got[0] != "AAPL?interval=5m&range=60d&includePrePost=false" {
		t.Fatalf("without extended hours Yahoo was asked %q, want today's request", got)
	}

	// A page before a time.
	resetCalls()
	if _, err := CandlesBefore(ext, "US:AAPL", "5m", extDay+86400, 100); err != nil {
		t.Fatal(err)
	}
	got := yahooAsked()
	if len(got) != 1 || !strings.HasSuffix(got[0], "&includePrePost=true") || !strings.Contains(got[0], "period2=") {
		t.Fatalf("a page with extended hours asked %q, want period2 and includePrePost=true", got)
	}
}

// The option changes nothing where there are no such sessions: a day's bars, forex and crypto are asked for as
// they are without it, and share the answer kept for the request without it.
func TestExtendedHoursOnlyWhereTheyExist(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	ext := series.WithExtended(context.Background())
	for _, c := range []struct{ symbol, tf, want string }{
		{"US:AAPL", "1D", "AAPL?interval=1d&range=20y&includePrePost=false"},
		{"FX:EURUSD", "1h", "EURUSD%3DX?interval=60m&range=730d&includePrePost=false"},
	} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "query1.finance.yahoo.com" {
				return status(r, 500, "down"), nil
			}
			return yahooExtended([]int64{extDay + 15*3600, extDay + 16*3600})(r)
		})
		resetCalls()
		if _, err := LoadCandles(ext, c.symbol, c.tf, 300); err != nil {
			t.Fatalf("%s %s: %v", c.symbol, c.tf, err)
		}
		if got := yahooAsked(); len(got) != 1 || got[0] != c.want {
			t.Errorf("%s %s with the option asked Yahoo %q, want %q", c.symbol, c.tf, got, c.want)
		}
		// The request without the option is the same one: the kept answer serves it.
		resetCalls()
		if _, err := LoadCandles(context.Background(), c.symbol, c.tf, 300); err != nil {
			t.Fatal(err)
		}
		if got := yahooAsked(); len(got) != 0 {
			t.Errorf("%s %s without the option asked Yahoo again: %q", c.symbol, c.tf, got)
		}
	}
}

// Yahoo's hourly bars before the open are on the hour and the regular session's on the half hour: each keeps
// its own time, where snapping all of them to the session's grid put 16:00 on the bar of 15:30.
func TestExtendedHoursKeepYahoosHourlyTimes(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	h := int64(3600)
	stamps := []int64{extDay + 9*h, extDay + 13*h, extDay + 14*h, extDay + 14*h + 1800, extDay + 20*h + 1800, extDay + 21*h, extDay + 22*h}
	setHandler(yahooExtended(stamps))
	ch, err := LoadCandles(series.WithExtended(context.Background()), "US:AAPL", "1h", 300)
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, b := range ch.Candles {
		got = append(got, b.Time-extDay)
	}
	var want []int64
	for _, s := range stamps {
		want = append(want, s-extDay)
	}
	if len(got) != len(want) {
		t.Fatalf("bars at %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("bars at %v, want %v", got, want)
		}
	}
}

// Alpaca's bars outside 09:30 to 16:00 New York are kept for a request with the option, and left out without.
func TestExtendedHoursKeepAlpacasPrePost(t *testing.T) {
	resetState()
	setHandler(feedsHandler)
	writeFeeds(t, map[string]any{"alpaca": map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"]}})
	t.Cleanup(func() { writeFeeds(t, nil) })
	outside := func(ch series.Chart) int {
		n := 0
		for _, b := range ch.Candles {
			if !inUsSession(b.Time) {
				n++
			}
		}
		return n
	}
	ch, err := LoadCandles(series.WithExtended(context.Background()), "US:AAPL", "5m", 500)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Provider != "Alpaca (IEX)" || outside(ch) == 0 {
		t.Fatalf("with extended hours %s gave %d bars, %d of them outside the session: want Alpaca's, some outside", ch.Provider, len(ch.Candles), outside(ch))
	}
	ch, err = LoadCandles(context.Background(), "US:AAPL", "5m", 500)
	if err != nil {
		t.Fatal(err)
	}
	if outside(ch) != 0 {
		t.Fatalf("without extended hours %d bars are outside the session", outside(ch))
	}
}

// With extended hours, AAPL's 2h bar of 08:00 New York (13:00 UTC on Monday 14 Dec 2026) ends at 10:00: it is
// made of Yahoo's 30m bars, and holds no price of 10:00 to 10:30, which Yahoo's hour of 09:30 has. Each fake bar
// closes at its own end, in minutes of the UTC day.
func TestExtendedTwoHoursAreMadeOfHalfHours(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	setHandler(func(r *http.Request) (*http.Response, error) {
		var stamps []int64
		var ends []int64
		switch r.URL.Query().Get("interval") {
		case "30m":
			for at := extDay + 9*3600; at < extDay+25*3600; at += 1800 {
				stamps, ends = append(stamps, at), append(ends, at+1800)
			}
		default: // Yahoo's hours: on the hour, the half hour from 09:00 to 09:30 New York, then at :30
			for _, h := range []float64{9, 10, 11, 12, 13, 14, 14.5, 15.5, 16.5, 17.5, 18.5, 19.5, 20.5, 21, 22, 23, 24} {
				at := extDay + int64(h*3600)
				end := at + 3600
				if h == 14 || h == 20.5 {
					end = at + 1800
				}
				stamps, ends = append(stamps, at), append(ends, end)
			}
		}
		px := make([]float64, len(stamps))
		for i := range px {
			px[i] = float64((ends[i] - extDay) / 60)
		}
		quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": px}
		res := map[string]any{"meta": map[string]any{"gmtoffset": -18000, "exchangeTimezoneName": "America/New_York",
			"currentTradingPeriod": map[string]any{"regular": map[string]any{"start": extDay + 14*3600 + 1800}}},
			"timestamp": stamps, "indicators": map[string]any{"quote": []any{quote}}}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
	})
	ch, err := LoadCandles(series.WithExtended(context.Background()), "US:AAPL", "2h", 300)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range ch.Candles {
		if b.Time == extDay+13*3600 {
			if b.Close != 15*60 || b.High != 15*60 {
				t.Fatalf("the 2h bar of 08:00 New York closes at %v, high %v: want the price of 10:00 (minute 900)", b.Close, b.High)
			}
			return
		}
	}
	t.Fatalf("no 2h bar at 13:00 UTC among %v", ch.Candles)
}

// A first load of 1000 extended-hours 2h bars is more than Yahoo's 60 days of 30m bars hold: the newest are made of
// 30m bars and the older of hours, and the load has all 1000.
func TestExtendedFirstLoadKeepsItsDepth(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	ny, _ := time.LoadLocation("America/New_York")
	now := time.Now()
	// Yahoo's bars of the weekdays from `from` to `to`, 04:00 to 20:00 New York, each priced at its end.
	bars := func(interval string, from, to int64) (stamps, ends []int64) {
		for d := time.Unix(from, 0).In(ny); d.Unix() < to+86400; d = d.AddDate(0, 0, 1) {
			if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
				continue
			}
			day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, ny).Unix()
			var starts []float64
			if interval == "30m" {
				for h := 4.0; h < 20; h += 0.5 {
					starts = append(starts, h)
				}
			} else {
				starts = []float64{4, 5, 6, 7, 8, 9, 9.5, 10.5, 11.5, 12.5, 13.5, 14.5, 15.5, 16, 17, 18, 19}
			}
			for i, h := range starts {
				at := day + int64(h*3600)
				end := day + 20*3600
				if i+1 < len(starts) {
					end = day + int64(starts[i+1]*3600)
				}
				if at >= from && at < to && at <= now.Unix() {
					stamps, ends = append(stamps, at), append(ends, end)
				}
			}
		}
		return stamps, ends
	}
	setHandler(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		var stamps, ends []int64
		if q.Get("interval") == "30m" {
			if q.Get("range") != "60d" {
				t.Errorf("30m bars asked for %s", r.URL.RawQuery)
			}
			stamps, ends = bars("30m", now.Unix()-60*86400, now.Unix())
		} else {
			p1, _ := strconv.ParseInt(q.Get("period1"), 10, 64)
			p2, _ := strconv.ParseInt(q.Get("period2"), 10, 64)
			stamps, ends = bars("1h", p1, p2)
		}
		px := make([]float64, len(stamps))
		for i := range px {
			px[i] = float64(ends[i])
		}
		quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": px}
		res := map[string]any{"meta": map[string]any{"gmtoffset": -18000, "exchangeTimezoneName": "America/New_York"},
			"timestamp": stamps, "indicators": map[string]any{"quote": []any{quote}}}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
	})
	ch, err := LoadCandles(series.WithExtended(context.Background()), "US:AAPL", "2h", 1000)
	if err != nil {
		t.Fatal(err)
	}
	c := ch.Candles
	if len(c) != 1000 {
		t.Fatalf("%d bars, want 1000", len(c))
	}
	halves, hours := 0, 0
	for i, b := range c {
		if i > 0 && b.Time <= c[i-1].Time {
			t.Fatalf("bar %d at %s after %s", i, time.Unix(b.Time, 0).UTC(), time.Unix(c[i-1].Time, 0).UTC())
		}
		// The bar of 08:00 New York closes at 10:00 when made of 30m bars, at 10:30 when made of hours.
		if l := time.Unix(b.Time, 0).In(ny); l.Hour() == 8 && l.Minute() == 0 {
			switch int64(b.Close) - b.Time {
			case 7200:
				halves++
			case 9000:
				hours++
				if b.Time > now.Unix()-55*86400 {
					t.Errorf("the 2h bar of %s is made of hours, inside the 60 days of 30m bars", l)
				}
			}
		}
	}
	if halves == 0 || hours == 0 {
		t.Errorf("%d bars of 08:00 made of 30m bars, %d of hours: want both", halves, hours)
	}
}
