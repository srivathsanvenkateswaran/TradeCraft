package shell

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/state"
)

// The watchlist's dialogs. tradingview.com shows a visitor without an account none of them, so their
// wording is TradeCraft's and their form the kit's.

// nameKind is what the dialog with a name's field is for.
type nameKind uint8

const (
	nameNew     nameKind = iota // a new, empty list
	nameCopy                    // a new list with the symbols of another
	nameRename                  // another name for a list
	nameSection                 // a section of a list, after the entry after (wlsections.go)
)

// nameDialog asks for a list's name.
type nameDialog struct {
	dialog     kit.Dialog
	field      kit.TextField
	cancel, ok kit.Button
	kind       nameKind
	list       string // the list that is renamed or copied, or that a section goes into
	after      string // the entry a section goes after
	focus      bool   // the field takes the keyboard at the next layout
	// free is whether the field's name can be used, as of when the field last changed; unchecked is
	// whether it has to be looked up without a change, as after the dialog opened.
	free, unchecked bool
}

func (d *nameDialog) init(s *Shell) {
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary}
	d.dialog = kit.Dialog{Body: s.layoutNameDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok}
}

// open opens the dialog for kind; list is the list that is renamed or copied. The field has the name to
// start from, selected, so that typing replaces it.
func (d *nameDialog) open(s *Shell, kind nameKind, list string) {
	d.kind, d.list, d.focus, d.unchecked = kind, list, true, true
	switch kind {
	case nameNew:
		d.dialog.Title, d.ok.Label = "Create new list", "Create"
		d.field.SetText("")
	case nameCopy:
		d.dialog.Title, d.ok.Label = "Make a copy", "Create"
		d.field.SetText(list + " copy")
	case nameRename:
		d.dialog.Title, d.ok.Label = "Rename list", "Rename"
		d.field.SetText(list)
	}
	d.dialog.Open(&s.host, &s.watchlist.name.Button)
}

// layoutNameDialog is the dialog's body: the field. The main button is off while the name is empty or
// taken, and Enter in the field presses it.
func (s *Shell) layoutNameDialog(gtx layout.Context) layout.Dimensions {
	d := &s.watchlist.named
	if d.focus {
		d.focus = false
		d.field.Focus(gtx)
	}
	// The name is looked up when the field changed, not in every frame; a list that a browser tab makes
	// meanwhile is caught by the change itself, which checks again.
	name := strings.TrimSpace(d.field.Text())
	if d.field.Changed(gtx) || d.unchecked {
		d.unchecked = false
		name = strings.TrimSpace(d.field.Text())
		s.cfg.State.View(func(st *state.State) {
			lists := st.Watchlists
			if lists == nil {
				lists = watch.Default()
			}
			d.free = listNameFree(lists, name) || d.kind == nameSection && name != ""
		})
	}
	free := d.free
	if d.ok.Disabled == free {
		// The foot is laid out before the body: it shows the button as it is now in the next frame.
		d.ok.Disabled = !free
		gtx.Execute(op.InvalidateCmd{})
	}
	_, entered := d.field.Submitted(gtx)
	switch {
	case d.field.Escaped(gtx), d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case (d.ok.Clicked(gtx) || entered) && free:
		d.dialog.Close(&s.host)
		switch d.kind {
		case nameNew:
			s.newList(name, "")
		case nameCopy:
			s.newList(name, d.list)
		case nameRename:
			s.renameList(d.list, name)
		case nameSection:
			s.addSection(d.list, name, d.after)
		}
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	return d.field.Layout(gtx, s.th, &s.focus)
}

// confirmKind is what the dialog that asks before a list loses something is for.
type confirmKind uint8

const (
	confirmDelete confirmKind = iota
	confirmClear
)

// confirmDialog asks before a list is deleted or emptied.
type confirmDialog struct {
	dialog     kit.Dialog
	cancel, ok kit.Button
	kind       confirmKind
	list       string
}

func (d *confirmDialog) init(s *Shell) {
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Danger}
	// Enter is Cancel: a key held a moment too long loses no list.
	d.dialog = kit.Dialog{Body: s.layoutConfirmDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.cancel}
}

func (d *confirmDialog) open(s *Shell, kind confirmKind, list string) {
	d.kind, d.list = kind, list
	switch kind {
	case confirmDelete:
		d.dialog.Title, d.ok.Label = `Delete the list "`+list+`"?`, "Delete"
	case confirmClear:
		d.dialog.Title, d.ok.Label = `Clear the list "`+list+`"?`, "Clear"
	}
	d.dialog.Open(&s.host, &s.watchlist.name.Button)
}

// layoutConfirmDialog is the dialog's body, which is empty: the title asks, and the foot's buttons answer.
func (s *Shell) layoutConfirmDialog(gtx layout.Context) layout.Dimensions {
	d := &s.watchlist.confirm
	switch {
	case d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx):
		d.dialog.Close(&s.host)
		switch d.kind {
		case confirmDelete:
			s.deleteList(d.list)
		case confirmClear:
			s.clearList(d.list)
		}
	}
	return layout.Dimensions{}
}
