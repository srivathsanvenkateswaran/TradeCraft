package shell

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// The Save button and the Manage layouts chevron, after Layout setup in the header's right group, and the
// chevron's menu. Measured as a visitor (measurements 31.1, 31.8); what a signed-in account shows, [A], wasn't
// measured, and what comes from it is marked (P).
const (
	// Save is 65 × 38 for its word: padding 0 6 0 5 around a box of at least 54 with the label in its middle.
	saveButtonPadL = 5
	saveButtonPadR = 6
	saveLabelMin   = 54
	saveLabelPad   = 12  // around a longer name in the box (P)
	saveLabelMax   = 160 // a longer name is cut off with "…" (P)
	// The Manage layouts chevron is 24 × 38; its fill under the pointer 20 × 34 (barInset).
	layoutsButtonWidth = 24
	// The menu is 200.9 wide for a visitor's rows; rows are 32 high (31.8).
	layoutsMenuWidth = 201
	// recentRows is how many layouts the menu's Recently used lists (P until [A]).
	recentRows = 5
)

// saveMark is the second line's colour, which marks unsaved changes in both themes (31.1).
var saveMark = theme.Hex("#2962ff")

// The shortcuts of the drawer's "Save chart layout" and "Load chart layout" (31.7).
var (
	saveKeys = kit.Shortcut{Mods: key.ModShortcut, Key: "S"}
	loadKeys = kit.Shortcut{Key: "."}
)

// The menu's rows (31.8 for a visitor's; the others P until [A]). TradingView's "Download chart data…" has no
// counterpart yet.
const (
	menuSaveLayout = "Save layout"
	menuRename     = "Rename…"
	menuCopy       = "Make a copy…"
	menuAutosave   = "Autosave"
	menuNewLayout  = "Create new layout…"
	menuOpenLayout = "Open layout…"
	menuRecent     = "Recently used"
)

// saveButton is the Save button, the Manage layouts chevron and its menu.
type saveButton struct {
	save, more kit.Area
	menu       kit.Menu
	acts       []func() // what each of the menu's items does, nil for a line, a header or the switch
	autosave   int      // the switch's item
}

// initSaveButton adds Save and Manage layouts to the header, after Layout setup, and ⌘S and "." to the
// window. New calls it.
func (s *Shell) initSaveButton() {
	b := &s.book.button
	b.save.Label = "Save"
	b.save.Tip = kit.Tip{Name: "Save layout", Keys: s.keysOf(saveKeys)}
	b.more.Label, b.more.Tip = "Manage layouts", kit.Tip{Name: "Manage layouts"}
	b.menu.MinWidth, b.menu.Flush, b.menu.Gap = layoutsMenuWidth, true, 2 // its top at 40 (31.8)
	s.addHeaderItem(headerItem{ID: "save", Group: rightGroup, Order: 1, Width: s.saveButtonWidth, Layout: s.layoutSaveButton})
	s.addHeaderItem(headerItem{
		ID: "layouts", Group: rightGroup, Order: 2,
		Width:  func(gtx layout.Context, _ bool) int { return gtx.Dp(layoutsButtonWidth) },
		Layout: s.layoutLayoutsButton,
	})
	s.addBinding(binding{Name: key.Name(saveKeys.Key), Mods: saveKeys.Mods, Web: true, Do: s.saveLayout})
	s.addBinding(binding{Name: key.Name(loadKeys.Key), Web: true, Do: s.openLoadDialog})
}

// saveLabel is the Save button's first line: the layout's name, or "Save" for an Unnamed one, as a visitor's
// page shows it (P until [A]).
func saveLabel(o layouts.Open) string {
	if o.Named {
		return o.Name
	}
	return "Save"
}

// unsaved is whether the shell's layout has changes that aren't saved: autosave is off and it has a draft.
func (s *Shell) unsaved() bool {
	o := s.book.open
	return o.Unsaved && !o.Autosave
}

// saveButtonWidth is the Save button's width for its label, in px.
func (s *Shell) saveButtonWidth(gtx layout.Context, _ bool) int {
	w := s.th.Measure(gtx, saveLabel(s.book.open), kit.Roomy).X
	box := min(max(gtx.Dp(saveLabelMin), w+gtx.Dp(saveLabelPad)), gtx.Dp(saveLabelMax))
	return gtx.Dp(saveButtonPadL) + box + gtx.Dp(saveButtonPadR)
}

// layoutSaveButton draws the Save button: the label, and under it a small "Save" in blue while changes aren't
// saved. A click saves (saveLayout).
func (s *Shell) layoutSaveButton(gtx layout.Context, r image.Rectangle, _ bool) {
	b, th := &s.book.button, s.th
	for b.save.Clicked(gtx) {
		s.saveLayout()
	}
	label, unsaved := saveLabel(s.book.open), s.unsaved()
	size := r.Size()
	barFill(gtx, th, image.Rectangle{Max: size}, &b.save, false, headerColoursOf(th.Name))
	box := image.Rect(gtx.Dp(saveButtonPadL), 0, size.X-gtx.Dp(saveButtonPadR), size.Y)
	top := th.Measure(gtx, label, kit.Roomy)
	top.X = min(top.X, box.Dx())
	if !unsaved {
		barLabel(gtx, th, box, label)
	} else {
		// Two lines, 18 and 10 high, in the middle of the button (P until [A]).
		mark := th.Measure(gtx, "Save", kit.Ten)
		y := (size.Y - top.Y - mark.Y) / 2
		t := op.Offset(image.Pt(box.Min.X+(box.Dx()-top.X)/2, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: top}
		th.Label(g, label, kit.Roomy, th.Text)
		t.Pop()
		t = op.Offset(image.Pt(box.Min.X+(box.Dx()-mark.X)/2, y+top.Y)).Push(gtx.Ops)
		g.Constraints = layout.Constraints{Max: mark}
		th.Label(g, "Save", kit.Ten, saveMark)
		t.Pop()
	}
	if b.save.Label != label {
		b.save.Label = label
	}
	b.save.Layout(gtx, th, size, barRadius)
}

// layoutLayoutsButton draws the Manage layouts chevron, which opens its menu, and does what was picked in it.
func (s *Shell) layoutLayoutsButton(gtx layout.Context, r image.Rectangle, _ bool) {
	b, th := &s.book.button, s.th
	for b.more.Clicked(gtx) {
		s.toggleLayoutsMenu()
	}
	s.layoutsMenuEvents(gtx)
	size := r.Size()
	b.more.Open = b.menu.IsOpen(&s.host)
	barFill(gtx, th, image.Rectangle{Max: size}, &b.more, false, headerColoursOf(th.Name))
	chevron(gtx, image.Rectangle{Max: size}, b.more.Open, th.Text)
	b.more.Layout(gtx, th, size, barRadius)
}

// layoutsMenuItems is the menu's rows for what the state has now, with what each does.
func (s *Shell) layoutsMenuItems() ([]kit.MenuItem, []func(), int) {
	o := s.shownLayout()
	items := []kit.MenuItem{
		{Label: menuSaveLayout, Keys: s.keysOf(saveKeys)},
		{Label: menuRename},
		{Label: menuCopy},
		{},
		{Label: menuAutosave, Trailing: kit.TrailingSwitch, On: o.Autosave},
		{},
		{Label: menuNewLayout},
		{},
		{Label: menuOpenLayout, Keys: loadKeys},
	}
	acts := []func(){
		s.saveLayout,
		func() { s.askLayoutName(nameRenameLayout) },
		s.copyLayout,
		nil, nil, nil,
		func() { s.askLayoutName(nameNewLayout) },
		nil,
		s.openLoadDialog,
	}
	var recent []layouts.Open
	for _, r := range s.recentLayouts(0) {
		if r.ID != o.ID && len(recent) < recentRows {
			recent = append(recent, r)
		}
	}
	if len(recent) > 0 {
		items = append(items, kit.MenuItem{Header: menuRecent})
		acts = append(acts, nil)
		for _, r := range recent {
			id := r.ID
			items = append(items, kit.MenuItem{Label: r.Name})
			acts = append(acts, func() { s.beforeLeaving(func() { s.openLayout(id) }) })
		}
	}
	return items, acts, 4
}

// toggleLayoutsMenu opens the Manage layouts menu under its chevron, or closes it.
func (s *Shell) toggleLayoutsMenu() {
	b := &s.book.button
	if b.menu.IsOpen(&s.host) {
		b.menu.Close(&s.host)
		return
	}
	b.menu.Items, b.acts, b.autosave = s.layoutsMenuItems()
	b.menu.Open(&s.host, &b.more.Button)
}

// layoutsMenuEvents does what was picked or switched in the menu.
func (s *Shell) layoutsMenuEvents(gtx layout.Context) {
	b := &s.book.button
	for {
		i, ok := b.menu.Toggled(gtx)
		if !ok {
			break
		}
		if i == b.autosave {
			on := !b.menu.Items[i].On
			b.menu.Items[i].On = on
			s.setAutosave(on)
		}
	}
	if i, ok := b.menu.Picked(gtx); ok && i < len(b.acts) && b.acts[i] != nil {
		b.acts[i]()
	}
}

// setAutosave turns autosave on or off, in one update of settings.autosave. Turned on, it saves the shell's
// layout's draft in the same update, as every edit from then on writes the layout itself (P until [A]).
func (s *Shell) setAutosave(on bool) {
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.Autosave = &on
		if on {
			layouts.Save(st, s.layoutID, now)
		}
	})
}
