package shell

import (
	"image"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
)

// Deleting an alert asks first, as tradingview.com does from a row's bin, the row's menu and the bin of a
// line's label (measurements 50.2): "Delete this alert?", what goes, Cancel and a red Delete. Emptying the
// log asks in the same dialog (P: TradingView's wasn't seen).

// alDelete is the dialog and what it asks about.
type alDelete struct {
	dialog     kit.Dialog
	cancel, ok kit.Button
	text       string
	do         func()
}

// alAsk opens the dialog with a title, a sentence and the red button's word; do runs when that is pressed.
func (s *Shell) alAsk(title, text, ok string, do func()) {
	d := &s.alertsOf().del
	if d.dialog.Body == nil {
		d.cancel = kit.Button{Label: "Cancel"}
		d.ok = kit.Button{Kind: kit.Danger, Solid: true}
		// Enter is Cancel: a key held a moment too long deletes nothing.
		d.dialog = kit.Dialog{Body: s.alLayoutAsk, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.cancel}
	}
	d.dialog.Title, d.ok.Label, d.text, d.do = title, ok, text, do
	d.dialog.Open(&s.host, nil)
}

// alAskDelete asks before the alert with the id is deleted.
func (s *Shell) alAskDelete(id string) {
	a, found := s.alertsOf().alertByID(id)
	if !found {
		return
	}
	s.alAsk("Delete this alert?", `Doing this will permanently delete your "`+alertSummary(&a)+`" alert.`, "Delete",
		func() { s.removeAlert(id) })
}

// alAskClearLog asks before the log is emptied.
func (s *Shell) alAskClearLog() {
	if !s.alCanClearLog() || len(s.alertsOf().log) == 0 {
		return
	}
	s.alAsk("Clear the alert log?", "Doing this will permanently delete every entry of the log. Your alerts stay.", "Clear", s.alClearLog)
}

// alLayoutAsk is the dialog's body: the sentence, 16 sp.
func (s *Shell) alLayoutAsk(gtx layout.Context) layout.Dimensions {
	d := &s.alertsOf().del
	switch {
	case d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx):
		if d.do != nil {
			d.do()
		}
		d.dialog.Close(&s.host)
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	dims := s.th.Wrapped(gtx, d.text, kit.Large, s.th.Text)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y)}
}
