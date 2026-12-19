package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/barstore"
	"tradecraft/internal/series"
)

// What each source's answer says to the store (the plan's table): leaving a cut out claims that there are
// no bars where there may be some.

// answersOf is what fn's source told the store.
func answersOf(t *testing.T, fn func(ctx context.Context) error) []rawAnswer {
	t.Helper()
	ctx, tp := tapped(context.Background())
	ctx, _ = trackDepth(ctx)
	if err := fn(ctx); err != nil {
		t.Fatal(err)
	}
	return tp.take()
}

func TestWhatEachSourceCuts(t *testing.T) {
	freshBinance(t)
	feedKeysFile(t, "oanda")
	now := time.Now().Unix()
	young := marketBorn("YOUNG", hour) // 700 hours ago
	type want struct {
		noStart, noEnd, cutOld, cutNew, begin bool
		bars                                  bool
	}
	cases := []struct {
		name string
		ask  func(ctx context.Context) error
		want want
	}{
		{"Binance, a full page", func(ctx context.Context) error {
			_, err := binanceCandles(ctx, "BTCUSDT", "1h", 300, false, 0)
			return err
		}, want{noStart: true, noEnd: true, cutOld: true, bars: true}},
		{"Binance, a short page", func(ctx context.Context) error {
			_, err := binanceCandles(ctx, "YOUNGUSDT", "1h", 1500, false, 0)
			return err
		}, want{noStart: true, noEnd: true, begin: true, bars: true}},
		{"Binance, an empty page", func(ctx context.Context) error {
			_, err := binanceCandles(ctx, "YOUNGUSDT", "1h", 300, false, young-10*hour)
			return err
		}, want{noStart: true}},
		{"Binance futures, a full page before a time", func(ctx context.Context) error {
			_, err := binanceCandles(ctx, "BTCUSDT", "1D", 300, true, now-100*day)
			return err
		}, want{noStart: true, cutOld: true, bars: true}},
		{"Bybit, a full page", func(ctx context.Context) error {
			_, err := bybitCandles(ctx, "BTCUSDT", "1h", 300, 0)
			return err
		}, want{noStart: true, noEnd: true, cutOld: true, bars: true}},
		{"Bybit, a short page", func(ctx context.Context) error {
			_, err := bybitCandles(ctx, "YOUNGUSDT", "1h", 1500, 0)
			return err
		}, want{noStart: true, noEnd: true, begin: true, bars: true}},
		{"Bybit, an empty page", func(ctx context.Context) error {
			_, err := bybitCandles(ctx, "YOUNGUSDT", "1h", 300, young-10*hour)
			return err
		}, want{noStart: true}},
		// Coinbase's windows hold all bars there are in them.
		{"Coinbase, full windows", func(ctx context.Context) error {
			_, err := coinbaseCandles(ctx, "BTC-USD", "1h", 1000, 0)
			return err
		}, want{cutOld: true, bars: true}},
		{"Coinbase, a short answer", func(ctx context.Context) error {
			_, err := coinbaseCandles(ctx, "YOUNG-USD", "1h", 1500, 0)
			return err
		}, want{cutOld: true, bars: true}},
		{"Coinbase, empty windows", func(ctx context.Context) error {
			_, err := coinbaseCandles(ctx, "YOUNG-USD", "1h", 300, young-1000*hour)
			return err
		}, want{cutOld: true}},
		{"OANDA, a full answer", func(ctx context.Context) error {
			_, err := oandaCandles(ctx, "EUR_USD", "1h", 300, 0)
			return err
		}, want{noStart: true, noEnd: true, cutOld: true, bars: true}},
		{"OANDA, a short answer", func(ctx context.Context) error {
			_, err := oandaCandles(ctx, "YOUNG_USD", "1h", 1500, 0)
			return err
		}, want{noStart: true, noEnd: true, begin: true, bars: true}},
		{"OANDA, an empty answer", func(ctx context.Context) error {
			_, err := oandaCandles(ctx, "YOUNG_USD", "1h", 300, young-10*hour)
			return err
		}, want{noStart: true}},
		{"Yahoo, range=", func(ctx context.Context) error {
			_, err := yahooCandles(ctx, "AAPL", "1D", 300, false, 0)
			return err
		}, want{noStart: true, noEnd: true, cutOld: true, bars: true}},
		{"Yahoo, a window", func(ctx context.Context) error {
			_, err := yahooCandles(ctx, "AAPL", "1D", 300, false, now-1000*day)
			return err
		}, want{bars: true}},
		{"Yahoo, a window from the first trade", func(ctx context.Context) error {
			_, err := yahooCandles(ctx, "YOUNG", "1D", 1500, false, now)
			return err
		}, want{bars: true, begin: true}},
	}
	for _, c := range cases {
		resetState()
		setHandler(fakeMarket)
		got := answersOf(t, c.ask)
		if len(got) != 1 {
			t.Fatalf("%s: %d answers", c.name, len(got))
		}
		x := got[0]
		have := want{x.noStart, x.noEnd, x.cutOld, x.cutNew, x.hasBegin, len(x.bars) > 0}
		if have != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, have, c.want)
		}
		if !x.noStart && x.from == 0 || !x.noEnd && x.to == 0 {
			t.Errorf("%s: asked from %d to %d", c.name, x.from, x.to)
		}
		if x.hasBegin && (len(x.bars) == 0 || x.begins != x.bars[0].Time) {
			t.Errorf("%s: begins at %d, the first bar is another", c.name, x.begins)
		}
	}
	// Yahoo's minutes aren't kept, so nothing of them is told to the store.
	resetState()
	setHandler(fakeMarket)
	if got := answersOf(t, func(ctx context.Context) error {
		_, err := yahooCandles(ctx, "AAPL", "5m", 300, false, 0)
		return err
	}); len(got) != 0 {
		t.Errorf("Yahoo's 5m bars were told to the store: %+v", got[0])
	}
}

// editJSON is h's answers changed by edit.
func editJSON(t *testing.T, h func(*http.Request) (*http.Response, error), edit func(r *http.Request, v any) any) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		res, err := h(r)
		if err != nil || res.StatusCode != 200 {
			return res, err
		}
		var v any
		b, _ := io.ReadAll(res.Body)
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		return jsonResp(r, 200, edit(r, v)), nil
	}
}

func TestARowWithoutAPriceStaysAHole(t *testing.T) {
	feedKeysFile(t, "oanda")
	for _, c := range []struct {
		symbol string
		k      barstore.Key
		tf     string
		step   int64
		edit   func(r *http.Request, v any) any
	}{
		{"US:AAPL", barstore.Key{Source: "yahoo", Symbol: "AAPL", Interval: "1D"}, "1D", day, func(r *http.Request, v any) any {
			res := v.(map[string]any)["chart"].(map[string]any)["result"].([]any)[0].(map[string]any)
			q := res["indicators"].(map[string]any)["quote"].([]any)[0].(map[string]any)
			n := len(q["close"].([]any))
			q["close"].([]any)[n-20] = nil // a day without a close
			q["high"].([]any)[n-30] = nil  // one without a high, which comes as 0
			return v
		}},
		{"OANDA:EUR_USD", barstore.Key{Source: "oanda", Symbol: "EUR_USD", Interval: "1h"}, "1h", hour, func(r *http.Request, v any) any {
			cs := v.(map[string]any)["candles"].([]any)
			if n := len(cs); n > 20 {
				delete(cs[n-20].(map[string]any), "mid")
				delete(cs[n-30].(map[string]any), "mid")
			}
			return v
		}},
	} {
		resetState()
		st := withBarStore(t, nil)
		setHandler(editJSON(t, fakeMarket, c.edit))
		s, err := Resolve(t.Context(), c.symbol)
		if err != nil {
			t.Fatal(err)
		}
		ch := chartOf(t, s, c.tf, 300, 0)
		FlushStore()
		f := stored(t, st, c.k)
		if len(f.Bars) == 0 {
			t.Fatalf("%s: nothing stored", c.symbol)
		}
		// The rows are the 20th and the 30th from the end of what the source sent, the forming bar among them.
		last := ch.Candles[len(ch.Candles)-1].Time
		var gone []int64
		for _, h := range f.Holes {
			if h[1] <= last && h[1]-h[0] < 5*c.step {
				gone = append(gone, h[0])
			}
		}
		if len(gone) != 2 {
			t.Fatalf("%s: the holes among the stored bars are %v, want the two rows without a price", c.symbol, f.Holes)
		}
		for _, at := range gone {
			if slices.ContainsFunc(f.Bars, func(b series.Candle) bool { return b.Time == at }) {
				t.Fatalf("%s: a bar is stored at %d, which came without a price", c.symbol, at)
			}
		}
		SetStore(nil)
	}
}

// A source's floor, or how far back it keeps bars, isn't where the symbol begins.
func TestALimitOfDepthIsNoBegin(t *testing.T) {
	feedKeysFile(t, "oanda")
	resetState()
	// OANDA's history starts in 2005 for every instrument: an answer that is short there says nothing.
	setHandler(func(r *http.Request) (*http.Response, error) {
		var rows []map[string]any
		for at := int64(oandaFloor); at < oandaFloor+50*day; at += day {
			rows = append(rows, map[string]any{"time": time.Unix(at, 0).UTC().Format(time.RFC3339), "volume": 1,
				"mid": map[string]string{"o": "1", "h": "1", "l": "1", "c": "1"}})
		}
		return jsonResp(r, 200, map[string]any{"candles": rows}), nil
	})
	got := answersOf(t, func(ctx context.Context) error {
		_, err := oandaCandles(ctx, "EUR_USD", "1D", 300, oandaFloor+50*day)
		return err
	})
	if len(got) != 1 || got[0].hasBegin || got[0].cutOld {
		t.Fatalf("OANDA at its floor: %+v", got)
	}
	// Yahoo's "Data doesn't exist" for a window is no begin either, and isn't told at all.
	resetState()
	setHandler(fakeMarket)
	got = answersOf(t, func(ctx context.Context) error {
		_, err := yahooCandles(ctx, "YOUNG", "1D", 300, false, marketBorn("YOUNG", day)-10*day)
		return err
	})
	if len(got) != 0 {
		t.Fatalf("Yahoo's empty window was told to the store: %+v", got)
	}
	// Yahoo's minutes, which it keeps for 30 days, aren't kept: a chart of them never reads the store.
	st := withBarStore(t, nil)
	chartOf(t, sym("YAHOO", "^GSPC"), "1m", 300, 0)
	FlushStore()
	if f := stored(t, st, barstore.Key{Source: "yahoo", Symbol: "^GSPC", Interval: "1m"}); len(f.Bars) != 0 {
		t.Fatal("Yahoo's minutes were kept")
	}
}

// A market stamped at its local midnight keeps its days' dates whatever the season of the answer.
func TestYahoosDaysKeepTheirDates(t *testing.T) {
	for _, zone := range []string{"Europe/London", "Australia/Sydney"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Skip(err)
		}
		var stamps []int64
		var dates []int64
		for d := time.Date(2025, 1, 6, 0, 0, 0, 0, loc); d.Year() == 2025; d = d.AddDate(0, 0, 1) {
			if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
				continue
			}
			stamps = append(stamps, d.Unix())
			dates = append(dates, time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC).Unix())
		}
		var kept [][]int64
		for _, season := range []time.Time{time.Date(2025, 7, 1, 12, 0, 0, 0, loc), time.Date(2025, 12, 1, 12, 0, 0, 0, loc)} {
			_, off := season.Zone()
			resetState()
			st := withBarStore(t, nil)
			setHandler(func(r *http.Request) (*http.Response, error) {
				px := make([]float64, len(stamps))
				for i := range px {
					px[i] = 1 + float64(i)
				}
				quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": px}
				res := map[string]any{"meta": map[string]any{"gmtoffset": off, "exchangeTimezoneName": zone}, "timestamp": stamps,
					"indicators": map[string]any{"quote": []any{quote}}}
				return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}}}), nil
			})
			end := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
			if _, err := loadCandles(t.Context(), sym("YAHOO", "TEST.L"), "1D", 200, end); err != nil {
				t.Fatal(err)
			}
			FlushStore()
			var at []int64
			for _, b := range stored(t, st, barstore.Key{Source: "yahoo", Symbol: "TEST.L", Interval: "1D"}).Bars {
				at = append(at, b.Time)
			}
			kept = append(kept, at)
			SetStore(nil)
		}
		if len(kept[0]) == 0 || !slices.Equal(kept[0], kept[1]) {
			t.Fatalf("%s: a summer answer kept %d days, a winter one %d, not the same", zone, len(kept[0]), len(kept[1]))
		}
		for _, d := range kept[0] {
			if !slices.Contains(dates, d) {
				t.Fatalf("%s: a day kept at %s, which isn't one of the market's dates", zone, time.Unix(d, 0).UTC())
			}
		}
	}
}

// A page of Yahoo's days before a time within a day says nothing of that day when the day's bar didn't come:
// it opens before the time or after it, as the market's zone has it. A day's bar that came is the whole day.
func TestYahoosWindowEndsAtMidnight(t *testing.T) {
	resetState()
	setHandler(fakeMarket) // its days are stamped at midnight, UTC
	end := time.Date(2024, 3, 6, 12, 0, 0, 0, time.UTC).Unix()
	got := answersOf(t, func(ctx context.Context) error {
		_, err := yahooCandles(ctx, "AAPL", "1D", 300, false, end)
		return err
	})
	if len(got) != 1 || got[0].to != time.Date(2024, 3, 7, 0, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("with 6 Mar's bar the window was told to end at %d", got[0].to)
	}
	// AAPL's days as Yahoo stamps them, at the open in New York: 19 Dec 2016's bar opens after 12:00 UTC.
	resetState()
	setHandler(newOlderNet(t).handle(t))
	end = time.Date(2016, 12, 19, 12, 0, 0, 0, time.UTC).Unix()
	got = answersOf(t, func(ctx context.Context) error {
		_, err := yahooCandles(ctx, "AAPL", "1D", 300, false, end)
		return err
	})
	if len(got) != 1 || got[0].to != time.Date(2016, 12, 19, 0, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("without 19 Dec's bar the window was told to end at %d", got[0].to)
	}
}

// Of two rows of one day, one without a price, the priced one is kept.
func TestYahoosPricedRowOfADayIsKept(t *testing.T) {
	resetState()
	day0 := time.Date(2024, 3, 4, 14, 30, 0, 0, time.UTC).Unix()
	setHandler(func(r *http.Request) (*http.Response, error) {
		ts := []int64{day0, day0 + 86400, day0 + 86400 + 60, day0 + 2*86400}
		px := []any{1.0, 2.0, nil, 3.0}
		quote := map[string]any{"open": px, "high": px, "low": px, "close": px, "volume": []any{1, 1, 1, 1}}
		res := map[string]any{"meta": map[string]any{"gmtoffset": 0}, "timestamp": ts, "indicators": map[string]any{"quote": []any{quote}}}
		return jsonResp(r, 200, map[string]any{"chart": map[string]any{"result": []any{res}}}), nil
	})
	got := answersOf(t, func(ctx context.Context) error {
		_, err := yahooCandles(ctx, "AAPL", "1D", 300, false, day0+10*86400)
		return err
	})
	if len(got) != 1 || len(got[0].bars) != 3 {
		t.Fatalf("%d bars kept of three priced days", len(got[0].bars))
	}
}

// TestYahooBeginsWhicheverDayYoungWasBorn: YOUNG's first day falls on each day of the week in turn (a
// weekend one moves to the Monday, as Yahoo's firstTradeDate is a trading day), and Yahoo's window from it
// tells the store where the symbol begins every time, whatever today is.
func TestYahooBeginsWhicheverDayYoungWasBorn(t *testing.T) {
	defer func(a int64) { youngAge = a }(youngAge)
	for age := int64(700); age < 707; age++ {
		youngAge = age
		resetState()
		setHandler(fakeMarket)
		got := answersOf(t, func(ctx context.Context) error {
			_, err := yahooCandles(ctx, "YOUNG", "1D", 1500, false, time.Now().Unix())
			return err
		})
		born := stockBorn("YOUNG", day)
		if len(got) != 1 || !got[0].hasBegin || got[0].begins != born {
			t.Errorf("YOUNG first traded %s: %d answers, %+v; want it to begin at %d",
				time.Unix(marketBorn("YOUNG", day), 0).UTC().Format("Mon 2006-01-02"), len(got), got, born)
		}
	}
}
