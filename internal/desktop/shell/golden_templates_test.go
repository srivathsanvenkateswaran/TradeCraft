//go:build golden

package shell

import (
	"testing"

	"tradecraft/internal/desktop/chart"
)

// twoTemplates are an indicator template and a Trendline template and a chart template, for the scenes.
const twoTemplates = `,"indicatorTemplates":{"t1":{"name":"Momentum","indicators":[{"uid":"a","id":"rsi","params":{}}],"tf":"1h"},` +
	`"t2":{"name":"Trend and volatility","indicators":[{"uid":"b","id":"ema","params":{}}]}},` +
	`"drawingTemplates":{"trend":[{"id":"d1","name":"Warm","color":"#f23645","style":{"width":3}},{"id":"d2","name":"Cool","color":"#2962ff"}]},` +
	`"chartTemplates":{"c1":{"name":"Roomy","look":{"marginTop":20,"grid":"horz"}}}`

func init() {
	goldenPoses["templates-menu"] = goldenScene{pane: studiesPane, state: twoTemplates, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		ts.clickItem(t, "indtemplates")
		ts.w.Frame()
		r, ok := ts.w.FindButtonIn("Momentum", ts.tpl.ind.popup.Rect())
		if !ok {
			t.Fatal("no row Momentum")
		}
		ts.w.Move(centre(r))
		ts.w.Frame()
	}}
	save := func(name string) func(t *testing.T, ts *testShell, s float32) {
		return func(t *testing.T, ts *testShell, s float32) {
			waitForStudies(t, ts)
			ts.askSaveIndTemplate()
			ts.w.Frame()
			ts.w.Type(name)
			ts.w.Frame()
			ts.w.Frame()
			ts.w.Move(1, 1)
		}
	}
	goldenPoses["templates-save-dialog"] = goldenScene{pane: studiesPane, state: twoTemplates, pose: save("Swing")}
	goldenPoses["templates-save-taken"] = goldenScene{pane: studiesPane, state: twoTemplates, pose: save("Momentum")}
	goldenPoses["templates-more-menu"] = goldenScene{pane: studiesPane, panes: gridPanes, state: `,"layout":"2v"`, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForAll(t, ts)
		waitForStudies(t, ts)
		// The pointer goes along the rows of the first chart's legend until it is on an indicator's More.
		r := ts.slots[0].rect
		for y := float32(r.Min.Y) + 30*s; y < float32(r.Min.Y)+110*s; y += 3 * s {
			for x := float32(r.Min.X) + 10*s; x < float32(r.Min.X)+400*s; x += 3 * s {
				ts.w.Move(x, y)
				if a, br, ok := ts.chart.LegendHover(); ok && a == chart.ActMore {
					br = br.Add(r.Min)
					ts.w.Click(float32(br.Min.X+br.Max.X)/2, float32(br.Min.Y+br.Max.Y)/2)
					ts.w.Frame()
					return
				}
			}
		}
		t.Fatal("no More button on the legend")
	}}
	goldenPoses["templates-chart-menu"] = goldenScene{pane: studiesPane, panes: gridPanes, state: `,"layout":"2v"`, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForAll(t, ts)
		waitForStudies(t, ts)
		x, y := ts.inSlot(0, 0.5, 0.5)
		ts.w.RightClick(x, y)
		ts.w.Frame()
	}}
	goldenPoses["templates-draw-select"] = goldenScene{state: twoTemplates, pose: func(t *testing.T, ts *testShell, s float32) {
		oneSelectedTrendline(t, ts)
		ts.clickToolbar(t, "Settings")
		ts.w.Frame()
		press(t, ts.w, "Template")
		ts.w.Frame()
		ts.w.Move(centre(button(t, ts.w, "Warm")))
		ts.w.Frame()
	}}
	goldenPoses["templates-set-select"] = goldenScene{state: twoTemplates, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.openChartSettings()
		ts.w.Frame()
		ts.w.Frame()
		press(t, ts.w, "Template")
		ts.w.Frame()
		ts.w.Move(centre(button(t, ts.w, "Roomy")))
		ts.w.Frame()
	}}
	const styled = `,"indicators":[{"uid":"r1","id":"rsi","params":{},"colors":{"value":"#7e57c2"},"styles":{"value":{"width":3,"dash":"dashed"}}}]`
	goldenPoses["templates-style-width"] = goldenScene{pane: styled, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		settingsOf(t, ts, "r1")
		press(t, ts.w, "Style")
		ts.w.Frame()
	}}
	goldenPoses["templates-style-dotted"] = goldenScene{pane: styled, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		settingsOf(t, ts, "r1")
		press(t, ts.w, "Style")
		ts.w.Frame()
		press(t, ts.w, "RSI colour")
		ts.w.Frame()
		ts.w.Move(centre(button(t, ts.w, "Dotted line")))
		ts.w.Frame()
	}}
}
