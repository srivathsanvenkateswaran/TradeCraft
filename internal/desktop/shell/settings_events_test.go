package shell

import (
	"image"
	"strings"
	"testing"
)

// settingsEventsRows is Settings › Events (measurements 23.7), with the company's events under them (P).
var settingsEventsRows = []string{"EVENTS", "Economic events", "Only future events", "Events breaks", "Latest news", "News notification",
	"Earnings", "Dividends", "Splits"}

func evStateJSON(ts *testShell) string {
	if js := alertStateJSON(ts); strings.Contains(js, `"events"`) {
		return js
	}
	return ""
}

// Settings › Events has TradingView's rows without Ideas, each as measured at first; Ok writes what changed
// and nothing else, and a shell without a market source has no such section.
func TestSettingsEventsRows(t *testing.T) {
	ts := evShell(t, evChart, &evMarket{}, nil)
	ts.openSettingsOn("events")
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("Settings didn't open")
	}
	var got []string
	for _, x := range ts.w.Texts() {
		got = append(got, x.Text)
	}
	if !inOrder(got, settingsEventsRows) {
		t.Fatalf("the section shows %q, want in order %q", got, settingsEventsRows)
	}
	sec := &ts.newsOf().ev.sect
	if !sec.economic.Value || !sec.onlyFuture.Value || sec.breaks.Value || !sec.news.Value || sec.notify.Value || !sec.earnings.Value || !sec.dividends.Value || !sec.splits.Value {
		t.Errorf("the section starts with %+v", ts.evSectionDraft())
	}
	ts.clickButton(t, "Ok")
	if js := evStateJSON(ts); js != "" {
		t.Errorf("Ok without a change wrote %s", js)
	}
	ts.openSettingsOn("events")
	ts.w.Frame()
	sec.breaks.Value, sec.notify.Value, sec.splits.Value = true, true, false
	ts.clickButton(t, "Ok")
	if js := evStateJSON(ts); !strings.Contains(js, `"events":{"breaks":true,"newsNotify":true,"splits":false}`) {
		t.Errorf("after Ok the settings are %s", js)
	}
	if v := ts.evSettings(); !v.breaks || !v.notify || v.splits || !v.economic || !v.onlyFuture {
		t.Errorf("the shell reads %+v", v)
	}
	// Only future events and Events breaks are Economic events' own: off with it.
	ts.openSettingsOn("events")
	ts.w.Frame()
	sec.economic.Value = false
	ts.w.Frame()
	if !sec.onlyFuture.Disabled || !sec.breaks.Disabled {
		t.Error("the rows under Economic events stay on without it")
	}
	ts.clickButton(t, "Cancel")
	plain := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	plain.openSettingsOn("events")
	plain.w.Frame()
	for _, sec := range plain.chartSettings.sections {
		if sec.ID == "events" {
			t.Error("a shell without a market source has Settings › Events")
		}
	}
}
