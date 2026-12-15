package shell

import (
	"image"
	"testing"
)

// unsavedTwo is twoLayouts with autosave off.
var unsavedTwo = `{"settings":{"autosave":false},` + twoLayouts[1:]

// answer clicks the question's button called label.
func (ts *testShell) answer(t *testing.T, label string) {
	t.Helper()
	ts.w.Frame()
	r, ok := ts.w.FindButtonIn(label, ts.book.question.dialog.Rect())
	if !ok {
		t.Fatalf("the question has no %q", label)
	}
	ts.w.Click(centre(r))
	ts.w.Frame()
}

func TestAutosaveOffWritesTheDraft(t *testing.T) {
	ts, _ := bookShell(t, unsavedTwo)
	before := ts.layoutJSON(t, "A")
	ts.setTf("4h")
	a, _ := ts.layoutOf("A")
	if a.Draft == nil || *a.Draft.Panes[0].TF != "4h" || *a.Panes[0].TF != "1h" || !ts.unsaved() {
		t.Errorf("before %s, after %s", before, ts.layoutJSON(t, "A"))
	}
}

func TestTwoLayoutsKeepTheirDrafts(t *testing.T) {
	ts, _ := bookShell(t, unsavedTwo)
	other := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.LayoutID = "B" })
	t.Cleanup(other.Close)
	waitForAll(t, other)
	ts.setTf("4h")
	other.setTf("1D")
	a, _ := ts.layoutOf("A")
	b, _ := ts.layoutOf("B")
	if a.Draft == nil || b.Draft == nil || *a.Draft.Panes[0].TF != "4h" || *b.Draft.Panes[1].TF != "1D" {
		t.Errorf("A is %s and B %s", ts.layoutJSON(t, "A"), ts.layoutJSON(t, "B"))
	}
	ts.saveLayout()
	if b, _ := ts.layoutOf("B"); b.Draft == nil {
		t.Error("saving A saved B's draft")
	}
}

func TestLeavingAsksWhenUnsaved(t *testing.T) {
	ts, n := bookShell(t, unsavedTwo)
	ts.setTf("4h")
	n.Store(0)
	ts.beforeLeaving(func() { ts.openLayout("B") })
	ts.w.Frame()
	if !ts.book.question.dialog.IsOpen(&ts.host) || ts.layoutID != "A" || n.Load() != 0 {
		t.Errorf("the question is open %v, the window on %q, %d updates", ts.book.question.dialog.IsOpen(&ts.host), ts.layoutID, n.Load())
	}
}

func TestSaveThenLeave(t *testing.T) {
	ts, n := bookShell(t, unsavedTwo)
	ts.setTf("4h")
	n.Store(0)
	ts.beforeLeaving(func() { ts.openLayout("B") })
	ts.answer(t, "Save")
	a, _ := ts.layoutOf("A")
	if n.Load() != 1 || ts.layoutID != "B" || ts.openID() != "B" || a.Draft != nil || *a.Panes[0].TF != "4h" {
		t.Errorf("after %d updates on %q A is %s", n.Load(), ts.layoutID, ts.layoutJSON(t, "A"))
	}
}

func TestDontSaveThenLeave(t *testing.T) {
	ts, n := bookShell(t, unsavedTwo)
	before := ts.layoutJSON(t, "A")
	ts.setTf("4h")
	n.Store(0)
	ts.beforeLeaving(func() { ts.openLayout("B") })
	ts.answer(t, "Don't save")
	a, _ := ts.layoutOf("A")
	if n.Load() != 1 || ts.layoutID != "B" || a.Draft != nil || *a.Panes[0].TF != "1h" {
		t.Errorf("after %d updates on %q A was %s and is %s", n.Load(), ts.layoutID, before, ts.layoutJSON(t, "A"))
	}
	if ts.layoutJSON(t, "A") != before {
		t.Errorf("A was %s and is %s", before, ts.layoutJSON(t, "A"))
	}
}

func TestCancelStays(t *testing.T) {
	ts, n := bookShell(t, unsavedTwo)
	ts.setTf("4h")
	n.Store(0)
	ts.beforeLeaving(func() { ts.openLayout("B") })
	ts.answer(t, "Cancel")
	if a, _ := ts.layoutOf("A"); n.Load() != 0 || ts.layoutID != "A" || a.Draft == nil || ts.book.question.dialog.IsOpen(&ts.host) {
		t.Errorf("Cancel: %d updates, on %q, A %s", n.Load(), ts.layoutID, ts.layoutJSON(t, "A"))
	}
}

func TestNoQuestionWithAutosave(t *testing.T) {
	ts, _ := bookShell(t, twoLayouts)
	ts.setTf("4h")
	ts.beforeLeaving(func() { ts.openLayout("B") })
	ts.w.Frame()
	if ts.book.question.dialog.IsOpen(&ts.host) || ts.layoutID != "B" {
		t.Errorf("with autosave on the question is open %v, the window on %q", ts.book.question.dialog.IsOpen(&ts.host), ts.layoutID)
	}
}

// Autosave off, a change, and the window closes: the draft is in the file, and the next launch shows the
// change and the unsaved mark.
func TestUnsavedChangesSurviveAClose(t *testing.T) {
	ts, _ := bookShell(t, unsavedTwo)
	ts.setTf("4h")
	ts.Close()
	if err := ts.store.Flush(); err != nil {
		t.Fatal(err)
	}
	again := openTestShell(t, string(ts.store.Raw()), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForAll(t, again)
	if !again.unsaved() || again.cur().shown.TF != "4h" {
		t.Errorf("the next launch shows %s, unsaved %v", again.cur().shown.TF, again.unsaved())
	}
	if got := again.itemTexts("save"); len(got) != 2 {
		t.Errorf("the next launch's button says %q", got)
	}
}

// While another tab shows the layout, leaving it asks nothing and keeps the draft, which that tab goes on
// showing: Save as too.
func TestLeavingALayoutAnotherTabShowsKeepsItsDraft(t *testing.T) {
	for _, how := range []string{"open", "save as"} {
		shown := ""
		ts, _ := bookShellWith(t, unsavedTwo, func(_ *fakeData, c *Config) {
			c.LayoutElsewhere = func(id string) bool { return id == shown }
		})
		ts.setTf("4h")
		shown = "A"
		if how == "open" {
			ts.beforeLeaving(func() { ts.openLayout("B") })
		} else {
			ts.saveLayoutAs("Mine")
		}
		ts.w.Frame()
		if ts.layoutID == "A" || ts.book.question.dialog.IsOpen(&ts.host) {
			t.Errorf("%s: the window is on %q, the question open %v", how, ts.layoutID, ts.book.question.dialog.IsOpen(&ts.host))
		}
		if a, _ := ts.layoutOf("A"); a.Draft == nil || *a.Draft.Panes[0].TF != "4h" || *a.Panes[0].TF != "1h" {
			t.Errorf("%s: A is %s", how, ts.layoutJSON(t, "A"))
		}
	}
}

// A tab that came to the layout while the question was open keeps the draft from "Don't save".
func TestDontSaveKeepsTheDraftATabCameTo(t *testing.T) {
	shown := ""
	ts, _ := bookShellWith(t, unsavedTwo, func(_ *fakeData, c *Config) {
		c.LayoutElsewhere = func(id string) bool { return id == shown }
	})
	ts.setTf("4h")
	ts.beforeLeaving(func() { ts.openLayout("B") })
	ts.w.Frame()
	shown = "A"
	ts.answer(t, "Don't save")
	if a, _ := ts.layoutOf("A"); a.Draft == nil || ts.layoutID != "B" {
		t.Errorf("on %q, A is %s", ts.layoutID, ts.layoutJSON(t, "A"))
	}
}
