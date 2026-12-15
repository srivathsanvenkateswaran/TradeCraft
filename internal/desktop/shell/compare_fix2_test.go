package shell

import (
	"strings"
	"testing"
)

// A tick and then a gap in one frame: the tick's bar is in the compare, and the chart holds it, not an older copy.
func TestATickThenAGapInOneFrameIsGivenToTheChart(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	f := ts.feedOf("X:B")
	last := compareOf(t, ts, "X:B").Bars
	f.tick(moved(last[len(last)-1], 150))
	g := last[len(last)-1]
	g.Time += 5 * 3600
	f.tick(g)
	ts.w.Frame()
	got := compareOf(t, ts, "X:B").Bars
	if it := ts.compare.item("X:B"); it.bars[len(it.bars)-1].Close == 150 && got[len(got)-1].Close != 150 {
		t.Errorf("the compare has the tick (150) and the chart %v", got[len(got)-1].Close)
	}
}

// Options left by a browser's removal go with the next desktop write, and the key stays out of the file when none
// is left.
func TestPruningTheLastStaleOptionLeavesNoKey(t *testing.T) {
	ts := compareShell(t, `{"panes":[{"symbol":"X:A","tf":"1h","compare":[],"compareOpts":{"X:B":{"hidden":true}}}]}`, nil, nil)
	ts.setTf("4h")
	ts.w.Frame()
	if raw := string(ts.store.Raw()); strings.Contains(raw, "compareOpts") {
		i := strings.Index(raw, "compareOpts")
		t.Errorf("the file keeps %s", raw[i:min(len(raw), i+30)])
	}
}
