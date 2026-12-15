package shell

import (
	"slices"
	"strconv"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// The column's modes and toggles: the pointer's mode (Cross, Dot, Arrow, the two line cursors and the
// Eraser, measurements 24.8), Magnet, Keep drawing, Lock, Hide and Remove (24.9).

// cursors is the Cursors flyout's rows in TradingView's order (24.4), without Demonstration and Magic, which
// wait for stage 7; the Eraser is under a line. The descriptions of Horizontal cursor and Vertical cursor are
// ours: the drawing-tools spec has none for them.
var cursors = []cursorInfo{
	crossCursor,
	{"hline", "Horizontal cursor", icons.CursorHline,
		"Only the crosshair's horizontal line, to read one price across the chart."},
	{"vline", "Vertical cursor", icons.CursorVline,
		"Only the crosshair's vertical line, to line up one time across the panes."},
	{"dot", "Dot", icons.CursorDot, "Like Cross, but the pointer itself is a small dot."},
	{"arrow", "Arrow", icons.CursorArrow, "A plain mouse arrow, for when the crosshair lines get in the way."},
	{"eraser", "Eraser", icons.Eraser, "Click any drawing to delete it. Stays on until you pick another tool."},
}

// eraserID is the Eraser's id: it isn't kept in Prefs.Draw.Cursor (24.8).
const eraserID = "eraser"

// chartCursors is each cursor's chart.Cursor.
var chartCursors = map[string]chart.Cursor{
	"cross": chart.CursorCross, "dot": chart.CursorDot, "arrow": chart.CursorArrow, "hline": chart.CursorHLine,
	"vline": chart.CursorVLine, eraserID: chart.CursorEraser,
}

// cursorOf is the cursor with that id, Cross for one the app doesn't know.
func cursorOf(id string) cursorInfo {
	for _, c := range cursors {
		if c.id == id {
			return c
		}
	}
	return crossCursor
}

// cursorNow is the pointer's mode: the Eraser while it is on, else the kept one.
func (s *Shell) cursorNow() cursorInfo {
	if s.bar.eraser {
		return cursorOf(eraserID)
	}
	var id string
	s.prefs.view(func(p *Prefs) { id = p.Draw.Cursor })
	return cursorOf(id)
}

// pickCursor makes id the pointer's mode and disarms a tool. Every mode but the Eraser is kept; a new window
// starts on the kept one (24.8).
func (s *Shell) pickCursor(id string) {
	s.chart.ArmTool("")
	s.bar.eraser = id == eraserID
	if s.bar.eraser {
		return
	}
	id = cursorOf(id).id
	s.prefs.change(func(p *Prefs) bool {
		if p.Draw.Cursor == id || p.Draw.Cursor == "" && id == "cross" {
			return false
		}
		p.Draw.Cursor = id
		return true
	})
}

// endEraser turns the Eraser off: Esc, and a tool armed.
func (s *Shell) endEraser() { s.bar.eraser = false }

// syncModes gives the chart the pointer's mode, the toggles (drawMode) and the plus button's tick. It runs in every frame before the
// chart is laid out, so a toggle, a pick or a change from the other window shows in that frame; a tool armed
// by any means (the column, a key) ends the Eraser.
func (s *Shell) syncModes() {
	if s.chart.Tool() != "" {
		s.endEraser()
	}
	if s.closing {
		s.chart.SetCursor(chart.CursorArrow) // the pointer is the system's: nothing is drawn in its place
	} else {
		s.chart.SetCursor(chartCursors[s.cursorNow().id])
	}
	s.chart.SetDrawMode(s.drawMode())
	s.chart.PlusButton = s.plusButtonOn() // the price scale's menu's tick (scalemenu.go)
	s.chart.NavButtons = true
	s.chart.HoldTip = s.holdTipOn() // the Cursors flyout's switch
	_, studies := s.hiding()
	s.chart.SetHideStudies(studies)
}

// drawMode is what the toggles say: the magnet and its mode and Lock all and Hide all from Prefs.Draw, Keep
// drawing from the state's settings.stayInDrawMode, which today's browser version reads too.
func (s *Shell) drawMode() chart.DrawMode {
	m := chart.DrawMode{Keep: s.shown.Keep, Touch: s.touch.Load()}
	s.prefs.view(func(p *Prefs) {
		m.Magnet = drawings.Magnet{On: p.Draw.Magnet, Mode: magnetMode(p.Draw.MagnetMode)}
		m.LockAll = p.Draw.LockAll
	})
	m.HideAll, _ = s.hiding()
	return m
}

// hiding is what Hide hides now: the drawings, the indicators, or both, by its mode (24.9; the mode is
// "drawings" until a row of its menu picks another, as tradingview.com's was found).
func (s *Shell) hiding() (drawings, indicators bool) {
	s.prefs.view(func(p *Prefs) {
		if !p.Draw.HideAll {
			return
		}
		switch p.Draw.HideMode {
		case "indicators":
			indicators = true
		case "all":
			drawings, indicators = true, true
		default:
			drawings = true
		}
	})
	return drawings, indicators
}

// magnetMode is the stored mode: Strong at first, as tradingview.com's (24.9).
func magnetMode(mode string) drawings.MagnetMode {
	if mode == "weak" {
		return drawings.MagnetWeak
	}
	return drawings.MagnetStrong
}

// cmdKey is how the window's system names the key that turns the magnet the other way: ⌘ on a Mac, Ctrl
// elsewhere (25.1).
func (s *Shell) cmdKey() string {
	if s.cfg.GOOS == "darwin" || s.cfg.GOOS == "ios" {
		return "⌘"
	}
	return "Ctrl"
}

// magnetTip is the magnet's tooltip: our sentence on two lines with the key (TradingView's bubble and its
// sentence aren't shown).
func (s *Shell) magnetTip() kit.Tip {
	k := s.cmdKey()
	return kit.Tip{Name: "Snap new points to a bar's open, high, low or close", Keys: kit.Shortcut{Key: k},
		Desc: "Hold " + k + " while you click to turn it the other way for that point."}
}

// setMagnet turns the magnet on or off, in mode when it isn't "".
func (s *Shell) setMagnet(on bool, mode string) {
	s.prefs.change(func(p *Prefs) bool {
		was := p.Draw
		p.Draw.Magnet = on
		if mode != "" {
			p.Draw.MagnetMode = mode
		}
		return was.Magnet != p.Draw.Magnet || was.MagnetMode != p.Draw.MagnetMode
	})
}

// magnetRows is the Magnets menu: Weak magnet and Strong magnet with their icons, the current mode picked
// while the magnet is on. "Snap to indicators" isn't shown (overview, "In and out").
func (s *Shell) magnetRows() ([]kit.MenuItem, []barMenuRow) {
	var on bool
	var mode drawings.MagnetMode
	s.prefs.view(func(p *Prefs) { on, mode = p.Draw.Magnet, magnetMode(p.Draw.MagnetMode) })
	return []kit.MenuItem{
		{Label: "Weak magnet", Icon: icons.Magnet, Picked: on && mode == drawings.MagnetWeak},
		{Label: "Strong magnet", Icon: icons.MagnetStrong, Picked: on && mode == drawings.MagnetStrong},
	}, []barMenuRow{
		{pick: func() { s.setMagnet(true, "weak") }},
		{pick: func() { s.setMagnet(true, "strong") }},
	}
}

// setKeep writes settings.stayInDrawMode: one update, which isn't an undo entry.
func (s *Shell) setKeep(on bool) {
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.StayInDrawMode = &on
	})
}

// toggleItems is the column's third group: Magnet and Keep drawing (Task D24), Lock and Hide (Task D25).
func (s *Shell) toggleItems() []barItem {
	d := &s.bar
	var on bool
	var mode drawings.MagnetMode
	s.prefs.view(func(p *Prefs) { on, mode = p.Draw.Magnet, magnetMode(p.Draw.MagnetMode) })
	magnet := d.button("magnet")
	magnet.Icon = icons.MagnetStrong
	if mode == drawings.MagnetWeak {
		magnet.Icon = icons.Magnet
	}
	magnet.Tip, magnet.On = s.magnetTip(), on
	magnet.ArrowTip, magnet.Open = kit.Tip{Name: "Magnets"}, s.barMenuOpen("magnet")

	keep := d.button("keep")
	keep.Icon, keep.On = icons.KeepDrawing, s.shown.Keep
	keep.Tip = kit.Tip{Name: "Keep drawing",
		Desc: "Keeps the same tool picked after you finish a drawing, so you can draw several in a row."}
	return []barItem{
		{key: "magnet", group: barToggles, b: magnet, click: func() { s.setMagnet(!on, "") },
			arrow: func() { s.toggleBarMenu("magnet", true, s.magnetRows) }},
		{key: "keep", group: barToggles, b: keep, click: func() { s.setKeep(!s.shown.Keep) }},
		s.lockItem(),
		s.hideItem(),
		s.syncItem(),
	}
}

// syncItem is the globe: where new drawings are kept, set in its menu (H1). TradingView's globe sits in the
// column's toggles; its click opens the menu here, and is the mode's tooltip (P until [A]).
func (s *Shell) syncItem() barItem {
	b := s.bar.button("sync")
	mode := s.drawingsSync()
	b.Icon, b.On = icons.Globe, mode != syncOff
	name := map[string]string{syncOff: "New drawings: not synced", syncLayout: "New drawings: synced in layout",
		syncGlobal: "New drawings: synced globally"}[mode]
	b.Tip = kit.Tip{Name: name, Desc: "Where new drawings are kept: on this chart, on every chart of the symbol in the layout, or on every layout."}
	b.ArrowTip, b.Open = kit.Tip{Name: "Sync drawings"}, s.barMenuOpen("sync")
	open := func() { s.toggleBarMenu("sync", false, s.syncRows) }
	return barItem{key: "sync", group: barToggles, b: b, click: open, arrow: open}
}

// syncRows is the globe's menu: the three modes, the one in use checked.
func (s *Shell) syncRows() ([]kit.MenuItem, []barMenuRow) {
	on := scopeGlobal
	switch s.drawingsSync() {
	case syncOff:
		on = scopeChart
	case syncLayout:
		on = scopeLayout
	}
	set := func(mode string) func() { return func() { s.setDrawingsSync(mode) } }
	return syncRowsOf(on), []barMenuRow{{pick: set(syncOff)}, {pick: set(syncLayout)}, {pick: set(syncGlobal)}}
}

// The rows below marked (P) are the drawing-tools spec's section 3 as written: what Lock, Hide and Remove do
// to drawings wasn't seen on tradingview.com without an account (24.9, 25), and measurements section 30
// doesn't have it either.

// lockItem is Lock: a toggle without a menu (overview, decision 8). While it is on every drawing can be
// selected and none moves or shows handles (25.1's locked drawing, the chart's LockAll). Its name is
// TradingView's (24.3), whose Lock covers indicators too (24.9's mode "all"); the app's locks drawings only, as
// nothing moves an indicator yet, and the description says so.
func (s *Shell) lockItem() barItem {
	var on bool
	s.prefs.view(func(p *Prefs) { on = p.Draw.LockAll })
	b := s.bar.button("lock")
	b.On, b.Icon, b.Tip = on, icons.LockOpen, kit.Tip{Name: "Lock drawings and indicators",
		Desc: "Stops drawings from being moved by accident."}
	if on {
		b.Icon, b.Tip.Name = icons.Lock, "Unlock drawings and indicators"
	}
	return barItem{key: "lock", group: barToggles, b: b, click: func() {
		s.prefs.change(func(p *Prefs) bool { p.Draw.LockAll = !on; return true })
	}}
}

// hideItem is Hide: a toggle, and its menu "Hide options" of what it covers.
func (s *Shell) hideItem() barItem {
	var on bool
	s.prefs.view(func(p *Prefs) { on = p.Draw.HideAll })
	b := s.bar.button("hide")
	b.On, b.Icon = on, icons.Eye
	b.Tip = kit.Tip{Name: "Hide all drawings", Keys: s.keysOf(hideAllKeys),
		Desc: "Hides all drawings so you see the bare chart; click again to bring them back."}
	if on {
		b.Icon, b.Tip.Name = icons.EyeOff, "Show all drawings"
	}
	b.ArrowTip, b.Open = kit.Tip{Name: "Hide options"}, s.barMenuOpen("hide")
	return barItem{key: "hide", group: barToggles, b: b, click: s.toggleHideAll,
		arrow: func() { s.toggleBarMenu("hide", false, s.hideRows) }}
}

// toggleHideAll is Hide's click and ⌘⌥H.
func (s *Shell) toggleHideAll() {
	s.prefs.change(func(p *Prefs) bool { p.Draw.HideAll = !p.Draw.HideAll; return true })
}

// hideRows is the menu "Hide options": Hide drawings, Hide indicators and Hide all, 32 dp text rows. A row
// sets what Hide covers and turns it on (P, as the Magnets rows do). tradingview.com's "Hide positions and
// orders" isn't there: the app has none.
func (s *Shell) hideRows() ([]kit.MenuItem, []barMenuRow) {
	set := func(mode string) func() {
		return func() {
			s.prefs.change(func(p *Prefs) bool { p.Draw.HideMode, p.Draw.HideAll = mode, true; return true })
		}
	}
	return []kit.MenuItem{{Label: "Hide drawings"}, {Label: "Hide indicators"}, {Label: "Hide all"}},
		[]barMenuRow{{pick: set("drawings")}, {pick: set("indicators")}, {pick: set("all")}}
}

// showDrawingsAgain is what placing a drawing while Hide hides the drawings does: Hide goes off, so that
// the new drawing shows (P).
func (s *Shell) showDrawingsAgain() {
	if d, _ := s.hiding(); d {
		s.prefs.change(func(p *Prefs) bool { p.Draw.HideAll = false; return true })
	}
}

// removeItem is Remove, the column's fourth group: its click removes every drawing of the symbol on screen
// at once, its menu "Remove options" drawings, indicators or both. No confirmation: undo brings them back
// (design, "Undo instead of confirm()").
func (s *Shell) removeItem() barItem {
	b := s.bar.button("remove")
	b.Icon = icons.Trash
	b.Tip = kit.Tip{Name: "Remove objects", Desc: "Deletes all drawings, or indicators too from its menu. Undo brings them back."}
	b.ArrowTip, b.Open = kit.Tip{Name: "Remove options"}, s.barMenuOpen("remove")
	return barItem{key: "remove", group: barRemove, b: b, click: func() { s.removeAll(true, false) },
		arrow: func() { s.toggleBarMenu("remove", false, s.removeRows) }}
}

// keptByRemoveAll is what Remove leaves of a symbol's drawings (P), as today's browser version leaves it
// (keptByRemoveAll in web/js/drawings.js): those the app doesn't show (a type it doesn't know, a drawing
// hidden in the file, one in the pane of an indicator that isn't among uids, as a hand-edited file can have),
// which the user can't see, and the locked ones unless "Always remove locked drawings" is on, as TradingView's
// switch says. While Lock is on every drawing is locked, as it is for the Eraser (lockAll).
func keptByRemoveAll(list []state.Drawing, removeLocked, lockAll bool, uids []string) []state.Drawing {
	var kept []state.Drawing
	for _, raw := range list {
		d, ok := drawings.Decode(raw)
		orphan := ok && d.Pane() != "" && !slices.Contains(uids, d.Pane())
		if !ok || orphan || d.Hidden() || (d.Locked() || lockAll) && !removeLocked {
			kept = append(kept, raw)
		}
	}
	return kept
}

// removeLocked is the switch "Always remove locked drawings".
func (s *Shell) removeLocked() (on bool) {
	s.prefs.view(func(p *Prefs) { on = p.Draw.RemoveLocked })
	return on
}

// keptByRemove is keptByRemoveAll with the switch and Lock as the window has them, and uids the indicators of
// the pane on screen.
func (s *Shell) keptByRemove(list []state.Drawing, uids []string) []state.Drawing {
	var lockAll bool
	s.prefs.view(func(p *Prefs) { lockAll = p.Draw.LockAll })
	return keptByRemoveAll(list, s.removeLocked(), lockAll, uids)
}

// paneIndicators is the indicators of the pane of the chart the shell works on, in its layout in st.
func (s *Shell) paneIndicators(st *state.State) []state.Indicator {
	if p := paneIn(st, s.layoutID, s.shown.Pane); p != nil {
		return p.Indicators
	}
	return nil
}

// removeAll removes the shown symbol's drawings, the pane's indicators, or both, in one update and one undo
// entry. What it leaves of the drawings is (P) (keptByRemoveAll).
func (s *Shell) removeAll(drawingsToo, indicatorsToo bool) {
	sym := s.shown.Symbol
	var changes []drawings.Change
	var others map[string][]drawings.Change
	var inds *removedIndicators
	var scopes map[string]drawScope
	p := s.shown.Pane
	s.update(func(st *state.State) {
		if s.layoutGone(st) {
			return
		}
		before, was, _ := s.readDrawings(st, p, sym)
		scopes = was
		defer func() { // the symbol's drawings that this update took, also with their indicator
			after, _, _ := s.readDrawings(st, p, sym)
			changes = drawings.Diff(before, after)
		}()
		if drawingsToo {
			after := s.keptByRemove(before, uidsOf(s.paneIndicators(st)))
			if cs := drawings.Diff(before, after); len(cs) > 0 {
				s.writeDrawings(st, p, sym, after, nil)
			}
		}
		if !indicatorsToo {
			return
		}
		r := &removedIndicators{}
		if inds := s.paneIndicators(st); len(inds) > 0 {
			r.Inds = cloneIndicators(inds)
			for i := range r.Inds {
				r.At = append(r.At, i)
			}
			s.editPane(st, s.shown.Pane, func(p *state.Pane) { p.Indicators = []state.Indicator{} })
		}
		// The volume is an indicator on tradingview.com, which Remove counts and takes (the comparison of
		// 2026-12-09); the state keeps it as settings.volume.
		if volumeShown(st) {
			r.Volume = true
			if st.Settings == nil {
				st.Settings = &state.Settings{}
			}
			r.Was = clonePtr(st.Settings.Volume)
			off := false
			st.Settings.Volume = &off
		}
		// A volume hidden with the legend's eye keeps its row with Show, and is counted and taken as an
		// indicator that is hidden (P: TradingView's Remove of a hidden study wasn't seen; it lists one).
		if !r.Volume && s.studies.volumeRow {
			r.HiddenRow = true
			s.studies.volumeRow = false
		}
		if len(r.Inds) > 0 || r.Volume || r.HiddenRow {
			inds = r
		}
		// The drawings in the removed indicators' panes go with them, on every symbol.
		var gone map[string]drawScope
		_, others, gone = s.paneDrawingsGone(st, uidsOf(r.Inds), sym)
		for id, sc := range gone {
			scopes[id] = sc
		}
	})
	if len(changes) == 0 && inds == nil {
		return
	}
	label := "remove all drawings"
	switch {
	case !drawingsToo || len(changes) == 0: // the drawings of the indicators' panes go with them
		label = "remove all indicators"
	case inds != nil:
		label = "remove all drawings and indicators"
	}
	// The selection goes with its drawing when the sync shows the list (showDrawings).
	e := undoEntry{Label: label, Symbol: sym, Changes: changes, Others: others, Indicators: inds, Scopes: scopes}
	if len(changes) == 0 {
		e.Symbol = "" // the pane's indicators belong to no symbol
	}
	s.pushUndo(e)
}

// counted is "1 drawing", "3 drawings", "0 drawings": the singular for 1, as measured (24.4).
func counted(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + one + "s"
}

// removeRows is the menu "Remove options" with live counts: what each row would remove (P, keptByRemoveAll),
// a line, and the switch "Always remove locked drawings".
func (s *Shell) removeRows() ([]kit.MenuItem, []barMenuRow) {
	removeLocked := s.removeLocked()
	var list []state.Drawing
	s.cfg.State.View(func(st *state.State) { list, _, _ = s.readDrawings(st, s.shown.Pane, s.shown.Symbol) })
	nd := len(list) - len(s.keptByRemove(list, uidsOf(s.shown.Indicators)))
	ni := len(s.shown.Indicators)
	if s.shown.Volume || s.studies.volumeRow {
		ni++ // the volume, as tradingview.com counts it, also hidden with its row (P)
	}
	d, i := counted(nd, "drawing"), counted(ni, "indicator")
	return []kit.MenuItem{
		{Label: "Remove " + d}, {Label: "Remove " + i}, {Label: "Remove " + d + " & " + i},
		{}, {Label: "Always remove locked drawings", Trailing: kit.TrailingSwitch, On: removeLocked},
	}, []barMenuRow{
		{pick: func() { s.removeAll(true, false) }},
		{pick: func() { s.removeAll(false, true) }},
		{pick: func() { s.removeAll(true, true) }},
		{},
		{toggle: func() {
			s.prefs.change(func(p *Prefs) bool { p.Draw.RemoveLocked = !p.Draw.RemoveLocked; return true })
		}},
	}
}

// holdTipName is the Cursors flyout's switch (24.4 and the drawing-tools spec, 1.2).
const holdTipName = "Values tooltip on long press"

// holdTipOn is the switch: on unless the preferences say false.
func (s *Shell) holdTipOn() (on bool) {
	s.prefs.view(func(p *Prefs) { on = p.Draw.HoldTip == nil || *p.Draw.HoldTip })
	return on
}

// toggleHoldTip turns the values tooltip on or off, and keeps it: off as false, on as no key.
func (s *Shell) toggleHoldTip() {
	off := s.holdTipOn()
	s.prefs.change(func(p *Prefs) bool {
		p.Draw.HoldTip = nil
		if off {
			v := false
			p.Draw.HoldTip = &v
		}
		return true
	})
}

// cursorRows is the Cursors flyout: the modes with the current one picked, the Eraser under a line, and under
// another line the switch "Values tooltip on long press" (24.4), which the chart's HoldTip follows.
func (s *Shell) cursorRows() ([]kit.MenuItem, []barMenuRow) {
	now := s.cursorNow().id
	var items []kit.MenuItem
	var rows []barMenuRow
	for _, c := range cursors {
		if c.id == eraserID {
			items = append(items, kit.MenuItem{})
			rows = append(rows, barMenuRow{})
		}
		id := c.id
		items = append(items, kit.MenuItem{Label: c.name, Icon: c.icon, Picked: id == now,
			Tip: kit.Tip{Name: c.name, Desc: c.desc}})
		rows = append(rows, barMenuRow{pick: func() { s.pickCursor(id) }})
	}
	items = append(items, kit.MenuItem{}, kit.MenuItem{Label: holdTipName, Trailing: kit.TrailingSwitch, On: s.holdTipOn()})
	rows = append(rows, barMenuRow{}, barMenuRow{toggle: s.toggleHoldTip})
	return items, rows
}

// cursorItem is the Cursors group's button: the current mode's icon and name, Active while no tool is armed.
// Its click picks that mode again, which disarms a tool.
func (s *Shell) cursorItem() barItem {
	cur := s.cursorNow()
	b := s.bar.button("cursor")
	b.Icon, b.Tip, b.Active = cur.icon, kit.Tip{Name: cur.name, Desc: cur.desc}, s.chart.Tool() == ""
	b.ArrowTip, b.Open = kit.Tip{Name: "Cursors"}, s.barMenuOpen("cursor")
	id := cur.id
	return barItem{key: "cursor", group: barTools, b: b, click: func() { s.pickCursor(id) },
		arrow: func() { s.toggleBarMenu("cursor", true, s.cursorRows) }}
}
