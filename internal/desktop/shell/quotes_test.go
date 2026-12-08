package shell

import (
	"context"
	"errors"
	"image"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// setQuotes gives the panel quotes as the goroutine would, at the window's time: a symbol that isn't in
// quotes has none from then on.
func (ts *testShell) setQuotes(quotes map[string]Quote) {
	syms := make([]string, 0, len(quotes))
	for sym := range quotes {
		syms = append(syms, sym)
	}
	next, _ := makeQuotes(syms, quotes, ts.watchlist.quotes)
	ts.applyQuotes(ts.w.Now(), next)
}

// fakeTicker is the refresh's ticker under a test's hand: a tick is sent when the test says, and a send
// returns once the goroutine has taken it, which is when it has dealt with the fetch before.
type fakeTicker struct {
	c       chan time.Time
	every   atomic.Int64 // the duration it was made with
	made    atomic.Int32
	stopped atomic.Int32
}

func newFakeTicker() *fakeTicker { return &fakeTicker{c: make(chan time.Time)} }

func (ft *fakeTicker) make(d time.Duration) (<-chan time.Time, func()) {
	ft.every.Store(int64(d))
	ft.made.Add(1)
	return ft.c, func() { ft.stopped.Add(1) }
}

// tick sends a tick, and reports whether a goroutine took it within a while.
func (ft *fakeTicker) tick(wait time.Duration) bool {
	select {
	case ft.c <- time.Time{}:
		return true
	case <-time.After(wait):
		return false
	}
}

// quoteShell is a shell on stateJSON whose quotes come from reply, refreshed by ticks of the returned
// ticker, with its first chart on screen. Each request's symbols go to data.quoted. The chart's last bar
// has closed, so that its countdown asks for no frames.
func quoteShell(t *testing.T, stateJSON string, reply func(syms []string) (map[string]Quote, error)) (*testShell, *fakeTicker) {
	t.Helper()
	ft := newFakeTicker()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.quotes, f.quoted, f.bars = reply, make(chan []string, 64), closedBars
		cfg.quoteTicker = ft.make
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	// closedBars are hourly (TestIdleShellAsksForNoFrames).
	ts.load(defaultSymbol, "1h", defaultBars)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts, ft
}

// asked is the symbols of the next request for quotes, which the test fails without.
func (ts *testShell) asked(t *testing.T) []string {
	t.Helper()
	select {
	case syms := <-ts.data.quoted:
		return syms
	case <-time.After(5 * time.Second):
		t.Fatal("no quotes were asked for")
	}
	return nil
}

// noRequest fails the test if quotes are asked for within a while.
func (ts *testShell) noRequest(t *testing.T, when string) {
	t.Helper()
	select {
	case syms := <-ts.data.quoted:
		t.Errorf("%s: quotes were asked for %q", when, syms)
	case <-time.After(50 * time.Millisecond):
	}
}

// handedOver is whether the goroutine has quotes the window hasn't taken.
func (ts *testShell) handedOver() bool {
	f := &ts.watchlist.feed
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.batch != nil
}

// awaitQuotes waits until the goroutine has handed quotes over that the rows didn't have when it last
// returned, and lays out the frame its wake asks for, if an earlier frame hasn't taken them already.
func (ts *testShell) awaitQuotes(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if ts.handedOver() {
			ts.w.Frame()
		}
		if now := reflect.ValueOf(ts.watchlist.quotes).UnsafePointer(); now != ts.seenQuotes {
			ts.seenQuotes = now
			return
		}
		if time.Now().After(end) {
			t.Fatal("no quotes were handed over")
		}
	}
}

// rowTexts is the texts of the row of ticker, from the left.
func (ts *testShell) rowTexts(t *testing.T, ticker string) []string {
	t.Helper()
	r := ts.rowOf(t, ticker)
	var out []string
	for _, x := range ts.w.Texts() {
		if x.Bounds.In(r) {
			out = append(out, x.Text)
		}
	}
	return out
}

// rowQuoteOf is the quote the row of sym shows, nil for none.
func (ts *testShell) rowQuoteOf(sym string) *wlQuote {
	for _, r := range ts.watchlist.rows {
		if r.sym == sym {
			return r.q
		}
	}
	return nil
}

// fixedQuotes answers every request with the quotes of m that were asked for.
func fixedQuotes(m map[string]Quote) func([]string) (map[string]Quote, error) {
	var mu sync.Mutex
	return func(syms []string) (map[string]Quote, error) {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]Quote{}
		for _, s := range syms {
			if q, ok := m[s]; ok {
				out[s] = q
			}
		}
		return out, nil
	}
}

// changingQuotes is a reply that the test changes: set replaces what the next requests get.
type changingQuotes struct {
	mu sync.Mutex
	m  map[string]Quote
}

func (c *changingQuotes) set(m map[string]Quote) {
	c.mu.Lock()
	c.m = m
	c.mu.Unlock()
}

func (c *changingQuotes) reply(syms []string) (map[string]Quote, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fixedQuotes(c.m)(syms)
}

func TestQuotesFillTheRows(t *testing.T) {
	ts, _ := quoteShell(t, twoLists, fixedQuotes(map[string]Quote{
		"BINANCE:BTCUSDT": quote(47000, -2), "BINANCE:ETHUSDT": quote(1500, 1), "US:AAPL": quote(350, 0),
	}))
	ts.asked(t)
	ts.awaitQuotes(t)
	for _, tc := range []struct {
		ticker, sym string
		texts       []string
		dir         int
	}{
		{"BTCUSDT", "BINANCE:BTCUSDT", []string{"BTCUSDT", "47,000.00", "−959.18", "−2.00%"}, -1},
		{"ETHUSDT", "BINANCE:ETHUSDT", []string{"ETHUSDT", "1,500.00", "14.85", "1.00%"}, 1},
		{"AAPL", "US:AAPL", []string{"AAPL", "350.00", "0.00", "0.00%"}, 0},
	} {
		if got := ts.rowTexts(t, tc.ticker); !slices.Equal(got, tc.texts) {
			t.Errorf("the row of %s says %q, want %q", tc.ticker, got, tc.texts)
		}
		// Chg and Chg% are drawn in Up for 1 and Down for -1 (layoutWatchCell).
		if q := ts.rowQuoteOf(tc.sym); q == nil || q.dir != tc.dir {
			t.Errorf("the row of %s has the quote %+v, want the direction %d", tc.ticker, q, tc.dir)
		}
	}
}

func TestQuotesAskOnlyForShownSymbols(t *testing.T) {
	const lists = `{"watchlists":{"Main":["BINANCE:BTCUSDT","US:AAPL"],"Swing":["US:NVDA","US:AAPL"]},"activeWatchlist":"Main"}`
	ts, _ := quoteShell(t, lists, fixedQuotes(nil))
	if got, want := ts.asked(t), []string{"BINANCE:BTCUSDT", "US:AAPL"}; !slices.Equal(got, want) {
		t.Errorf("with Main on screen the quotes of %q were asked for, want %q", got, want)
	}
	ts.pickList(t, "Swing")
	if got, want := ts.asked(t), []string{"US:NVDA", "US:AAPL"}; !slices.Equal(got, want) {
		t.Errorf("with Swing on screen the quotes of %q were asked for, want %q", got, want)
	}
	// All lists asks for every list's, each symbol once.
	ts.pickList(t, wlAllLists)
	if got, want := ts.asked(t), []string{"BINANCE:BTCUSDT", "US:AAPL", "US:NVDA"}; !slices.Equal(got, want) {
		t.Errorf("with All lists the quotes of %q were asked for, want %q", got, want)
	}
	// A frame that changes nothing of the lists asks for nothing.
	ts.w.Frame()
	ts.noRequest(t, "a frame that changes no list")
}

func TestQuotesEveryFiveSeconds(t *testing.T) {
	ts, ft := quoteShell(t, twoLists, fixedQuotes(nil))
	ts.asked(t) // right away
	if got := time.Duration(ft.every.Load()); got != quoteEvery || quoteEvery != 5*time.Second {
		t.Errorf("the quotes are refreshed every %v (quoteEvery %v), want 5s as the browser does", got, quoteEvery)
	}
	for i := range 3 {
		if !ft.tick(5 * time.Second) {
			t.Fatalf("tick %d wasn't taken", i)
		}
		ts.asked(t)
		ts.noRequest(t, "after one tick's request")
	}

	// Closed, the panel asks for nothing: the goroutine ends and its ticker is stopped.
	press(t, ts.w, railName)
	if !ts.regions.side.Empty() {
		t.Fatal("the rail's button didn't close the panel")
	}
	for end := time.Now().Add(5 * time.Second); ft.stopped.Load() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the ticker wasn't stopped when the panel closed")
		}
	}
	if ft.tick(50 * time.Millisecond) {
		t.Error("a tick was taken while the panel is closed")
	}
	ts.noRequest(t, "while the panel is closed")

	// Open again, it asks right away.
	press(t, ts.w, railName)
	ts.asked(t)
	if ft.made.Load() != 2 {
		t.Errorf("%d tickers were made for two openings", ft.made.Load())
	}
	ts.Close()
	for end := time.Now().Add(5 * time.Second); ft.stopped.Load() != 2; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("closing the shell didn't stop the refresh")
		}
	}
}

func TestUnchangedQuotesAskForNoFrame(t *testing.T) {
	ts, ft := quoteShell(t, twoLists, fixedQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(47000, -2)}))
	ts.asked(t)
	ts.awaitQuotes(t)
	frames := ts.w.Frames()
	for range 3 {
		ft.tick(5 * time.Second)
		ts.asked(t)
	}
	ft.tick(5 * time.Second) // taken once the last request has been dealt with
	ts.asked(t)
	if ts.handedOver() {
		t.Error("the same quotes were handed over again")
	}
	ts.w.Advance(time.Minute)
	if got := ts.w.Frames(); got != frames {
		t.Errorf("%d frames were laid out for quotes that didn't change", got-frames)
	}

	// The goroutine wakes the window only for what changed.
	var wakes atomic.Int32
	reply := &changingQuotes{m: map[string]Quote{"A": quote(1, 1)}}
	ft2 := newFakeTicker()
	f := quoteFeed{data: &fakeData{quotes: reply.reply}, wake: func() { wakes.Add(1) }, ticker: ft2.make}
	t.Cleanup(f.stop)
	f.show([]string{"A"}, nil)
	ft2.tick(5 * time.Second) // the first answer has been dealt with
	if wakes.Load() != 1 {
		t.Fatalf("the first quotes woke the window %d times", wakes.Load())
	}
	for range 3 {
		ft2.tick(5 * time.Second)
	}
	ft2.tick(5 * time.Second)
	if wakes.Load() != 1 {
		t.Errorf("quotes that didn't change woke the window %d times", wakes.Load()-1)
	}
	reply.set(map[string]Quote{"A": quote(1, 2)})
	ft2.tick(5 * time.Second)
	ft2.tick(5 * time.Second)
	if wakes.Load() != 2 {
		t.Errorf("a change woke the window %d times", wakes.Load()-1)
	}
}

func TestAChangedPriceFlashesOnce(t *testing.T) {
	reply := &changingQuotes{m: map[string]Quote{"BINANCE:BTCUSDT": quote(47000, -2)}}
	ts, ft := quoteShell(t, twoLists, reply.reply)
	ts.asked(t)
	ts.awaitQuotes(t)
	if q := ts.rowQuoteOf("BINANCE:BTCUSDT"); q == nil || q.marked(ts.w.Now()) >= 0 {
		t.Fatalf("the first price is coloured: %+v", q)
	}
	if _, ok := ts.w.Wakeup(); ok {
		t.Error("the first price asks for a timed frame")
	}

	reply.set(map[string]Quote{"BINANCE:BTCUSDT": quote(47012.5, -1.9)})
	ft.tick(5 * time.Second)
	ts.asked(t)
	ts.awaitQuotes(t)
	start, frames := ts.w.Now(), ts.w.Frames()
	q := ts.rowQuoteOf("BINANCE:BTCUSDT")
	if got := ts.rowTexts(t, "BTCUSDT"); len(got) < 2 || got[1] != "47,012.50" {
		t.Fatalf("the row says %q", got)
	}
	// Plain at first, as on tradingview.com.
	if from := q.marked(ts.w.Now()); from >= 0 {
		t.Errorf("the new price is coloured from %d at once", from)
	}
	if at, ok := ts.w.Wakeup(); !ok || at.Sub(start) != 500*time.Millisecond {
		t.Errorf("the next frame is asked for at %v (%v), want 500ms on", at.Sub(start), ok)
	}
	ts.w.Advance(499 * time.Millisecond)
	if ts.w.Frames() != frames {
		t.Error("a frame was laid out before the flash was due")
	}
	ts.w.Advance(time.Millisecond)
	if got := ts.w.Frames() - frames; got != 1 {
		t.Errorf("%d frames when the flash was due, want 1", got)
	}
	// 47,000.00 to 47,012.50: from the fourth digit on, in the colour of a rise.
	if from := q.marked(ts.w.Now()); from != 4 || !q.rose {
		t.Errorf("the price is coloured from %d, rose %v; want from 4 in the colour of a rise", from, q.rose)
	}
	if _, ok := ts.w.Wakeup(); ok {
		t.Error("a frame is asked for after the flash")
	}
	ts.w.Advance(10 * time.Second)
	if got := ts.w.Frames() - frames; got != 1 {
		t.Errorf("%d frames in the 10 s after the price changed, want 1", got)
	}

	// A change of the percent alone keeps the price's colour: it is the same price.
	reply.set(map[string]Quote{"BINANCE:BTCUSDT": quote(47012.5, -1.8)})
	ft.tick(5 * time.Second)
	ts.asked(t)
	ts.awaitQuotes(t)
	if q := ts.rowQuoteOf("BINANCE:BTCUSDT"); q.marked(ts.w.Now()) != 4 {
		t.Errorf("the price lost its colour when only the percent changed: from %d", q.marked(ts.w.Now()))
	}
	if _, ok := ts.w.Wakeup(); ok {
		t.Error("a change of the percent alone asks for a timed frame")
	}

	// A fall, of every digit.
	reply.set(map[string]Quote{"BINANCE:BTCUSDT": quote(9999, -3)})
	ft.tick(5 * time.Second)
	ts.asked(t)
	ts.awaitQuotes(t)
	ts.w.Advance(wlFlashDelay)
	if q := ts.rowQuoteOf("BINANCE:BTCUSDT"); q.marked(ts.w.Now()) != 0 || q.rose {
		t.Errorf("47,012.50 to 9,999.00 is coloured from %d, rose %v; want all of it in the colour of a fall", q.marked(ts.w.Now()), q.rose)
	}
}

func TestRowsWithoutAQuote(t *testing.T) {
	logged := quiet(t)
	reply := &changingQuotes{m: map[string]Quote{
		"BINANCE:BTCUSDT": quote(47000, -2), "US:AAPL": {Err: "no data for US:AAPL"},
	}}
	var failing atomic.Bool
	ts, ft := quoteShell(t, twoLists, func(syms []string) (map[string]Quote, error) {
		if failing.Load() {
			return nil, errors.New("offline")
		}
		return reply.reply(syms)
	})
	ts.asked(t)
	ts.awaitQuotes(t)
	want := map[string][]string{
		"BTCUSDT": {"BTCUSDT", "47,000.00", "−959.18", "−2.00%"},
		"ETHUSDT": {"ETHUSDT", "—", "—", "—"}, // not in the reply
		"AAPL":    {"AAPL", "—", "—", "—"},    // with an error
	}
	check := func(when string) {
		t.Helper()
		for ticker, texts := range want {
			if got := ts.rowTexts(t, ticker); !slices.Equal(got, texts) {
				t.Errorf("%s: the row of %s says %q, want %q", when, ticker, got, texts)
			}
		}
	}
	check("first")

	// The others keep updating.
	reply.set(map[string]Quote{"BINANCE:BTCUSDT": quote(48000, 1), "US:AAPL": {Err: "no data for US:AAPL"}})
	ft.tick(5 * time.Second)
	ts.asked(t)
	ts.awaitQuotes(t)
	want["BTCUSDT"] = []string{"BTCUSDT", "48,000.00", "475.25", "1.00%"}
	check("after a change")

	// A request that fails changes nothing, and asks for no frame.
	ts.w.Advance(wlFlashDelay) // the new price's flash
	failing.Store(true)
	frames := ts.w.Frames()
	for range 3 {
		ft.tick(5 * time.Second)
		ts.asked(t)
	}
	ft.tick(5 * time.Second)
	ts.asked(t)
	ts.w.Advance(time.Minute)
	if ts.handedOver() || ts.w.Frames() != frames {
		t.Error("a failed request changed what the rows show")
	}
	ts.w.Frame()
	check("offline")
	if len(*logged) > 0 {
		t.Errorf("quotes without a price were logged: %q", *logged)
	}
}

func TestTheChartsFeedPriceWins(t *testing.T) {
	ts, _ := quoteShell(t, twoLists, fixedQuotes(map[string]Quote{
		"BINANCE:BTCUSDT": quote(47000, -2), "BINANCE:ETHUSDT": quote(1500, 1),
	}))
	ts.asked(t)
	ts.awaitQuotes(t)
	// The chart's feed has a newer price for BTCUSDT, and one for AAPL, which has no quote.
	ts.watchlist.wlFeedPrices = map[string]float64{"BINANCE:BTCUSDT": 48000, "US:AAPL": 351.5}
	ts.watchlist.stale = true
	ts.w.Frame()
	for ticker, want := range map[string][]string{
		// The quote's percent, worked out for the feed's price: 48,000 − 48,000 / 0.98.
		"BTCUSDT": {"BTCUSDT", "48,000.00", "−979.59", "−2.00%"},
		"ETHUSDT": {"ETHUSDT", "1,500.00", "14.85", "1.00%"},
		"AAPL":    {"AAPL", "351.50", "—", "—"},
	} {
		if got := ts.rowTexts(t, ticker); !slices.Equal(got, want) {
			t.Errorf("the row of %s says %q, want %q", ticker, got, want)
		}
	}
	// The feed's price flashes as a quote's does.
	ts.watchlist.wlFeedPrices["BINANCE:BTCUSDT"] = 47990
	ts.watchlist.stale = true
	ts.w.Frame()
	start := ts.w.Now()
	if at, ok := ts.w.Wakeup(); !ok || at.Sub(start) != wlFlashDelay {
		t.Errorf("a new price of the feed asks for a frame at %v (%v), want %v on", at.Sub(start), ok, wlFlashDelay)
	}
	ts.w.Advance(wlFlashDelay)
	if q := ts.rowQuoteOf("BINANCE:BTCUSDT"); q.marked(ts.w.Now()) != 1 || q.rose {
		t.Errorf("48,000.00 to 47,990.00 is coloured from %d, rose %v; want from 1 as a fall", q.marked(ts.w.Now()), q.rose)
	}
}

func TestMakeQuotes(t *testing.T) {
	last, changed := makeQuotes([]string{"A", "B", "C"}, map[string]Quote{
		"A": quote(1, 1), "B": {Err: "no"}, "D": quote(4, 4),
	}, nil)
	if !changed || len(last) != 1 || last["A"] == nil {
		t.Fatalf("the first quotes are %v (changed %v), want A's alone", last, changed)
	}
	next, changed := makeQuotes([]string{"A"}, map[string]Quote{"A": quote(1, 1)}, last)
	if changed || next["A"] != last["A"] {
		t.Errorf("the same quote is a new one (changed %v)", changed)
	}
	if _, changed := makeQuotes([]string{"A"}, nil, last); !changed {
		t.Error("a quote that is gone isn't a change")
	}
	if firstDiff("1.08", "1.09") != 3 || firstDiff("9.99", "10.00") != 0 || firstDiff("1.0", "1.0") != 3 || firstDiff("−1.5", "−1.6") != 3 {
		t.Error("firstDiff counts other than runes")
	}
}

// A quote request that never answers doesn't hold up the next ones beyond quoteTimeout, and closing the
// shell ends it.
func TestAHungRequestEndsWithTheShell(t *testing.T) {
	hung := make(chan error, 1)
	ft := newFakeTicker()
	ts := openTestShellWith(t, twoLists, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		cfg.quoteTicker = ft.make
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.watchlist.feed.stop()
	ts.watchlist.feed.data = hangingQuotes{ts.data, hung}
	ts.w.Frame()
	ts.Close()
	select {
	case err := <-hung:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the request ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("closing the shell didn't end the request")
	}
}

// hangingQuotes is Data whose Quotes waits for its context and sends why it ended.
type hangingQuotes struct {
	*fakeData
	ended chan error
}

func (h hangingQuotes) Quotes(ctx context.Context, _ []string) (map[string]Quote, error) {
	<-ctx.Done()
	h.ended <- ctx.Err()
	return nil, ctx.Err()
}
