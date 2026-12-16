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
			d.setExpiry(1)
			d.calOpen = true
			d.cal.Day = d.date
			d.cal.Show(d.date)
		})},
		"alert-dialog-notify": {config: withAlerts(), pose: open(price, func(d *alertDialog) { d.tabs.Selected = 1 })},
	}
	for name, scene := range maps {
		goldenPoses[name] = scene
	}
}
