package providers

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/barstore"
	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// Nasdaq's ten years and Yahoo's days before them, on answers recorded on 17 Dec 2026: Nasdaq's AAPL history
// table (19 Dec 2016 to 16 Dec 2026) and Yahoo's AAPL daily chart from period1=0 to 14 Jul 2017.

const (
	nqFirstDay = 1482105600 // 19 Dec 2016, the first of Nasdaq's rows
	aaplFirst  = 345427200  // 12 Dec 1980, AAPL's first trading day
)

// recorded is a gzipped answer from testdata/history.
func recorded(t *testing.T, name string) []byte {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "history", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// olderNet answers Nasdaq's history table and Yahoo's daily windows from the recordings, with each price
// times scale (1 as recorded, ½ after a split) for Nasdaq and Yahoo. Nasdaq has no chart of today.
type olderNet struct {
	nasdaq, yahoo []byte
	nqScale       atomic.Value // float64
	yScale        atomic.Value // float64
}

func newOlderNet(t *testing.T) *olderNet {
	n := &olderNet{nasdaq: recorded(t, "nasdaq-aapl-historical-2026-12-17.json.gz"), yahoo: recorded(t, "yahoo-aapl-1d-1980-2017.json.gz")}
	n.nqScale.Store(1.0)
	n.yScale.Store(1.0)
	return n
}

func (n *olderNet) handle(t *testing.T) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Host == "api.nasdaq.com" && strings.HasSuffix(r.URL.Path, "/historical"):
			var j map[string]any
			if err := json.Unmarshal(n.nasdaq, &j); err != nil {
				t.Error(err)
			}
			scale := n.nqScale.Load().(float64)
			for _, row := range j["data"].(map[string]any)["tradesTable"].(map[string]any)["rows"].([]any) {
				m := row.(map[string]any)
				for _, k := range []string{"open", "high", "low", "close"} {
					v, _ := strconv.ParseFloat(strings.TrimPrefix(m[k].(string), "$"), 64)
					m[k] = "$" + strconv.FormatFloat(v*scale, 'f', -1, 64)
				}
			}
			return jsonResp(r, 200, j), nil
		case r.URL.Host == "query1.finance.yahoo.com" && r.URL.Query().Get("period1") != "":
			return n.yahooWindow(t, r), nil
		}
		return status(r, 404, "not mocked"), nil
	}
}

// yahooWindow is the recording's days from period1 to period2, as Yahoo answers a window.
func (n *olderNet) yahooWindow(t *testing.T, r *http.Request) *http.Response {
	var j struct {
		Chart struct {
			Result []struct {
				Meta       map[string]any `json:"meta"`
				Timestamp  []int64        `json:"timestamp"`
				Indicators struct {
					Quote []map[string][]*float64 `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
		} `json:"chart"`
	}
	if err := json.Unmarshal(n.yahoo, &j); err != nil {
		t.Error(err)
	}
	p1, _ := strconv.ParseInt(r.URL.Query().Get("period1"), 10, 64)
	p2, _ := strconv.ParseInt(r.URL.Query().Get("period2"), 10, 64)
	res := j.Chart.Result[0]
	q := res.Indicators.Quote[0]
	scale := n.yScale.Load().(float64)
	var ts []int64
	out := map[string][]*float64{}
	for i, at := range res.Timestamp {
		if at < p1 || at >= p2 {
			continue
		}
		ts = append(ts, at)
		for k, col := range q {
			v := col[i]
			if v != nil && k != "volume" {
				x := *v * scale
				v = &x
			}
			out[k] = append(out[k], v)
		}
	}
	if len(ts) == 0 {
		return status(r, 400, `{"chart":{"result":null,"error":{"code":"Bad Request","description":"Data doesn't exist for startDate = `+
			strconv.FormatInt(p1, 10)+`, endDate = `+strconv.FormatInt(p2, 10)+`"}}}`)
	}
	return jsonResp(r, 200, map[string]any{"chart": map[string]any{"error": nil, "result": []any{map[string]any{
		"meta": res.Meta, "timestamp": ts, "indicators": map[string]any{"quote": []any{out}}}}}})
}

// aaplChart is US:AAPL's chart of limit bars on tf, failing the test on an error.
func aaplChart(t *testing.T, ctx context.Context, tf string, limit int) series.Chart {
	t.Helper()
	ch, err := loadCandles(ctx, sym("US", "AAPL"), tf, limit, 0)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// joinedWell fails the test unless bars are ascending without a repeated time.
func joinedWell(t *testing.T, bars []series.Candle) {
	t.Helper()
	for i := 1; i < len(bars); i++ {
		if bars[i].Time <= bars[i-1].Time {
			t.Fatalf("bar %d at %d after %d", i, bars[i].Time, bars[i-1].Time)
		}
	}
}

func barAt(bars []series.Candle, at int64) (series.Candle, bool) {
	for _, b := range bars {
		if b.Time == at {
			return b, true
		}
	}
	return series.Candle{}, false
}

func onDay(s string) int64 {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d.Unix()
}

// A daily chart that asks for more than Nasdaq's ten years goes back to AAPL's first day, 12 Dec 1980, as
// tradingview.com's does: Yahoo's days before 19 Dec 2016, Nasdaq's from it, no day twice and none left out.
func TestAUSDailyChartGoesBackToTheFirstTrade(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	setHandler(net.handle(t))
	ch := aaplChart(t, context.Background(), "1D", series.MaxBars)
	bars := ch.Candles
	joinedWell(t, bars)
	if !ch.Reached {
		t.Error("the chart doesn't say that its first bar is AAPL's first")
	}
	if ch.Provider != "Nasdaq" {
		t.Errorf("provider %q, want Nasdaq's", ch.Provider)
	}
	// Recorded: Yahoo's first day; tradingview.com's first bar is the same day (measurements section 50).
	if f := bars[0]; f.Time != aaplFirst || f.Open != 0.1283479928970337 || f.Close != 0.1283479928970337 || f.Volume != 469033600 {
		t.Errorf("the first bar is %+v, want 12 Dec 1980 at 0.12835 on 469,033,600", f)
	}
	// The last of Yahoo's days and the first of Nasdaq's, each as its source has it.
	if b, ok := barAt(bars, onDay("2016-12-16")); !ok || b.Open != 29.11750030517578 || b.Close != 28.99250030517578 || b.Volume != 177404400 {
		t.Errorf("16 Dec 2016 is %+v (%v), want Yahoo's 29.1175 to 28.9925 on 177,404,400", b, ok)
	}
	if b, ok := barAt(bars, nqFirstDay); !ok || b.Open != 28.95 || b.Close != 29.16 || b.Volume != 111027040 {
		t.Errorf("19 Dec 2016 is %+v (%v), want Nasdaq's 28.95 to 29.16 on 111,027,040", b, ok)
	}
	nasdaqDays, yahooDays := 0, 0
	for _, b := range bars {
		if b.Time >= nqFirstDay {
			nasdaqDays++
		} else {
			yahooDays++
		}
	}
	if nasdaqDays != 2512 {
		t.Errorf("%d of Nasdaq's days, want its 2,512 rows", nasdaqDays)
	}
	if yahooDays != 9084 { // Yahoo's days of the recording before 19 Dec 2016
		t.Errorf("%d of Yahoo's days before Nasdaq's, want 9,084", yahooDays)
	}
	if last := bars[len(bars)-1]; last.Time != onDay("2026-12-16") || last.Close != 326.57 {
		t.Errorf("the last bar is %+v, want Nasdaq's 16 Dec 2026 at 326.57", last)
	}
}

// A chart that wants no more than Nasdaq's ten years doesn't ask Yahoo; one that wants a few more asks it
// once, for about as many days as it wants.
func TestOnlyAChartThatWantsOlderDaysAsksYahoo(t *testing.T) {
	resetState()
	// A fresh limiter: the fill's load is turned away (ErrBusy) when the shared Nasdaq bucket that the tests
	// before drew on has too little room, which says nothing of what this test is about.
	old := ActiveLimiter()
	SetLimiter(NewLimiter(nil))
	t.Cleanup(func() { SetLimiter(old) })
	net := newOlderNet(t)
	setHandler(net.handle(t))
	if ch := aaplChart(t, context.Background(), "1D", 2000); len(ch.Candles) != 2000 || ch.Candles[0].Time < nqFirstDay {
		t.Fatalf("a chart of 2,000 bars has %d from %d", len(ch.Candles), ch.Candles[0].Time)
	}
	if asked := requestsTo("query1.finance.yahoo.com"); len(asked) != 0 {
		t.Fatalf("a chart within Nasdaq's ten years asked Yahoo: %v", asked)
	}
	ch := aaplChart(t, context.Background(), "1D", 3000)
	if len(ch.Candles) != 3000 || ch.Reached {
		t.Fatalf("a chart of 3,000 bars has %d, reached %v", len(ch.Candles), ch.Reached)
	}
	joinedWell(t, ch.Candles)
	asked := requestsTo("query1.finance.yahoo.com")
	if len(asked) != 1 {
		t.Fatalf("Yahoo asked %d times: %v", len(asked), asked)
	}
	p1, _ := strconv.ParseInt(query(t, asked[0], "period1"), 10, 64)
	if days := (nqFirstDay - p1) / 86400; days > 1000 {
		t.Errorf("Yahoo asked for %d days before Nasdaq's for 488 bars: %s", days, asked[0])
	}
	// The screener's and the fill's loads keep to Nasdaq's ten years.
	resetState()
	setHandler(net.handle(t))
	for _, p := range []Priority{PriorityScreener, PriorityBackfill} {
		if ch := aaplChart(t, WithPriority(context.Background(), p), "1D", 3000); len(ch.Candles) != 2512 {
			t.Errorf("priority %d: %d bars, want Nasdaq's 2,512", p, len(ch.Candles))
		}
	}
	if asked := requestsTo("query1.finance.yahoo.com"); len(asked) != 0 {
		t.Errorf("the screener's or the fill's load asked Yahoo: %v", asked)
	}
}

// Weekly and monthly charts are built from the joined days, so the week and the month of the join are
// whole ones, and the weeks before it are Yahoo's days'.
func TestWeeksAndMonthsAreBuiltFromTheJoinedDays(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	setHandler(net.handle(t))
	daily := aaplChart(t, context.Background(), "1D", series.MaxBars).Candles
	for _, tf := range []string{"1W", "1M"} {
		ch := aaplChart(t, context.Background(), tf, 5000)
		want := series.Resample(daily, series.MustParseTf(tf))
		sameBars(t, tf, ch.Candles, want)
		if !ch.Reached {
			t.Errorf("%s: the chart doesn't say that its first bar is AAPL's first", tf)
		}
	}
	weeks := aaplChart(t, context.Background(), "1W", 5000).Candles
	// The week of 12 Dec 2016 is Yahoo's five days, that of 19 Dec Nasdaq's four.
	if w, ok := barAt(weeks, onDay("2016-12-12")); !ok || w.Open != 28.322500228881836 || w.Close != 28.99250030517578 || w.High != 29.1825008392334 {
		t.Errorf("the week of 12 Dec 2016 is %+v (%v)", w, ok)
	}
	if w, ok := barAt(weeks, nqFirstDay); !ok || w.Open != 28.95 || w.Close != 29.13 || w.High != 29.375 || w.Low != 28.8975 {
		t.Errorf("the week of 19 Dec 2016 is %+v (%v), want Nasdaq's 28.95, 29.375, 28.8975, 29.13", w, ok)
	}
	if weeks[0].Time != onDay("1980-12-08") {
		t.Errorf("the first week is %d, want that of 8 Dec 1980", weeks[0].Time)
	}
}

// Yahoo's days are kept in the bar store: a second chart reads them from the disk and asks Yahoo nothing.
func TestTheDaysBeforeNasdaqsAreKept(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	setHandler(net.handle(t))
	withBarStore(t, nil)
	first := aaplChart(t, context.Background(), "1D", series.MaxBars)
	FlushStore()
	if asked := requestsTo("query1.finance.yahoo.com"); len(asked) != 1 {
		t.Fatalf("the first chart asked Yahoo %d times: %v", len(asked), asked)
	}
	resetState() // the request cache, not the store
	setHandler(net.handle(t))
	second := aaplChart(t, context.Background(), "1D", series.MaxBars)
	if asked := requestsTo("query1.finance.yahoo.com"); len(asked) != 0 {
		t.Fatalf("the second chart asked Yahoo: %v", asked)
	}
	sameBars(t, "the second chart", second.Candles, first.Candles)
	if !second.Reached {
		t.Error("the second chart doesn't say that its first bar is AAPL's first")
	}
	resetState()
	setHandler(net.handle(t))
	page := aaplChart(t, context.Background(), "1D", 3000)
	if asked := requestsTo("query1.finance.yahoo.com"); len(asked) != 0 {
		t.Fatalf("a chart of 3,000 bars asked Yahoo with its days kept: %v", asked)
	}
	sameBars(t, "a chart of 3,000 bars", page.Candles, first.Candles[len(first.Candles)-3000:])
}

// A split after Yahoo's days were kept shows at the join, where Nasdaq's first days are Yahoo's too: the kept
// days are fetched again. Days that still differ from Nasdaq's aren't joined.
func TestASplitSinceTheDaysWereKeptFetchesThemAgain(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	setHandler(net.handle(t))
	withBarStore(t, nil)
	aaplChart(t, context.Background(), "1D", series.MaxBars)
	FlushStore()
	// A 2-for-1 split: both sources halve their past.
	net.nqScale.Store(0.5)
	net.yScale.Store(0.5)
	resetState()
	setHandler(net.handle(t))
	ch := aaplChart(t, context.Background(), "1D", series.MaxBars)
	FlushStore()
	joinedWell(t, ch.Candles)
	if b, ok := barAt(ch.Candles, onDay("2016-12-16")); !ok || b.Close != 28.99250030517578/2 {
		t.Errorf("16 Dec 2016 after the split is %+v (%v), want Yahoo's halved close", b, ok)
	}
	if ch.Candles[0].Time != aaplFirst {
		t.Errorf("the chart starts at %d after the split", ch.Candles[0].Time)
	}
	// Yahoo's days unlike Nasdaq's, with none kept: the chart is Nasdaq's ten years.
	SetStore(nil)
	net.yScale.Store(1.0)
	resetState()
	setHandler(net.handle(t))
	ch = aaplChart(t, context.Background(), "1D", series.MaxBars)
	if len(ch.Candles) != 2512 || ch.Candles[0].Time != nqFirstDay || ch.Reached {
		t.Errorf("with Yahoo's days unlike Nasdaq's the chart has %d bars from %d, reached %v; want Nasdaq's 2,512", len(ch.Candles), ch.Candles[0].Time, ch.Reached)
	}
}

// Days that don't join Nasdaq's even afresh are remembered: the next chart asks Yahoo nothing, and what the
// store keeps of the symbol stays. A split's refetch forgets the symbol's daily bars at Yahoo and no other
// interval.
func TestAJoinThatKeepsFailingIsNotAskedAgain(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	setHandler(net.handle(t))
	st := withBarStore(t, nil)
	aaplChart(t, context.Background(), "1D", series.MaxBars)
	FlushStore()
	// An hour's bars of the symbol at Yahoo, as if kept: a refetch of the days must leave them.
	hourKey := barstore.Key{Source: "yahoo", Symbol: "AAPL", Interval: "1h"}
	f, _ := st.Read(hourKey, 0, 1)
	hours := []series.Candle{{Time: onDay("2020-01-02") + 14*3600, Open: 1, High: 1, Low: 1, Close: 1, Volume: 1}}
	if err := st.Keep(hourKey, barstore.Answer{Ticket: f.Ticket, From: hours[0].Time, To: hours[0].Time + 7200, Bars: hours, Newest: hours[0].Time + 3600}); err != nil {
		t.Fatal(err)
	}
	dayKey := barstore.Key{Source: "yahoo", Symbol: "AAPL", Interval: "1D"}
	kept := len(stored(t, st, dayKey).Bars)

	// Yahoo's days unlike Nasdaq's, kept and afresh: one fresh request, then none.
	net.nqScale.Store(0.5)
	resetState()
	setHandler(net.handle(t))
	if ch := aaplChart(t, context.Background(), "1D", series.MaxBars); len(ch.Candles) != 2512 || ch.Short {
		t.Fatalf("with days that don't join: %d bars, short %v; want Nasdaq's 2,512", len(ch.Candles), ch.Short)
	}
	if asked := requestsTo("query1.finance.yahoo.com"); len(asked) != 1 {
		t.Fatalf("Yahoo asked %d times, want once afresh: %v", len(asked), asked)
	}
	FlushStore()
	if n := len(stored(t, st, dayKey).Bars); n != kept {
		t.Errorf("the store has %d of Yahoo's days, had %d: a join that fails mustn't wipe them", n, kept)
	}
	resetCalls()
	httpx.Shared = httpx.NewCache(400) // the request cache, not what the process remembers
	aaplChart(t, context.Background(), "1D", series.MaxBars)
	if asked := requestsTo("query1.finance.yahoo.com"); len(asked) != 0 {
		t.Fatalf("a symbol whose days didn't join was asked again: %v", asked)
	}

	// A split: Yahoo's fresh days join, the kept ones go, and only the daily ones.
	net.yScale.Store(0.5)
	resetState()
	setHandler(net.handle(t))
	ch := aaplChart(t, context.Background(), "1D", series.MaxBars)
	FlushStore()
	if b, ok := barAt(ch.Candles, onDay("2016-12-16")); !ok || b.Close != 28.99250030517578/2 {
		t.Errorf("after the split 16 Dec 2016 is %+v (%v), want Yahoo's halved close", b, ok)
	}
	if got := stored(t, st, hourKey).Bars; len(got) != 1 {
		t.Errorf("the refetch of Yahoo's days took its hours too: %d kept", len(got))
	}
}

// Days wanted while Yahoo fails: the chart is Nasdaq's ten years, says it is short of older bars, and the next
// chart asks again.
func TestOlderDaysThatFailAreAskedAgain(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	var down atomic.Bool
	down.Store(true)
	h := net.handle(t)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if down.Load() && r.URL.Host == "query1.finance.yahoo.com" {
			return status(r, 503, "down"), nil
		}
		return h(r)
	})
	ch := aaplChart(t, context.Background(), "1D", 3000)
	if len(ch.Candles) != 2512 || !ch.Short || ch.Reached || len(ch.Notes) == 0 {
		t.Fatalf("with Yahoo down: %d bars, short %v, reached %v, notes %v", len(ch.Candles), ch.Short, ch.Reached, ch.Notes)
	}
	down.Store(false)
	ch = aaplChart(t, context.Background(), "1D", 3000)
	if len(ch.Candles) != 3000 || ch.Short {
		t.Fatalf("with Yahoo back: %d bars, short %v", len(ch.Candles), ch.Short)
	}
}

// The join needs a day both have: Yahoo's days that have none of Nasdaq's first days aren't taken.
func TestAJoinNeedsADayBothHave(t *testing.T) {
	first := []series.Candle{{Time: nqFirstDay, Open: 28.95, High: 29.345, Low: 28.9375, Close: 29.16}}
	got := olderDays{bars: []series.Candle{
		{Time: nqFirstDay - 3*86400, Open: 29, High: 29, Low: 29, Close: 29},
		{Time: nqFirstDay + 86400, Open: 29.2, High: 29.4, Low: 29.1, Close: 29.2}, // not one of first's
	}}
	if _, ok := joinsAt(got, first); ok {
		t.Error("days without one of Nasdaq's joined")
	}
	got.bars[1].Time = nqFirstDay
	got.bars[1].Open, got.bars[1].Close = 28.95, 29.16
	if before, ok := joinsAt(got, first); !ok || len(before) != 1 || cap(before) != 1 {
		t.Errorf("the days with Nasdaq's first: %v, %v (cap %d)", before, ok, cap(before))
	}
}

// Yahoo refusing the days with a 4xx other than a 429 (it hasn't them) is the mismatch's path, not a short
// load's: the chart is limited, nothing is asked again for olderMismatchFor, and after that it is.
func TestOlderDaysYahooHasntAreNotAskedAgainSoon(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	h := net.handle(t)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "query1.finance.yahoo.com" {
			return status(r, 404, `{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found, symbol may be delisted"}}}`), nil
		}
		return h(r)
	})
	ch := aaplChart(t, context.Background(), "1D", 3000)
	if len(ch.Candles) != 2512 || ch.Short || !ch.Limited {
		t.Fatalf("after Yahoo's 404: %d bars, short %v, limited %v; want Nasdaq's 2,512, limited", len(ch.Candles), ch.Short, ch.Limited)
	}
	resetCalls()
	if ch := aaplChart(t, context.Background(), "1D", 3000); !ch.Limited {
		t.Error("the second chart doesn't say it is limited")
	}
	if asked := requestsTo("query1.finance.yahoo.com"); len(asked) != 0 {
		t.Fatalf("Yahoo was asked again within the hours: %v", asked)
	}
	// Past olderMismatchFor it is asked again.
	olderMismatch.Store("AAPL", time.Now().Add(-olderMismatchFor-time.Minute))
	setHandler(h)
	if ch := aaplChart(t, context.Background(), "1D", 3000); len(ch.Candles) != 3000 || ch.Limited {
		t.Fatalf("past the hours: %d bars, limited %v", len(ch.Candles), ch.Limited)
	}
}

// A chart short of older days isn't served from the request cache: the next one asks again.
func TestAShortChartIsNotCached(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	var down atomic.Bool
	down.Store(true)
	h := net.handle(t)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if down.Load() && r.URL.Host == "query1.finance.yahoo.com" {
			return status(r, 503, "down"), nil
		}
		return h(r)
	})
	ch, err := GetCandles(context.Background(), "US:AAPL", "1D", 3000)
	if err != nil || !ch.Short {
		t.Fatalf("short %v, %v", ch.Short, err)
	}
	down.Store(false)
	ch, err = GetCandles(context.Background(), "US:AAPL", "1D", 3000)
	if err != nil || ch.Short || len(ch.Candles) != 3000 {
		t.Fatalf("the second chart: %d bars, short %v, %v; want 3,000 from Yahoo back", len(ch.Candles), ch.Short, err)
	}
}

// A refusal of Yahoo's whole service (401, 403) isn't Yahoo saying it hasn't the symbol: the chart is short,
// to be asked again, not limited. Yahoo's 404 and its 400 with no data are.
func TestOnlyYahoosNoDataIsLimited(t *testing.T) {
	for _, c := range []struct {
		code    int
		body    string
		limited bool
	}{
		{401, "Unauthorized", false},
		{403, "Forbidden", false},
		{429, "Too Many Requests", false},
		{404, `{"chart":{"error":{"description":"No data found, symbol may be delisted"}}}`, true},
		{400, `{"chart":{"error":{"description":"No data found for this date range"}}}`, true},
		{400, `{"chart":{"error":{"description":"Invalid input"}}}`, false},
	} {
		resetState()
		net := newOlderNet(t)
		h := net.handle(t)
		setHandler(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "query1.finance.yahoo.com" {
				return status(r, c.code, c.body), nil
			}
			return h(r)
		})
		ch := aaplChart(t, context.Background(), "1D", 3000)
		if ch.Limited != c.limited || ch.Short == c.limited || len(ch.Candles) != 2512 {
			t.Errorf("%d %s: limited %v, short %v, %d bars", c.code, c.body, ch.Limited, ch.Short, len(ch.Candles))
		}
	}
	yahooDownUntil.Store(0)
}

// Yahoo's fresh answer has no day before Nasdaq's first: nothing to join and nothing limited, and when its
// window reached the first trade Nasdaq's first day is the symbol's.
func TestNoDaysBeforeNasdaqsIsNotLimited(t *testing.T) {
	resetState()
	net := newOlderNet(t)
	h := net.handle(t)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "query1.finance.yahoo.com" {
			return h(r)
		}
		// Yahoo's days start with Nasdaq's first, as for a stock listed then.
		q := r.URL.Query()
		q.Set("period1", strconv.FormatInt(nqFirstDay, 10))
		r2 := r.Clone(r.Context())
		r2.URL.RawQuery = q.Encode()
		res := net.yahooWindow(t, r2)
		var j map[string]any
		json.NewDecoder(res.Body).Decode(&j)
		j["chart"].(map[string]any)["result"].([]any)[0].(map[string]any)["meta"].(map[string]any)["firstTradeDate"] = nqFirstDay + 14*3600
		return jsonResp(r, 200, j), nil
	})
	ch := aaplChart(t, context.Background(), "1D", 3000)
	if len(ch.Candles) != 2512 || ch.Limited || ch.Short || !ch.Reached {
		t.Fatalf("%d bars, limited %v, short %v, reached %v; want Nasdaq's 2,512, reached", len(ch.Candles), ch.Limited, ch.Short, ch.Reached)
	}
}
