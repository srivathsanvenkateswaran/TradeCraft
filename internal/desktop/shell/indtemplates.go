package shell

import (
	"encoding/json"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// Indicator templates (PR 9, Task L33): the chevron after the Indicators button saves the chart's indicators
// under a name and applies a saved set (H8), and two rows put indicators on every chart of the layout (H7).
// Templates are in state.json's "indicatorTemplates" by id, so the browser keeps them and every tab and
// window sees them. Each save, rename, delete and apply is one State.Update.

// The chevron's menu, in dp. Its width and corners are the card of TradingView's Favorite indicators and
// templates menu (measurements 31.8: 310, corners 10, rows of 32); the rows' form is ours, as [A] only saw
// a visitor's menu, which has Save indicator template… and Open template….
const (
	indTplWidth   unit.Dp = 310
	indTplPad     unit.Dp = 6
	indTplRow     unit.Dp = 32
	indTplRule    unit.Dp = 13
	indTplIcon    unit.Dp = 28
	indTplText    unit.Dp = 14 // from the row's edge to its text
	indTplVisible         = 8  // rows before the list scrolls
	indTplRadius  unit.Dp = 10
	indTplGap     unit.Dp = 2 // under the button
)

const (
	saveIndTplLabel  = "Save indicator template…"
	noIndTplLabel    = "No templates saved"
	addToLayoutLabel = "Add this indicator to the entire layout"
	applyToLayout    = "Apply these indicators to the entire layout"
)

// indTemplateMenu is the chevron's button and its menu.
type indTemplateMenu struct {
	button kit.Area
	popup  kit.Popup
	save   kit.Area
	rows   []indTplItem // one for each template, in the file's order
	list   widget.List
	rename string // the id of the template whose rename dialog is open
	// favs is a row for each favourite indicator the menu lists, above the templates' part (favourites.go).
	favs []kit.Area
}

// indTplItem is the controls of one template's row.
type indTplItem struct {
	apply, rename, del kit.Area
	id                 string
}

func (s *Shell) initIndTemplates() {
	m := &s.tpl.ind
	m.button.Label, m.button.Tip = "Favorite indicators and indicators templates", kit.Tip{Name: "Favorite indicators and indicators templates"}
	m.popup = kit.Popup{From: &m.button.Button, Place: kit.Below, Gap: indTplGap, Flush: true, Content: s.layoutIndTemplateMenu}
	m.save.Label = saveIndTplLabel
	m.list.Axis = layout.Vertical
	s.addHeaderItem(headerItem{
		ID: "indtemplates", Group: afterIndicators, Order: 0,
		Width:  func(gtx layout.Context, _ bool) int { return gtx.Dp(moreWidth) },
		Layout: s.layoutIndTemplateButton,
	})
}

// layoutIndTemplateButton draws the chevron: 24 × 38 with the chevron of 8 × 4 (measurements 2, row 6).
func (s *Shell) layoutIndTemplateButton(gtx layout.Context, r image.Rectangle, _ bool) {
	m, th := &s.tpl.ind, s.th
	for m.button.Clicked(gtx) {
		if s.host.IsOpen(&m.popup) {
			s.host.Close(&m.popup)
		} else {
			s.host.Open(&m.popup)
		}
	}
	box := image.Rectangle{Max: r.Size()}
	m.button.Open = s.host.IsOpen(&m.popup)
	barFill(gtx, th, box, &m.button, false, headerColoursOf(th.Name))
	chevron(gtx, box, m.button.Open, th.Text)
	m.button.Layout(gtx, th, box.Size(), barRadius)
}

// indTemplateList is the saved templates' ids and names, in the file's order.
func (s *Shell) indTemplateList() (ids, names []string) {
	s.cfg.State.View(func(st *state.State) {
		for _, id := range st.IndicatorTemplates.Keys() {
			t, _ := st.IndicatorTemplates.Get(id)
			ids = append(ids, id)
			names = append(names, str0(t.Name))
		}
	})
	return ids, names
}

// str0 is *p, "" for nil.
func str0(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// layoutIndTemplateMenu draws the menu's card at the origin: the row that saves, a line, and the templates by
// name. A row under the pointer has a rename and a delete button.
func (s *Shell) layoutIndTemplateMenu(gtx layout.Context) layout.Dimensions {
	m, th := &s.tpl.ind, s.th
	dp := func(v unit.Dp) int { return gtx.Dp(v) }
	ids, names := s.indTemplateList()
	for len(m.rows) < len(ids) {
		m.rows = append(m.rows, indTplItem{})
	}
	m.rows = m.rows[:len(ids)]
	for i, id := range ids {
		m.rows[i].id = id
	}
	visible := min(max(len(ids), 1), indTplVisible)
	width := dp(indTplWidth)
	// The favourite indicators the list of indicators has, first, with a line under them.
	type favourite struct{ id, name string }
	var favs []favourite
	for _, id := range s.favIndicators() {
		if d, ok := s.indicatorDef(id); ok && len(favs) < favMost {
			favs = append(favs, favourite{id, indicators.Title(d)}) // as the dialog lists it
		}
	}
	for len(m.favs) < len(favs) {
		m.favs = append(m.favs, kit.Area{})
	}
	favHeight := 0
	if len(favs) > 0 {
		favHeight = len(favs)*dp(indTplRow) + dp(indTplRule)
	}
	height := 2*dp(indTplPad) + favHeight + dp(indTplRow) + dp(indTplRule) + visible*dp(indTplRow)
	size := image.Pt(width, height)
	kit.MenuCardRounded(gtx, th, image.Rectangle{Max: size}, indTplRadius)

	inner := width - 2*dp(indTplPad)
	rowAt := func(y int, draw func(gtx layout.Context)) {
		t := op.Offset(image.Pt(dp(indTplPad), y)).Push(gtx.Ops)
		rg := gtx
		rg.Constraints = layout.Exact(image.Pt(inner, dp(indTplRow)))
		draw(rg)
		t.Pop()
	}
	y := dp(indTplPad)
	for i, f := range favs {
		a := &m.favs[i]
		for a.Clicked(gtx) {
			s.host.Close(&m.popup)
			s.addIndicator(f.id)
		}
		rowAt(y, func(rg layout.Context) { s.menuRow(rg, a, f.name, nil) })
		y += dp(indTplRow)
	}
	if len(favs) > 0 {
		line := image.Rect(dp(indTplPad), y+dp(indTplRule)/2, width-dp(indTplPad), y+dp(indTplRule)/2+max(1, dp(1)))
		paint.FillShape(gtx.Ops, th.Border, clip.Rect(line).Op())
		y += dp(indTplRule)
	}
	// The save row.
	for m.save.Clicked(gtx) {
		s.host.Close(&m.popup)
		s.askSaveIndTemplate()
	}
	rowAt(y, func(rg layout.Context) {
		s.menuRow(rg, &m.save, saveIndTplLabel, nil)
	})
	y += dp(indTplRow)
	// The line.
	line := image.Rect(dp(indTplPad), y+dp(indTplRule)/2, width-dp(indTplPad), y+dp(indTplRule)/2+max(1, dp(1)))
	paint.FillShape(gtx.Ops, th.Border, clip.Rect(line).Op())
	y += dp(indTplRule)
	// The templates.
	if len(ids) == 0 {
		rowAt(y, func(rg layout.Context) {
			t := op.Offset(image.Pt(dp(indTplText), (dp(indTplRow)-th.Measure(rg, noIndTplLabel, kit.Roomy).Y)/2)).Push(rg.Ops)
			th.Label(rg, noIndTplLabel, kit.Roomy, th.Muted)
			t.Pop()
		})
		return layout.Dimensions{Size: size}
	}
	var applied, renamed, deleted string
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(inner, visible*dp(indTplRow)))
	t := op.Offset(image.Pt(dp(indTplPad), y)).Push(gtx.Ops)
	m.list.List.Layout(lg, len(ids), func(g layout.Context, i int) layout.Dimensions {
		row := &m.rows[i]
		row.apply.Label = names[i]
		g.Constraints = layout.Exact(image.Pt(inner, dp(indTplRow)))
		hover := row.apply.Hovered() || row.rename.Hovered() || row.del.Hovered()
		for row.apply.Clicked(g) {
			applied = row.id
		}
		for row.rename.Clicked(g) {
			renamed = row.id
		}
		for row.del.Clicked(g) {
			deleted = row.id
		}
		var tools func(gtx layout.Context)
		if hover {
			tools = func(gtx layout.Context) { s.indTemplateTools(gtx, row) }
		}
		s.menuRow(g, &row.apply, names[i], tools)
		return layout.Dimensions{Size: image.Pt(inner, dp(indTplRow))}
	})
	t.Pop()
	switch {
	case applied != "":
		s.host.Close(&m.popup)
		s.applyIndicatorTemplate(applied)
	case renamed != "":
		s.host.Close(&m.popup)
		s.askRenameIndTemplate(renamed)
	case deleted != "":
		s.deleteIndicatorTemplate(deleted)
	}
	return layout.Dimensions{Size: size}
}

// menuRow draws a row of the menu in gtx's box: its hover fill, its name, and over the right end tools, if any.
// a is the whole row.
func (s *Shell) menuRow(gtx layout.Context, a *kit.Area, label string, tools func(gtx layout.Context)) {
	th, dp := s.th, gtx.Dp
	size := gtx.Constraints.Max
	box := image.Rectangle{Max: size}
	if a.Hovered() || a.Focused() {
		kit.Fill(gtx, box, dp(4), th.Hover)
	}
	lg := gtx
	room := size.X - dp(indTplText)
	if tools != nil {
		room -= 2 * dp(indTplIcon)
	}
	lg.Constraints = layout.Constraints{Max: image.Pt(max(room, 0), size.Y)}
	t := op.Offset(image.Pt(dp(indTplText), (size.Y-th.Measure(gtx, "Ag", kit.Roomy).Y)/2)).Push(gtx.Ops)
	th.Label(lg, label, kit.Roomy, th.Text)
	t.Pop()
	a.Layout(gtx, th, size, 4)
	if tools != nil {
		tools(gtx)
	}
}

// indTemplateTools draws a row's rename and delete buttons at its right end.
func (s *Shell) indTemplateTools(gtx layout.Context, row *indTplItem) {
	th, dp := s.th, gtx.Dp
	size := gtx.Constraints.Max
	for i, b := range []struct {
		a    *kit.Area
		icon *icons.Icon
		name string
	}{{&row.rename, icons.Edit, "Rename"}, {&row.del, icons.Trash, "Delete"}} {
		b.a.Label, b.a.Tip = b.name, kit.Tip{Name: b.name}
		w := dp(indTplIcon)
		r := image.Rect(size.X-(2-i)*w, 0, size.X-(1-i)*w, size.Y)
		t := op.Offset(r.Min).Push(gtx.Ops)
		if b.a.Hovered() {
			kit.Fill(gtx, image.Rectangle{Max: r.Size()}, dp(4), th.Hover)
		}
		it := op.Offset(image.Pt((w-dp(18))/2, (size.Y-dp(18))/2)).Push(gtx.Ops)
		b.icon.Draw(gtx, 18, th.Text)
		it.Pop()
		b.a.Layout(gtx, th, r.Size(), 4)
		t.Pop()
	}
}

// askSaveIndTemplate opens the dialog that asks the new template's name and what it remembers.
func (s *Shell) askSaveIndTemplate() {
	s.askTemplateName("Save indicator template", "Save", "", true, s.indTemplateTaken,
		func(name string, symbol, interval bool) { s.saveIndicatorTemplate(name, symbol, interval) })
}

// askRenameIndTemplate opens the dialog that renames template id.
func (s *Shell) askRenameIndTemplate(id string) {
	start := ""
	s.cfg.State.View(func(st *state.State) {
		if t, ok := st.IndicatorTemplates.Get(id); ok {
			start = str0(t.Name)
		}
	})
	s.askTemplateName("Rename template", "Rename", start, false,
		func(name string) bool { return s.indTemplateTakenBy(name, id) },
		func(name string, _, _ bool) { s.renameIndicatorTemplate(id, name) })
	s.tpl.name.refuse = true
}

// indTemplateTaken is whether a saved template has name.
func (s *Shell) indTemplateTaken(name string) bool { return s.indTemplateTakenBy(name, "") }

// indTemplateTakenBy is whether a template other than except has name.
func (s *Shell) indTemplateTakenBy(name, except string) bool {
	taken := false
	s.cfg.State.View(func(st *state.State) { taken = indTemplateIDOf(st, name, except) != "" })
	return taken
}

// indTemplateIDOf is the id of the template called name, other than except, or "".
func indTemplateIDOf(st *state.State, name, except string) string {
	for _, id := range st.IndicatorTemplates.Keys() {
		if t, _ := st.IndicatorTemplates.Get(id); id != except && str0(t.Name) == name {
			return id
		}
	}
	return ""
}

// saveIndicatorTemplate saves the indicators of the chart on screen as a template called name, with its symbol
// and its interval when the boxes say so, in one update. A template of that name is replaced, in its place
// and under its id. The entries keep their uids, which the sources between them name; applying gives each a
// new one (H8).
func (s *Shell) saveIndicatorTemplate(name string, rememberSymbol, rememberInterval bool) {
	name, ok := templateName(name)
	if !ok {
		return
	}
	sym, tf := s.shown.Symbol, s.shown.TF
	s.update(func(st *state.State) {
		if s.layoutGone(st) {
			return
		}
		t := state.IndicatorTemplate{Name: &name, Indicators: cloneIndicators(s.paneIndicators(st))}
		if t.Indicators == nil {
			t.Indicators = []state.Indicator{}
		}
		if rememberSymbol {
			t.Symbol = &sym
		}
		if rememberInterval {
			t.TF = &tf
		}
		if st.IndicatorTemplates == nil {
			st.IndicatorTemplates = state.NewOrdered[state.IndicatorTemplate]()
		}
		id := indTemplateIDOf(st, name, "")
		if id == "" {
			id = s.newTemplateID(st.IndicatorTemplates.Taken)
		} else if old, ok := st.IndicatorTemplates.Get(id); ok {
			t.Extra = old.Extra // what the build doesn't know of it stays
		}
		st.IndicatorTemplates.Set(id, t)
	})
}

// newTemplateID is a template id that taken says no one has: "t" and the shell's uid, as the browser's ids go.
func (s *Shell) newTemplateID(taken func(string) bool) string {
	for {
		id := "t" + s.nextUID()[1:]
		if !taken(id) {
			return id
		}
	}
}

// renameIndicatorTemplate gives template id the name, in one update. A name another template has is refused
// by the dialog; here it replaces nothing and the rename is dropped.
func (s *Shell) renameIndicatorTemplate(id, name string) {
	name, ok := templateName(name)
	if !ok {
		return
	}
	s.update(func(st *state.State) {
		t, ok := st.IndicatorTemplates.Get(id)
		if !ok || indTemplateIDOf(st, name, id) != "" {
			return
		}
		t.Name = &name
		st.IndicatorTemplates.Set(id, t)
	})
}

// deleteIndicatorTemplate takes template id away, in one update.
func (s *Shell) deleteIndicatorTemplate(id string) {
	s.update(func(st *state.State) { st.IndicatorTemplates.Delete(id) })
}

// copyIndicators is a copy of src with a new uid for each entry, as H8's apply and the layout's rows give
// them: a source that names another entry of src names that entry's new uid, and one that names none of them
// stays as it was. It returns the copy and the id of each entry that this build has no indicator for.
func (s *Shell) copyIndicators(src []state.Indicator) (out []state.Indicator, unknown []string) {
	out = cloneIndicators(src)
	uids := map[string]string{}
	for i := range out {
		fresh := s.nextUID()
		if out[i].UID != nil {
			uids[*out[i].UID] = fresh
		}
		out[i].UID = &fresh
	}
	for i := range out {
		out[i].Params = renameSources(out[i].Params, uids)
		if id := out[i].ID; id != nil && !s.knowsIndicator(*id) && !slices.Contains(unknown, *id) {
			unknown = append(unknown, *id)
		}
	}
	return out, unknown
}

// knowsIndicator is whether this build has indicator id. While the list of indicators hasn't come, every
// indicator counts as known.
func (s *Shell) knowsIndicator(id string) bool {
	st := &s.studies
	st.defsMu.Lock()
	defer st.defsMu.Unlock()
	if len(st.defs) == 0 {
		return true
	}
	_, ok := st.defs[id]
	return ok
}

// renameSources rewrites, in params, each text of the form "ind:<uid>:<key>" whose uid is in uids to the new
// uid, and keeps every other key as it was. params that has no such text is returned as it is.
func renameSources(params json.RawMessage, uids map[string]string) json.RawMessage {
	if len(params) == 0 || len(uids) == 0 {
		return params
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(params, &m) != nil {
		return params
	}
	changed := false
	for k, raw := range m {
		var v string
		if json.Unmarshal(raw, &v) != nil || !strings.HasPrefix(v, "ind:") {
			continue
		}
		parts := strings.SplitN(v, ":", 3)
		if len(parts) < 2 {
			continue
		}
		fresh, ok := uids[parts[1]]
		if !ok {
			continue
		}
		parts[1] = fresh
		if b, err := json.Marshal(strings.Join(parts, ":")); err == nil {
			m[k], changed = b, true
		}
	}
	if !changed {
		return params
	}
	b, err := json.Marshal(m)
	if err != nil {
		return params
	}
	return b
}

// appliedPart is what an apply or one of the layout's rows did to one chart: the indicators it took out and
// put in, which undo and redo exchange by uid, so that an indicator added or changed since, here or in
// another window, stays; and the drawings that went with the replaced panes. The symbol, interval and
// compares a template set are not undone.
type appliedPart struct {
	Slot          uint64
	Before, After []state.Indicator
	BeforeNil     bool // the pane had no indicators key, which undo leaves absent again if it can
	Symbol        string
	Changes       []drawings.Change
	Others        map[string][]drawings.Change
	Scopes        map[string]drawScope
}

// swapByUID takes out of cur the entries of out and puts the entries of in at their places, each unless cur
// has it already. An entry in both lists, one that the change left alone, and what is in neither, stays as it
// is in cur: there, or gone where another window removed it.
func swapByUID(cur, out, in []state.Indicator) ([]state.Indicator, bool) {
	changed := false
	kept := slices.DeleteFunc(cloneIndicators(cur), func(x state.Indicator) bool {
		if slices.ContainsFunc(out, func(o state.Indicator) bool { return sameIndicator(x, o) }) &&
			!slices.ContainsFunc(in, func(o state.Indicator) bool { return sameIndicator(x, o) }) {
			changed = true
			return true
		}
		return false
	})
	for i, e := range in {
		same := func(x state.Indicator) bool { return sameIndicator(x, e) }
		if slices.ContainsFunc(kept, same) || slices.ContainsFunc(out, same) {
			continue
		}
		kept = slices.Insert(kept, min(i, len(kept)), cloneIndicators([]state.Indicator{e})...)
		changed = true
	}
	return kept, changed
}

// layoutGone is whether the shell's layout was deleted elsewhere. It says so, as an edit that is dropped does,
// and the caller then changes nothing and pushes no undo entry.
func (s *Shell) layoutGone(st *state.State) bool {
	if s.layoutID == "" {
		return false
	}
	if _, ok := st.Layouts.Get(s.layoutID); ok {
		return false
	}
	s.Toast(droppedEdit, kit.Failure, 0)
	return true
}

// swapIndicators replaces, in the update st, the indicators of the chart sl with what next makes of them, and
// takes the drawings in the replaced indicators' panes out in the same update, from each list the chart keeps
// them in. It returns what undo needs, and false, having changed nothing, when the layout is gone.
func (s *Shell) swapIndicators(st *state.State, sl *slot, next func(old []state.Indicator) []state.Indicator) (part appliedPart, ok bool) {
	if s.layoutGone(st) {
		return part, false
	}
	s.within(sl, func() {
		cur := s.paneIndicators(st)
		old := cloneIndicators(cur)
		after := next(old)
		if after == nil {
			after = []state.Indicator{}
		}
		s.editPane(st, s.shown.Pane, func(p *state.Pane) { p.Indicators = cloneIndicators(after) })
		var gone []string
		for _, uid := range uidsOf(old) {
			if !slices.Contains(uidsOf(after), uid) {
				gone = append(gone, uid)
			}
		}
		own, others, scopes := s.paneDrawingsGone(st, gone, s.shown.Symbol)
		part = appliedPart{Slot: sl.id, Before: old, After: cloneIndicators(after), BeforeNil: cur == nil,
			Symbol: s.shown.Symbol, Changes: own, Others: others, Scopes: scopes}
		ok = true
	})
	return part, ok
}

// applyIndicatorTemplate puts template id on the chart on screen, in one update and one undo entry: the
// chart's indicators and their panes' drawings are replaced by the template's indicators, each with a new uid
// (H8), and the interval and the symbol are set when the template remembers them, on every chart that the
// layout's sync switches name. An indicator this build doesn't have is added as it is, kept in the pane, and a
// toast names it. A template that was deleted elsewhere does nothing.
func (s *Shell) applyIndicatorTemplate(id string) {
	sl := s.slot
	var unknown []string
	var part appliedPart
	var sym, tf *string
	s.cfg.State.View(func(st *state.State) {
		if t, ok := st.IndicatorTemplates.Get(id); ok {
			sym, tf = clonePtrS(t.Symbol), clonePtrS(t.TF)
		}
	})
	if sym != nil {
		s.rp.symbolWrite = true // the update ends a replay of a chart whose symbol changes (replayInUpdate)
		defer func() { s.rp.symbolWrite = false }()
	}
	done := false
	s.update(func(st *state.State) {
		t, ok := st.IndicatorTemplates.Get(id)
		if !ok {
			return
		}
		part, ok = s.swapIndicators(st, sl, func([]state.Indicator) []state.Indicator {
			var next []state.Indicator
			next, unknown = s.copyIndicators(t.Indicators)
			return next
		})
		if !ok {
			return
		}
		done = true
		if t.Symbol != nil {
			s.putOnTargets(st, s.grid.Sync.Symbol, func(p *state.Pane) { putSymbol(p, *t.Symbol) })
		}
		if t.TF != nil {
			s.putOnTargets(st, s.grid.Sync.Interval, func(p *state.Pane) { v := *t.TF; p.TF = &v })
		}
	})
	if !done {
		return
	}
	s.pushUndo(undoEntry{Label: "apply indicator template", Slot: sl.id, Applied: []appliedPart{part}})
	if sym != nil {
		s.linkSend(linkEvent{Kind: linkSymbol, Symbol: *sym})
	}
	if tf != nil {
		s.linkSend(linkEvent{Kind: linkInterval, Interval: *tf})
	}
	if len(unknown) > 0 {
		s.host.Toast("This build has no indicator "+strings.Join(unknown, ", ")+". It is kept in the chart and not shown.", kit.Info)
	}
}

func clonePtrS(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// putOnTargets writes put, inside the update st, to the pane of the chart the shell works on and to the panes
// it syncs with for the switch layoutOn, as syncPanes does.
func (s *Shell) putOnTargets(st *state.State, layoutOn bool, put func(p *state.Pane)) {
	targets := s.syncTargets(layoutOn, s.indexOf(s.slot))
	if len(targets) < 2 {
		s.editPane(st, s.shown.Pane, put)
		return
	}
	s.boundOrDropped(layouts.Edit(st, s.layoutID, s.cfg.Now(), func(l *state.Layout) {
		for _, t := range targets {
			for len(l.Panes) <= t {
				l.Panes = append(l.Panes, state.Pane{})
			}
			put(&l.Panes[t])
		}
	}))
}

// addIndicatorToLayout adds a copy of the indicator uid of the chart on screen, with a new uid each, to every
// other chart of the layout, in one update. Each chart that gets one has its own undo entry.
func (s *Shell) addIndicatorToLayout(uid string) {
	var src []state.Indicator
	for _, in := range s.shown.Indicators {
		if in.UID != nil && *in.UID == uid {
			src = cloneIndicators([]state.Indicator{in})
		}
	}
	if src == nil || len(s.slots) < 2 {
		return
	}
	s.toLayout("add indicator to layout", func(old []state.Indicator) []state.Indicator {
		copied, _ := s.copyIndicators(src)
		return append(old, copied...)
	})
}

// applyIndicatorsToLayout puts the indicators of the chart on screen on every other chart of the layout,
// replacing theirs, in one update (H7). A source between them names the new copy.
func (s *Shell) applyIndicatorsToLayout() {
	if len(s.slots) < 2 {
		return
	}
	src := cloneIndicators(s.shown.Indicators)
	s.toLayout("apply indicators to layout", func([]state.Indicator) []state.Indicator {
		copied, _ := s.copyIndicators(src)
		return copied
	})
}

// toLayout changes the indicators of every chart but the one on screen with next, in one update and one undo
// entry that has a part for each chart.
func (s *Shell) toLayout(label string, next func(old []state.Indicator) []state.Indicator) {
	from := s.slot
	var parts []appliedPart
	s.update(func(st *state.State) {
		for _, sl := range slices.Clone(s.slots) {
			if sl == from || !s.hasSlot(sl) {
				continue
			}
			part, ok := s.swapIndicators(st, sl, next)
			if !ok {
				return
			}
			parts = append(parts, part)
		}
	})
	if len(parts) > 0 {
		s.pushUndo(undoEntry{Label: label, Slot: from.id, Applied: parts})
	}
}

// indicatorMoreWidth is the width of the menu under an indicator's More button (P: the menu wasn't opened).
const indicatorMoreWidth unit.Dp = 330

// openIndicatorMore opens the menu of an indicator's More button, under the button: Add this indicator to the
// entire layout (H7), off while the layout has one chart.
func (s *Shell) openIndicatorMore(uid string) {
	_, r, ok := s.chart.LegendHover()
	at := image.Pt(r.Min.X, r.Max.Y)
	if !ok {
		at = image.Pt(0, 0)
	}
	var b menuBuild
	b.add("addtolayout", 10, 1, kit.MenuItem{Label: addToLayoutLabel, Disabled: len(s.slots) < 2}, func() { s.addIndicatorToLayout(uid) })
	c := s.chartCtx()
	c.Study = uid
	s.openWoven(legendMoreMenu, indicatorMoreWidth, s.weave(MenuLegendStudy, c, &b, false), at)
}
