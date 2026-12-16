package shell

import (
	"image"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// The Save button and the Manage layouts chevron, after Layout setup in the header's right group, and the
// chevron's menu. Measured as a visitor (measurements 31.1, 31.8) and signed in (35.1, 35.2); what the second
// pass didn't reach is marked (P).
const (
	// Save is 65 × 38 for its word: padding 0 6 0 5 around a box of at least 54 with the label in its middle.
	// A longer name has the box at its own width: "Unnamed" is 73.1 wide (35.1).
	saveButtonPadL = 5
	saveButtonPadR = 6
	saveLabelMin   = 54
	saveLabelMax   = 160 // a longer name is cut off with "…" (P)
	// The Manage layouts chevron is 24 × 38; its fill under the pointer 20 × 34 (barInset).
	layoutsButtonWidth = 24
	// The menu is 200.9 wide for a visitor's rows; rows are 32 high (31.8).
	layoutsMenuWidth = 201
	// recentRows is how many layouts the menu's Recently used lists (P: the account measured had one).
	recentRows = 5
)

// saveMark is the second line's colour, which marks unsaved changes in both themes (31.1).
var saveMark = theme.Hex("#2962ff")

// The shortcuts of the drawer's "Save chart layout" and "Load chart layout" (31.7).
var (
	saveKeys = kit.Shortcut{Mods: key.ModShortcut, Key: "S"}
	loadKeys = kit.Shortcut{Key: "."}
)

// The menu's rows (31.8 for a visitor's, 35.2 signed in). TradingView's "Download chart data…" and "Share
// layout" have no counterpart.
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
	acts       []func()  // what each of the menu's items does, nil for a line, a header or the switch
	woven      wovenMenu // the rows with the registered ones, for a registered switch row's toggle
	autosave   int       // the switch's item
}

// initSaveButton adds Save and Manage layouts to the header, after Layout setup, and ⌘S and "." to the
// window. New calls it.
func (s *Shell) initSaveButton() {
	b := &s.book.button
	b.save.Label = "Save"
	b.save.Tip = s.saveTip()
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

// saveLabel is the Save button's first line: the layout's name, "Unnamed" included (35.1).
func saveLabel(o layouts.Open) string { return o.Name }

// The Save button's tooltip: "All changes saved" while nothing is unsaved, else the button's label and ⌘ S
// (35.1).
const saveTipSaved = "All changes saved"

// saveTip is the Save button's tooltip for the state it is in.
func (s *Shell) saveTip() kit.Tip {
	if !s.unsaved() {
		return kit.Tip{Name: saveTipSaved}
	}
	return kit.Tip{Name: "Save layout", Keys: s.keysOf(saveKeys)}
}

// unsaved is whether the shell's layout has changes that aren't saved: autosave is off and it has a draft.
func (s *Shell) unsaved() bool {
	o := s.book.open
	return o.Unsaved && !o.Autosave
}

// saveButtonWidth is the Save button's width for its label, in px.
func (s *Shell) saveButtonWidth(gtx layout.Context, _ bool) int {
	w := s.th.Measure(gtx, saveLabel(s.book.open), kit.Roomy).X
	box := min(max(gtx.Dp(saveLabelMin), w), gtx.Dp(saveLabelMax))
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
		// Two lines, 18 and 10 high, in the middle of the button (P).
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
	b.save.Tip = s.saveTip()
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

// layoutsMenuItems is the menu's rows for what the state has now, with what each does, in TradingView's order
// (35.2): Save layout, which is dimmed while nothing is unsaved, Autosave, Make a copy…, Rename…, Create new
// layout…, Recently used with the open layout's row selected, and Open layout….
func (s *Shell) layoutsMenuItems() ([]kit.MenuItem, []func(), int) {
	o := s.shownLayout()
	items := []kit.MenuItem{
		{Label: menuSaveLayout, Keys: s.keysOf(saveKeys), Disabled: !s.unsaved()},
		{Label: menuAutosave, Trailing: kit.TrailingSwitch, On: o.Autosave},
		{Label: menuCopy},
		{Label: menuRename},
		{},
		{Label: menuNewLayout},
	}
	acts := []func(){
		s.saveLayout,
		nil,
		s.copyLayout,
		func() { s.askLayoutName(nameRenameLayout) },
		nil,
		func() { s.askLayoutName(nameNewLayout) },
	}
	// The header draws the line above itself. The open layout is listed, selected, among the others by the
	// time each was opened.
	items = append(items, kit.MenuItem{Header: menuRecent})
	acts = append(acts, nil)
	// The open layout is always listed: when five others were opened since, it takes the last row.
	recent := s.recentLayouts(0)
	if len(recent) > recentRows {
		keep := recent[:recentRows]
		if !slices.ContainsFunc(keep, func(r layouts.Open) bool { return r.ID == o.ID }) {
			if i := slices.IndexFunc(recent, func(r layouts.Open) bool { return r.ID == o.ID }); i >= 0 {
				keep[recentRows-1] = recent[i]
			}
		}
		recent = keep
	}
	listed := 0
	for _, r := range recent {
		listed++
		id := r.ID
		items = append(items, kit.MenuItem{Label: r.Name, Detail: layoutDetail(r, false), Picked: id == o.ID})
		acts = append(acts, func() {
			if id != s.layoutID {
				s.beforeLeaving(func() { s.openLayout(id) })
			}
		})
	}
	if listed == 0 { // a state that has no layouts yet: the open one is the Unnamed layout
		items = append(items, kit.MenuItem{Label: o.Name, Detail: layoutDetail(o, false), Picked: true})
		acts = append(acts, nil)
	}
	items = append(items, kit.MenuItem{}, kit.MenuItem{Label: menuOpenLayout, Keys: loadKeys})
	acts = append(acts, nil, s.openLoadDialog)
	// The rows' orders and groups are what a registered row is placed by (menurows.go): Save 10, Autosave
	// 20, Make a copy 30, Rename 40; New layout 50, the heading 60 and the recent layouts from 61; Open
	// layout 100.
	var b menuBuild
	group, order := 1, 0
	for i, it := range items {
		switch {
		case it.Label == "" && it.Header == "":
			group++
			continue
		case it.Label == menuOpenLayout:
			order = 100
		case it.Header != "" || order < 60:
			order += 10
		default:
			order++
		}
		b.add("", order, group, it, acts[i])
	}
	w := s.weave(MenuLayouts, s.chartCtx(), &b, false)
	s.book.woven = w
	return w.items, w.acts, w.at[1]
}

// layoutDetail is the second line of a layout's row: its charts' symbols and its interval, "NIFTY, D" in the
// menu and "NIFTY, 1D" in the Layouts dialog, which spells a one-unit interval out (35.2, 35.3).
func layoutDetail(o layouts.Open, long bool) string {
	tf := slotViewOf(o.Panes, o.Active).TF
	if short := tfLabel(tf); !long {
		tf = short
	} else if len(short) == 1 && strings.Contains("DWM", short) {
		tf = "1" + short
	}
	return shortSymbols(chartsOf(o)) + ", " + tf
}

// detailSymbolsMax is how long the symbols of a row's second line may be, so that the interval and the time
// after them keep their place in the menu and in the Layouts dialog.
const detailSymbolsMax = 24

// shortSymbols cuts a list of symbols ("A, B, C") after the last whole symbol that fits detailSymbolsMax,
// with "…" for the rest. The first symbol is always kept, cut itself if it must.
func shortSymbols(list string) string {
	if utf8.RuneCountInString(list) <= detailSymbolsMax {
		return list
	}
	parts := strings.Split(list, ", ")
	out := parts[0]
	for _, p := range parts[1:] {
		if utf8.RuneCountInString(out)+2+utf8.RuneCountInString(p)+1 > detailSymbolsMax {
			break
		}
		out += ", " + p
	}
	if r := []rune(out); len(r) > detailSymbolsMax-1 {
		out = string(r[:detailSymbolsMax-1])
	}
	return out + "…"
}

// toggleLayoutsMenu opens the Manage layouts menu under its chevron, or closes it.
func (s *Shell) toggleLayoutsMenu() {
	b := &s.book.button
	if b.menu.IsOpen(&s.host) {
		b.menu.Close(&s.host)
		return
	}
	b.menu.Items, b.acts, b.autosave = s.layoutsMenuItems()
	b.woven = s.book.woven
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
		} else {
			b.woven.toggle(i, b.menu.Items) // a registered switch row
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
