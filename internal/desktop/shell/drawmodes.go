package shell

import (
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

// syncModes gives the chart the pointer's mode and the toggles (drawMode). It runs in every frame before the
// chart is laid out, so a toggle, a pick or a change from the other window shows in that frame; a tool armed
// by any means (the column, a key) ends the Eraser.
func (s *Shell) syncModes() {
	if s.chart.Tool() != "" {
		s.endEraser()
	}
	s.chart.SetCursor(chartCursors[s.cursorNow().id])
	s.chart.SetDrawMode(s.drawMode())
}

// drawMode is what the toggles say: the magnet and its mode and Lock all and Hide all from Prefs.Draw, Keep
// drawing from the state's settings.stayInDrawMode, which today's browser version reads too.
func (s *Shell) drawMode() chart.DrawMode {
	m := chart.DrawMode{Keep: s.shown.Keep}
	s.prefs.view(func(p *Prefs) {
		m.Magnet = drawings.Magnet{On: p.Draw.Magnet, Mode: magnetMode(p.Draw.MagnetMode)}
		m.LockAll = p.Draw.LockAll
	})
	return m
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
	}
}

// cursorRows is the Cursors flyout: the modes with the current one picked, the Eraser under a line. The
// switch "Values tooltip on long press" is Task D65's.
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
