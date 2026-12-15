package main

import (
	"image"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
)

// closeQuestion is TradingView Desktop's "Close tab?": what closing a tab asks when its layout has changes
// that aren't saved. Its title and its buttons, "Save and close" and "Close without saving", are the
// bundle's (measurements file, section 22.2); the sentence is ours. Esc and a click beside it close nothing.
type closeQuestion struct {
	dialog        kit.Dialog
	save, discard kit.Button
	tab           *deskTab // the tab it asks about
	th            *kit.Theme
	answer        closeAnswer // what was clicked, for the window's next frame
}

type closeAnswer uint8

const (
	closeUnanswered closeAnswer = iota
	closeSaved
	closeDiscarded
)

// closeSentence is the question's body.
const closeSentence = "This tab's layout has changes that aren't saved. Closing the tab without saving drops them."

// unsavedAlone is whether closing t would lose something: its layout has unsaved changes and no other tab
// of the app shows that layout.
func (d *desktop) unsavedAlone(t *deskTab) bool {
	if _, unsaved := d.label(t); !unsaved {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.wins {
		for _, o := range w.tabs {
			if o != t && o.layout == t.layout {
				return false
			}
		}
	}
	return true
}

// askClose opens the question for tab t.
func (w *deskWindow) askClose(t *deskTab) {
	q := &w.ask
	if q.dialog.Body == nil {
		q.save = kit.Button{Label: "Save and close"}
		q.discard = kit.Button{Label: "Close without saving", Kind: kit.Primary}
		q.dialog = kit.Dialog{Title: "Close tab?", Body: w.layoutCloseQuestion, Default: &q.discard}
	}
	// A layout without a name can't be saved without asking for one: TradingView Desktop leaves "Save and
	// close" out when it can't save.
	named := false
	w.d.state.View(func(st *state.State) { named = layouts.OpenOf(st, t.layout).Named })
	q.dialog.Foot = []*kit.Button{&q.discard}
	if named {
		q.dialog.Foot = []*kit.Button{&q.save, &q.discard}
	}
	q.tab, q.answer = t, closeUnanswered
	q.dialog.Open(&w.host, nil)
}

// layoutCloseQuestion is the question's body: the sentence. It notes a click on a button for the window's
// next frame, which closes the tab.
func (w *deskWindow) layoutCloseQuestion(gtx layout.Context) layout.Dimensions {
	q := &w.ask
	switch {
	case q.save.Clicked(gtx):
		q.answer = closeSaved
	case q.discard.Clicked(gtx):
		q.answer = closeDiscarded
	}
	if q.answer != closeUnanswered {
		q.dialog.Close(&w.host)
		w.h.Invalidate()
	}
	if q.th == nil {
		return layout.Dimensions{}
	}
	pad := gtx.Dp(unit.Dp(20))
	tgtx := gtx
	tgtx.Constraints.Min = image.Point{}
	tgtx.Constraints.Max.X = max(gtx.Constraints.Max.X-2*pad, 0)
	defer op.Offset(image.Pt(pad, 0)).Push(gtx.Ops).Pop()
	d := q.th.Wrapped(tgtx, closeSentence, kit.Roomy, q.th.Text)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y+pad)}
}

// closeQuestionEvents does what the question was answered with: saves the layout's working copy or drops
// it, in one update, and closes the tab.
func (w *deskWindow) closeQuestionEvents() {
	q := &w.ask
	if q.answer == closeUnanswered {
		return
	}
	answer, t := q.answer, q.tab
	q.answer, q.tab = closeUnanswered, nil
	i := slices.Index(w.tabs, t)
	if i < 0 {
		return // the tab went another way meanwhile
	}
	id, now := t.layout, time.Now()
	w.d.state.Update(shell.Origin, func(st *state.State) {
		if answer == closeSaved {
			layouts.Save(st, id, now)
		} else {
			layouts.Discard(st, id)
		}
	})
	w.closeTabNow(i)
}
