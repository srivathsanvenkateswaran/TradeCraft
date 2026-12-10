package state

import (
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// keyedKeys are the top-level keys whose objects are merged member by member: "drawings" by symbol,
// "layouts" by id.
var keyedKeys = []string{"drawings", "layouts"}

// mirrorKeys are the top-level keys that are derived from the open layout once the state has layouts.
// Today's browser version reads and writes them, and nobody else writes them.
var mirrorKeys = []string{"layout", "panes", "active"}

// MirrorKeys is the top-level keys that DeriveMirror sets: "layout", "panes" and "active".
func MirrorKeys() []string { return slices.Clone(mirrorKeys) }

// ErrStaleLayout is PatchFrom's answer to a patch of the mirror keys that can't be put in a layout.
var ErrStaleLayout = errors.New("the layout was opened elsewhere; reload to go on")

// nowMS is the time that a layout written here gets as its "updated". A variable for the tests.
var nowMS = func() float64 { return float64(time.Now().UnixMilli()) }

// HasLayouts is whether the state keeps its charts in layouts. Then the top-level "layout", "panes" and
// "active" are a mirror of the open one. An empty "layouts" object counts as none.
func (s *State) HasLayouts() bool { return s.Layouts.Len() > 0 }

// OpenLayoutID is the id of the layout that is open: the state's layoutId, or when that names no layout
// (it was deleted while it was being opened elsewhere, say) the layout that was opened last, the one with
// the smallest id when several were at the same time or none ever was. So every reader of the same layouts
// shows the same one, in whatever order it has them. ok is false for a state without layouts.
func (s *State) OpenLayoutID() (id string, ok bool) {
	if !s.HasLayouts() {
		return "", false
	}
	if s.LayoutID != nil {
		if _, ok := s.Layouts.Get(*s.LayoutID); ok {
			return *s.LayoutID, true
		}
	}
	at := 0.0
	for _, k := range s.Layouts.Keys() {
		l, _ := s.Layouts.Get(k)
		opened := 0.0
		if l.Opened != nil {
			opened = *l.Opened
		}
		if !ok || opened > at || opened == at && k < id {
			id, at, ok = k, opened, true
		}
	}
	return id, ok
}

// DeriveMirror sets the mirror keys, and settings.syncSymbol and syncCrosshair, from the working copy of
// the open layout (OpenLayoutID; its draft when there is one): the grid through BrowserGrid, a key the
// working copy doesn't have removed, syncSymbol false and syncCrosshair true when the layout's sync doesn't
// say. A state without layouts is left as it is. The mirror is what today's browser version shows, and a
// Store calls this after every change. It is made from the layouts and layoutId alone, so that the page's
// store, which derives it too, has the server's.
func DeriveMirror(s *State) {
	id, ok := s.OpenLayoutID()
	if !ok {
		return
	}
	l, _ := s.Layouts.Get(id)
	w := l.Working()
	s.Layout = nil
	if w.Grid != nil {
		grid := BrowserGrid(*w.Grid)
		s.Layout = &grid
	}
	s.Panes = cloneSlice(w.Panes, Pane.clone)
	s.Active = clonePtr(w.Active)
	if s.Settings == nil {
		s.Settings = &Settings{}
	}
	symbol, crosshair := syncOf(w)
	s.Settings.SyncSymbol, s.Settings.SyncCrosshair = &symbol, &crosshair
}

// syncOf is the two of a working copy's sync switches that today's browser version has.
func syncOf(w *Layout) (symbol, crosshair bool) {
	crosshair = true
	if w.Sync != nil {
		if w.Sync.Symbol != nil {
			symbol = *w.Sync.Symbol
		}
		if w.Sync.Crosshair != nil {
			crosshair = *w.Sync.Crosshair
		}
	}
	return symbol, crosshair
}

// The grids that today's browser version names otherwise than TradingView, two of them the other way
// round: its "2v" is two columns and its "2h" two rows.
var browserGrids = [][2]string{{"s", "1"}, {"2h", "2v"}, {"2v", "2h"}, {"3s", "3"}, {"16c4", "16"}}

// BrowserGrid is the id today's browser version has for TradingView's grid id: s is 1, 2h (two columns) is
// 2v, 2v (two rows) is 2h, 3s is 3 and 16c4 is 16. 4, 6, 8 and every other id are themselves.
func BrowserGrid(id string) string {
	for _, g := range browserGrids {
		if g[0] == id {
			return g[1]
		}
	}
	return id
}

// GridOfBrowser is the reverse, for a state without layouts and for the browser's PATCH of "layout". The
// browser's 3 is 3s with its columns 2 : 1, as the browser draws it; splits is nil for the others.
func GridOfBrowser(b string) (grid string, splits []float64) {
	for _, g := range browserGrids {
		if g[1] == b {
			grid = g[0]
		}
	}
	switch {
	case grid == "3s":
		// Depth first: the two columns, then the two rows of the right one.
		return grid, []float64{2, 1, 1, 1}
	case grid != "":
		return grid, nil
	}
	return b, nil
}

// applyBrowser puts a patch of today's browser version, which loaded the layout l, into l's working copy:
// the patch's "layout" (through GridOfBrowser), "panes" and "active", and the two sync switches of its
// "settings" where they differ from what the layout has. It writes as an edit in the app does
// (layouts.Edit): with autosave on, the layout itself, which gets the time as its "updated", after a draft
// it still has was saved into it; with autosave off, the draft, which is made when there is none. A value
// that doesn't fit its key changes nothing, and a patch that changes nothing leaves l as it is. It reports
// whether l changed.
//
// Panes that the layout has beyond the ones the browser sent stay, after them: the browser shows as many
// charts as its grid has, and saves only those.
func applyBrowser(l *Layout, patch map[string]json.RawMessage, autosave bool) bool {
	c := l.clone()
	if autosave {
		c.SaveDraft()
	} else {
		c.StartDraft()
	}
	w := c.Working()
	before := w.clone()
	if v, ok := patch["layout"]; ok {
		if b, ok := stringCodec.read(v); ok && (w.Grid == nil || BrowserGrid(*w.Grid) != b) {
			grid, splits := GridOfBrowser(b)
			w.Grid, w.Splits = &grid, splits
		}
	}
	if v, ok := patch["panes"]; ok {
		if panes, ok := listCodec(recordCodec[Pane]()).read(v); ok {
			if len(panes) < len(w.Panes) {
				panes = append(panes, w.Panes[len(panes):]...)
			}
			w.Panes = panes
		}
	}
	if v, ok := patch["active"]; ok {
		if active, ok := intCodec.read(v); ok {
			w.Active = &active
		}
	}
	if v, ok := patch["settings"]; ok {
		if sent, ok := recordCodec[Settings]().read(v); ok {
			symbol, crosshair := syncOf(w)
			if sent.SyncSymbol != nil && *sent.SyncSymbol != symbol {
				if w.Sync == nil {
					w.Sync = &Sync{}
				}
				w.Sync.Symbol = clonePtr(sent.SyncSymbol)
			}
			if sent.SyncCrosshair != nil && *sent.SyncCrosshair != crosshair {
				if w.Sync == nil {
					w.Sync = &Sync{}
				}
				w.Sync.Crosshair = clonePtr(sent.SyncCrosshair)
			}
		}
	}
	if sameLayout(before, *w) {
		return false
	}
	if autosave {
		at := nowMS()
		c.Updated = &at
	}
	*l = c
	return true
}

func sameLayout(a, b Layout) bool {
	c := recordCodec[Layout]()
	x, y := &writer{}, &writer{}
	c.write(x, a)
	c.write(y, b)
	return x.err == nil && y.err == nil && string(x.b) == string(y.b)
}
