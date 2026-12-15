package main

import (
	"context"
	"slices"
	"sync"
	"testing"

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
	d.stopTabQuotes() // the test asks itself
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
	d.stopTabQuotes() // the test asks itself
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
	d.stopTabQuotes() // the test asks itself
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
	d.stopTabQuotes() // the test asks itself
	d.tabQuote.Store(nil)
	d.refreshQuotes(context.Background())
	got := d.tabLook(d.wins[0].tabs[0])
	if got.Symbol != "BTCUSDTETHUSDT" || got.Price != "3.50" {
		t.Errorf("the spread's tab reads %+v", got)
	}
}
