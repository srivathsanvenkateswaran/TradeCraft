package engine_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
	"tradecraft/internal/state"
)

// In the pre-market with no trade from Nasdaq yet, a market order waits rather than fill at Friday's close, and
// the Activity log says what it waits for: not that the market is closed.
func TestAPreMarketOrderWithNoTradeYetWaits(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 04:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76))
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil || len(a.History) != 0 || len(a.Orders) != 1 {
		t.Fatalf("%v; history %+v, orders %+v: want it waiting", err, a.History, a.Orders)
	}
	if got := a.Activity[0].Text; !strings.Contains(got, "Nasdaq has no pre-market trade of US:AAPL yet") {
		t.Errorf("the Activity log says %q", got)
	}
	r.now.Store(nyAt(t, "2026-12-21 04:02").UnixMilli())
	r.ext.Store(338.12)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76)}})
	a = r.e.Account()
	if len(a.History) != 1 || a.History[0].Price != 338.12 || a.History[0].Fresh.Source != "Nasdaq" {
		t.Errorf("history %+v: want the first pre-market trade 338.12, from Nasdaq", a.History)
	}
}

// A fill at Nasdaq's trade says so in its freshness, not the 1m bars' source.
func TestAnExtendedFillNamesNasdaq(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 07:05"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76))
	r.ext.Store(337.67)
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil || len(a.History) != 1 || a.History[0].Fresh.Source != "Nasdaq" || a.History[0].Fresh.Kind != series.Live {
		t.Fatalf("%v; history %+v: want a live fill from Nasdaq", err, a.History)
	}
}

// The engine asks for the trade of the session its tables say, which the source checks against Nasdaq's own
// status (providers.SessionTrade).
func TestTheEngineAsksForTheSessionsTrade(t *testing.T) {
	for _, c := range []struct {
		at   string
		want sessions.State
	}{{"2026-12-21 07:05", sessions.PreMarket}, {"2026-12-21 17:30", sessions.PostMarket}, {"2026-12-21 09:30", sessions.Open}} {
		var mu sync.Mutex
		var asked []sessions.State
		dir := t.TempDir()
		st, err := state.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		at := nyAt(t, c.at)
		src := &source{bars: map[string][]series.Candle{}}
		src.set(aapl, flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76))
		e := engine.NewWith(st, engine.Options{Feed: &feed{}, Candles: src.candles, Now: func() time.Time { return at },
			Extended: func(_ context.Context, _ string, s sessions.State) (float64, error) {
				mu.Lock()
				asked = append(asked, s)
				mu.Unlock()
				return 340, nil
			}})
		a, err := e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 1})
		e.Stop()
		st.Close()
		if err != nil || len(a.History) != 1 || a.History[0].Price != 340 || len(asked) != 1 || asked[0] != c.want {
			t.Errorf("at %s: %v, history %+v, asked %v; want a fill at 340 asked for %s", c.at, err, a.History, asked, c.want)
		}
	}
}

// At 09:30 with no bar of the session yet and no trade from Nasdaq, a market order waits; Nasdaq's first
// regular trade fills it, before the session's first 1m bar comes.
func TestAnOrderAtTheOpenWaitsForTheSessionsFirstTrade(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 09:30"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil || len(a.History) != 0 {
		t.Fatalf("%v; history %+v: want it waiting, not filled at Friday's close", err, a.History)
	}
	r.now.Store(nyAt(t, "2026-12-21 09:30").UnixMilli() + 8000)
	r.ext.Store(339.05)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	if a = r.e.Account(); len(a.History) != 1 || a.History[0].Price != 339.05 {
		t.Errorf("history %+v: want Nasdaq's first regular trade 339.05", a.History)
	}
}

// A future has no pre- or post-market in the tables: on a Saturday its order fills as it always did, and the
// session's trade isn't asked for.
func TestAFutureTradesAsBeforeOnAWeekend(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 12:00"))
	const es = "CME_MINI:ES1!"
	r.src.set(es, flat(nyAt(t, "2026-12-18 16:59").Unix(), 6000))
	a, err := r.e.Place(paper.Order{Symbol: es, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil || len(a.History) != 1 || a.History[0].Price != 6000 || r.asked.Load() != 0 {
		t.Fatalf("%v; history %+v, asked %d", err, a.History, r.asked.Load())
	}
}

// A stream that comes back from a gap in the post-market brings the bars it missed first: a weekend order fills
// at the regular session's first bar, not at the trade after hours.
func TestAGapsBarsComeBeforeTheExtendedTrade(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 12:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	if _, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 10}); err != nil {
		t.Fatal(err)
	}
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	open, last := nyAt(t, "2026-12-21 09:30").Unix(), nyAt(t, "2026-12-21 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76), bar(open, 341.10, 342, 340, 341.5), flat(last, 344))
	r.now.Store(nyAt(t, "2026-12-21 17:30").UnixMilli())
	r.ext.Store(350.0)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(last, 344)}, Gap: true})
	if a := r.e.Account(); len(a.History) != 1 || a.History[0].Price != 341.10 {
		t.Errorf("history %+v: want the 09:30 open 341.10", a.History)
	}
}

// After a restart whose missed bars the source doesn't give yet, a waiting order isn't filled at the trade now:
// it waits for those bars.
func TestAWaitingOrderWaitsForTheMissedBars(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 12:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	if _, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 10}); err != nil {
		t.Fatal(err)
	}
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	r.reopen(t)
	open, last := nyAt(t, "2026-12-21 09:30").Unix(), nyAt(t, "2026-12-21 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76), bar(open, 341.10, 342, 340, 341.5), flat(last, 344))
	r.now.Store(nyAt(t, "2026-12-21 17:30").UnixMilli())
	r.ext.Store(350.0)
	r.src.fail.Store(true)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(last, 344)}})
	if a := r.e.Account(); len(a.History) != 0 {
		t.Fatalf("history %+v: filled before the missed bars came", a.History)
	}
	r.src.fail.Store(false)
	r.now.Store(nyAt(t, "2026-12-21 17:31").UnixMilli())
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(last, 344)}})
	if a := r.e.Account(); len(a.History) != 1 || a.History[0].Price != 341.10 {
		t.Errorf("history %+v: want the 09:30 open 341.10 once the bars came", a.History)
	}
}

// The engine's session, which /api/quotes sends to the classic page: what its orders do.
func TestTheEnginesMarket(t *testing.T) {
	for _, c := range []struct{ at, sym, want string }{
		{"2026-12-21 07:05", aapl, "pre"}, {"2026-12-21 11:00", aapl, "open"}, {"2026-12-21 17:30", aapl, "post"},
		{"2026-12-19 12:00", aapl, "closed"}, {"2026-12-25 11:00", aapl, "closed"}, {"2026-12-19 12:00", "BINANCE:BTCUSDT", ""},
	} {
		r := newExtRig(t, nyAt(t, c.at))
		if got := r.e.Market(c.sym); got != c.want {
			t.Errorf("%s at %s: %q, want %q", c.sym, c.at, got, c.want)
		}
	}
}
