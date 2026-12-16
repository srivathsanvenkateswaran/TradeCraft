package shell

import (
	"image"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// liveQuoteData is fakeData whose quotes also come live: LiveQuotes records each subscription, and push hands
// the live ones a quote.
type liveQuoteData struct {
	*fakeData
	mu   sync.Mutex
	subs []*liveQuoteSub
}

type liveQuoteSub struct {
	syms    []string
	out     func(map[string]Quote)
	stopped atomic.Bool
	done    chan struct{}
	// overlapped is whether another subscription was live when this one was made.
	overlapped bool
}

func (s *liveQuoteSub) Stop() {
	if s.stopped.CompareAndSwap(false, true) {
		close(s.done)
	}
}
func (s *liveQuoteSub) Done() <-chan struct{} { return s.done }

func (d *liveQuoteData) LiveQuotes(syms []string, out func(map[string]Quote)) Feed {
	s := &liveQuoteSub{syms: slices.Clone(syms), out: out, done: make(chan struct{}), overlapped: len(d.live()) > 0}
	d.mu.Lock()
	d.subs = append(d.subs, s)
	d.mu.Unlock()
	return s
}

// live is the subscriptions that aren't stopped.
func (d *liveQuoteData) live() []*liveQuoteSub {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []*liveQuoteSub
	for _, s := range d.subs {
		if !s.stopped.Load() {
			out = append(out, s)
		}
	}
	return out
}

// push hands q to every live subscription that has its symbol.
func (d *liveQuoteData) push(sym string, q Quote) {
	for _, s := range d.live() {
		if slices.Contains(s.syms, sym) {
			s.out(map[string]Quote{sym: q})
		}
	}
}

// liveQuoteShell is a quote shell on twoLists whose data has live quotes; wakes counts the window's wakes.
func liveQuoteShell(t *testing.T) (*testShell, *liveQuoteData, *fakeTicker, *atomic.Int32) {
	t.Helper()
	ft := newFakeTicker()
	var d *liveQuoteData
	wakes := &atomic.Int32{}
	ts := openTestShellWith(t, twoLists, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.quoted, f.bars = make(chan []string, 64), closedBars
		d = &liveQuoteData{fakeData: f}
		cfg.Data, cfg.quoteTicker = d, ft.make
		wake := cfg.Wake
		cfg.Wake = func() { wakes.Add(1); wake() }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	return ts, d, ft, wakes
}

// awaitLive waits until the one live subscription is of want.
func awaitLive(t *testing.T, ts *testShell, d *liveQuoteData, want []string) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		ts.w.Frame()
		if l := d.live(); len(l) == 1 && sameSet(l[0].syms, want) {
			return
		}
		if time.Now().After(end) {
			var got [][]string
			for _, s := range d.live() {
				got = append(got, s.syms)
			}
			t.Fatalf("the live subscriptions are %q, want one of %q", got, want)
		}
	}
}

// With live quotes the rows' symbols are subscribed and never asked for: a minute of ticks asks nothing.
func TestTheWatchlistDoesntPoll(t *testing.T) {
	ts, d, ft, _ := liveQuoteShell(t)
	awaitLive(t, ts, d, []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL"})
	for range 12 {
		ft.tick(100 * time.Millisecond)
	}
	ts.noRequest(t, "a minute with live quotes")
	d.push("US:AAPL", Quote{Price: 201.5, ChangePct: 1.2})
	ts.awaitQuotes(t)
	if got := ts.rowTexts(t, "AAPL"); !slices.Contains(got, "201.50") {
		t.Errorf("AAPL's row is %q", got)
	}
}

// The rows that leave the screen leave the subscription.
func TestRowsOffScreenAreUnsubscribed(t *testing.T) {
	ts, d, _, _ := liveQuoteShell(t)
	awaitLive(t, ts, d, []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL"})
	ts.showList("Swing")
	ts.w.Frame()
	awaitLive(t, ts, d, []string{"BINANCE:DOGEUSDT", "US:NVDA"})
	// The new rows were subscribed before the old ones were let go: a symbol in both stays subscribed in the
	// hub, with its last price, and isn't asked for again.
	if l := d.live(); !l[0].overlapped {
		t.Error("the old rows were let go before the new ones were subscribed")
	}
}

// A hidden tab's rows are subscribed to nothing; shown again, they are.
func TestAHiddenTabsRowsAreUnsubscribed(t *testing.T) {
	ts, d, ft, _ := liveQuoteShell(t)
	awaitLive(t, ts, d, []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL"})
	ts.SetHidden(true)
	ft.tick(time.Second)
	ft.tick(time.Second)
	if l := d.live(); len(l) != 0 {
		t.Errorf("hidden, %d subscriptions are live", len(l))
	}
	ts.SetHidden(false)
	ft.tick(time.Second)
	awaitLive(t, ts, d, []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL"})
}

// A hundred prices in a second wake the window at most four times: they are gathered for 250 ms.
func TestTicksAreGathered(t *testing.T) {
	ts, d, _, wakes := liveQuoteShell(t)
	awaitLive(t, ts, d, []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL"})
	time.Sleep(50 * time.Millisecond)
	before := wakes.Load()
	for i := range 100 {
		d.push("BINANCE:BTCUSDT", Quote{Price: 47000 + float64(i), ChangePct: 1})
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(wlGather + 50*time.Millisecond)
	if n := wakes.Load() - before; n < 1 || n > 5 {
		t.Errorf("%d wakes for 100 prices in a second, want at most 4 and the last one's", n)
	}
	ts.awaitQuotes(t)
	if got := ts.rowTexts(t, "BTCUSDT"); !slices.Contains(got, "47,099.00") {
		t.Errorf("BTCUSDT's row is %q", got)
	}
}

// Without live quotes the rows are polled, as before.
func TestWithoutLiveQuotesItPolls(t *testing.T) {
	ts, _ := quoteShell(t, twoLists, func(syms []string) (map[string]Quote, error) { return nil, nil })
	if got := ts.asked(t); !sameSet(got, []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "US:AAPL"}) {
		t.Errorf("asked for %q", got)
	}
}
