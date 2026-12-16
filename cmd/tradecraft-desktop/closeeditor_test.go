package main

import (
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
)

// Closing a tab whose indicator editor has edits that aren't saved asks first: "Close without saving" closes
// it, and Esc keeps the tab with its text. The layout isn't touched by either.
func TestCloseTabAsksAboutTheEditorsEdits(t *testing.T) {
	d, _, _ := deskOn(t, deskLayouts, oneWindowAB, offlineData{}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	click(t, s, "Indicator editor")
	// The list of files comes from a goroutine.
	for range 50 {
		s.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	sh := w.tabs[1].sh
	if _, unsaved := sh.EditorUnsaved(); unsaved {
		t.Fatal("a new editor has unsaved edits")
	}
	s.Click(900, 500) // in the editor's text, in the overlay panel
	s.Frame()
	s.Type("// mine")
	s.Frame()
	if name, unsaved := sh.EditorUnsaved(); !unsaved || name != "ema-ribbon-squeeze.js" {
		t.Fatalf("after typing the editor's unsaved file is %q (%v)", name, unsaved)
	}
	w.closeTab(1)
	s.Frame()
	if len(w.tabs) != 2 {
		t.Fatal("the tab closed without the question")
	}
	for _, label := range []string{"Close tab?", "Close without saving"} {
		if _, ok := s.Find(label); !ok {
			t.Errorf("the question has no %q", label)
		}
	}
	if _, ok := s.FindButton("Save and close"); ok {
		t.Error("the question offers to save: the file's check may refuse it, which the editor shows")
	}
	s.Press("⎋", 0)
	s.Frame()
	if _, unsaved := sh.EditorUnsaved(); len(w.tabs) != 2 || !unsaved {
		t.Fatalf("Esc left %d tabs, unsaved %v", len(w.tabs), unsaved)
	}
	w.closeTab(1)
	s.Frame()
	click(t, s, "Close without saving")
	s.Frame()
	s.Frame()
	if l, _ := tabsOf(w); !slices.Equal(l, []string{"A"}) {
		t.Errorf("after the answer the tabs are %v", l)
	}
}

// typeInEditor opens the indicator editor in window w's shown tab, tab i, and types there.
func typeInEditor(t *testing.T, w *deskWindow, i int) {
	t.Helper()
	s := screenOf(t, w)
	s.Frame()
	click(t, s, "Indicator editor")
	for range 50 { // the list of files comes from a goroutine
		s.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	s.Click(900, 500)
	s.Frame()
	s.Type("// mine")
	s.Frame()
	if _, unsaved := w.tabs[i].sh.EditorUnsaved(); !unsaved {
		t.Fatal("no unsaved edits after typing")
	}
}

// Closing the window (its red light, Alt+F4) with unsaved text in an editor asks, also when no layout is
// unsaved, and says it is the editor's text.
func TestClosingTheWindowAsksAboutTheEditorsEdits(t *testing.T) {
	d, _, _ := deskOn(t, deskLayouts, oneWindowAB, offlineData{}, mainScreen)
	w := d.wins[0]
	typeInEditor(t, w, 1)
	if !w.asksBeforeClosing() {
		t.Fatal("closing the window drops the editor's unsaved text without a question")
	}
	s := screenOf(t, w)
	w.requestClose()
	s.Frame()
	if _, ok := s.Find("The indicator editor has changes that aren't saved. Closing the window drops them."); !ok {
		t.Error("the window's question doesn't say it is the editor's text")
	}
	s.Press(key.NameEscape, 0)
	s.Frame()
	s.Frame()
	if w.gone {
		t.Fatal("Esc closed the window")
	}
}

// A tab with an unsaved layout and unsaved editor text asks twice: the layout's answer is taken, and then the
// editor's question comes before the tab closes.
func TestTheLayoutsQuestionThenTheEditors(t *testing.T) {
	d, _, _ := deskOn(t, draftLayouts, oneWindowAB, offlineData{}, mainScreen)
	w := d.wins[0]
	typeInEditor(t, w, 1)
	s := screenOf(t, w)
	w.closeTab(1)
	s.Frame()
	click(t, s, "Close without saving")
	s.Frame()
	s.Frame()
	if len(w.tabs) != 2 {
		t.Fatalf("after the layout's question the tab closed (%d tabs): the editor's text went unasked", len(w.tabs))
	}
	if _, ok := s.Find("The indicator editor has changes to ema-ribbon-squeeze.js that aren't saved. Closing the tab drops them."); !ok {
		t.Fatal("the editor's question doesn't follow the layout's")
	}
	click(t, s, "Close without saving")
	s.Frame()
	s.Frame()
	if l, _ := tabsOf(w); !slices.Equal(l, []string{"A"}) {
		t.Errorf("after both answers the tabs are %v", l)
	}
}

// Quitting with unsaved editor text asks, whichever window's editor has it and whichever window has the
// keyboard; the layouts are all saved.
func TestQuittingAsksAboutTheEditorsEdits(t *testing.T) {
	d, _, _ := deskOn(t, deskLayouts, oneWindowAB, offlineData{}, mainScreen)
	d.goos = "darwin"
	w := d.wins[0]
	typeInEditor(t, w, 1)
	s := screenOf(t, w)
	d.quitByUser()
	s.Frame()
	s.Frame()
	if _, ok := s.Find("Quit anyway"); !ok || d.quitting() {
		t.Fatalf("the quit didn't ask about the editor's text (quitting %v)", d.quitting())
	}
	if _, ok := s.Find("The indicator editor has changes that aren't saved. Quitting drops them."); !ok {
		t.Error("the quit's question doesn't say it is the editor's text")
	}
	click(t, s, "Cancel")
	s.Frame()
	s.Frame()
	if d.quitting() {
		t.Fatal("Cancel quit the app")
	}

	// The text is in another window's editor.
	d, _, _ = deskOn(t, deskLayouts, twoWinAthenB, offlineData{}, mainScreen)
	d.goos = "darwin"
	w1, w2 := d.wins[0], d.wins[1]
	s1 := screenOf(t, w1)
	s1.Frame()
	typeInEditor(t, w2, 0)
	d.setFocus(w1)
	d.quitByUser()
	s1.Frame()
	s1.Frame()
	if !w1.quitQuestionOpen() || d.quitting() {
		t.Errorf("the second window's editor text: asked %v, quitting %v", w1.quitQuestionOpen(), d.quitting())
	}
}
