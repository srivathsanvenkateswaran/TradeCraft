package shell

import (
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// gridView is what the window shows of the open layout: its grid and one pane per chart of it.
type gridView struct {
	ID     string       // the layout's id, "" for a state without layouts
	GridID string       // the grid's id as the layout has it, also one this build doesn't know
	Grid   layouts.Grid // the grid on screen: GridID's, or the one an unknown id falls back to (layouts.Of)
	Splits []float64
	Sync   layouts.SyncFlags
	// Panes is a pane for each chart of the grid, in grid order: the layout's, or the default chart where
	// it has fewer. Active is the active chart's index, in range.
	Panes  []slotView
	Active int
}

// gridViewOf is the grid view of st's open layout. Reading writes nothing.
func gridViewOf(st *state.State) gridView {
	o := layouts.OpenOf(st, "")
	g, _ := layouts.Of(o.Grid)
	v := gridView{ID: o.ID, GridID: o.Grid, Grid: g, Splits: o.Splits, Sync: o.Sync}
	for i := range g.Count {
		v.Panes = append(v.Panes, slotViewOf(o.Panes, i))
	}
	v.Active = min(o.Active, g.Count-1)
	return v
}
