package alerts_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// An alert that is deleted, stopped or moved to another symbol, timeframe or watchlist while a check runs doesn't
// fire in it, nor send its webhook.
func TestAnAlertChangedDuringACheckDoesntFire(t *testing.T) {
	type setup2 struct {
		m    *alerts.Manager
		st   *state.Store
		sent *atomic.Int64
		url  string
	}
	start := func(t *testing.T) setup2 {
		m := setup(t)
		st, err := state.Open(store.DataDir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		m.UseState(st)
		saveLists(t, st, `{"L":["A","B","C"],"M":["A","B","C"]}`)
		var sent atomic.Int64
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sent.Add(1) }))
		t.Cleanup(srv.Close)
		return setup2{m, st, &sent, srv.URL}
	}
	// during runs change once, while the first bars of the check load.
	during := func(m *alerts.Manager, change func()) {
		old := m.Candles
		var once sync.Once
		m.Candles = func(ctx context.Context, s, tf string, l int) ([]series.Candle, error) {
			once.Do(change)
			return old(ctx, s, tf, l)
		}
	}
	for _, c := range []struct {
		name, alert string
		change      func(m *alerts.Manager, a *backtest.Object)
	}{
		{"deleted", `"symbol":"X"`, func(m *alerts.Manager, a *backtest.Object) { m.Remove(id(a)) }},
		{"stopped", `"symbol":"X"`, func(m *alerts.Manager, a *backtest.Object) { m.Update(id(a), obj(t, `{"active":false}`)) }},
		{"moved to another symbol", `"symbol":"X"`, func(m *alerts.Manager, a *backtest.Object) { m.Update(id(a), obj(t, `{"symbol":"Y"}`)) }},
		{"moved to another timeframe", `"symbol":"X"`, func(m *alerts.Manager, a *backtest.Object) { m.Update(id(a), obj(t, `{"tf":"1h"}`)) }},
		{"a watchlist's, deleted", `"watchlist":"L"`, func(m *alerts.Manager, a *backtest.Object) { m.Remove(id(a)) }},
		{"a watchlist's, stopped", `"watchlist":"L"`, func(m *alerts.Manager, a *backtest.Object) { m.Update(id(a), obj(t, `{"active":false}`)) }},
		{"a watchlist's, moved to another list", `"watchlist":"L"`, func(m *alerts.Manager, a *backtest.Object) { m.Update(id(a), obj(t, `{"watchlist":"M"}`)) }},
		{"the alerts loaded again", `"symbol":"X"`, func(m *alerts.Manager, a *backtest.Object) { m.Load() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := start(t)
			a := add(t, s.m, `{`+c.alert+`,"tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerBar","webhook":"`+s.url+`/a"}`)
			during(s.m, func() { c.change(s.m, a) })
			evaluate(t, s.m)
			if n := len(firedFor(s.m, a)); n != 0 || s.sent.Load() != 0 {
				t.Errorf("fired %d times, %d webhooks", n, s.sent.Load())
			}
		})
	}
}

// One deleted while another alert of its symbol sends its webhook doesn't fire either.
func TestAnAlertDeletedDuringAWebhookDoesntFire(t *testing.T) {
	m := setup(t)
	var b *backtest.Object
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/a" {
			m.Remove(id(b))
		}
	}))
	defer srv.Close()
	add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerBar","webhook":"`+srv.URL+`/a"}`)
	b = add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerBar","webhook":"`+srv.URL+`/b"}`)
	evaluate(t, m)
	if n := len(firedFor(m, b)); n != 0 || len(paths) != 1 {
		t.Errorf("fired %d times, webhooks %v", n, paths)
	}
}
