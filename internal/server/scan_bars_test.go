package server

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// hourly is n hourly bars whose prices and volumes wander, the last one opening at end.
func hourly(n int, end time.Time) []series.Candle {
	seed, price := uint64(5), 100.0
	next := func() float64 {
		seed = seed*6364136223846793005 + 1442695040888963407
		return float64(seed>>11) / (1 << 53)
	}
	out := make([]series.Candle, n)
	for i := range out {
		open := price
		price *= 1 + (next()-0.5)*0.01
		out[i] = series.Candle{Time: end.Unix() - int64(n-1-i)*3600, Open: open, High: math.Max(open, price) * 1.001,
			Low: math.Min(open, price) * 0.999, Close: price, Volume: math.Round(100 + next()*900)}
	}
	return out
}

// A scan loads the bars its indicators need, has the chart's value with them, and says so when the source has
// too few.
func TestAScanLoadsWhatItsIndicatorsNeed(t *testing.T) {
	all := hourly(20000, time.Date(2026, 8, 20, 17, 0, 0, 0, time.UTC))
	r, err := ta.Compute("vwap", all, map[string]any{"anchor": "year"})
	if err != nil {
		t.Fatal(err)
	}
	line := r.Get("value")
	v := line[len(line)-1]
	most := 0
	var asked []int
	old := scanCandles
	t.Cleanup(func() { scanCandles = old })
	scanCandles = func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		asked = append(asked, limit)
		if most > 0 {
			limit = min(limit, most)
		}
		return series.Chart{Candles: all[max(0, len(all)-limit):]}, nil
	}
	body := func() *backtest.Object {
		b, err := backtest.Decode([]byte(fmt.Sprintf(`{"symbols":["BTCUSDT"],"tf":"1h","indicators":{"v":{"id":"vwap","params":{"anchor":"year"}}},
			"rules":[{"left":"v","op":">","right":%v},{"left":"v","op":"<","right":%v}]}`, v*(1-1e-9), v*(1+1e-9))))
		if err != nil {
			t.Fatal(err)
		}
		return b.(*backtest.Object)
	}
	out, err := Scan(context.Background(), body())
	if err != nil {
		t.Fatal(err)
	}
	row := out.([]scanRow)[0]
	if row.Pass == nil || !*row.Pass || len(asked) != 1 || asked[0] < 2*366*24 {
		t.Errorf("asked for %v bars: pass %v, error %v", asked, row.Pass, row.Error)
	}
	most = 500
	out, _ = Scan(context.Background(), body())
	if row := out.([]scanRow)[0]; row.Error == nil || !strings.Contains(*row.Error, "bars") {
		t.Errorf("with too few bars: %+v", row)
	}
}

// A scan's bars wait behind a chart on screen, live polls, the watchlist and the alerts.
func TestAScanAsksAtTheScreenersPriority(t *testing.T) {
	var mu sync.Mutex // a scan loads its symbols at once
	var got []providers.Priority
	old := scanCandles
	t.Cleanup(func() { scanCandles = old })
	scanCandles = func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, providers.PriorityOf(ctx))
		return series.Chart{Candles: hourly(500, time.Date(2026, 8, 20, 17, 0, 0, 0, time.UTC))}, nil
	}
	body, _ := backtest.Decode([]byte(`{"symbols":["BTCUSDT","ETHUSDT"],"tf":"1h","rules":[{"left":"close","op":">","right":1}]}`))
	if _, err := Scan(context.Background(), body.(*backtest.Object)); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != providers.PriorityScreener || got[1] != providers.PriorityScreener {
		t.Errorf("asked at %v, want the screener's %d", got, providers.PriorityScreener)
	}
}
