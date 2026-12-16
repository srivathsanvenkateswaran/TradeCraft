package main

import (
	"image"
	"log"
	"slices"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/quit"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
)

// closeQuestion is what closing asks when a layout has changes that aren't saved, as TradingView Desktop
// asks (measurements file, section 22.2). Its titles and buttons are the bundle's; the sentences are ours.
//
//   - A tab: "Close tab?" with "Save and close" and "Close without saving". Enter saves; a layout without a
//     name can't be saved from here, and then the question has no default button.
//   - A window with such tabs (the red light, the close button of the strip on Windows, Alt+F4): "Close
//     tab?" with Cancel and "Close all".
//   - Quitting with such tabs: Cancel and "Quit anyway".
//
// Closing a window and quitting drop nothing: an unsaved layout's working copy stays in state.json as its
// draft and shows again when the layout is opened. Cancel is the default of both. Esc and a click beside
// the question close nothing.
type closeQuestion struct {
	dialog                     kit.Dialog
	cancel, save, discard, all kit.Button
	kind                       closeKind
	tab                        *deskTab // the tab it asks about, for closeOneTab
	text                       string
	th                         *kit.Theme
	answer                     closeAnswer // what was clicked, for the window's next frame
}

type closeKind uint8

const (
	closeOneTab closeKind = iota
	closeWholeWindow
	closeApp
	closeEditorTab // one tab whose indicator editor has unsaved edits (closeeditor.go)
)

type closeAnswer uint8

const (
	closeUnanswered closeAnswer = iota
	closeSaved
	closeDiscarded
	closeAll
	closeCancelled
)

// The questions' sentences.
const (
	closeTabSentence = "This tab's layout has changes that aren't saved. Closing the tab without saving drops them."
	closeManySuffix  = " They are kept as drafts and show again when the layouts are opened."
)

func manySentence(n int) string {
	if n == 1 {
		return "A tab's layout has changes that aren't saved." + closeManySuffix
	}
	return strconv.Itoa(n) + " tabs' layouts have changes that aren't saved." + closeManySuffix
}

// unsavedAlone is whether closing t would lose something: its layout has unsaved changes and no other tab
// of the app shows that layout.
func (d *desktop) unsavedAlone(t *deskTab) bool {
	if t.isPage() {
		return false
	}
	if _, unsaved := d.label(t); !unsaved {
		return false
	}
	return !d.shownElsewhere(t, t.layout)
}

// shownElsewhere is whether a tab of the app other than t shows layout id, also one on its way to another window.
func (d *desktop) shownElsewhere(t *deskTab, id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.wins {
		for _, o := range w.tabs {
			if o != t && o.page == "" && o.layout == id {
				return true
			}
		}
	}
	for o := range d.moving {
		if o != t && o.page == "" && o.layout == id {
			return true
		}
	}
	return false
}

// unsavedIn is how many layouts with unsaved changes closing would put out of sight: with a window, those
// its tabs show and no other window's tab does; with nil, those any tab shows. The tabs' layouts are read
// under d.mu, and the state after.
func (d *desktop) unsavedIn(w *deskWindow) int {
	d.mu.Lock()
	var mine []string
	elsewhere := map[string]bool{}
	for _, x := range d.wins {
		for _, t := range x.tabs {
			if t.page != "" {
				continue
			}
			if w == nil || x == w {
				mine = append(mine, t.layout)
			} else {
				elsewhere[t.layout] = true
			}
		}
	}
	d.mu.Unlock()
	seen := map[string]bool{}
	n := 0
	for _, id := range mine {
		if seen[id] || elsewhere[id] {
			continue
		}
		seen[id] = true
		unsaved := false
		d.state.View(func(st *state.State) {
			o := layouts.OpenOf(st, id)
			unsaved = o.Unsaved && !o.Autosave
		})
		if unsaved {
			n++
		}
	}
	return n
}

// quitQuestionOpen is whether the window has the quit's question open.
func (w *deskWindow) quitQuestionOpen() bool {
	q := &w.ask
	return q.kind == closeApp && q.dialog.Body != nil && q.dialog.IsOpen(&w.host)
}

// onClosing is what the window does when it is asked to close (the red light, the task bar, Alt+F4), and
// whether the close is refused. While it holds the quit's question it stays, in front: the system waits for
// that answer. With tabs that have unsaved changes it asks first.
func (w *deskWindow) onClosing() (abort bool) {
	if w.quitQuestionOpen() {
		w.h.Front()
		return true
	}
	if w.asksBeforeClosing() {
		w.askCloseWindow()
		return true
	}
	return false
}

func (w *deskWindow) openQuestion(kind closeKind, title, text string, foot []*kit.Button, def *kit.Button) {
	q := &w.ask
	if q.dialog.Body == nil {
		q.cancel = kit.Button{Label: "Cancel"}
		q.save = kit.Button{Label: "Save and close", Kind: kit.Primary}
		q.discard = kit.Button{Label: "Close without saving"}
		q.dialog = kit.Dialog{Body: w.layoutCloseQuestion}
	}
	if q.dialog.IsOpen(&w.host) {
		w.endQuestion(closeCancelled) // another question takes its place
	}
	q.dialog.Title, q.dialog.Foot, q.dialog.Default = title, foot, def
	q.kind, q.text, q.answer = kind, text, closeUnanswered
	q.dialog.Closed(layout.Context{}) // forget a dismissal of the last one
	q.dialog.Open(&w.host, nil)
	w.h.Invalidate()
}

// askClose opens the question for tab t.
func (w *deskWindow) askClose(t *deskTab) {
	q := &w.ask
	// A layout without a name can't be saved without asking for one: TradingView Desktop leaves "Save and
	// close" out when it can't save. Enter then presses nothing: the one button left drops the changes.
	named := false
	w.d.state.View(func(st *state.State) { named = layouts.OpenOf(st, t.layout).Named })
	foot, def := []*kit.Button{&q.discard}, (*kit.Button)(nil)
	if named {
		foot, def = []*kit.Button{&q.discard, &q.save}, &q.save
	}
	w.openQuestion(closeOneTab, "Close tab?", closeTabSentence, foot, def)
	q.tab = t
}

// asksBeforeClosing is whether closing the window asks first: it has tabs with unsaved changes, and it
// isn't closing by an answer already.
func (w *deskWindow) asksBeforeClosing() bool {
	return !w.gone && !w.d.quitting() && (w.d.unsavedIn(w) > 0 || w.editorsUnsaved() > 0)
}

// editorsUnsaved is how many of the window's tabs have an indicator editor with unsaved edits. It runs on the
// window's goroutine, which lays those shells out.
func (w *deskWindow) editorsUnsaved() int {
	n := 0
	for _, t := range w.tabs {
		if t.sh != nil {
			if _, unsaved := t.sh.EditorUnsaved(); unsaved {
				n++
			}
		}
	}
	return n
}

// editorsUnsavedAll is how many tabs of all windows have an editor with unsaved edits, for a quit. It runs on
// w's goroutine: w's own tabs are counted now, the other windows' as their last frame left them (editorsDirty),
// since their shells belong to their own goroutines. Their editors' text changes only in their frames.
func (d *desktop) editorsUnsavedAll(w *deskWindow) int {
	n := w.editorsUnsaved()
	d.mu.Lock()
	for _, x := range d.wins {
		if x != w && !x.dead.Load() {
			n += int(x.editorsDirty.Load())
		}
	}
	d.mu.Unlock()
	return n
}

// requestClose closes the window, after its question when it has tabs with unsaved changes.
func (w *deskWindow) requestClose() {
	if w.asksBeforeClosing() {
		w.askCloseWindow()
		return
	}
	w.closeWindow()
}

// askCloseWindow opens the question for the whole window.
func (w *deskWindow) askCloseWindow() {
	q := &w.ask
	q.all.Label, q.all.Kind = "Close all", kit.Plain
	text := manySentence(w.d.unsavedIn(w))
	if w.d.unsavedIn(w) == 0 {
		text = "The indicator editor has changes that aren't saved. Closing the window drops them."
	}
	w.openQuestion(closeWholeWindow, "Close tab?", text, []*kit.Button{&q.cancel, &q.all}, &q.cancel)
	w.h.Front() // the close may have come from the Dock or the task bar, with the window out of sight
}

// askQuit opens the question for a quit.
func (w *deskWindow) askQuit() {
	q := &w.ask
	// The quit may come while nobody sees the window: from the Dock with the app in the background or
	// hidden, with the window minimised or on another Space, or from a logout. The system holds the quit
	// until the question is answered, so the window comes in front, out of the Dock if it is there.
	w.h.Front()
	if w.quitQuestionOpen() {
		return // asked already: a second Quit keeps the question, and the answer the system waits for
	}
	q.all.Label, q.all.Kind = "Quit anyway", kit.Plain
	text := manySentence(w.d.unsavedIn(nil))
	if w.d.unsavedIn(nil) == 0 {
		text = "The indicator editor has changes that aren't saved. Quitting drops them."
	}
	w.openQuestion(closeApp, "Quit TradeCraft?", text, []*kit.Button{&q.cancel, &q.all}, &q.cancel)
}

// quitByUser is the quit hook's: ⌘Q, the Dock's Quit, a logout. With tabs that have unsaved changes the
// window that has the keyboard asks first, and the quit is held until it is answered; else the app stops. It
// runs on the main thread and doesn't block.
//
// There is one question however often the quit is asked: a second Quit brings the window that asks to the
// front, also when another window has the keyboard by then.
//
// A window's loop that doesn't take the question within quitAskLimit (it hangs) doesn't hold the quit: the
// app stops then, under the watchdog, as it would have without unsaved changes. Nothing is dropped by that.
func (d *desktop) quitByUser() {
	d.mu.Lock()
	asking := d.quitWin
	d.mu.Unlock()
	if d.quitAsking.Load() && asking != nil {
		asking.post(func() {
			if asking.quitQuestionOpen() {
				asking.h.Front()
			}
		})
		return
	}
	w := d.focused()
	if w == nil || d.quitting() {
		d.askToQuit()
		return
	}
	taken := make(chan struct{})
	w.post(func() {
		close(taken)
		switch {
		case d.quitting():
			// the quit went on without the question (quitAskLimit)
		case w.gone:
			// The window closed as the quit came. Another one asks, if there is one.
			if next := d.focused(); next != nil && next != w {
				d.quitByUser()
			} else {
				d.askToQuit()
			}
		case d.unsavedIn(nil) == 0 && d.editorsUnsavedAll(w) == 0:
			d.askToQuit()
		default:
			d.mu.Lock()
			d.quitWin = w
			d.mu.Unlock()
			d.quitAsking.Store(true)
			w.askQuit()
		}
	})
	limit := quitAskLimit
	go func() {
		select {
		case <-taken:
		case <-time.After(limit):
			log.Printf("the window didn't take the quit's question within %v: TradeCraft stops without asking", limit)
			d.askToQuit()
		}
	}()
}

// quitAskLimit is how long a window's loop may take to open the quit's question before the app stops
// without asking.
var quitAskLimit = 5 * time.Second

// endQuestion closes the question with an answer.
func (w *deskWindow) endQuestion(a closeAnswer) {
	q := &w.ask
	q.answer = a
	if q.dialog.IsOpen(&w.host) {
		q.dialog.Close(&w.host)
	}
	if q.kind == closeApp {
		if a == closeCancelled && w.d.quitAsking.Load() {
			quit.Cancel() // the system is waiting for the quit it was told would come later
		}
		w.d.quitAsking.Store(false)
		w.d.mu.Lock()
		w.d.quitWin = nil
		w.d.mu.Unlock()
	}
	if a == closeCancelled {
		q.answer, q.tab = closeUnanswered, nil
	}
	w.h.Invalidate()
}

// layoutCloseQuestion is the question's body: the sentence. It notes a click on a button for the window's
// next frame, which does it.
func (w *deskWindow) layoutCloseQuestion(gtx layout.Context) layout.Dimensions {
	q := &w.ask
	switch {
	case q.save.Clicked(gtx):
		w.endQuestion(closeSaved)
	case q.discard.Clicked(gtx):
		w.endQuestion(closeDiscarded)
	case q.all.Clicked(gtx):
		w.endQuestion(closeAll)
	case q.cancel.Clicked(gtx):
		w.endQuestion(closeCancelled)
	}
	if q.th == nil {
		return layout.Dimensions{}
	}
	pad := gtx.Dp(unit.Dp(20))
	tgtx := gtx
	tgtx.Constraints.Min = image.Point{}
	tgtx.Constraints.Max.X = max(gtx.Constraints.Max.X-2*pad, 0)
	defer op.Offset(image.Pt(pad, 0)).Push(gtx.Ops).Pop()
	d := q.th.Wrapped(tgtx, q.text, kit.Roomy, q.th.Text)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y+pad)}
}

// closeQuestionEvents does what the question was answered with. A question that was dismissed (Esc, its
// close button, a click beside it) is a Cancel.
func (w *deskWindow) closeQuestionEvents() {
	q := &w.ask
	if q.dialog.Body != nil && q.dialog.Closed(layout.Context{}) && q.answer == closeUnanswered {
		w.endQuestion(closeCancelled)
		return
	}
	if q.answer == closeUnanswered {
		return
	}
	answer, t := q.answer, q.tab
	q.answer, q.tab = closeUnanswered, nil
	switch answer {
	case closeAll:
		if q.kind == closeApp {
			w.d.askToQuit()
		} else {
			w.closeWindow()
		}
	case closeSaved, closeDiscarded:
		i := slices.Index(w.tabs, t)
		if i < 0 {
			return // the tab went another way meanwhile
		}
		if q.kind == closeEditorTab {
			w.closeTabNow(i) // the editor's text goes with the tab; the layout is as it was
			return
		}
		id, now := t.layout, time.Now()
		w.d.state.Update(shell.Origin, func(st *state.State) {
			if answer == closeSaved {
				layouts.Save(st, id, now)
			} else {
				layouts.Discard(st, id)
			}
		})
		if w.asksAboutEditor(t) {
			return // the layout is answered for; the editor's text asks next
		}
		w.closeTabNow(i)
	}
}
