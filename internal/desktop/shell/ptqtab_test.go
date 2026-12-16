package shell

import (
	"context"
	"encoding/json"
	"image"
	"slices"
	"sync"
	"testing"
)

// ptqTabXPTQ is a PTQ that is running or not, with an armed strategy, and what it was told.
type ptqTabXPTQ struct {
	mu        sync.Mutex
	connected bool
	kills     int
	disarmed  []string
}

func (f *ptqTabXPTQ) Status(context.Context) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.connected {
		return json.RawMessage(`{"connected":false,"site":"https://ptq.example"}`), nil
	}
	return json.RawMessage(`{"connected":true,"version":"1.4","url":"http://127.0.0.1:8787","licensed":true}`), nil
}

func (f *ptqTabXPTQ) Overview(context.Context) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	arms := `[{"strategyId":"s-1","strategyName":"EMA cross","armed":true,"scope":{"symbols":["BTC-USDT"],"maxNotional":250}}]`
	if slices.Contains(f.disarmed, "s-1") {
		arms = `[]`
	}
	engaged := "false"
	if f.kills > 0 {
		engaged = "true"
	}
	return json.RawMessage(`{"killSwitch":{"engaged":` + engaged + `},"autopilot":{"running":true},"portfolio":{"connected":true,"equity":10250.5,"cash":4000,"dayPnlUsd":-12.5,"grossExposurePct":61,"source":"Binance",` +
		`"positions":[{"instrument":"BTC-USDT","qty":0.1,"avgPrice":60000,"marketValue":6250.5,"unrealizedPnl":250.5}]},"arms":` + arms + `,` +
		`"journal":[{"ts":"2026-12-01T10:00:00Z","instrument":"BTC-USDT","direction":"buy","filledQty":0.1,"fillPrice":60000,"status":"filled","live":true}],"links":{"app":"http://127.0.0.1:8787"}}`), nil
}

func (f *ptqTabXPTQ) Check(context.Context, json.RawMessage) (json.RawMessage, error) {
	return nil, nil
}

func (f *ptqTabXPTQ) KillSwitch(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kills++
	return nil
}

func (f *ptqTabXPTQ) Disarm(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disarmed = append(f.disarmed, id)
	return nil
}

// The main menu's PTQ row opens the bottom panel's PTQ tab: PTQ's status, the account, what it holds and
// what it has armed. Stopping all trading and disarming a strategy ask first. With PTQ not running the tab
// says so, as today's browser version does, and "Try again" asks once more.
func TestThePTQTab(t *testing.T) {
	ptq := &ptqTabXPTQ{connected: true}
	ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.PTQ = ptq })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if ts.bottomOpen() != "" {
		t.Fatal("the bottom panel is open at the start")
	}
	ts.setBottomHeight(520) // room for every line
	ts.menuXRow(t, MenuMain, "ptq", "PTQ")
	ts.toolsXSettle(t)
	if ts.bottomOpen() != ptqTabID {
		t.Fatalf("the bottom panel shows %q", ts.bottomOpen())
	}
	for _, text := range []string{"PTQ 1.4 connected · http://127.0.0.1:8787", "PTQ's autopilot is running.", "Equity", "10,250.50", "EMA cross", "BTC-USDT", "From Binance."} {
		if !ts.saw(text) {
			t.Errorf("the tab doesn't say %q", text)
		}
	}
	// Disarm asks first.
	press(t, ts.w, "Disarm")
	ts.w.Frame()
	if len(ptq.disarmed) != 0 || !ts.toolsOf().ptq.ask.IsOpen(&ts.host) {
		t.Fatalf("Disarm disarmed %v without asking", ptq.disarmed)
	}
	press(t, ts.w, "Cancel")
	ts.toolsXSettle(t)
	if len(ptq.disarmed) != 0 {
		t.Fatal("Cancel disarmed")
	}
	press(t, ts.w, "Disarm")
	ts.w.Frame()
	press(t, ts.w, "Disarm strategy")
	ts.toolsXSettle(t)
	if !slices.Equal(ptq.disarmed, []string{"s-1"}) || !ts.saw("Nothing armed.") {
		t.Fatalf("after the answer PTQ disarmed %v", ptq.disarmed)
	}
	// The stop asks first too.
	press(t, ts.w, "Stop all PTQ trading")
	ts.w.Frame()
	if ptq.kills != 0 {
		t.Fatal("the stop didn't ask")
	}
	press(t, ts.w, "Stop trading")
	ts.toolsXSettle(t)
	if ptq.kills != 1 || !ts.saw("PTQ's stop is on") {
		t.Errorf("after the answer the stop was engaged %d times", ptq.kills)
	}
	if _, ok := ts.w.FindButton("Stop all PTQ trading"); ok {
		t.Error("the stop's button is there while the stop is on")
	}

	// PTQ not running.
	off := &ptqTabXPTQ{}
	ts2 := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.PTQ = off })
	waitForLoad(t, ts2.Shell, ts2.w, ts2.data)
	ts2.menuXRow(t, MenuMain, "ptq", "PTQ")
	ts2.toolsXSettle(t)
	if !ts2.saw("PTQ isn't running on this computer.") {
		t.Fatalf("a PTQ that isn't running: %v", ts2.w.Texts())
	}
	off.mu.Lock()
	off.connected = true
	off.mu.Unlock()
	press(t, ts2.w, "Try again")
	ts2.toolsXSettle(t)
	if !ts2.saw("PTQ 1.4 connected") {
		t.Error("after Try again the tab doesn't show PTQ")
	}
	// A shell without PTQ has no row.
	bare := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if r, ok := menuRowsOf(MenuMain).find("ptq"); ok {
		if _, shown := r.Row(bare.Shell, bare.chartCtx()); shown {
			t.Error("a shell without PTQ has the row")
		}
	}
}
