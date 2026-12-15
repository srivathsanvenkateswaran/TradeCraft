package shell

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// The review's scenarios for PR 9 (each written to fail on the head that was reviewed).

func uidSet(inds []state.Indicator) []string {
	out := idsOfUIDs(inds)
	slices.Sort(out)
	return out
}

// An indicator added after an apply is no part of it: undo and redo leave it.
func TestAnIndicatorAddedAfterAnApplySurvivesUndoAndRedo(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("Mine", false, false)
	id, _ := ts.onlyTemplate(t)
	ts.applyIndicatorTemplate(id)
	applied := idsOfUIDs(ts.panes()[0].Indicators)
	macd := ts.addIndicator("macd")
	ts.w.Frame()
	ts.undoKey()
	got := ts.panes()[0].Indicators
	if want := []string{"e1", "r1", macd}; !slices.Equal(idsOfUIDs(got), want) {
		t.Errorf("after ⌘Z the chart has %v, want %v", idsOfUIDs(got), want)
	}
	ts.redoKey()
	if want := append(slices.Clone(applied), macd); !slices.Equal(idsOfUIDs(ts.panes()[0].Indicators), want) {
		t.Errorf("after ⌘Y the chart has %v, want %v", idsOfUIDs(ts.panes()[0].Indicators), want)
	}
}

// An indicator that another window put on a chart after an apply to the layout stays through undo, and one
// changed there stays as it was changed.
func TestAnotherWindowsIndicatorSurvivesUndoOfAnApplyToTheLayout(t *testing.T) {
	ts, _ := tplShell(t)
	ts.applyIndicatorsToLayout()
	id := ts.openID()
	ts.store.Update("other", func(st *state.State) {
		layouts.Edit(st, id, time.Now(), func(l *state.Layout) {
			u, m, hid := "m3", "macd", true
			l.Panes[3].Indicators = append(l.Panes[3].Indicators, state.Indicator{UID: &u, ID: &m, Params: json.RawMessage(`{}`), Hidden: &hid})
		})
	})
	ts.w.Frame()
	ts.undoKey()
	ps := ts.panes()
	if got := idsOfUIDs(ps[3].Indicators); !slices.Equal(got, []string{"m3"}) {
		t.Errorf("chart 3 has %v after undo, want the other window's m3 alone", got)
	}
	if h := ps[3].Indicators[0].Hidden; h == nil || !*h {
		t.Error("the other window's change to m3 was lost")
	}
	if got := idsOfUIDs(ps[1].Indicators); !slices.Equal(got, []string{"o1"}) {
		t.Errorf("chart 1 has %v", got)
	}
}

// An apply to the entire layout is one undo entry, undone in one update.
func TestApplyingToTheEntireLayoutIsOneUndoStep(t *testing.T) {
	ts, _ := tplShell(t)
	n0 := ts.undos.Len()
	ts.applyIndicatorsToLayout()
	if got := ts.undos.Len() - n0; got != 1 {
		t.Fatalf("%d undo entries", got)
	}
	n := countUpdates(t, ts)
	ts.undoKey()
	if n.Load() != 1 {
		t.Errorf("undo took %d updates", n.Load())
	}
	ps := ts.panes()
	if !slices.Equal(idsOf(ps[1].Indicators), []string{"sma"}) || len(ps[2].Indicators) != 0 || len(ps[3].Indicators) != 0 {
		t.Errorf("after one ⌘Z the charts have %v, %v, %v", idsOf(ps[1].Indicators), idsOf(ps[2].Indicators), idsOf(ps[3].Indicators))
	}
	ts.redoKey()
	if got := idsOf(ts.panes()[3].Indicators); !slices.Equal(got, []string{"ema", "rsi"}) {
		t.Errorf("after ⌘Y chart 3 has %v", got)
	}
}

// A part whose chart is gone is skipped, and the others are undone.
func TestAPartOfAChartThatIsGoneIsSkipped(t *testing.T) {
	ts, _ := tplShell(t)
	ts.applyIndicatorsToLayout()
	ts.setGrid("2h")
	ts.w.Frame()
	ts.undoKey()
	if got := idsOf(ts.panes()[1].Indicators); !slices.Equal(got, []string{"sma"}) {
		t.Errorf("chart 1 has %v after undo", got)
	}
}

// The order of the drawings and the panes' heights come back with undo.
func TestUndoBringsBackTheDrawingsOrderAndTheHeights(t *testing.T) {
	js := strings.Replace(tplCharts, `"tf":"1h","indicators"`, `"tf":"1h","heights":{"":0.6,"r1":0.4},"indicators"`, 1)
	js = strings.Replace(js, `{"id":"d2"`, `{"id":"d0","type":"trend","pane":"r1","points":[{"time":1,"price":2},{"time":2,"price":3}]},{"id":"d2"`, 1)
	ts := gridShell(t, js)
	ts.saveIndicatorTemplate("Mine", false, false)
	id, _ := ts.onlyTemplate(t)
	before := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT"))
	ts.applyIndicatorTemplate(id)
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, before) {
		t.Errorf("the drawings are %v after undo, were %v", got, before)
	}
	h := ts.panes()[0].Heights
	if h == nil || h.ByOwner == nil {
		t.Fatal("the heights are gone")
	}
	if v, _ := h.ByOwner.Get("r1"); v != 0.4 {
		t.Errorf("the RSI pane's height is %v", v)
	}
}

// With no zone saved, a zone picked in the dialog is that chart's alone, at Ok and also after Save as…
// and Cancel.
func TestAZoneFromTheDialogDoesntReachTheOtherCharts(t *testing.T) {
	const noZone = `{"layout":"2h","active":0,"panes":[{"symbol":"X:A","tf":"1h"},{"symbol":"X:B","tf":"1h"}]}`
	for _, how := range []string{"Ok", "Save as then Cancel"} {
		t.Run(how, func(t *testing.T) {
			ts := gridShell(t, noZone)
			if ts.slots[0].shown.UTC {
				t.Fatal("a state with charts and no zone should be local")
			}
			ts.openSettingsFor(t)
			ts.draftIs(func(v *settingsValues) { v.UTC = true })
			if how == "Ok" {
				ts.clickButton(t, "Ok")
			} else {
				ts.saveChartTemplate("T")
				ts.clickButton(t, "Cancel")
			}
			if ts.slots[1].shown.UTC {
				t.Errorf("%s: the other chart went to UTC; settings %v", how, ts.settingsJSON(t))
			}
			if got := ts.settingsJSON(t)["utc"]; string(got) == "true" {
				t.Errorf("%s: settings.utc is true", how)
			}
			if how != "Ok" && ts.slots[0].shown.UTC {
				t.Error("Cancel left the chart in UTC")
			}
		})
	}
}

const twoLayoutsWithPanes = `{"layoutId":"A","layouts":{` +
	`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"a1","id":"ema","params":{}}]}],"active":0,"opened":9},` +
	`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"B:ONE","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}}]}],"active":0,"opened":5}},` +
	`"drawings":{"A:ONE":[{"id":"g1","type":"trend","pane":"r1","points":[{"time":1,"price":2},{"time":2,"price":3}]}]},` +
	`"indicatorTemplates":{"t1":{"name":"T","indicators":[{"uid":"x","id":"sma","params":{}}]}}}`

// Applying, saving a template or Remove in a layout that another window deleted changes nothing: not B's
// drawings, not B's indicators, and no undo entry.
func TestAnEditInADeletedLayoutChangesNothing(t *testing.T) {
	for _, what := range []string{"apply", "save", "remove all"} {
		t.Run(what, func(t *testing.T) {
			ts, _ := bookShell(t, twoLayoutsWithPanes)
			if ts.layoutID != "A" {
				t.Fatalf("the shell is on %q", ts.layoutID)
			}
			ts.store.Update("other", func(st *state.State) { st.Layouts.Delete("A") })
			before := string(ts.store.Raw())
			n := ts.undos.Len()
			switch what {
			case "apply":
				ts.applyIndicatorTemplate("t1")
			case "save":
				ts.saveIndicatorTemplate("New", false, false)
			case "remove all":
				ts.removeAll(false, true)
			}
			if after := string(ts.store.Raw()); after != before {
				t.Errorf("the state changed:\n%s\n%s", before, after)
			}
			if ts.undos.Len() != n {
				t.Errorf("%d undo entries were pushed", ts.undos.Len()-n)
			}
			ts.w.Frame()
			if !ts.saw("deleted in another window") {
				t.Error("no message says the change wasn't saved")
			}
		})
	}
}

// Rename to a name another template has is refused: the dialog says so and Ok stays off.
func TestRenameToATakenNameIsRefused(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("One", false, false)
	ts.saveIndicatorTemplate("Two", false, false)
	var ids []string
	ts.store.View(func(st *state.State) { ids = st.IndicatorTemplates.Keys() })
	ts.askRenameIndTemplate(ids[0])
	ts.w.Frame()
	ts.w.Type("Two")
	ts.w.Frame()
	ts.w.Frame()
	d := &ts.tpl.name
	if !d.ok.Disabled || d.ok.Label == "Replace" {
		t.Errorf("Ok is off %v and says %q", d.ok.Disabled, d.ok.Label)
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if !d.dialog.IsOpen(&ts.host) || !slices.Equal(ts.tplNames(), []string{"One", "Two"}) {
		t.Errorf("the dialog is open %v and the names %v", d.dialog.IsOpen(&ts.host), ts.tplNames())
	}
}

// A template saved from a drawing with no style puts that back: colour and style are absent in it.
func TestADrawingTemplateRestoresAnAbsentStyle(t *testing.T) {
	ts, _ := templatedDrawShell(t)
	ts.clickButton(t, "Cancel")
	ts.saveDrawingTemplate("A", "Plain")
	ts.applyDrawingTemplate("A", "t1")
	if d := ts.saved(t, "A"); d.Style == nil || *d.Style.Width != 4 {
		t.Fatalf("Red didn't apply: %s", oneJSON(t, d))
	}
	var plain string
	for _, tp := range ts.drawingTemplatesOf("trend") {
		if str0(tp.Name) == "Plain" {
			plain = str0(tp.ID)
		}
	}
	ts.applyDrawingTemplate("A", plain)
	if d := ts.saved(t, "A"); d.Style != nil || str0(d.Color) != "#2962ff" {
		t.Errorf("after Plain the drawing is %s, want its own colour and no style", oneJSON(t, d))
	}
	// A template with neither colour nor style takes both away.
	ts.saveDrawingTemplateOf(state.Drawing{Type: new("trend")}, "Bare")
	for _, tp := range ts.drawingTemplatesOf("trend") {
		if str0(tp.Name) == "Bare" {
			ts.applyDrawingTemplate("A", str0(tp.ID))
		}
	}
	if d := ts.saved(t, "A"); d.Color != nil || d.Style != nil {
		t.Errorf("after Bare the drawing is %s", oneJSON(t, d))
	}
}

// A second template applied in one dialog replaces the first one's browser keys.
func TestASecondTemplateReplacesTheFirstsBrowserKeys(t *testing.T) {
	ts := lookShell(t, lookCharts)
	patch(t, ts, "chartTemplates", `{"c1":{"name":"A","look":{"down":"#111111"}},"c2":{"name":"B","look":{"up":"#222222"}}}`)
	ts.w.Frame()
	ts.openSettingsFor(t)
	ts.applyChartTemplate("c1")
	ts.applyChartTemplate("c2")
	ts.clickButton(t, "Ok")
	var look map[string]json.RawMessage
	json.Unmarshal([]byte(ts.settingsLookJSON(t)), &look)
	if look["down"] != nil || string(look["up"]) != `"#222222"` {
		t.Errorf("settings.look is %v", look)
	}
}

// A chart template keeps symbolLabels and the look's own unknown keys, saved and applied.
func TestAChartTemplateKeepsSymbolLabelsAndUnknownKeys(t *testing.T) {
	ts := lookShell(t, strings.Replace(lookCharts, `{"symbol":"X:A","tf":"1h"}`, `{"symbol":"X:A","tf":"1h","look":{"symbolLabels":true,"zz":{"k":1}}}`, 1))
	ts.openSettingsFor(t)
	ts.saveChartTemplate("Keep")
	ts.clickButton(t, "Cancel")
	var look map[string]json.RawMessage
	for _, raw := range ts.tplsOf(t, "chartTemplates") {
		json.Unmarshal(raw["look"], &look)
	}
	if string(look["symbolLabels"]) != "true" || string(look["zz"]) != `{"k":1}` {
		t.Fatalf("the template's look is %v", look)
	}
	ts.setActive(t, 1)
	ts.openSettingsFor(t)
	var id string
	ts.store.View(func(st *state.State) { id = st.ChartTemplates.Keys()[0] })
	ts.applyChartTemplate(id)
	ts.clickButton(t, "Ok")
	if l := ts.paneLook(1); l == nil || l.SymbolLabels == nil || !*l.SymbolLabels || string(l.Extra["zz"]) != `{"k":1}` {
		t.Errorf("the second chart's look is %+v", l)
	}
}

// Undo of an applied template puts back the symbol and interval it set, and leaves an indicators key that
// wasn't there absent.
func TestUndoLeavesTheSymbolAndIntervalAndAnAbsentKey(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("Both", true, true)
	id, _ := ts.onlyTemplate(t)
	ts.setActive(t, 2)
	ts.applyIndicatorTemplate(id)
	ts.undoKey()
	p := ts.panes()[2]
	if str0(p.Symbol) != "BINANCE:BTCUSDT" || str0(p.TF) != "1h" {
		t.Errorf("after undo the chart shows %q on %q, want what the template set", str0(p.Symbol), str0(p.TF))
	}
	if p.Indicators != nil {
		t.Errorf("the indicators key is %v, want it absent", p.Indicators)
	}
	ts.redoKey()
	if p := ts.panes()[2]; str0(p.Symbol) != "BINANCE:BTCUSDT" || str0(p.TF) != "1h" {
		t.Errorf("after redo the chart shows %q on %q", str0(p.Symbol), str0(p.TF))
	}
}

// Another window making another chart the active one doesn't close the Settings dialog or drop its edits.
func TestSettingsSurvivesAnotherWindowsActiveChart(t *testing.T) {
	ts := lookShell(t, lookCharts)
	ts.openSettingsFor(t)
	ts.draftIs(func(v *settingsValues) { v.MarginTop = 7 })
	id := ts.openID()
	ts.store.Update("other", func(st *state.State) {
		layouts.Edit(st, id, time.Now(), func(l *state.Layout) { one := 1; l.Active = &one })
	})
	ts.w.Frame()
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) || ts.chartSettings.draft.MarginTop != 7 {
		t.Fatalf("the dialog is open %v with margin %d", ts.chartSettings.dialog.IsOpen(&ts.host), ts.chartSettings.draft.MarginTop)
	}
	ts.clickButton(t, "Ok")
	if l := ts.paneLook(0); l == nil || l.MarginTop == nil || *l.MarginTop != 7 {
		t.Errorf("the first chart's look is %+v", l)
	}
}

// Dots have no width or style.
func TestDotsHaveNoThicknessOrStyle(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"p1","id":"psar","params":{}}]}],"settings":{"volume":false}}`, nil)
	openStyle(t, ts, "p1", "SAR colour")
	if ts.settings.palette.Line {
		t.Error("a Parabolic SAR's popup has a thickness and a style")
	}
}

// Settings left open when the window goes to another layout, or its layout is deleted in another window, is
// closed without writing, and the next layout's charts show no preview of it.
func TestSettingsClosesWhenTheWindowLeavesItsLayout(t *testing.T) {
	for _, how := range []string{"open another layout", "layout deleted elsewhere"} {
		t.Run(how, func(t *testing.T) {
			ts, _ := bookShell(t, twoLayoutsWithPanes)
			ts.openSettingsFor(t)
			ts.draftIs(func(v *settingsValues) { v.MarginTop = 40 })
			if how == "open another layout" {
				ts.openLayout("B")
			} else {
				ts.store.Update("other", func(st *state.State) { st.Layouts.Delete("A") })
			}
			ts.w.Frame()
			ts.w.Frame()
			if ts.layoutID != "B" {
				t.Fatalf("the shell is on %q", ts.layoutID)
			}
			if ts.chartSettings.dialog.IsOpen(&ts.host) {
				t.Error("the Settings dialog is still open")
			}
			if ts.chartSettings.previewing {
				t.Error("the dialog still previews")
			}
			if l := ts.paneLook(0); l != nil && l.MarginTop != nil {
				t.Errorf("layout B's chart has margin %d", *l.MarginTop)
			}
		})
	}
}

const addedToLayout = `{"layout":"2h","active":0,"panes":[` +
	`{"symbol":"X:A","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":9}}]},` +
	`{"symbol":"X:B","tf":"1h","indicators":[{"uid":"o1","id":"sma","params":{}}]}]}`

// Undo and redo of Add this indicator to the entire layout leave a change made since to an indicator the
// chart already had, here or in another window.
func TestUndoOfAddToLayoutKeepsLaterChangesToTheChartsOwnIndicators(t *testing.T) {
	ts := gridShell(t, addedToLayout)
	ts.addIndicatorToLayout("e1")
	id := ts.openID()
	ts.store.Update("other", func(st *state.State) {
		layouts.Edit(st, id, time.Now(), func(l *state.Layout) {
			l.Panes[1].Indicators[0].Params = json.RawMessage(`{"length":50}`)
		})
	})
	ts.w.Frame()
	length := func() string {
		for _, in := range ts.panes()[1].Indicators {
			if in.UID != nil && *in.UID == "o1" {
				return string(in.Params)
			}
		}
		return "gone"
	}
	ts.undoKey()
	if got := length(); got != `{"length":50}` {
		t.Errorf("after ⌘Z o1 has %s", got)
	}
	if got := idsOf(ts.panes()[1].Indicators); !slices.Equal(got, []string{"sma"}) {
		t.Errorf("after ⌘Z chart 1 has %v", got)
	}
	ts.redoKey()
	if got := length(); got != `{"length":50}` {
		t.Errorf("after ⌘Y o1 has %s", got)
	}
	if got := idsOf(ts.panes()[1].Indicators); !slices.Equal(got, []string{"sma", "ema"}) {
		t.Errorf("after ⌘Y chart 1 has %v", got)
	}
}

// Undo then redo of an applied template keeps a later change to one of its indicators.
func TestRedoOfAnApplyKeepsALaterChangeToItsIndicator(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("Mine", false, false)
	id, _ := ts.onlyTemplate(t)
	ts.applyIndicatorTemplate(id)
	lay := ts.openID()
	uid := *ts.panes()[0].Indicators[0].UID
	ts.store.Update("other", func(st *state.State) {
		layouts.Edit(st, lay, time.Now(), func(l *state.Layout) {
			l.Panes[0].Indicators[0].Params = json.RawMessage(`{"length":77}`)
		})
	})
	ts.w.Frame()
	ts.undoKey()
	ts.redoKey()
	for _, in := range ts.panes()[0].Indicators {
		if in.UID != nil && *in.UID == uid {
			if string(in.Params) != `{"length":77}` {
				t.Errorf("after undo and redo the indicator has %s", in.Params)
			}
			return
		}
	}
	t.Error("the indicator is gone")
}

// A chart template saved from a chart takes the browser-only keys from settings.look, where the browser
// writes them, and not from the copy an earlier apply left in the chart's look.
func TestChartTemplateTakesBrowserKeysFromTheSettingsLook(t *testing.T) {
	ts := lookShell(t, lookCharts)
	id := ts.openID()
	ts.store.Update("setup", func(st *state.State) {
		layouts.Edit(st, id, time.Now(), func(l *state.Layout) {
			l.Panes[0].Look = &state.Look{Extra: map[string]json.RawMessage{"candleUp": json.RawMessage(`"#111111"`)}}
		})
		st.Settings.Look.Extra = map[string]json.RawMessage{"candleUp": json.RawMessage(`"#222222"`)}
	})
	ts.w.Frame()
	ts.openSettingsFor(t)
	ts.saveChartTemplate("Mine")
	if got := ts.tplsOf(t, "chartTemplates"); len(got) != 1 {
		t.Fatalf("templates: %v", got)
	}
	if got := templateLook(t, ts); !strings.Contains(got, "#222222") || strings.Contains(got, "#111111") {
		t.Errorf("the template's look is %s", got)
	}
}

func templateLook(t *testing.T, ts *testShell) string {
	t.Helper()
	for _, v := range ts.tplsOf(t, "chartTemplates") {
		return string(v["look"])
	}
	return ""
}
