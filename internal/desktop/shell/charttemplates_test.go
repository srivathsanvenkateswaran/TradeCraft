package shell

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// lookCharts is two charts in UTC whose settings have a look of their own, with a key that only the browser
// reads.
const lookCharts = `{"layout":"2h","active":0,"panes":[{"symbol":"X:A","tf":"1h"},{"symbol":"X:B","tf":"1h"}],` +
	`"settings":{"utc":true,"look":{"marginTop":25,"up":"#00ff00"}}}`

func lookShell(t *testing.T, js string) *testShell {
	t.Helper()
	ts := gridShell(t, js)
	return ts
}

// paneLook is pane i's look as the state has it, nil for none.
func (ts *testShell) paneLook(i int) *state.Look {
	ps := ts.panes()
	if i >= len(ps) {
		return nil
	}
	return ps[i].Look
}

// settingsLook is settings.look as JSON, "" when there is none.
func (ts *testShell) settingsLookJSON(t *testing.T) string {
	t.Helper()
	var all map[string]json.RawMessage
	if err := json.Unmarshal(ts.store.Raw(), &all); err != nil {
		t.Fatal(err)
	}
	var set map[string]json.RawMessage
	_ = json.Unmarshal(all["settings"], &set)
	return string(set["look"])
}

// draftIs changes the open dialog's values with fn, as its controls do, and shows them.
func (ts *testShell) draftIs(fn func(v *settingsValues)) {
	d := &ts.chartSettings
	v := d.draft
	fn(&v)
	d.show(v)
	ts.sync()
}

func (ts *testShell) openSettingsFor(t *testing.T) {
	t.Helper()
	ts.openChartSettings()
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("the dialog didn't open")
	}
}

func TestTheTemplateSelectHasSaveAs(t *testing.T) {
	ts := lookShell(t, lookCharts)
	patch(t, ts, "chartTemplates", `{"c1":{"name":"Wide","look":{"marginTop":5}}}`)
	ts.w.Frame()
	ts.openSettingsFor(t)
	if got := ts.chartSettings.template.Options; !slices.Equal(got, []string{"Apply defaults", "Save as…", "Wide"}) {
		t.Errorf("the select lists %v", got)
	}
}

func TestSaveAChartTemplate(t *testing.T) {
	ts := lookShell(t, lookCharts)
	ts.openSettingsFor(t)
	ts.draftIs(func(v *settingsValues) { v.MarginBottom, v.UTC = 7, false })
	n := countUpdates(t, ts)
	ts.saveChartTemplate("  Mine ")
	if n.Load() != 1 {
		t.Errorf("%d updates", n.Load())
	}
	var tpl map[string]json.RawMessage
	for _, raw := range ts.tplsOf(t, "chartTemplates") {
		tpl = raw
	}
	if string(tpl["name"]) != `"Mine"` {
		t.Fatalf("the template is %v", tpl)
	}
	var look map[string]json.RawMessage
	json.Unmarshal(tpl["look"], &look)
	// What the dialog has, the zone too, and the browser's keys of settings.look as they are.
	if string(look["marginBottom"]) != "7" || string(look["marginTop"]) != "25" || string(look["utc"]) != "false" || string(look["up"]) != `"#00ff00"` {
		t.Errorf("the template's look is %s", tpl["look"])
	}
}

func TestApplyAChartTemplatePreviews(t *testing.T) {
	ts := lookShell(t, lookCharts)
	patch(t, ts, "chartTemplates", `{"c1":{"name":"Wide","look":{"marginTop":5,"grid":"none","utc":false}}}`)
	ts.w.Frame()
	ts.openSettingsFor(t)
	n := countUpdates(t, ts)
	ts.applyChartTemplate("c1")
	ts.w.Frame()
	if ts.chart.Margins.Top != 0.05 || !ts.chart.NoVertGrid || !ts.chart.NoHorzGrid || ts.shown.UTC {
		t.Errorf("the chart shows margin %v, grid %v/%v, utc %v", ts.chart.Margins.Top, ts.chart.NoVertGrid, ts.chart.NoHorzGrid, ts.shown.UTC)
	}
	if n.Load() != 0 || ts.paneLook(0) != nil {
		t.Errorf("%d updates before Ok, look %+v", n.Load(), ts.paneLook(0))
	}
	// The other chart isn't touched by the preview.
	if ts.slots[1].shown.MarginTop != 25 {
		t.Errorf("the other chart's margin is %d", ts.slots[1].shown.MarginTop)
	}
	ts.clickButton(t, "Ok")
	l := ts.paneLook(0)
	if l == nil || l.MarginTop == nil || *l.MarginTop != 5 || str0(l.Grid) != "none" || l.UTC == nil || *l.UTC {
		t.Errorf("after Ok the pane's look is %+v", l)
	}
	if n.Load() != 1 {
		t.Errorf("%d updates", n.Load())
	}
}

func TestCancelUndoesAnAppliedTemplate(t *testing.T) {
	ts := lookShell(t, lookCharts)
	patch(t, ts, "chartTemplates", `{"c1":{"name":"Wide","look":{"marginTop":5,"grid":"none"}}}`)
	ts.w.Frame()
	ts.openSettingsFor(t)
	before := string(ts.store.Raw())
	ts.applyChartTemplate("c1")
	ts.w.Frame()
	ts.clickButton(t, "Cancel")
	if string(ts.store.Raw()) != before {
		t.Error("Cancel left the state changed")
	}
	if ts.chart.Margins.Top != 0.25 || ts.chart.NoVertGrid {
		t.Errorf("the chart shows margin %v, grid off %v", ts.chart.Margins.Top, ts.chart.NoVertGrid)
	}
}

func TestTheDialogEditsTheActiveChart(t *testing.T) {
	ts := lookShell(t, fourCharts)
	ts.setActive(t, 2)
	ts.openSettingsFor(t)
	ts.draftIs(func(v *settingsValues) { v.LegendVolume = true })
	ts.clickButton(t, "Ok")
	for i := range 4 {
		l := ts.paneLook(i)
		if i == 2 {
			if l == nil || l.LegendVolume == nil || !*l.LegendVolume {
				t.Errorf("the active chart's look is %+v", l)
			}
		} else if l != nil {
			t.Errorf("chart %d got a look %+v", i, l)
		}
	}
	if !ts.slots[2].shown.LegendVolume || ts.slots[0].shown.LegendVolume {
		t.Error("the charts don't show their own looks")
	}
}

func TestOnlyWhatDiffersFromTheDefaultIsInThePanesLook(t *testing.T) {
	ts := lookShell(t, lookCharts)
	ts.openSettingsFor(t)
	ts.draftIs(func(v *settingsValues) { v.MarginTop, v.LegendVolume = 10, true })
	ts.clickButton(t, "Ok")
	if l := ts.paneLook(0); l == nil || *l.MarginTop != 10 || l.MarginBottom != nil || l.Grid != nil || l.UTC != nil {
		t.Errorf("the look is %+v", l)
	}
	// Back to the default: the key goes again, and an empty look with it.
	ts.openSettingsFor(t)
	ts.draftIs(func(v *settingsValues) { v.MarginTop, v.LegendVolume = 25, false })
	ts.clickButton(t, "Ok")
	if l := ts.paneLook(0); l != nil {
		t.Errorf("after going back the look is %+v", l)
	}
}

func TestApplyToAll(t *testing.T) {
	ts := lookShell(t, lookCharts)
	ts.openSettingsFor(t)
	ts.draftIs(func(v *settingsValues) { v.MarginTop = 10 })
	ts.chartSettings.all.Value = true
	n := countUpdates(t, ts)
	ts.clickButton(t, "Ok")
	if n.Load() != 1 {
		t.Errorf("%d updates", n.Load())
	}
	for i := range 2 {
		if l := ts.paneLook(i); l == nil || l.MarginTop == nil || *l.MarginTop != 10 {
			t.Errorf("chart %d's look is %+v", i, l)
		}
	}
	// Without the dialog: the active chart's look to every pane.
	ts.setActive(t, 1)
	ts.store.Update("test", func(st *state.State) {})
	m := 3
	ts.change(func(_ *state.State, p *state.Pane) { p.Look = &state.Look{MarginBottom: &m} })
	n2 := countUpdates(t, ts)
	ts.applyLookToAll()
	if n2.Load() != 1 {
		t.Errorf("%d updates", n2.Load())
	}
	for i := range 2 {
		if l := ts.paneLook(i); l == nil || l.MarginBottom == nil || *l.MarginBottom != 3 || l.MarginTop != nil {
			t.Errorf("after applyLookToAll chart %d's look is %+v", i, l)
		}
	}
}

func TestAChartWithoutItsOwnLookShowsTheDefault(t *testing.T) {
	ts := lookShell(t, strings.Replace(lookCharts, `{"symbol":"X:B","tf":"1h"}`, `{"symbol":"X:B","tf":"1h","look":{"marginTop":10,"grid":"horz"}}`, 1))
	if got := ts.slots[0].shown.MarginTop; got != 25 {
		t.Errorf("the chart without a look has margin %d, want settings.look's 25", got)
	}
	if v := ts.slots[1].shown; v.MarginTop != 10 || v.VertGrid || !v.HorzGrid || v.MarginBottom != ts.slots[0].shown.MarginBottom {
		t.Errorf("the other chart shows %+v", v)
	}
	if ts.slots[0].chart.Margins.Top != 0.25 || ts.slots[1].chart.Margins.Top != 0.10 || !ts.slots[1].chart.NoVertGrid {
		t.Errorf("the charts' margins %v and %v", ts.slots[0].chart.Margins.Top, ts.slots[1].chart.Margins.Top)
	}
}

func TestTheBrowsersLookIsTheDefault(t *testing.T) {
	ts := lookShell(t, lookCharts)
	before := ts.settingsLookJSON(t)
	ts.openSettingsFor(t)
	ts.draftIs(func(v *settingsValues) { v.MarginTop, v.VertGrid = 10, false })
	ts.clickButton(t, "Ok")
	if after := ts.settingsLookJSON(t); after != before {
		t.Errorf("settings.look is %s, was %s", after, before)
	}
}

func TestATemplatesUnknownLookKeysAreWritten(t *testing.T) {
	ts := lookShell(t, lookCharts)
	patch(t, ts, "chartTemplates", `{"c1":{"name":"Green","look":{"grid":"vert","up":"#123456","zz":{"k":1}}}}`)
	ts.w.Frame()
	ts.openSettingsFor(t)
	ts.applyChartTemplate("c1")
	ts.clickButton(t, "Ok")
	var look map[string]json.RawMessage
	json.Unmarshal([]byte(ts.settingsLookJSON(t)), &look)
	if string(look["up"]) != `"#123456"` || string(look["zz"]) != `{"k":1}` || string(look["marginTop"]) != "25" || look["grid"] != nil {
		t.Errorf("settings.look is %v", look)
	}
	if l := ts.paneLook(0); l == nil || str0(l.Grid) != "vert" {
		t.Errorf("the pane's look is %+v", l)
	}
	// The template keeps what it had.
	if raw := ts.tplsOf(t, "chartTemplates")["c1"]; !strings.Contains(string(raw["look"]), `"zz"`) {
		t.Errorf("the template lost keys: %s", raw["look"])
	}
}

func TestEachChartHasItsZone(t *testing.T) {
	ts := lookShell(t, lookCharts)
	ts.setUTC(false)
	if l := ts.paneLook(0); l == nil || l.UTC == nil || *l.UTC {
		t.Errorf("the active chart's look is %+v", l)
	}
	if l := ts.paneLook(1); l != nil {
		t.Errorf("the other chart got a look %+v", l)
	}
	if ts.slots[0].shown.UTC || !ts.slots[1].shown.UTC {
		t.Errorf("the charts show UTC %v and %v", ts.slots[0].shown.UTC, ts.slots[1].shown.UTC)
	}
	if !strings.Contains(string(ts.store.Raw()), `"utc":true`) {
		t.Error("settings.utc changed")
	}
	// Back to the default zone: the key goes.
	ts.setUTC(true)
	if l := ts.paneLook(0); l != nil {
		t.Errorf("after UTC again the look is %+v", l)
	}
}

func TestApplyToAllCopiesTheZone(t *testing.T) {
	ts := lookShell(t, lookCharts)
	ts.setUTC(false)
	ts.applyLookToAll()
	if l := ts.paneLook(1); l == nil || l.UTC == nil || *l.UTC || ts.slots[1].shown.UTC {
		t.Errorf("the other chart's look is %+v, UTC %v", l, ts.slots[1].shown.UTC)
	}
}

func TestAChartTemplateCarriesTheZone(t *testing.T) {
	ts := lookShell(t, lookCharts)
	ts.setUTC(false)
	ts.openSettingsFor(t)
	ts.saveChartTemplate("Local")
	ts.clickButton(t, "Cancel")
	var id string
	ts.store.View(func(st *state.State) {
		if k := st.ChartTemplates.Keys(); len(k) == 1 {
			id = k[0]
		}
	})
	ts.setActive(t, 1)
	ts.openSettingsFor(t)
	ts.applyChartTemplate(id)
	ts.clickButton(t, "Ok")
	if l := ts.paneLook(1); l == nil || l.UTC == nil || *l.UTC {
		t.Errorf("the second chart's look is %+v", l)
	}
}

func TestANewInstallStartsInUTC(t *testing.T) {
	if v := viewOf(&state.State{}, ""); !v.UTC {
		t.Error("a new install isn't in UTC")
	}
}

func TestALayoutsStateWithoutAZoneKeepsLocalTime(t *testing.T) {
	st, err := state.Parse([]byte(`{"layoutId":"A","layouts":{"A":{"name":"A","panes":[{"symbol":"X:A","tf":"1h"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if v := viewOf(st, ""); v.UTC {
		t.Error("a state with layouts but no saved zone shows UTC, not the local time")
	}
}
