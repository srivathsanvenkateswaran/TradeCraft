package shell

import (
	"image"
	"image/color"
	"sync/atomic"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// The text box on the chart (measurements 25.4, 30.5 and 30.6): text is typed where it will stand. The chart
// says with a DrawText where a drawing's text goes; the shell lays a kit text field of several lines out
// there, with no line and no fill, in the text's colour and size, and draws the drawing through
// Chart.Override with its text left out (drawings.Drawing.Typing), which the box shows. Because it is a
// real text field, the window's FocusSet keeps every shortcut away while it is open, and ⌫ deletes a letter.
//
// The box ends with its text kept on a click elsewhere, Esc, a change of symbol, interval or chart type, the
// window losing the keyboard, undo, and the text's place going out of view. Then it writes once: a new
// drawing with a text is two undo entries, "create text" and "change text text", as TradingView's stack has
// them; an existing one whose text changed is "change <name> text"; nothing else writes. A new drawing left
// empty isn't written; one left empty with Esc stays on the chart, selected and unwritten, until it is
// deselected (30.5).

// textBox is the open box. There is at most one.
type textBox struct {
	open    bool
	id, sym string        // the drawing's, and the symbol it is on
	pending bool          // the drawing has no saved form yet: a Text or a Note just placed
	raw     state.Drawing // the drawing as it was when the box opened; a pending one without a text
	was     string        // its text then
	field   *kit.TextField
	focus   bool            // the field is to get the keyboard at its next Layout
	fresh   bool            // opened in this frame: the chart's layer hasn't drawn the drawing as typed yet
	rect    image.Rectangle // where the text goes, in px of the chart, as the chart last said
	size    image.Point     // the field's, as last laid out
	clip    image.Rectangle // what of it is shown, in px of the window: the plot of the drawing's pane
	// release is a field that was closed and may still have the keyboard: the next frame takes it back.
	release *kit.TextField
	// left is a new drawing whose box Esc closed while it was empty: it stays on the chart, selected, with its
	// placeholder, through the chart's override, and isn't written; deselected, it goes (30.5).
	left *state.Drawing
	// blurred is set by Shell.Blur, which may be called between frames: the window lost the keyboard.
	blurred atomic.Bool
}

// textPlaceholder is what an empty box shows, at half the text's opacity (25.4).
const textPlaceholder = "Add text"

// openTextBox opens the box over the text of the drawing of a DrawText, focused. A box open for another
// drawing ends first, with its text kept. A drawing that isn't new and that the state hasn't any more gets
// none.
func (s *Shell) openTextBox(e chart.DrawingEvent) {
	b := &s.text
	if b.open && b.id == e.ID {
		return
	}
	s.closeTextBox(true)
	raw, pending := e.Drawing, e.Pending
	if b.left != nil && b.left.ID != nil && *b.left.ID == e.ID {
		raw, pending, b.left = *b.left, true, nil
	}
	if e.Pending {
		// A new drawing is an edit, "create text" on TradingView's stack, even before it is written: what
		// could be redone can't be any more.
		s.undos.EndRedo()
	}
	if !pending {
		i := indexOf(s.shown.Drawings, e.ID)
		if i < 0 {
			return
		}
		raw = s.shown.Drawings[i] // the state's, which may be newer than the chart's copy
	}
	d, ok := drawings.Decode(raw)
	if !ok {
		return
	}
	st := d.Style()
	col, size := st.Text, st.FontSize
	if st.BrowserText { // the browser's Text: white 13 px on a box in its colour, which stays while it is typed
		col, size = color.NRGBA{0xff, 0xff, 0xff, 0xff}, 13
	}
	b.open, b.id, b.sym, b.pending, b.raw, b.was = true, e.ID, s.shown.Symbol, pending, raw, d.Text()
	b.field = &kit.TextField{Lines: true, Placeholder: textPlaceholder, Color: col, TextSize: unit.Sp(size)}
	b.field.SetText(d.Text())
	b.focus, b.fresh, b.rect = true, true, e.Rect
	s.showTyping()
}

// showTyping has the chart draw the box's drawing with the text typed so far, which it leaves out.
func (s *Shell) showTyping() {
	b := &s.text
	raw := b.raw
	raw.Text = textOrNil(b.field.Text())
	if d, ok := drawings.Decode(raw); ok {
		d.Typing = true
		s.chart.Override(d)
	}
}

// textOrNil is a drawing's text key: none for no text.
func textOrNil(t string) *string {
	if t == "" {
		return nil
	}
	return &t
}

// closeTextBox ends the box, and with keep writes what it changed on the symbol it was opened on.
func (s *Shell) closeTextBox(keep bool) {
	sym := s.text.sym
	s.endTextBox(keep, func(steps ...step) { s.editStepsOn(sym, s.update, steps...) })
}

// endTextBox ends the box and, with keep, gives edit the steps of what it changed: for a new drawing with a
// text, its creation and then its text; for an existing one, its text when that changed. A new drawing left
// empty goes from the chart, written nowhere.
func (s *Shell) endTextBox(keep bool, edit func(steps ...step)) {
	b := &s.text
	if !b.open {
		return
	}
	b.open, b.release = false, b.field
	text := b.field.Text()
	s.chart.ClearOverride()
	if !keep {
		return
	}
	id, name := b.id, toolName(b.raw)
	change := step{"change " + name + " text", func(list []state.Drawing) []state.Drawing {
		if i := indexOf(list, id); i >= 0 {
			list[i].Text = textOrNil(text)
		}
		return list
	}}
	switch {
	case b.pending && text == "":
		s.deselect(id)
	case b.pending:
		draft := b.raw
		draft.Text = nil
		edit(step{"create " + name, func(list []state.Drawing) []state.Drawing { return append(list, draft) }}, change)
	case text != b.was:
		edit(change)
	}
}

// deselect takes the selection from drawing id, if it has it.
func (s *Shell) deselect(id string) {
	if sel, _ := s.chart.Selected(); sel == id {
		s.chart.Select("")
	}
}

// leaveEmptyText is Esc in the empty box of a new drawing: the box closes, and the drawing stays on the chart,
// selected, with its placeholder, unwritten (30.5).
func (s *Shell) leaveEmptyText() {
	b := &s.text
	b.open, b.release = false, b.field
	raw := b.raw
	b.left = &raw
	if d, ok := drawings.Decode(raw); ok {
		s.chart.Override(d)
	}
}

// dropLeftText takes a new drawing left empty with Esc from the chart.
func (s *Shell) dropLeftText() {
	b := &s.text
	if b.left == nil {
		return
	}
	id := ""
	if b.left.ID != nil {
		id = *b.left.ID
	}
	b.left = nil
	s.chart.ClearOverride()
	s.deselect(id)
}

// moveLeftText is a drag of a new drawing left empty with Esc, which isn't written: it is drawn where it was
// dragged to, still unwritten. It is false for a drag of any other drawing.
func (s *Shell) moveLeftText(e chart.DrawingEvent) bool {
	b := &s.text
	if b.left == nil || b.left.ID == nil || *b.left.ID != e.ID {
		return false
	}
	raw := e.Drawing
	b.left = &raw
	if d, ok := drawings.Decode(raw); ok {
		s.chart.Override(d)
	}
	return true
}

// textSelected is a change of the chart's selection to id: another drawing, or none, ends the box, and takes
// a new drawing left empty away.
func (s *Shell) textSelected(id string) {
	b := &s.text
	if b.open && id != b.id {
		s.closeTextBox(true)
	}
	if b.left != nil && (b.left.ID == nil || *b.left.ID != id) {
		s.dropLeftText()
	}
}

// endTextForView ends the box with its text kept, and drops a new drawing left empty, before the chart shows
// another symbol, interval or type (overview, decision 18). It is called in sync, which mustn't sync again:
// the text is written to the box's own symbol without that, and the state's change is synced in the next
// frame.
func (s *Shell) endTextForView() {
	s.keepOpenText()
	s.dropLeftText()
}

// keepOpenText ends the box with its text kept and without a sync: for endTextForView, and for a shell that closes
// or whose tab is hidden, which lays out no frame that would end it (layoutTextBox).
func (s *Shell) keepOpenText() {
	s.within(s.cur(), func() { // the box is on the active chart
		sym := s.text.sym
		s.endTextBox(true, func(steps ...step) {
			s.editStepsOn(sym, func(fn func(st *state.State)) { s.cfg.State.Update(Origin, fn) }, steps...)
		})
	})
}

// textLeaving ends the box with its text kept in the layout the shell is leaving, inside the update st that opens,
// creates or copies into another, before the shell is bound to that one.
func (s *Shell) textLeaving(st *state.State) {
	s.within(s.cur(), func() {
		sym := s.text.sym
		s.endTextBox(true, func(steps ...step) {
			s.editStepsOn(sym, func(fn func(st *state.State)) { fn(st) }, steps...)
		})
		s.dropLeftText()
	})
}

// textLeft ends a box that is still open after the shell left its layout, which another window deleted: the shell is
// bound to the one opened instead by now. The text of a global drawing is written as ever. One of the layout's
// or of the chart's own went with them, so its text is dropped, and a toast says so if any was typed. It runs in a
// sync (leaveLayout), as endTextForView does.
func (s *Shell) textLeft() {
	b := &s.text
	global := false
	if b.open {
		s.cfg.State.View(func(st *state.State) {
			if b.pending {
				global = scopeOfSetting(st) == scopeGlobal
				return
			}
			list, _ := st.Drawings.Get(b.sym)
			global = indexOf(list, b.id) >= 0
		})
		if !global && b.field.Text() != b.was {
			s.Toast(droppedEdit, kit.Failure, 0)
		}
	}
	if global {
		s.keepOpenText()
	}
	s.within(s.cur(), func() {
		if b.open {
			s.endTextBox(false, nil)
			s.deselect(b.id)
		}
		s.dropLeftText()
	})
}

// layoutTextBox lays the box out over the chart, where the chart last drew the drawing's text, and ends it
// when the field lost the keyboard, Esc was pressed in it, the window lost the keyboard, or the text's place
// went out of view. The chart is at the regions' chart rectangle.
func (s *Shell) layoutTextBox(gtx layout.Context) {
	b := &s.text
	blurred := b.blurred.Swap(false)
	if f := b.release; f != nil {
		b.release = nil
		if f.Focused(gtx) {
			gtx.Execute(key.FocusCmd{})
		}
	}
	if !b.open {
		return
	}
	f := b.field
	if blurred {
		s.closeTextBox(true)
		return
	}
	if b.focus {
		b.focus = false
		f.Focus(gtx)
		f.SetText(f.Text()) // the caret at the end, nothing selected
	}
	if f.Escaped(gtx) {
		if b.pending && f.Text() == "" {
			s.leaveEmptyText()
		} else {
			s.closeTextBox(true)
		}
		return
	}
	if f.Blurred(gtx) {
		// The keyboard went to something else of the window. A click on the chart ends the box before this, by
		// the chart's selection; this is a press elsewhere, such as on the header's Undo. A new drawing left
		// empty then stays as Esc leaves it, so that Undo's release takes it away and nothing else.
		if b.pending && f.Text() == "" {
			s.leaveEmptyText()
		} else {
			s.closeTextBox(true)
		}
		return
	}
	if f.Changed(gtx) {
		// The chart has drawn this frame already: the next one draws the drawing with the text as typed.
		s.showTyping()
		gtx.Execute(op.InvalidateCmd{})
	}
	if r, ok := s.chart.TextRect(b.id); ok {
		b.rect = r
	} else if !b.fresh {
		s.closeTextBox(true) // out of view
		return
	}
	b.fresh = false
	// The field doesn't wrap, as the drawn text doesn't, and what goes past the plot of the drawing's pane is
	// cut off there, as the drawing's text is.
	cr := s.rect
	b.clip = s.chart.DrawingPlot(b.id).Add(cr.Min).Intersect(cr)
	defer clip.Rect(b.clip).Push(gtx.Ops).Pop()
	// The field's text starts 1 dp in, after half of its caret.
	at := cr.Min.Add(b.rect.Min).Sub(image.Pt(gtx.Dp(1), 0))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, max(0, cr.Max.Y-at.Y))}
	b.size = f.Layout(fgtx, s.th, &s.focus).Size
}
