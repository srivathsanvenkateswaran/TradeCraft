package shell

import (
	"image"
	"slices"
	"testing"

	"tradecraft/internal/state"
)

// The exit check of templates (PR 9). An indicator template with its symbol and interval is saved from one
// chart and applied to another; an indicator goes to the entire layout; a Trendline template is saved and
// applied to another Trendline; the active chart's settings are changed, applied to all, saved as a chart
// template and applied on another layout. After each a shell opened on the same state has what was saved.
func TestExitTemplates(t *testing.T) {
	ts := gridShell(t, tplCharts)
	again := func() *testShell {
		t.Helper()
		n := openTestShellWith(t, string(ts.store.Raw()), &memPrefs{}, image.Pt(1280, 800), 1, nil)
		waitForAll(t, n)
		return n
	}

	// An indicator template with the symbol and interval, applied on the third chart.
	ts.saveIndicatorTemplate("Setup", true, true)
	id, _ := ts.onlyTemplate(t)
	ts.setActive(t, 2)
	ts.applyIndicatorTemplate(id)
	waitForAll(t, ts)
	n := again()
	if got := n.panes()[2]; str0(got.Symbol) != "BINANCE:BTCUSDT" || str0(got.TF) != "1h" || !slices.Equal(idsOf(got.Indicators), []string{"ema", "rsi"}) {
		t.Errorf("after the template the third chart is %q on %q with %v", str0(got.Symbol), str0(got.TF), idsOf(got.Indicators))
	}
	if names := n.tplNames(); !slices.Equal(names, []string{"Setup"}) {
		t.Errorf("the new shell has the templates %v", names)
	}
	if n.slots[2].shown.Symbol != "BINANCE:BTCUSDT" {
		t.Errorf("the new shell's third chart shows %q", n.slots[2].shown.Symbol)
	}

	// An indicator to the entire layout.
	ts.setActive(t, 0)
	ts.addIndicatorToLayout("e1")
	n = again()
	for i := 1; i < 4; i++ {
		if !slices.Contains(idsOf(n.panes()[i].Indicators), "ema") {
			t.Errorf("chart %d has %v after Add to the entire layout", i, idsOf(n.panes()[i].Indicators))
		}
	}

	// A Trendline template, applied to another Trendline.
	ts.store.Update("test", func(st *state.State) {
		list, _ := st.Drawings.Get("BINANCE:BTCUSDT")
		for i := range list {
			if str0(list[i].ID) == "d2" {
				list[i].Color = new("#f23645")
				list[i].Style = &state.Style{Width: new(3.0), Dash: new("dashed")}
			}
		}
		st.Drawings.Set("BINANCE:BTCUSDT", list)
	})
	ts.w.Frame()
	ts.saveDrawingTemplate("d2", "Warm")
	ts.applyDrawingTemplate("d1", str0(ts.drawingTemplatesOf("trend")[0].ID))
	n = again()
	got := n.drawingTemplatesOf("trend")
	if len(got) != 1 || str0(got[0].Name) != "Warm" || str0(got[0].Color) != "#f23645" || *got[0].Style.Width != 3 {
		t.Fatalf("the new shell's Trendline templates are %+v", got)
	}
	var d1 state.Drawing
	for _, d := range n.savedDrawings("BINANCE:BTCUSDT") {
		if str0(d.ID) == "d1" {
			d1 = d
		}
	}
	if str0(d1.Color) != "#f23645" || d1.Style == nil || str0(d1.Style.Dash) != "dashed" || str0(d1.Pane) != "r1" {
		t.Errorf("d1 after the template is %s", oneJSON(t, d1))
	}

	// The active chart's settings, to all charts, saved as a template and applied on another layout.
	ts.openSettingsFor(t)
	ts.draftIs(func(v *settingsValues) { v.MarginTop, v.VertGrid = 12, false })
	ts.chartSettings.all.Value = true
	ts.clickButton(t, "Ok")
	ts.openSettingsFor(t)
	ts.saveChartTemplate("Roomy")
	ts.clickButton(t, "Cancel")
	n = again()
	for i := range 4 {
		l := n.paneLook(i)
		if l == nil || l.MarginTop == nil || *l.MarginTop != 12 || str0(l.Grid) != "horz" {
			t.Errorf("chart %d's look is %+v", i, l)
		}
		if n.slots[i].shown.MarginTop != 12 || n.slots[i].shown.VertGrid {
			t.Errorf("the new shell's chart %d shows margin %d, vertical lines %v", i, n.slots[i].shown.MarginTop, n.slots[i].shown.VertGrid)
		}
	}
	ts.newLayout("Other")
	waitForAll(t, ts)
	var cid string
	ts.store.View(func(st *state.State) { cid = st.ChartTemplates.Keys()[0] })
	if ts.slots[0].shown.MarginTop == 12 {
		t.Fatal("the new layout shows the old layout's margins")
	}
	ts.applyChartTemplate(cid)
	n = openTestShellWith(t, string(ts.store.Raw()), &memPrefs{}, image.Pt(1280, 800), 1, nil)
	waitForAll(t, n)
	if n.layoutID == "" || n.slots[0].shown.MarginTop != 12 || n.slots[0].shown.VertGrid {
		t.Errorf("the template on the other layout: margin %d, vertical lines %v", n.slots[0].shown.MarginTop, n.slots[0].shown.VertGrid)
	}
}
