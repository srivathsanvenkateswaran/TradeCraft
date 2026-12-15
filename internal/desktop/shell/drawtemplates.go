package shell

import (
	"slices"

	"gioui.org/layout"

	"tradecraft/internal/state"
)

// Drawing templates (PR 9, Task L34): a drawing's settings dialog has a Template select in its foot, at the
// left, as the chart's Settings has (measurements 23.5). A template is a drawing's colour and style saved
// under its tool type, in state.json's "drawingTemplates" by tool, each with an id of its own so that it is
// applied by id and a template deleted elsewhere can't shift it.
//
// In the dialog a template previews as an edit like any other and is written at Ok, in one update and one
// undo entry; Cancel drops it. Without the dialog (the functions below called on their own) it is one
// update on the drawing, with an undo entry "apply template".

const (
	tplApplyDefault = "Apply default"
	tplSaveAs       = "Save as…"
)

// templateKey is the key of the edit that a template makes in the dialog's list of edits. It is no key of a
// drawing: withKey takes it for the template that its value holds.
const templateKey = "\x00template"

// templateEdit is the value of that edit: the template's colour and style over the drawing's, or, with Reset,
// the drawing back to its tool's defaults.
type templateEdit struct {
	T     state.DrawingTemplate
	Reset bool
}

// withTemplate is raw with the template's colour and style in place of its own: the points, the text, the pane and
// every other key stay. A key the build doesn't know in the template's style comes with it. With reset the
// colour and the style are taken away, so that the tool's defaults show.
func withTemplate(raw state.Drawing, e templateEdit) state.Drawing {
	if e.Reset {
		raw.Color, raw.Style = nil, nil
		return raw
	}
	// A template's absent colour or style is the tool's default: the drawing gets it back.
	raw.Color = nil
	if e.T.Color != nil {
		c := *e.T.Color
		raw.Color = &c
	}
	raw.Style = state.CloneStyle(e.T.Style)
	return raw
}

// drawingTool is the tool type of a saved drawing, "" for none.
func drawingTool(d state.Drawing) string { return str0(d.Type) }

// drawingTemplatesOf is the saved templates of tool, in their order, copied.
func (s *Shell) drawingTemplatesOf(tool string) (out []state.DrawingTemplate) {
	s.cfg.State.View(func(st *state.State) {
		if list, ok := st.DrawingTemplates.Get(tool); ok {
			for _, t := range list {
				out = append(out, t)
			}
		}
	})
	return out
}

// drawingTemplateTaken is whether tool has a template called name.
func (s *Shell) drawingTemplateTaken(tool, name string) bool {
	return slices.ContainsFunc(s.drawingTemplatesOf(tool), func(t state.DrawingTemplate) bool { return str0(t.Name) == name })
}

// saveDrawingTemplate saves the colour and style of drawing id, as the window shows it, as a template called
// name under the drawing's tool type, in one update. A template of that name under the tool is replaced, in
// its place and under its id; otherwise it is new, with an id of its own. The drawing's points, text and pane
// aren't in it.
func (s *Shell) saveDrawingTemplate(id, name string) {
	i := indexOf(s.shown.Drawings, id)
	if i < 0 {
		return
	}
	raw := s.shown.Drawings[i]
	if ds := &s.dset; ds.open && ds.id == id {
		raw = s.dsRaw()
	}
	s.saveDrawingTemplateOf(raw, name)
}

// saveDrawingTemplateOf is saveDrawingTemplate for a drawing as it is.
func (s *Shell) saveDrawingTemplateOf(raw state.Drawing, name string) {
	name, ok := templateName(name)
	tool := drawingTool(raw)
	if !ok || tool == "" {
		return
	}
	t := state.DrawingTemplate{Name: &name}
	if raw.Color != nil {
		c := *raw.Color
		t.Color = &c
	}
	t.Style = state.CloneStyle(raw.Style)
	s.update(func(st *state.State) {
		if st.DrawingTemplates == nil {
			st.DrawingTemplates = state.NewOrdered[[]state.DrawingTemplate]()
		}
		list, _ := st.DrawingTemplates.Get(tool)
		list = slices.Clone(list)
		if k := slices.IndexFunc(list, func(o state.DrawingTemplate) bool { return str0(o.Name) == name }); k >= 0 {
			t.ID, t.Extra = list[k].ID, list[k].Extra // what the build doesn't know of it stays
			list[k] = t
		} else {
			fresh := s.newTemplateID(func(id string) bool {
				return slices.ContainsFunc(list, func(o state.DrawingTemplate) bool { return str0(o.ID) == id })
			})
			t.ID = &fresh
			list = append(list, t)
		}
		st.DrawingTemplates.Set(tool, list)
	})
}

// applyDrawingTemplate puts template templateID, by its id, over drawing drawingID. While the drawing's dialog
// is open it is an edit of the dialog, which previews and is written at Ok; otherwise it is one update and one
// undo entry. A template that isn't there, deleted elsewhere, does nothing.
func (s *Shell) applyDrawingTemplate(drawingID, templateID string) {
	i := indexOf(s.shown.Drawings, drawingID)
	if i < 0 {
		return
	}
	tool := drawingTool(s.shown.Drawings[i])
	k := slices.IndexFunc(s.drawingTemplatesOf(tool), func(t state.DrawingTemplate) bool { return str0(t.ID) == templateID })
	if k < 0 {
		return
	}
	s.applyTemplateEdit(drawingID, templateEdit{T: s.drawingTemplatesOf(tool)[k]}, "apply template")
}

// applyDrawingDefault takes the colour and style off the drawing, so that its tool's defaults show.
func (s *Shell) applyDrawingDefault(drawingID string) {
	if indexOf(s.shown.Drawings, drawingID) < 0 {
		return
	}
	s.applyTemplateEdit(drawingID, templateEdit{Reset: true}, "apply default")
}

// applyTemplateEdit does e to the drawing: an edit of its open dialog, or an update of its own.
func (s *Shell) applyTemplateEdit(id string, e templateEdit, label string) {
	if ds := &s.dset; ds.open && ds.id == id {
		s.edit(&dsRow{}, templateKey, e)
		s.dsRefill()
		return
	}
	s.editDrawings(label, func(list []state.Drawing) []state.Drawing {
		if i := indexOf(list, id); i >= 0 {
			list[i] = withTemplate(list[i], e)
		}
		return list
	})
}

// dsRaw is the drawing of the open dialog with the dialog's edits, as it would be written at Ok.
func (s *Shell) dsRaw() state.Drawing {
	ds := &s.dset
	raw := ds.orig
	for _, e := range ds.edits {
		raw = s.withKey(raw, e.key, e.v)
	}
	return raw
}

// dsRefill writes the rows' controls again from the previewed drawing, after an edit that changed more than
// one key: a template.
func (s *Shell) dsRefill() {
	ds := &s.dset
	d := s.dsPreview()
	if ds.palette.IsOpen(&s.host) {
		ds.palette.Close(&s.host)
	}
	for t, tab := range ds.rows {
		for j, r := range tab {
			nr := s.newDSRow(&d, r.row)
			nr.num.Width = r.num.Width // a tab with a price has its numbers as wide as one
			ds.rows[t][j] = nr
		}
	}
}

// layoutDrawTemplate is the dialog's foot at the left: the Template select over the options as the state has
// them now.
func (s *Shell) layoutDrawTemplate(gtx layout.Context) layout.Dimensions {
	ds := &s.dset
	ts := s.drawingTemplatesOf(ds.tool)
	ds.template.Options = []string{tplApplyDefault, tplSaveAs}
	ds.templateIDs = ds.templateIDs[:0]
	for _, t := range ts {
		ds.template.Options = append(ds.template.Options, str0(t.Name))
		ds.templateIDs = append(ds.templateIDs, str0(t.ID))
	}
	return ds.template.Layout(gtx, s.th)
}

// drawTemplateEvents does what a pick in the select asks. The select is a menu of things to do, not a choice
// that stays.
func (s *Shell) drawTemplateEvents(gtx layout.Context) {
	ds := &s.dset
	if !ds.template.Changed(gtx) {
		return
	}
	pick := ds.template.Value
	ds.template.Value = -1
	switch {
	case pick == 0:
		s.applyDrawingDefault(ds.id)
	case pick == 1:
		id, tool := ds.id, ds.tool
		s.askTemplateName("Save drawing template", "Save", "", false,
			func(name string) bool { return s.drawingTemplateTaken(tool, name) },
			func(name string, _, _ bool) { s.saveDrawingTemplate(id, name) })
	case pick-2 < len(ds.templateIDs):
		s.applyDrawingTemplate(ds.id, ds.templateIDs[pick-2])
	}
}
