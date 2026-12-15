package main

import (
	"context"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/shell"
)

// quoteData answers Quotes with what it has, and keeps what was asked.
type quoteData struct {
	offlineData
	mu     sync.Mutex
	prices map[string]shell.Quote
	asked  [][]string
}

func (q *quoteData) Quotes(_ context.Context, syms []string) (map[string]shell.Quote, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.asked = append(q.asked, slices.Clone(syms))
	out := map[string]shell.Quote{}
	for _, s := range syms {
		if p, ok := q.prices[s]; ok {
			out[s] = p
		}
	}
	return out, nil
}

func (q *quoteData) requests() [][]string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.asked)
}

// One request asks for the distinct symbols of every tab in a visible window, those of tabs in the background
// too, and each tab shows its own price (35.5).
func TestEveryTabsSymbolIsQuotedOnce(t *testing.T) {
	data := &quoteData{prices: map[string]shell.Quote{
		"A:ONE": {Price: 100, ChangePct: 1.5},
		"B:ONE": {Price: 250.5, ChangePct: -2},
	}}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	stopQuotes(d) // the test asks itself
	data.asked = nil
	d.tabQuote.Store(nil)
	if !d.refreshQuotes(context.Background()) {
		t.Fatal("the first answer changed nothing")
	}
	reqs := data.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	got := slices.Clone(reqs[0])
	slices.Sort(got)
	if !slices.Equal(got, []string{"A:ONE", "B:ONE"}) {
		t.Errorf("the request has %q: the tabs' symbols, each once", got)
	}
	// Window 0 shows B; tab A is in the background and has its price all the same.
	w := d.wins[0]
	a, b := d.tabLook(w.tabs[0]), d.tabLook(w.tabs[1])
	if a.Price != "100.00" || a.Change != "1.5%" || a.Dir != 1 || b.Price != "250.50" || b.Dir != -1 {
		t.Errorf("the tabs read %+v and %+v", a, b)
	}
	// The same prices again change nothing, so that no frame is asked for.
	if d.refreshQuotes(context.Background()) {
		t.Error("an answer with the same prices said it changed")
	}
	// A price that moves does.
	data.mu.Lock()
	data.prices["A:ONE"] = shell.Quote{Price: 101, ChangePct: 2}
	data.mu.Unlock()
	if ch := d.refreshQuotes(context.Background()); !ch || d.tabLook(w.tabs[0]).Price != "101.00" {
		t.Errorf("a new price wasn't taken: changed %v, tab %+v", ch, d.tabLook(w.tabs[0]))
	}
}

// A symbol that can't be quoted shows no price, and what it had before is gone.
func TestASymbolThatCantBeQuotedShowsNoPrice(t *testing.T) {
	data := &quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Err: "no data"}}}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	stopQuotes(d) // the test asks itself
	d.tabQuote.Store(nil)
	d.refreshQuotes(context.Background())
	w := d.wins[0]
	if a, b := d.tabLook(w.tabs[0]), d.tabLook(w.tabs[1]); a.Price == "" || b.Price != "" {
		t.Errorf("A reads %+v, B (an error) %+v", a, b)
	}
	data.mu.Lock()
	delete(data.prices, "A:ONE")
	data.mu.Unlock()
	d.refreshQuotes(context.Background())
	if a := d.tabLook(w.tabs[0]); a.Price != "" {
		t.Errorf("a symbol that went unanswered still reads %q", a.Price)
	}
}

// Nothing is asked for while every window is hidden or minimised, and no tab keeps a price from before.
func TestNoQuotesWhileEveryWindowIsHidden(t *testing.T) {
	data := &quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Price: 200}}}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	stopQuotes(d) // the test asks itself
	d.tabQuote.Store(nil)
	d.refreshQuotes(context.Background())
	// One window visible: only its tabs' symbols.
	d.mu.Lock()
	d.wins[0].minimized = true
	d.mu.Unlock()
	data.mu.Lock()
	data.asked = nil
	data.mu.Unlock()
	d.refreshQuotes(context.Background())
	if r := data.requests(); len(r) != 1 || !slices.Equal(r[0], []string{"B:ONE"}) {
		t.Errorf("with window 0 minimised the request is %q, want B:ONE alone", r)
	}
	d.mu.Lock()
	d.wins[1].minimized = true
	d.mu.Unlock()
	data.mu.Lock()
	data.asked = nil
	data.mu.Unlock()
	d.refreshQuotes(context.Background())
	if r := data.requests(); len(r) != 0 {
		t.Errorf("every window minimised, and %q was asked", r)
	}
	if a := d.tabLook(d.wins[0].tabs[0]); a.Price != "" {
		t.Errorf("a tab reads %q with every window hidden", a.Price)
	}
}

// A spread's tab finds its price under the name the shell gives the spread.
func TestASpreadsTabFindsItsPrice(t *testing.T) {
	const spread = "SPREAD:BINANCE:BTCUSDT BINANCE:ETHUSDT"
	state := `{"layoutId":"S","layouts":{"S":{"name":"Pair","layout":"s","panes":[{"symbol":"` + spread + `","tf":"1h"}],"active":0,"opened":9}}}`
	data := &quoteData{prices: map[string]shell.Quote{spread: {Price: 3.5, ChangePct: 1}}}
	d, _, _ := deskOn(t, state, "", data, mainScreen)
	stopQuotes(d) // the test asks itself
	d.tabQuote.Store(nil)
	d.refreshQuotes(context.Background())
	got := d.tabLook(d.wins[0].tabs[0])
	if got.Symbol != "BTCUSDTETHUSDT" || got.Price != "3.50" {
		t.Errorf("the spread's tab reads %+v", got)
	}
}

// stopQuotes ends the desktop's own request loop and waits for a request it left under way, so that the test asks
// for what it wants to ask for.
func stopQuotes(d *desktop) {
	d.stopTabQuotes()
	for end := time.Now().Add(2 * time.Second); d.quoteBusy.Load() && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
}

// hangData answers Quotes only when release is closed, and ignores its context, as providers.GetQuotes does.
type hangData struct {
	quoteData
	release chan struct{}
	started atomic.Int32
}

func (h *hangData) Quotes(_ context.Context, syms []string) (map[string]shell.Quote, error) {
	h.started.Add(1)
	<-h.release
	return h.quoteData.Quotes(context.Background(), syms)
}

// The app closes without waiting for a quote request, and nothing is written when the request answers after.
func TestClosingNeverWaitsForAQuoteRequest(t *testing.T) {
	data := &hangData{quoteData: quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Price: 200}}}, release: make(chan struct{})}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	for data.started.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	done := make(chan struct{})
	go func() { d.close(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		close(data.release)
		t.Fatal("close() waits for a request that ignores its context")
	}
	close(data.release)
	time.Sleep(50 * time.Millisecond) // the request answers after the close
	if q := d.tabQuote.Load(); q != nil && len(*q) > 0 {
		t.Errorf("prices were written after close: %v", *q)
	}
	if n := data.started.Load(); n != 1 {
		t.Errorf("%d requests started, want the one", n)
	}
}

// A request that has had no answer for the stuck limit says so in the log, once.
func TestAStuckQuoteRequestIsLoggedOnce(t *testing.T) {
	data := &hangData{quoteData: quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Price: 200}}}, release: make(chan struct{})}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	d.stopTabQuotes()
	for data.started.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	defer close(data.release)
	var buf syncBuffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	old := tabQuoteStuck
	tabQuoteStuck = 30 * time.Millisecond
	defer func() { tabQuoteStuck = old }()
	// The first request was made with the old limit (a minute); the next one is started once it returns.
	data.release <- struct{}{}
	for d.quoteBusy.Load() {
		time.Sleep(time.Millisecond)
	}
	go d.refreshQuotes(context.Background())
	time.Sleep(200 * time.Millisecond)
	if n := strings.Count(buf.String(), "quote request"); n != 1 {
		t.Errorf("the log says it %d times: %q", n, buf.String())
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// A request that outlasts its timeout isn't followed by another until it returns: at most one is under way.
func TestAtMostOneQuoteRequestIsUnderWay(t *testing.T) {
	data := &hangData{quoteData: quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Price: 200}}}, release: make(chan struct{})}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	d.stopTabQuotes()
	for data.started.Load() == 0 {
		time.Sleep(time.Millisecond) // the first, from the loop that stopped
	}
	old := tabQuoteTimeout
	tabQuoteTimeout = 20 * time.Millisecond
	defer func() { tabQuoteTimeout = old }()
	for range 5 {
		d.refreshQuotes(context.Background())
	}
	if n := data.started.Load(); n != 1 {
		t.Errorf("%d requests started while the first was under way", n)
	}
	close(data.release)
	deadline := time.Now().Add(2 * time.Second)
	for d.quoteBusy.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !d.refreshQuotes(context.Background()) {
		t.Error("with the first request returned, the next one took no price")
	}
}

// A tab on its way from one window to another is asked for too, so that it arrives with its price.
func TestAMovingTabKeepsItsPrice(t *testing.T) {
	data := &quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Price: 200}}}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	stopQuotes(d)
	d.tabQuote.Store(nil)
	tab := d.wins[0].tabs[0] // A, in window 0
	d.mu.Lock()
	d.wins[0].minimized = true // so that only window 1, which shows B, can be seen
	d.moving[tab] = struct{}{}
	d.mu.Unlock()
	if got := d.visibleSymbols(); !slices.Equal(got, []string{"B:ONE", "A:ONE"}) {
		t.Errorf("the symbols to ask for are %q, want B:ONE and the moving A:ONE", got)
	}
}

// The loop asks again when a window comes into view, or a tab arrives, and never more often than its gap.
func TestTheLoopAsksAgainWhenAWindowComesBackAndKeepsItsGap(t *testing.T) {
	data := &quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Price: 200}}}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	stopQuotes(d)
	var covered atomic.Bool
	covered.Store(true)
	d.visibleView = func(uintptr) bool { return !covered.Load() }
	d.quoteGap = 40 * time.Millisecond
	data.mu.Lock()
	data.asked = nil
	data.mu.Unlock()
	d.startTabQuotes(time.Hour) // the timer never asks here: only a change does
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
			if ok() {
				return
			}
		}
		t.Fatalf("timed out waiting for %s", what)
	}
	time.Sleep(100 * time.Millisecond)
	if n := len(data.requests()); n != 0 {
		t.Fatalf("%d requests with every window covered", n)
	}
	covered.Store(false) // no poke: the loop looks by itself, as macOS sends no event for a window uncovered
	waitFor("a request after the windows came into view", func() bool { return len(data.requests()) >= 1 })
	waitFor("the prices", func() bool { return d.tabLook(d.wins[0].tabs[1]).Price != "" })
	// A flurry of changes of the symbols: one request each gap at most.
	before := len(data.requests())
	start := time.Now()
	for i := range 30 { // every poke finds other symbols: a window seen and not seen in turn
		d.mu.Lock()
		d.wins[0].minimized = i%2 == 1
		d.mu.Unlock()
		d.pokeQuotes()
		time.Sleep(time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)
	if n, max := len(data.requests())-before, int(time.Since(start)/(40*time.Millisecond))+1; n > max {
		t.Errorf("%d requests in %v, gap 40 ms", n, time.Since(start))
	} else if n == 0 {
		t.Error("the changed symbols were never asked for")
	}
	stopQuotes(d)
}

// A window closing while the loop runs is no data race: closed windows leave d.wins under its lock.
func TestAWindowClosingWhileTheLoopRuns(t *testing.T) {
	data := &quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Price: 200}}}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	d.goos = "linux"
	stopQuotes(d)
	d.quoteGap = time.Millisecond
	d.startTabQuotes(time.Millisecond)
	for range 20 {
		d.refreshQuotes(context.Background())
		time.Sleep(time.Millisecond)
	}
	d.windowClosed(d.wins[1])
	time.Sleep(20 * time.Millisecond)
}

// A layout with a replay saved shows no price until its shell says the cut's: never the live one.
func TestATabWithASavedReplayHasNoLivePrice(t *testing.T) {
	state := `{"layoutId":"A","layouts":{` +
		`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"active":0,"opened":9,"replay":{"at":1700000000,"mode":"one","chart":0}},` +
		`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"B:ONE","tf":"1h"}],"active":0,"opened":5}}}`
	data := &quoteData{prices: map[string]shell.Quote{"A:ONE": {Price: 100}, "B:ONE": {Price: 200}}}
	d, _, _ := deskOn(t, state, oneWindowAB, data, mainScreen)
	stopQuotes(d)
	d.refreshQuotes(context.Background())
	w := d.wins[0]
	if a, b := d.tabLook(w.tabs[0]), d.tabLook(w.tabs[1]); a.Price != "" || b.Price != "200.00" {
		t.Errorf("the replaying tab reads %+v, the other %+v", a, b)
	}
}
