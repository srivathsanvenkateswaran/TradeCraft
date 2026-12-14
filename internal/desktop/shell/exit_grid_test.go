package shell

import (
	"slices"
	"testing"

	"tradecraft/internal/desktop/layouts"
)

// The exit check of every grid of the catalogue: picked from the menu, it has its count of charts, each loads,
// the last made active gets another interval, and a window opened on the same state shows the same.
func TestExitGrid(t *testing.T) {
	for _, g := range layouts.Grids {
		t.Run(g.ID, func(t *testing.T) {
			ts := gridShell(t, "")
			openGridMenu(t, ts)
			r := gridButton(t, ts, g.ID)
			ts.w.Click(centre(r))
			waitForAll(t, ts)
			if len(ts.slots) != g.Count || ts.grid.GridID != g.ID {
				t.Fatalf("%d charts of grid %q", len(ts.slots), ts.grid.GridID)
			}
			last := ts.slots[len(ts.slots)-1]
			ts.activate(last)
			ts.pickTf("4h")
			waitForAll(t, ts)
			if last.shown.TF != "4h" || ts.active != g.Count-1 {
				t.Fatalf("the last chart is on %s, active %d", last.shown.TF, ts.active)
			}
			want := ts.slotKeys()
			again := gridShell(t, string(ts.store.Raw()))
			if got := again.slotKeys(); !slices.Equal(got, want) || again.active != ts.active || again.grid.GridID != g.ID {
				t.Errorf("reloaded: %v active %d grid %q; was %v active %d", got, again.active, again.grid.GridID, want, ts.active)
			}
		})
	}
}

// slotKeys is each chart's symbol and interval.
func (ts *testShell) slotKeys() []string {
	var out []string
	for _, sl := range ts.slots {
		out = append(out, sl.shown.Symbol+" "+sl.shown.TF)
	}
	return out
}
