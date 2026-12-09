package shell

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// The drawings of the symbol on screen go from the state to the chart, decoded, when their JSON changes;
// what the pointer does to them comes back as the chart's DrawingEvents, each of which is one State.Update.
// The chart keeps the selection, the armed tool and the drawing in progress; the shell writes.

// drawState is the shell's part of the drawings.
type drawState struct {
	ver      uint64 // given to Chart.SetDrawings, one more for each list
	decoded  int    // how many drawings were decoded, for tests
	toolActs map[string]toolAction
}

// toolAction is what a column button does for a tool that isn't in a group, when that isn't arming it: its
// own condition to be shown, and its click (Task D43 fills it for Zoom out).
type toolAction struct {
	Shown func() bool
	Use   func()
}

// drawingsOf is a copy of the drawings of sym in st, which shares nothing with st, and their JSON.
func drawingsOf(st *state.State, sym string) ([]state.Drawing, string) {
	if st.Drawings == nil {
		return nil, ""
	}
	ds, ok := st.Drawings.Get(sym)
	if !ok {
		return nil, ""
	}
	one := &state.State{Drawings: state.NewOrdered[[]state.Drawing]()}
	one.Drawings.Set(sym, ds)
	_, parts, err := one.Parts()
	if err != nil {
		return nil, ""
	}
	clone, _ := one.Clone().Drawings.Get(sym)
	return clone, string(parts[sym])
}

// showDrawings gives the chart the drawings of the view, decoded, when they or the symbol changed since the
// last sync. A drawing that is gone takes the selection with it.
func (s *Shell) showDrawings(v *view, old view, first bool) {
	if !first && v.Symbol == old.Symbol && v.drawingsAs == old.drawingsAs {
		return
	}
	ds := make([]drawings.Drawing, len(v.Drawings))
	for i, raw := range v.Drawings {
		ds[i], _ = drawings.Decode(raw) // one the app can't draw is neither drawn nor hit
	}
	s.draw.decoded += len(ds)
	s.draw.ver++
	s.chart.SetDrawings(ds, s.draw.ver)
	if id, ok := s.chart.Selected(); ok && !slices.ContainsFunc(v.Drawings, func(d state.Drawing) bool { return d.ID != nil && *d.ID == id }) {
		s.chart.Select("")
	}
}

// editDrawings changes the shown symbol's drawings with fn in one State.Update, and returns what changed.
// label names the edit for undo ("move trendline"). fn gets a copy of the list as the state has it at that
// moment, so an edit made elsewhere a moment before is kept. A fn that changes nothing writes nothing: the
// store writes and tells nothing for an Update that leaves the state as it was.
func (s *Shell) editDrawings(label string, fn func(list []state.Drawing) []state.Drawing) []drawings.Change {
	sym := s.shown.Symbol
	var changes []drawings.Change
	s.update(func(st *state.State) {
		list, _ := drawingsOf(st, sym)
		after := fn(slices.Clone(list))
		if changes = drawings.Diff(list, after); len(changes) == 0 {
			return
		}
		if st.Drawings == nil {
			st.Drawings = state.NewOrdered[[]state.Drawing]()
		}
		st.Drawings.Set(sym, after)
	})
	if len(changes) > 0 {
		s.pushUndo(undoEntry{Label: label, Symbol: sym, Changes: changes})
	}
	return changes
}

// drawEvents applies the chart's DrawingEvents: each is one edit. It runs once a frame, after the chart's
// Layout.
func (s *Shell) drawEvents(gtx layout.Context) {
	for _, e := range s.chart.DrawingEvents() {
		switch e.Act {
		case chart.DrawCreated:
			s.showDrawingsAgain() // drawmodes.go
			s.editDrawings("create "+toolName(e.Drawing), func(list []state.Drawing) []state.Drawing {
				return append(list, e.Drawing)
			})
		case chart.DrawChanged:
			gone := false
			s.editDrawings(e.Label+" "+toolName(e.Drawing), func(list []state.Drawing) []state.Drawing {
				i := indexOf(list, e.ID)
				if gone = i < 0; gone { // removed elsewhere meanwhile: the drag is dropped
					return list
				}
				list[i] = e.Drawing
				return list
			})
			if gone {
				s.chart.Select("")
			}
		case chart.DrawErased:
			s.removeDrawing(e.ID)
		}
	}
}

// indexOf is the place of the drawing with id in list, or -1.
func indexOf(list []state.Drawing, id string) int {
	return slices.IndexFunc(list, func(d state.Drawing) bool { return id != "" && d.ID != nil && *d.ID == id })
}

// toolName is the name of d's tool in lower case, for an edit's label: "trendline".
func toolName(d state.Drawing) string {
	if d.Type != nil {
		if info, ok := drawings.InfoOf(*d.Type); ok {
			return strings.ToLower(info.Name)
		}
		return *d.Type
	}
	return "drawing"
}

// removeSelectedDrawing removes the selected drawing: ⌫ and Delete. It is false with none selected.
func (s *Shell) removeSelectedDrawing() bool {
	id, ok := s.chart.Selected()
	if !ok {
		return false
	}
	s.removeDrawing(id)
	return true
}

// removeDrawing removes the drawing id from the shown symbol's list, and the selection with it.
func (s *Shell) removeDrawing(id string) {
	var name string
	s.cfg.State.View(func(st *state.State) {
		list, _ := drawingsOf(st, s.shown.Symbol)
		if i := indexOf(list, id); i >= 0 {
			name = toolName(list[i])
		}
	})
	s.editDrawings("remove "+name, func(list []state.Drawing) []state.Drawing {
		if i := indexOf(list, id); i >= 0 {
			return slices.Delete(list, i, i+1)
		}
		return list
	})
	if sel, _ := s.chart.Selected(); sel == id {
		s.chart.Select("")
	}
}

// groupNames is how Prefs.Draw.LastTool names the toolbar's groups.
var groupNames = map[drawings.Group]string{
	drawings.GroupTrend: "trend", drawings.GroupFib: "fib", drawings.GroupForecast: "forecast",
	drawings.GroupShapes: "shapes", drawings.GroupAnnotation: "annotation",
}

// armTool arms the tool id on the chart and remembers it as its group's last tool.
func (s *Shell) armTool(id string) {
	if !s.chart.ArmTool(id) {
		return
	}
	info, ok := drawings.InfoOf(id)
	group, named := groupNames[info.Group]
	if !ok || !named {
		return
	}
	s.prefs.change(func(p *Prefs) bool {
		if p.Draw.LastTool[group] == id {
			return false
		}
		if p.Draw.LastTool == nil {
			p.Draw.LastTool = map[string]string{}
		}
		p.Draw.LastTool[group] = id
		return true
	})
}

// toolShown is whether the column has a button for a tool that isn't in a group (Measure, Zoom in, Zoom
// out): it is built, and its own condition holds.
func (s *Shell) toolShown(id string) bool {
	if !drawings.Built(id) {
		return false
	}
	if a, ok := s.draw.toolActs[id]; ok && a.Shown != nil {
		return a.Shown()
	}
	return true
}

// useTool is the click on that button: its action, or else arming the tool.
func (s *Shell) useTool(id string) {
	if a, ok := s.draw.toolActs[id]; ok && a.Use != nil {
		a.Use()
		return
	}
	s.armTool(id)
}

// dropDrawingInProgress drops the drawing in progress, and a drag, before the chart shows another symbol,
// interval or type; the tool stays armed (overview, decision 18).
func (s *Shell) dropDrawingInProgress(v, old view) {
	if v.Symbol != old.Symbol || v.TF != old.TF || v.Type != old.Type {
		s.chart.DropDrawing()
	}
}
