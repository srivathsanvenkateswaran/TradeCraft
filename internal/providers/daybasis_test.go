package providers

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// A Binance pair's change is from the close before today's daily bar, as tradingview.com's change of
// BINANCE:BTCUSDT is (close − close[1]), and not Binance's rolling 24 hours. The first request of the day has
// the price at once and no change, and asks for the close in the background; the next has the change. The
// close comes from Binance's own klines.
func TestABinanceQuoteChangesFromYesterdaysClose(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	now := time.Now()
	quoteNow = func() time.Time { return now }
	defer func() { quoteNow = time.Now }()
	today := now.UTC().Truncate(24 * time.Hour).UnixMilli()
	yesterday := today - 86400000
	var klines []string
	setHandler(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Host == "api.binance.com" && r.URL.Path == "/api/v3/ticker/24hr":
			return jsonResp(r, 200, []map[string]string{{"symbol": "BTCUSDT", "lastPrice": "45870.41", "priceChangePercent": "-1.229", "quoteVolume": "10"}}), nil
		case r.URL.Host == "api.binance.com" && r.URL.Path == "/api/v3/klines":
			klines = append(klines, r.URL.RawQuery)
			body := fmt.Sprintf(`[[%d,"47076.65","47442.16","45738.00","46442.97","15087.4",%d,"0",1,"0","0","0"],[%d,"46442.96","46472.66","45391.25","45870.41","5383.0",%d,"0",1,"0","0","0"]]`,
				yesterday, today-1, today, today+86400000-1)
			return status(r, 200, body), nil
		}
		return status(r, 404, `{}`), nil
	})
	first := GetQuotes(context.Background(), []string{"BINANCE:BTCUSDT"})["BINANCE:BTCUSDT"]
	if first.Price != 45870.41 || !math.IsNaN(first.ChangePct) || first.PrevClose != 0 {
		t.Errorf("the first quote is %+v, want the price and no change yet", first)
	}
	deadline := time.Now().Add(5 * time.Second)
	for dayCloses.Busy() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	got := GetQuotes(context.Background(), []string{"BINANCE:BTCUSDT"})["BINANCE:BTCUSDT"]
	want := (45870.41 - 46442.97) / 46442.97 * 100
	if math.Abs(got.ChangePct-want) > 1e-9 || got.Price != 45870.41 || got.PrevClose != 46442.97 {
		t.Errorf("the quote is %+v, want 45870.41 %v%% from yesterday's close 46,442.97", got, want)
	}
	if len(klines) != 1 || !strings.Contains(klines[0], "symbol=BTCUSDT") || !strings.Contains(klines[0], "interval=1d") {
		t.Errorf("the klines asked for: %q", klines)
	}
}

// Only Binance's own answer is a Binance pair's close: Binance.US, another exchange that the Binance link
// falls back to, is refused, and so is a stand-in of the chain (Coinbase's -USD pair).
func TestAClosesSourceIsTheSymbolsOwn(t *testing.T) {
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.binance.us" && r.URL.Path == "/api/v3/klines" {
			return status(r, 200, `[[0,"1","1","1","1","1",0,"0",1,"0","0","0"]]`), nil
		}
		return status(r, 500, `{}`), nil
	})
	if _, err := BinanceDailyBars(context.Background(), "BINANCE:BTCUSDT", "1D", 3); err == nil {
		t.Error("Binance.US's bars were taken for Binance's")
	}
	d := &DayCloses{Load: func(context.Context, string, string, int) (series.Chart, error) {
		return series.Chart{Provider: "Coinbase", Freshness: series.Freshness{Kind: series.StandIn},
			Candles: []series.Candle{{Time: 86400 * 2, Close: 46402.85}, {Time: 86400 * 3, Close: 45800}}}, nil
	}}
	if p := d.Fetch(t.Context(), "BINANCE:BTCUSDT", time.Unix(86400*3+100, 0)); !math.IsNaN(p) {
		t.Errorf("a stand-in's close %v was taken", p)
	}
}

// The closes are asked of Binance's main host first, and then its mirror, whichever host Binance's other
// requests start at: after a moment when only Binance.US answered them, the closes still come from Binance,
// and the host the other requests start at stays as it was.
func TestTheClosesAskBinanceItself(t *testing.T) {
	resetState()
	binanceHostIdx.Store(int32(len(binanceHosts) - 1)) // Binance.US answered last
	binanceKnownGood.Store(true)
	var asked []string
	mainDown := false
	setHandler(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.Host)
		switch {
		case r.URL.Path != "/api/v3/klines":
		case r.URL.Host == "api.binance.com" && !mainDown, r.URL.Host == "data-api.binance.vision":
			return status(r, 200, `[[0,"1","1","1","46442.97","1",0,"0",1,"0","0","0"],[86400000,"1","1","1","45870.41","1",0,"0",1,"0","0","0"]]`), nil
		case r.URL.Host == "api.binance.us":
			return status(r, 200, `[[0,"1","1","1","1","1",0,"0",1,"0","0","0"],[86400000,"1","1","1","1","1",0,"0",1,"0","0","0"]]`), nil
		}
		return status(r, 500, `{}`), nil
	})
	ch, err := BinanceDailyBars(context.Background(), "BINANCE:BTCUSDT", "1D", 3)
	if err != nil || len(ch.Candles) != 2 || ch.Candles[0].Close != 46442.97 {
		t.Fatalf("the bars are %+v, %v; want Binance's own", ch, err)
	}
	if len(asked) != 1 || asked[0] != "api.binance.com" {
		t.Errorf("asked %q, want Binance's main host alone", asked)
	}
	asked, mainDown = nil, true
	if ch, err := BinanceDailyBars(context.Background(), "BINANCE:BTCUSDT", "1D", 3); err != nil || ch.Candles[0].Close != 46442.97 {
		t.Errorf("with the main host down the bars are %+v, %v; want the mirror's", ch, err)
	}
	if len(asked) != 2 || asked[0] != "api.binance.com" || asked[1] != "data-api.binance.vision" {
		t.Errorf("asked %q, want the main host and then the mirror", asked)
	}
	if i := binanceHostIdx.Load(); !binanceUS(int(i)) || !binanceKnownGood.Load() {
		t.Errorf("the other requests now start at host %d", i)
	}
}

// A fetch given up (its caller went) isn't kept as a failure: the next caller asks again at once.
func TestAGivenUpFetchIsNotKept(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	d := &DayCloses{Load: func(context.Context, string, string, int) (series.Chart, error) {
		calls++
		cancel()
		return series.Chart{}, context.Canceled
	}}
	now := time.Unix(86400*3+100, 0)
	d.Fetch(ctx, "X", now)
	if _, ok := d.Cached("X", now); ok {
		t.Error("a given-up fetch was kept")
	}
}

// A source's net change gives the close the change is from when its rounded percent agrees.
func TestPrevCloseOf(t *testing.T) {
	for _, c := range []struct{ price, net, pct, want float64 }{
		{337.76, 4.20, 1.26, 333.56}, // 1.2591 %, rounded to 1.26
		{337.76, 0, 1.26, 0},         // "UNCH" or no net change, with a change
		{337.76, 4.22, 2.5, 0},       // disagrees: not the day's net change
		{100, 0, 0, 100},             // unchanged
		{337.76, -4.22, -1.23, 341.98},
	} {
		if got := prevCloseOf(c.price, c.net, c.pct); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("prevCloseOf(%v, %v, %v) = %v, want %v", c.price, c.net, c.pct, got, c.want)
		}
	}
}

// The close before today's: the last bar's when the source has none of today yet.
func TestTheCloseBeforeToday(t *testing.T) {
	day := int64(20000)
	bars := []series.Candle{{Time: (day - 1) * 86400, Close: 10}, {Time: day * 86400, Close: 11}}
	if p, prov := closeBefore(bars, day); p != 10 || prov {
		t.Errorf("with today's bar: %v (provisional %v), want 10", p, prov)
	}
	if p, prov := closeBefore(bars, day+1); p != 11 || !prov {
		t.Errorf("before the next day's bar: %v (provisional %v), want a provisional 11", p, prov)
	}
	if p, _ := closeBefore(bars[1:], day); !math.IsNaN(p) {
		t.Errorf("today's bar alone: %v, want none", p)
	}
}

// A close from bars that had none of today yet is asked for again dayCloseRetry later: yesterday's bar may
// still have been forming.
func TestAProvisionalCloseIsAskedAgain(t *testing.T) {
	now := time.Unix(86400*3+5, 0)
	closes := []float64{9, 10}
	calls := 0
	d := &DayCloses{Load: func(context.Context, string, string, int) (series.Chart, error) {
		bars := []series.Candle{{Time: 86400 * 2, Close: closes[min(calls, 1)]}}
		if calls > 0 {
			bars = append(bars, series.Candle{Time: 86400 * 3, Close: 10.5})
		}
		calls++
		return series.Chart{Candles: bars}, nil
	}}
	if p := d.Fetch(t.Context(), "X", now); p != 9 {
		t.Fatalf("the first close is %v", p)
	}
	if p, ok := d.Cached("X", now.Add(time.Second)); !ok || p != 9 {
		t.Errorf("at once: %v %v", p, ok)
	}
	if p := d.Fetch(t.Context(), "X", now.Add(dayCloseRetry)); p != 10 || calls != 2 {
		t.Errorf("after the wait: %v after %d calls, want 10 after 2", p, calls)
	}
	if p, ok := d.Cached("X", now.Add(time.Hour)); !ok || p != 10 {
		t.Errorf("the final close isn't kept: %v %v", p, ok)
	}
}

// Bars that fail leave the change unknown for dayCloseRetry, then they are asked for again; a close is kept
// for the UTC day.
func TestDayClosesRetryAndRoll(t *testing.T) {
	calls := 0
	fail := true
	d := &DayCloses{Load: func(context.Context, string, string, int) (series.Chart, error) {
		calls++
		if fail {
			return series.Chart{}, fmt.Errorf("down")
		}
		return series.Chart{Candles: []series.Candle{{Time: 86400 * 2, Close: 5}, {Time: 86400 * 3, Close: 6}}}, nil
	}}
	now := time.Unix(86400*3+100, 0)
	if p := d.Fetch(t.Context(), "X", now); !math.IsNaN(p) || calls != 1 {
		t.Fatalf("failed bars: %v after %d calls", p, calls)
	}
	if p := d.Fetch(t.Context(), "X", now.Add(time.Second)); !math.IsNaN(p) || calls != 1 {
		t.Errorf("asked again at once: %d calls", calls)
	}
	fail = false
	if p := d.Fetch(t.Context(), "X", now.Add(dayCloseRetry)); p != 5 || calls != 2 {
		t.Errorf("after the wait: %v, %d calls", p, calls)
	}
	if p, ok := d.Cached("X", now.Add(time.Hour)); !ok || p != 5 {
		t.Errorf("the same day: %v %v", p, ok)
	}
	if _, ok := d.Cached("X", now.Add(24*time.Hour)); ok {
		t.Error("the next day kept yesterday's close")
	}
}

// Nasdaq's watchlist quote has its change from the net change it sends, which is in cents, and not from the
// percent, which it rounds to 2 decimals: AAPL up 4.20 at 337.76 is 1.2591 %, sent as "1.26%".
func TestANasdaqQuoteHasItsClose(t *testing.T) {
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.nasdaq.com" && r.URL.Path == "/api/quote/watchlist" {
			return status(r, 200, `{"data":[{"symbol":"AAPL","lastSalePrice":"$337.76","netChange":"+4.20","percentageChange":"+1.26%","volume":"1,000"},`+
				`{"symbol":"MSFT","lastSalePrice":"$400.00","netChange":"UNCH","percentageChange":"0.50%","volume":"1"}]}`), nil
		}
		return status(r, 404, `{}`), nil
	})
	got, err := nasdaqLiveQuotes(context.Background(), []string{"AAPL", "MSFT"}, "stocks")
	if err != nil {
		t.Fatal(err)
	}
	if a := got["AAPL"]; a.Price != 337.76 || math.Abs(a.PrevClose-333.56) > 1e-9 || math.Abs(a.ChangePct-4.2/333.56*100) > 1e-9 {
		t.Errorf("AAPL is %+v, want a close of 333.56 and a change of 1.2591 %%", a)
	}
	if m := got["MSFT"]; m.PrevClose != 0 || m.ChangePct != 0.5 {
		t.Errorf("MSFT, whose net change doesn't say, is %+v, want its percent and no close", m)
	}
}
