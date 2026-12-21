package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
	"tradecraft/internal/state"
)

func (r *extRig) reopen(t *testing.T) {
	r.e.Stop()
	r.st.Close()
	st, err := state.Open(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	r.st = st
	r.e = engine.NewWith(st, engine.Options{Feed: r.feed, Candles: r.src.candles,
		Now: func() time.Time { return time.UnixMilli(r.now.Load()) },
		Extended: func(context.Context, string, sessions.State) (float64, error) {
			if p := r.ext.Load().(float64); p > 0 {
				return p, nil
			}
			return 0, errors.New("none")
		}})
	t.Cleanup(func() { r.e.Stop(); st.Close() })
}

// A weekend order, the app closed until Monday's post-market: the regular session's first bar (09:30) was the
// next session's first price the engine can know of.
func TestReviewCatchUpAfterTheSession(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 12:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	if _, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 10}); err != nil {
		t.Fatal(err)
	}
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	r.now.Store(nyAt(t, "2026-12-21 17:30").UnixMilli())
	r.reopen(t)
	open := nyAt(t, "2026-12-21 09:30").Unix()
	last := nyAt(t, "2026-12-21 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76), bar(open, 341.10, 342, 340, 341.5), flat(last, 344))
	r.ext.Store(350.00)
	// The engine's account is subscribed on open? send the first update.
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(last, 344)}})
	a := r.e.Account()
	t.Logf("history %+v", a.History)
	if len(a.History) != 1 || a.History[0].Price != 341.10 {
		t.Errorf("WRONG: filled %+v; want 341.10 at Monday's 09:30 open", a.History)
	}
}

// Monday 09:30:10, the stream has not had the 09:30 bar yet: a market order fills at Friday's close.
func TestReviewOrderAtTheOpenBeforeTheFirstBar(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 09:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	r.ext.Store(345.00)
	r.e.Place(paper.Order{Symbol: "US:MSFT", Side: paper.Buy, Type: paper.Limit, Price: ptr(1), Qty: 1}) // nothing
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	r.now.Store(nyAt(t, "2026-12-21 09:30").UnixMilli() + 10000)
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("history %+v", a.History)
	if len(a.History) > 0 && a.History[0].Price == 337.76 {
		t.Errorf("WRONG: a market order at 09:30:10 filled at Friday's close 337.76 with the pre-market at 345")
	}
}

// Close of a real position while closed: it waits as a market order for the position's size, and fills at the
// next session's first price (the shipped refusal test closed no position, so it passed either way).
func TestReviewCloseOfAPositionWhileClosed(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-18 11:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 10:59").Unix(), 337))
	if _, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 3}); err != nil {
		t.Fatal(err)
	}
	r.now.Store(nyAt(t, "2026-12-19 12:00").UnixMilli())
	a, err := r.e.Close(aapl, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.History) != 1 || a.Positions[aapl].Qty != 3 || len(a.Orders) != 1 || a.Orders[0].Type != paper.Market ||
		a.Orders[0].Side != paper.Sell || a.Orders[0].Qty != 3 {
		t.Fatalf("history %+v, orders %+v: want the position kept and a market sell of 3 waiting", a.History, a.Orders)
	}
	if !strings.Contains(a.Activity[0].Text, "waits: the market is closed") {
		t.Errorf("the Activity log says %q", a.Activity[0].Text)
	}
	open := nyAt(t, "2026-12-21 09:30").Unix()
	r.now.Store(open*1000 + 20000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76)}})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 340.5, 341, 340, 340.8)}})
	a = r.e.Account()
	if len(a.History) != 2 || a.History[0].Price != 340.5 || a.Positions[aapl].Qty != 0 || a.History[0].Note != "closed" {
		t.Errorf("history %+v: want the close at the 09:30 open 340.50", a.History)
	}
}

// Reverse while closed: a waiting market order for twice the position.
func TestReviewReverseOfAPositionWhileClosed(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-18 11:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 10:59").Unix(), 337))
	if _, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 3}); err != nil {
		t.Fatal(err)
	}
	r.now.Store(nyAt(t, "2026-12-19 12:00").UnixMilli())
	a, err := r.e.Reverse(aapl)
	if err != nil || len(a.History) != 1 || len(a.Orders) != 1 || a.Orders[0].Qty != 6 || a.Orders[0].Side != paper.Sell || a.Orders[0].Type != paper.Market {
		t.Fatalf("%v; history %+v, orders %+v: want a market sell of 6 waiting", err, a.History, a.Orders)
	}
}

// Limit placed Saturday below... above the price (marketable) waits, then fills Monday at the open.
func TestReviewMarketableLimitWhileClosed(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 12:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Limit, Price: ptr(340), Qty: 1})
	if err != nil || len(a.History) != 0 {
		t.Fatalf("%+v %v", a.History, err)
	}
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	a = r.e.Account()
	t.Logf("after weekend polls %+v", a.History)
	if len(a.History) != 0 {
		t.Errorf("WRONG: a Saturday limit filled on a weekend poll at %v", a.History[0].Price)
	}
}

// Pre-market: a buy limit at 340 with the pre-market trade at 345 and Friday's close 337.76.
func TestReviewPreMarketLimitFillsAtFridaysClose(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 07:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	r.ext.Store(345.00)
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Limit, Price: ptr(340), Qty: 1})
	if err != nil || len(a.History) != 0 {
		t.Fatalf("%+v %v", a.History, err)
	}
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	a = r.e.Account()
	if len(a.History) != 0 {
		t.Errorf("WRONG: a pre-market buy limit at 340 filled at %v with the pre-market trade at 345", a.History[0].Price)
	}
}

// Saturday, the symbol already streamed (an older working order): a new marketable limit.
func TestReviewMarketableLimitWhileClosedSubscribed(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 11:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Limit, Price: ptr(300), Qty: 1})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	r.now.Store(nyAt(t, "2026-12-19 12:00").UnixMilli())
	r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Limit, Price: ptr(340), Qty: 1})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	if a := r.e.Account(); len(a.History) != 0 {
		t.Errorf("WRONG: filled %v", a.History[0].Price)
	}
}
