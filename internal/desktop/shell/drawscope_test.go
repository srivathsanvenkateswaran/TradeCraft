package shell

import (
	"image"
	"slices"
	"testing"

	"tradecraft/internal/state"
)

// hline is a horizontal line called id, in the pane of the indicator pane when it isn't "".
func hline(t *testing.T, id, pane string) state.Drawing {
	t.Helper()
	p := ""
	if pane != "" {
		p = `,"pane":"` + pane + `"`
	}
	st, err := state.Parse([]byte(`{"drawings":{"x":[{"id":"` + id + `","type":"hline","points":[{"time":1,"price":50}]` + p + `}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	ds, _ := st.Drawings.Get("x")
	return ds[0]
}

// shownIDs is the ids of the drawings that slot i shows.
func (ts *testShell) shownIDs(i int) (out []string) {
	for _, d := range ts.slots[i].shown.Drawings {
		out = append(out, *d.ID)
	}
	return out
}

// drawOn adds a horizontal line called id to the chart of slot i, as the chart's drawing event does.
func (ts *testShell) drawOn(t *testing.T, i int, id string) {
	t.Helper()
	d := hline(t, id, "")
	ts.within(ts.slots[i], func() {
		ts.editDrawings("create horizontal line", func(list []state.Drawing) []state.Drawing { return append(list, d) })
	})
	ts.w.Frame()
}

// scopeOfIn is where the drawing id of slot i's chart is kept, and whether it is there.
func (ts *testShell) scopeOfIn(i int, id string) (sc drawScope, ok bool) {
	ts.store.View(func(st *state.State) {
		_, scopes, _ := ts.readDrawings(st, ts.slots[i].shown.Pane, ts.slots[i].shown.Symbol)
		sc, ok = scopes[id]
	})
	return sc, ok
}

// threeScopes has layout A of two charts of BTCUSDT, with a drawing of the first chart's own, one of the
// layout's and one global; and layout B of one chart of BTCUSDT.
const threeScopes = `{"layoutId":"A","drawings":{"BINANCE:BTCUSDT":[{"id":"g1","type":"hline","points":[{"time":1,"price":3}]}]},"layouts":{` +
	`"A":{"name":"Alpha","layout":"2h","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","drawings":[{"id":"c1","type":"hline","symbol":"BINANCE:BTCUSDT","points":[{"time":1,"price":1}]}]},` +
	`{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],` +
	`"drawings":{"BINANCE:BTCUSDT":[{"id":"l1","type":"hline","points":[{"time":1,"price":2}]}]},"opened":9},` +
	`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"opened":5}}}`

func TestAChartShowsItsLayoutsAndGlobalDrawings(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	if got := ts.shownIDs(0); !slices.Equal(got, []string{"c1", "l1", "g1"}) {
		t.Errorf("the first chart shows %v", got)
	}
	if got := ts.shownIDs(1); !slices.Equal(got, []string{"l1", "g1"}) {
		t.Errorf("the second chart shows %v", got)
	}
	b := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.LayoutID = "B" })
	t.Cleanup(b.Close)
	waitForAll(t, b)
	if got := b.shownIDs(0); !slices.Equal(got, []string{"g1"}) {
		t.Errorf("layout B shows %v", got)
	}
}

func TestAnOffDrawingIsOnOneChart(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"drawingsSync":"off"},`+threeScopes[1:])
	ts.drawOn(t, 0, "n1")
	if !slices.Contains(ts.shownIDs(0), "n1") || slices.Contains(ts.shownIDs(1), "n1") {
		t.Errorf("the charts show %v and %v", ts.shownIDs(0), ts.shownIDs(1))
	}
	if sc, _ := ts.scopeOfIn(0, "n1"); sc != scopeChart {
		t.Errorf("it is kept in %d", sc)
	}
	// Another symbol on the chart doesn't show it.
	ts.within(ts.slots[0], func() { ts.setSymbol("BINANCE:ETHUSDT") })
	waitForAll(t, ts)
	if slices.Contains(ts.shownIDs(0), "n1") {
		t.Errorf("ETHUSDT shows %v", ts.shownIDs(0))
	}
}

func TestAnInLayoutDrawingIsntInAnotherLayout(t *testing.T) {
	ts, _ := bookShell(t, `{"settings":{"drawingsSync":"layout"},`+threeScopes[1:])
	ts.drawOn(t, 0, "n1")
	if !slices.Contains(ts.shownIDs(1), "n1") {
		t.Errorf("the layout's other chart shows %v", ts.shownIDs(1))
	}
	b := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.LayoutID = "B" })
	t.Cleanup(b.Close)
	waitForAll(t, b)
	if slices.Contains(b.shownIDs(0), "n1") {
		t.Errorf("layout B shows %v", b.shownIDs(0))
	}
}

func TestAGlobalDrawingIsInEveryLayout(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	ts.drawOn(t, 0, "n1")
	b := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.LayoutID = "B" })
	t.Cleanup(b.Close)
	waitForAll(t, b)
	if !slices.Contains(b.shownIDs(0), "n1") || !slices.Contains(ts.shownIDs(1), "n1") {
		t.Errorf("layout B shows %v, A's second chart %v", b.shownIDs(0), ts.shownIDs(1))
	}
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Contains(got, "n1") {
		t.Errorf("the global list is %v", got)
	}
}

func TestTheGlobeSetsTheModeForNewDrawings(t *testing.T) {
	ts, n := bookShell(t, threeScopes)
	ts.pickRow(t, "sync", "Sync in layout")
	var mode *string
	ts.store.View(func(st *state.State) { mode = st.Settings.DrawingsSync })
	if n.Load() != 1 || mode == nil || *mode != syncLayout {
		t.Errorf("after %d updates settings.drawingsSync is %v", n.Load(), mode)
	}
	ts.drawOn(t, 0, "n1")
	if sc, _ := ts.scopeOfIn(0, "n1"); sc != scopeLayout {
		t.Errorf("a new drawing is kept in %d", sc)
	}
}

func TestSyncGloballyMovesTheDrawing(t *testing.T) {
	ts, n := bookShell(t, threeScopes)
	ts.setDrawingScope(ts.slots[0], "l1", scopeGlobal)
	if n.Load() != 1 {
		t.Errorf("the move made %d updates", n.Load())
	}
	l, _ := ts.layoutOf("A")
	if ds, _ := l.Drawings.Get("BINANCE:BTCUSDT"); len(ds) != 0 {
		t.Errorf("the layout still has %v", drawingIDs(ds))
	}
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"g1", "l1"}) {
		t.Errorf("the global list is %v", got)
	}
	// And the chart's own.
	ts.setDrawingScope(ts.slots[0], "c1", scopeGlobal)
	if sc, _ := ts.scopeOfIn(0, "c1"); sc != scopeGlobal {
		t.Errorf("c1 is kept in %d", sc)
	}
}

func TestAnEditWritesOnlyItsList(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	global := ts.savedJSON("BINANCE:BTCUSDT")
	ts.editDrawings("lock", func(list []state.Drawing) []state.Drawing {
		i := indexOf(list, "l1")
		locked := true
		list[i].Locked = &locked
		return list
	})
	if ts.savedJSON("BINANCE:BTCUSDT") != global {
		t.Errorf("an edit of the layout's drawing wrote the global list: %s", ts.savedJSON("BINANCE:BTCUSDT"))
	}
	l, _ := ts.layoutOf("A")
	if ds, _ := l.Drawings.Get("BINANCE:BTCUSDT"); len(ds) != 1 || ds[0].Locked == nil || !*ds[0].Locked {
		t.Errorf("the layout's list is %s", ts.layoutJSON(t, "A"))
	}
}

func TestUndoOfAMoveBetweenScopes(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	ts.setDrawingScope(ts.slots[0], "l1", scopeChart)
	if sc, _ := ts.scopeOfIn(0, "l1"); sc != scopeChart || slices.Contains(ts.shownIDs(1), "l1") {
		t.Fatalf("after the move l1 is in %d; the second chart shows %v", sc, ts.shownIDs(1))
	}
	ts.undo()
	ts.w.Frame()
	if sc, _ := ts.scopeOfIn(0, "l1"); sc != scopeLayout {
		t.Errorf("after ⌘Z l1 is in %d", sc)
	}
	ts.redo()
	ts.w.Frame()
	if sc, _ := ts.scopeOfIn(0, "l1"); sc != scopeChart {
		t.Errorf("after ⌘Y l1 is in %d", sc)
	}
	// Undo of a removal puts a drawing back in its own list.
	ts.removeDrawing("l1")
	ts.undo()
	ts.w.Frame()
	if sc, ok := ts.scopeOfIn(0, "l1"); !ok || sc != scopeChart {
		t.Errorf("after the removal's undo l1 is in %d (%v)", sc, ok)
	}
}

func TestTheBrowsersDrawingsAreGlobal(t *testing.T) {
	ts := gridShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"4h"}],`+
		`"drawings":{"BINANCE:BTCUSDT":[{"id":"b1","type":"hline","points":[{"time":1,"price":3}]}]}}`)
	if !slices.Equal(ts.shownIDs(0), []string{"b1"}) || !slices.Equal(ts.shownIDs(1), []string{"b1"}) {
		t.Errorf("the charts show %v and %v", ts.shownIDs(0), ts.shownIDs(1))
	}
}

func TestAMoveBetweenScopesKeepsThePane(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	d := hline(t, "p1", "r1")
	ts.editDrawings("create", func(list []state.Drawing) []state.Drawing { return append(list, d) })
	for _, to := range []drawScope{scopeLayout, scopeChart, scopeGlobal} {
		ts.setDrawingScope(ts.slots[0], "p1", to)
		var got *string
		ts.store.View(func(st *state.State) {
			list, _, _ := ts.readDrawings(st, 0, "BINANCE:BTCUSDT")
			if i := indexOf(list, "p1"); i >= 0 {
				got = list[i].Pane
			}
		})
		if got == nil || *got != "r1" {
			t.Errorf("in %d the drawing's pane is %v", to, got)
		}
	}
}

func TestRemovingAnIndicatorRemovesItsPaneDrawingsInEveryScope(t *testing.T) {
	ts, _ := bookShell(t, `{"layoutId":"A","drawings":{"BINANCE:BTCUSDT":[{"id":"g1","type":"hline","pane":"r1","points":[{"time":1,"price":3}]}]},"layouts":{`+
		`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}}],`+
		`"drawings":[{"id":"c1","type":"hline","pane":"r1","symbol":"BINANCE:BTCUSDT","points":[{"time":1,"price":1}]}]}],`+
		`"drawings":{"BINANCE:BTCUSDT":[{"id":"l1","type":"hline","pane":"r1","points":[{"time":1,"price":2}]}]}}}}`)
	n := countUpdates(t, ts)
	entries := ts.undos.Len()
	ts.removeIndicator("r1")
	ts.w.Frame()
	if n.Load() != 1 || ts.undos.Len() != entries+1 || len(ts.shownIDs(0)) != 0 {
		t.Fatalf("after %d updates and %d entries the chart shows %v", n.Load(), ts.undos.Len()-entries, ts.shownIDs(0))
	}
	ts.undo()
	ts.w.Frame()
	for id, want := range map[string]drawScope{"c1": scopeChart, "l1": scopeLayout, "g1": scopeGlobal} {
		if sc, ok := ts.scopeOfIn(0, id); !ok || sc != want {
			t.Errorf("after ⌘Z %s is in %d (%v), want %d", id, sc, ok, want)
		}
	}
}

// A drawing moved out of the global list into a layout that another window has just deleted stays where it was:
// nothing is written, the window says so and there is nothing to undo.
func TestMovingADrawingIntoADeletedLayoutKeepsIt(t *testing.T) {
	for name, to := range map[string]drawScope{"in layout": scopeLayout, "off": scopeChart} {
		t.Run(name, func(t *testing.T) {
			ts, _ := bookShell(t, threeScopes)
			ts.store.Update("other", func(st *state.State) { st.Layouts.Delete("A") })
			before := string(ts.store.Raw())
			ts.setDrawingScope(ts.cur(), "g1", to)
			if after := string(ts.store.Raw()); after != before {
				t.Errorf("the state was\n%s\nand is\n%s", before, after)
			}
			if n := ts.undos.Len(); n != 0 {
				t.Errorf("%d undo entries for a move that wasn't made", n)
			}
			ts.w.Frame()
			if !ts.saw("deleted in another window") {
				t.Error("no message says the change wasn't saved")
			}
			if got := ts.shownIDs(0); !slices.Equal(got, []string{"g1"}) {
				t.Errorf("the layout opened instead shows %v", got)
			}
		})
	}
}

// The same when the layout was the last one, and the state has none left.
func TestMovingADrawingWithNoLayoutLeftKeepsIt(t *testing.T) {
	ts, _ := bookShell(t, threeScopes)
	ts.store.Update("other", func(st *state.State) { st.Layouts, st.LayoutID = nil, nil })
	before := string(ts.store.Raw())
	ts.setDrawingScope(ts.cur(), "g1", scopeLayout)
	if after := string(ts.store.Raw()); after != before {
		t.Errorf("the state was\n%s\nand is\n%s", before, after)
	}
}

// ⌘Z takes back a drawing that was just made with "Don't sync" on, and ⌘Y brings it back to the same chart,
// however it was made: the chart's own list writes the symbol beside what was drawn.
func TestUndoTakesBackADrawingThatIsntSynced(t *testing.T) {
	place := func(ts *testShell) {
		ts.armTool("trend")
		ts.w.Click(ts.inChart(0.3, 0.6))
		ts.w.Click(ts.inChart(0.3, 0.3))
		ts.w.Frame()
	}
	for name, c := range map[string]struct {
		make  func(ts *testShell)
		steps int
	}{
		"drawn": {place, 1},
		"in its tool's last style": {func(ts *testShell) {
			ts.prefs.change(func(p *Prefs) bool {
				p.Draw.Styles = map[string]ToolStyle{"trend": {Color: new("#ff0000"), Style: state.Style{Width: new(4.0)}}}
				return true
			})
			place(ts)
		}, 1},
		"a text": {func(ts *testShell) {
			ts.armTool("text")
			ts.w.Click(ts.inChart(0.2, 0.5))
			ts.w.Frame()
			ts.w.Type("hello")
			ts.w.Click(ts.inChart(0.1, 0.9))
			ts.w.Frame()
		}, 2}, // "create text" and "change text text"
	} {
		t.Run(name, func(t *testing.T) {
			ts, _ := bookShell(t, `{"settings":{"drawingsSync":"off"},`+threeScopes[1:])
			before := ts.shownIDs(0)
			own := func() string {
				var js string
				ts.store.View(func(st *state.State) {
					_, js = copyList(ts.scopeLists(st, ts.slots[0].shown.Pane, "BINANCE:BTCUSDT")[scopeChart])
				})
				return js
			}
			was := own()
			c.make(ts)
			made, saved := ts.shownIDs(0), own()
			if len(made) != len(before)+1 || saved == was {
				t.Fatalf("the chart shows %v, it had %v", made, before)
			}
			for range c.steps {
				ts.undoKey()
			}
			if got := ts.shownIDs(0); !slices.Equal(got, before) || own() != was {
				t.Errorf("after ⌘Z the chart shows %v, want %v", got, before)
			}
			for range c.steps {
				ts.redoKey()
			}
			if got := ts.shownIDs(0); !slices.Equal(got, made) || own() != saved {
				t.Errorf("after ⌘Y the chart shows %v, want %v; its own list is %s, was %s", got, made, own(), saved)
			}
			if len(ts.shownIDs(1)) != 2 {
				t.Errorf("the other chart shows %v", ts.shownIDs(1))
			}
		})
	}
}
