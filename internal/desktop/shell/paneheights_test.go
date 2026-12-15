package shell

import (
	"maps"
	"math"
	"testing"

	"tradecraft/internal/state"
)

// rsiPair is a chart with two RSIs, each in its own pane, and heights when it is not "".
func rsiPair(heights string) string {
	h := ""
	if heights != "" {
		h = `,"heights":` + heights
	}
	return `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}},` +
		`{"uid":"r2","id":"rsi","params":{}}]` + h + `}]}`
}

// shares is the chart's shares by owner.
func shares(ts *testShell) map[string]float64 {
	out := map[string]float64{}
	w, own := ts.chart.PaneWeights(), ts.chart.PaneOwners()
	for i, o := range own {
		out[o] = w[i]
	}
	return out
}

// near is whether two shares are the same to 1e-9.
func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// savedHeights is the heights of the first pane of the shell's layout.
func (ts *testShell) savedHeights() *state.PaneHeights {
	var h *state.PaneHeights
	ts.store.View(func(st *state.State) {
		if p := paneIn(st, ts.layoutID, 0); p != nil && p.Heights != nil {
			c := state.ClonePane(*p)
			h = c.Heights
		}
	})
	return h
}

// heightsOf is a heights object as a map.
func heightsOf(h *state.PaneHeights) map[string]float64 {
	if h == nil || h.ByOwner == nil {
		return nil
	}
	out := map[string]float64{}
	for _, k := range h.ByOwner.Keys() {
		out[k], _ = h.ByOwner.Get(k)
	}
	return out
}

// panesShell is a shell on stateJSON once its studies have run and its panes are there.
func panesShell(t *testing.T, stateJSON string, panes int) *testShell {
	t.Helper()
	ts := gridShell(t, stateJSON)
	waitFor(t, ts, "the panes", func() bool {
		ts.w.Frame()
		return len(ts.chart.PaneOwners()) == panes && !ts.heights.due
	})
	return ts
}

func TestAPaneDragWritesHeightsByOwner(t *testing.T) {
	ts := panesShell(t, rsiPair(""), 3)
	ts.dragPaneLine(t, 0)
	got := heightsOf(ts.savedHeights())
	if len(got) != 3 || !maps.Equal(got, shares(ts)) {
		t.Errorf("the layout has %v; the chart %v", got, shares(ts))
	}
}

func TestHeightsAreReadOnOpenByOwner(t *testing.T) {
	ts := panesShell(t, rsiPair(`{"r2":0.2,"":1.5,"r1":0.9}`), 3)
	if got := shares(ts); !near(got[""], 1.5) || !near(got["r1"], 0.9) || !near(got["r2"], 0.2) {
		t.Errorf("the chart has %v", got)
	}
}

func TestAddingAnIndicatorKeepsTheOthersHeights(t *testing.T) {
	ts := panesShell(t, rsiPair(`{"":1,"r1":0.9,"r2":0.2}`), 3)
	before := heightsOf(ts.savedHeights())
	uid := ts.addIndicator("rsi")
	waitFor(t, ts, "the new pane", func() bool { ts.w.Frame(); return len(ts.chart.PaneOwners()) == 4 })
	got := shares(ts)
	if !near(got["r1"], 0.9) || !near(got["r2"], 0.2) || !near(got[uid], 0.5) {
		t.Errorf("after adding a pane the chart has %v", got)
	}
	if !maps.Equal(heightsOf(ts.savedHeights()), before) {
		t.Errorf("adding a pane wrote heights %v", heightsOf(ts.savedHeights()))
	}
}

func TestRemovingAnIndicatorKeepsTheOthersHeights(t *testing.T) {
	ts := panesShell(t, rsiPair(`{"":1,"r1":0.9,"r2":0.2}`), 3)
	ts.removeIndicator("r1")
	waitFor(t, ts, "the pane to go", func() bool { ts.w.Frame(); return len(ts.chart.PaneOwners()) == 2 })
	if got := shares(ts); !near(got["r2"], 0.2) || !near(got[""], 1) {
		t.Errorf("after removing r1 the chart has %v", got)
	}
}

func TestHeightsSurviveASymbolChange(t *testing.T) {
	ts := panesShell(t, rsiPair(`{"":1,"r1":0.9,"r2":0.2}`), 3)
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForAll(t, ts)
	waitForStudies(t, ts)
	if got := shares(ts); !near(got["r1"], 0.9) || !near(got["r2"], 0.2) {
		t.Errorf("on another symbol the chart has %v", got)
	}
}

func TestHeightsSurviveHidingAndShowing(t *testing.T) {
	ts := panesShell(t, rsiPair(`{"":1,"r1":0.9,"r2":0.2}`), 3)
	ts.toggleIndicator("r1")
	waitForStudies(t, ts)
	ts.toggleIndicator("r1")
	waitFor(t, ts, "the pane to come back", func() bool { ts.w.Frame(); return len(ts.chart.PaneOwners()) == 3 })
	if got := shares(ts); !near(got["r1"], 0.9) || !near(got["r2"], 0.2) {
		t.Errorf("after hiding and showing r1 the chart has %v", got)
	}
}

func TestUndoOfAPaneDragWritesTheHeightsBack(t *testing.T) {
	ts := panesShell(t, rsiPair(`{"":1,"r1":0.9,"r2":0.2}`), 3)
	before := heightsOf(ts.savedHeights())
	ts.dragPaneLine(t, 0)
	dragged := heightsOf(ts.savedHeights())
	if maps.Equal(dragged, before) {
		t.Fatalf("the drag wrote nothing: %v", dragged)
	}
	ts.undo()
	ts.w.Frame()
	if got := heightsOf(ts.savedHeights()); !maps.Equal(got, before) {
		t.Errorf("after ⌘Z the layout has %v, before %v", got, before)
	}
	ts.redo()
	ts.w.Frame()
	if got := heightsOf(ts.savedHeights()); !maps.Equal(got, dragged) {
		t.Errorf("after ⌘Y the layout has %v, dragged %v", got, dragged)
	}
}

func TestAPositionalHeightsListIsTranslatedByOwner(t *testing.T) {
	ts := panesShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}}],"heights":[1,0.8]}]}`, 2)
	if got := shares(ts); !near(got["r1"], 0.8) || !near(got[""], 1) {
		t.Fatalf("the chart has %v", got)
	}
	ts.dragPaneLine(t, 0)
	if h := ts.savedHeights(); h == nil || h.ByOwner == nil || h.List != nil || len(heightsOf(h)) != 2 {
		t.Errorf("after a drag the layout has %+v", h)
	}
}

func TestTheBrowsersPanesKeepTheirHeights(t *testing.T) {
	ts := panesShell(t, rsiPair(`{"":1,"r1":0.9,"r2":0.2}`), 3)
	ts.setTf("4h") // the first edit makes the layout, which the browser's PATCH goes to
	waitForAll(t, ts)
	waitForStudies(t, ts)
	before := shares(ts)
	patch(t, ts, "panes", `[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}},`+
		`{"uid":"r2","id":"rsi","params":{}}],"heights":{"":1,"r1":0.9,"r2":0.2}}]`)
	waitForAll(t, ts)
	waitForStudies(t, ts)
	if got := shares(ts); !maps.Equal(got, before) {
		t.Errorf("after the browser's PATCH the chart has %v, before %v", got, before)
	}
}

func TestACopiedLayoutKeepsHeightsAndPaneDrawings(t *testing.T) {
	ts := panesShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}}],`+
		`"heights":{"":1,"r1":0.7},"drawings":[{"id":"d1","type":"hline","pane":"r1","points":[{"price":50}]}]}]}`, 2)
	ts.saveLayoutAs("Daily")
	daily := ts.layoutID
	ts.copyLayout()
	waitForAll(t, ts)
	if ts.layoutID == daily {
		t.Fatal("the copy wasn't opened")
	}
	l, _ := ts.layoutOf(ts.layoutID)
	p := l.Panes[0]
	if got := heightsOf(p.Heights); !near(got["r1"], 0.7) || *p.Indicators[0].UID != "r1" || len(p.Drawings) != 1 || *p.Drawings[0].Pane != "r1" {
		t.Errorf("the copy is %s", ts.layoutJSON(t, ts.layoutID))
	}
	waitFor(t, ts, "the copy's panes", func() bool { ts.w.Frame(); return near(shares(ts)["r1"], 0.7) })
}
