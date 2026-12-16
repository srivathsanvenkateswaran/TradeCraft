package alerts

import (
	"tradecraft/internal/backtest"
	"tradecraft/internal/state"
)

// An operand on a drawing is {"line": {t1, p1, t2, p2, extend}, "drawing": "<id>"}. At a check the drawing is
// looked up by its id in the state: in the symbol's global drawings, then in every layout's own drawings and
// its charts' (a drawing is in one of the three), the saved copy of a layout and not its draft. Its points make
// the line anew, and the alert keeps it. A drawing that is gone stops nothing: the alert goes on with the last
// line it had.

// followDrawingsLocked makes a's drawing operands' lines from their drawings as the state has them now, and
// reports whether one changed. Call with m.mu held.
func (m *Manager) followDrawingsLocked(a *backtest.Object) bool {
	st := m.state
	if st == nil {
		return false
	}
	symbol := backtest.String(backtest.Prop(a, "symbol"))
	changed := false
	visit := func(holder any) {
		for _, side := range []string{"left", "right", "right2"} {
			v, ok := backtest.Prop(holder, side).(*backtest.Object)
			if !ok {
				continue
			}
			id, ok := backtest.Prop(v, "drawing").(string)
			old := backtest.Prop(v, "line")
			if !ok || id == "" || !backtest.Truthy(old) {
				continue
			}
			if line := drawingLine(st, symbol, id, old); line != nil && !same(line, old) {
				v.Set("line", line)
				changed = true
			}
		}
	}
	visit(a)
	if conds, ok := backtest.Prop(a, "conditions").([]any); ok {
		for _, c := range conds {
			if backtest.IsObject(c) {
				visit(c)
			}
		}
	}
	return changed
}

// drawingLine is the line of the drawing with id, kept with symbol or in a layout, with old's extend; nil when
// there is none.
func drawingLine(st *state.Store, symbol, id string, old any) *backtest.Object {
	var pts [][2]float64
	found := false
	st.View(func(s *state.State) {
		find := func(list []state.Drawing) {
			for _, d := range list {
				if found || d.ID == nil || *d.ID != id {
					continue
				}
				found = true
				for _, p := range d.Points {
					if p.Time != nil && p.Price != nil {
						pts = append(pts, [2]float64{*p.Time, *p.Price})
					}
				}
			}
		}
		if s.Drawings != nil {
			if l, ok := s.Drawings.Get(symbol); ok {
				find(l)
			}
		}
		if s.Layouts == nil {
			return
		}
		for _, k := range s.Layouts.Keys() {
			l, _ := s.Layouts.Get(k)
			if !found && l.Drawings != nil {
				if dl, ok := l.Drawings.Get(symbol); ok {
					find(dl)
				}
			}
			for _, p := range l.Panes {
				if !found {
					find(p.Drawings)
				}
			}
		}
	})
	if !found || len(pts) == 0 {
		return nil
	}
	a, b := pts[0], [2]float64{pts[0][0] + 1, pts[0][1]} // one point: a level, as a horizontal ray is
	if len(pts) > 1 {
		b = pts[1]
	}
	return backtest.NewObject("t1", a[0], "p1", a[1], "t2", b[0], "p2", b[1], "extend", orValue(backtest.Prop(old, "extend"), "none"))
}
