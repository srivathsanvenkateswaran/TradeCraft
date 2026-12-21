package live

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/series"
)

func day(s string) int64 {
	t, _ := time.Parse(time.DateOnly, s)
	return t.Unix()
}

// BTCUSDT's 3D bar of 18 Dec 2026 holds 18, 19 and 20 Dec. Seeded on the 19th, the stream's 19th and then 20th
// move it; the 21st starts the next bar; and on 30 Dec the year's short bar ends on the 31st, the 1st of
// January starting another.
func TestFolderFoldsDaysIntoTheBar(t *testing.T) {
	f := NewFolder("3D")
	if _, ok := f.Fold(series.Candle{Time: day("2026-12-19")}); ok {
		t.Fatal("folded before the seed")
	}
	f.Seed([]series.Candle{
		{Time: day("2026-12-17"), Open: 1, High: 9, Low: 1, Close: 2, Volume: 100},
		{Time: day("2026-12-18"), Open: 10, High: 12, Low: 9, Close: 11, Volume: 5},
		{Time: day("2026-12-19"), Open: 11, High: 13, Low: 10, Close: 12, Volume: 3},
	})
	b, ok := f.Fold(series.Candle{Time: day("2026-12-19"), Open: 11, High: 14, Low: 10, Close: 13, Volume: 4})
	if want := (series.Candle{Time: day("2026-12-18"), Open: 10, High: 14, Low: 9, Close: 13, Volume: 9}); !ok || b != want {
		t.Fatalf("the 19th folds to %+v, want %+v", b, want)
	}
	b, _ = f.Fold(series.Candle{Time: day("2026-12-20"), Open: 13, High: 13, Low: 8, Close: 9, Volume: 2})
	if want := (series.Candle{Time: day("2026-12-18"), Open: 10, High: 14, Low: 8, Close: 9, Volume: 11}); b != want {
		t.Fatalf("the 20th folds to %+v, want %+v", b, want)
	}
	b, _ = f.Fold(series.Candle{Time: day("2026-12-21"), Open: 9, High: 10, Low: 9, Close: 10, Volume: 1})
	if want := (series.Candle{Time: day("2026-12-21"), Open: 9, High: 10, Low: 9, Close: 10, Volume: 1}); b != want {
		t.Fatalf("the 21st folds to %+v, want %+v", b, want)
	}
	if _, ok := f.Fold(series.Candle{Time: day("2026-12-20")}); ok {
		t.Fatal("an older day folded")
	}
	f.Seed([]series.Candle{{Time: day("2026-12-30"), Open: 1, High: 1, Low: 1, Close: 1, Volume: 1}})
	f.Fold(series.Candle{Time: day("2026-12-31"), Open: 1, High: 2, Low: 1, Close: 2, Volume: 1})
	if b, _ := f.Fold(series.Candle{Time: day("2027-01-01"), Open: 2, High: 3, Low: 2, Close: 3, Volume: 1}); b.Time != day("2027-01-01") || b.Volume != 1 {
		t.Fatalf("1 Jan folds to %+v, want a bar of its own", b)
	}
}

// A 3D chart of BTCUSDT streams Binance's days: the socket's day of 19 Dec reaches the chart as the 3D bar of
// 18 Dec, with the 18th's prices and volume from the days asked for when the socket opened.
func TestThreeDayFeedFoldsTheStreamsDays(t *testing.T) {
	c := newFakeConn()
	var dialled string
	never := make(chan time.Time)
	updates := make(chan Update, 16)
	d := Deps{
		Dial: func(ctx context.Context, url string) (Conn, error) { dialled = url; return c, nil },
		Candles: func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
			if tf == "1D" {
				return series.Chart{Candles: []series.Candle{
					{Time: day("2026-12-18"), Open: 10, High: 12, Low: 9, Close: 11, Volume: 5},
					{Time: day("2026-12-19"), Open: 11, High: 13, Low: 10, Close: 12, Volume: 3},
				}}, nil
			}
			return series.Chart{Candles: []series.Candle{{Time: day("2026-12-18"), Open: 10, High: 13, Low: 9, Close: 12, Volume: 8}}}, nil
		},
		After: func(time.Duration) <-chan time.Time { return never },
	}
	f := Start(context.Background(), "BINANCE:BTCUSDT", "3D", PlanFor("BINANCE:BTCUSDT", "Binance", "3D"), d, func(u Update) { updates <- u })
	defer f.Stop()
	for u := range updates {
		if u.Poll {
			break
		}
	}
	c.send(t, `{"e":"kline","k":{"t":`+fmt.Sprint(day("2026-12-19")*1000)+`,"o":"11","h":"15","l":"10","c":"14","v":"4"}}`)
	u := recv(t, updates, "the folded bar")
	want := series.Candle{Time: day("2026-12-18"), Open: 10, High: 15, Low: 9, Close: 14, Volume: 9}
	if len(u.Bars) != 1 || u.Bars[0] != want {
		t.Fatalf("the stream's day reached the chart as %+v, want %+v", u.Bars, want)
	}
	if dialled != spotHost1+"btcusdt@kline_1d" {
		t.Errorf("dialled %s", dialled)
	}
}

// When the repair's request for the days fails, the stream's days are left out and the days are asked for again:
// once they come, the next day moves the bar.
func TestThreeDayFeedSeedsAgainAfterAFailure(t *testing.T) {
	c := newFakeConn()
	never := make(chan time.Time)
	updates := make(chan Update, 64)
	var mu sync.Mutex
	asked := 0
	d := Deps{
		Dial: func(ctx context.Context, url string) (Conn, error) { return c, nil },
		Candles: func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
			if tf == "1D" {
				mu.Lock()
				asked++
				first := asked == 1
				mu.Unlock()
				if first {
					return series.Chart{}, errors.New("Binance is busy")
				}
				return series.Chart{Candles: []series.Candle{
					{Time: day("2026-12-18"), Open: 10, High: 12, Low: 9, Close: 11, Volume: 5},
					{Time: day("2026-12-19"), Open: 11, High: 13, Low: 10, Close: 12, Volume: 3},
				}}, nil
			}
			return series.Chart{Candles: []series.Candle{{Time: day("2026-12-18"), Open: 10, High: 13, Low: 9, Close: 12, Volume: 8}}}, nil
		},
		After: func(time.Duration) <-chan time.Time { return never },
	}
	f := Start(context.Background(), "BINANCE:BTCUSDT", "3D", PlanFor("BINANCE:BTCUSDT", "Binance", "3D"), d, func(u Update) { updates <- u })
	defer f.Stop()
	for u := range updates {
		if u.Poll {
			break
		}
	}
	msg := `{"e":"kline","k":{"t":` + fmt.Sprint(day("2026-12-19")*1000) + `,"o":"11","h":"15","l":"10","c":"14","v":"4"}}`
	want := series.Candle{Time: day("2026-12-18"), Open: 10, High: 15, Low: 9, Close: 14, Volume: 9}
	deadline := time.After(5 * time.Second)
	for {
		c.send(t, msg)
		select {
		case u := <-updates:
			if len(u.Bars) != 1 || u.Bars[0] != want {
				t.Fatalf("the stream's day reached the chart as %+v, want %+v", u.Bars, want)
			}
			return
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			t.Fatal("the bar never moved: the days weren't asked for again")
		}
	}
}
