package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

const btcusdt = "BINANCE:BTCUSDT"

// moneyRig is a rig whose engine has the app's terms, a USDT rate and a quote of the test's.
type moneyRig struct {
	*rig
	rate     atomic.Value // float64; 0 is no rate
	rateAsks atomic.Int64
	bid, ask atomic.Value // float64; 0 is no quote
}

func newMoneyRig(t *testing.T, stored string) *moneyRig {
	t.Helper()
	r := &moneyRig{rig: &rig{dir: t.TempDir(), feed: &feed{}, src: &source{bars: map[string][]series.Candle{}}, now: &atomic.Int64{}}}
	r.now.Store(t0*1000 + 5000)
	r.rate.Store(0.998840)
	r.bid.Store(0.0)
	r.ask.Store(0.0)
	st, err := state.Open(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	if stored != "" {
		if err := st.Patch(engine.Origin, map[string]json.RawMessage{"paper": json.RawMessage(stored)}); err != nil {
			t.Fatal(err)
		}
	}
	r.st = st
	r.e = engine.NewWith(st, engine.Options{
		Feed: r.feed, Candles: r.src.candles, Now: func() time.Time { return time.UnixMilli(r.now.Load()) },
		Terms: paper.TermsOf,
		Rate: func(_ context.Context, c string) (paper.Rate, error) {
			r.rateAsks.Add(1)
			if v := r.rate.Load().(float64); c == "USDT" && v > 0 {
				return paper.Rate{Rate: v, Source: "KRAKEN:USDTUSD"}, nil
			}
			return paper.Rate{}, errors.New("no rate")
		},
		Quote: func(_ context.Context, _ string) (float64, float64, error) {
			b, a := r.bid.Load().(float64), r.ask.Load().(float64)
			if b > 0 {
				return b, a, nil
			}
			return 0, 0, errors.New("no quote")
		},
	})
	r.e.OnExecution(func(x paper.Execution) { r.mu.Lock(); r.fills = append(r.fills, x); r.mu.Unlock() })
	t.Cleanup(func() { r.e.Stop(); st.Close() })
	return r
}

func cents(v float64) float64 { return math.Round(v*100) / 100 }

// TestTheEnginesMoneyIsTradingViews is measurements 50.1's first trade through the engine: a market buy at the
// ask and a sell at the bid, each P&L in dollars at the USDT rate, which the history entry keeps.
func TestTheEnginesMoneyIsTradingViews(t *testing.T) {
	r := newMoneyRig(t, "")
	r.src.set(btcusdt, flat(t0, 45810.00))
	r.bid.Store(45810.00)
	r.ask.Store(45810.01)
	a, err := r.e.Place(paper.Order{Symbol: btcusdt, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	if x := a.History[0]; x.Price != 45810.01 || x.PriceKind != "ask" || x.Currency != "USDT" || x.Rate != 0.998840 {
		t.Fatalf("the buy: %+v", x)
	}
	if p := a.Positions[btcusdt]; p.Currency != "USDT" || p.Leverage != 2 {
		t.Errorf("the position: %+v", p)
	}
	if r := a.Rates["USDT"]; r.Rate != 0.998840 || r.Source != "KRAKEN:USDTUSD" || r.Time != t0*1000+5000 {
		t.Errorf("the rate kept: %+v", r)
	}
	r.bid.Store(45791.05)
	r.ask.Store(45791.06)
	a, err = r.e.Close(btcusdt, 0)
	if err != nil {
		t.Fatal(err)
	}
	if x := a.History[0]; x.Price != 45791.05 || x.PriceKind != "bid" || cents(x.Realized) != -18.94 || x.Avg != 45810.01 {
		t.Errorf("the close: %+v", x)
	}
	if s := r.saved(t); cents(s.Balance) != 99981.06 || s.History[0].Rate != 0.998840 {
		t.Errorf("state.json: balance %v, %+v", s.Balance, s.History[0])
	}
	// Without a quote, the last price, said so.
	r.bid.Store(0.0)
	r.src.set(btcusdt, flat(t0, 45800))
	if a, err = r.e.Place(paper.Order{Symbol: btcusdt, Side: paper.Buy, Type: paper.Market, Qty: 1}); err != nil || a.History[0].PriceKind != "last" {
		t.Errorf("a fill without a quote: %+v %v", a.History[0], err)
	}
}

// TestAnOldAccountIsMigrated: an account written before currencies loads with its money, in its new form.
func TestAnOldAccountIsMigrated(t *testing.T) {
	old := `{"initial":100000,"cash":54249.19,"feePct":0,"positions":{"BINANCE:BTCUSDT":{"qty":1,"avg":45750.81}},"orders":[],"history":[{"time":1,"symbol":"BINANCE:BTCUSDT","side":"buy","qty":1,"price":45750.81,"fee":0,"realized":0,"note":""}],"x-later":7}`
	r := newMoneyRig(t, old)
	a := r.e.Account()
	if a.Balance != 100000 || a.Currency != "USD" || a.Extra["x-later"] == nil {
		t.Fatalf("the account read: %+v", a)
	}
	// It keeps the terms it was opened on, 1x, with its symbol's currency.
	if p := a.Positions[btcusdt]; p.Currency != "USDT" || p.Leverage != 0 || p.Avg != 45750.81 {
		t.Errorf("its position: %+v", p)
	}
	s := r.saved(t)
	if s.Balance != 100000 || s.Positions[btcusdt].Currency != "USDT" || len(s.History) != 1 {
		t.Errorf("state.json after the start: %+v", s)
	}
	var raw map[string]json.RawMessage
	json.Unmarshal(r.st.Get("paper"), &raw)
	if _, ok := raw["cash"]; ok {
		t.Errorf("the old cash is still written: %s", r.st.Get("paper"))
	}
	// It goes on: the position closes, its P&L in dollars at the rate.
	r.src.set(btcusdt, flat(t0, 45850.81))
	a, err := r.e.Close(btcusdt, 0)
	if err != nil || cents(a.History[0].Realized) != cents(100*0.998840) || cents(a.Balance) != cents(100000+100*0.998840) {
		t.Errorf("closing it: %+v %v", a.History[0], err)
	}
}

// TestTheRateIsAskedForWhileHeld: a position in USDT has its rate asked for at the start and again when it
// is old, and an order without one is refused, not filled at a guess.
func TestTheRateIsAskedForWhileHeld(t *testing.T) {
	r := newMoneyRig(t, "")
	r.rate.Store(0.0)
	r.src.set(btcusdt, flat(t0, 45800))
	_, err := r.e.Place(paper.Order{Symbol: btcusdt, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if !errors.Is(err, paper.ErrRejected) {
		t.Fatalf("an order without a rate: %v", err)
	}
	r.rate.Store(0.9990)
	if _, err := r.e.Place(paper.Order{Symbol: btcusdt, Side: paper.Buy, Type: paper.Market, Qty: 1}); err != nil {
		t.Fatal(err)
	}
	asked := r.rateAsks.Load()
	r.feed.send(btcusdt, hub.Update{Bars: []series.Candle{flat(t0, 45800)}})
	time.Sleep(50 * time.Millisecond)
	if r.rateAsks.Load() != asked {
		t.Errorf("a fresh rate was asked for again")
	}
	r.rate.Store(0.9980)
	r.now.Add((6 * time.Minute).Milliseconds())
	r.feed.send(btcusdt, hub.Update{Bars: []series.Candle{flat(t0+360, 45810)}})
	deadline := time.Now().Add(2 * time.Second)
	for r.e.Account().Rates["USDT"].Rate != 0.9980 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := r.e.Account().Rates["USDT"].Rate; got != 0.9980 {
		t.Errorf("an old rate wasn't renewed: %v", got)
	}
	if got := r.saved(t).Rates["USDT"].Rate; got != 0.9980 {
		t.Errorf("state.json's rate: %v", got)
	}
}

// TestTheMigrationKeepsTheGapToCheck: an old account's first start writes it in its new form without
// moving checkedTo past the bars it still has to check, so a stop the price went through while the app was
// closed fills; and a start of an account in the new form writes nothing.
func TestTheMigrationKeepsTheGapToCheck(t *testing.T) {
	const x = "US:X"
	since := t0*1000 - 120000
	old := `{"initial":100000,"cash":99000,"feePct":0,"positions":{"US:X":{"qty":10,"avg":100}},` +
		`"orders":[{"id":"s1","symbol":"US:X","side":"sell","type":"stop","price":95,"qty":10}],"history":[],"checkedTo":` +
		fmt.Sprint(since) + `}`
	r := newMoneyRig(t, old)
	if got := r.saved(t).Extra["checkedTo"]; string(got) != fmt.Sprint(since) {
		t.Fatalf("the migration wrote checkedTo %s, want %d: the bars since would go unchecked", got, since)
	}
	r.src.set(x, bar(t0-120, 100, 100, 99, 99), bar(t0-60, 99, 99, 94, 96), flat(t0, 96))
	r.feed.send(x, hub.Update{Bars: []series.Candle{flat(t0, 96)}})
	s := r.saved(t)
	if len(s.History) != 1 || s.History[0].Price != 95 || len(s.Positions) != 0 || s.Balance != 99950 {
		t.Fatalf("the stop the price went through while the app was closed: %+v", s)
	}
	// A start of the account in its new form writes nothing at once.
	r.e.Stop() // which writes what it saw
	stopped := r.saved(t)
	rev := stopped.Rev()
	e2 := engine.NewWith(r.st, engine.Options{Feed: &feed{}, Candles: r.src.candles, Now: func() time.Time { return time.UnixMilli(r.now.Load()) }, Terms: paper.TermsOf})
	defer e2.Stop()
	if again := r.saved(t); again.Rev() != rev {
		t.Errorf("a start of a migrated account wrote it again: revision %d, was %d", again.Rev(), rev)
	}
}

// TestAnOldFuturesPositionKeepsItsTerms is the owner's rule: a position opened before point values keeps a
// point value of 1 and 1x until it is closed, and a new one has today's terms. 2 ES bought at 7,000 before,
// now at 7,010, show +20, not +1,000.
func TestAnOldFuturesPositionKeepsItsTerms(t *testing.T) {
	es := "CME:ES1!"
	r := newMoneyRig(t, `{"initial":100000,"cash":86000,"feePct":0,"positions":{"CME:ES1!":{"qty":2,"avg":7000}},"orders":[],"history":[]}`)
	a := r.e.Account()
	if v := a.ValueOf(es, 7010); v.PnL != 20 || v.Leverage != 1 || v.PointValue != 1 {
		t.Fatalf("the old 2 ES at 7,010: %+v, want +20 at 1x", v)
	}
	// Closed, then opened again: today's terms, 50 a point at 10x.
	r.src.set(es, flat(t0, 7010))
	if a, err := r.e.Close(es, 0); err != nil || a.History[0].Realized != 20 {
		t.Fatalf("closing it: %+v %v", a.History, err)
	}
	a, err := r.e.Place(paper.Order{Symbol: es, Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil || a.Positions[es].PointValue != 50 || a.Positions[es].Leverage != 10 {
		t.Fatalf("a new ES: %+v %v", a.Positions[es], err)
	}
	if v := a.ValueOf(es, 7011); v.PnL != 50 {
		t.Errorf("the new ES a point up: %+v", v)
	}
}

// The engine saves an order it cancelled when the price reached it, as it saves a fill.
func TestTheEngineSavesAnOrderCancelledWhenReached(t *testing.T) {
	es := "CME:ES1!"
	r := newMoneyRig(t, `{"initial":100000,"cash":86000,"feePct":0,"positions":{"CME:ES1!":{"qty":2,"avg":7000}},`+
		`"orders":[{"id":"b1","symbol":"CME:ES1!","side":"buy","type":"limit","price":6900,"qty":1,"placed":1}],"history":[]}`)
	r.src.set(es, flat(t0, 6950))
	r.feed.send(es, hub.Update{Bars: []series.Candle{flat(t0, 6950)}})
	r.feed.send(es, hub.Update{Bars: []series.Candle{bar(t0, 6950, 6950, 6895, 6895)}})
	s := r.saved(t)
	if len(s.Orders) != 0 || len(s.History) != 1 || !s.History[0].Cancelled || s.Positions[es].Qty != 2 || len(r.executions()) != 0 {
		t.Errorf("state.json: %+v; fills told %+v", s, r.executions())
	}
}
