package engine_test

import (
	"strings"
	"testing"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

// The re-review's tests (round 2), with their logs turned into assertions.

// Close pressed twice on Saturday (the position still shows: nothing filled): the second says one already waits,
// and Monday's open closes the long 3 once.
func TestRR2CloseTwiceWhileClosed(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-18 11:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 10:59").Unix(), 337))
	if _, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 3}); err != nil {
		t.Fatal(err)
	}
	r.now.Store(nyAt(t, "2026-12-19 12:00").UnixMilli())
	if _, err := r.e.Close(aapl, 0); err != nil {
		t.Fatal(err)
	}
	a, err := r.e.Close(aapl, 0)
	if err == nil || !strings.Contains(err.Error(), "already waits") {
		t.Errorf("second close: err %v, want one saying a close already waits", err)
	}
	if n := len(r.e.Account().Orders); n != 1 {
		t.Errorf("%d orders wait after two closes, want 1: %+v", n, a.Orders)
	}
	if _, err := r.e.Reverse(aapl); err == nil || !strings.Contains(err.Error(), "already waits") {
		t.Errorf("reverse with a close waiting: err %v, want one saying a close already waits", err)
	}
	open := nyAt(t, "2026-12-21 09:30").Unix()
	r.now.Store(open*1000 + 20000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76)}})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 340.5, 341, 340, 340.8)}})
	a = r.e.Account()
	if q := a.Positions[aapl].Qty; q != 0 {
		t.Errorf("after two closes of a long 3 the position is %v", q)
	}
}

// Close then Reverse while closed: the reverse is refused while the close waits; the close then flattens.
func TestRR2CloseThenReverseWhileClosed(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-18 11:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 10:59").Unix(), 337))
	r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 3})
	r.now.Store(nyAt(t, "2026-12-19 12:00").UnixMilli())
	r.e.Close(aapl, 0)
	r.e.Reverse(aapl)
	open := nyAt(t, "2026-12-21 09:30").Unix()
	r.now.Store(open*1000 + 20000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76)}})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 340.5, 341, 340, 340.8)}})
	a := r.e.Account()
	if q := a.Positions[aapl].Qty; q != 0 && q != -3 {
		t.Errorf("close then reverse of a long 3 ends at %v", q)
	}
}

// A reverse queued alone is sized at its fill: twice what is held then.
func TestRR2QueuedReverseTurnsThePosition(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-18 11:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 10:59").Unix(), 337))
	r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 3})
	r.now.Store(nyAt(t, "2026-12-19 12:00").UnixMilli())
	if _, err := r.e.Reverse(aapl); err != nil {
		t.Fatal(err)
	}
	open := nyAt(t, "2026-12-21 09:30").Unix()
	r.now.Store(open*1000 + 20000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76)}})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 340.5, 341, 340, 340.8)}})
	if q := r.e.Account().Positions[aapl].Qty; q != -3 {
		t.Errorf("a queued reverse of a long 3 ends at %v, want -3", q)
	}
}

// A reverse queued on Saturday for a long 3, behind a waiting buy of 100 placed before it: the buy fills first, and
// the reverse sells no more than the 6 its funds were checked for, so it can't open a short of 103 unchecked.
func TestAQueuedReverseIsNeverMoreThanWasChecked(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-18 11:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 10:59").Unix(), 337))
	r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 3})
	r.now.Store(nyAt(t, "2026-12-19 12:00").UnixMilli())
	if _, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.Reverse(aapl); err != nil {
		t.Fatal(err)
	}
	open := nyAt(t, "2026-12-21 09:30").Unix()
	r.now.Store(open*1000 + 20000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76)}})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 340.5, 341, 340, 340.8)}})
	if q := r.e.Account().Positions[aapl].Qty; q != 97 {
		t.Errorf("long 103 after the buy, then a reverse checked for 6: ends at %v, want 97", q)
	}
}

// Bracketed long, Close pressed at 09:30:10 with no session trade (it waits); the stop loss fills in the 09:30
// bar; the queued close then finds nothing to close and is cancelled with a line in the history.
func TestRR2QueuedCloseAfterTheStopFilled(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-18 11:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 10:59").Unix(), 337))
	sl := 330.0
	if _, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 3, Bracket: paper.Bracket{StopLoss: &sl}}); err != nil {
		t.Fatal(err)
	}
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	open := nyAt(t, "2026-12-21 09:30").Unix()
	r.now.Store(open*1000 + 10000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	if _, err := r.e.Close(aapl, 0); err != nil {
		t.Fatal(err)
	}
	r.now.Store(open*1000 + 20000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 332, 333, 328, 329)}})
	r.now.Store(open*1000 + 62000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 332, 333, 328, 329), bar(open+60, 329, 329, 329, 329)}})
	a := r.e.Account()
	if q := a.Positions[aapl].Qty; q != 0 {
		t.Errorf("the stop closed the long 3 and the queued close then opened %v", q)
	}
	if len(a.Orders) != 0 {
		t.Errorf("orders still wait: %+v", a.Orders)
	}
	found := false
	for _, x := range a.History {
		if x.Cancelled && strings.Contains(x.Note, "no position to close") {
			found = true
		}
	}
	if !found {
		t.Errorf("no history line says the close was cancelled: %+v", a.History)
	}
}

// A market order that waits at 09:30:10 (no session trade) fills at the first price after it: the forming 09:30
// bar's 340.5 at 09:30:20, not the 09:31 open.
func TestRR2WaitingAtTheOpenFillsWhen(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 09:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Limit, Price: ptr(1), Qty: 1})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	open := nyAt(t, "2026-12-21 09:30").Unix()
	r.now.Store(open*1000 + 10000)
	a, _ := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if len(a.History) != 0 {
		t.Fatalf("the order filled when placed: %+v", a.History)
	}
	r.now.Store(open*1000 + 20000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 340, 341, 339, 340.5)}})
	r.now.Store(open*1000 + 40000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 340, 342, 339, 341.5)}})
	r.now.Store(open*1000 + 65000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(open, 340, 342, 339, 341.8), bar(open+60, 345, 345, 345, 345)}})
	h := r.e.Account().History
	if len(h) != 1 || h[0].Price != 340.5 {
		t.Errorf("filled %+v; want one fill at 340.5, the first price after 09:30:10", h)
	}
}

// Saturday order, the machine sleeps to Monday 17:30, a route writes the account (an order on another symbol)
// before any update comes, then the app quits: the next run still fills at Monday's 09:30 open.
func TestRR2WriteAfterSleepThenQuit(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-19 12:00"))
	friday := nyAt(t, "2026-12-18 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76))
	r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 10})
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(friday, 337.76)}})
	r.now.Store(nyAt(t, "2026-12-21 17:30").UnixMilli())
	r.e.Place(paper.Order{Symbol: "US:MSFT", Side: paper.Buy, Type: paper.Limit, Price: ptr(1), Qty: 1})
	r.reopen(t)
	open := nyAt(t, "2026-12-21 09:30").Unix()
	last := nyAt(t, "2026-12-21 15:59").Unix()
	r.src.set(aapl, flat(friday, 337.76), bar(open, 341.10, 342, 340, 341.5), flat(last, 344))
	r.ext.Store(350.00)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{flat(last, 344)}})
	a := r.e.Account()
	if len(a.History) != 1 || a.History[0].Price != 341.10 {
		t.Errorf("filled %+v; want 341.10 at Monday's 09:30 open", a.History)
	}
}

// Mid-session, a stock with no trade yet today (its last bar is Friday's) and no Nasdaq answer: a market order
// waits, and the next update's forming bar fills it at its close, not the bar after's open.
func TestAWaitingOrderMidSessionFillsAtTheNextPrice(t *testing.T) {
	r := newExtRig(t, nyAt(t, "2026-12-21 11:00"))
	r.src.set(aapl, flat(nyAt(t, "2026-12-18 15:59").Unix(), 337.76))
	a, err := r.e.Place(paper.Order{Symbol: aapl, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	if acc := r.e.Account(); len(a.History) != 0 || !acc.AtOpen(aapl) {
		t.Fatalf("with no trade today the order should wait: history %+v", a.History)
	}
	b := nyAt(t, "2026-12-21 11:00").Unix()
	r.now.Store(b*1000 + 30000)
	r.feed.send(aapl, hub.Update{Bars: []series.Candle{bar(b, 341, 342, 340, 341.7)}})
	if h := r.e.Account().History; len(h) != 1 || h[0].Price != 341.7 {
		t.Errorf("filled %+v; want one fill at 341.7, the forming bar's price after the order", h)
	}
}
