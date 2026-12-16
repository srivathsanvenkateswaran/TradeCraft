package shell

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The price scale's right-click menu (measurements 10, 30.9 and 30.12): TradingView's rows, a line between their
// groups. "Lock price to bar ratio", "Scale price chart only", "Move scale to left" and the Labels and Lines
// submenus aren't built and are disabled (P). Auto and Invert are ticks that follow the chart; the four modes are a
// pick-one group with the same check mark; "Plus button" is a tick kept in the window's preferences (Task D63
// reads it); "More settings…" opens the chart's Settings dialog. Each change is saved as stage 1b's toggles save
// it (saveScale).

// scaleMenuWidth is the menu's width (30.12: 278 opened with room to its right; 10's 255 and 30.9's 270 were
// out of date).
const scaleMenuWidth unit.Dp = 278

// The menu's rows.
const (
	menuAuto     = "Auto (fits data to screen)"
	menuInvert   = "Invert scale"
	menuRegular  = "Regular"
	menuPercent  = "Percent"
	menuIndexed  = "Indexed to 100"
	menuLog      = "Logarithmic"
	menuPlus     = "Plus button"
	menuMoreSets = "More settings…"
)

// openScaleMenu is a right click on the price axis at at, a place in the chart in px, on the part of pane
// (0 for the price pane, k+1 for indicator pane k).
func (s *Shell) openScaleMenu(at image.Point, pane int) {
	if pane > 0 {
		s.openPaneScaleMenu(at, pane)
		return
	}
	c := s.chart
	mode := c.Mode()
	alt := func(k string) kit.Shortcut { return kit.Shortcut{Mods: key.ModAlt, Key: k} }
	// TradingView's rows (10, 30.9, 30.12); those of what isn't built are there, disabled (P), the two submenus
	// with their chevrons and nothing to open.
	unbuilt := []kit.MenuItem{{Label: "—", Disabled: true}}
	items := []kit.MenuItem{
		{Label: menuAuto, Checked: c.AutoScale()},
		{Label: "Lock price to bar ratio", Disabled: true},
		{Label: "Scale price chart only", Disabled: true},
		{Label: menuInvert, Keys: alt("I"), Checked: c.Inverted()},
		{},
		{Label: menuRegular, Radio: true, Checked: mode == scale.Normal},
		{Label: menuPercent, Keys: alt("P"), Radio: true, Checked: mode == scale.Percent},
		{Label: menuIndexed, Radio: true, Checked: mode == scale.Indexed},
		{Label: menuLog, Keys: alt("L"), Radio: true, Checked: mode == scale.Log},
		{},
		{Label: "Move scale to left", Disabled: true},
		{},
		{Label: "Labels", Sub: unbuilt, Disabled: true},
		{Label: "Lines", Sub: unbuilt, Disabled: true},
		{Label: menuPlus, Checked: s.plusButtonOn()},
		{},
		{Label: menuMoreSets, Icon: icons.Settings},
	}
	acts := []func(){
		s.toggleAutoScale,
		nil,
		nil,
		func() { s.run(cmdInvert) },
		nil,
		func() { s.setScaleMode(scale.Normal) },
		func() { s.setScaleMode(scale.Percent) },
		func() { s.setScaleMode(scale.Indexed) },
		func() { s.setScaleMode(scale.Log) },
		nil,
		nil,
		nil,
		nil,
		nil,
		s.togglePlusButton,
		nil,
		s.openChartSettings,
	}
	var b menuBuild
	b.addAll([]string{"auto", "lockratio", "priceonly", "invert", "regular", "percent", "indexed", "log", "toleft", "labels", "lines", "plus", "more"}, items, acts, nil)
	s.openWoven(priceScaleMenu, scaleMenuWidth, s.weave(MenuPriceScale, s.chartCtx(), &b, false), at)
}

// toggleAutoScale is the menu's Auto and the axis's A: an undo entry "toggle auto scale" (30.6).
func (s *Shell) toggleAutoScale() {
	s.viewEdit(undoAuto, func() {
		s.chart.ToggleAutoScale() // out of percent, when that had auto scale off
		s.saveScale()
	})
}

// modeLabels is the undo entry of a pick of each mode in the menu.
var modeLabels = map[scale.Mode]string{scale.Normal: undoRegular, scale.Percent: undoPercent, scale.Indexed: undoIndexed, scale.Log: undoLog}

// setScaleMode is a pick of one of the four modes: the chart's mode, saved in the pane, as an undo entry.
func (s *Shell) setScaleMode(m scale.Mode) {
	s.viewEdit(modeLabels[m], func() {
		s.chart.SetMode(m)
		s.saveScale()
	})
}

// plusButtonOn is the tick "Plus button": on unless the preferences say false.
func (s *Shell) plusButtonOn() (on bool) {
	s.prefs.view(func(p *Prefs) { on = p.Draw.PlusButton == nil || *p.Draw.PlusButton })
	return on
}

// togglePlusButton turns the crosshair's plus button on or off, and keeps it.
func (s *Shell) togglePlusButton() {
	turnOn := !s.plusButtonOn()
	s.prefs.change(func(p *Prefs) bool {
		if turnOn {
			p.Draw.PlusButton = nil // on, as when it was never set
		} else {
			v := false
			p.Draw.PlusButton = &v
		}
		return true
	})
}

// openPaneScaleMenu is a right click on indicator pane's part of the price axis. Such a pane's scale has what
// its A and L buttons set, so its menu has those rows: Auto, and Regular and Logarithmic as a pick-one group,
// then More settings…. TradingView's menu there wasn't measured (P). Each change is an undo entry.
func (s *Shell) openPaneScaleMenu(at image.Point, pane int) {
	c := s.chart
	log := c.ScaleOn(pane, chart.ScaleLog)
	items := []kit.MenuItem{
		{Label: menuAuto, Checked: c.ScaleOn(pane, chart.ScaleAuto)},
		{},
		{Label: menuRegular, Radio: true, Checked: !log},
		{Label: menuLog, Radio: true, Checked: log},
		{},
		{Label: menuMoreSets, Icon: icons.Settings},
	}
	toggle := func(label string, act chart.ScaleAct) func() {
		return func() { s.viewEdit(label, func() { c.TogglePaneScale(pane, act) }) }
	}
	logTo := func(on bool) func() {
		return func() {
			if c.ScaleOn(pane, chart.ScaleLog) != on {
				toggle(modeLabels[map[bool]scale.Mode{true: scale.Log, false: scale.Normal}[on]], chart.ScaleLog)()
			}
		}
	}
	acts := []func(){toggle(undoAuto, chart.ScaleAuto), nil, logTo(false), logTo(true), nil, s.openChartSettings}
	var b menuBuild
	b.addAll([]string{"auto", "regular", "log", "more"}, items, acts, nil)
	ctx := s.chartCtx()
	ctx.Pane = pane
	s.openWoven(priceScaleMenu, scaleMenuWidth, s.weave(MenuPriceScale, ctx, &b, false), at)
}
