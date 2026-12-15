package shell

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// The dialogs that ask a layout's name: the first save of an Unnamed layout, Rename and Create new layout.
// Rename is measured (35.2): 480 wide, titled "Rename chart layout", a label "New layout name" over the field,
// Cancel and Rename. The first-save and Create new layout dialogs weren't reachable, so their wording is
// TradeCraft's and their form the same (P).

// nameDialogWidth is the name dialogs' width (35.2).
const nameDialogWidth = 480

// nameLabelGap is from the label to the field (P).
const nameLabelGap = 8

// layoutNameDialog asks for a layout's name.
type layoutNameDialog struct {
	dialog     kit.Dialog
	field      kit.TextField
	cancel, ok kit.Button
	kind       layoutNameKind
	focus      bool   // the field takes the keyboard at the next layout
	then       func() // what a first save goes on with once the layout is named: the leaving question's Save
}

func (d *layoutNameDialog) init(s *Shell) {
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary}
	d.dialog = kit.Dialog{Width: nameDialogWidth, Body: s.layoutLayoutNameDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok}
}

// askLayoutName opens the dialog that asks a layout's name for kind. The field has the name to start from,
// selected, so that typing replaces it: the layout's for Rename, none for the others.
func (s *Shell) askLayoutName(kind layoutNameKind) {
	d := &s.book.name
	if d.dialog.Body == nil {
		d.init(s)
	}
	d.kind, d.focus, d.then = kind, true, nil
	s.book.asked = kind
	switch kind {
	case nameSaveLayout:
		d.dialog.Title, d.ok.Label = "Save layout", "Save"
		d.field.SetText("")
	case nameRenameLayout:
		d.dialog.Title, d.ok.Label = "Rename chart layout", "Rename"
		name := ""
		if o := s.shownLayout(); o.Named {
			name = o.Name
		}
		d.field.SetText(name)
	case nameNewLayout:
		d.dialog.Title, d.ok.Label = "Create new layout", "Create"
		d.field.SetText("")
	}
	d.dialog.Open(&s.host, &s.book.button.more.Button)
}

// layoutLayoutNameDialog is the dialog's body: the field. The main button is off while the name is empty,
// and Enter in the field presses it.
func (s *Shell) layoutLayoutNameDialog(gtx layout.Context) layout.Dimensions {
	d := &s.book.name
	if d.focus {
		d.focus = false
		d.field.Focus(gtx)
	}
	name := strings.TrimSpace(d.field.Text())
	if empty := name == ""; d.ok.Disabled != empty {
		// The foot is laid out before the body: it shows the button as it is now in the next frame.
		d.ok.Disabled = empty
		gtx.Execute(op.InvalidateCmd{})
	}
	_, entered := d.field.Submitted(gtx)
	switch {
	case d.field.Escaped(gtx), d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case (d.ok.Clicked(gtx) || entered) && name != "":
		d.dialog.Close(&s.host)
		switch d.kind {
		case nameSaveLayout:
			s.saveLayoutAs(name)
			if then := d.then; then != nil {
				d.then = nil
				then()
			}
		case nameRenameLayout:
			s.renameLayout(name)
		case nameNewLayout:
			s.beforeLeaving(func() { s.newLayout(name) })
		}
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	if d.kind != nameRenameLayout {
		return d.field.Layout(gtx, s.th, &s.focus)
	}
	// "New layout name" over the field, in the muted colour (35.2).
	label := s.th.Label(gtx, "New layout name", kit.Roomy, s.th.Muted)
	y := label.Size.Y + gtx.Dp(nameLabelGap)
	t := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	f := d.field.Layout(gtx, s.th, &s.focus)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(f.Size.X, y+f.Size.Y)}
}

// The question before the shell leaves a layout with changes that aren't saved: autosave is off and its
// draft differs (decision 13). Each layout has its own draft, so the question is about this shell's layout
// only. Its buttons are TradingView's likely three, Save, Don't save and Cancel, its sentence ours (P until
// [A]). Save is layouts.Save and Don't save layouts.Discard, each in the same update as the opening.

// leaveQuestion asks before the shell leaves its layout.
type leaveQuestion struct {
	dialog                kit.Dialog
	cancel, discard, save kit.Button
	then                  func() // what leaves the layout, once answered
	id                    string // the layout it asks about
}

// close closes the question without an answer: the shell has left the layout it asked about.
func (q *leaveQuestion) close(s *Shell) {
	if q.dialog.Body != nil && q.dialog.IsOpen(&s.host) {
		q.dialog.Close(&s.host)
	}
	q.then = nil
}

// layoutElsewhere is whether another tab shows the shell's layout (Config.LayoutElsewhere).
func (s *Shell) layoutElsewhere() bool {
	return s.cfg.LayoutElsewhere != nil && s.layoutID != "" && s.cfg.LayoutElsewhere(s.layoutID)
}

func (q *leaveQuestion) init(s *Shell) {
	q.cancel = kit.Button{Label: "Cancel"}
	q.discard = kit.Button{Label: "Don't save"}
	q.save = kit.Button{Label: "Save", Kind: kit.Primary}
	q.dialog = kit.Dialog{Body: s.layoutLeaveQuestion, Foot: []*kit.Button{&q.cancel, &q.discard, &q.save}, Default: &q.save}
}

// beforeLeaving runs then, which leaves the shell's layout for another: at once while nothing is unsaved,
// else once the question is answered with Save or Don't save. Cancel stays. Nothing is asked while another tab shows the
// layout: the draft stays, and that tab with it, as when a tab closes.
func (s *Shell) beforeLeaving(then func()) {
	o := s.shownLayout()
	if !o.Unsaved || o.Autosave || s.layoutElsewhere() {
		then()
		return
	}
	q := &s.book.question
	if q.dialog.Body == nil {
		q.init(s)
	}
	q.then, q.id = then, s.layoutID
	q.dialog.Title = `Save the changes to "` + o.Name + `"?`
	q.dialog.Open(&s.host, nil)
}

// layoutLeaveQuestion is the question's body, which is empty: the title asks, and the foot's buttons answer.
func (s *Shell) layoutLeaveQuestion(gtx layout.Context) layout.Dimensions {
	q := &s.book.question
	answer := func(leave func(st *state.State, id string, now time.Time)) {
		q.dialog.Close(&s.host)
		then, id := q.then, q.id
		q.then = nil
		if then == nil || id != s.layoutID {
			return // the window is on another layout by now
		}
		s.book.leave = func(st *state.State, now time.Time) { leave(st, id, now) }
		then()
		s.book.leave = nil // an action that left nothing, as opening a layout that is gone
	}
	save := q.save.Clicked(gtx)
	switch {
	case q.cancel.Clicked(gtx):
		q.dialog.Close(&s.host)
		q.then = nil
	case q.discard.Clicked(gtx):
		elsewhere := s.layoutElsewhere() // a tab that came to the layout while the question was open
		answer(func(st *state.State, id string, _ time.Time) {
			if !elsewhere {
				layouts.Discard(st, id)
			}
		})
	case save && !s.shownLayout().Named:
		// An Unnamed layout's first save asks for its name, and the leaving goes on once it has one.
		q.dialog.Close(&s.host)
		then := q.then
		q.then = nil
		s.askLayoutName(nameSaveLayout)
		s.book.name.then = then
	case save:
		answer(func(st *state.State, id string, now time.Time) { layouts.Save(st, id, now) })
	}
	return layout.Dimensions{}
}
