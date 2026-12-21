package providers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/imports"
	"tradecraft/internal/series"
)

// Bars before a time, from every source that takes an end time. Each source answers as its recorded
// replies do (the shapes checked against the live sources on 9 Dec 2026, docs/data-sources.md), from a
// symbol whose bars start at born and come every step.

const hour, day = int64(3600), int64(86400)

// before is CandlesBefore, failing the test on an error.
func before(t *testing.T, symbol, tf string, end int64, limit int) series.Chart {
	t.Helper()
	ch, err := CandlesBefore(context.Background(), symbol, tf, end, limit)
	if err != nil {
		t.Fatalf("%s %s before %d: %v", symbol, tf, end, err)
	}
	return ch
}

// checkBefore fails unless bars all opened before end, ascending without a repeat, and there are n of them.
func checkBefore(t *testing.T, bars []series.Candle, end int64, n int) {
	t.Helper()
	if len(bars) != n {
		t.Fatalf("%d bars, want %d", len(bars), n)
	}
	for i, b := range bars {
		if b.Time >= end {
			t.Fatalf("bar %d opened at %d, not before %d", i, b.Time, end)
		}
		if i > 0 && b.Time <= bars[i-1].Time {
			t.Fatalf("bar %d at %d after bar at %d", i, b.Time, bars[i-1].Time)
		}
	}
}

// binanceKlines answers Binance's /klines as Binance does: up to limit rows that opened at or before
// endTime (inclusive, in ms), oldest first, none before born; without endTime, up to now.
func binanceKlines(born, step int64) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if !strings.Contains(r.URL.Path, "/klines") {
			return status(r, 404, "not mocked"), nil
		}
		q := r.URL.Query()
		n, _ := strconv.Atoi(q.Get("limit"))
		endMs := time.Now().UnixMilli()
		if e := q.Get("endTime"); e != "" {
			endMs, _ = strconv.ParseInt(e, 10, 64)
		}
		last := floorDiv(endMs/1000, step) * step
		var rows [][]any
		for at := max(born, last-int64(n-1)*step); at <= last; at += step {
			if at*1000 <= endMs {
				rows = append(rows, []any{at * 1000, "1", "2", "0.5", "1.5", "10"})
			}
		}
		if rows == nil {
			rows = [][]any{}
		}
		return jsonResp(r, 200, rows), nil
	}
}

// requestsTo is the URLs of the calls so far to host.
func requestsTo(host string) []string {
	var out []string
	for _, c := range callList() {
		if c.host == host {
			out = append(out, c.url)
		}
	}
	return out
}

func query(t *testing.T, rawURL, key string) string {
	t.Helper()
	i := strings.Index(rawURL, "?")
	if i < 0 {
		return ""
	}
	q, err := url.ParseQuery(rawURL[i+1:])
	if err != nil {
		t.Fatal(err)
	}
	return q.Get(key)
}

func TestBinanceBefore(t *testing.T) {
	freshBinance(t)
	resetState()
	setHandler(binanceKlines(1500000000/hour*hour, hour))
	end := int64(1600002000) // 13 Sep 2020 13:00 UTC, on the hour
	ch := before(t, "BINANCE:OLDUSDT", "1h", end, 1500)
	checkBefore(t, ch.Candles, end, 1500)
	if ch.Candles[1499].Time != end-hour || ch.Reached {
		t.Errorf("the last bar at %d, reached %v; want %d and false", ch.Candles[1499].Time, ch.Reached, end-hour)
	}
	urls := requestsTo("binance-a.test")
	if len(urls) != 2 {
		t.Fatalf("%d requests, want two pages: %v", len(urls), urls)
	}
	if got := query(t, urls[0], "endTime"); got != strconv.FormatInt(end*1000-1, 10) {
		t.Errorf("the first page's endTime %s, want end·1000−1", got)
	}
}

func TestBinanceFuturesBefore(t *testing.T) {
	resetState()
	setHandler(binanceKlines(1567900800, day))
	end := int64(1600041600) // 14 Sep 2020 00:00 UTC
	ch := before(t, "BINANCE:BTCUSDT.P", "1D", end, 300)
	checkBefore(t, ch.Candles, end, 300)
	if ch.Provider != "Binance futures" {
		t.Errorf("served by %s", ch.Provider)
	}
	urls := requestsTo("fapi.binance.com")
	if len(urls) == 0 || query(t, urls[0], "endTime") != strconv.FormatInt(end*1000-1, 10) {
		t.Errorf("futures requests %v, want endTime end·1000−1", urls)
	}
}

// bybitKline answers Bybit's /v5/market/kline: up to limit rows that opened at or before end (inclusive,
// ms), newest first.
func bybitKline(born, step int64) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		n, _ := strconv.Atoi(q.Get("limit"))
		endMs := time.Now().UnixMilli()
		if e := q.Get("end"); e != "" {
			endMs, _ = strconv.ParseInt(e, 10, 64)
		}
		list := [][]string{}
		for at := floorDiv(endMs/1000, step) * step; at >= born && len(list) < n; at -= step {
			list = append(list, []string{strconv.FormatInt(at*1000, 10), "1", "2", "0.5", "1.5", "10", "15"})
		}
		return jsonResp(r, 200, map[string]any{"retCode": 0, "retMsg": "OK", "result": map[string]any{"list": list}}), nil
	}
}

func TestBybitBefore(t *testing.T) {
	resetState()
	setHandler(bybitKline(1585094400, day))
	end := int64(1600041600)
	ch := before(t, "BYBIT:BTCUSDT.P", "1D", end, 100)
	checkBefore(t, ch.Candles, end, 100)
	urls := requestsTo("api.bybit.com")
	if len(urls) == 0 || query(t, urls[0], "end") != strconv.FormatInt(end*1000-1, 10) {
		t.Errorf("Bybit requests %v, want end end·1000−1", urls)
	}
	// Before its listing (25 Mar 2020): what there is, and the first bar.
	ch = before(t, "BYBIT:BTCUSDT.P", "1D", 1585094400+10*day, 100)
	if len(ch.Candles) != 10 || !ch.Reached {
		t.Errorf("ten days after the listing: %d bars, reached %v; want 10 and true", len(ch.Candles), ch.Reached)
	}
}

// coinbaseWindows answers Coinbase's /candles for [start, end], both inclusive, newest first, leaving out
// the periods quiet says had no trade.
func coinbaseWindows(born, g int64, quiet func(at int64) bool) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		end, err1 := time.Parse(time.RFC3339, q.Get("end"))
		start, err2 := time.Parse(time.RFC3339, q.Get("start"))
		if err1 != nil || err2 != nil {
			return status(r, 400, `{"message":"bad time"}`), nil
		}
		rows := [][6]float64{}
		for at := end.Unix() / g * g; at >= start.Unix() && at >= born; at -= g {
			if quiet == nil || !quiet(at) {
				rows = append(rows, [6]float64{float64(at), 0.5, 2, 1, 1.5, 10})
			}
		}
		return jsonResp(r, 200, rows), nil
	}
}

func TestCoinbaseBefore(t *testing.T) {
	resetState()
	end := int64(1600002000)
	// The second window back has no trade at all.
	quiet := func(at int64) bool { return at <= end-300*hour && at >= end-600*hour }
	setHandler(coinbaseWindows(1437350400, hour, quiet))
	ch := before(t, "COINBASE:BTC-USD", "1h", end, 600)
	checkBefore(t, ch.Candles, end, 600)
	if ch.Candles[599].Time != end-hour {
		t.Errorf("the last bar at %d, want %d", ch.Candles[599].Time, end-hour)
	}
	// 299 bars from the first window, none from the second, then the third's and one of the fourth's.
	if ch.Candles[301].Time != end-299*hour || ch.Candles[300].Time != end-601*hour {
		t.Errorf("the quiet window wasn't skipped: bars at %d and %d", ch.Candles[300].Time, ch.Candles[301].Time)
	}
	urls := requestsTo("api.exchange.coinbase.com")
	if len(urls) == 0 {
		t.Fatal("no request")
	}
	e, _ := time.Parse(time.RFC3339, query(t, urls[0], "end"))
	s, _ := time.Parse(time.RFC3339, query(t, urls[0], "start"))
	if e.Unix() != end || e.Unix()-s.Unix() != 300*hour {
		t.Errorf("the first window %s to %s, want 300 hours that end at %d", s, e, end)
	}
}

// yahooChartAnswer answers Yahoo's chart for period1 to period2 with a bar every step from born, and as
// Yahoo does, a 400 when the window ends before born.
func yahooChartAnswer(born, step int64) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		p1, _ := strconv.ParseInt(q.Get("period1"), 10, 64)
		p2, _ := strconv.ParseInt(q.Get("period2"), 10, 64)
		if q.Get("range") != "" {
			p1, p2 = time.Now().Unix()-400*day, time.Now().Unix()
		}
		if p2 < born {
			return jsonResp(r, 400, map[string]any{"chart": map[string]any{"result": nil, "error": map[string]any{
				"code": "Bad Request", "description": "Data doesn't exist for startDate = " + q.Get("period1") + ", endDate = " + q.Get("period2")}}}), nil
		}
		var ts []int64
		var px []float64
		for at := max(born, (p1+step-1)/step*step); at < p2; at += step {
			ts = append(ts, at)
			px = append(px, 1.5)
		}
		quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": px}
		res := map[string]any{"meta": map[string]any{"gmtoffset": 0, "firstTradeDate": born}, "timestamp": ts,
			"indicators": map[string]any{"quote": []any{quote}}}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
	}
}

func TestYahooBeforeOnDays(t *testing.T) {
	resetState()
	born := int64(473385600) // 1 Jan 1985
	setHandler(yahooChartAnswer(born, day))
	end := int64(1262304000) // 1 Jan 2010
	ch := before(t, "YAHOO:^FTSE", "1D", end, 500)
	checkBefore(t, ch.Candles, end, 500)
	urls := requestsTo("query1.finance.yahoo.com")
	if len(urls) != 1 || query(t, urls[0], "period2") != strconv.FormatInt(end, 10) || query(t, urls[0], "range") != "" {
		t.Fatalf("Yahoo requests %v, want one with period2=%d and no range", urls, end)
	}
	if ch.Reached {
		t.Error("reached, with 25 years of bars before")
	}
	// Just after the first bar: the bars there are, and the first.
	ch = before(t, "YAHOO:^FTSE", "1D", born+20*day, 500)
	if len(ch.Candles) != 20 || !ch.Reached {
		t.Errorf("20 days after the first bar: %d bars, reached %v", len(ch.Candles), ch.Reached)
	}
	// Before it: Yahoo's 400 is nothing there.
	ch = before(t, "YAHOO:^FTSE", "1D", born-100*day, 500)
	if len(ch.Candles) != 0 || !ch.Reached {
		t.Errorf("before the first bar: %d bars, reached %v", len(ch.Candles), ch.Reached)
	}
}

// Bars within the day go only as far back as Yahoo keeps them.
func TestYahooBeforeOnMinutesPastItsDepth(t *testing.T) {
	now := time.Now().Unix()
	for _, tc := range []struct {
		tf    string
		step  int64 // Yahoo's bars
		ago   int64 // how long before now the end is
		depth bool  // whether Yahoo keeps bars that old
	}{
		{"1m", 60, 20 * day, true}, {"1m", 60, 31 * day, false}, {"5m", 300, 50 * day, true}, {"5m", 300, 61 * day, false},
		{"1h", hour, 700 * day, true}, {"1h", hour, 731 * day, false}, {"4h", hour, 731 * day, false},
	} {
		resetState()
		setHandler(yahooChartAnswer(0, tc.step))
		end := (now - tc.ago) / 3600 * 3600
		ch, err := CandlesBefore(context.Background(), "YAHOO:^FTSE", tc.tf, end, 300)
		urls := requestsTo("query1.finance.yahoo.com")
		if !tc.depth {
			// Past Yahoo's depth it has nothing older: no bars and Reached, without asking.
			if err != nil || len(ch.Candles) != 0 || !ch.Reached || len(urls) != 0 {
				t.Errorf("%s ending %d days ago: %d bars, reached %v, %v after %d requests; want none and reached without asking",
					tc.tf, tc.ago/day, len(ch.Candles), ch.Reached, err, len(urls))
			}
			continue
		}
		if err != nil || len(ch.Candles) == 0 {
			t.Fatalf("%s ending %d days ago: %d bars, %v", tc.tf, tc.ago/day, len(ch.Candles), err)
		}
		checkBefore(t, ch.Candles, end, len(ch.Candles))
		for _, u := range urls {
			p1, _ := strconv.ParseInt(query(t, u, "period1"), 10, 64)
			p2, _ := strconv.ParseInt(query(t, u, "period2"), 10, 64)
			if tc.tf == "1m" && p2-p1 > 8*day {
				t.Errorf("1m window of %d days; Yahoo takes 8 at most", (p2-p1)/day)
			}
			if tc.tf == "1m" && p1 < now-30*day || tc.tf == "5m" && p1 < now-60*day {
				t.Errorf("%s window from %d days ago, past Yahoo's depth", tc.tf, (now-p1)/day)
			}
		}
	}
}

// feedKeysFile writes data/feeds.json with the keys named.
func feedKeysFile(t *testing.T, names ...string) {
	t.Helper()
	all := map[string]any{
		"alpaca":  map[string]string{"keyId": feedKeys["keyId"], "secretKey": feedKeys["secretKey"]},
		"polygon": map[string]string{"apiKey": feedKeys["apiKey"]},
		"oanda":   map[string]string{"token": feedKeys["token"]},
	}
	obj := map[string]any{}
	for _, n := range names {
		obj[n] = all[n]
	}
	writeFeeds(t, obj)
	t.Cleanup(func() { writeFeeds(t, nil) })
}

// keyNotInURLs fails when a key is in a URL that was asked for.
func keyNotInURLs(t *testing.T) {
	t.Helper()
	for _, c := range callList() {
		for _, k := range feedKeys {
			if strings.Contains(c.url, k) {
				t.Errorf("a key in the URL %s", c.url)
			}
		}
	}
}

func TestAlpacaBeforeSendsTheKeyInAHeader(t *testing.T) {
	resetState()
	feedKeysFile(t, "alpaca")
	end := int64(1600041600)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "data.alpaca.markets" {
			return status(r, 500, "down"), nil
		}
		q := r.URL.Query()
		e, err := time.Parse(time.RFC3339, q.Get("end"))
		if err != nil {
			return status(r, 422, `{"message":"no end"}`), nil
		}
		var bars []map[string]any
		for at := e.Unix() / day * day; at > e.Unix()-200*day; at -= day {
			bars = append(bars, map[string]any{"t": time.Unix(at, 0).UTC().Format(time.RFC3339), "o": 1, "h": 2, "l": 0.5, "c": 1.5, "v": 10})
		}
		return jsonResp(r, 200, map[string]any{"bars": map[string]any{q.Get("symbols"): bars}, "next_page_token": nil}), nil
	})
	ch := before(t, "US:AAPL", "1D", end, 100)
	checkBefore(t, ch.Candles, end, 100)
	if !strings.HasPrefix(ch.Provider, "Alpaca") {
		t.Errorf("served by %s", ch.Provider)
	}
	calls := callList()
	if len(calls) == 0 || calls[0].headers.Get("APCA-API-KEY-ID") != feedKeys["keyId"] || calls[0].headers.Get("APCA-API-SECRET-KEY") != feedKeys["secretKey"] {
		t.Fatalf("the key isn't in the headers: %+v", calls)
	}
	e, _ := time.Parse(time.RFC3339, query(t, calls[0].url, "end"))
	s, _ := time.Parse("2006-01-02", query(t, calls[0].url, "start"))
	if e.Unix() >= end || e.Unix() < end-60 || !s.Before(e) || s.Unix() < end-400*day {
		t.Errorf("start %s, end %s; want an end just before %d and a start before it", s, e, end)
	}
	keyNotInURLs(t)
}

// Massive (Polygon) never serves an interactive load: its free plan's 5 requests a minute would run out after
// a few pages (the data design). With a Polygon key, a US stock's older bars come from Yahoo.
func TestPolygonIsntAskedForHistory(t *testing.T) {
	resetState()
	feedKeysFile(t, "polygon")
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "query1.finance.yahoo.com" {
			return yahooChartAnswer(473385600, day)(r)
		}
		return status(r, 500, "down"), nil
	})
	end := int64(1600041600)
	ch := before(t, "US:AAPL", "1D", end, 100)
	checkBefore(t, ch.Candles, end, 100)
	if ch.Provider != "Yahoo" {
		t.Errorf("served by %s, want Yahoo", ch.Provider)
	}
	if urls := requestsTo("api.massive.com"); len(urls) != 0 {
		t.Errorf("asked Polygon: %v", urls)
	}
}

func TestOandaBefore(t *testing.T) {
	resetState()
	feedKeysFile(t, "oanda")
	end := int64(1600041600)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api-fxpractice.oanda.com" || r.Header.Get("Authorization") != "Bearer "+feedKeys["token"] {
			return status(r, 401, "no"), nil
		}
		q := r.URL.Query()
		to, err := time.Parse(time.RFC3339, q.Get("to"))
		if err != nil {
			return status(r, 400, `{"errorMessage":"no to"}`), nil
		}
		n, _ := strconv.Atoi(q.Get("count"))
		var rows []map[string]any
		for at := to.Unix()/day*day - day*int64(n-1); at <= to.Unix(); at += day {
			rows = append(rows, map[string]any{"time": time.Unix(at, 0).UTC().Format(time.RFC3339Nano), "volume": 5, "complete": true,
				"mid": map[string]string{"o": "1", "h": "2", "l": "0.5", "c": "1.5"}})
		}
		return jsonResp(r, 200, map[string]any{"candles": rows}), nil
	})
	ch := before(t, "OANDA:XAU_USD", "1D", end, 100)
	checkBefore(t, ch.Candles, end, 100)
	keyNotInURLs(t)
}

func TestKrakenHasNoHistory(t *testing.T) {
	for _, s := range []string{"KRAKEN:XBTUSD", "BLOFIN:BTCUSDT.P", "DERIV:R_75"} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 500, "down"), nil })
		_, err := CandlesBefore(context.Background(), s, "1D", 1600041600, 100)
		if !errors.Is(err, ErrNoHistory) {
			t.Errorf("%s: %v, want ErrNoHistory", s, err)
		}
		if n := len(callList()); n != 0 {
			t.Errorf("%s: %d requests, want none", s, n)
		}
	}
}

func TestBeforeTheFirstBarIsEmptyAndReached(t *testing.T) {
	freshBinance(t)
	resetState()
	born := int64(1502928000) // BTCUSDT's first day, 17 Aug 2017
	setHandler(binanceKlines(born, day))
	ch := before(t, "BINANCE:NEWUSDT", "1D", born-30*day, 100)
	if len(ch.Candles) != 0 || !ch.Reached {
		t.Errorf("before the first bar: %d bars, reached %v; want none and true", len(ch.Candles), ch.Reached)
	}
	ch = before(t, "BINANCE:NEWUSDT", "1D", born+5*day, 100)
	if len(ch.Candles) != 5 || !ch.Reached || ch.Candles[0].Time != born {
		t.Errorf("five days after the first bar: %d bars, reached %v", len(ch.Candles), ch.Reached)
	}
	// An end on a weekend for a stock: the bars before it.
	resetState()
	setHandler(yahooChartAnswer(473385600, day))
	sunday := int64(1599955200) // Sun 13 Sep 2020
	ch = before(t, "YAHOO:^FTSE", "1D", sunday+12*hour, 10)
	checkBefore(t, ch.Candles, sunday+12*hour, 10)
}

func TestAnEndInTheFutureIsNow(t *testing.T) {
	freshBinance(t)
	resetState()
	setHandler(binanceKlines(1502928000, day))
	ch := before(t, "BINANCE:BTCUSDT", "1D", time.Now().Unix()+365*day, 100)
	if len(ch.Candles) != 100 {
		t.Fatalf("%d bars", len(ch.Candles))
	}
	for _, u := range requestsTo("binance-a.test") {
		e, _ := strconv.ParseInt(query(t, u, "endTime"), 10, 64)
		if e > time.Now().UnixMilli() {
			t.Errorf("endTime %d is after now", e)
		}
	}
	today := time.Now().Unix() / day * day
	if ch.Candles[99].Time != today {
		t.Errorf("the last bar at %d, want today's at %d", ch.Candles[99].Time, today)
	}
	// 0 is now too.
	if ch0 := before(t, "BINANCE:BTCUSDT", "1D", 0, 100); ch0.Candles[99].Time != today {
		t.Errorf("end 0: the last bar at %d", ch0.Candles[99].Time)
	}
}

func TestASpreadBefore(t *testing.T) {
	freshBinance(t)
	resetState()
	// BBB has a bar every other day: the spread is the days both have.
	daily, everyOther := binanceKlines(1502928000, day), binanceKlines(1502928000, 2*day)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("symbol") == "BBBUSDT" {
			return everyOther(r)
		}
		return daily(r)
	})
	end := int64(1600041600)
	ch := before(t, "BINANCE:AAAUSDT/BINANCE:BBBUSDT", "1D", end, 100)
	checkBefore(t, ch.Candles, end, 50)
	for _, b := range ch.Candles {
		if b.Time%(2*day) != 0 {
			t.Fatalf("a bar at %d, which BBB hasn't", b.Time)
		}
	}
	var ends []string
	for _, u := range requestsTo("binance-a.test") {
		ends = append(ends, query(t, u, "endTime"))
	}
	want := strconv.FormatInt(end*1000-1, 10)
	if len(ends) < 2 || ends[0] != want || ends[1] != want {
		t.Errorf("the sides' endTime %v, want both %s", ends, want)
	}
}

func TestFixtureBefore(t *testing.T) {
	httpx.Offline = true
	defer func() { httpx.Offline = false }()
	all := before(t, "BTCUSDT", "1D", 0, series.MaxBars)
	if len(all.Candles) < 200 {
		t.Fatalf("the fixture has %d bars", len(all.Candles))
	}
	end := all.Candles[len(all.Candles)-50].Time
	ch := before(t, "BTCUSDT", "1D", end, 100)
	checkBefore(t, ch.Candles, end, 100)
	if ch.Provider != "fixture" || ch.Candles[99].Time != all.Candles[len(all.Candles)-51].Time || ch.Reached {
		t.Errorf("%s: the last bar at %d, reached %v", ch.Provider, ch.Candles[99].Time, ch.Reached)
	}
	first := all.Candles[0].Time
	ch = before(t, "BTCUSDT", "1D", first+10*day, 100)
	if len(ch.Candles) != 10 || !ch.Reached {
		t.Errorf("ten days after the fixture's first bar: %d bars, reached %v", len(ch.Candles), ch.Reached)
	}
}

// A CSV import has all its bars on this computer: they are sliced at end.
func TestCSVBefore(t *testing.T) {
	resetState()
	var b strings.Builder
	b.WriteString("date,open,high,low,close,volume")
	first := int64(1577836800) // 1 Jan 2020
	for i := range int64(300) {
		b.WriteString("\n" + time.Unix(first+i*day, 0).UTC().Format("2006-01-02") + ",1,2,0.5,1.5,10")
	}
	sum, err := imports.ImportBars("history.csv", b.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(filepath.Join(imports.Dir(), sum.Name+".csv")) })
	end := first + 200*day
	ch := before(t, sum.Symbol, "1D", end, 100)
	checkBefore(t, ch.Candles, end, 100)
	if ch.Candles[99].Time != end-day || ch.Reached {
		t.Errorf("the last bar at %d, reached %v", ch.Candles[99].Time, ch.Reached)
	}
	ch = before(t, sum.Symbol, "1D", first+30*day, 100)
	if len(ch.Candles) != 30 || !ch.Reached {
		t.Errorf("30 days after the first bar: %d bars, reached %v", len(ch.Candles), ch.Reached)
	}
}

// An older page comes from the symbol's own source, never from a stand-in for another instrument: with
// Binance down, Coinbase's BTC-USD would be spliced into a BTCUSDT chart with other prices and volume.
func TestAnOlderPageIsntAStandIns(t *testing.T) {
	freshBinance(t)
	resetState()
	coinbase := coinbaseWindows(1437350400, day, nil)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.exchange.coinbase.com" {
			return coinbase(r)
		}
		return status(r, 500, "down"), nil
	})
	ch, err := CandlesBefore(context.Background(), "BINANCE:BTCUSDT", "1D", 1600041600, 100)
	if err == nil {
		t.Errorf("with Binance down: %d bars from %s, want an error", len(ch.Candles), ch.Provider)
	}
	if urls := requestsTo("api.exchange.coinbase.com"); len(urls) != 0 {
		t.Errorf("asked Coinbase: %v", urls)
	}
	// A symbol whose sources are all stand-ins keeps the first, which is what serves its charts: spot gold
	// from Yahoo's gold futures, not PAXG.
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "query1.finance.yahoo.com" {
			return yahooChartAnswer(473385600, day)(r)
		}
		return status(r, 500, "down"), nil
	})
	ch = before(t, "FX:XAUUSD", "1D", 1600041600, 100)
	if ch.Provider != "Yahoo" || len(ch.Candles) != 100 {
		t.Errorf("gold: %d bars from %s, want Yahoo's", len(ch.Candles), ch.Provider)
	}
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 500, "down"), nil })
	if _, err := CandlesBefore(context.Background(), "FX:XAUUSD", "1D", 1600041600, 100); err == nil {
		t.Error("gold with Yahoo down: no error")
	}
	for _, c := range callList() {
		if c.host != "query1.finance.yahoo.com" {
			t.Errorf("asked %s", c.url)
		}
	}
}

// "No older bars" is an empty answer with Reached from every source, never an error that a caller asks
// again after: Coinbase before a product's listing, Yahoo serving gold or a CME future before its first
// trade, Alpaca before 2016 and OANDA before 2005.
func TestNoOlderBarsIsEmptyAndReached(t *testing.T) {
	check := func(name string, ch series.Chart, err error) {
		t.Helper()
		if err != nil || len(ch.Candles) != 0 || !ch.Reached {
			t.Errorf("%s: %d bars, reached %v, %v; want none and reached", name, len(ch.Candles), ch.Reached, err)
		}
	}
	ctx := context.Background()
	born := int64(1437350400)

	resetState()
	setHandler(coinbaseWindows(born, hour, nil))
	ch, err := CandlesBefore(ctx, "COINBASE:BTC-USD", "1h", born-30*day, 300)
	check("Coinbase on hours before its listing", ch, err)

	for _, s := range []string{"FX:XAUUSD", "CME:NQ1!"} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "query1.finance.yahoo.com" {
				return yahooChartAnswer(born, day)(r)
			}
			return status(r, 500, "down"), nil
		})
		ch, err = CandlesBefore(ctx, s, "1D", born-300*day, 100)
		check(s+" before Yahoo's first trade", ch, err)
	}

	resetState()
	feedKeysFile(t, "alpaca", "oanda")
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 500, "down"), nil })
	ch, err = CandlesBefore(ctx, "US:AAPL", "5m", 1420070400, 300) // 1 Jan 2015
	check("Alpaca before 2016", ch, err)
	ch, err = CandlesBefore(ctx, "OANDA:EUR_USD", "1D", 1072915200, 300) // 1 Jan 2004
	check("OANDA before 2005", ch, err)
	if calls := callList(); len(calls) != 0 {
		t.Errorf("asked %s for what it can't have", calls[0].url)
	}
}

// A key provider that sends fewer bars than asked for, from its first day, has reached it, when it is the
// symbol's last source.
func TestKeyProvidersReachTheirFirstBar(t *testing.T) {
	resetState()
	feedKeysFile(t, "alpaca", "oanda")
	floor := int64(1451606400) // 1 Jan 2016, Alpaca's
	setHandler(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		switch r.URL.Host {
		case "data.alpaca.markets":
			var bars []map[string]any
			for at := floor; at < floor+10*day; at += day {
				bars = append(bars, map[string]any{"t": time.Unix(at, 0).UTC().Format(time.RFC3339), "o": 1, "h": 2, "l": 0.5, "c": 1.5, "v": 10})
			}
			return jsonResp(r, 200, map[string]any{"bars": map[string]any{q.Get("symbols"): bars}}), nil
		case "api-fxpractice.oanda.com":
			var rows []map[string]any
			for at := int64(1104537600); at < 1104537600+10*day; at += day { // from 1 Jan 2005
				rows = append(rows, map[string]any{"time": time.Unix(at, 0).UTC().Format(time.RFC3339Nano), "volume": 5,
					"mid": map[string]string{"o": "1", "h": "2", "l": "0.5", "c": "1.5"}})
			}
			return jsonResp(r, 200, map[string]any{"candles": rows}), nil
		}
		return status(r, 500, "down"), nil
	})
	// Alpaca's first day isn't a US stock's: Yahoo comes after it (TestAKeyProviderIsntTheStartOfTheHistory).
	ch := before(t, "US:AAPL", "1D", floor+10*day, 300)
	if len(ch.Candles) != 10 || ch.Reached {
		t.Errorf("Alpaca: %d bars, reached %v; want 10 and not reached", len(ch.Candles), ch.Reached)
	}
	// OANDA: is OANDA alone.
	ch = before(t, "OANDA:EUR_USD", "1D", 1104537600+10*day, 300)
	if len(ch.Candles) != 10 || !ch.Reached {
		t.Errorf("OANDA: %d bars, reached %v", len(ch.Candles), ch.Reached)
	}
}

// yahooSession answers Yahoo's chart with 1m bars of a stock: 14:30 to 21:00 UTC, Monday to Friday.
func yahooSession(r *http.Request) (*http.Response, error) {
	q := r.URL.Query()
	p1, _ := strconv.ParseInt(q.Get("period1"), 10, 64)
	p2, _ := strconv.ParseInt(q.Get("period2"), 10, 64)
	ts := []int64{}
	px := []float64{}
	for at := (p1 + 59) / 60 * 60; at < p2; at += 60 {
		wd := time.Unix(at, 0).UTC().Weekday()
		if s := at % day; wd != time.Saturday && wd != time.Sunday && s >= 52200 && s < 75600 {
			ts = append(ts, at)
			px = append(px, 1.5)
		}
	}
	quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": px}
	open := map[string]any{"regular": map[string]any{"start": 1_700_000_000/day*day + 14*hour + 1800}}
	res := map[string]any{"meta": map[string]any{"gmtoffset": 0, "currentTradingPeriod": open}, "timestamp": ts, "indicators": map[string]any{"quote": []any{quote}}}
	return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
}

// 1m bars come 7 days a request, Yahoo's most is 8: 5,000 of a stock's take three weeks, asked one week after
// another, each ending where the one after it began.
func TestYahooBeforeOnMinutesPagesByWeek(t *testing.T) {
	resetState()
	setHandler(yahooSession)
	end := (time.Now().Unix() - 2*day) / hour * hour
	ch := before(t, "YAHOO:AAPL", "1m", end, 5000)
	checkBefore(t, ch.Candles, end, 5000)
	if ch.Reached {
		t.Error("reached within Yahoo's 30 days")
	}
	urls := requestsTo("query1.finance.yahoo.com")
	if len(urls) != 3 {
		t.Fatalf("%d requests, want 3", len(urls))
	}
	next := end
	for _, u := range urls {
		p1, _ := strconv.ParseInt(query(t, u, "period1"), 10, 64)
		p2, _ := strconv.ParseInt(query(t, u, "period2"), 10, 64)
		if p2 != next || p2-p1 != 7*day {
			t.Errorf("window %d to %d, want 7 days that end at %d", p1, p2, next)
		}
		next = p1
	}
}

// At Yahoo's 30 days of 1m bars the answer is what there is, with Reached.
func TestYahooMinutesStopAtThirtyDays(t *testing.T) {
	resetState()
	setHandler(yahooSession)
	now := time.Now().Unix()
	end := (now - 25*day) / hour * hour
	ch := before(t, "YAHOO:AAPL", "1m", end, 5000)
	if len(ch.Candles) == 0 || len(ch.Candles) >= 5000 || !ch.Reached {
		t.Errorf("%d bars, reached %v; want fewer than 5,000 and reached", len(ch.Candles), ch.Reached)
	}
	checkBefore(t, ch.Candles, end, len(ch.Candles))
	for _, u := range requestsTo("query1.finance.yahoo.com") {
		if p1, _ := strconv.ParseInt(query(t, u, "period1"), 10, 64); p1 < now-30*day {
			t.Errorf("asked from %d days ago", (now-p1)/day)
		}
	}
}

// Only Yahoo's "Data doesn't exist" is a window before the first trade: another 400, for a symbol it doesn't
// know, is an error.
func TestYahoosOther400IsAnError(t *testing.T) {
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		return jsonResp(r, 400, map[string]any{"chart": map[string]any{"result": nil, "error": map[string]any{
			"code": "Bad Request", "description": "Invalid input - symbol NOPE.XX isn't valid"}}}), nil
	})
	ch, err := CandlesBefore(context.Background(), "YAHOO:NOPE.XX", "1D", 1600041600, 100)
	if err == nil {
		t.Errorf("%d bars, reached %v, want an error", len(ch.Candles), ch.Reached)
	}
}

// An exchange east of UTC stamps a day's bar the evening before in UTC (Sydney's at 23:00), which is before
// period2 yet the bar of the end's own date. It is left out before the last limit are taken, so the page is
// still limit bars.
func TestAnEasternDayIsntOneShort(t *testing.T) {
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		p1, _ := strconv.ParseInt(q.Get("period1"), 10, 64)
		p2, _ := strconv.ParseInt(q.Get("period2"), 10, 64)
		ts, px := []int64{}, []float64{}
		for d := p1/day + 1; d*day-hour < p2; d++ {
			ts = append(ts, d*day-hour)
			px = append(px, 1.5)
		}
		quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": px}
		res := map[string]any{"meta": map[string]any{"gmtoffset": 39600}, "timestamp": ts, "indicators": map[string]any{"quote": []any{quote}}}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
	})
	end := int64(1600041600)
	ch := before(t, "YAHOO:BHP.AX", "1D", end, 10)
	checkBefore(t, ch.Candles, end, 10)
}

// A key provider's first day isn't the symbol's when another of its own sources follows: with an Alpaca key
// a US stock pages back past 2016 from Yahoo, a ticker Alpaca doesn't carry gets its older pages from Yahoo,
// and a forex pair with an OANDA token goes on before 2005 from Yahoo. Each page says where it is from.
func TestAKeyProviderIsntTheStartOfTheHistory(t *testing.T) {
	resetState()
	feedKeysFile(t, "alpaca", "oanda")
	floor := int64(1451606400)                // 1 Jan 2016
	yahoo := yahooChartAnswer(315532800, day) // from 1980
	setHandler(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		switch r.URL.Host {
		case "query1.finance.yahoo.com":
			return yahoo(r)
		case "data.alpaca.markets":
			if q.Get("symbols") == "NOTONIEX" {
				return jsonResp(r, 200, map[string]any{"bars": map[string]any{}}), nil
			}
			e, _ := time.Parse(time.RFC3339, q.Get("end"))
			var bars []map[string]any
			for at := floor; at < e.Unix(); at += day {
				bars = append(bars, map[string]any{"t": time.Unix(at, 0).UTC().Format(time.RFC3339), "o": 1, "h": 2, "l": 0.5, "c": 1.5, "v": 10})
			}
			return jsonResp(r, 200, map[string]any{"bars": map[string]any{q.Get("symbols"): bars}}), nil
		case "api-fxpractice.oanda.com":
			return jsonResp(r, 200, map[string]any{"candles": []any{}}), nil
		}
		return status(r, 500, "down"), nil
	})
	for _, tc := range []struct {
		name, symbol string
		end          int64
		n            int
		provider     string
	}{
		{"AAPL four days into Alpaca's history", "US:AAPL", floor + 4*day, 4, "Alpaca (IEX)"},
		{"AAPL before 2016", "US:AAPL", floor - 30*day, 300, "Yahoo"},
		{"a ticker Alpaca doesn't carry", "US:NOTONIEX", 1717200000, 300, "Yahoo"}, // June 2024
	} {
		ch := before(t, tc.symbol, "1D", tc.end, 300)
		if len(ch.Candles) != tc.n || ch.Reached || ch.Provider != tc.provider {
			t.Errorf("%s: %d bars from %s, reached %v; want %d from %s, not reached", tc.name, len(ch.Candles), ch.Provider, ch.Reached, tc.n, tc.provider)
		}
	}
	// A forex pair's days before OANDA's 2005 end there: Yahoo's forex days close where they open, and Deriv's
	// year is long after (declare_deriv.go).
	if ch := before(t, "FX:EURUSD", "1D", 1072915200, 300); len(ch.Candles) != 0 || !ch.Reached { // 1 Jan 2004
		t.Errorf("EURUSD before 2005: %d bars from %s, reached %v; want none, reached", len(ch.Candles), ch.Provider, ch.Reached)
	}
}

// A stock's 4h bars are built from 1h bars that open at half past, and the chart says how late they are.
func TestAYahooChartSaysHowLateItsBarsAre(t *testing.T) {
	for tf, want := range map[string]int64{"1h": 0, "2h": 1800, "4h": 1800, "1D": 0} {
		resetState()
		setHandler(func(r *http.Request) (*http.Response, error) {
			var ts []int64
			var px []float64
			for d := time.Now().Unix()/day - 20; d < time.Now().Unix()/day-1; d++ {
				for h := range int64(7) {
					if tf != "1D" || h == 0 {
						ts, px = append(ts, d*day+14*hour+1800+h*hour), append(px, 1.5)
					}
				}
			}
			quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": px}
			open := map[string]any{"regular": map[string]any{"start": 1_700_000_000/day*day + 14*hour + 1800}}
			res := map[string]any{"meta": map[string]any{"gmtoffset": 0, "currentTradingPeriod": open}, "timestamp": ts, "indicators": map[string]any{"quote": []any{quote}}}
			return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}, "error": nil}}), nil
		})
		ch, err := GetCandles(context.Background(), "YAHOO:^FTSE", tf, 60)
		if err != nil || ch.Late != want || len(ch.Candles) == 0 {
			t.Errorf("%s: %d s late, want %d; %d bars, %v", tf, ch.Late, want, len(ch.Candles), err)
		}
	}
}
