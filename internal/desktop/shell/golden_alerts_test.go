//go:build golden

package shell

import (
	"fmt"
	"testing"
	"time"
)

// goldenAlertDrawings is a Trendline over the last bars of the golden chart, as more keys of the state.
const goldenAlertDrawings = `,"drawings":{"BINANCE:BTCUSDT":[{"id":"t1","type":"trend","points":[{"time":1700000000,"price":36000},{"time":1700864000,"price":38000}]}]}`

func init() {
	withAlerts := func(alerts ...string) func(cfg *Config) {
		return func(cfg *Config) {
			fa := &alertsFake{}
			fa.put(alerts...)
			cfg.Alerts, cfg.Notifier = fa, &fakeNotifier{}
		}
	}
	open := func(seed func(ts *testShell) alertSeed, then func(d *alertDialog)) func(t *testing.T, ts *testShell, s float32) {
		return func(t *testing.T, ts *testShell, s float32) {
			ts.settleAlerts(t)
			d := ts.openAlert(t, seed(ts))
			if then != nil {
				then(d)
			}
			ts.w.Frame()
		}
	}
	price := func(ts *testShell) alertSeed { return ts.seedFromChart(ts.cur(), 48000) }
	maps := map[string]goldenScene{
		"alert-dialog": {config: withAlerts(), pose: open(price, nil)},
		"alert-dialog-drawing": {state: goldenAlertDrawings, config: withAlerts(), pose: open(func(ts *testShell) alertSeed {
			return ts.seedFromDrawing(ts.cur(), "t1")
		}, func(d *alertDialog) { d.name.SetText("Trendline break") })},
		"alert-dialog-channel": {config: withAlerts(), pose: open(price, func(d *alertDialog) {
			d.setOp(0, "insideChannel")
			d.conds[0].value.SetText("49000")
			d.conds[0].value2.SetText("47000")
			d.pickExpiry(expiryWeek)
		})},
		"alert-dialog-notify":  {config: withAlerts(), pose: open(price, func(d *alertDialog) { d.enterView(alertViewNotify) })},
		"alert-dialog-message": {config: withAlerts(), pose: open(price, func(d *alertDialog) { d.enterView(alertViewMessage) })},
		"alert-dialog-trigger": {config: withAlerts(), pose: func(t *testing.T, ts *testShell, s float32) {
			open(price, nil)(t, ts, s)
			ts.clickText(t, "Once only")
			ts.w.Frame()
		}},
		"alert-dialog-expiry": {config: withAlerts(), pose: func(t *testing.T, ts *testShell, s float32) {
			open(price, nil)(t, ts, s)
			ts.clickText(t, ts.alertDialog().expiryText())
			ts.w.Frame()
		}},
		"alert-dialog-custom-date": {config: withAlerts(), pose: func(t *testing.T, ts *testShell, s float32) {
			open(price, nil)(t, ts, s)
			ts.openAlertCustomDate()
			ts.w.Frame()
			ts.w.Frame()
		}},
	}
	three := []string{
		`{"id":"a1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":38500,"trigger":"once","active":true,"fired":0,"name":"Back over 38,500","createdAt":"2025-09-20T10:00:00.000Z","expires":null}`,
		`{"id":"a2","symbol":"BINANCE:ETHUSDT","tf":"1h","left":"close","op":">","right":2000,"trigger":"oncePerBar","active":false,"fired":0,"createdAt":"2025-09-21T10:00:00.000Z"}`,
		`{"id":"a3","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crossesBelow","right":37250,"trigger":"once","active":true,"fired":0,"createdAt":"2025-09-22T10:00:00.000Z"}`,
	}
	events := []string{
		`{"id":"e1","alertId":"a2","symbol":"BINANCE:ETHUSDT","tf":"1h","text":"Alert: BINANCE:ETHUSDT 1h: close Greater Than 2000 (price 2004.1)","price":2004.1,"at":"2025-09-23T15:30:00.000Z"}`,
		`{"id":"e0","alertId":"a1","symbol":"BINANCE:BTCUSDT","tf":"1m","text":"Alert: Back over 38,500 (price 38512.4)","price":38512.4,"at":"2025-09-22T08:05:00.000Z"}`,
	}
	withLog := func(cfg *Config) {
		withAlerts(three...)(cfg)
		for _, e := range events {
			cfg.Alerts.(*alertsFake).log = append(cfg.Alerts.(*alertsFake).log, []byte(e))
		}
	}
	page := func(tab int) func(t *testing.T, ts *testShell, s float32) {
		return func(t *testing.T, ts *testShell, s float32) {
			ts.settleAlerts(t)
			ts.initAlertsPage().tab = tab
			ts.openRailPage("alerts")
			ts.w.Frame()
			ts.w.Frame()
			r := ts.regions.side
			ts.w.Move(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y)+(86+56+28)*s)
		}
	}
	maps["alerts-page"] = goldenScene{config: withLog, pose: page(0)}
	maps["alerts-log"] = goldenScene{config: withLog, pose: page(1)}
	maps["alerts-empty"] = goldenScene{config: withAlerts(), pose: page(0)}
	maps["settings-alerts"] = goldenScene{config: withAlerts(), pose: func(t *testing.T, ts *testShell, s float32) {
		ts.settleAlerts(t)
		ts.openSettingsOn("alerts")
		ts.w.Frame()
	}}
	maps["alert-lines"] = goldenScene{config: withLog, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.settleAlerts(t)
		ts.w.Frame()
	}}
	maps["alert-toast"] = goldenScene{config: withLog, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.settleAlerts(t)
		ts.Shell.cfg.Alerts.(*alertsFake).fire(`{"id":"e9","alertId":"a1","symbol":"BINANCE:BTCUSDT","tf":"1m","text":"Alert: BTCUSDT Crossing 38500 (price 38512.4)","price":38512.4,"at":"2025-09-24T21:19:30.000Z"}`)
		ts.settleAlerts(t)
		ts.settleAlerts(t)
	}}
	// fire is a fire as the engine tells it: what the alert says, with the price it fired at after it.
	fire := func(ts *testShell, id, alert, said string, price float64, at time.Time) {
		ts.Shell.cfg.Alerts.(*alertsFake).fire(fmt.Sprintf(`{"id":%q,"alertId":%q,"symbol":"BINANCE:BTCUSDT","tf":"1m","text":"Alert: %s (price %s)","price":%s,"at":%q}`,
			id, alert, said, plainNum(price), plainNum(price), at.UTC().Format("2006-01-02T15:04:05.000Z")))
	}
	maps["alert-toast-pile"] = goldenScene{config: withLog, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.settleAlerts(t)
		now := ts.Shell.cfg.Now()
		fire(ts, "e7", "a3", "BINANCE:BTCUSDT 1m: close Crossing Down 37250", 37249.1, now.Add(time.Second))
		fire(ts, "e8", "a1", "Back over 38,500", 38512.4, now.Add(2*time.Second))
		fire(ts, "e9", "a3", "BINANCE:BTCUSDT 1m: close Crossing Down 37250", 37240, now.Add(3*time.Second))
		ts.settleAlerts(t)
		ts.settleAlerts(t)
	}}
	maps["alert-line-hover"] = goldenScene{config: withLog, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.settleAlerts(t)
		ts.w.Frame()
		box, ok := ts.chart.PriceLineBox(alertLinesOwner, "a1")
		if !ok {
			t.Fatal("the alert's line isn't on the chart")
		}
		at := ts.cur().rect.Min
		ts.w.Move(float32(at.X)+200*s, float32(at.Y+(box.Min.Y+box.Max.Y)/2))
		ts.w.Frame()
		ts.w.Frame()
	}}
	maps["alert-delete"] = goldenScene{config: withLog, pose: func(t *testing.T, ts *testShell, s float32) {
		page(0)(t, ts, s)
		ts.alAskDelete("a3")
		ts.w.Frame()
		ts.w.Frame()
	}}
	maps["alerts-search"] = goldenScene{config: withLog, pose: func(t *testing.T, ts *testShell, s float32) {
		page(0)(t, ts, s)
		ts.clickButton(t, "Search")
		ts.w.Frame()
		ts.w.Type("btc")
		ts.w.Frame()
		ts.w.Frame()
	}}
	maps["alerts-log-unread"] = goldenScene{config: withLog, pose: func(t *testing.T, ts *testShell, s float32) {
		page(1)(t, ts, s)
		fire(ts, "e9", "a1", "Back over 38,500", 38512.4, ts.Shell.cfg.Now().Add(time.Second))
		ts.settleAlerts(t)
		ts.settleAlerts(t)
		ts.w.Move(ts.inSlot(0, 0.5, 0.3)) // off the entry, whose fill the pointer would replace
		ts.w.Frame()
		ts.w.Frame()
	}}
	for name, scene := range maps {
		goldenPoses[name] = scene
	}
}
