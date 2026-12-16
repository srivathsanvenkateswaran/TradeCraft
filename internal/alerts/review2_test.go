package alerts_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/hub"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

func TestAWatchlistAlertTakesAtMostItsShareOfStreams(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 10))
	var now, most atomic.Int64
	m := streamed(t, f, src, clock(end+60))
	m.Candles = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
		n := now.Add(1)
		for {
			o := most.Load()
			if n <= o || most.CompareAndSwap(o, n) {
				break
			}
		}
		time.Sleep(time.Millisecond)
		now.Add(-1)
		return src.candles(ctx, symbol, tf, limit)
	}
	st, err := state.Open(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m.UseState(st)
	var syms []string
	for i := range alerts.MaxListSymbols + 50 {
		syms = append(syms, fmt.Sprintf("%q", fmt.Sprint("S", i)))
	}
	saveLists(t, st, `{"L":[`+strings.Join(syms, ",")+`]}`)
	add(t, m, `{"watchlist":"L","tf":"1h","left":"open","op":">","right":100,"trigger":"oncePerBar","expires":"2099-01-01T00:00:00.000Z"}`)
	alerts.WaitOpen(m)
	if n := len(f.live()); n != alerts.MaxListSymbols {
		t.Errorf("%d subscriptions for a list of %d", n, alerts.MaxListSymbols+50)
	}
	if n := most.Load(); n > 4 {
		t.Errorf("%d loads at once", n)
	}
}

// Two streams of one watchlist alert check it at the same time: Once Per Minute still fires once.
func TestOncePerMinuteHoldsAcrossStreams(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	st, err := state.Open(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m.UseState(st)
	saveLists(t, st, `{"L":["A","B"]}`)
	a := add(t, m, `{"watchlist":"L","tf":"1h","left":"open","op":">","right":100,"trigger":"oncePerMinute","expires":"2099-01-01T00:00:00.000Z"}`)
	alerts.WaitOpen(m)
	var once sync.Once
	alerts.AfterJudge(m, func(key string) {
		if key == "B|1h" {
			once.Do(func() { f.send("A", "1h", hubUpdate(bar(end, 101))) }) // A fires while B's check holds its verdict
		}
	})
	f.send("B", "1h", hubUpdate(bar(end, 101)))
	if n := len(firedFor(m, a)); n != 1 {
		t.Errorf("once per minute fired %d times within the minute", n)
	}
}

// A restart long after the last check fires nothing that crossed more than a day before.
func TestARestartFiresNothingOlderThanADay(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	now := end + 3*86400
	saved := fmt.Sprintf(`[{"id":"a1","symbol":"X","tf":"1h","left":"open","op":"crossesAbove","right":100,"match":"all","indicators":{},"trigger":"oncePerBar","webhook":"","message":"","active":true,"createdAt":"2027-01-15T08:00:00.000Z","lastBar":null,"fired":0,"checkedTo":%d}]`, end)
	os.WriteFile(store.Path("alerts"), []byte(saved), 0o600)
	c := hourly(400, now, 90)
	for i := range c {
		if c[i].Time >= now-2*86400 {
			c[i] = bar(c[i].Time, 110)
		}
	}
	m := onFeed(t, newFeed(), newBars(c), clock(now+10))
	alerts.WaitOpen(m)
	if h := m.History(); len(h) != 0 {
		bt, _ := h[0].Get("barTime")
		t.Errorf("fired on a crossing two days old (%v)", bt)
	}
}

var _ = hub.Update{}
