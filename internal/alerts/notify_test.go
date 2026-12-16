package alerts_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/store"
)

// at is m's clock, set to t, and a way to move it.
func at(m *alerts.Manager, t time.Time) func(time.Duration) {
	m.Now = func() time.Time { return t }
	return func(d time.Duration) { t = t.Add(d) }
}

// logged is the entries of the alert log that aren't fires: those with no price.
func notes(m *alerts.Manager) []string {
	var out []string
	for _, e := range m.History() {
		if !e.Has("price") {
			out = append(out, backtest.String(backtest.Prop(e, "text")))
		}
	}
	return out
}

func get(m *alerts.Manager, key string) any { return backtest.Prop(m.List()[0], key) }

func TestAnExpiredAlertStops(t *testing.T) {
	m := setup(t)
	at(m, time.Date(2027, 1, 4, 10, 0, 0, 0, time.UTC))
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerMinute","expires":"2027-01-04T09:00:00.000Z"}`)
	evaluate(t, m)
	if get(m, "active") != false || get(m, "stopReason") != "expired" {
		t.Errorf("active %v, stopReason %v", get(m, "active"), get(m, "stopReason"))
	}
	if n := len(notes(m)); n != 1 || !strings.Contains(notes(m)[0], "expired") {
		t.Errorf("the log: %v", notes(m))
	}
	evaluate(t, m)
	if n := len(firedFor(m, a)) - len(notes(m)); n != 0 {
		t.Errorf("an expired alert fired %d times", n)
	}
}

func TestRestartingAnExpiredAlert(t *testing.T) {
	m := setup(t)
	move := at(m, time.Date(2027, 1, 4, 10, 0, 0, 0, time.UTC))
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerMinute","expires":"2027-01-04T09:00:00.000Z"}`)
	evaluate(t, m)
	if _, err := m.Update(id(a), obj(t, `{"active":true}`)); err != nil {
		t.Fatal(err)
	}
	if get(m, "stopReason") != backtest.Undefined || get(m, "active") != true {
		t.Errorf("restarted: stopReason %v, active %v", get(m, "stopReason"), get(m, "active"))
	}
	evaluate(t, m)
	if get(m, "active") != false || get(m, "stopReason") != "expired" || len(notes(m)) != 2 {
		t.Errorf("still past its expiry: active %v, stopReason %v, log %v", get(m, "active"), get(m, "stopReason"), notes(m))
	}
	move(time.Minute)
	if _, err := m.Update(id(a), obj(t, `{"active":true,"expires":"2027-02-01T00:00:00.000Z"}`)); err != nil {
		t.Fatal(err)
	}
	evaluate(t, m)
	if get(m, "active") != true || len(m.History())-len(notes(m)) != 1 {
		t.Errorf("with its expiry moved on: active %v, %d fires", get(m, "active"), len(m.History())-len(notes(m)))
	}
}

func TestOpenEndedNeverExpires(t *testing.T) {
	m := setup(t)
	at(m, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1000,"expires":null}`)
	evaluate(t, m)
	if get(m, "active") != true || get(m, "stopReason") != backtest.Undefined {
		t.Errorf("active %v, stopReason %v", get(m, "active"), get(m, "stopReason"))
	}
}

func TestAWatchlistAlertCannotBeOpenEnded(t *testing.T) {
	m := setup(t)
	refused(t, m, `{"watchlist":"L","tf":"1D","left":"close","op":">","right":1,"expires":null}`, "A watchlist alert needs an expiry")
	add(t, m, `{"watchlist":"L","tf":"1D","left":"close","op":">","right":1,"expires":"2027-03-01T00:00:00.000Z"}`)
	// Today's browser sends no expiry at all, and its watchlist alerts are made as before.
	add(t, m, `{"watchlist":"L","tf":"1D","left":"close","op":">","right":1}`)
}

func TestAStaleAlertIsTurnedOff(t *testing.T) {
	m := setup(t)
	now := time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)
	at(m, now)
	iso := func(d time.Duration) string { return now.Add(-d).Format("2006-01-02T15:04:05.000Z") }
	month := 30 * 24 * time.Hour
	one := func(id, more string) string {
		return `{"id":"` + id + `","symbol":"X","tf":"1D","left":"close","op":">","right":1,"match":"all","indicators":{},"trigger":"oncePerMinute","webhook":"","message":"","active":true,"createdAt":"` + iso(13*month) + `","lastBar":null,"fired":0` + more + `}`
	}
	os.WriteFile(store.Path("alerts"), []byte(`[`+one("stale", "")+`,`+one("fired", `,"lastFiredAt":"`+iso(6*month)+`"`)+`,`+one("edited", `,"editedAt":"`+iso(6*month)+`"`)+`]`), 0o600)
	m.Load()
	state := map[string]string{}
	for _, a := range m.List() {
		state[id(a)] = backtest.String(backtest.Prop(a, "active")) + " " + backtest.String(backtest.Prop(a, "stopReason"))
	}
	if state["stale"] != "false stale" || state["fired"] != "true undefined" || state["edited"] != "true undefined" {
		t.Errorf("at start: %v", state)
	}
	if n := notes(m); len(n) != 1 || !strings.Contains(n[0], "year") {
		t.Errorf("the log: %v", n)
	}
	if _, err := m.Update("stale", obj(t, `{"active":true}`)); err != nil {
		t.Fatal(err)
	}
	evaluate(t, m)
	for _, a := range m.List() {
		if id(a) == "stale" && (backtest.Prop(a, "active") != true || backtest.Prop(a, "editedAt") != now.Format("2006-01-02T15:04:05.000Z")) {
			t.Errorf("restarted by a PATCH: active %v, editedAt %v", backtest.Prop(a, "active"), backtest.Prop(a, "editedAt"))
		}
	}
	fires := 0
	for _, e := range firedFor(m, obj(t, `{"id":"stale"}`)) {
		if e.Has("price") {
			fires++
		}
	}
	if fires != 1 {
		t.Errorf("the restarted alert fired %d times", fires)
	}
}

// hook is a webhook that keeps what it gets.
type hook struct {
	mu     sync.Mutex
	bodies []string
	types  []string
	paths  []string
	srv    *httptest.Server
}

func newHook(t *testing.T) *hook {
	h := &hook{}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.bodies, h.types, h.paths = append(h.bodies, string(b)), append(h.types, r.Header.Get("Content-Type")), append(h.paths, r.URL.Path)
		h.mu.Unlock()
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func TestPlainTextWebhook(t *testing.T) {
	m := setup(t)
	h := newHook(t)
	add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"message":"BTC broke out","notify":{"webhook":"`+h.srv.URL+`","plainText":true}}`)
	evaluate(t, m)
	if len(h.bodies) != 1 || h.bodies[0] != "BTC broke out" || !strings.HasPrefix(h.types[0], "text/plain") {
		t.Errorf("bodies %q, types %q", h.bodies, h.types)
	}
}

func TestNotifyWebhookAndTheOldField(t *testing.T) {
	m := setup(t)
	h := newHook(t)
	add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"notify":{"webhook":"`+h.srv.URL+`/new"}}`)
	add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"webhook":"`+h.srv.URL+`/old"}`)
	add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"webhook":"`+h.srv.URL+`/old","notify":{"webhook":"`+h.srv.URL+`/both"}}`)
	add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"webhook":"`+h.srv.URL+`/fallback","notify":{"webhook":""}}`)
	evaluate(t, m)
	got := strings.Join(h.paths, ",")
	for _, p := range []string{"/new", "/old", "/both", "/fallback"} {
		if strings.Count(got, p) != 1 {
			t.Errorf("%s: sent to %s", p, got)
		}
	}
	if strings.Contains(got, "/old,/old") || len(h.paths) != 4 {
		t.Errorf("sent to %s", got)
	}
	refused(t, m, `{"symbol":"X","left":"close","op":">","right":1,"notify":{"webhook":"ftp://x"}}`, "Webhook must be an http(s) URL")
}

func TestAPatchKeepsTheFiredCount(t *testing.T) {
	m := setup(t)
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"trigger":"oncePerMinute"}`)
	evaluate(t, m)
	before := m.List()[0]
	u, err := m.Update(id(a), obj(t, `{"name":"BTC breakout"}`))
	if err != nil {
		t.Fatal(err)
	}
	if backtest.Prop(u, "fired") != 1.0 || backtest.Prop(u, "lastFiredAt") != backtest.Prop(before, "lastFiredAt") || backtest.Prop(u, "name") != "BTC breakout" {
		t.Errorf("after the PATCH: fired %v, lastFiredAt %v", backtest.Prop(u, "fired"), backtest.Prop(u, "lastFiredAt"))
	}
}

// An alert's soundSecs is anyone's to set, a paired browser's too, and the apps render a sound that long:
// only a finite number from 0 to MaxSoundSecs is taken, on a new alert and on an edit.
func TestNotifySoundSecsIsBounded(t *testing.T) {
	m := setup(t)
	const base = `{"symbol":"X","left":"close","op":">","right":1,"notify":{"sound":"chime","soundSecs":`
	for _, ok := range []string{"0", "2", "0.5", "60"} {
		add(t, m, base+ok+`}}`)
	}
	add(t, m, `{"symbol":"X","left":"close","op":">","right":1,"notify":{"sound":"chime"}}`)
	const msg = "soundSecs must be a number of seconds from 0 to 60"
	for _, bad := range []string{"1e12", "60.5", "-1", `"Infinity"`, `"2"`, "true", "[2]"} {
		refused(t, m, base+bad+`}}`, msg)
	}
	a := add(t, m, base+`2}}`)
	if _, err := m.UpdateAs(id(a), obj(t, `{"notify":{"sound":"chime","soundSecs":1e12}}`), alerts.Paired); err == nil || !strings.Contains(err.Error(), msg) {
		t.Errorf("an edit to 1e12 seconds: %v", err)
	}
}
