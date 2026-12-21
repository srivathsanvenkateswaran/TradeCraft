package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/state"
)

// setQuotes gives the panel quotes as the goroutine would for a request for the symbols on screen and
// those of quotes, at the window's time: a symbol on screen that isn't in quotes has none from then on.
func (ts *testShell) setQuotes(quotes map[string]Quote) {
	syms, keep := slices.Clone(ts.watchlist.syms), slices.Clone(ts.watchlist.all)
	for sym := range quotes {
		if !slices.Contains(syms, sym) {
			syms = append(syms, sym)
		}
		if !slices.Contains(keep, sym) {
			keep = append(keep, sym)
		}
	}
	next, _ := makeQuotes(syms, keep, quotes, ts.watchlist.quotes, nil)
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
	// Indicators in stateJSON end their run with a wake, and their rows ask for the loading dots' frames
	// until then: frames that aren't the quotes'.
	waitForStudies(t, ts)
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
	clock := clockFrames(ts.w, time.Minute)
	ts.w.Advance(time.Minute)
	if got := ts.w.Frames(); got != frames+clock {
		t.Errorf("%d frames were laid out for quotes that didn't change, besides the clock's %d", got-frames-clock, clock)
	}

	// The goroutine wakes the window only for what changed.
	var wakes atomic.Int32
	reply := &changingQuotes{m: map[string]Quote{"A": quote(1, 1)}}
	ft2 := newFakeTicker()
	f := quoteFeed{data: &fakeData{quotes: reply.reply}, wake: func() { wakes.Add(1) }, ticker: ft2.make}
	t.Cleanup(f.stop)
	f.show([]string{"A"}, []string{"A"}, nil)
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
	if at, ok := ts.w.Wakeup(); ok && !isClockTick(ts.w, at) {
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
	if at, ok := ts.w.Wakeup(); ok && !isClockTick(ts.w, at) {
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
	if at, ok := ts.w.Wakeup(); ok && !isClockTick(ts.w, at) {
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
	clock := clockFrames(ts.w, time.Minute)
	ts.w.Advance(time.Minute)
	if ts.handedOver() || ts.w.Frames() != frames+clock {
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
	// The chart's feed brings BTCUSDT a newer price.
	ts.feedTick(t, 48000)
	// The change from the quote's close before (47,000 / 0.98 = 47,959.18), worked out for the feed's price:
	// the row's change follows the chart's price, as the legend's does, and doesn't keep the quote's percent.
	want := map[string][]string{
		"BTCUSDT": {"BTCUSDT", "48,000.00", "40.82", "0.09%"},
		"ETHUSDT": {"ETHUSDT", "1,500.00", "14.85", "1.00%"},
		"AAPL":    {"AAPL", "—", "—", "—"},
	}
	for ticker, want := range want {
		if got := ts.rowTexts(t, ticker); !slices.Equal(got, want) {
			t.Errorf("the row of %s says %q, want %q", ticker, got, want)
		}
	}
	// The feed's price flashes as a quote's does.
	ts.feedTick(t, 47990)
	start := ts.w.Now()
	if at, ok := ts.w.Wakeup(); !ok || at.Sub(start) != wlFlashDelay {
		t.Errorf("a new price of the feed asks for a frame at %v (%v), want %v on", at.Sub(start), ok, wlFlashDelay)
	}
	ts.w.Advance(wlFlashDelay)
	if q := ts.rowQuoteOf("BINANCE:BTCUSDT"); q.marked(ts.w.Now()) != 1 || q.rose {
		t.Errorf("48,000.00 to 47,990.00 is coloured from %d, rose %v; want from 1 as a fall", q.marked(ts.w.Now()), q.rose)
	}
	// A symbol without a quote has the feed's price alone once the chart shows it; BTCUSDT, which the chart
	// has left, keeps the feed's last price until a quote brings a newer one.
	ts.load("US:AAPL", "1h", defaultBars)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.feedTick(t, 351.5)
	want["AAPL"] = []string{"AAPL", "351.50", "—", "—"}
	want["BTCUSDT"] = []string{"BTCUSDT", "47,990.00", "30.82", "0.06%"}
	for ticker, want := range want {
		if got := ts.rowTexts(t, ticker); !slices.Equal(got, want) {
			t.Errorf("with the chart on AAPL the row of %s says %q, want %q", ticker, got, want)
		}
	}
}

// feedTick has the chart's live feed bring a new close p for its last bar, and lays out the frame that
// takes it.
func (ts *testShell) feedTick(t *testing.T, p float64) {
	t.Helper()
	feeds := ts.data.liveFeeds()
	if len(feeds) == 0 {
		t.Fatal("the chart has no feed")
	}
	feeds[len(feeds)-1].tick(moved(lastBar(ts), p))
	ts.w.Frame()
	if got, ok := ts.price(ts.chart.Data().Symbol); !ok || got != p {
		t.Fatalf("after the feed's %v the price is %v (%v)", p, got, ok)
	}
}

func TestMakeQuotes(t *testing.T) {
	keep := []string{"A", "B", "C", "E"}
	last, changed := makeQuotes([]string{"A", "B", "C"}, keep, map[string]Quote{
		"A": quote(1, 1), "B": {Err: "no"}, "D": quote(4, 4),
	}, nil, nil)
	if !changed || len(last) != 1 || last["A"] == nil {
		t.Fatalf("the first quotes are %v (changed %v), want A's alone", last, changed)
	}
	next, changed := makeQuotes([]string{"A"}, keep, map[string]Quote{"A": quote(1, 1)}, last, nil)
	if changed || next["A"] != last["A"] {
		t.Errorf("the same quote is a new one (changed %v)", changed)
	}
	// A symbol that wasn't asked for keeps its quote; one that was and has none loses it.
	next, changed = makeQuotes([]string{"E"}, keep, map[string]Quote{"E": quote(5, 5)}, last, nil)
	if !changed || next["A"] != last["A"] || next["E"] == nil || len(last) != 1 {
		t.Errorf("after a request for E alone the quotes are %v (changed %v), want A's kept and last unchanged", next, changed)
	}
	if next, changed := makeQuotes([]string{"A"}, keep, nil, last, nil); !changed || next["A"] != nil {
		t.Error("a quote that is gone from the answer is kept")
	}
	if next, changed := makeQuotes([]string{"A"}, keep, map[string]Quote{"A": {Err: "no"}}, last, nil); !changed || next["A"] != nil {
		t.Error("a quote with an error is kept")
	}
	// A symbol that is in no list any more is forgotten, also when it isn't asked for.
	if next, changed := makeQuotes([]string{"E"}, []string{"E"}, map[string]Quote{"E": quote(5, 5)}, next, nil); !changed || next["A"] != nil || next["E"] == nil {
		t.Errorf("after A left every list the quotes are %v (changed %v), want E's alone", next, changed)
	}
	// A price and a change that are both not numbers are the same as before: no change.
	nan := math.NaN()
	before, _ := makeQuotes([]string{"N"}, []string{"N"}, map[string]Quote{"N": quote(10, nan)}, nil, nil)
	if after, changed := makeQuotes([]string{"N"}, []string{"N"}, map[string]Quote{"N": quote(10, nan)}, before, nil); changed || after["N"] != before["N"] {
		t.Error("a change that is NaN twice is a change")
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

// The newer of the chart's feed and a quote wins, as the browser's onPrice has it: a feed price doesn't
// hold a row once a quote brings a new price.
func TestAQuoteAfterTheFeedWins(t *testing.T) {
	reply := &changingQuotes{m: map[string]Quote{"BINANCE:BTCUSDT": quote(47000, -2)}}
	ts, ft := quoteShell(t, twoLists, reply.reply)
	ts.asked(t)
	ts.awaitQuotes(t)
	ts.feedTick(t, 48000)
	if got := ts.rowTexts(t, "BTCUSDT"); len(got) < 2 || got[1] != "48,000.00" {
		t.Fatalf("with the feed's price the row says %q", got)
	}
	// The next quote's price is the newer one.
	reply.set(map[string]Quote{"BINANCE:BTCUSDT": quote(47500, -1)})
	ft.tick(5 * time.Second)
	ts.asked(t)
	ts.awaitQuotes(t)
	if got := ts.rowTexts(t, "BTCUSDT"); !slices.Equal(got, []string{"BTCUSDT", "47,500.00", "−479.80", "−1.00%"}) {
		t.Errorf("after a new quote the row says %q, want the quote's price", got)
	}
	// And a newer price of the feed wins again.
	ts.feedTick(t, 47600)
	if got := ts.rowTexts(t, "BTCUSDT"); len(got) < 2 || got[1] != "47,600.00" {
		t.Errorf("after the feed's new price the row says %q", got)
	}
	// A quote that goes away takes the price with it: dashes, until the feed brings one.
	reply.set(map[string]Quote{})
	ft.tick(5 * time.Second)
	ts.asked(t)
	ts.awaitQuotes(t)
	if got := ts.rowTexts(t, "BTCUSDT"); !slices.Equal(got, []string{"BTCUSDT", "—", "—", "—"}) {
		t.Errorf("without a quote the row says %q, want dashes", got)
	}
}

// The chart's feed and the quotes both bring prices of the chart's symbol, and its row shows whichever came
// last, turn after turn: neither holds the row. A quote that hasn't changed brings no price, so it doesn't
// put an older one back over the feed's; and once the chart has left the symbol, the feed's last price
// stays only until a quote brings a new one.
func TestTheFeedAndTheQuotesTakeTurns(t *testing.T) {
	reply := &changingQuotes{m: map[string]Quote{"BINANCE:BTCUSDT": quote(47000, -2), "BINANCE:ETHUSDT": quote(1500, 1)}}
	ts, ft := quoteShell(t, twoLists, reply.reply)
	ts.asked(t)
	ts.awaitQuotes(t)
	last := func(when, want string) {
		t.Helper()
		if got := ts.rowTexts(t, "BTCUSDT"); len(got) < 2 || got[1] != want {
			t.Errorf("%s the row of BTCUSDT says %q, want %s", when, got, want)
		}
	}
	quotes := func(btc float64, eth float64) {
		t.Helper()
		reply.set(map[string]Quote{"BINANCE:BTCUSDT": quote(btc, -1), "BINANCE:ETHUSDT": quote(eth, 1)})
		ft.tick(5 * time.Second)
		ts.asked(t)
		ts.awaitQuotes(t)
	}
	last("at first", "47,000.00")
	ts.feedTick(t, 48000)
	last("after the feed's price", "48,000.00")
	for i, p := range []float64{48100, 48200, 48300} {
		quotes(p-50, 1500+float64(i))
		last("after a new quote", watch.FormatPrice(p-50))
		ts.feedTick(t, p)
		last("after the feed's next price", watch.FormatPrice(p))
		// Another symbol's quote changes, BTCUSDT's doesn't: the feed's price stays.
		quotes(p-50, 1600+float64(i))
		last("after the same quote again", watch.FormatPrice(p))
	}
	// The chart leaves BTCUSDT: its row keeps the feed's last price until the next quote, then follows the
	// quotes.
	ts.load("BINANCE:ETHUSDT", "1h", defaultBars)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	last("with the chart on ETHUSDT", "48,300.00")
	quotes(47900, 1700)
	last("after a quote with the chart on ETHUSDT", "47,900.00")
	quotes(47950, 1700)
	last("after the next quote", "47,950.00")
}

// A list shown again has the prices it had at once, before its quotes are asked for again.
func TestAListShownAgainHasItsPrices(t *testing.T) {
	gate := make(chan struct{})
	var gated atomic.Bool
	ts, _ := quoteShell(t, twoLists, func(syms []string) (map[string]Quote, error) {
		if gated.Load() {
			<-gate
		}
		return fixedQuotes(map[string]Quote{
			"BINANCE:BTCUSDT": quote(47000, -2), "BINANCE:DOGEUSDT": quote(0.3141, 7.34),
		})(syms)
	})
	t.Cleanup(func() { close(gate) })
	ts.asked(t)
	ts.awaitQuotes(t)
	ts.pickList(t, "Swing")
	ts.asked(t)
	ts.awaitQuotes(t)
	if got := ts.rowTexts(t, "DOGEUSDT"); len(got) < 2 || got[1] != "0.3141" {
		t.Fatalf("Swing's row says %q", got)
	}
	gated.Store(true) // Main's next answer doesn't come
	ts.pickList(t, "Main")
	ts.asked(t)
	if got := ts.rowTexts(t, "BTCUSDT"); !slices.Equal(got, []string{"BTCUSDT", "47,000.00", "−959.18", "−2.00%"}) {
		t.Errorf("Main shown again says %q before its quotes came, want the prices it had", got)
	}
}

// The goroutine measures the numbers' texts for the window's metric, with its own shaper, so that the UI
// thread doesn't; they are as wide as the UI thread measures them.
func TestQuotesAreMeasuredOnTheGoroutine(t *testing.T) {
	gate := make(chan struct{})
	answer := fixedQuotes(map[string]Quote{
		"BINANCE:BTCUSDT": quote(47000, -2), "BINANCE:ETHUSDT": quote(1500.25, 1.5), "US:AAPL": quote(350, 0),
	})
	ts, _ := quoteShell(t, twoLists, func(syms []string) (map[string]Quote, error) {
		<-gate // until no frame is due
		return answer(syms)
	})
	ts.asked(t)
	close(gate)
	// What the goroutine handed over, before a frame of the UI thread has seen it.
	for end := time.Now().Add(5 * time.Second); !ts.handedOver(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no quotes were handed over")
		}
	}
	f := &ts.watchlist.feed
	f.mu.Lock()
	batch := f.batch
	f.mu.Unlock()
	if len(batch) != 3 {
		t.Fatalf("%d quotes were handed over, want 3", len(batch))
	}
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	for sym, q := range batch {
		if q.measured != gtx.Metric {
			t.Errorf("%s's texts were measured for %v, want the window's %v", sym, q.measured, gtx.Metric)
		}
		for c := wlLast; c < wlCols; c++ {
			if want := ts.th.MeasureFigures(gtx, q.text[c], kit.Quote); q.width[c] != want {
				t.Errorf("%s's %q is %d px wide as the goroutine measured it, want %d", sym, q.text[c], q.width[c], want)
			}
		}
	}

	// 500 changed prices cost the UI thread no measuring.
	syms := make([]string, 500)
	reply := map[string]Quote{}
	for i := range syms {
		syms[i] = fmt.Sprintf("S%03d", i)
		reply[syms[i]] = quote(float64(1000+i)+0.25, 1)
	}
	measured := 0
	next, _ := makeQuotes(syms, syms, reply, nil, func(q *wlQuote) {
		measured++
		q.measure(kit.NewTheme(theme.Dark, ts.shaper), gtx.Metric)
	})
	if measured != 500 {
		t.Fatalf("%d of 500 quotes were measured", measured)
	}
	for _, q := range next {
		if q.measured != gtx.Metric {
			t.Fatal("a quote of the batch wasn't measured")
		}
	}
}

// The same symbols in another order are no change: a list reordered (by a drag, or in a browser tab) sends
// no request.
func TestAReorderAsksForNoQuotes(t *testing.T) {
	ts, _ := quoteShell(t, twoLists, fixedQuotes(nil))
	ts.asked(t)
	ts.store.Update("browser", func(st *state.State) {
		st.Watchlists.Set("Main", []string{"US:AAPL", "BINANCE:BTCUSDT", "BINANCE:ETHUSDT"})
	})
	ts.w.Frame()
	if got, want := ts.tickers(), []string{"AAPL", "BTCUSDT", "ETHUSDT"}; !slices.Equal(got, want) {
		t.Fatalf("the rows are %q, want %q", got, want)
	}
	ts.noRequest(t, "after a reorder")
	ts.w.Frame()
	ts.noRequest(t, "the frame after it")
}

// While the window can't be seen, no quotes are asked for; the next tick after it shows again asks.
func TestNoQuotesWhileTheWindowIsHidden(t *testing.T) {
	var hidden atomic.Bool
	ft := newFakeTicker()
	ts := openTestShellWith(t, twoLists, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.quoted = make(chan []string, 64)
		cfg.quoteTicker = ft.make
		cfg.Visible = func() bool { return !hidden.Load() }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.asked(t)
	hidden.Store(true)
	for range 3 {
		if !ft.tick(5 * time.Second) {
			t.Fatal("a tick wasn't taken")
		}
	}
	ft.tick(5 * time.Second)
	ts.noRequest(t, "while the window is hidden")
	hidden.Store(false)
	ft.tick(5 * time.Second)
	ts.asked(t)
}

// A symbol taken out of every list loses its quote, also while it is off screen.
func TestASymbolInNoListLosesItsQuote(t *testing.T) {
	ts, _ := quoteShell(t, twoLists, fixedQuotes(map[string]Quote{
		"BINANCE:BTCUSDT": quote(47000, -2), "BINANCE:DOGEUSDT": quote(0.3141, 7.34),
	}))
	ts.asked(t)
	ts.awaitQuotes(t)
	ts.pickList(t, "Swing")
	ts.asked(t)
	ts.awaitQuotes(t)
	ts.pickList(t, "Main")
	ts.asked(t)
	if ts.watchlist.quotes["BINANCE:DOGEUSDT"] == nil {
		t.Fatal("DOGEUSDT's quote went when its list went off screen")
	}
	ts.store.Update("browser", func(st *state.State) { st.Watchlists.Set("Swing", []string{"US:NVDA"}) })
	ts.w.Frame()
	ts.asked(t) // the lists' symbols changed
	ts.awaitQuotes(t)
	if q := ts.watchlist.quotes["BINANCE:DOGEUSDT"]; q != nil {
		t.Error("DOGEUSDT, in no list now, keeps its quote")
	}
	if ts.watchlist.quotes["BINANCE:BTCUSDT"] == nil {
		t.Error("BTCUSDT lost its quote")
	}
}

// A window that shows again has its quotes asked for at once, by the frame it gets, not at the next tick.
func TestQuotesAreAskedAtOnceWhenTheWindowShows(t *testing.T) {
	var hidden atomic.Bool
	ft := newFakeTicker()
	ts := openTestShellWith(t, twoLists, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.quoted = make(chan []string, 64)
		cfg.quoteTicker = ft.make
		cfg.Visible = func() bool { return !hidden.Load() }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.asked(t)
	hidden.Store(true)
	if !ft.tick(5 * time.Second) {
		t.Fatal("a tick wasn't taken")
	}
	ft.tick(5 * time.Second) // taken once the skipping tick's turn is over
	ts.noRequest(t, "while the window is hidden")
	ts.w.Frame()
	ts.noRequest(t, "a frame while it is hidden")
	hidden.Store(false)
	ts.w.Frame()
	ts.asked(t)
	ts.w.Frame()
	ts.noRequest(t, "a second frame after it showed")
}

// A quote whose source sends its close has the change from it: Nasdaq rounds AAPL's percent to 1.26 where the
// day's is 1.2652 % (+4.22 at 337.76), and the change worked back from the percent would say 4.20.
func TestAQuoteTakesItsSourcesClose(t *testing.T) {
	got := newWlQuote("US:AAPL", Quote{Price: 337.76, ChangePct: 1.26, PrevClose: 333.54}, nil)
	if got.text[wlChg] != "4.22" || got.text[wlPct] != "1.27%" || got.prev != 333.54 {
		t.Errorf("with the close 333.54 the row says %q %q (close %v), want 4.22 1.27%%", got.text[wlChg], got.text[wlPct], got.prev)
	}
	if got := newWlQuote("US:AAPL", Quote{Price: 337.76, ChangePct: 1.26}, nil); got.text[wlChg] != "4.20" {
		t.Errorf("without a close the row says %q, want the 4.20 the percent gives", got.text[wlChg])
	}
	// The same close and price are the same quote, though the percent is worked out again.
	last := map[string]*wlQuote{"US:AAPL": got}
	q := Quote{Price: 337.76, ChangePct: 1.26, PrevClose: 333.54}
	first, _ := makeQuotes([]string{"US:AAPL"}, []string{"US:AAPL"}, map[string]Quote{"US:AAPL": q}, last, nil)
	if _, changed := makeQuotes([]string{"US:AAPL"}, []string{"US:AAPL"}, map[string]Quote{"US:AAPL": q}, first, nil); changed {
		t.Error("the same quote with its close is a new one")
	}
}
