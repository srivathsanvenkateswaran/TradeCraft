package alerts_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"tradecraft/internal/backtest"
	"tradecraft/internal/store"
)

// Round trips of alerts with today's browser version (web/test/stage4-roundtrip.test.mjs). The app wrote
// testdata/alerts-stage4-app.json, with stage 4's fields: names, expiry, notifications, channels, moves,
// financial figures and a watchlist alert. The page listed them and wrote what its Stop button and its Create
// alert dialog send to testdata/alerts-from-browser.json.

// fromBrowser is what the page sent.
type fromBrowser struct {
	Pause struct {
		ID   string          `json:"id"`
		Body json.RawMessage `json:"body"`
	} `json:"pause"`
	Create json.RawMessage `json:"create"`
}

// fields is an alert as JSON, by its keys.
func fields(t *testing.T, a *backtest.Object) map[string]string {
	t.Helper()
	b, err := backtest.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range m {
		out[k] = string(v)
	}
	return out
}

// The browser's Stop of an alert the app made changes what Stop changes and keeps every other field, and an
// alert made in the browser's form is one the engine checks without an error.
func TestTheAppReadsTheBrowsersAlerts(t *testing.T) {
	m := setup(t)
	app, err := os.ReadFile(filepath.Join("testdata", "alerts-stage4-app.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path("alerts"), app, 0o644); err != nil {
		t.Fatal(err)
	}
	m.Load()
	if n := len(m.List()); n != 4 {
		t.Fatalf("the app's file has %d alerts", n)
	}
	var browser fromBrowser
	b, err := os.ReadFile(filepath.Join("testdata", "alerts-from-browser.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &browser); err != nil {
		t.Fatal(err)
	}

	var before map[string]string
	for _, a := range m.List() {
		if id(a) == browser.Pause.ID {
			before = fields(t, a)
		}
	}
	if before == nil {
		t.Fatalf("no alert %s", browser.Pause.ID)
	}
	if _, err := m.Update(browser.Pause.ID, obj(t, string(browser.Pause.Body))); err != nil {
		t.Fatalf("the browser's Stop: %v", err)
	}
	m.Load() // as written
	var after map[string]string
	for _, a := range m.List() {
		if id(a) == browser.Pause.ID {
			after = fields(t, a)
		}
	}
	if after["active"] != "false" {
		t.Errorf("Stop left it active: %s", after["active"])
	}
	for k, v := range before {
		switch k {
		case "active", "lastBar", "lastBars":
			continue // what Stop sends
		case "editedAt":
			continue // an edit, which keeps the alert from being turned off after a year untouched
		}
		if after[k] != v {
			t.Errorf("%s: %s, was %s", k, after[k], v)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok && !slices.Contains([]string{"lastBars"}, k) {
			t.Errorf("Stop added %s: %s", k, after[k])
		}
	}

	a, err := m.Add(obj(t, string(browser.Create)))
	if err != nil {
		t.Fatalf("the browser's new alert: %v", err)
	}
	got := fields(t, a)
	for k, want := range map[string]string{"symbol": `"BINANCE:ETHUSDT"`, "tf": `"1h"`, "trigger": `"oncePerBar"`, "match": `"all"`, "active": "true", "message": `"ETH over its EMA"`} {
		if got[k] != want {
			t.Errorf("the new alert's %s is %s, want %s", k, got[k], want)
		}
	}
	evaluate(t, m)
	for _, x := range m.List() {
		if id(x) == id(a) {
			if e, _ := x.Get("error"); e != nil {
				t.Errorf("the engine couldn't check the browser's alert: %v", e)
			}
		}
	}
}
