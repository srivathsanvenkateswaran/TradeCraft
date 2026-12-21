package providers

import (
	"context"
	"testing"
	"time"

	"tradecraft/internal/series"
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
	ctx := context.WithValue(context.Background(), anchorKey{}, anchorFor("NASDAQ:AAPL", "2h"))
	for _, c := range []struct {
		tf   string
		want []string
	}{
		{"2h", []string{"14:30", "16:30", "18:30", "20:30"}},
		{"3h", []string{"14:30", "17:30", "20:30"}},
		{"4h", []string{"14:30", "18:30"}},
	} {
		ctx := context.WithValue(ctx, anchorKey{}, anchorFor("NASDAQ:AAPL", c.tf))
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
		a := anchorFor(c.id, "45m")
		var bars []series.Candle
		for m := 0; m < 120; m++ {
			bars = append(bars, series.Candle{Time: utc(c.day+"T"+c.open) + int64(m)*60, Open: 1, High: 1, Low: 1, Close: 1})
		}
		got := series.ResampleAt(bars, series.MustParseTf("45m"), a)
		if got[0].Time != utc(c.day+"T"+c.open) || got[1].Time != got[0].Time+2700 {
			t.Fatalf("%s %s: first bars at %v %v, want from %s", c.id, c.day, got[0].Time, got[1].Time, c.open)
		}
	}
}

// Crypto and the exchanges nobody measured keep the epoch's grid.
func TestOtherSymbolsKeepTheEpochGrid(t *testing.T) {
	for _, id := range []string{"BINANCE:BTCUSDT", "FX:EURUSD", "YAHOO:^GSPC"} {
		if anchorFor(id, "2h") != nil {
			t.Errorf("%s has an anchor", id)
		}
	}
	if anchorFor("NASDAQ:AAPL", "1D") != nil {
		t.Error("a daily chart has an anchor")
	}
}

// NSE's 4h bars of RELIANCE on tradingview.com opened at 03:45 and 07:45 UTC (09:15 and 13:15 Mumbai).
func TestNseBarsCountFromTheOpen(t *testing.T) {
	var hourly []series.Candle
	for _, h := range []string{"03:45", "04:45", "05:45", "06:45", "07:45", "08:45", "09:45"} {
		hourly = append(hourly, series.Candle{Time: utc("2026-12-18T" + h), Open: 1, High: 1, Low: 1, Close: 1})
	}
	ctx := context.WithValue(context.Background(), anchorKey{}, anchorFor("NSE:RELIANCE", "4h"))
	got := finishFor(ctx, hourly, "1h", "4h", 100)
	if len(got) != 2 || got[0].Time != utc("2026-12-18T03:45") || got[1].Time != utc("2026-12-18T07:45") {
		t.Fatalf("4h bars %+v", got)
	}
}
