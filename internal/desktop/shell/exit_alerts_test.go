//go:build !js

package shell

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// engineAlerts is the shell's AlertsData on the real alert manager, as the desktop wires it
// (cmd/tradecraft-desktop/wire_alerts.go), with what it was asked.
type engineAlerts struct {
	m     *alerts.Manager
	calls []string
}

func engineRaw(list []*backtest.Object) []json.RawMessage {
	out := make([]json.RawMessage, 0, len(list))
	for _, o := range list {
		b, _ := backtest.Marshal(o)
		out = append(out, b)
	}
	return out
}

func engineObject(raw json.RawMessage) (*backtest.Object, error) {
	v, err := backtest.Decode(raw)
	if o, ok := v.(*backtest.Object); err == nil && ok {
		return o, nil
	}
	return nil, errors.New("not an object")
}

func (e *engineAlerts) List(context.Context) ([]json.RawMessage, error) {
	return engineRaw(e.m.List()), nil
}
func (e *engineAlerts) Log(context.Context) ([]json.RawMessage, error) {
	return engineRaw(e.m.History()), nil
}
func (e *engineAlerts) Add(_ context.Context, a json.RawMessage) (json.RawMessage, error) {
	e.calls = append(e.calls, "add "+string(a))
	o, err := engineObject(a)
	if err != nil {
		return nil, err
	}
	made, err := e.m.Add(o)
	if err != nil {
		return nil, err
	}
	return backtest.Marshal(made)
}
func (e *engineAlerts) Update(_ context.Context, id string, patch json.RawMessage) (json.RawMessage, error) {
	e.calls = append(e.calls, "update "+string(patch))
	o, err := engineObject(patch)
	if err != nil {
		return nil, err
	}
	made, err := e.m.Update(id, o)
	if err != nil {
		return nil, err
	}
	return backtest.Marshal(made)
}
func (e *engineAlerts) Remove(_ context.Context, id string) error { return e.m.Remove(id) }
func (e *engineAlerts) Fired(fn func(json.RawMessage)) func() {
	return e.m.OnFire(func(ev *backtest.Object) {
		if b, err := backtest.Marshal(ev); err == nil {
			fn(b)
		}
	})
}

// The exit check of alerts in the window and the page (stage 4, PR 8), on the real alert engine: an alert
// from the chart's menu, one from a Trendline and one on a watchlist; a line dragged; one paused; a fire,
// with its toast and its log row and no sound of the shell's; and a second window on the same engine that
// shows the same.
func TestExitAlerts(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	m := alerts.New()
	m.Now = func() time.Time { return testStart }
	// The engine's bars: the last minute opened at 100 and is at 120. A new price alert on 1m starts from the
	// minute's open, as TradingView's does.
	m.Candles = func(_ context.Context, _, _ string, limit int) ([]series.Candle, error) {
		bars := make([]series.Candle, 0, 60)
		for i := 0; i < 60; i++ {
			c := 100.0
			if i == 59 {
				c = 120
			}
			bars = append(bars, series.Candle{Time: int64(1767600000 + i*60), Open: 100, High: c + 1, Low: 99, Close: c, Volume: 1})
		}
		return bars, nil
	}
	ea := &engineAlerts{m: m}
	n := &fakeNotifier{}
	js := strings.Replace(drawingsState(), `"active":0,`, `"active":0,"watchlists":{"Main":["BINANCE:BTCUSDT","BINANCE:ETHUSDT"]},"activeWatchlist":"Main",`, 1)
	ts := openTestShellWith(t, js, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts, c.Notifier = ea, n })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	m.UseState(ts.store)
	create := func(what string) {
		t.Helper()
		ts.w.Frame()
		if !ts.alertDialog().open {
			t.Fatalf("%s opened no dialog", what)
		}
		ts.submitAlertDialog()
		ts.settleAlerts(t)
		if d := ts.alertDialog(); d.open {
			t.Fatalf("%s: the engine refused the alert: %s", what, d.refusal)
		}
	}

	// From the chart's menu, at the price under the pointer; then moved to 110 by its line.
	ts.rightClickChart(0.2, 0.3)
	ts.cmenu.pick(ts.rowStarting(t, ts.cmenu.menu.Items, "Add alert on BTCUSDT at "))
	create("the chart menu's row")
	// From Trendline A's toolbar.
	ts.selectDrawing(t, "A")
	ts.w.Frame()
	ts.clickToolbar(t, "Add alert")
	create("the Trendline's button")
	// On the watchlist, which needs an expiry.
	var b menuBuild
	w := ts.weave(MenuWatchlistList, menuCtx{Slot: ts.cur(), List: "Main"}, &b, false)
	w.pick(ts.rowStarting(t, w.items, "Add alert on the list…"))
	ts.w.Frame()
	if d := ts.alertDialog(); d.conds[0].value.Text() != "" {
		t.Errorf("a watchlist alert starts at the price %q", d.conds[0].value.Text())
	}
	ts.submitAlertDialog() // without a price and a date: not sent
	if d := ts.alertDialog(); !d.open || d.refusedAt != "condition" {
		t.Fatalf("a watchlist alert without a price was sent, or refused at %q", d.refusedAt)
	}
	ts.alertDialog().conds[0].value.SetText("130")
	ts.alertDialog().pickDate(testStart.AddDate(0, 0, 7))
	create("the list menu's row")

	list := ts.alertsOf().list
	if len(list) != 3 || len(m.List()) != 3 {
		t.Fatalf("the shell lists %d alerts and the engine has %d, want 3", len(list), len(m.List()))
	}
	price, line, watch := list[0], list[1], list[2]
	if price.Symbol != "BINANCE:BTCUSDT" || price.TF != "1m" || price.Trigger != "once" || !price.Active {
		t.Errorf("the chart menu's alert is %s", price.Raw)
	}
	if o := parseObj(line.Conds[0].Right); o.str("drawing") != "A" || !o.has("line") || line.TF != "1h" {
		t.Errorf("the Trendline's alert is %s", line.Raw)
	}
	if watch.Watchlist != "Main" || watch.Expires.IsZero() {
		t.Errorf("the watchlist's alert is %s", watch.Raw)
	}
	// Today's browser version lists them: each is an alert as the engine describes one.
	for _, a := range m.List() {
		if text := alerts.Describe(a, backtest.Prop(a, "symbol")); text == "" {
			t.Errorf("the engine has no words for %v", a)
		}
	}

	// The chart draws the price alert's line; dropped at 110 it is one PATCH of the price.
	if lines := ts.alertLinesOf(ts.cur()); len(lines) != 1 || lines[0].ID != price.ID {
		t.Fatalf("the chart's lines are %+v", lines)
	}
	ea.calls = nil
	ts.alertLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: price.ID, Kind: "drop", Price: 110})
	ts.settleAlerts(t)
	if !slices.Equal(ea.calls, []string{`update {"right":110}`}) {
		t.Errorf("the drop asked %q", ea.calls)
	}
	// Paused, the Trendline's alert isn't checked.
	ea.calls = nil
	ts.alertRowAction(line.ID, "Pause")
	ts.settleAlerts(t)
	if v, _ := ts.alertsOf().alertByID(line.ID); v.Active || !slices.Equal(ea.calls, []string{`update {"active":false}`}) {
		t.Errorf("Pause asked %q and left the alert active: %v", ea.calls, v.Active)
	}

	// The engine checks: the price went from 100 over 110 to 120. One fire, with its toast and its log row.
	if err := m.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
	ts.settleAlerts(t)
	ts.settleAlerts(t)
	fired, _ := ts.alertsOf().alertByID(price.ID)
	if fired.Fired != 1 || fired.Status != "triggered" {
		t.Fatalf("after the check the price alert is %s", fired.Raw)
	}
	log := ts.alertsOf().log
	if len(log) != 1 || log[0].AlertID != price.ID || log[0].Price != 120 {
		t.Fatalf("the log is %+v", log)
	}
	if _, ok := ts.w.Find(ts.alEventText(&log[0])); !ok {
		t.Error("the fire shows no toast")
	}
	if len(n.previews) != 0 {
		t.Errorf("the shell played %+v itself: the sound is the process's", n.previews)
	}
	// Triggered, its line is gone from the chart: Only active alerts is on.
	if lines := ts.alertLinesOf(ts.cur()); len(lines) != 0 {
		t.Errorf("the triggered alert still draws %+v", lines)
	}

	// Another window on the same engine and state shows the same.
	again := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts = ea })
	waitForLoad(t, again.Shell, again.w, again.data)
	again.settleAlerts(t)
	if got := again.alertsOf(); len(got.list) != 3 || len(got.log) != 1 || got.list[0].Fired != 1 || got.list[1].Active {
		t.Errorf("a second window lists %d alerts and %d events", len(got.list), len(got.log))
	}
	again.openRailPage("alerts")
	again.w.Frame()
	again.w.Frame()
	if texts := again.sideTexts(); !inOrder(texts, []string{"BTCUSDT Crossing 110.00", "BTCUSDT", "Stopped — Triggered", "BTCUSDT Crossing Drawn line", "BTCUSDT", "Stopped manually", "Price Crossing 130.00", "Main", "Active"}) {
		t.Errorf("its page shows %q", texts)
	}
}
