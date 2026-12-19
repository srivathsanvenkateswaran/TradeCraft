package alerts_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// Ported from the alert tests in quant-terminal/test/server.test.js (create, refuse, "once" under
// overlapping checks, watchlists, multi-condition and drawn-line alerts), plus the file format, the
// webhook shapes and the triggers.

// setup points the store at a fresh folder and returns a manager whose bars are fixed: rising
// closes from 100, so "close > 1" holds on the last bar.
func setup(t *testing.T) *alerts.Manager {
	t.Helper()
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	m := alerts.New()
	m.Load()
	m.Candles = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
		if symbol == "FAIL" {
			return nil, errors.New("no data")
		}
		return rising(60), nil
	}
	return m
}

func rising(n int) []series.Candle {
	out := make([]series.Candle, n)
	for i := range out {
		c := 100 + float64(i)
		out[i] = series.Candle{Time: 1700000000 + int64(i)*86400, Open: c, High: c + 1, Low: c - 1, Close: c, Volume: 1}
	}
	return out
}

func obj(t *testing.T, s string) *backtest.Object {
	t.Helper()
	v, err := backtest.Decode([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*backtest.Object)
}

func add(t *testing.T, m *alerts.Manager, s string) *backtest.Object {
	t.Helper()
	a, err := m.Add(obj(t, s))
	if err != nil {
		t.Fatalf("add %s: %v", s, err)
	}
	return a
}

func id(a *backtest.Object) string { v, _ := a.Get("id"); return v.(string) }

func firedFor(m *alerts.Manager, a *backtest.Object) []*backtest.Object {
	var out []*backtest.Object
	for _, e := range m.History() {
		if v, _ := e.Get("alertId"); v == id(a) {
			out = append(out, e)
		}
	}
	return out
}

func evaluate(t *testing.T, m *alerts.Manager) {
	t.Helper()
	if err := m.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestAlertsCanBeCreatedListedFiredAndDeleted(t *testing.T) {
	m := setup(t)
	var events []*backtest.Object
	m.OnFire(func(e *backtest.Object) { events = append(events, e) })
	a := add(t, m, `{"symbol":"BINANCE:BTCUSDT","tf":"1D","left":"close","op":">","right":1}`)
	if len(m.List()) != 1 || m.ActiveCount() != 1 {
		t.Fatalf("list %d, active %d", len(m.List()), m.ActiveCount())
	}
	evaluate(t, m)
	fired := firedFor(m, a)
	if len(fired) != 1 || len(events) != 1 {
		t.Fatalf("fired %d, events %d", len(fired), len(events))
	}
	b, _ := backtest.Marshal(fired[0])
	var e map[string]any
	json.Unmarshal(b, &e)
	if e["text"] != "Alert: BINANCE:BTCUSDT 1D: close Greater Than 1 (price 159)" || e["price"] != 159.0 || e["symbol"] != "BINANCE:BTCUSDT" || e["tf"] != "1D" {
		t.Errorf("event %s", b)
	}
	var keys []string
	for _, k := range fired[0].Keys() {
		keys = append(keys, k)
	}
	// After the Node app's keys, what the alert was when it fired, for the apps' log.
	if strings.Join(keys, ",") != "id,alertId,symbol,tf,text,price,barTime,at,conditions,match,indicators" {
		t.Errorf("event keys %v", keys)
	}
	if c := alerts.ConditionsOf(fired[0]); len(c) != 1 || backtest.Prop(c[0], "op") != ">" || backtest.Prop(c[0], "right") != 1.0 {
		t.Errorf("the event's conditions are %v", c)
	}
	if m.ActiveCount() != 0 {
		t.Error("a 'once' alert turns itself off after firing")
	}
	got := m.List()[0]
	if v, _ := got.Get("fired"); v != 1.0 {
		t.Errorf("fired %v", v)
	}
	if err := m.Remove(id(a)); err != nil {
		t.Fatal(err)
	}
	if len(m.List()) != 0 {
		t.Error("not deleted")
	}
}

func TestNewAlertShapeAndDefaults(t *testing.T) {
	m := setup(t)
	now := time.Date(2026, 12, 6, 10, 0, 0, 123e6, time.UTC)
	m.Now = func() time.Time { return now }
	a := add(t, m, `{"symbol":"BTCUSDT","conditions":[{"left":"close","op":"<","right":5}]}`)
	b, _ := backtest.Marshal(a)
	want := `{"id":"` + id(a) + `","symbol":"BTCUSDT","tf":"1m","left":"close","op":"<","right":5,"conditions":[{"left":"close","op":"<","right":5}],"match":"all","indicators":{},"trigger":"once","webhook":"","message":"","active":true,"createdAt":"2026-12-06T10:00:00.123Z","lastBar":null,"fired":0,"editedAt":"2026-12-06T10:00:00.123Z"}`
	if string(b) != want {
		t.Errorf("\n got %s\nwant %s", b, want)
	}
	if len(id(a)) != 36 || id(a)[14] != '4' {
		t.Errorf("id %q is not a v4 UUID", id(a))
	}
	// A watchlist alert has an empty symbol; a key PATCHed in later lands where JS puts it.
	w := add(t, m, `{"watchlist":"Main","symbol":"IGNORED","left":"close","op":">","right":0}`)
	if v, _ := w.Get("symbol"); v != "" {
		t.Errorf("symbol %v", v)
	}
	u, err := m.Update(id(a), obj(t, `{"watchlist":"Main","zz":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if k := strings.Join(u.Keys(), ","); !strings.HasPrefix(k, "id,symbol,watchlist,tf,") || !strings.HasSuffix(k, ",fired,editedAt,zz") {
		t.Errorf("keys after PATCH: %s", k)
	}
}

func TestBadAlertsAreRefusedUpFront(t *testing.T) {
	m := setup(t)
	for body, want := range map[string]string{
		`{"symbol":"BTCUSDT","right":1,"op":"bogus"}`:                                           `Unknown operator "bogus". Use one of >, <, >=, <=, crossesAbove, crossesBelow, crosses, enteringChannel, exitingChannel, insideChannel, outsideChannel, movingUp, movingDown, movingUpPct, movingDownPct`,
		`{"symbol":"BTCUSDT","right":1,"op":">","left":"nope"}`:                                 `Unknown operand "nope". Define it under indicators or use a price field or number.`,
		`{"tf":"1D","left":"close","op":">","right":0}`:                                         "An alert needs a symbol or a watchlist",
		`{"watchlist":5,"left":"close","op":">","right":0}`:                                     "watchlist must be the name of one of your watchlists",
		`{"symbol":"X","op":">"}`:                                                               "An alert needs something to compare against",
		`{"symbol":"X","op":">","right":""}`:                                                    "An alert needs something to compare against",
		`{"symbol":"X","op":">","right":1,"match":"some"}`:                                      `match must be "all" or "any"`,
		`{"symbol":"X","op":">","right":1,"webhook":"ftp://x"}`:                                 "Webhook must be an http(s) URL",
		`{"symbol":"X","op":">","right":1,"webhook":"https://a b"}`:                             "Webhook must be an http(s) URL",
		`{"symbol":"X","right":1,"left":"r","indicators":{"r":{"id":"nope"}}}`:                  "Unknown indicator: nope",
		`{"symbol":"X","conditions":[{"left":"close","op":">","right":1},null]}`:                "Cannot read properties of null (reading 'right')",
		`{"symbol":"X","conditions":[1,2,3,4,5,6]}`:                                             "An alert can have up to 5 conditions",
		`{"symbol":"X","op":">","left":"rsi.nope","right":1,"indicators":{"rsi":{"id":"rsi"}}}`: `Indicator "rsi" (rsi) has no output "nope"`,
	} {
		_, err := m.Add(obj(t, body))
		var ae *alerts.Error
		if !errors.As(err, &ae) || ae.Msg != want {
			t.Errorf("%s: %v, want %s", body, err, want)
			continue
		}
		wantStatus := 400
		if strings.HasPrefix(want, "Cannot read") {
			wantStatus = 500
		}
		if ae.Status != wantStatus {
			t.Errorf("%s: status %d", body, ae.Status)
		}
	}
	if _, err := m.Add("x"); err == nil || err.Error() != "Send the alert as a JSON object" {
		t.Errorf("a string body: %v", err)
	}
	add(t, m, `{"symbol":"BTCUSDT","op":">","left":"rsi","right":70,"indicators":{"rsi":{"id":"rsi","params":{"length":14}}}}`)
	_, err := m.Update("doesnotexist", obj(t, `{}`))
	var ae *alerts.Error
	if !errors.As(err, &ae) || ae.Status != 404 || ae.Msg != "No such alert" {
		t.Errorf("PATCH of a missing alert: %v", err)
	}
	a := m.List()[0]
	if _, err := m.Update(id(a), obj(t, `{"op":"bogus"}`)); err == nil {
		t.Error("a bad PATCH is refused")
	}
	if v, _ := m.List()[0].Get("op"); v != ">" {
		t.Errorf("a refused PATCH changed the alert: op %v", v)
	}
	if _, err := m.Update(id(a), obj(t, `{"active":false,"id":"other"}`)); err != nil {
		t.Fatal(err)
	}
	if got := m.List()[0]; id(got) != id(a) || backtest.Truthy(backtest.Prop(got, "active")) {
		t.Errorf("after PATCH: %v", got)
	}
}

func TestOnceFiresOnceWhenChecksOverlap(t *testing.T) {
	m := setup(t)
	slow := m.Candles
	m.Candles = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
		time.Sleep(20 * time.Millisecond)
		return slow(ctx, symbol, tf, limit)
	}
	a := add(t, m, `{"symbol":"BINANCE:BTCUSDT","tf":"1D","left":"close","op":">","right":1}`)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); m.Evaluate(context.Background()) }()
	}
	wg.Wait()
	evaluate(t, m)
	if n := len(firedFor(m, a)); n != 1 {
		t.Errorf("fired %d times", n)
	}
}

// saveLists makes lists the watchlists of st.
func saveLists(t *testing.T, st *state.Store, lists string) {
	t.Helper()
	if err := st.Patch("http", map[string]json.RawMessage{"watchlists": json.RawMessage(lists)}); err != nil {
		t.Fatal(err)
	}
}

func TestWatchlistAlertChecksEverySymbolOnceEach(t *testing.T) {
	m := setup(t)
	st, err := state.Open(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	m.UseState(st)
	saveLists(t, st, `{"Crypto":["BINANCE:BTCUSDT","BINANCE:ETHUSDT","BINANCE:BTCUSDT","FAIL"]}`)
	a := add(t, m, `{"watchlist":"Crypto","tf":"1D","left":"close","op":">","right":0}`)
	if v, _ := a.Get("watchlist"); v != "Crypto" {
		t.Fatalf("watchlist %v", v)
	}
	evaluate(t, m)
	evaluate(t, m)
	var symbols []string
	for _, e := range firedFor(m, a) {
		s, _ := e.Get("symbol")
		text, _ := e.Get("text")
		symbols = append(symbols, s.(string))
		if !strings.Contains(text.(string), s.(string)) {
			t.Errorf("message %q doesn't name %s", text, s)
		}
	}
	sort.Strings(symbols)
	if strings.Join(symbols, ",") != "BINANCE:BTCUSDT,BINANCE:ETHUSDT" {
		t.Errorf("fired for %v", symbols)
	}
	if m.ActiveCount() != 1 {
		t.Error("a watchlist alert stays on")
	}
	// The list is read fresh: a symbol added later fires too.
	saveLists(t, st, `{"Crypto":["BINANCE:BTCUSDT","BINANCE:ETHUSDT","NEW"]}`)
	evaluate(t, m)
	if n := len(firedFor(m, a)); n != 3 {
		t.Errorf("%d fired after adding a symbol", n)
	}
	last := backtest.Prop(m.List()[0], "lastBars").(*backtest.Object)
	if strings.Join(last.Keys(), ",") != "BINANCE:BTCUSDT,BINANCE:ETHUSDT,NEW" {
		t.Errorf("lastBars %v", last.Keys())
	}
}

func TestMultiConditionAndDrawnLineAlerts(t *testing.T) {
	m := setup(t)
	all := add(t, m, `{"symbol":"BTCUSDT","tf":"1D","trigger":"once","conditions":[{"left":"close","op":">","right":1},{"left":"close","op":"<","right":1}],"match":"all"}`)
	anyA := add(t, m, `{"symbol":"BTCUSDT","tf":"1D","trigger":"once","conditions":[{"left":"close","op":">","right":1},{"left":"close","op":"<","right":1}],"match":"any"}`)
	line := add(t, m, `{"symbol":"BTCUSDT","tf":"1D","trigger":"once","conditions":[{"left":"close","op":">","right":{"line":{"t1":0,"p1":1,"t2":1,"p2":1,"extend":"right"}}}]}`)
	evaluate(t, m)
	if len(firedFor(m, all)) != 0 {
		t.Error("all: one false condition blocks it")
	}
	if len(firedFor(m, anyA)) != 1 {
		t.Error("any: one true condition fires it")
	}
	fl := firedFor(m, line)
	if len(fl) != 1 {
		t.Fatal("a drawn line works as a condition")
	}
	if text, _ := fl[0].Get("text"); text != "Alert: BTCUSDT 1D: close Greater Than your drawn line (price 159)" {
		t.Errorf("text %q", text)
	}
	if text, _ := firedFor(m, anyA)[0].Get("text"); text != "Alert: BTCUSDT 1D: close Greater Than 1 or close Less Than 1 (price 159)" {
		t.Errorf("text %q", text)
	}
}

func TestTriggers(t *testing.T) {
	m := setup(t)
	perBar := add(t, m, `{"symbol":"A","tf":"1D","left":"open","op":">","right":1,"trigger":"oncePerBar"}`)
	onClose := add(t, m, `{"symbol":"B","tf":"1D","left":"open","op":">=","right":158,"trigger":"oncePerBarClose"}`)
	notOnClose := add(t, m, `{"symbol":"C","tf":"1D","left":"open","op":">=","right":159,"trigger":"oncePerBarClose","message":"custom words"}`)
	evaluate(t, m)
	evaluate(t, m)
	if n := len(firedFor(m, perBar)); n != 1 {
		t.Errorf("once per bar: %d", n)
	}
	if n := len(firedFor(m, onClose)); n != 1 {
		t.Errorf("once per bar close looks at the last closed bar: %d", n)
	}
	if n := len(firedFor(m, notOnClose)); n != 0 {
		t.Errorf("the open bar doesn't count on close: %d", n)
	}
	if m.ActiveCount() != 3 {
		t.Error("per-bar alerts stay on")
	}
	// The next bar fires a per-bar alert again.
	m.Candles = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, error) {
		return rising(61), nil
	}
	evaluate(t, m)
	if n := len(firedFor(m, perBar)); n != 2 {
		t.Errorf("next bar: %d", n)
	}
	if text, _ := firedFor(m, notOnClose)[0].Get("text"); text != "Alert: custom words (price 159)" {
		t.Errorf("message alert text %q", text)
	}
}

func TestDescribe(t *testing.T) {
	a := obj(t, `{"symbol":"X","tf":"1h","left":"rsi","op":"crossesBelow","right":30}`)
	if d := alerts.Describe(a, "X"); d != "X 1h: rsi Crossing Down 30" {
		t.Error(d)
	}
	w := obj(t, `{"watchlist":"Main","tf":"1h","message":"look","left":"close","op":">","right":1}`)
	if d := alerts.Describe(w, "ETH"); d != "ETH: look" {
		t.Error(d)
	}
	u := obj(t, `{"symbol":"X","tf":"1h","op":"weird","right":1e21}`)
	if d := alerts.Describe(u, "X"); d != "X 1h: undefined weird 1e+21" {
		t.Error(d)
	}
}

// The Node app's files load, and saving them again writes the same bytes (JSON.stringify(v, null, 2)).
func TestNodeFilesRoundTrip(t *testing.T) {
	m := setup(t)
	alertsFile := `[
  {
    "id": "6f1f6b8e-1b7a-4bde-9d0e-3a8f0c2b1d11",
    "symbol": "",
    "watchlist": "Main",
    "tf": "1h",
    "left": "close",
    "op": ">",
    "right": {
      "line": {
        "t1": 1700000000,
        "p1": 98.5,
        "t2": 1700086400,
        "p2": 101,
        "extend": "right"
      }
    },
    "match": "all",
    "indicators": {},
    "trigger": "once",
    "webhook": "https://example.com/hook?a=1&b=<2>",
    "message": "",
    "active": true,
    "createdAt": "2026-11-30T09:15:00.000Z",
    "lastBar": null,
    "fired": 2,
    "lastBars": {
      "BINANCE:BTCUSDT": 1764460800,
      "NASDAQ:AAPL": 1764460800
    },
    "lastFiredAt": "2026-11-30T09:16:00.512Z"
  },
  {
    "id": "a",
    "symbol": "X",
    "tf": "1D",
    "left": "close",
    "op": "crossesAbove",
    "conditions": [],
    "match": "any",
    "indicators": {
      "rsi": {
        "id": "rsi",
        "params": {
          "length": 14
        }
      }
    },
    "trigger": "oncePerBar",
    "webhook": "",
    "message": "Ünïcode \"quoted\" \\ tab\t",
    "active": false,
    "createdAt": "2026-11-30T09:15:00.000Z",
    "lastBar": 1764460800,
    "fired": 0,
    "error": "Unknown operand \"x\""
  }
]`
	logFile := `[
  {
    "id": "e1",
    "alertId": "a",
    "symbol": "X",
    "tf": "1D",
    "text": "Alert: X 1D: close crosses above 1 (price 2.5)",
    "price": 2.5,
    "barTime": 1764460800,
    "at": "2026-11-30T09:16:00.512Z",
    "webhook": "failed: Webhook returned HTTP 404"
  }
]`
	os.WriteFile(store.Path("alerts"), []byte(alertsFile), 0o644)
	os.WriteFile(store.Path("alert-log"), []byte(logFile), 0o644)
	m.Load()
	if len(m.List()) != 2 || len(m.History()) != 1 || m.ActiveCount() != 1 {
		t.Fatalf("loaded %d alerts, %d log entries, %d active", len(m.List()), len(m.History()), m.ActiveCount())
	}
	if err := m.Remove("not there"); err != nil { // saves
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(store.Path("alerts")); string(b) != alertsFile {
		t.Errorf("alerts.json changed on save:\n%s", b)
	}
	files, _ := filepath.Glob(filepath.Join(store.DataDir, "*.tmp"))
	if len(files) != 0 {
		t.Errorf("temp files left: %v", files)
	}
}

func TestWebhooks(t *testing.T) {
	m := setup(t)
	var mu sync.Mutex
	var bodies []string
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, r.Header.Get("Content-Type")+" "+string(b))
		mu.Unlock()
		w.WriteHeader(status)
	}))
	defer srv.Close()
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"webhook":"`+srv.URL+`/hook"}`)
	evaluate(t, m)
	ev := firedFor(m, a)[0]
	if v, _ := ev.Get("webhook"); v != "sent" {
		t.Errorf("webhook %v", v)
	}
	if len(bodies) != 1 || !strings.HasPrefix(bodies[0], `application/json {"text":"Alert: X 1D: close Greater Than 1 (price 159)","content":"Alert: X 1D: close Greater Than 1 (price 159)","alert":{"id":"`) ||
		!strings.Contains(bodies[0], `"active":false`) || !strings.Contains(bodies[0], `,"event":{"id":"`) || strings.Contains(bodies[0], `"webhook":"sent"`) {
		t.Errorf("generic body: %v", bodies)
	}
	// The webhook's event is as it was: the conditions it fired on are the log's, and the body's alert has them.
	if i := strings.Index(bodies[0], `,"event":{`); i < 0 || strings.Contains(bodies[0][i:], `"conditions"`) || !ev.Has("conditions") {
		t.Errorf("the webhook's event has the log's conditions, or the log's entry has none: %v", bodies)
	}
	// Clear log empties the log, tells who listens, and leaves the alert's count.
	cleared := 0
	stop := m.OnLogCleared(func() { cleared++ })
	if err := m.ClearLog(); err != nil || cleared != 1 || len(m.History()) != 0 {
		t.Errorf("ClearLog: %v, told %d times, %d entries left", err, cleared, len(m.History()))
	}
	stop()
	if m.ClearLog(); cleared != 1 {
		t.Errorf("a listener that stopped was told: %d", cleared)
	}
	status = 503
	b := add(t, m, `{"symbol":"Y","tf":"1D","left":"close","op":">","right":1,"webhook":"`+srv.URL+`"}`)
	evaluate(t, m)
	if v, _ := firedFor(m, b)[0].Get("webhook"); v != "failed: Webhook returned HTTP 503" {
		t.Errorf("webhook %v", v)
	}
	srv.Close()
	c := add(t, m, `{"symbol":"Z","tf":"1D","left":"close","op":">","right":1,"webhook":"`+srv.URL+`"}`)
	evaluate(t, m)
	if v, _ := firedFor(m, c)[0].Get("webhook"); v != "failed: fetch failed" {
		t.Errorf("webhook %v", v)
	}
	for url, want := range map[string]string{
		"https://discord.com/api/webhooks/1/x":   `{"content":"<b> & @here","allowed_mentions":{"parse":[]}}`,
		"https://hooks.slack.com/services/T/B/x": `{"text":"&lt;b&gt; &amp; @here"}`,
		"https://api.telegram.org/bot1/send":     `{"text":"<b> & @here"}`,
		"https://example.com/x":                  `{"text":"<b> & @here","content":"<b> & @here","alert":{"a":1},"event":{"e":2}}`,
	} {
		body, err := alerts.WebhookBody(url, "<b> & @here", obj(t, `{"a":1}`), obj(t, `{"e":2}`))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := backtest.Marshal(body); string(got) != want {
			t.Errorf("%s: %s", url, got)
		}
	}
}

func TestEvaluationErrorsAreKeptOnTheAlert(t *testing.T) {
	m := setup(t)
	os.WriteFile(store.Path("alerts"), []byte(`[{"id":"a","symbol":"X","tf":"1D","left":"gone","op":">","right":1,"active":true,"trigger":"once","fired":0}]`), 0o644)
	m.Load()
	evaluate(t, m)
	if v, _ := m.List()[0].Get("error"); v != `Unknown operand "gone". Define it under indicators or use a price field or number.` {
		t.Errorf("error %v", v)
	}
}

func TestStartAndStop(t *testing.T) {
	m := setup(t)
	m.Start(time.Hour)
	m.Start(time.Hour) // a second Start does nothing
	done := make(chan struct{})
	go func() { m.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop didn't return")
	}
	m.Stop() // stopping twice is fine
}
