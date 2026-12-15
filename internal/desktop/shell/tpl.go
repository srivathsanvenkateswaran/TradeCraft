package shell

import (
	"image"
	"strings"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
)

// What the three kinds of template share (PR 9): a name that is the user's text, and the dialog that asks
// for it. The kinds' own files are indtemplates.go, drawtemplates.go and charttemplates.go.

// templateNameMost is the longest a template's name may be, in characters (P: TradingView's limit wasn't
// read).
const templateNameMost = 64

// templateName is name as a template keeps it: trimmed, cut to templateNameMost characters, any Unicode,
// otherwise as typed. ok is false for a name that is empty after trimming.
func templateName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > templateNameMost {
		name = string([]rune(name)[:templateNameMost])
		name = strings.TrimSpace(name)
	}
	return name, name != ""
}

// templateDialog asks for a template's name: one text field and, for an indicator template, the two
// boxes that say what it remembers. A name that a template of the kind has already isn't refused: the
// dialog says it is taken and Ok replaces that template (P: [A] wasn't measured).
type templateDialog struct {
	dialog           kit.Dialog
	field            kit.TextField
	symbol, interval kit.Checkbox
	cancel, ok       kit.Button

	boxes bool  // the two boxes show
	focus bool  // the field takes the keyboard at the next layout
	slot  *slot // the chart it was opened for (closeDialogsOf)
	// taken is whether a template of that name is there already; done saves under the name.
	taken func(name string) bool
	done  func(name string, symbol, interval bool)
	// verb is Ok's label for a name that is free, and replace for one that is taken.
	verb string
	// refuse is a dialog that can't replace: a taken name is refused and Ok stays off (a rename).
	refuse bool
}

// Lengths of the dialog, in dp (P).
const (
	templateBoxGap  unit.Dp = 12
	templateNoteGap unit.Dp = 8
)

func (s *Shell) initTemplateDialog() {
	d := &s.tpl.name
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary}
	d.symbol.Label, d.interval.Label = "Remember symbol", "Remember interval"
	d.field.Placeholder = "Template name"
	d.dialog = kit.Dialog{Body: s.layoutTemplateDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok}
}

// askTemplateName opens the dialog under title for the chart the shell works on. boxes shows the two
// checkboxes, start is the name the field has, selected, and symbol and interval are the boxes' start.
func (s *Shell) askTemplateName(title, verb, start string, boxes bool, taken func(string) bool, done func(name string, symbol, interval bool)) {
	d := &s.tpl.name
	if d.dialog.Body == nil {
		s.initTemplateDialog()
	}
	d.dialog.Title, d.verb = title, verb
	d.boxes, d.focus, d.slot, d.taken, d.done, d.refuse = boxes, true, s.slot, taken, done, false
	d.symbol.Value, d.interval.Value = false, true
	d.field.SetText(start)
	d.field.SelectAll()
	d.dialog.Open(&s.host, nil)
}

// closeTemplateDialog closes the dialog when it was opened for sl's chart.
func (s *Shell) closeTemplateDialog(sl *slot) {
	d := &s.tpl.name
	if d.dialog.Body != nil && d.slot == sl && d.dialog.IsOpen(&s.host) {
		d.dialog.Close(&s.host)
	}
}

// layoutTemplateDialog is the dialog's body: the field, the note about a taken name and the boxes. The main
// button is off while the name is empty, and Enter in the field presses it.
func (s *Shell) layoutTemplateDialog(gtx layout.Context) layout.Dimensions {
	d, th := &s.tpl.name, s.th
	if d.focus {
		d.focus = false
		d.field.Focus(gtx)
	}
	name, ok := templateName(d.field.Text())
	taken := ok && d.taken != nil && d.taken(name)
	label := d.verb
	if taken && !d.refuse {
		label = "Replace"
	}
	usable := ok && !(taken && d.refuse)
	if d.ok.Label != label || d.ok.Disabled == usable {
		d.ok.Label, d.ok.Disabled = label, !usable
		gtx.Execute(op.InvalidateCmd{}) // the foot is laid out before the body
	}
	d.symbol.Changed(gtx)
	d.interval.Changed(gtx)
	_, entered := d.field.Submitted(gtx)
	switch {
	case d.field.Escaped(gtx), d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case (d.ok.Clicked(gtx) || entered) && usable:
		done, sym, tf, sl := d.done, d.symbol.Value && d.boxes, d.interval.Value && d.boxes, d.slot
		d.dialog.Close(&s.host)
		if done != nil {
			if !s.onSlot(sl, func() { done(name, sym, tf) }) {
				done(name, sym, tf)
			}
		}
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	dp := gtx.Dp
	y := d.field.Layout(gtx, th, &s.focus).Size.Y
	if taken {
		y += dp(templateNoteGap)
		t := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		note := "A template has that name. Ok replaces it."
		if d.refuse {
			note = "A template has that name. Pick another."
		}
		y += th.Wrapped(gtx, note, kit.Body, th.Muted).Size.Y
		t.Pop()
	}
	if d.boxes {
		for _, c := range []*kit.Checkbox{&d.symbol, &d.interval} {
			y += dp(templateBoxGap)
			t := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			y += c.Layout(gtx, th).Size.Y
			t.Pop()
		}
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y)}
}

// templates is what the three kinds of template keep in the shell.
type templates struct {
	name templateDialog
	ind  indTemplateMenu
}
