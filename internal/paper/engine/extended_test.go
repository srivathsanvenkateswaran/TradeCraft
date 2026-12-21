package engine_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// A US stock's paper market order, as on TradingView's paper account: in the pre- and post-market it fills at
// the last extended-hours trade, and while the market is closed it waits for the next session's first price.

var ny, _ = time.LoadLocation("America/New_York")

func nyAt(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04", s, ny)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

type extRig struct {
	*rig
	ext   atomic.Value // float64: the extended-hours trade; 0 is none
	asked atomic.Int64
}

func newExtRig(t *testing.T, at time.Time) *extRig {
	t.Helper()
	r := &extRig{rig: &rig{dir: t.TempDir(), feed: &feed{}, src: &source{bars: map[string][]series.Candle{}}, now: &atomic.Int64{}}}
	r.ext.Store(0.0)
	r.now.Store(at.UnixMilli())
	st, err := state.Open(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	r.st = st
	r.e = engine.NewWith(st, engine.Options{Feed: r.feed, Candles: r.src.candles,
		Now: func() time.Time { return time.UnixMilli(r.now.Load()) },
		Extended: func(context.Context, string) (float64, error) {
			r.asked.Add(1)
			if p := r.ext.Load().(float64); p > 0 {
				return p, nil
			}
			return 0, errors.New("no extended-hours trade")
		}})
	t.Cleanup(func() { r.e.Stop(); st.Close() })
	return r
}

const aapl = "US:AAPL"

func TestAPreMarketOrderFillsAtTheExtendedTrade(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 07:05"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	r.ext.Store(337.67)
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.History) != 1 || a.History[0].Price != 337.67 {
		t.Fatalf("history %+v: want a fill at the pre-market trade 337.67, not the regular close 337.76", a.History)
	}
}

func TestAPostMarketOrderFillsAtTheExtendedTrade(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 17:30"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-21 15:59").Unix(), 340.10))
	r.ext.Store(339.42)
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.History) != 1 || a.History[0].Price != 339.42 {
		t.Fatalf("history %+v: want a fill at the post-market trade 339.42", a.History)
	}
	a, err = r.e.Close(aapl, 0)
	if err != nil || len(a.History) != 2 || a.History[0].Price != 339.42 {
		t.Fatalf("close: %+v, %v; want it at the post-market trade", a.History, err)
	}
}

func TestAWeekendOrderWaitsForTheNextSession(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 12:00")) // a Saturday
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	r.ext.Store(337.50) // Friday's last post-market trade: not a price to fill at on a Saturday
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.History) != 0 || len(a.Orders) != 1 || a.Orders[0].Type != paper.Market {
		t.Fatalf("history %+v, orders %+v: want the order waiting", a.History, a.Orders)
	}
	if _, err := r.e.Close(aapl, 0); err == nil {
		t.Errorf("a close while the market is closed was made")
	}
	// The weekend's polls repeat Friday's last bar: nothing fills.
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	if a := r.e.Account(); len(a.History) != 0 {
		t.Fatalf("a weekend poll filled %+v", a.History)
	}
	// Monday's pre-market: the first update fills it at the extended-hours trade.
	r.now.Store(nyAt(t, "2026-12-21 04:01").UnixMilli())
	r.ext.Store(338.90)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	a = r.e.Account()
	if len(a.History) != 1 || a.History[0].Price != 338.90 || len(a.Orders) != 0 || a.Positions[aapl].Qty != 10 {
		t.Fatalf("history %+v, orders %+v: want a fill at the pre-market's first trade 338.90", a.History, a.Orders)
	}
}

func TestAHolidayOrderWaitsForTheRegularOpen(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-25 11:00")) // Christmas
	last := nyAt(t, "2026-12-24 12:59").Unix()     // the half day before
	r.src.set(aapl, flat(last, 341.00))
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Sell, Type: paper.Market, Qty: 1})
	if err == nil && len(a.History) != 0 {
		t.Fatalf("a holiday order filled %+v", a.History)
	}
	if err != nil {
		t.Fatal(err)
	}
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(last, 341.00)}})
	// No pre-market trade came (none asked for here): the regular session's first bar fills it at its open.
	r.now.Store(nyAt(t, "2026-12-28 09:30").UnixMilli() + 20000)
	open := nyAt(t, "2026-12-28 09:30").Unix()
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(last, 341.00), bar(open, 342.25, 342.5, 342, 342.4)}})
	a = r.e.Account()
	if len(a.History) != 1 || a.History[0].Price != 342.25 {
		t.Fatalf("history %+v: want a fill at the session's first bar's open 342.25", a.History)
	}
}

// A symbol without pre- and post-market hours trades as before, whatever the hour.
func TestACryptoOrderFillsAtOnceOnAWeekend(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 12:00"))
	r.src.set("BINANCE:BTCUSDT", flat(nyAt(t, "2026-12-19 11:59").Unix(), 97000))
	a, err := r.e.Place(paper.Order{Symbol: "BINANCE:BTCUSDT", Side: paper.Buy, Type: paper.Market, Qty: 0.01})
	if err != nil || len(a.History) != 1 || a.History[0].Price != 97000 {
		t.Fatalf("%+v, %v", a.History, err)
	}
	if r.asked.Load() != 0 {
		t.Errorf("the extended-hours trade of a crypto pair was asked for")
	}
}
