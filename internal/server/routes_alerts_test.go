package server_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/server"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// The checker looks at the lists in memory, which a file that isn't written yet doesn't have.
func TestAlertOnAWatchlistOfTheProcess(t *testing.T) {
	srv, do := testServer(t)
	st := srv.Config.Handler.(*server.Server).State()
	if code, b := do("POST", "/api/alerts", `{"watchlist":"Main","tf":"1D","left":"close","op":">","right":1}`); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	st.Update("desktop", func(s *state.State) {
		s.Watchlists = state.NewOrdered[[]string]()
		s.Watchlists.Set("Main", []string{"BINANCE:BTCUSDT", "US:AAPL"})
	})
	if code, b := do("POST", "/api/alerts/check", ""); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	if _, b := do("GET", "/api/alerts/log", ""); strings.Count(string(b), `"alertId"`) != 2 {
		t.Errorf("%s", b)
	}
	if err := st.Close(); err != nil {
		t.Error(err)
	}
}

// Ported from the alert tests in quant-terminal/test/server.test.js, through the real server.
func TestAlertRoutes(t *testing.T) {
	srv, do := testServer(t)
	// an open event stream sees fired alerts
	res, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	events := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			events <- sc.Text()
		}
	}()

	st, b := do("POST", "/api/alerts", `{"symbol":"BINANCE:BTCUSDT","tf":"1D","left":"close","op":">","right":1}`)
	if st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	var a struct{ ID string }
	json.Unmarshal(b, &a)
	if a.ID == "" {
		t.Fatalf("no id: %s", b)
	}
	if _, h := do("GET", "/api/health", ""); !strings.Contains(string(h), `"alerts":1`) {
		t.Errorf("health %s", h)
	}
	if st, b := do("POST", "/api/alerts/check", ""); st != 200 || string(b) != `{"ok":true}` {
		t.Errorf("check: %d %s", st, b)
	}
	_, b = do("GET", "/api/alerts/log", "")
	if !strings.Contains(string(b), `"alertId":"`+a.ID+`"`) {
		t.Errorf("the alert fired: %s", b)
	}
	if _, b2 := do("POST", "/api/alerts/log", ""); string(b2) != string(b) {
		t.Error("/api/alerts/log answers a POST as a GET, as in server.js")
	}
	found := false
	for !found {
		select {
		case line := <-events:
			found = strings.HasPrefix(line, "event: alert")
		case <-time.After(2 * time.Second):
			t.Fatal("no alert event on /api/events")
		}
	}
	if _, h := do("GET", "/api/health", ""); !strings.Contains(string(h), `"alerts":0`) {
		t.Errorf("health after a 'once' alert fired: %s", h)
	}

	// bad bodies and operators are refused up front
	for body, want := range map[string]int{
		`"x"`: 400,
		`{"symbol":"BTCUSDT","right":1,"op":"bogus"}`:                                                                    400,
		`{"symbol":"BTCUSDT","right":1,"op":">","left":"nope"}`:                                                          400,
		`{"symbol":"BTCUSDT","op":">","left":"rsi","right":70,"indicators":{"rsi":{"id":"rsi","params":{"length":14}}}}`: 200,
		`{"symbol":"X","conditions":[null]}`:                                                                             500,
	} {
		if st, b := do("POST", "/api/alerts", body); st != want {
			t.Errorf("%s: %d %s", body, st, b)
		}
	}
	if st, _ := do("PATCH", "/api/alerts/doesnotexist", "{}"); st != 404 {
		t.Errorf("PATCH of a missing alert: %d", st)
	}
	if st, b := do("PUT", "/api/alerts", "{}"); st != 404 || errorOf(b) != "Unknown endpoint" {
		t.Errorf("PUT /api/alerts: %d %s", st, b)
	}
	_, b = do("GET", "/api/alerts", "")
	var list []struct{ ID string }
	json.Unmarshal(b, &list)
	for _, x := range list {
		if st, b := do("PATCH", "/api/alerts/"+x.ID, `{"active":false}`); st != 200 || !strings.Contains(string(b), `"active":false`) {
			t.Errorf("PATCH: %d %s", st, b)
		}
		if st, b := do("DELETE", "/api/alerts/"+x.ID, ""); st != 200 || string(b) != `{"ok":true}` {
			t.Errorf("DELETE: %d %s", st, b)
		}
	}
	if _, b := do("GET", "/api/alerts", ""); string(b) != "[]" {
		t.Errorf("after deleting: %s", b)
	}
	// saved in the Node app's format
	if raw := store.ReadRaw("alerts"); string(raw) != "[]" {
		t.Errorf("alerts.json %s", raw)
	}
	// DELETE empties the log, the app's Clear log, and the file with it.
	if st, b := do("DELETE", "/api/alerts/log", ""); st != 200 || string(b) != `{"ok":true}` {
		t.Errorf("DELETE /api/alerts/log: %d %s", st, b)
	}
	if _, b := do("GET", "/api/alerts/log", ""); string(b) != "[]" {
		t.Errorf("the log after it was cleared: %s", b)
	}
	if raw := store.ReadRaw("alert-log"); string(raw) != "[]" {
		t.Errorf("alert-log.json %s", raw)
	}
}

// POST /api/alerts/check stays public API (docs/api.md) now that alerts are checked as prices arrive.
func TestTheCheckRouteStillWorks(t *testing.T) {
	_, do := testServer(t)
	if code, b := do("POST", "/api/alerts", `{"symbol":"BINANCE:BTCUSDT","tf":"1D","left":"open","op":">","right":1,"trigger":"oncePerBar"}`); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	if code, b := do("POST", "/api/alerts/check", ""); code != 200 || string(b) != `{"ok":true}` {
		t.Fatalf("check: %d %s", code, b)
	}
	if _, b := do("GET", "/api/alerts/log", ""); strings.Count(string(b), `"alertId"`) != 1 {
		t.Errorf("the check fired nothing: %s", b)
	}
}
