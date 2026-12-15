package shell

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// The drawings of the symbol on screen go from the state to the chart, decoded, when their JSON changes;
// what the pointer does to them comes back as the chart's DrawingEvents, each of which is one State.Update.
// The chart keeps the selection, the armed tool and the drawing in progress; the shell writes.

// drawState is the shell's part of the drawings.
type drawState struct {
	ver     uint64 // given to Chart.SetDrawings, one more for each list
	decoded int    // how many drawings were decoded, for tests
	// given is whether the chart has had a list; forSym is the symbol whose drawings it was ("" for none,
	// while another symbol's bars are on the chart), and as their JSON.
	given      bool
	forSym, as string
	toolActs   map[string]toolAction // the buttons' own actions where a test sets them; else toolAction's
	zooms      []chart.ViewState     // the views before each zoom, for Zoom out (zoom.go)
	zoomScale  zoomScale             // the scale they were made in
	// instant is the tool of the instant key pressed in this frame, "" for none. The keys are read before
	// the chart has this frame's pointer events, and the line is placed after the chart's Layout
	// (placeInstant), so that a press in the same frame keeps it from being placed.
	instant string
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
	return clone, string(parts["drawings"][sym])
}

// barsSymbol is the symbol whose bars the chart has, "" before the first load: during the load of another
// symbol it is still the old one's.
func (s *Shell) barsSymbol() string {
	if d := s.chart.Data(); d != nil {
		return d.Symbol
	}
	return ""
}

// showDrawings gives the chart the drawings of the view, decoded, when they or the symbol changed since it
// last gave them. They are drawn on their own symbol's bars only: while another symbol's bars are still on
// the chart, as during a switch until its load lands (applyLoad calls this again), the chart has none. A
// drawing that is gone takes the selection with it.
func (s *Shell) showDrawings(v *view) {
	d := &s.draw
	sym, as := "", ""
	if s.barsSymbol() == v.Symbol {
		sym, as = v.Symbol, v.drawingsAs
	}
	if d.given && sym == d.forSym && as == d.as {
		return
	}
	d.given, d.forSym, d.as = true, sym, as
	var list []state.Drawing
	if sym != "" {
		list = v.Drawings
	}
	ds := make([]drawings.Drawing, len(list))
	for i, raw := range list {
		ds[i], _ = drawings.Decode(raw) // one the app can't draw is neither drawn nor hit
	}
	d.decoded += len(ds)
	d.ver++
	s.chart.SetDrawings(ds, d.ver)
	if id, ok := s.chart.Selected(); ok && !slices.ContainsFunc(list, func(d state.Drawing) bool { return d.ID != nil && *d.ID == id }) {
		s.chart.Select("")
	}
}

// step is one edit of a list of drawings, with the label of its undo entry.
type step struct {
	Label string
	Fn    func(list []state.Drawing) []state.Drawing
}

// editDrawings changes the shown symbol's drawings with fn in one State.Update, and returns what changed.
// label names the edit for undo ("move drawing(s)"). It is editSteps with one step.
func (s *Shell) editDrawings(label string, fn func(list []state.Drawing) []state.Drawing) []drawings.Change {
	return s.editSteps(step{label, fn})
}

// editSteps changes the shown symbol's drawings with each step in turn and writes the result in one
// State.Update, and pushes one undo entry for each step that changed something, in order, each with its own
// changes: one write can be two entries, as TradingView's Text is "create text" and then "change text text"
// (measurements 30.6). Each step gets a copy of the list as the state has it at that moment, after the steps
// before it, so an edit made elsewhere a moment before is kept. Steps that change nothing write nothing: the
// store neither writes nor tells for an update that leaves the state as it was. It returns every change.
func (s *Shell) editSteps(steps ...step) []drawings.Change {
	return s.editStepsOn(s.shown.Symbol, s.update, steps...)
}

// editStepsOn is editSteps on the drawings of sym, written with write: Shell.update, or the state's own
// Update where the window mustn't sync (endTextForView).
func (s *Shell) editStepsOn(sym string, write func(fn func(st *state.State)), steps ...step) []drawings.Change {
	var all []drawings.Change
	var entries []undoEntry
	p := s.shown.Pane
	write(func(st *state.State) {
		list, scopes, _ := s.readDrawings(st, p, sym)
		scopeOf := scopeFrom(st, scopes)
		changed := false
		for _, sp := range steps {
			next := sp.Fn(slices.Clone(list))
			// A new one for the chart's own list is written with its symbol, which the entry must know to find it.
			for i, d := range next {
				if d.ID != nil && scopeOf(*d.ID) == scopeChart && ownSymbol(d) == "" && indexOf(list, *d.ID) < 0 {
					next[i] = withSymbol(d, sym)
				}
			}
			if cs := drawings.Diff(list, next); len(cs) > 0 {
				// A new drawing goes where settings.drawingsSync says; the entry names where each is kept (H1).
				kept := map[string]drawScope{}
				for _, c := range cs {
					if c.ID != "" {
						kept[c.ID] = scopeOf(c.ID)
					}
				}
				entries = append(entries, undoEntry{Label: sp.Label, Symbol: sym, Changes: cs, Scopes: kept})
				all = append(all, cs...)
				changed = true
			}
			list = next
		}
		if !changed {
			return
		}
		if !s.writeDrawings(st, p, sym, list, nil) {
			entries, all = nil, nil // nothing was changed, so there is nothing to undo
		}
	})
	for _, e := range entries {
		s.pushUndo(e)
	}
	return all
}

// drawEvents applies the chart's DrawingEvents: each is one edit. It runs once a frame, after the chart's
// Layout.
func (s *Shell) drawEvents(gtx layout.Context) {
	s.checkZoomScale()
	evs := s.chart.DrawingEvents()
	if s.barsSymbol() != s.shown.Symbol {
		// Made on another symbol's bars, during a switch: written to neither, and the chart's own copy of
		// it goes, which a SetDrawings drops once its event was read, with the selection.
		if len(evs) > 0 {
			s.draw.ver++
			s.chart.SetDrawings(nil, s.draw.ver)
			s.chart.Select("")
		}
		return
	}
	for _, e := range evs {
		switch e.Act {
		case chart.DrawCreated:
			s.showDrawingsAgain()              // drawmodes.go
			made := s.withToolStyle(e.Drawing) // drawstyle.go: the tool's last style (30.3)
			s.editDrawings("create "+toolName(made), func(list []state.Drawing) []state.Drawing {
				return append(list, made)
			})
		case chart.DrawChanged:
			if s.moveLeftText(e) {
				break
			}
			gone := false
			// The labels of TradingView's stack (measurements 30.6): a body drag is "move drawing(s)", a
			// handle's drag "change point".
			label := "change point"
			if e.Label == "move" {
				label = "move drawing(s)"
			}
			held := false
			s.editDrawings(label, func(list []state.Drawing) []state.Drawing {
				i := indexOf(list, e.ID)
				if gone = i < 0; gone { // removed elsewhere meanwhile: the drag is dropped
					return list
				}
				held = !draggedOnto(&list[i], e.Drawing)
				return list
			})
			if gone {
				s.chart.Select("")
			}
			if held {
				// Locked elsewhere meanwhile: the chart gets the list again, without its own copy of the
				// drawing where the drag left it.
				s.draw.given = false
				s.showDrawings(&s.shown)
				gtx.Execute(op.InvalidateCmd{})
			}
		case chart.DrawErased:
			s.removeDrawing(e.ID)
		case chart.DrawMenu:
			s.openDrawingMenu(e.ID, e.At) // drawmenu.go
		case chart.ChartMenu:
			s.openChartMenu(e) // chartmenu.go
		case chart.PriceAxisMenu:
			s.openScaleMenu(e.At, e.Pane) // scalemenu.go
		case chart.TimeAxisMenu:
			s.openTimeMenu(e.At) // timemenu.go
		case chart.ScaleDragged:
			// A pane's height or an indicator pane's axis: an undo entry (30.6, 30.7).
			s.pushUndo(undoEntry{Label: e.Label, Symbol: s.shown.Symbol, Scales: &scaleChange{Before: e.ScalesBefore, After: e.ScalesAfter, TF: s.shown.TF}})
			if e.ScalesBefore.HeightsOnly(e.ScalesAfter) {
				s.saveHeights() // the layout keeps them (paneheights.go)
			}
		case chart.PlusClicked:
			s.openPlusMenu(e) // chartmenu.go
		case chart.DrawSelected:
			s.textSelected(e.ID)
		case chart.DrawText:
			s.openTextBox(e)
		case chart.DrawZoomed:
			s.zoomed(e)
		}
	}
}

// draggedOnto is the release of a drag: it writes onto cur, the drawing as the state has it now, what a drag
// changes of the copy the chart took at the press, which is its points and, for a position, its target and
// ratio (drawings.Move, drawings.DragHandle). Everything else is cur's: a text, a style or a key of another
// version that another window saved during the drag stays. A drag stays in its pane, so the pane is cur's
// too. It is false, and cur as it was, for a drawing that is locked now, which another window did during
// the drag, since a locked drawing isn't dragged: the lock holds, as it does on TradingView, and the drag is
// dropped.
func draggedOnto(cur *state.Drawing, dragged state.Drawing) bool {
	if cur.Locked != nil && *cur.Locked {
		return false
	}
	cur.Points, cur.Target, cur.RR = dragged.Points, dragged.Target, dragged.RR
	return true
}

// indexOf is the place of the drawing with id in list, or -1.
func indexOf(list []state.Drawing, id string) int {
	return slices.IndexFunc(list, func(d state.Drawing) bool { return id != "" && d.ID != nil && *d.ID == id })
}

// toolName is the name of d's tool in lower case, for an edit's label, as TradingView's stack has it
// ("create trendline", "remove trendline", measurements 30.6).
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
		list, _, _ := s.readDrawings(st, s.shown.Pane, s.shown.Symbol)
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
	if a, ok := s.toolAction(id); ok && a.Shown != nil {
		return a.Shown()
	}
	return true
}

// useTool is the click on that button: its action, or else arming the tool.
func (s *Shell) useTool(id string) {
	if a, ok := s.toolAction(id); ok && a.Use != nil {
		a.Use()
		return
	}
	s.armTool(id)
}

// toolAction is the own action of the button of tool id, if it has one: Zoom out's (zoom.go).
func (s *Shell) toolAction(id string) (toolAction, bool) {
	if a, ok := s.draw.toolActs[id]; ok {
		return a, true
	}
	if id == zoomOutTool {
		return s.zoomOutAction(), true
	}
	return toolAction{}, false
}

// dropDrawingInProgress drops the drawing in progress, and a drag, before the chart shows another symbol,
// interval or type; the tool stays armed (overview, decision 18). Another symbol or interval forgets the
// zooms too, and so does a switch to or from a type whose bars aren't the symbol's own.
func (s *Shell) dropDrawingInProgress(v, old view) {
	if v.Symbol != old.Symbol || v.TF != old.TF || v.Type != old.Type {
		s.chart.DropDrawing()
	}
	// The zooms' bars are another symbol's or interval's, or other bars of a type that doesn't show the
	// symbol's own.
	if v.Symbol != old.Symbol || v.TF != old.TF || v.Type != old.Type && (!v.Type.TimeBased() || !old.Type.TimeBased()) {
		s.forgetZooms()
	}
}
