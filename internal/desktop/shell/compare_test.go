package shell

import (
	"slices"
	"testing"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/state"
)

const oneChart = `{"panes":[{"symbol":"X:A","tf":"1h"}]}`

// paneNow is the open layout's pane k as the store has it.
func (ts *testShell) paneNow(k int) state.Pane {
	o := ts.openLayoutNow()
	return o.Panes[k]
}

func optOf(t *testing.T, p state.Pane, sym string) state.CompareOpt {
	t.Helper()
	if p.CompareOpts == nil {
		return state.CompareOpt{}
	}
	o, _ := p.CompareOpts.Get(sym)
	return o
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// A click on a row adds the symbol on Same % scale in one update: it is in compare, and compareOpts has
// its colour and nothing else.
func TestARowClickAddsOnTheSamePercentScale(t *testing.T) {
	ts := gridShell(t, oneChart)
	n := ts.changes(t)
	ts.addCompare(ts.cur(), "X:B", chart.ComparePercent)
	p := ts.paneNow(0)
	o := optOf(t, p, "X:B")
	if !slices.Equal(p.Compare, []string{"X:B"}) || str(o.Color) != "#3179f5" || o.Scale != nil || o.Width != nil || o.Hidden != nil {
		t.Errorf("compare %v, options %+v", p.Compare, o)
	}
	if *n != 1 {
		t.Errorf("%d updates", *n)
	}
}

func TestTheColourIsPickedAtTheAdd(t *testing.T) {
	ts := gridShell(t, oneChart)
	for _, sym := range []string{"X:B", "X:C", "X:D"} {
		ts.addCompare(ts.cur(), sym, chart.ComparePercent)
	}
	want := map[string]string{"X:B": "#3179f5", "X:C": "#00c853", "X:D": "#ff9800"}
	for sym, col := range want {
		if got := str(optOf(t, ts.paneNow(0), sym).Color); got != col {
			t.Errorf("%s is %s, want %s", sym, got, col)
		}
	}
	ts.removeCompare(ts.cur(), "X:C")
	p := ts.paneNow(0)
	if !slices.Equal(p.Compare, []string{"X:B", "X:D"}) || str(optOf(t, p, "X:D").Color) != "#ff9800" {
		t.Errorf("after removing the second: %v, the third's colour %s", p.Compare, str(optOf(t, p, "X:D").Color))
	}
	if _, ok := p.CompareOpts.Get("X:C"); ok {
		t.Error("the removed compare keeps its options")
	}
	ts.addCompare(ts.cur(), "X:E", chart.ComparePercent) // the third compare the chart has now: the loop's third
	if got := str(optOf(t, ts.paneNow(0), "X:E").Color); got != "#ff9800" {
		t.Errorf("a new one after a removal is %s", got)
	}
}

func TestANewPriceScaleWritesItsOption(t *testing.T) {
	ts := gridShell(t, oneChart)
	ts.addCompare(ts.cur(), "X:B", chart.ComparePrice)
	if got := str(optOf(t, ts.paneNow(0), "X:B").Scale); got != "price" {
		t.Errorf("scale %s", got)
	}
}

func TestANewPaneWritesItsOption(t *testing.T) {
	ts := gridShell(t, oneChart)
	ts.addCompare(ts.cur(), "X:B", chart.ComparePane)
	if got := str(optOf(t, ts.paneNow(0), "X:B").Scale); got != "pane" {
		t.Errorf("scale %s", got)
	}
}

func TestTheChartsOwnSymbolCantBeCompared(t *testing.T) {
	ts := gridShell(t, oneChart)
	n := ts.changes(t)
	ts.addCompare(ts.cur(), "X:A", chart.ComparePercent)
	if p := ts.paneNow(0); len(p.Compare) != 0 || *n != 0 {
		t.Errorf("compare %v after %d updates", p.Compare, *n)
	}
}

func TestTheSameSymbolTwiceIsOneCompare(t *testing.T) {
	ts := gridShell(t, oneChart)
	ts.addCompare(ts.cur(), "X:B", chart.ComparePercent)
	n := ts.changes(t)
	ts.addCompare(ts.cur(), "X:B", chart.ComparePane)
	p := ts.paneNow(0)
	if !slices.Equal(p.Compare, []string{"X:B"}) || *n != 0 || optOf(t, p, "X:B").Scale != nil {
		t.Errorf("compare %v, options %+v, %d updates", p.Compare, optOf(t, p, "X:B"), *n)
	}
}

// The first compare of a surface turns the symbol labels on, in the same update as the add and once: a later
// compare, or one after the user turned them off, leaves them alone (measurements 31.5).
func TestTheFirstCompareTurnsOnSymbolLabels(t *testing.T) {
	ts := gridShell(t, oneChart)
	labels := func() (bool, bool) {
		var on, set bool
		ts.store.View(func(st *state.State) {
			if st.Settings != nil && st.Settings.Look != nil && st.Settings.Look.SymbolLabels != nil {
				on, set = *st.Settings.Look.SymbolLabels, true
			}
		})
		return on, set
	}
	if _, set := labels(); set {
		t.Fatal("labels are set before any compare")
	}
	n := ts.changes(t)
	ts.addCompare(ts.cur(), "X:B", chart.ComparePercent)
	if on, _ := labels(); !on || *n != 1 {
		t.Errorf("labels on %v after %d updates", on, *n)
	}
	var saved bool
	ts.prefs.view(func(p *Prefs) { saved = p.Charts.CompareLabels })
	if !saved {
		t.Error("the preference isn't set")
	}
	ts.update(func(st *state.State) { off := false; st.Settings.Look.SymbolLabels = &off })
	ts.addCompare(ts.cur(), "X:C", chart.ComparePercent)
	if on, _ := labels(); on {
		t.Error("the second compare turned the labels on again")
	}
}

func TestTheLabelsReachTheChart(t *testing.T) {
	ts := gridShell(t, oneChart)
	if ts.chart.SymbolLabels {
		t.Fatal("labels on at the start")
	}
	ts.addCompare(ts.cur(), "X:B", chart.ComparePercent)
	ts.w.Frame()
	if !ts.chart.SymbolLabels {
		t.Error("the chart doesn't have the labels")
	}
}

// The browser's compare symbols with no options in compareOpts take the loop's colours by their place.
func TestDefaultColoursInOrder(t *testing.T) {
	ts := gridShell(t, `{"panes":[{"symbol":"X:A","tf":"1h","compare":["X:B","X:C","X:D","X:E","X:F"]}]}`)
	ts.w.Frame()
	var got []string
	for _, c := range ts.chart.Compares() {
		got = append(got, hexOf(c.Color))
	}
	want := []string{"#3179f5", "#00c853", "#ff9800", "#26c6da", "#c51162"}
	if !slices.Equal(got, want) {
		t.Errorf("colours %v, want %v", got, want)
	}
}
