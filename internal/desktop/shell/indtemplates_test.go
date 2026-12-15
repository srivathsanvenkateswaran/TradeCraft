package shell

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// tplCharts is four charts. The first has an EMA, an RSI built on it, and a Trendline in the RSI's pane.
const tplCharts = `{"layout":"4","active":0,"panes":[` +
	`{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[` +
	`{"uid":"e1","id":"ema","params":{"length":9},"hidden":true},` +
	`{"uid":"r1","id":"rsi","params":{"source":"ind:e1:ema","length":7},"colors":{"rsi":"#ff0000"},` +
	`"styles":{"rsi":{"width":3,"dash":"dashed","zz":1}},"future":{"k":1}}]},` +
	`{"symbol":"BINANCE:ETHUSDT","tf":"4h","indicators":[{"uid":"o1","id":"sma","params":{}}]},` +
	`{"symbol":"US:AAPL","tf":"1D"},{"symbol":"FX:EURUSD","tf":"15m"}],` +
	`"drawings":{"BINANCE:BTCUSDT":[{"id":"d1","type":"trend","pane":"r1","points":[{"time":1,"price":2},{"time":2,"price":3}]},` +
	`{"id":"d2","type":"trend","points":[{"time":1,"price":2},{"time":2,"price":3}]}]}}`

func tplShell(t *testing.T) (*testShell, *int) {
	t.Helper()
	ts := gridShell(t, tplCharts)
	n := ts.changes(t)
	return ts, n
}

// tplsOf is the state's templates of kind key as a JSON object.
func (ts *testShell) tplsOf(t *testing.T, key string) map[string]map[string]json.RawMessage {
	t.Helper()
	var all map[string]json.RawMessage
	if err := json.Unmarshal(ts.store.Raw(), &all); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]json.RawMessage{}
	if raw, ok := all[key]; ok {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// onlyTemplate is the one indicator template, with its id.
func (ts *testShell) onlyTemplate(t *testing.T) (string, state.IndicatorTemplate) {
	t.Helper()
	var id string
	var tpl state.IndicatorTemplate
	ts.store.View(func(st *state.State) {
		if keys := st.IndicatorTemplates.Keys(); len(keys) == 1 {
			id = keys[0]
			tpl, _ = st.IndicatorTemplates.Get(id)
			tpl = state.IndicatorTemplate{Name: tpl.Name, Indicators: state.CloneIndicators(tpl.Indicators), Symbol: tpl.Symbol, TF: tpl.TF, Extra: tpl.Extra}
		}
	})
	if id == "" {
		t.Fatalf("the state has no single indicator template: %s", ts.store.Raw())
	}
	return id, tpl
}

func idsOf(inds []state.Indicator) []string {
	var out []string
	for _, in := range inds {
		out = append(out, str0(in.ID))
	}
	return out
}

func (ts *testShell) panes() []state.Pane { return ts.openLayoutNow().Panes }

func TestTheChevronIsAfterIndicators(t *testing.T) {
	ts := gridShell(t, tplCharts)
	inds := button(t, ts.w, indsLabel)
	r := ts.headerItemRect("indtemplates")
	if r.Dx() != 24 || r.Dy() != 38 || r.Min.X != inds.Max.X {
		t.Errorf("the chevron is %v after the Indicators button %v, want 24 × 38 right after it", r, inds)
	}
	if rp := ts.headerItemRect("replay"); rp.Min.X < r.Max.X {
		t.Errorf("Replay at %v is not after the chevron at %v", rp, r)
	}
}

func TestSaveAnIndicatorTemplate(t *testing.T) {
	ts, n := tplShell(t)
	ts.saveIndicatorTemplate("  Mine  ", false, false)
	if *n != 1 {
		t.Errorf("%d updates", *n)
	}
	_, tpl := ts.onlyTemplate(t)
	if str0(tpl.Name) != "Mine" || len(tpl.Indicators) != 2 || tpl.Symbol != nil || tpl.TF != nil {
		t.Fatalf("the template is %+v", tpl)
	}
	// The source names the EMA's entry in the template, which has the EMA's uid.
	if tpl.Indicators[0].UID == nil || *tpl.Indicators[0].UID != "e1" || !strings.Contains(string(tpl.Indicators[1].Params), `"ind:e1:ema"`) {
		t.Errorf("the entries are %+v", tpl.Indicators)
	}
	// The styles, colours and keys the build doesn't know come with it.
	var b []byte
	for _, raw := range ts.tplsOf(t, "indicatorTemplates") {
		b = raw["indicators"]
	}
	for _, want := range []string{`"colors":{"rsi":"#ff0000"}`, `"width":3`, `"dash":"dashed"`, `"zz":1`, `"future":{"k":1}`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the template's indicators lack %s: %s", want, b)
		}
	}
}

func TestRememberSymbolAndInterval(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("Both", true, true)
	_, tpl := ts.onlyTemplate(t)
	if str0(tpl.Symbol) != "BINANCE:BTCUSDT" || str0(tpl.TF) != "1h" {
		t.Errorf("remembers %q on %q", str0(tpl.Symbol), str0(tpl.TF))
	}
	ts.saveIndicatorTemplate("Interval only", false, true)
	raw := ts.tplsOf(t, "indicatorTemplates")
	for _, tp := range raw {
		if string(tp["name"]) == `"Interval only"` {
			if _, has := tp["symbol"]; has {
				t.Errorf("the template that doesn't remember the symbol has one: %v", tp)
			}
			if string(tp["tf"]) != `"1h"` {
				t.Errorf("tf %s", tp["tf"])
			}
		}
	}
}

func TestATemplateNameIsTrimmedAndCut(t *testing.T) {
	if got, ok := templateName("  héllo ✓  "); !ok || got != "héllo ✓" {
		t.Errorf("%q %v", got, ok)
	}
	long := strings.Repeat("é", 70)
	if got, _ := templateName(long); len([]rune(got)) != 64 {
		t.Errorf("%d characters", len([]rune(got)))
	}
	if _, ok := templateName("   "); ok {
		t.Error("an empty name was taken")
	}
}

func TestApplyReplacesTheIndicators(t *testing.T) {
	ts, n := tplShell(t)
	ts.saveIndicatorTemplate("Mine", false, false)
	id, _ := ts.onlyTemplate(t)
	// Chart 2 has its own indicator; make it the active one and apply.
	ts.setActive(t, 1)
	*n = 0
	ts.applyIndicatorTemplate(id)
	if *n != 1 {
		t.Errorf("%d updates", *n)
	}
	got := ts.panes()[1].Indicators
	if !slices.Equal(idsOf(got), []string{"ema", "rsi"}) {
		t.Fatalf("the chart has %v", idsOf(got))
	}
	for _, in := range got {
		if u := str0(in.UID); u == "e1" || u == "r1" || u == "o1" || u == "" {
			t.Errorf("an entry kept or lacks its uid: %q", u)
		}
	}
	if got[0].Hidden == nil || !*got[0].Hidden || !strings.Contains(string(got[1].Params), `"length":7`) || got[1].Styles == nil {
		t.Errorf("hidden, params and styles didn't come: %+v", got)
	}
	if ts.panes()[0].Indicators[0].UID == nil || *ts.panes()[0].Indicators[0].UID != "e1" {
		t.Error("another chart's indicators changed")
	}
}

func TestApplyRewritesSources(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("Mine", false, false)
	id, _ := ts.onlyTemplate(t)
	ts.applyIndicatorTemplate(id)
	got := ts.panes()[0].Indicators
	if len(got) != 2 {
		t.Fatalf("%d indicators", len(got))
	}
	want := `"ind:` + str0(got[0].UID) + `:ema"`
	if !strings.Contains(string(got[1].Params), want) {
		t.Errorf("the RSI's params %s don't name the EMA's new uid %s", got[1].Params, want)
	}
	if !strings.Contains(string(got[1].Params), `"length":7`) {
		t.Errorf("other params were lost: %s", got[1].Params)
	}
}

func TestApplySetsSymbolAndInterval(t *testing.T) {
	ts, n := tplShell(t)
	ts.saveIndicatorTemplate("Both", true, true)
	id, _ := ts.onlyTemplate(t)
	ts.setActive(t, 2)
	*n = 0
	ts.applyIndicatorTemplate(id)
	p := ts.panes()[2]
	if str0(p.Symbol) != "BINANCE:BTCUSDT" || str0(p.TF) != "1h" || *n != 1 {
		t.Errorf("the chart shows %q on %q after %d updates", str0(p.Symbol), str0(p.TF), *n)
	}
	// A template without them leaves them.
	ts.saveIndicatorTemplate("Neither", false, false)
	var other string
	ts.store.View(func(st *state.State) {
		for _, k := range st.IndicatorTemplates.Keys() {
			if tp, _ := st.IndicatorTemplates.Get(k); str0(tp.Name) == "Neither" {
				other = k
			}
		}
	})
	ts.setActive(t, 3)
	ts.applyIndicatorTemplate(other)
	if p := ts.panes()[3]; str0(p.Symbol) != "FX:EURUSD" || str0(p.TF) != "15m" {
		t.Errorf("the chart shows %q on %q", str0(p.Symbol), str0(p.TF))
	}
}

func TestATemplateWithAMissingIndicator(t *testing.T) {
	ts, _ := tplShell(t)
	patch(t, ts, "indicatorTemplates", `{"t1":{"name":"Old","indicators":[`+
		`{"uid":"a","id":"ema","params":{}},{"uid":"b","id":"gone-custom","params":{"x":1},"zz":2}]}}`)
	ts.w.Frame()
	ts.setActive(t, 2)
	ts.applyIndicatorTemplate("t1")
	got := ts.panes()[2].Indicators
	if !slices.Equal(idsOf(got), []string{"ema", "gone-custom"}) {
		t.Fatalf("the chart has %v, want the EMA and the unknown one kept", idsOf(got))
	}
	if !strings.Contains(string(got[1].Params), `"x":1`) || string(got[1].Extra["zz"]) != "2" {
		t.Errorf("the unknown indicator was changed: %+v", got[1])
	}
	ts.w.Frame()
	if !ts.saw("gone-custom") {
		t.Error("no toast names the indicator")
	}
	// The template keeps it too.
	if raw := ts.tplsOf(t, "indicatorTemplates")["t1"]; !strings.Contains(string(raw["indicators"]), "gone-custom") {
		t.Errorf("the template lost it: %s", raw["indicators"])
	}
}

func TestSavingUnderATakenName(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("Mine", false, false)
	id, _ := ts.onlyTemplate(t)
	ts.setActive(t, 1)
	ts.saveIndicatorTemplate("Mine", false, true)
	id2, tpl := ts.onlyTemplate(t) // still the one
	if id2 != id || len(tpl.Indicators) != 1 || str0(tpl.TF) != "4h" {
		t.Errorf("the template under %q is %+v", id2, tpl)
	}
	// The dialog says so, and Ok says Replace.
	ts.setActive(t, 0)
	ts.askSaveIndTemplate()
	ts.w.Frame()
	ts.w.Type("Mine")
	ts.w.Frame()
	ts.w.Frame()
	d := &ts.tpl.name
	if d.ok.Label != "Replace" || !ts.saw("A template has that name") {
		t.Errorf("Ok says %q, note shown %v", d.ok.Label, ts.saw("A template has that name"))
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if _, tpl := ts.onlyTemplate(t); len(tpl.Indicators) != 2 {
		t.Errorf("the template wasn't replaced: %+v", tpl)
	}
}

func TestDeleteAndRename(t *testing.T) {
	ts, n := tplShell(t)
	ts.saveIndicatorTemplate("One", false, false)
	ts.saveIndicatorTemplate("Two", false, false)
	var ids []string
	ts.store.View(func(st *state.State) { ids = st.IndicatorTemplates.Keys() })
	if len(ids) != 2 {
		t.Fatalf("templates %v", ids)
	}
	*n = 0
	ts.renameIndicatorTemplate(ids[0], "  Uno ")
	ts.renameIndicatorTemplate(ids[0], "Two") // taken
	if *n != 1 {
		t.Errorf("%d updates", *n)
	}
	ts.deleteIndicatorTemplate(ids[1])
	_, tpl := ts.onlyTemplate(t)
	if str0(tpl.Name) != "Uno" {
		t.Errorf("left %q", str0(tpl.Name))
	}
	ts.applyIndicatorTemplate(ids[1]) // gone elsewhere: nothing happens
}

func TestTheMenuListsSavesAndApplies(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("Mine", false, false)
	ts.setActive(t, 2)
	ts.clickItem(t, "indtemplates")
	if !ts.host.IsOpen(&ts.tpl.ind.popup) {
		t.Fatal("the chevron opened nothing")
	}
	r, ok := ts.w.FindButtonIn("Mine", ts.tpl.ind.popup.Rect())
	if !ok {
		t.Fatal("the menu has no row for the template")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	if got := ts.panes()[2].Indicators; len(got) != 2 || ts.host.IsOpen(&ts.tpl.ind.popup) {
		t.Errorf("the pick left %d indicators, menu open %v", len(got), ts.host.IsOpen(&ts.tpl.ind.popup))
	}
	// Save indicator template… asks the name.
	ts.clickItem(t, "indtemplates")
	r, ok = ts.w.FindButtonIn(saveIndTplLabel, ts.tpl.ind.popup.Rect())
	if !ok {
		t.Fatal("no save row")
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
	if !ts.tpl.name.dialog.IsOpen(&ts.host) || ts.tpl.name.dialog.Title != "Save indicator template" {
		t.Fatal("the save row opened no dialog")
	}
	ts.w.Type("Fresh")
	ts.w.Frame()
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if names := ts.tplNames(); !slices.Equal(names, []string{"Mine", "Fresh"}) {
		t.Errorf("templates %v", names)
	}
}

func (ts *testShell) tplNames() (out []string) {
	ts.store.View(func(st *state.State) {
		for _, k := range st.IndicatorTemplates.Keys() {
			tp, _ := st.IndicatorTemplates.Get(k)
			out = append(out, str0(tp.Name))
		}
	})
	return out
}

func TestADialogClosesWithItsChart(t *testing.T) {
	ts, _ := tplShell(t)
	ts.askSaveIndTemplate()
	ts.w.Frame()
	if !ts.tpl.name.dialog.IsOpen(&ts.host) {
		t.Fatal("no dialog")
	}
	ts.closeDialogsOf(ts.cur())
	if ts.tpl.name.dialog.IsOpen(&ts.host) {
		t.Error("the dialog stayed open for a chart that closed it")
	}
}

func TestADialogSavesFromItsOwnChart(t *testing.T) {
	ts, _ := tplShell(t)
	ts.askSaveIndTemplate() // opened for chart 0
	ts.w.Frame()
	ts.setActive(t, 1)
	ts.w.Type("Zero")
	ts.w.Frame()
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	_, tpl := ts.onlyTemplate(t)
	if len(tpl.Indicators) != 2 {
		t.Errorf("the dialog saved the indicators of %v, not of the chart it was opened for", idsOf(tpl.Indicators))
	}
}

func TestAddThisIndicatorToTheEntireLayout(t *testing.T) {
	ts, _ := tplShell(t)
	n := countUpdates(t, ts)
	ts.addIndicatorToLayout("e1")
	if n.Load() != 1 {
		t.Errorf("%d updates", n.Load())
	}
	ps := ts.panes()
	seen := map[string]bool{}
	for i := 1; i < 4; i++ {
		var emas []state.Indicator
		for _, in := range ps[i].Indicators {
			if str0(in.ID) == "ema" {
				emas = append(emas, in)
			}
		}
		if len(emas) != 1 || seen[str0(emas[0].UID)] || str0(emas[0].UID) == "e1" {
			t.Errorf("chart %d has EMAs %+v", i, emas)
		}
		seen[str0(emas[0].UID)] = true
	}
	if !slices.Equal(idsOf(ps[1].Indicators), []string{"sma", "ema"}) || len(ps[0].Indicators) != 2 {
		t.Errorf("chart 1 has %v and chart 0 %d indicators", idsOf(ps[1].Indicators), len(ps[0].Indicators))
	}
}

func TestApplyTheseIndicatorsToTheEntireLayout(t *testing.T) {
	ts, _ := tplShell(t)
	n := countUpdates(t, ts)
	ts.applyIndicatorsToLayout()
	if n.Load() != 1 {
		t.Errorf("%d updates", n.Load())
	}
	ps := ts.panes()
	for i := 1; i < 4; i++ {
		if !slices.Equal(idsOf(ps[i].Indicators), []string{"ema", "rsi"}) {
			t.Errorf("chart %d has %v", i, idsOf(ps[i].Indicators))
			continue
		}
		if want := `"ind:` + str0(ps[i].Indicators[0].UID) + `:ema"`; !strings.Contains(string(ps[i].Indicators[1].Params), want) {
			t.Errorf("chart %d's RSI has %s, want %s", i, ps[i].Indicators[1].Params, want)
		}
	}
	if str0(ps[0].Indicators[0].UID) != "e1" {
		t.Error("the source chart's indicators changed")
	}
}

func TestTheLayoutRowsAreInTheMenus(t *testing.T) {
	ts, _ := tplShell(t)
	x, y := ts.inSlot(0, 0.5, 0.5)
	ts.w.RightClick(x, y)
	ts.w.Frame()
	if got := ts.chartMenuLabels(); !slices.Contains(got, applyToLayout) {
		t.Errorf("the chart's menu has %v", got)
	}
	ts.cmenu.menu.Close(&ts.host)
	// The legend's More opens a menu with Add this indicator to the entire layout.
	ts.openIndicatorMore("e1")
	ts.w.Frame()
	if got := ts.chartMenuLabels(); !slices.Equal(got, []string{addToLayoutLabel}) {
		t.Errorf("More's menu has %v", got)
	}
}

func TestApplyingATemplateRemovesThePanesDrawings(t *testing.T) {
	ts, n := tplShell(t)
	ts.saveIndicatorTemplate("Mine", false, false)
	id, _ := ts.onlyTemplate(t)
	*n = 0
	ts.applyIndicatorTemplate(id)
	if *n != 1 {
		t.Errorf("%d updates", *n)
	}
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"d2"}) {
		t.Errorf("the drawings are %v, want the one in the price pane", got)
	}
}

func TestUndoOfAnAppliedTemplateBringsBackIndicatorsAndDrawings(t *testing.T) {
	ts, _ := tplShell(t)
	ts.saveIndicatorTemplate("Mine", false, false)
	id, _ := ts.onlyTemplate(t)
	ts.applyIndicatorTemplate(id)
	applied := idsOfUIDs(ts.panes()[0].Indicators)
	ts.undoKey()
	if got := idsOfUIDs(ts.panes()[0].Indicators); !slices.Equal(got, []string{"e1", "r1"}) {
		t.Errorf("after one ⌘Z the chart has %v", got)
	}
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"d1", "d2"}) && !slices.Equal(got, []string{"d2", "d1"}) {
		t.Errorf("the drawings are %v", got)
	}
	ts.redoKey()
	if got := idsOfUIDs(ts.panes()[0].Indicators); !slices.Equal(got, applied) {
		t.Errorf("after ⌘Y the chart has %v, want %v", got, applied)
	}
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"d2"}) {
		t.Errorf("after ⌘Y the drawings are %v", got)
	}
}

func idsOfUIDs(inds []state.Indicator) (out []string) {
	for _, in := range inds {
		out = append(out, str0(in.UID))
	}
	return out
}

func TestApplyingToTheEntireLayoutRemovesTheirPanesDrawings(t *testing.T) {
	const withPane = `{"layout":"2h","active":0,"panes":[` +
		`{"symbol":"X:A","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{}}]},` +
		`{"symbol":"X:B","tf":"1h","indicators":[{"uid":"r2","id":"rsi","params":{}}],"drawings":[{"id":"own","type":"trend","pane":"r2","points":[{"time":1,"price":2},{"time":2,"price":3}]}]}],` +
		`"drawings":{"X:B":[{"id":"g1","type":"trend","pane":"r2","points":[{"time":1,"price":2},{"time":2,"price":3}]},{"id":"g2","type":"trend","points":[{"time":1,"price":2},{"time":2,"price":3}]}]}}`
	ts := gridShell(t, withPane)
	ts.applyIndicatorsToLayout()
	ps := ts.panes()
	if len(ps[1].Drawings) != 0 {
		t.Errorf("the chart's own list has %d drawings", len(ps[1].Drawings))
	}
	if got := drawingIDs(ts.savedDrawings("X:B")); !slices.Equal(got, []string{"g2"}) {
		t.Errorf("the global list has %v", got)
	}
	ts.setActive(t, 1)
	ts.undoKey()
	if got := idsOfUIDs(ts.panes()[1].Indicators); !slices.Equal(got, []string{"r2"}) {
		t.Errorf("after ⌘Z chart 1 has %v", got)
	}
	if got := drawingIDs(ts.savedDrawings("X:B")); !slices.Contains(got, "g1") {
		t.Errorf("after ⌘Z the global list has %v", got)
	}
}

func TestATemplateKeepsItsUnknownKeys(t *testing.T) {
	ts, _ := tplShell(t)
	patch(t, ts, "indicatorTemplates", `{"t1":{"name":"Old","zz":{"k":1},"indicators":[{"uid":"a","id":"ema","params":{}}]}}`)
	ts.w.Frame()
	ts.saveIndicatorTemplate("Old", false, true)
	if raw := ts.tplsOf(t, "indicatorTemplates")["t1"]; string(raw["zz"]) != `{"k":1}` {
		t.Errorf("the replaced template lost its unknown key: %v", raw)
	}
}

// setActive makes chart i the active one, as a press on it does.
func (ts *testShell) setActive(t *testing.T, i int) {
	t.Helper()
	ts.activate(ts.slots[i])
	ts.w.Frame()
}

// Undo of Add this indicator to the entire layout takes away what it added and brings back nothing that another
// window removed meanwhile; redo doesn't either.
func TestUndoOfAddToLayoutLeavesARemovedIndicatorOut(t *testing.T) {
	ts := gridShell(t, addedToLayout)
	ts.addIndicatorToLayout("e1")
	id := ts.openID()
	ts.store.Update("other", func(st *state.State) {
		layouts.Edit(st, id, testStart, func(l *state.Layout) {
			l.Panes[1].Indicators = slices.DeleteFunc(l.Panes[1].Indicators, func(in state.Indicator) bool { return str0(in.UID) == "o1" })
		})
	})
	ts.w.Frame()
	ts.undoKey()
	if got := idsOf(ts.panes()[1].Indicators); len(got) != 0 {
		t.Errorf("after ⌘Z chart 1 has %v", got)
	}
	ts.redoKey()
	if got := idsOf(ts.panes()[1].Indicators); !slices.Equal(got, []string{"ema"}) {
		t.Errorf("after ⌘Y chart 1 has %v", got)
	}
}
