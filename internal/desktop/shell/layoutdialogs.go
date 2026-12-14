package shell

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
)

// The dialogs that ask a layout's name: the first save of an Unnamed layout, Rename and Create new layout.
// A visitor's tradingview.com shows none of them and [A] wasn't measured, so their wording is TradeCraft's
// and their form the kit's, as the watchlist's name dialog (P until [A]).

// layoutNameDialog asks for a layout's name.
type layoutNameDialog struct {
	dialog     kit.Dialog
	field      kit.TextField
	cancel, ok kit.Button
	kind       layoutNameKind
	focus      bool // the field takes the keyboard at the next layout
}

func (d *layoutNameDialog) init(s *Shell) {
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary}
	d.dialog = kit.Dialog{Body: s.layoutLayoutNameDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok}
}

// askLayoutName opens the dialog that asks a layout's name for kind. The field has the name to start from,
// selected, so that typing replaces it: the layout's for Rename, none for the others.
func (s *Shell) askLayoutName(kind layoutNameKind) {
	d := &s.book.name
	if d.dialog.Body == nil {
		d.init(s)
	}
	d.kind, d.focus = kind, true
	s.book.asked = kind
	switch kind {
	case nameSaveLayout:
		d.dialog.Title, d.ok.Label = "Save layout", "Save"
		d.field.SetText("")
	case nameRenameLayout:
		d.dialog.Title, d.ok.Label = "Rename layout", "Rename"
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
		case nameRenameLayout:
			s.renameLayout(name)
		case nameNewLayout:
			s.beforeLeaving(func() { s.newLayout(name) })
		}
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	return d.field.Layout(gtx, s.th, &s.focus)
}
