package shell

import (
	"image"
	"testing"

	"tradecraft/internal/state"
)

// tabOn is a second tab's shell on ts's store, bound to layout id.
func tabOn(t *testing.T, ts *testShell, id string) *testShell {
	t.Helper()
	b := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.LayoutID = id })
	waitForAll(t, b)
	return b
}

func stateLayoutID(ts *testShell) (id string) {
	ts.store.View(func(st *state.State) {
		if st.LayoutID != nil {
			id = *st.LayoutID
		}
	})
	return id
}

// Two tabs on two layouts each edit their own, with autosave on and off, whichever of them was laid out
// last; the state's open layout stays the one last opened (decision 1).
func TestTwoTabsWriteTheirOwnLayouts(t *testing.T) {
	for _, autosave := range []bool{true, false} {
		js := twoLayouts
		if !autosave {
			js = `{"settings":{"autosave":false},` + twoLayouts[1:]
		}
		a, _ := bookShell(t, js)
		b := tabOn(t, a, "B")
		if a.LayoutID() != "A" || b.LayoutID() != "B" {
			t.Fatalf("the tabs are on %q and %q", a.LayoutID(), b.LayoutID())
		}
		// Focus goes back and forth: each edits between the other's frames.
		a.setTf("4h")
		b.w.Frame()
		b.setSymbol("B:NEW")
		a.w.Frame()
		a.setSymbol("A:NEW")
		b.w.Frame()

		tfOf := func(l state.Layout, i int) (sym, tf string) {
			if autosave {
				return *l.Panes[i].Symbol, *l.Panes[i].TF
			}
			if l.Draft == nil {
				t.Fatalf("autosave off: no draft")
			}
			return *l.Draft.Panes[i].Symbol, *l.Draft.Panes[i].TF
		}
		la, _ := a.layoutOf("A")
		lb, _ := a.layoutOf("B")
		if sym, tf := tfOf(la, 0); sym != "A:NEW" || tf != "4h" {
			t.Errorf("autosave %v: A has %s on %s", autosave, sym, tf)
		}
		if sym, tf := tfOf(lb, 1); sym != "B:NEW" || tf != "4h" {
			t.Errorf("autosave %v: B's active chart has %s on %s", autosave, sym, tf)
		}
		if sym, _ := tfOf(lb, 0); sym != "B:ONE" {
			t.Errorf("autosave %v: B's other chart has %s", autosave, sym)
		}
		if !autosave && (*la.Panes[0].Symbol != "A:ONE" || *lb.Panes[1].Symbol != "B:TWO") {
			t.Errorf("autosave off: the saved copies changed")
		}
		if id := stateLayoutID(a); id != "A" {
			t.Errorf("autosave %v: layoutId is %q, want the layout last opened", autosave, id)
		}
		if a.shown.Symbol != "A:NEW" || b.shown.Symbol != "B:NEW" {
			t.Errorf("the tabs show %s and %s", a.shown.Symbol, b.shown.Symbol)
		}
	}
}

// Two tabs on one layout show the same charts, and each sees the other's change at its next frame.
func TestTwoTabsOnOneLayout(t *testing.T) {
	a, _ := bookShell(t, twoLayouts)
	b := tabOn(t, a, "A")
	a.setSymbol("A:NEW")
	b.w.Frame()
	if b.shown.Symbol != "A:NEW" {
		t.Errorf("the second tab shows %s", b.shown.Symbol)
	}
	b.setTf("1D")
	a.w.Frame()
	if a.shown.TF != "1D" {
		t.Errorf("the first tab shows %s", a.shown.TF)
	}
	if l, _ := a.layoutOf("A"); len(l.Panes) != 1 || *l.Panes[0].Symbol != "A:NEW" || *l.Panes[0].TF != "1D" {
		t.Errorf("the layout has %+v", l.Panes)
	}
}

// A new tab's layout is one chart of the active chart's symbol and interval, made in one update, and the
// shell that made it stays on its own layout, also when the state had no layouts before.
func TestNewTabLayout(t *testing.T) {
	a, n := bookShell(t, twoLayouts)
	a.setTf("4h")
	n.Store(0)
	id := a.NewTabLayout()
	l, ok := a.layoutOf(id)
	if n.Load() != 1 || !ok || id == "A" || len(l.Panes) != 1 || *l.Panes[0].Symbol != "A:ONE" || *l.Panes[0].TF != "4h" || l.Name != nil {
		t.Fatalf("after %d updates the new layout %q is %s", n.Load(), id, a.layoutJSON(t, id))
	}
	a.w.Frame()
	if a.LayoutID() != "A" || a.shown.Symbol != "A:ONE" || stateLayoutID(a) != id {
		t.Errorf("the shell is on %q showing %s; layoutId is %q", a.LayoutID(), a.shown.Symbol, stateLayoutID(a))
	}

	b, n := bookShell(t, `{"panes":[{"symbol":"X:OLD","tf":"1D"}]}`)
	n.Store(0)
	id = b.NewTabLayout()
	b.w.Frame()
	if n.Load() != 1 || b.LayoutID() == "" || b.LayoutID() == id || b.shown.Symbol != "X:OLD" {
		t.Errorf("after %d updates the shell is on %q (the new layout is %q), showing %s", n.Load(), b.LayoutID(), id, b.shown.Symbol)
	}
	if l, _ := b.layoutOf(id); len(l.Panes) != 1 || *l.Panes[0].Symbol != "X:OLD" {
		t.Errorf("the new layout is %s", b.layoutJSON(t, id))
	}
}

// EnsureLayout gives a state without layouts one, binds the shell to it and writes once; with layouts it
// writes nothing.
func TestEnsureLayout(t *testing.T) {
	ts, n := bookShell(t, `{"panes":[{"symbol":"X:OLD","tf":"1D"}]}`)
	n.Store(0)
	id := ts.EnsureLayout()
	if id == "" || ts.LayoutID() != id || n.Load() != 1 || stateLayoutID(ts) != id {
		t.Fatalf("after %d updates the shell is on %q, layoutId %q", n.Load(), ts.LayoutID(), stateLayoutID(ts))
	}
	if again := ts.EnsureLayout(); again != id || n.Load() != 1 {
		t.Errorf("a second call gave %q after %d updates", again, n.Load())
	}
}
