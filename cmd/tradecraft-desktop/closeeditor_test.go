package main

import (
	"slices"
	"testing"
	"time"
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
