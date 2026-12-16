package engine_test

import (
	"encoding/json"
	"testing"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/series"
)

// a poll's several bars: only the last is used, the tail of the bar before is skipped.
func TestEveryBarOfAPollIsFilledFrom(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Sell, Type: paper.Limit, Price: ptr(110), Qty: 1}); err == nil {
		t.Log("placed (short)")
	} else {
		t.Fatal(err)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}, Poll: true})
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0, 100, 111, 99, 105), flat(t0+60, 105)}, Poll: true})
	if n := len(r.executions()); n != 1 {
		t.Errorf("SKIPPED: the 10:00 bar reached 111 after the last poll; %d fills", n)
	}
}

// an order placed while the stream is down is filled by bars from before it was placed.
func TestAnOrderPlacedInAGapIgnoresOlderBars(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(50), Qty: 1})
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	r.feed.send("X", hub.Update{Gap: true}) // stream down
	r.src.set("X", flat(t0, 100), bar(t0+60, 100, 100, 94, 100), flat(t0+120, 100), flat(t0+180, 100), flat(t0+240, 100), flat(t0+300, 100))
	r.now.Store((t0 + 300) * 1000)
	a, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("placed at %d with price %v", a.Orders[len(a.Orders)-1].Placed, 100)
	r.now.Store((t0 + 310) * 1000)
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0+300, 100)}})
	for _, x := range r.executions() {
		t.Errorf("WRONG: fill at %v time %d, before the order was placed at %d", x.Price, x.Time, (t0+300)*1000)
	}
}

// after a restart, an order placed before the first update is filled by the missed bars.
func TestAnOrderPlacedAfterARestartIgnoresOlderBars(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(50), Qty: 1})
	r.e.Stop()
	r.st.Close()
	r.now.Store((t0 + 600) * 1000)
	r.open(t)
	r.src.set("X", flat(t0, 100), bar(t0+60, 100, 100, 94, 100), flat(t0+600, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1}); err != nil {
		t.Fatal(err)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0+600, 100)}})
	for _, x := range r.executions() {
		t.Errorf("WRONG: fill at %v time %d of an order placed at %d", x.Price, x.Time, (t0+600)*1000)
	}
}

// restart in the same minute as the last write: the bar's whole path is replayed, its open from
// before the order.
func TestARestartInTheSameMinuteDoesntReplayFromTheOpen(t *testing.T) {
	r := newRig(t)
	r.now.Store(t0*1000 + 30000)
	r.src.set("X", bar(t0, 94, 100, 94, 100))
	r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1})
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0, 94, 100, 94, 100)}})
	if n := len(r.executions()); n != 0 {
		t.Fatalf("filled live: %v", r.executions())
	}
	r.e.Stop()
	r.st.Close()
	r.now.Store(t0*1000 + 50000)
	r.open(t)
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0, 94, 100, 94, 100)}})
	for _, x := range r.executions() {
		t.Errorf("WRONG: replayed the bar from its open: fill at %v", x.Price)
	}
	var ck json.RawMessage = r.e.Account().Extra["checkedTo"]
	t.Logf("checkedTo %s", ck)
}

// a limit modified through the price fills at its own price on the next tick, a price never reached.
func TestALimitModifiedThroughThePriceFillsAtThePrice(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	a, _ := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(90), Qty: 1})
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	if _, err := r.e.Modify(a.Orders[0].ID, paper.Order{Price: ptr(105)}); err != nil {
		t.Fatal(err)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	for _, x := range r.executions() {
		if x.Price != 100 {
			t.Errorf("WRONG PRICE: buy limit 105 modified at 100 filled at %v", x.Price)
		}
	}
}
