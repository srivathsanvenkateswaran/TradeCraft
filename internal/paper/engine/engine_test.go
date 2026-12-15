package engine_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/hub"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// feed stands in for the hub: the test hands the subscribers their updates.
type feed struct {
	mu   sync.Mutex
	subs []*fsub
}

type fsub struct {
	sub  hub.Sub
	prio providers.Priority
	fn   func(hub.Update)
	off  bool
}

func (f *feed) Subscribe(s hub.Sub, p providers.Priority, fn func(hub.Update)) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	x := &fsub{sub: s, prio: p, fn: fn}
	f.subs = append(f.subs, x)
	return func() { f.mu.Lock(); x.off = true; f.mu.Unlock() }
}

// on is the subscriptions that are on, as symbol|tf.
func (f *feed) on() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, x := range f.subs {
		if !x.off {
			out = append(out, x.sub.Symbol+"|"+x.sub.TF)
		}
	}
	slices.Sort(out)
	return out
}

func (f *feed) send(symbol string, u hub.Update) {
	f.mu.Lock()
	var fns []func(hub.Update)
	for _, x := range f.subs {
		if !x.off && x.sub.Symbol == symbol {
			fns = append(fns, x.fn)
		}
	}
	f.mu.Unlock()
	for _, fn := range fns {
		u.Sub = hub.Sub{Symbol: symbol, TF: "1m"}
		fn(u)
	}
}

// source is the bars the engine asks for, by symbol, counted.
type source struct {
	mu    sync.Mutex
	bars  map[string][]series.Candle
	asked atomic.Int64
}

func (s *source) candles(_ context.Context, symbol, tf string, limit int) (series.Chart, error) {
	s.asked.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bars[symbol]
	return series.Chart{Symbol: symbol, Tf: tf, Candles: slices.Clone(b[max(0, len(b)-limit):])}, nil
}

func (s *source) set(symbol string, b ...series.Candle) {
	s.mu.Lock()
	s.bars[symbol] = b
	s.mu.Unlock()
}

const t0 = int64(1_800_000_000) // a minute's start

func bar(t int64, o, h, l, c float64) series.Candle {
	return series.Candle{Time: t, Open: o, High: h, Low: l, Close: c, Volume: 1}
}

func flat(t int64, c float64) series.Candle { return bar(t, c, c, c, c) }

type rig struct {
	dir   string
	st    *state.Store
	feed  *feed
	src   *source
	now   *atomic.Int64
	e     *engine.Engine
	fills []paper.Execution
	mu    sync.Mutex
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{dir: t.TempDir(), feed: &feed{}, src: &source{bars: map[string][]series.Candle{}}, now: &atomic.Int64{}}
	r.now.Store(t0*1000 + 5000)
	r.open(t)
	return r
}

// open opens the state and starts an engine on it.
func (r *rig) open(t *testing.T) {
	t.Helper()
	st, err := state.Open(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	r.st = st
	r.e = engine.NewWith(st, engine.Options{Feed: r.feed, Candles: r.src.candles, Now: func() time.Time { return time.UnixMilli(r.now.Load()) }})
	r.e.OnExecution(func(x paper.Execution) { r.mu.Lock(); r.fills = append(r.fills, x); r.mu.Unlock() })
	t.Cleanup(func() { r.e.Stop(); st.Close() })
}

func (r *rig) executions() []paper.Execution {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.fills)
}

func ptr(v float64) *float64 { return &v }

// saved is the paper account in state.json as it is on disk.
func (r *rig) saved(t *testing.T) paper.Account {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, state.File))
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Paper paper.Account }
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	return file.Paper
}

func TestAMarketOrderFillsAtTheLastPrice(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0-60, 99), flat(t0, 101))
	a, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.History) != 1 || a.History[0].Price != 101 || a.Positions["X"].Qty != 10 {
		t.Fatalf("with no price held, the last bar's close: %+v", a.History)
	}
	asked := r.src.asked.Load()
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 102)}})
	a, err = r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	if a.History[0].Price != 102 {
		t.Errorf("the hub's last price: %v", a.History[0].Price)
	}
	if r.src.asked.Load() != asked {
		t.Error("asked the source for a price the hub had")
	}
}

func TestAFailedWriteDoesntFill(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1}); err != nil {
		t.Fatal(err)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	before := r.e.Account()
	if err := os.Chmod(r.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(r.dir, 0o700) })
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0, 100, 100, 94, 94)}})
	if n := len(r.executions()); n != 0 {
		t.Errorf("%d executions announced while the write failed", n)
	}
	after := r.e.Account()
	if len(after.Orders) != 1 || len(after.History) != 0 || after.Cash != before.Cash {
		t.Errorf("the account in memory changed: %d orders, %d fills, cash %v", len(after.Orders), len(after.History), after.Cash)
	}
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(90), Qty: 1}); err == nil {
		t.Error("a place whose write failed answered no error")
	}
	if n := len(r.e.Account().Orders); n != 1 {
		t.Errorf("%d orders after a failed place", n)
	}
	os.Chmod(r.dir, 0o700)
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0, 100, 100, 93, 93)}})
	if n := len(r.executions()); n != 1 {
		t.Errorf("once the disk takes it: %d executions", n)
	}
}

func TestARetriedPlaceIsOneOrder(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	o := paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1, CID: "c1"}
	a1, err := r.e.Place(o)
	if err != nil {
		t.Fatal(err)
	}
	a2, err := r.e.Place(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(a2.Orders) != 1 || a1.Orders[0].ID != a2.Orders[0].ID {
		t.Errorf("two places of one cid: %d orders", len(a2.Orders))
	}
}

func TestARestartResubscribesOpenOrders(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1}); err != nil {
		t.Fatal(err)
	}
	r.e.Stop()
	r.st.Close()
	// Down for ten minutes; the price dipped to 94 in the third of them and came back.
	var bars []series.Candle
	for i := range int64(11) {
		c := 100.0
		if i == 3 {
			bars = append(bars, bar(t0+i*60, 100, 100, 94, 99))
			continue
		}
		bars = append(bars, flat(t0+i*60, c))
	}
	r.src.set("X", bars...)
	r.now.Store((t0 + 10*60 + 5) * 1000)
	r.feed = &feed{}
	r.open(t)
	if got := r.feed.on(); !slices.Equal(got, []string{"X|1m"}) {
		t.Fatalf("subscribed %v", got)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0+10*60, 100)}})
	ex := r.executions()
	if len(ex) != 1 || ex[0].Price != 95 || !ex[0].AfterGap || ex[0].Time != (t0+3*60)*1000 {
		t.Fatalf("executions %+v", ex)
	}
	if s := r.saved(t); len(s.History) != 1 || len(s.Orders) != 0 {
		t.Errorf("state.json: %d fills, %d orders", len(s.History), len(s.Orders))
	}
}

func TestAWickBetweenUpdatesFills(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Sell, Type: paper.Limit, Price: ptr(101), Qty: 1}); err != nil {
		t.Fatal(err)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0, 100, 101.5, 100, 100.2)}})
	ex := r.executions()
	if len(ex) != 1 || ex[0].Price != 101 {
		t.Fatalf("executions %+v", ex)
	}
}

func TestALimitFillsWithEveryWindowClosed(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 2}); err != nil {
		t.Fatal(err)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0, 100, 100, 94.5, 94.5)}})
	s := r.saved(t)
	if len(s.History) != 1 || s.History[0].Price != 95 || s.Positions["X"].Qty != 2 {
		t.Errorf("state.json's paper: %+v", s)
	}
}

func TestOneUpdatePerFill(t *testing.T) {
	r := newRig(t)
	var changes atomic.Int64
	cancel := r.st.Subscribe(func(c state.Change) {
		if slices.Contains(c.Keys, "paper") {
			changes.Add(1)
		}
	})
	defer cancel()
	r.src.set("X", flat(t0, 100))
	r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1})
	if n := changes.Load(); n != 1 {
		t.Errorf("placing: %d changes", n)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100.5)}})
	if n := changes.Load(); n != 1 {
		t.Errorf("updates that fill nothing: %d changes", n)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 94)}})
	if n := changes.Load(); n != 2 {
		t.Errorf("after one fill: %d changes, want 2", n)
	}
}

func TestOrdersSubscribeTheirSymbols(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	a, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Limit, Price: ptr(95), Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.feed.on(); !slices.Equal(got, []string{"X|1m"}) {
		t.Fatalf("subscribed %v", got)
	}
	r.feed.mu.Lock()
	prio := r.feed.subs[0].prio
	r.feed.mu.Unlock()
	if prio != providers.PriorityLive {
		t.Errorf("priority %v", prio)
	}
	if _, err := r.e.Cancel(a.Orders[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := r.feed.on(); len(got) != 0 {
		t.Errorf("after the last order was cancelled: %v", got)
	}
	// A position keeps its symbol.
	r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 1})
	if got := r.feed.on(); !slices.Equal(got, []string{"X|1m"}) {
		t.Errorf("with a position: %v", got)
	}
}

func TestNoFillAtAStalePriceAfterAGap(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	if _, err := r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Stop, Price: ptr(105), Qty: 1}); err != nil {
		t.Fatal(err)
	}
	r.feed.send("X", hub.Update{Bars: []series.Candle{flat(t0, 100)}})
	// The stream was down for two minutes; the next bar opened at 108, through the stop.
	r.src.set("X", flat(t0, 100), bar(t0+60, 108, 109, 107, 107), bar(t0+120, 107, 111, 107, 110))
	r.now.Store((t0 + 125) * 1000)
	r.feed.send("X", hub.Update{Bars: []series.Candle{bar(t0+120, 109.5, 111, 107, 110)}, Gap: true})
	ex := r.executions()
	if len(ex) != 1 || ex[0].Price != 108 || !ex[0].AfterGap {
		t.Fatalf("executions %+v: the stop fills at the open of the bar that gapped through it, after the gap", ex)
	}
}

func TestThePaperEventCarriesTheExecution(t *testing.T) {
	r := newRig(t)
	r.src.set("X", flat(t0, 100))
	r.e.Place(paper.Order{Symbol: "X", Side: paper.Buy, Type: paper.Market, Qty: 3, CID: "k"})
	ex := r.executions()
	if len(ex) != 1 || ex[0].Symbol != "X" || ex[0].Qty != 3 || ex[0].CID != "k" {
		t.Errorf("announced %+v", ex)
	}
}
