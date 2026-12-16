package main

import "tradecraft/internal/desktop/kit"

// A tab whose indicator editor has edits that aren't saved asks before it closes (P: TradingView Desktop's
// Pine Editor wasn't seen closing with unsaved code). The question has no "Save and close": a save runs the
// file's check, which may refuse it, and the editor is where that is shown. Closing a whole window and
// quitting ask too (asksBeforeClosing, quitByUser), and a tab whose layout is asked about asks about its
// editor after that answer.

// asksAboutEditor opens the question for tab t when its editor has unsaved edits, and reports that it did.
func (w *deskWindow) asksAboutEditor(t *deskTab) bool {
	if t.sh == nil {
		return false
	}
	name, unsaved := t.sh.EditorUnsaved()
	if !unsaved {
		return false
	}
	q := &w.ask
	w.openQuestion(closeEditorTab, "Close tab?", "The indicator editor has changes to "+name+" that aren't saved. Closing the tab drops them.",
		[]*kit.Button{&q.discard}, nil)
	q.tab = t
	return true
}
