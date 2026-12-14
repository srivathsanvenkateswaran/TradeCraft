package shell

import (
	"encoding/json"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/state"
)

// resolving has Alpha open and Beta, each a chart of "ethusdt", which the data resolves to BINANCE:ETHUSDT.
const resolvingAB = `"layoutId":"A","layouts":{"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"ethusdt","tf":"1h"}],"opened":9},` +
	`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"ethusdt","tf":"4h"}],"opened":5}}}`

// A symbol that the data resolves to another id is written resolved, into the saved copy, without a draft and
// without a new "updated": launching, or opening a layout, is no change of the user's.
func TestResolvingASymbolMakesNoDraft(t *testing.T) {
	for _, autosave := range []bool{false, true} {
		js := `{` + resolvingAB
		if !autosave {
			js = `{"settings":{"autosave":false},` + resolvingAB
		}
		ts, _ := bookShellWith(t, js, func(f *fakeData, _ *Config) { f.symbolAs = "BINANCE:ETHUSDT" })
		ts.w.Frame()
		check := func(id, when string) {
			t.Helper()
			l, _ := ts.layoutOf(id)
			if l.Draft != nil || ts.unsaved() || l.Updated != nil || *l.Panes[0].Symbol != "BINANCE:ETHUSDT" {
				t.Errorf("autosave %v, %s: %s is %s; unsaved %v", autosave, when, id, ts.layoutJSON(t, id), ts.unsaved())
			}
		}
		check("A", "after the launch")
		ts.openLayout("B")
		waitForAll(t, ts)
		check("B", "after opening B")
	}
}

// A draft that has the symbol as it was asked for gets the resolved id too, and stays a draft.
func TestResolvingWritesTheDraftToo(t *testing.T) {
	ts, _ := bookShellWith(t, `{"settings":{"autosave":false},"layoutId":"A","layouts":{"A":{"name":"Alpha","layout":"s",`+
		`"panes":[{"symbol":"ethusdt","tf":"1h"}],"draft":{"layout":"s","panes":[{"symbol":"ethusdt","tf":"4h"}]}}}}`,
		func(f *fakeData, _ *Config) { f.symbolAs = "BINANCE:ETHUSDT" })
	ts.w.Frame()
	a, _ := ts.layoutOf("A")
	if a.Draft == nil || *a.Draft.Panes[0].Symbol != "BINANCE:ETHUSDT" || *a.Panes[0].Symbol != "BINANCE:ETHUSDT" || *a.Draft.Panes[0].TF != "4h" {
		t.Errorf("A is %s", ts.layoutJSON(t, "A"))
	}
}

// listsJSON is the three lists of BTCUSDT's drawings as layout A and the state keep them, as JSON.
func (ts *testShell) listsJSON(t *testing.T) (own, inLayout, global string) {
	t.Helper()
	var m struct {
		Drawings map[string]json.RawMessage
		Layouts  map[string]struct {
			Panes    []struct{ Drawings json.RawMessage }
			Drawings map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal(ts.store.Raw(), &m); err != nil {
		t.Fatal(err)
	}
	a := m.Layouts["A"]
	return string(a.Panes[0].Drawings), string(a.Drawings["BINANCE:BTCUSDT"]), string(m.Drawings["BINANCE:BTCUSDT"])
}

// Drawings without an id, an element that isn't a drawing at all, and an id that two lists have stay in the
// list they came from when another drawing is added.
func TestAnUnrelatedEditKeepsEveryListsElements(t *testing.T) {
	const own = `[{"type":"hline","symbol":"BINANCE:BTCUSDT","points":[{"time":1,"price":7}]},null]`
	const inLayout = `[{"type":"hline","points":[{"time":1,"price":2}]},7,{"id":"d1","type":"hline","points":[{"time":1,"price":2}]}]`
	const global = `[{"id":"d1","type":"hline","points":[{"time":1,"price":3}]},"odd"]`
	ts, _ := bookShell(t, `{"layoutId":"A","drawings":{"BINANCE:BTCUSDT":`+global+`},"layouts":{"A":{"name":"Alpha","layout":"s",`+
		`"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","drawings":`+own+`}],"drawings":{"BINANCE:BTCUSDT":`+inLayout+`},"opened":9}}}`)
	o0, l0, g0 := ts.listsJSON(t)
	ts.drawOn(t, 0, "n1")
	o, l, g := ts.listsJSON(t)
	if same, _ := state.SameJSON([]byte(o), []byte(o0)); !same {
		t.Errorf("the chart's own list was\n%s\nand is\n%s", o0, o)
	}
	if same, _ := state.SameJSON([]byte(l), []byte(l0)); !same {
		t.Errorf("the layout's list was\n%s\nand is\n%s", l0, l)
	}
	if !strings.HasPrefix(g, strings.TrimSuffix(g0, "]")) || !strings.Contains(g, `"n1"`) {
		t.Errorf("the global list was\n%s\nand is\n%s", g0, g)
	}
}

// The leaving question is about the layout it was asked for: when the window is on another one by the time
// it is answered, it closes and nothing is saved or discarded.
func TestTheQuestionIsAboutItsOwnLayout(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"autosave":false},"layoutId":"A","layouts":{`+
		`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"opened":9},`+
		`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"B:ONE","tf":"1h"}],"opened":5},`+
		`"C":{"name":"Gamma","layout":"s","panes":[{"symbol":"C:ONE","tf":"1h"}],"draft":{"layout":"s","panes":[{"symbol":"C:TWO","tf":"1h"}]},"opened":7}}}`)
	ts.setTf("4h")
	ts.beforeLeaving(func() { ts.openLayout("B") })
	ts.w.Frame()
	ts.store.Update("other", func(st *state.State) { st.Layouts.Delete("A") })
	ts.w.Frame()
	if ts.layoutID != "C" {
		t.Fatalf("after A went the window is on %q", ts.layoutID)
	}
	if ts.book.question.dialog.IsOpen(&ts.host) {
		t.Error("the question about A is still open")
	}
	if c, _ := ts.layoutOf("C"); c.Draft == nil || ts.layoutID != "C" {
		t.Errorf("C's draft went, or the window left C for %q", ts.layoutID)
	}
}

// Leaving a state without layouts for a new layout drops the undo stack and the maximized chart, as any switch.
func TestLeavingTheUnnamedChartsForANewLayoutDropsUndo(t *testing.T) {
	for _, leave := range []func(*testShell){
		func(ts *testShell) { ts.newLayout("x") },
		func(ts *testShell) { ts.copyLayout() },
	} {
		ts, _ := bookShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`)
		// A global drawing makes no layout: the window is still on the state's charts, which have none.
		ts.drawOn(t, 0, "n1")
		ts.w.Press(key.NameReturn, key.ModAlt)
		ts.w.Frame()
		if ts.undos.Len() == 0 || ts.maximized == nil || ts.layoutID != "" {
			t.Fatalf("before: %d entries, maximized %v, bound to %q", ts.undos.Len(), ts.maximized != nil, ts.layoutID)
		}
		leave(ts)
		ts.w.Frame()
		if ts.undos.Len() != 0 || ts.maximized != nil {
			t.Errorf("after leaving: %d entries, maximized %v", ts.undos.Len(), ts.maximized != nil)
		}
	}
}

// An edit made while this window's layout was just deleted elsewhere is dropped, and says so.
func TestAnEditOfALayoutDeletedElsewhereSaysSo(t *testing.T) {
	ts, _ := bookShell(t, twoLayouts)
	ts.store.Update("other", func(st *state.State) {
		st.Layouts.Delete("A")
		b := "B"
		st.LayoutID = &b
	})
	ts.setTf("4h")
	ts.w.Frame()
	found := false
	for _, x := range ts.w.Texts() {
		found = found || strings.Contains(x.Text, "deleted in another window")
	}
	if !found {
		t.Error("no toast says the change wasn't saved")
	}
	if b, _ := ts.layoutOf("B"); *b.Panes[0].TF != "1h" {
		t.Errorf("the edit went to B: %s", ts.layoutJSON(t, "B"))
	}
}

// Heights that name an indicator without a pane, or a list of the wrong length, don't hold back the others
// once the indicators have run.
func TestHeightsDontWaitForAPaneThatNeverComes(t *testing.T) {
	ts := gridShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{}},`+
		`{"uid":"r1","id":"rsi","params":{}}],"heights":{"":1,"e1":0.3,"r1":0.9}}]}`)
	waitFor(t, ts, "the heights", func() bool { ts.w.Frame(); return near(shares(ts)["r1"], 0.9) })
	if ts.heights.due {
		t.Error("the heights still wait")
	}
	ts = gridShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}}],"heights":[1,0.8,0.4]}]}`)
	waitFor(t, ts, "the wait to end", func() bool { ts.w.Frame(); return !ts.heights.due })
}

// Save in the question, on an Unnamed layout, asks for its name first, as a first save does; the layout is
// left once it is named.
func TestTheQuestionsSaveNamesAnUnnamedLayout(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"autosave":false},"panes":[{"symbol":"A:ONE","tf":"1h"}]}`)
	ts.setTf("4h") // the Unnamed layout, with a draft
	unnamed := ts.layoutID
	ts.beforeLeaving(func() { ts.newLayout("Fresh") })
	ts.answer(t, "Save")
	if !ts.book.name.dialog.IsOpen(&ts.host) || ts.layoutID != unnamed {
		t.Fatalf("Save asked no name (open %v), the window is on %q", ts.book.name.dialog.IsOpen(&ts.host), ts.layoutID)
	}
	ts.w.Type("Mine")
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	l, _ := ts.layoutOf(unnamed)
	if l.Name == nil || *l.Name != "Mine" || l.Draft != nil || *l.Panes[0].TF != "4h" {
		t.Errorf("the Unnamed layout is %s", ts.layoutJSON(t, unnamed))
	}
	if o := ts.shownLayout(); o.Name != "Fresh" {
		t.Errorf("the window shows %q", o.Name)
	}
}

// Sync in layout writes the panes of the layout the window is bound to: on a window of B while A is open, a
// symbol picked with symbol sync on goes to B's charts and leaves A as it was; and B deleted meanwhile in
// another window, the write is dropped and says so.
func TestSyncWritesGoToTheBoundLayout(t *testing.T) {
	const ab = `{"layoutId":"A","layouts":{"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"opened":9},` +
		`"B":{"name":"Beta","layout":"2h","sync":{"symbol":true},"panes":[{"symbol":"B:ONE","tf":"1h"},{"symbol":"B:TWO","tf":"1h"}],"opened":5}}}`
	ts, n := bookShellWith(t, ab, func(_ *fakeData, c *Config) { c.LayoutID = "B" })
	a := ts.layoutJSON(t, "A")
	ts.setSymbol("X:NEW")
	b, _ := ts.layoutOf("B")
	if n.Load() != 1 || *b.Panes[0].Symbol != "X:NEW" || *b.Panes[1].Symbol != "X:NEW" || ts.layoutJSON(t, "A") != a || ts.openID() != "A" {
		t.Errorf("after %d updates B is %s and A %s, layoutId %q", n.Load(), ts.layoutJSON(t, "B"), ts.layoutJSON(t, "A"), ts.openID())
	}
	ts.store.Update("other", func(st *state.State) { st.Layouts.Delete("B") })
	ts.setSymbol("X:LATE")
	ts.w.Frame()
	found := false
	for _, x := range ts.w.Texts() {
		found = found || strings.Contains(x.Text, "deleted in another window")
	}
	if !found || ts.layoutJSON(t, "A") != a {
		t.Errorf("a sync write to the deleted B: toast %v, A %s", found, ts.layoutJSON(t, "A"))
	}
}

// The name dialog that the leaving question's Save opened is about its layout: when the window leaves that
// layout first, the dialog closes and can't name the other one.
func TestTheQuestionsNameDialogIsAboutItsLayout(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"autosave":false},"layoutId":"U","layouts":{`+
		`"U":{"layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"opened":9},`+
		`"B":{"layout":"s","panes":[{"symbol":"B:ONE","tf":"1h"}],"opened":5}}}`)
	ts.setTf("4h")
	ts.beforeLeaving(func() { ts.newLayout("Fresh") })
	ts.answer(t, "Save")
	if !ts.book.name.dialog.IsOpen(&ts.host) {
		t.Fatal("Save asked no name")
	}
	ts.store.Update("other", func(st *state.State) { st.Layouts.Delete("U") })
	ts.w.Frame()
	if ts.layoutID != "B" || ts.book.name.dialog.IsOpen(&ts.host) || ts.book.name.then != nil {
		t.Errorf("on %q the name dialog is open %v, its leaving kept %v", ts.layoutID, ts.book.name.dialog.IsOpen(&ts.host), ts.book.name.then != nil)
	}
}

// Every write of the layout's grid, sync switches, splitters and active chart says so when the layout was
// deleted elsewhere a moment before.
func TestLayoutWritesOfADeletedLayoutSaySo(t *testing.T) {
	for name, write := range map[string]func(ts *testShell){
		"grid":     func(ts *testShell) { ts.setGrid("4") },
		"sync":     func(ts *testShell) { ts.setSyncFlag("symbol", true) },
		"splits":   func(ts *testShell) { ts.writeSplits([]float64{2, 1}) },
		"reset":    func(ts *testShell) { ts.resetSplits() },
		"activate": func(ts *testShell) { ts.activate(ts.slots[1]) },
	} {
		ts, _ := bookShell(t, `{"layoutId":"A","layouts":{"A":{"name":"Alpha","layout":"2h","splits":[1,1],"panes":[{"symbol":"A:ONE","tf":"1h"},{"symbol":"A:TWO","tf":"1h"}],"opened":9},`+
			`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"B:ONE","tf":"1h"}],"opened":5}}}`)
		ts.store.Update("other", func(st *state.State) {
			st.Layouts.Delete("A")
			b := "B"
			st.LayoutID = &b
		})
		write(ts)
		ts.w.Frame()
		found := false
		for _, x := range ts.w.Texts() {
			found = found || strings.Contains(x.Text, "deleted in another window")
		}
		if !found {
			t.Errorf("%s: no toast", name)
		}
	}
}
