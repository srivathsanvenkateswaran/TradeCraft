package shell

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// fakeData keeps its older bars by symbol and slices them, as a source that takes an end time does.
func TestFakeDataBefore(t *testing.T) {
	bars := testBars(100, testStart)
	f := &fakeData{history: map[string][]series.Candle{"BINANCE:BTCUSDT": bars}}
	ctx := context.Background()
	end := bars[60].Time
	ch, err := f.CandlesBefore(ctx, "BINANCE:BTCUSDT", "1h", end, 20)
	if err != nil || len(ch.Candles) != 20 || ch.Candles[19] != bars[59] || ch.Candles[0] != bars[40] || ch.Reached {
		t.Fatalf("%d bars, reached %v, %v", len(ch.Candles), ch.Reached, err)
	}
	ch, err = f.CandlesBefore(ctx, "BINANCE:BTCUSDT", "1h", bars[10].Time, 20)
	if err != nil || len(ch.Candles) != 10 || !ch.Reached {
		t.Fatalf("ten bars after the first: %d bars, reached %v, %v", len(ch.Candles), ch.Reached, err)
	}
	ch, err = f.CandlesBefore(ctx, "BINANCE:BTCUSDT", "1h", bars[0].Time-int64(time.Hour/time.Second), 20)
	if err != nil || len(ch.Candles) != 0 || !ch.Reached {
		t.Fatalf("before the first: %d bars, reached %v, %v", len(ch.Candles), ch.Reached, err)
	}
	if _, err := f.CandlesBefore(ctx, "KRAKEN:XBTUSD", "1h", end, 20); !errors.Is(err, ErrNoHistory) {
		t.Errorf("a symbol it has no history of: %v, want ErrNoHistory", err)
	}
	want := []beforeCall{
		{"BINANCE:BTCUSDT", "1h", end, 20}, {"BINANCE:BTCUSDT", "1h", bars[10].Time, 20},
		{"BINANCE:BTCUSDT", "1h", bars[0].Time - 3600, 20}, {"KRAKEN:XBTUSD", "1h", end, 20},
	}
	if got := f.beforeCalls(); !slices.Equal(got, want) {
		t.Errorf("calls %+v, want %+v", got, want)
	}
}
