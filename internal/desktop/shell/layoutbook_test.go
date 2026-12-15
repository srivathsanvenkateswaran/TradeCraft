package shell

import (
	"encoding/json"
	"image"
	"slices"
	"sync/atomic"
	"testing"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// activePane is the index of the active pane of the mirror that the store derives from the open layout, or
// -1 when the state has none.
func activePane(s *state.State) int {
	if len(s.Panes) == 0 {
		return -1
	}
	if s.Active != nil && *s.Active >= 0 && *s.Active < len(s.Panes) {
		return *s.Active
	}
	return 0
}

// dropLayouts takes "layouts" and "layoutId" out of a state read from JSON: what today's browser version reads
// is the mirror beside them, and a layout's id is drawn at random.
func dropLayouts(st any) {
	if m, ok := st.(map[string]any); ok {
		delete(m, "layouts")
		delete(m, "layoutId")
	}
}

// twoLayouts has Alpha, open, of one chart, and Beta, of two charts side by side, opened before it.
const twoLayouts = `{"layoutId":"A","layouts":{` +
	`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"active":0,"opened":9},` +
	`"B":{"name":"Beta","layout":"2h","panes":[{"symbol":"B:ONE","tf":"1h"},{"symbol":"B:TWO","tf":"4h"}],"active":1,"opened":5}}}`

// bookShell is a shell on stateJSON with its charts loaded, and a count of the window's own updates.
func bookShell(t *testing.T, stateJSON string) (*testShell, *atomic.Int32) {
	t.Helper()
	return bookShellWith(t, stateJSON, nil)
}

func bookShellWith(t *testing.T, stateJSON string, setup func(*fakeData, *Config)) (*testShell, *atomic.Int32) {
	t.Helper()
	ts := openTestShellWith(t, withMirror(t, stateJSON), &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForAll(t, ts)
	return ts, countUpdates(t, ts)
}

// withMirror is stateJSON with the mirror that a store derives from its open layout, as a file that a store
// wrote has it.
func withMirror(t *testing.T, stateJSON string) string {
	t.Helper()
	st, err := state.Parse([]byte(stateJSON))
	if err != nil {
		t.Fatal(err)
	}
	state.DeriveMirror(st)
	b, err := st.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// countUpdates counts the changes of the state that the shell makes from now on.
func countUpdates(t *testing.T, ts *testShell) *atomic.Int32 {
	n := new(atomic.Int32)
	cancel := ts.store.Subscribe(func(c state.Change) {
		if c.Origin == Origin {
			n.Add(1)
		}
	})
	t.Cleanup(cancel)
	return n
}

// layoutOf is the store's layout id, and whether there is one.
func (ts *testShell) layoutOf(id string) (l state.Layout, ok bool) {
	ts.store.View(func(st *state.State) {
		l, ok = st.Layouts.Get(id)
		l = state.CloneLayout(l)
	})
	return l, ok
}

// layoutJSON is the JSON of layout id as the store has it.
func (ts *testShell) layoutJSON(t *testing.T, id string) string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(ts.store.Raw(), &m); err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	json.Unmarshal(m["layouts"], &all)
	return string(all[id])
}

// openID is the state's layoutId.
func (ts *testShell) openID() string {
	id := ""
	ts.store.View(func(st *state.State) {
		if st.LayoutID != nil {
			id = *st.LayoutID
		}
	})
	return id
}

// slotSymbols is what each chart of the window shows.
func (ts *testShell) slotSymbols() (out []string) {
	for _, sl := range ts.slots {
		out = append(out, sl.shown.Symbol)
	}
	return out
}

func TestWithoutLayoutsTheWindowIsUnnamed(t *testing.T) {
	ts, n := bookShell(t, `{"panes":[{"symbol":"A:ONE"}]}`)
	o := ts.shownLayout()
	if o.Name != layouts.Unnamed || o.Named || o.ID != "" || ts.layoutID != "" {
		t.Errorf("the window shows %+v, bound to %q", o, ts.layoutID)
	}
	if n.Load() != 0 {
		t.Errorf("reading it wrote %d times", n.Load())
	}
}

func TestSaveAsMakesTheEntry(t *testing.T) {
	ts, n := bookShell(t, `{"panes":[{"symbol":"A:ONE"}]}`)
	ts.saveLayoutAs("  Mine ")
	if n.Load() != 1 {
		t.Errorf("save as made %d updates", n.Load())
	}
	var ids []string
	ts.store.View(func(st *state.State) { ids = st.Layouts.Keys() })
	if len(ids) != 1 || ts.openID() != ids[0] || ts.layoutID != ids[0] {
		t.Fatalf("layouts %v, layoutId %q, bound to %q", ids, ts.openID(), ts.layoutID)
	}
	l, _ := ts.layoutOf(ids[0])
	if l.Name == nil || *l.Name != "Mine" || len(l.Panes) != 1 || *l.Panes[0].Symbol != "A:ONE" {
		t.Errorf("the entry is %s", ts.layoutJSON(t, ids[0]))
	}
	// Save as of a named layout makes another, with what the window shows, and leaves the first as saved.
	ts.setTf("4h")
	ts.saveLayoutAs("Other")
	l, _ = ts.layoutOf(ids[0])
	if other := ts.layoutID; other == ids[0] || ts.openID() != other || *l.Panes[0].TF != "4h" {
		t.Errorf("bound to %q, open %q; the first has %s", other, ts.openID(), ts.layoutJSON(t, ids[0]))
	}
	if o := ts.shownLayout(); o.Name != "Other" || *o.Panes[0].TF != "4h" {
		t.Errorf("the window shows %+v", o)
	}
}

func TestSaveWritesTheEntry(t *testing.T) {
	ts, n := bookShell(t, `{"settings":{"autosave":false},`+twoLayouts[1:])
	ts.setTf("4h")
	if l, _ := ts.layoutOf("A"); l.Draft == nil || *l.Panes[0].TF != "1h" {
		t.Fatalf("with autosave off the change went to %s", ts.layoutJSON(t, "A"))
	}
	n.Store(0)
	ts.saveLayout()
	l, _ := ts.layoutOf("A")
	if n.Load() != 1 || l.Draft != nil || *l.Panes[0].TF != "4h" || l.Updated == nil {
		t.Errorf("after %d updates A is %s", n.Load(), ts.layoutJSON(t, "A"))
	}
}

func TestRename(t *testing.T) {
	ts, n := bookShell(t, twoLayouts)
	ts.renameLayout("Gamma")
	if l, _ := ts.layoutOf("A"); n.Load() != 1 || *l.Name != "Gamma" || ts.shownLayout().Name != "Gamma" {
		t.Errorf("after %d updates A is %s", n.Load(), ts.layoutJSON(t, "A"))
	}
	ts.renameLayout("  ")
	if n.Load() != 1 {
		t.Error("an empty name was written")
	}
}

func TestCopyOpensTheCopy(t *testing.T) {
	ts, n := bookShell(t, twoLayouts)
	before := ts.layoutJSON(t, "A")
	ts.copyLayout()
	id := ts.layoutID
	if n.Load() != 1 || id == "A" || ts.openID() != id {
		t.Fatalf("after %d updates bound to %q, open %q", n.Load(), id, ts.openID())
	}
	if l, _ := ts.layoutOf(id); *l.Name != "Alpha copy" || *l.Panes[0].Symbol != "A:ONE" {
		t.Errorf("the copy is %s", ts.layoutJSON(t, id))
	}
	if ts.layoutJSON(t, "A") != before {
		t.Errorf("A changed: %s", ts.layoutJSON(t, "A"))
	}
}

func TestNewLayoutHasOneChart(t *testing.T) {
	ts, n := bookShellWith(t, twoLayouts, func(_ *fakeData, c *Config) { c.LayoutID = "B" })
	ts.newLayout("")
	id := ts.layoutID
	l, _ := ts.layoutOf(id)
	if n.Load() != 1 || id == "B" || ts.openID() != id || l.Name != nil || len(l.Panes) != 1 {
		t.Fatalf("after %d updates bound to %q: %s", n.Load(), id, ts.layoutJSON(t, id))
	}
	// The active chart's symbol and interval.
	if *l.Panes[0].Symbol != "B:TWO" || *l.Panes[0].TF != "4h" || *l.Grid != "s" {
		t.Errorf("the new layout is %s", ts.layoutJSON(t, id))
	}
	ts.w.Frame()
	if len(ts.slots) != 1 {
		t.Errorf("the window shows %d charts", len(ts.slots))
	}
}

func TestOpenLayoutOnlyRebinds(t *testing.T) {
	ts, n := bookShell(t, twoLayouts)
	a := ts.layoutJSON(t, "A")
	ts.openLayout("B")
	if n.Load() != 1 || ts.openID() != "B" || ts.layoutID != "B" {
		t.Fatalf("after %d updates layoutId %q, bound to %q", n.Load(), ts.openID(), ts.layoutID)
	}
	if got := ts.layoutJSON(t, "A"); got != a {
		t.Errorf("A was\n%s\nand is\n%s", a, got)
	}
	waitForAll(t, ts)
	if got := ts.slotSymbols(); !slices.Equal(got, []string{"B:ONE", "B:TWO"}) {
		t.Errorf("the window shows %v", got)
	}
	ts.openLayout("B")
	ts.openLayout("none")
	if n.Load() != 1 {
		t.Errorf("opening the open layout or none wrote: %d updates", n.Load())
	}
}

func TestTheBrowserEditsItsLayout(t *testing.T) {
	ts, _ := bookShell(t, twoLayouts)
	if err := ts.store.PatchFrom("http", "A", map[string]json.RawMessage{"panes": json.RawMessage(`[{"symbol":"A:NEW","tf":"1h"}]`)}); err != nil {
		t.Fatal(err)
	}
	ts.w.Frame()
	if got := ts.slotSymbols(); !slices.Equal(got, []string{"A:NEW"}) {
		t.Errorf("the window shows %v", got)
	}
	if l, _ := ts.layoutOf("A"); *l.Panes[0].Symbol != "A:NEW" {
		t.Errorf("A is %s", ts.layoutJSON(t, "A"))
	}
}

func TestAShellStaysOnItsLayoutWhenAnotherIsOpened(t *testing.T) {
	ts, _ := bookShell(t, twoLayouts)
	other := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, nil)
	t.Cleanup(other.Close)
	waitForAll(t, other)
	other.openLayout("B")
	ts.w.Frame()
	if ts.layoutID != "A" || !slices.Equal(ts.slotSymbols(), []string{"A:ONE"}) {
		t.Fatalf("bound to %q, showing %v", ts.layoutID, ts.slotSymbols())
	}
	ts.setTf("4h")
	a, _ := ts.layoutOf("A")
	b, _ := ts.layoutOf("B")
	if *a.Panes[0].TF != "4h" || *b.Panes[0].TF != "1h" || *b.Panes[1].TF != "4h" {
		t.Errorf("A is %s and B %s", ts.layoutJSON(t, "A"), ts.layoutJSON(t, "B"))
	}
	if ts.openID() != "B" {
		t.Errorf("an edit of A moved layoutId to %q", ts.openID())
	}
}

func TestDeletingTheOpenLayout(t *testing.T) {
	ts, n := bookShell(t, twoLayouts)
	ts.deleteLayout("A")
	if _, ok := ts.layoutOf("A"); ok || n.Load() != 1 || ts.openID() != "B" || ts.layoutID != "B" {
		t.Fatalf("after %d updates layoutId %q, bound to %q", n.Load(), ts.openID(), ts.layoutID)
	}
	waitForAll(t, ts)
	if got := ts.slotSymbols(); !slices.Equal(got, []string{"B:ONE", "B:TWO"}) {
		t.Errorf("the window shows %v", got)
	}
}

func TestDeletingTheLastLayout(t *testing.T) {
	ts, n := bookShell(t, `{"layoutId":"A","layouts":{"A":{"name":"Alpha","layout":"2h","panes":[{"symbol":"A:ONE"},{"symbol":"A:TWO"}]}}}`)
	ts.deleteLayout("A")
	var has bool
	ts.store.View(func(st *state.State) { has = st.HasLayouts() || st.LayoutID != nil })
	if has || n.Load() != 1 || ts.layoutID != "" {
		t.Fatalf("after %d updates the state has layouts %v; bound to %q", n.Load(), has, ts.layoutID)
	}
	ts.w.Frame()
	if o := ts.shownLayout(); o.Named || len(o.Panes) != 2 || !slices.Equal(ts.slotSymbols(), []string{"A:ONE", "A:TWO"}) {
		t.Errorf("the window shows %+v: %v", o, ts.slotSymbols())
	}
}

func TestRecentIsByOpened(t *testing.T) {
	ts, _ := bookShell(t, `{"layoutId":"A","layouts":{"A":{"opened":9,"updated":1},"B":{"opened":5,"updated":99},"C":{"opened":7}}}`)
	var ids []string
	for _, o := range ts.recentLayouts(0) {
		ids = append(ids, o.ID)
	}
	if !slices.Equal(ids, []string{"A", "C", "B"}) {
		t.Errorf("recently used is %v", ids)
	}
	ts.openLayout("B")
	if got := ts.recentLayouts(1); len(got) != 1 || got[0].ID != "B" {
		t.Errorf("after B was opened the most recent is %v", got)
	}
}

func TestTheFirstEditMakesTheUnnamedLayout(t *testing.T) {
	ts, n := bookShell(t, `{"panes":[{"symbol":"A:ONE"}]}`)
	ts.setTf("4h")
	var ids []string
	ts.store.View(func(st *state.State) { ids = st.Layouts.Keys() })
	if n.Load() != 1 || len(ids) != 1 || ts.layoutID != ids[0] || ts.openID() != ids[0] {
		t.Fatalf("after %d updates layouts %v, bound to %q", n.Load(), ids, ts.layoutID)
	}
	if l, _ := ts.layoutOf(ids[0]); l.Name != nil || *l.Panes[0].TF != "4h" || *l.Panes[0].Symbol != "A:ONE" {
		t.Errorf("the layout is %s", ts.layoutJSON(t, ids[0]))
	}
}

func TestAnotherWindowsLayoutIsLeftAlone(t *testing.T) {
	ts, _ := bookShellWith(t, twoLayouts, func(_ *fakeData, c *Config) { c.LayoutID = "B" })
	if !slices.Equal(ts.slotSymbols(), []string{"B:ONE", "B:TWO"}) {
		t.Fatalf("the window shows %v", ts.slotSymbols())
	}
	a := ts.layoutJSON(t, "A")
	ts.setTf("1D")
	if ts.layoutJSON(t, "A") != a {
		t.Errorf("A changed: %s", ts.layoutJSON(t, "A"))
	}
	if b, _ := ts.layoutOf("B"); *b.Panes[1].TF != "1D" {
		t.Errorf("B is %s", ts.layoutJSON(t, "B"))
	}
	var mirror string
	ts.store.View(func(st *state.State) { mirror = *st.Panes[0].Symbol })
	if mirror != "A:ONE" || ts.openID() != "A" {
		t.Errorf("the mirror shows %s, layoutId %q", mirror, ts.openID())
	}
}
