//go:build golden

package shell

import (
	"testing"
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
	for name, scene := range maps {
		goldenPoses[name] = scene
	}
}
