package shell

import (
	"image"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// Settings › Alerts' rows (measurements 23.7), top to bottom.
var settingsAlertsRows = []string{"CHART LINE VISIBILITY", "Alert lines", "Only active alerts", "NOTIFICATIONS", "Alert volume", "Automatically hide toasts"}

func TestSettingsAlertsRows(t *testing.T) {
	fa := &alertsFake{}
	ts, _ := dialogShell(t, fa)
	ts.openSettingsOn("alerts")
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("Settings didn't open")
	}
	var got []string
	for _, x := range ts.w.Texts() {
		got = append(got, x.Text)
	}
	if !inOrder(got, settingsAlertsRows) {
		t.Fatalf("the section shows %q, want in order %q", got, settingsAlertsRows)
	}
	sec := &ts.alertsOf().sect
	if !sec.lines.Value || !sec.onlyActive.Value || !sec.volumeOn.Value || sec.hideToasts.Value || sec.volume.Value != 0.8 {
		t.Errorf("the section starts with lines %v, only active %v, volume %v at %v, hide %v: want all on but hide, the volume 80",
			sec.lines.Value, sec.onlyActive.Value, sec.volumeOn.Value, sec.volume.Value, sec.hideToasts.Value)
	}
	// Ok with nothing changed writes nothing: the settings' alerts have only when the log was last read,
	// which a shell with alerts writes when it starts.
	before := alertStateJSON(ts)
	ts.clickButton(t, "Ok")
	if js := alertStateJSON(ts); js != before || !strings.Contains(js, `"alerts":{"logReadAt":"`) {
		t.Errorf("Ok without a change wrote %s", js)
	}
	// Changed, Ok writes what changed, in the settings' alerts.
	ts.openSettingsOn("alerts")
	ts.w.Frame()
	sec.onlyActive.Value = false
	sec.volume.Value = 0.4
	ts.clickButton(t, "Ok")
	js := alertStateJSON(ts)
	if !strings.Contains(js, `"alerts":{"onlyActive":false,"volume":40,"logReadAt":"`) {
		t.Errorf("after Ok the state is %s", js)
	}
	if v := ts.alertSettings(); v.onlyActive || v.volume != 40 || !v.lines || v.hideToasts {
		t.Errorf("the shell reads %+v", v)
	}
	// A shell without alerts has no such section.
	plain := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	plain.openChartSettings()
	plain.w.Frame()
	if slices.Contains(plain.chartSettings.tabs.Labels, "Alerts") {
		t.Error("a shell without alerts lists the section")
	}
}

// The alert volume scales what the dialog previews.
func TestAlertVolumeScalesTheSound(t *testing.T) {
	n := &fakeNotifier{}
	ts := openTestShellWith(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"settings":{"alerts":{"volume":40}}}`, &memPrefs{}, image.Pt(1280, 800), 1,
		func(_ *fakeData, c *Config) { c.Alerts, c.Notifier = &alertsFake{}, n })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.enterView(alertViewNotify)
	ts.w.Frame()
	ts.pick(t, "Bell", "Chime")
	if len(n.previews) != 1 || n.previews[0].Sound != "Chime" || n.previews[0].Volume != 0.4 || n.previews[0].OS {
		t.Fatalf("picking Chime previewed %+v", n.previews)
	}
}

// pick opens the select that shows current and picks option in its list.
func (ts *testShell) pick(t *testing.T, current, option string) {
	t.Helper()
	r, ok := ts.w.FindButton(current)
	if !ok {
		t.Fatalf("no select showing %q", current)
	}
	ts.w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	ts.w.Frame()
	o, ok := ts.w.FindButton(option)
	if !ok {
		t.Fatalf("the list of %q has no %q", current, option)
	}
	ts.w.Click(float32(o.Min.X+o.Dx()/2), float32(o.Min.Y+o.Dy()/2))
	ts.w.Frame()
}

// alertStateJSON is the state as it is saved.
func alertStateJSON(ts *testShell) string {
	var b []byte
	ts.store.View(func(st *state.State) { b, _ = st.Marshal() })
	return string(compactJSON(b))
}
