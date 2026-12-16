package shell

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// Chart templates and per-chart settings (PR 9, Task L35; H4). A chart's settings are its own: the Settings
// dialog shows and writes the look of the chart it was opened for, in panes[i].look, holding only what differs
// from settings.look, which stays the default for charts without a look of their own and is what today's
// browser version reads. The time zone is one of these settings: panes[i].look.utc over settings.utc.
//
// A chart template is a copy of a chart's look, as the dialog has it, with the zone (P until [A]) and the
// keys of settings.look that only the browser reads (colours of the candles and the like). Applying one fills
// the dialog's draft, which the chart previews; Ok keeps it, Cancel puts back what was there. A key that the
// desktop doesn't read goes to settings.look as it was, since the browser reads no other.

// desktopLookKeys are the keys of a look that the desktop reads: the dialog's, and symbolLabels, which
// Compare sets.
var desktopLookKeys = map[string]bool{"grid": true, "marginTop": true, "marginBottom": true, "legendVolume": true, "utc": true, "symbolLabels": true,
	marketStatusKey: true}

// marketStatusKey is the look's key for Settings › Status line › Open market status: false hides the legend's
// market item, and a look without the key shows it. state.Look has no field for it, so it is one of the
// look's Extra keys, which the desktop reads here and today's browser version keeps without reading.
const marketStatusKey = "legendMarketStatus"

// marketStatusOf is what l says of the market item, and whether it says anything.
func marketStatusOf(l *state.Look) (shown, ok bool) {
	raw := l.Extra[marketStatusKey]
	return shown, raw != nil && json.Unmarshal(raw, &shown) == nil
}

// parseTemplateLook is the dialog's values after a template's look is put over base, and the template's keys
// that the desktop doesn't read.
func parseTemplateLook(raw json.RawMessage, base settingsValues) (settingsValues, map[string]json.RawMessage) {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return base, nil
	}
	v := base
	var grid string
	if json.Unmarshal(m["grid"], &grid) == nil && m["grid"] != nil {
		v.VertGrid, v.HorzGrid = gridLines(grid)
	}
	var n int
	if json.Unmarshal(m["marginTop"], &n) == nil && m["marginTop"] != nil {
		v.MarginTop = min(max(n, 0), maxMarginPercent)
	}
	if json.Unmarshal(m["marginBottom"], &n) == nil && m["marginBottom"] != nil {
		v.MarginBottom = min(max(n, 0), maxMarginPercent)
	}
	var b bool
	if json.Unmarshal(m["legendVolume"], &b) == nil && m["legendVolume"] != nil {
		v.LegendVolume = b
	}
	if json.Unmarshal(m["utc"], &b) == nil && m["utc"] != nil {
		v.UTC = b
	}
	if json.Unmarshal(m["symbolLabels"], &b) == nil && m["symbolLabels"] != nil {
		v.SymbolLabels = b
	}
	if json.Unmarshal(m[marketStatusKey], &b) == nil && m[marketStatusKey] != nil {
		v.HideMarketStatus = !b
	}
	extra := map[string]json.RawMessage{}
	for k, val := range m {
		if !desktopLookKeys[k] {
			extra[k] = slices.Clone(val)
		}
	}
	return v, extra
}

// templateLookJSON is a chart template's look: v, and extra, which are the keys the desktop doesn't read.
func templateLookJSON(v settingsValues, extra map[string]json.RawMessage) json.RawMessage {
	m := map[string]json.RawMessage{}
	for k, val := range extra {
		if !desktopLookKeys[k] {
			m[k] = val
		}
	}
	put := func(k string, x any) {
		b, _ := json.Marshal(x)
		m[k] = b
	}
	put("grid", gridName(v.VertGrid, v.HorzGrid))
	put("marginTop", v.MarginTop)
	put("marginBottom", v.MarginBottom)
	put("legendVolume", v.LegendVolume)
	put("utc", v.UTC)
	put("symbolLabels", v.SymbolLabels)
	put(marketStatusKey, !v.HideMarketStatus)
	b, _ := json.Marshal(m)
	return b
}

// saveChartTemplate saves the look of the chart the Settings dialog was opened for, as the dialog has it, or
// the chart on screen's when the dialog is closed, as a template called name, in one update. A template of that
// name is replaced, in its place and under its id.
func (s *Shell) saveChartTemplate(name string) {
	name, ok := templateName(name)
	if !ok {
		return
	}
	d := &s.chartSettings
	v := chartSettingsOf(s.shown)
	var carried map[string]json.RawMessage
	if d.previewing {
		v, carried = d.draft, d.extra
	}
	s.update(func(st *state.State) {
		extra := map[string]json.RawMessage{}
		if p := paneIn(st, s.layoutID, s.shown.Pane); p != nil && p.Look != nil {
			maps.Copy(extra, p.Look.Extra) // the chart's own unknown keys
		}
		if st.Settings != nil && st.Settings.Look != nil {
			maps.Copy(extra, st.Settings.Look.Extra) // where the browser writes its keys now: they win
		}
		maps.Copy(extra, carried)
		t := state.ChartTemplate{Name: &name, Look: templateLookJSON(v, extra)}
		if st.ChartTemplates == nil {
			st.ChartTemplates = state.NewOrdered[state.ChartTemplate]()
		}
		id := ""
		for _, k := range st.ChartTemplates.Keys() {
			if o, _ := st.ChartTemplates.Get(k); str0(o.Name) == name {
				id, t.Extra = k, o.Extra
			}
		}
		if id == "" {
			id = s.newTemplateID(st.ChartTemplates.Taken)
		}
		st.ChartTemplates.Set(id, t)
	})
}

// chartTemplateTaken is whether a chart template has name.
func (s *Shell) chartTemplateTaken(name string) bool {
	taken := false
	s.cfg.State.View(func(st *state.State) {
		for _, k := range st.ChartTemplates.Keys() {
			if o, _ := st.ChartTemplates.Get(k); str0(o.Name) == name {
				taken = true
			}
		}
	})
	return taken
}

// chartTemplateList is the saved templates' ids and names, in the file's order.
func (s *Shell) chartTemplateList() (ids, names []string) {
	s.cfg.State.View(func(st *state.State) {
		for _, k := range st.ChartTemplates.Keys() {
			o, _ := st.ChartTemplates.Get(k)
			ids, names = append(ids, k), append(names, str0(o.Name))
		}
	})
	return ids, names
}

// applyChartTemplate puts template id on the chart. While the Settings dialog is open it fills the dialog's
// draft, as Apply defaults does: the chart previews it, Ok keeps it and Cancel puts back what was there.
// Without the dialog it is the chart's own change, in one update. A template that was deleted elsewhere does
// nothing.
func (s *Shell) applyChartTemplate(id string) {
	var raw json.RawMessage
	var found bool
	s.cfg.State.View(func(st *state.State) {
		if t, ok := st.ChartTemplates.Get(id); ok {
			raw, found = slices.Clone(t.Look), true
		}
	})
	if !found {
		return
	}
	d := &s.chartSettings
	if d.previewing {
		v, extra := parseTemplateLook(raw, d.draft)
		d.show(v)
		d.extra = extra // the last template's: a second one doesn't keep the first one's keys
		s.sync()
		return
	}
	was := chartSettingsOf(s.shown)
	v, extra := parseTemplateLook(raw, was)
	s.saveSettings(was, v, extra, false)
}

// lookEmpty is whether l says nothing.
func lookEmpty(l *state.Look) bool {
	return l == nil || l.Grid == nil && l.MarginTop == nil && l.MarginBottom == nil && l.LegendVolume == nil &&
		l.SymbolLabels == nil && l.UTC == nil && len(l.Extra) == 0
}

// writeLook changes pane p's own look to what now says where it differs from was. A value that is the
// default's, base, isn't kept: the key goes. A look with nothing left goes too.
func writeLook(p *state.Pane, was, now settingsValues, base lookValues) {
	l := &state.Look{}
	if p.Look != nil {
		l = state.CloneLook(p.Look)
	}
	if now.UTC != was.UTC {
		l.UTC = nil
		if now.UTC != base.UTC {
			l.UTC = &now.UTC
		}
	}
	if now.VertGrid != was.VertGrid || now.HorzGrid != was.HorzGrid {
		l.Grid = nil
		if now.VertGrid != base.VertGrid || now.HorzGrid != base.HorzGrid {
			g := gridName(now.VertGrid, now.HorzGrid)
			l.Grid = &g
		}
	}
	if now.MarginTop != was.MarginTop {
		l.MarginTop = nil
		if now.MarginTop != base.MarginTop {
			l.MarginTop = &now.MarginTop
		}
	}
	if now.MarginBottom != was.MarginBottom {
		l.MarginBottom = nil
		if now.MarginBottom != base.MarginBottom {
			l.MarginBottom = &now.MarginBottom
		}
	}
	if now.LegendVolume != was.LegendVolume {
		l.LegendVolume = nil
		if now.LegendVolume != base.LegendVolume {
			l.LegendVolume = &now.LegendVolume
		}
	}
	if now.SymbolLabels != was.SymbolLabels {
		l.SymbolLabels = nil
		if now.SymbolLabels != base.SymbolLabels {
			l.SymbolLabels = &now.SymbolLabels
		}
	}
	if now.HideMarketStatus != was.HideMarketStatus {
		delete(l.Extra, marketStatusKey)
		if now.HideMarketStatus != base.HideMarketStatus {
			if l.Extra == nil {
				l.Extra = map[string]json.RawMessage{}
			}
			l.Extra[marketStatusKey] = json.RawMessage(strconv.FormatBool(!now.HideMarketStatus))
		}
	}
	p.Look = l
	if lookEmpty(l) {
		p.Look = nil
	}
}

// applyLookToAll copies the look of the chart on screen into every chart of the layout, in one update: Apply to
// all. A chart without a look of its own shows settings.look, so the copy of such a look is none.
func (s *Shell) applyLookToAll() {
	s.update(func(st *state.State) { s.copyLook(st) })
}

// copyLook is applyLookToAll inside the update st.
func (s *Shell) copyLook(st *state.State) {
	from := s.shown.Pane
	n := len(s.grid.Panes)
	s.boundOrDropped(layouts.Edit(st, s.layoutID, s.cfg.Now(), func(l *state.Layout) {
		for len(l.Panes) < n {
			l.Panes = append(l.Panes, state.Pane{})
		}
		if from >= len(l.Panes) {
			return
		}
		src := l.Panes[from].Look
		for i := range l.Panes[:n] {
			if i != from {
				l.Panes[i].Look = state.CloneLook(src)
			}
		}
	}))
}
