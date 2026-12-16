package shell

import (
	"image"
	"slices"
	"strconv"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/state"
)

// A watchlist row's right-click menu (measurements 6.2, overview H7), 252 wide at the pointer with rows of 32,
// in the kit's context look: Flag/Unflag X (⌥↵) · the flag's colour · a line · Add X to watchlist › · Add X to
// compare · a line · Add section… · Add symbol. Files add rows to it (MenuWatchlistRow): PR 8's alert row is
// among the second group's. TradingView's Add note for X is left out (overview, "Out").
//
// tradingview.com draws the seven colours as a row of discs under Flag (48: discs of 16 in boxes of 28, in a
// row of 42); the kit's menu has rows of one label, so here they are a submenu, "Flag colour ›", each colour a
// row with its swatch, in tradingview.com's order and colours. A staying difference until the kit has such a
// row.
//
// The menu acts on the selected rows: those ⌘ or ⇧ and a click selected, or the right-clicked row alone, which
// is selected while its menu is open, with section 6.4's fill. Its labels name the symbol, or "2 symbols" (P).

// wlRowMenuWidth is the width of a row's right-click menu (measurements 6.2: 252, rows of 32).
const wlRowMenuWidth = 252

// The row menu's own rows' ids and orders, which a registered row is placed among (menurows.go).
const (
	wlRowFlag    = 10
	wlRowColour  = 20
	wlRowAddTo   = 30
	wlRowCompare = 40 // PR 8's alert row is 45
	wlRowSection = 60
	wlRowSymbol  = 70
)

// wlSubWidth is the submenus' least width (P).
const wlSubWidth = 180

// wlFlagKeys is ⌥↵, as the menu prints it.
var wlFlagKeys = kit.Shortcut{Mods: key.ModAlt, Key: "↵"}

// watchChosenRow is whether the table's row at flat, counted with the headings, is selected.
func (s *Shell) watchChosenRow(flat int) bool {
	wl := &s.watchlist
	if len(wl.chosen) == 0 {
		return false
	}
	sec, i := wl.table.SectionOf(flat)
	if sec < 0 || sec >= len(wl.secs) || i < 0 || i >= wl.secs[sec].n {
		return false
	}
	r := wl.rows[wl.secs[sec].from+i]
	return wl.chosen[wlChosenKey{r.list, r.sym}]
}

// chooseRow is ⌘ or ⇧ and a click on row i of section sec: ⌘ selects the row or takes it out of the
// selection, ⇧ selects the rows from the last one clicked to it, in the order on screen (P).
func (s *Shell) chooseRow(sec, i int, shift bool) {
	wl := &s.watchlist
	r := wl.rows[wl.secs[sec].from+i]
	k := wlChosenKey{r.list, r.sym}
	if wl.byMenu {
		wl.byMenu = false
		clear(wl.chosen)
	}
	if !shift {
		if wl.chosen[k] {
			delete(wl.chosen, k)
		} else {
			wl.chosen[k] = true
		}
		wl.anchor = k
		return
	}
	from := slices.IndexFunc(wl.rows, func(x wlRow) bool { return x.list == wl.anchor.list && x.sym == wl.anchor.sym })
	to := wl.secs[sec].from + i
	if from < 0 {
		from = to
	}
	clear(wl.chosen)
	for j := min(from, to); j <= max(from, to); j++ {
		wl.chosen[wlChosenKey{wl.rows[j].list, wl.rows[j].sym}] = true
	}
}

// openWatchRowMenu opens the right-click menu of the row at p, in px from the rows' top left, for the
// selected rows: the right-clicked one alone unless it is among them. A heading has none.
func (s *Shell) openWatchRowMenu(gtx layout.Context, p f32.Point) {
	wl := &s.watchlist
	sec, i, _, ok := wl.rowAt(gtx, p)
	if !ok || i < 0 || sec >= len(wl.secs) || i >= wl.secs[sec].n {
		return
	}
	row := wl.rows[wl.secs[sec].from+i]
	if k := (wlChosenKey{row.list, row.sym}); !wl.chosen[k] {
		clear(wl.chosen)
		wl.chosen[k], wl.byMenu = true, true
	}
	syms := s.chosenSymbols()
	c := menuCtx{Slot: s.cur(), Symbol: row.sym, List: wl.secs[sec].name, Rows: syms}
	m := &wl.rowMenu
	b := s.buildRowMenu(c, row.sym)
	m.ctx = c
	m.woven = s.weave(MenuWatchlistRow, c, &b, false)
	if len(m.woven.items) == 0 {
		return
	}
	m.menu.Context, m.menu.MinWidth, m.menu.Items = true, wlRowMenuWidth, m.woven.items
	at := wl.drag.origin.Add(image.Pt(int(p.X), int(p.Y)))
	m.menu.OpenAt(&s.host, image.Rectangle{Min: at, Max: at})
}

// buildRowMenu is the row menu's own rows for c, whose row is that of sym.
func (s *Shell) buildRowMenu(c menuCtx, sym string) menuBuild {
	var b menuBuild
	syms := c.Rows
	name := ticker(sym)
	if len(syms) > 1 {
		name = strconv.Itoa(len(syms)) + " symbols"
	}
	// tradingview.com's row reads the same for a flagged and an unflagged symbol (measurements 48).
	b.add("flag", wlRowFlag, 1, kit.MenuItem{Label: "Flag/Unflag " + name, Keys: wlFlagKeys}, func() { s.toggleFlags(syms) })
	var colours []kit.MenuItem
	var picks []func()
	for _, col := range wlFlagColours {
		on := !slices.ContainsFunc(syms, func(x string) bool { return s.flagOf(x) != col.id })
		colours = append(colours, kit.MenuItem{Label: col.name, Swatch: col.col, Checked: on})
		picks = append(picks, func() { s.setFlag(syms, col.id) })
	}
	b.add("flagColour", wlRowColour, 1, kit.MenuItem{Label: "Flag colour", Sub: colours, SubWidth: wlSubWidth}, nil)
	b.sub(picks)

	var lists []kit.MenuItem
	var adds []func()
	for _, l := range s.shown.Lists {
		has := !slices.ContainsFunc(syms, func(x string) bool { return !slices.Contains(l.Symbols, x) })
		lists = append(lists, kit.MenuItem{Label: l.Name, Checked: has, Disabled: has})
		adds = append(adds, func() { s.addSymbolsTo(l.Name, syms) })
	}
	b.add("addTo", wlRowAddTo, 2, kit.MenuItem{Label: "Add " + name + " to watchlist", Sub: lists, SubWidth: wlSubWidth}, nil)
	b.sub(adds)
	b.add("compare", wlRowCompare, 2, kit.MenuItem{Label: "Add " + name + " to compare"}, func() {
		for _, x := range syms {
			s.addCompare(c.Slot, x, chart.ComparePercent)
		}
	})

	// Sections are a list's: a flagged list has none, and neither is a symbol added to one.
	inList := c.List != ""
	b.add("section", wlRowSection, 3, kit.MenuItem{Label: "Add section…", Disabled: !inList}, func() {
		s.watchlist.named.openSection(s, c.List, sym)
	})
	b.add("symbol", wlRowSymbol, 3, kit.MenuItem{Label: "Add symbol"}, s.openAddSymbol)
	return b
}

// addSymbolsTo puts syms at the end of the list called list, those it hasn't, in one change.
func (s *Shell) addSymbolsTo(list string, syms []string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		changed := false
		for _, sym := range syms {
			changed = watch.Add(lists, list, sym) || changed
		}
		if changed {
			st.Watchlists = lists
		}
	})
}
