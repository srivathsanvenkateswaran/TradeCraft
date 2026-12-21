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
// BINANCE:BTCUSDT is (close − close[1]), and not Binance's rolling 24 hours.
func TestABinanceQuoteChangesFromYesterdaysClose(t *testing.T) {
	resetState()
	writeFeeds(t, nil)
	today := time.Now().UTC().Truncate(24 * time.Hour).UnixMilli()
	yesterday := today - 86400000
	setHandler(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Host == "api.binance.com" && r.URL.Path == "/api/v3/ticker/24hr":
			return jsonResp(r, 200, []map[string]string{{"symbol": "BTCUSDT", "lastPrice": "45870.41", "priceChangePercent": "-1.229", "quoteVolume": "10"}}), nil
		case strings.Contains(r.URL.Path, "/klines"):
			body := fmt.Sprintf(`[[%d,"47076.65","47442.16","45738.00","46442.97","15087.4",%d,"0",1,"0","0","0"],[%d,"46442.96","46472.66","45391.25","45870.41","5383.0",%d,"0",1,"0","0","0"]]`,
				yesterday, today-1, today, today+86400000-1)
			return status(r, 200, body), nil
		}
		return status(r, 404, `{}`), nil
	})
	got := GetQuotes(context.Background(), []string{"BINANCE:BTCUSDT"})["BINANCE:BTCUSDT"]
	want := (45870.41 - 46442.97) / 46442.97 * 100
	if math.Abs(got.ChangePct-want) > 1e-9 || got.Price != 45870.41 {
		t.Errorf("the quote is %v %v%%, want 45870.41 %v%% (from yesterday's close 46,442.97)", got.Price, got.ChangePct, want)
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
