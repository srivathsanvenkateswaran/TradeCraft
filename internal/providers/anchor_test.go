package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

func utc(s string) int64 {
	t, err := time.Parse("2006-01-02T15:04", s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

// Yahoo's hourly bars of a US stock open at :30. TradingView's 2h, 3h and 4h bars of AAPL on 21 Dec 2026 began at
// 14:30 UTC (09:30 New York), not on the hour.
func TestStockBarsCountFromTheOpen(t *testing.T) {
	var hourly []series.Candle
	for _, h := range []string{"14:30", "15:30", "16:30", "17:30", "18:30", "19:30", "20:30"} {
		hourly = append(hourly, series.Candle{Time: utc("2026-12-18T" + h), Open: 1, High: 2, Low: 1, Close: 2, Volume: 1})
	}
	ctx := context.Background()
	for _, c := range []struct {
		tf   string
		want []string
	}{
		{"2h", []string{"14:30", "16:30", "18:30", "20:30"}},
		{"3h", []string{"14:30", "17:30", "20:30"}},
		{"4h", []string{"14:30", "18:30"}},
	} {
		ctx := context.WithValue(ctx, gridKey{}, gridFor("NASDAQ:AAPL", c.tf, false))
		got := finishFor(ctx, hourly, "1h", c.tf, 100)
		var times []string
		for _, b := range got {
			times = append(times, time.Unix(b.Time, 0).UTC().Format("15:04"))
		}
		if len(times) != len(c.want) {
			t.Fatalf("%s: bars at %v, want %v", c.tf, times, c.want)
		}
		for i := range times {
			if times[i] != c.want[i] {
				t.Fatalf("%s: bars at %v, want %v", c.tf, times, c.want)
			}
		}
	}
}

// A 45m chart counts from the open too (TradingView: 14:30, 15:15, 16:00 UTC), and in summer from 13:30.
func TestStockMinuteBarsCountFromTheOpen(t *testing.T) {
	for _, c := range []struct{ id, day, open string }{
		{"NASDAQ:AAPL", "2026-12-18", "14:30"},
		{"NASDAQ:AAPL", "2026-07-17", "13:30"},
		{"NSE:RELIANCE", "2026-12-18", "03:45"},
		{"YAHOO:RELIANCE.NS", "2026-12-18", "03:45"},
	} {
		g := gridFor(c.id, "45m", false)
		var bars []series.Candle
		for m := 0; m < 120; m++ {
			bars = append(bars, series.Candle{Time: utc(c.day+"T"+c.open) + int64(m)*60, Open: 1, High: 1, Low: 1, Close: 1})
		}
		got := series.ResampleAt(bars, series.MustParseTf("45m"), g)
		if got[0].Time != utc(c.day+"T"+c.open) || got[1].Time != got[0].Time+2700 {
			t.Fatalf("%s %s: first bars at %v %v, want from %s", c.id, c.day, got[0].Time, got[1].Time, c.open)
		}
	}
}

// Crypto and the exchanges nobody measured keep the epoch's grid.
func TestOtherSymbolsKeepTheEpochGrid(t *testing.T) {
	for _, id := range []string{"BINANCE:BTCUSDT", "FX:EURUSD", "YAHOO:EURUSD=X"} {
		if gridFor(id, "2h", false).Open != nil {
			t.Errorf("%s has an anchor", id)
		}
	}
	if g := gridFor("NASDAQ:AAPL", "1D", false); g.Open != nil || g.Trades != nil {
		t.Error("a daily chart has an anchor")
	}
}

// NSE's 4h bars of RELIANCE on tradingview.com opened at 03:45 and 07:45 UTC (09:15 and 13:15 Mumbai).
func TestNseBarsCountFromTheOpen(t *testing.T) {
	var hourly []series.Candle
	for _, h := range []string{"03:45", "04:45", "05:45", "06:45", "07:45", "08:45", "09:45"} {
		hourly = append(hourly, series.Candle{Time: utc("2026-12-18T" + h), Open: 1, High: 1, Low: 1, Close: 1})
	}
	ctx := context.WithValue(context.Background(), gridKey{}, gridFor("NSE:RELIANCE", "4h", false))
	got := finishFor(ctx, hourly, "1h", "4h", 100)
	if len(got) != 2 || got[0].Time != utc("2026-12-18T03:45") || got[1].Time != utc("2026-12-18T07:45") {
		t.Fatalf("4h bars %+v", got)
	}
}

// Yahoo's 15:15 Mumbai hourly bar ends at 10:45 UTC, after NSE's close: its last second still counts from the
// day's open, so the 2h and 4h bars built from those hours are not late (the replay and an indicator on a higher
// timeframe take a bar as closed when its time is up).
func TestNseHoursAreNotLate(t *testing.T) {
	var hourly []series.Candle
	for _, h := range []string{"03:45", "04:45", "05:45", "06:45", "07:45", "08:45", "09:45"} {
		hourly = append(hourly, series.Candle{Time: utc("2026-12-18T" + h), Open: 1, High: 1, Low: 1, Close: 1})
	}
	// Yahoo's hour of 13:15 Mumbai on the Muhurat day of 2025, whose session opens at 13:45.
	hourly = append([]series.Candle{{Time: utc("2025-10-21T07:45"), Open: 1, High: 1, Low: 1, Close: 1}}, hourly...)
	for _, tf := range []string{"2h", "3h", "4h"} {
		if late := series.LateAt(hourly, series.MustParseTf("1h"), series.MustParseTf(tf), gridFor("NSE:RELIANCE", tf, false)); late != 0 {
			t.Errorf("%s: late %d, want 0", tf, late)
		}
	}
}

// With extended hours on, TradingView counts AAPL's 2h bars from 04:00 New York (09:00 UTC on 18 Dec 2026: 09:00,
// 11:00, ... 23:00) and its 4h bars at 09:00, 13:00, 17:00 and 21:00.
func TestExtendedBarsCountFromThePreMarket(t *testing.T) {
	var hourly []series.Candle
	for h := 9; h < 25; h++ {
		hourly = append(hourly, series.Candle{Time: utc("2026-12-18T00:00") + int64(h)*3600, Open: 1, High: 1, Low: 1, Close: 1})
	}
	for _, c := range []struct {
		tf    string
		first []string
	}{{"2h", []string{"09:00", "11:00", "13:00"}}, {"4h", []string{"09:00", "13:00", "17:00", "21:00"}}} {
		got := series.ResampleAt(hourly, series.MustParseTf(c.tf), gridFor("NASDAQ:AAPL", c.tf, true))
		for i, w := range c.first {
			if at := time.Unix(got[i].Time, 0).UTC().Format("15:04"); at != w {
				t.Fatalf("%s: bar %d at %s, want %s", c.tf, i, at, w)
			}
		}
	}
}

// A spread of a US stock and a coin on 2h: the legs' bars are put on one grid, so they meet.
func TestSpreadOfAStockAndACoinHasBars(t *testing.T) {
	freshBinance(t)
	resetState()
	writeFeeds(t, nil)
	var stamps []int64
	for d := int64(0); d < 5; d++ {
		for h := int64(0); h < 7; h++ {
			stamps = append(stamps, extDay+d*86400+14*3600+1800+h*3600)
		}
	}
	yahoo, coin := yahooExtended(stamps), binanceKlines(extDay-30*86400, 3600)
	setHandler(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Host, "yahoo") {
			return yahoo(r)
		}
		return coin(r)
	})
	ch, err := LoadCandles(context.Background(), "US:AAPL/BINANCE:BTCUSDT", "2h", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Candles) == 0 {
		t.Fatal("no bars")
	}
}

func dayAt(s string) int64 {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

// TradingView counts a stock's N-day bars in sessions from the year's first: AAPL's 3D bars of 2026 open on 2 Jan
// (2, 5 and 6 Jan), 7 Jan and 12 Jan, and in December on 8 Dec, 11 Dec (11, 14, 15) and 16 Dec. 31 Dec 2025 is a
// bar of one session.
func TestStockDaysCountInSessions(t *testing.T) {
	var bars []series.Candle
	for d := dayAt("2025-11-01"); d < dayAt("2027-01-01"); d += 86400 {
		if sessions.For("NASDAQ:AAPL").TradesOn(d) {
			bars = append(bars, series.Candle{Time: d, Open: 1, High: 1, Low: 1, Close: 1})
		}
	}
	got := series.ResampleAt(bars, series.MustParseTf("3D"), gridFor("NASDAQ:AAPL", "3D", false))
	has := map[string]bool{}
	for _, b := range got {
		has[time.Unix(b.Time, 0).UTC().Format(time.DateOnly)] = true
	}
	for _, s := range []string{"2025-12-31", "2026-01-02", "2026-01-07", "2026-01-12", "2026-12-08", "2026-12-11", "2026-12-16"} {
		if !has[s] {
			t.Errorf("no 3D bar opens on %s", s)
		}
	}
	for _, s := range []string{"2026-01-05", "2026-12-14", "2026-12-12"} {
		if has[s] {
			t.Errorf("a 3D bar opens on %s", s)
		}
	}
	// A load that starts within a bar (9 Dec, the second session of the bar of 8 Dec) stamps it as a load from
	// before: at 8 Dec.
	var tail []series.Candle
	for _, b := range bars {
		if b.Time >= dayAt("2026-12-09") {
			tail = append(tail, b)
		}
	}
	part := series.ResampleAt(tail, series.MustParseTf("3D"), gridFor("NASDAQ:AAPL", "3D", false))
	if part[0].Time != dayAt("2026-12-08") || part[1].Time != dayAt("2026-12-11") {
		t.Errorf("a load from 9 Dec has bars at %s and %s, want 8 and 11 Dec", time.Unix(part[0].Time, 0).UTC(), time.Unix(part[1].Time, 0).UTC())
	}
}

// Binance's own 3d klines open on 13, 16 and 19 Dec 2026; TradingView's 3D bars on 15, 18 and 21 Dec. A 3D chart
// is built from Binance's days.
func TestBinanceThreeDaysAreBuiltFromDays(t *testing.T) {
	freshBinance(t)
	resetState()
	setHandler(binanceKlines(dayAt("2025-06-01"), 86400))
	ch, err := LoadCandles(context.Background(), "BINANCE:BTCUSDT", "3D", 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range requestsTo("binance-a.test") {
		if iv := query(t, u, "interval"); iv != "1d" {
			t.Fatalf("Binance was asked for interval %s", iv)
		}
	}
	for _, b := range ch.Candles {
		if b.Time != series.BucketStart(b.Time, series.MustParseTf("3D")) {
			t.Fatalf("a 3D bar at %s", time.Unix(b.Time, 0).UTC())
		}
	}
}
