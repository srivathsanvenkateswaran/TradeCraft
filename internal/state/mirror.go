package state

import (
	"bytes"
	"crypto/sha256"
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

// NowMS is the time that a layout written here gets as its "updated". A variable for the tests.
var NowMS = func() float64 { return float64(time.Now().UnixMilli()) }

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
//
// The patch has its charts whole, under "panes", or the fields that changed in them, under "panesChanged"
// (changePanes). Whole charts from a sender with an old copy keep what today's browser never edits as the
// layout has it (keptPaneFields).
func applyBrowser(l *Layout, patch map[string]json.RawMessage, autosave, oldCopy bool) bool {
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
			for i := range panes {
				if oldCopy && i < len(w.Panes) {
					had := w.Panes[i].clone()
					panes[i].Drawings, panes[i].Heights, panes[i].CompareOpts, panes[i].SyncGroup = had.Drawings, had.Heights, had.CompareOpts, had.SyncGroup
				}
			}
			if len(panes) < len(w.Panes) {
				panes = append(panes, w.Panes[len(panes):]...)
			}
			w.Panes = panes
		}
	}
	if v, ok := patch[keyPanesChanged]; ok {
		list := listCodec(recordCodec[Pane]())
		was := &writer{}
		list.write(was, w.Panes)
		if now := changePanes(was.b, v); was.err == nil && !bytes.Equal(now, was.b) {
			if panes, ok := list.read(now); ok {
				w.Panes = panes
			}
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
		at := NowMS()
		c.Updated = &at
	}
	*l = c
	return true
}

// MadeFrom is the id of the layout of s that was made of the charts that was, a state without layouts, has
// in its top-level keys: one whose working copy has that grid, those charts and that active chart, the open
// one before another. ok is false when no layout is like that, also when s has one layout only: that one
// may have been made of other charts, or edited since.
//
// A page that showed the top-level charts uses it when the state gets its first layouts elsewhere, to put
// an edit of those charts that it hasn't sent into the layout that they became.
func MadeFrom(s, was *State) (id string, ok bool) {
	if !s.HasLayouts() {
		return "", false
	}
	charts, ok := ChartsLayout(was, 0)
	if !ok {
		return "", false
	}
	only := func(l *Layout) Layout { return Layout{Grid: l.Grid, Panes: l.Panes, Active: l.Active} }
	ids := s.Layouts.Keys()
	if open, ok := s.OpenLayoutID(); ok {
		ids = append([]string{open}, ids...)
	}
	for _, id := range ids {
		if l, ok := s.Layouts.Get(id); ok && sameLayout(only(l.Working()), only(&charts)) {
			return id, true
		}
	}
	return "", false
}

// EditCharts puts an edit of the charts into the working copy of layout id, as a patch of today's browser
// version that loaded that layout is put there (PatchFrom): the patch has "layout", the browser's grid id,
// "active", "panesChanged" and, under "settings", syncSymbol and syncCrosshair. It reports whether the
// layout changed. The caller derives the mirror.
func EditCharts(s *State, id string, patch map[string]json.RawMessage) bool {
	l, ok := s.Layouts.Get(id)
	autosave := s.Settings == nil || s.Settings.Autosave == nil || *s.Settings.Autosave
	if !ok || !applyBrowser(&l, patch, autosave, false) {
		return false
	}
	s.Layouts.Set(id, l)
	return true
}

// SameLayout reports whether a and b are written as the same JSON.
func SameLayout(a, b Layout) bool { return sameLayout(a, b) }

func sameLayout(a, b Layout) bool {
	c := recordCodec[Layout]()
	x, y := &writer{}, &writer{}
	c.write(x, a)
	c.write(y, b)
	return x.err == nil && y.err == nil && string(x.b) == string(y.b)
}

// ChartsLayout is the layout that a state keeps in its top-level keys while it has no layouts: its grid
// through GridOfBrowser, its panes, its active chart, and of the sync switches those that the settings
// have. It has no name, and at, in ms since 1970, as the time it was written and opened. ok is false for a
// state without "layout", "panes" and "active": there are no charts to make a layout of.
func ChartsLayout(s *State, at float64) (l Layout, ok bool) {
	if s.Layout == nil && s.Panes == nil && s.Active == nil {
		return Layout{}, false
	}
	updated, opened := at, at
	l = Layout{Panes: cloneSlice(s.Panes, Pane.clone), Active: clonePtr(s.Active), Updated: &updated, Opened: &opened}
	if s.Layout != nil {
		grid, splits := GridOfBrowser(*s.Layout)
		l.Grid, l.Splits = &grid, splits
	}
	if set := s.Settings; set != nil && (set.SyncSymbol != nil || set.SyncCrosshair != nil) {
		l.Sync = &Sync{Symbol: clonePtr(set.SyncSymbol), Crosshair: clonePtr(set.SyncCrosshair)}
	}
	return l, true
}

// adoptCharts is for a state that has just got its first layouts from a writer that didn't move the
// top-level charts into one. charts, the layout of those charts (ChartsLayout), joins the layouts and is the
// open one, so that the mirror goes on showing them. When layoutId names a layout the writer has said which
// one is open, as the app's own migration does (layouts.Ensure), and nothing is added.
//
// The layout's id is made from its charts, so that a page and the server, which both do this to the same
// charts, make one layout and not two.
func adoptCharts(s *State, charts Layout) {
	if s.LayoutID != nil {
		if _, ok := s.Layouts.Get(*s.LayoutID); ok {
			return
		}
	}
	id := chartsID(charts, s.Layouts.Taken)
	s.Layouts.Set(id, charts)
	s.LayoutID = &id
}

// chartsID is eight letters and digits from a hash of the layout without its times, and from another hash
// while taken says the id is in use.
func chartsID(l Layout, taken func(id string) bool) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	l.Updated, l.Opened = nil, nil
	w := &writer{}
	recordCodec[Layout]().write(w, l)
	for text := w.b; ; {
		sum := sha256.Sum256(text)
		id := make([]byte, 8)
		for i := range id {
			id[i] = chars[int(sum[i])%len(chars)]
		}
		if !taken(string(id)) {
			return string(id)
		}
		text = sum[:]
	}
}

// SettleMirror is what a store does to its state after a function changed it, in the place of DeriveMirror.
// open and had are the state's OpenLayoutID from before the change, and before gives the JSON that a
// top-level key had then.
//
// The shell and the page still edit the charts where a state without layouts has them: in the top-level
// "layout", "panes" and "active", and in the settings' syncSymbol and syncCrosshair. On a state with
// layouts those are the mirror, and the mirror derived from the layouts would undo the edit. So what the
// function changed there goes into the working copy of the layout that was open before it, as a patch of
// today's browser version does (PatchFrom), and then the mirror is derived. A function that edits the
// layouts themselves leaves the top-level keys as they were, and nothing is moved.
//
// When the function gave a state without layouts its first ones and didn't say which is open, the
// top-level charts become a layout too (adoptCharts) and aren't lost under the mirror of another.
func SettleMirror(s *State, open string, had bool, before func(key string) json.RawMessage) {
	if !s.HasLayouts() {
		return
	}
	if !had {
		if charts, ok := ChartsLayout(s, NowMS()); ok {
			adoptCharts(s, charts)
		}
		DeriveMirror(s)
		return
	}
	edit := map[string]json.RawMessage{}
	eachMember(s, func(key string, _ bool, write func(*writer)) {
		if !slices.Contains(mirrorKeys, key) {
			return
		}
		w := &writer{}
		write(w)
		if w.err == nil && !bytes.Equal(w.b, before(key)) {
			edit[key] = w.b
		}
	})
	if now := s.Settings; now != nil {
		was, _ := recordCodec[Settings]().read(before("settings"))
		sent := Settings{}
		if now.SyncSymbol != nil && (was.SyncSymbol == nil || *was.SyncSymbol != *now.SyncSymbol) {
			sent.SyncSymbol = now.SyncSymbol
		}
		if now.SyncCrosshair != nil && (was.SyncCrosshair == nil || *was.SyncCrosshair != *now.SyncCrosshair) {
			sent.SyncCrosshair = now.SyncCrosshair
		}
		if sent.SyncSymbol != nil || sent.SyncCrosshair != nil {
			w := &writer{}
			recordCodec[Settings]().write(w, sent)
			edit["settings"] = w.b
		}
	}
	if len(edit) > 0 {
		autosave := s.Settings == nil || s.Settings.Autosave == nil || *s.Settings.Autosave
		if l, ok := s.Layouts.Get(open); ok && applyBrowser(&l, edit, autosave, false) {
			s.Layouts.Set(open, l)
		}
	}
	DeriveMirror(s)
}

// MirrorIsDerived reports whether the mirror keys and the two sync switches of a state with layouts are
// what DeriveMirror makes of its layouts. They aren't after a build from before layouts edited the charts
// in a file that had some: it kept "layouts" as a key it didn't know and wrote the top-level keys. A state
// without layouts has no mirror, and the answer is true.
func MirrorIsDerived(s *State) bool {
	if !s.HasLayouts() {
		return true
	}
	c := s.Clone()
	DeriveMirror(c)
	return mirrorText(s) == mirrorText(c)
}

// mirrorText is the JSON of what DeriveMirror sets, for comparing.
func mirrorText(s *State) string {
	w := &writer{}
	eachMember(s, func(key string, _ bool, write func(*writer)) {
		if slices.Contains(mirrorKeys, key) {
			w.key(1, key)
			write(w)
		}
	})
	if set := s.Settings; set != nil {
		recordCodec[Settings]().write(w, Settings{SyncSymbol: set.SyncSymbol, SyncCrosshair: set.SyncCrosshair})
	}
	return string(w.b)
}

// SameButSync reports whether two "settings" values differ at most in syncSymbol and syncCrosshair, the
// two that are derived from the open layout on a state with layouts. False when either isn't settings.
func SameButSync(a, b json.RawMessage) bool {
	c := recordCodec[Settings]()
	x, ok := c.read(bytes.Clone(a))
	y, also := c.read(bytes.Clone(b))
	if !ok || !also {
		return false
	}
	x.SyncSymbol, x.SyncCrosshair, y.SyncSymbol, y.SyncCrosshair = nil, nil, nil, nil
	p, q := &writer{}, &writer{}
	c.write(p, x)
	c.write(q, y)
	return p.err == nil && q.err == nil && bytes.Equal(p.b, q.b)
}
