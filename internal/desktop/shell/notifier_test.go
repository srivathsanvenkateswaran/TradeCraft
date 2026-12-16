package shell

import (
	"image"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// Without a Notifier the shell has no sounds to offer, a preview does nothing, and a toast still shows.
func TestTheShellsNotifierIsOptional(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if got := ts.soundNames(); got != nil {
		t.Errorf("without a notifier the sounds are %q", got)
	}
	ts.previewSound(Notification{Sound: "Bell", Volume: 1})
	ts.stopSound()
	ts.Toast("An alert fired", kit.Info, 0)
	ts.w.Frame()
	if _, ok := ts.w.Find("An alert fired"); !ok {
		t.Error("the toast doesn't show")
	}
	n := &fakeNotifier{}
	on := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Notifier = n })
	if got := on.soundNames(); len(got) != 2 || got[0] != "Bell" {
		t.Errorf("the sounds are %q", got)
	}
	on.previewSound(Notification{Sound: "Chime", Volume: 0.5, SoundSecs: 2})
	on.stopSound()
	if len(n.previews) != 1 || n.previews[0].Sound != "Chime" || n.stops != 1 {
		t.Errorf("the notifier got %+v and %d stops", n.previews, n.stops)
	}
}

// A panel's missing-data view names the key, and a click on its link opens Settings on the Data section
// with the provider to scroll to.
func TestTheMissingViewOpensDataSettings(t *testing.T) {
	var p testPage
	m := market.Missing{What: "News for US stocks", Why: "No source without a key has them.", Provider: "finnhub"}
	pg := p.page("test", "Test page", 20)
	pg.Layout = func(s *Shell, gtx layout.Context) layout.Dimensions { return s.missingView(gtx, m) }
	tryRailPage(t, pg)
	tryRow(t, &settingsSections, dataSection, 90, settingsSection{ID: dataSection, Name: "Data",
		Layout: func(s *Shell, gtx layout.Context, _ *chartSettingsDialog) layout.Dimensions {
			return s.th.Label(gtx, "keys, at "+s.dataFocus, kit.Roomy, s.th.Text)
		},
		Apply: func(*Shell, *state.State) {}})
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openRailPage("test")
	ts.w.Frame()
	if _, ok := ts.w.Find(m.What); !ok {
		t.Fatal("the view doesn't say what is missing")
	}
	press(t, ts.w, "Add a key for Finnhub in Settings")
	ts.w.Frame()
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("the link didn't open Settings")
	}
	if _, ok := ts.w.Find("keys, at finnhub"); !ok {
		t.Error("Settings isn't on the Data section with the provider")
	}
}
