package shell

import (
	"encoding/json"
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// Settings › Trading (measurements 23.7), each row doing what its name says for the paper account:
//
//   - Buy/sell buttons: the two buttons in the chart's status line (buysell.go);
//   - One-click trading: those buttons, the menus' order rows and ⌥⇧B and ⌥⇧S place at once;
//   - Execution sound, with its sound: what the process plays at a fill (ExecutionNotice);
//   - Show only rejection notifications: a fill has no toast, sound or notification; a rejection has;
//   - Positions and orders: their lines on the chart; under it Reverse position button, which TradeCraft
//     has in the Positions tab's rows (P: the chart's lines have one button, the ×), and Trading controls,
//     when a line's × shows;
//   - Project order for market orders: a line at the last price while the ticket is on Market;
//   - Profit and loss value, for Positions and for Brackets, each in money, ticks or percent;
//   - Execution marks, and Execution labels on them (executions.go);
//   - Extended price lines across the entire chart width, and Order and position alignment;
//   - Orders, executions, and positions in chart snapshots, which the snapshot's pull request reads.
//
// The state's settings.trading has a key for each (state.TradingSettings); the two ticks of Profit and
// loss value's selects are kept beside them as pnlPositionsOn and pnlBracketsOn.

// tradingValues is Settings › Trading as the shell reads it.
type tradingValues struct {
	buySell, oneClick                  bool
	execSound                          string // "" for none
	onlyRejections, positions, reverse bool
	controls                           string // "hover" or "always"
	project, pnl                       bool
	pnlPositionsOn                     bool
	pnlPositions                       string // "money", "ticks" or "percent"
	pnlBracketsOn                      bool
	pnlBrackets                        string
	marks, markLabels, extended        bool
	align                              string // "left", "center" or "right"
	inSnapshots                        bool
}

// The selects' choices, as the state has them and as the rows name them.
var (
	controlKeys  = []string{"hover", "always"}
	controlNames = []string{"Visible on mouse over", "Always visible"}
	pnlKeys      = []string{"money", "ticks", "percent"}
	pnlNames     = []string{"Money", "Ticks", "Percent"}
	alignKeys    = []string{"left", "center", "right"}
	alignNames   = []string{"Left", "Center", "Right"}
)

// lineAlign is the alignment as the chart's lines have it.
func (v tradingValues) lineAlign() chart.LineAlign {
	switch v.align {
	case "left":
		return chart.AlignLeft
	case "center":
		return chart.AlignCenter
	}
	return chart.AlignRight
}

// tradingDefaults is 23.7's start values.
func tradingDefaults() tradingValues {
	return tradingValues{buySell: true, positions: true, reverse: true, controls: "hover", project: true, pnl: true,
		pnlPositionsOn: true, pnlPositions: "money", pnlBracketsOn: true, pnlBrackets: "money", marks: true, extended: true, align: "right"}
}

// tradingValuesFrom reads the values from settings.trading, with the start values for what it lacks or
// doesn't know.
func tradingValuesFrom(t *state.TradingSettings) tradingValues {
	v := tradingDefaults()
	if t == nil {
		return v
	}
	flag := func(dst *bool, src *bool) {
		if src != nil {
			*dst = *src
		}
	}
	choice := func(dst *string, src *string, keys []string) {
		if src != nil && slices.Contains(keys, *src) {
			*dst = *src
		}
	}
	extra := func(dst *bool, key string) {
		var b bool
		if raw, ok := t.Extra[key]; ok && json.Unmarshal(raw, &b) == nil {
			*dst = b
		}
	}
	flag(&v.buySell, t.BuySell)
	flag(&v.oneClick, t.OneClick)
	if t.ExecSound != nil {
		v.execSound = *t.ExecSound
	}
	flag(&v.onlyRejections, t.OnlyRejections)
	flag(&v.positions, t.Positions)
	flag(&v.reverse, t.Reverse)
	choice(&v.controls, t.Controls, controlKeys)
	flag(&v.project, t.Project)
	flag(&v.pnl, t.PnL)
	choice(&v.pnlPositions, t.PnLPositions, pnlKeys)
	choice(&v.pnlBrackets, t.PnLBrackets, pnlKeys)
	extra(&v.pnlPositionsOn, "pnlPositionsOn")
	extra(&v.pnlBracketsOn, "pnlBracketsOn")
	flag(&v.marks, t.Marks)
	flag(&v.markLabels, t.MarkLabels)
	flag(&v.extended, t.Extended)
	choice(&v.align, t.Align, alignKeys)
	flag(&v.inSnapshots, t.InSnapshots)
	return v
}

// tradingValuesOf reads the values from the state.
func tradingValuesOf(st *state.State) tradingValues {
	if st.Settings == nil {
		return tradingDefaults()
	}
	return tradingValuesFrom(st.Settings.Trading)
}

// tradingSection is the section's controls and what the shell last read of the settings.
type tradingSection struct {
	read   tradingValues
	readAt uint64 // the sync the values are of, plus 1

	start                                                                  tradingValues // what the dialog opened with
	buySell, oneClick, sound, onlyRejections, positions, reverse, project  kit.Checkbox
	pnl, pnlPositions, pnlBrackets, marks, markLabels, extended, snapshots kit.Checkbox
	soundName, controls, posUnit, brUnit, align                            kit.Select
}

func init() {
	addSettingsSection(settingsSection{
		ID: "trading", Name: "Trading", Order: 60, Icon: icons.Trade,
		Shown:  (*Shell).hasTrading,
		Open:   (*Shell).openTradingSection,
		Layout: (*Shell).layoutTradingSection,
		Dirty: func(s *Shell) bool {
			sec := &s.tradingOf().sect
			return sec.draft() != sec.start
		},
		Apply: (*Shell).applyTradingSection,
	})
}

// tradingSettings is Settings › Trading as of the last sync of the state.
func (s *Shell) tradingSettings() tradingValues {
	sec := &s.tradingOf().sect
	if sec.readAt != s.syncs+1 {
		s.cfg.State.View(func(st *state.State) { sec.read = tradingValuesOf(st) })
		sec.readAt = s.syncs + 1
	}
	return sec.read
}

// openTradingSection reads the settings into the section's controls.
func (s *Shell) openTradingSection() {
	sec := &s.tradingOf().sect
	var v tradingValues
	s.cfg.State.View(func(st *state.State) { v = tradingValuesOf(st) })
	sec.start = v
	box := func(c *kit.Checkbox, label string, on bool) { *c = kit.Checkbox{Label: label, Value: on} }
	pick := func(sel *kit.Select, names, keys []string, key string) {
		*sel = kit.Select{Options: names, Kind: kit.Plain, Value: max(slices.Index(keys, key), 0)}
	}
	box(&sec.buySell, "Buy/sell buttons", v.buySell)
	box(&sec.oneClick, "One-click trading", v.oneClick)
	box(&sec.sound, "Execution sound", v.execSound != "")
	box(&sec.onlyRejections, "Show only rejection notifications", v.onlyRejections)
	box(&sec.positions, "Positions and orders", v.positions)
	box(&sec.reverse, "Reverse position button", v.reverse)
	box(&sec.project, "Project order for market orders", v.project)
	box(&sec.pnl, "Profit and loss value", v.pnl)
	box(&sec.pnlPositions, "Positions", v.pnlPositionsOn)
	box(&sec.pnlBrackets, "Brackets", v.pnlBracketsOn)
	box(&sec.marks, "Execution marks", v.marks)
	box(&sec.markLabels, "Execution labels", v.markLabels)
	box(&sec.extended, "Extended price lines across the entire chart width", v.extended)
	box(&sec.snapshots, "Orders, executions, and positions in chart snapshots", v.inSnapshots)
	names := s.soundNames()
	pick(&sec.soundName, names, names, v.execSound)
	pick(&sec.controls, controlNames, controlKeys, v.controls)
	pick(&sec.posUnit, pnlNames, pnlKeys, v.pnlPositions)
	pick(&sec.brUnit, pnlNames, pnlKeys, v.pnlBrackets)
	pick(&sec.align, alignNames, alignKeys, v.align)
}

// rowNames is the section's rows, top to bottom, with its two headings.
func (sec *tradingSection) rowNames() []string {
	return []string{"GENERAL", sec.buySell.Label, sec.oneClick.Label, sec.sound.Label, sec.onlyRejections.Label,
		"APPEARANCE", sec.positions.Label, sec.reverse.Label, "Trading controls", sec.project.Label,
		sec.pnl.Label, sec.pnlPositions.Label, sec.pnlBrackets.Label, sec.marks.Label, sec.markLabels.Label,
		sec.extended.Label, "Order and position alignment", sec.snapshots.Label}
}

// draft is the settings as the section's controls have them.
func (sec *tradingSection) draft() tradingValues {
	of := func(sel *kit.Select, keys []string) string {
		if sel.Value < 0 || sel.Value >= len(keys) {
			return ""
		}
		return keys[sel.Value]
	}
	v := sec.start
	v.buySell, v.oneClick, v.onlyRejections = sec.buySell.Value, sec.oneClick.Value, sec.onlyRejections.Value
	v.execSound = ""
	if sec.sound.Value {
		v.execSound = of(&sec.soundName, sec.soundName.Options)
	}
	v.positions, v.reverse, v.controls = sec.positions.Value, sec.reverse.Value, of(&sec.controls, controlKeys)
	v.project, v.pnl = sec.project.Value, sec.pnl.Value
	v.pnlPositionsOn, v.pnlPositions = sec.pnlPositions.Value, of(&sec.posUnit, pnlKeys)
	v.pnlBracketsOn, v.pnlBrackets = sec.pnlBrackets.Value, of(&sec.brUnit, pnlKeys)
	v.marks, v.markLabels, v.extended = sec.marks.Value, sec.markLabels.Value, sec.extended.Value
	v.align, v.inSnapshots = of(&sec.align, alignKeys), sec.snapshots.Value
	return v
}

// applyTradingSection writes what the section changed into the settings' trading, in the dialog's update.
func (s *Shell) applyTradingSection(st *state.State) {
	sec := &s.tradingOf().sect
	was, now := sec.start, sec.draft()
	if was == now {
		return
	}
	if st.Settings == nil {
		st.Settings = &state.Settings{}
	}
	if st.Settings.Trading == nil {
		st.Settings.Trading = &state.TradingSettings{}
	}
	t := st.Settings.Trading
	flag := func(dst **bool, was, now bool) {
		if was != now {
			*dst = &now
		}
	}
	text := func(dst **string, was, now string) {
		if was != now {
			*dst = &now
		}
	}
	extra := func(key string, was, now bool) {
		if was == now {
			return
		}
		if t.Extra == nil {
			t.Extra = map[string]json.RawMessage{}
		}
		t.Extra[key], _ = json.Marshal(now)
	}
	flag(&t.BuySell, was.buySell, now.buySell)
	flag(&t.OneClick, was.oneClick, now.oneClick)
	text(&t.ExecSound, was.execSound, now.execSound)
	flag(&t.OnlyRejections, was.onlyRejections, now.onlyRejections)
	flag(&t.Positions, was.positions, now.positions)
	flag(&t.Reverse, was.reverse, now.reverse)
	text(&t.Controls, was.controls, now.controls)
	flag(&t.Project, was.project, now.project)
	flag(&t.PnL, was.pnl, now.pnl)
	text(&t.PnLPositions, was.pnlPositions, now.pnlPositions)
	text(&t.PnLBrackets, was.pnlBrackets, now.pnlBrackets)
	extra("pnlPositionsOn", was.pnlPositionsOn, now.pnlPositionsOn)
	extra("pnlBracketsOn", was.pnlBracketsOn, now.pnlBracketsOn)
	flag(&t.Marks, was.marks, now.marks)
	flag(&t.MarkLabels, was.markLabels, now.markLabels)
	flag(&t.Extended, was.extended, now.extended)
	text(&t.Align, was.align, now.align)
	flag(&t.InSnapshots, was.inSnapshots, now.inSnapshots)
}

// tradingIndent is how far a row under another's is in from it, in dp (the dialog's own for Indicators'
// rows under Titles).
const tradingIndent = 28

// layoutTradingSection draws the section's rows (measurements 23.7).
func (s *Shell) layoutTradingSection(gtx layout.Context, _ *chartSettingsDialog) layout.Dimensions {
	sec, th := &s.tradingOf().sect, s.th
	if gtx.Enabled() {
		for _, c := range []*kit.Checkbox{&sec.buySell, &sec.oneClick, &sec.sound, &sec.onlyRejections, &sec.positions, &sec.reverse,
			&sec.project, &sec.pnl, &sec.pnlPositions, &sec.pnlBrackets, &sec.marks, &sec.markLabels, &sec.extended, &sec.snapshots} {
			c.Changed(gtx)
		}
		for _, sel := range []*kit.Select{&sec.controls, &sec.posUnit, &sec.brUnit, &sec.align} {
			sel.Changed(gtx)
		}
		if sec.soundName.Changed(gtx) && sec.soundName.Value >= 0 && sec.soundName.Value < len(sec.soundName.Options) {
			// The sound chosen is heard, at the alert volume (Settings › Alerts).
			sec.sound.Value = true
			s.previewSound(Notification{Sound: sec.soundName.Options[sec.soundName.Value], Volume: s.alertSettings().volume / 100})
		}
	}
	p := chartSettingsPane{gtx: gtx, th: th}
	// A checkbox with a select beside it, indent dp in.
	beside := func(c *kit.Checkbox, sel *kit.Select, indent int) {
		row := gtx.Dp(settingsRow)
		y := p.y
		in := op.Offset(image.Pt(gtx.Dp(tradingIndent)*indent, 0)).Push(gtx.Ops)
		p.check(c)
		in.Pop()
		if sel == nil {
			return
		}
		x := gtx.Dp(tradingIndent)*indent + th.Measure(gtx, c.Label, kit.Roomy).X + gtx.Dp(settingsCheckbox) + gtx.Dp(28)
		m := op.Record(gtx.Ops)
		d := sel.Layout(gtx, th)
		drawn := m.Stop()
		at := op.Offset(image.Pt(x, y+(row-d.Size.Y)/2)).Push(gtx.Ops)
		drawn.Add(gtx.Ops)
		at.Pop()
	}
	// A label with a select, indent dp in.
	choice := func(label string, sel *kit.Select, indent int) {
		p.col = th.Measure(gtx, label, kit.Roomy).X + gtx.Dp(settingsLabelGap)
		in := op.Offset(image.Pt(gtx.Dp(tradingIndent)*indent, 0)).Push(gtx.Ops)
		cgtx, row := p.begin(label)
		sel.Layout(cgtx, th)
		p.end(row)
		in.Pop()
	}
	p.heading("GENERAL")
	p.check(&sec.buySell)
	p.check(&sec.oneClick)
	if len(sec.soundName.Options) > 0 {
		beside(&sec.sound, &sec.soundName, 0)
	} else {
		p.check(&sec.sound) // no sounds on this surface: the row is there, as on TradingView, and plays none
	}
	p.check(&sec.onlyRejections)
	p.y += gtx.Dp(settingsBreak)
	p.heading("APPEARANCE")
	p.check(&sec.positions)
	beside(&sec.reverse, nil, 1)
	choice("Trading controls", &sec.controls, 1)
	p.check(&sec.project)
	p.check(&sec.pnl)
	beside(&sec.pnlPositions, &sec.posUnit, 1)
	beside(&sec.pnlBrackets, &sec.brUnit, 1)
	p.check(&sec.marks)
	beside(&sec.markLabels, nil, 1)
	p.check(&sec.extended)
	choice("Order and position alignment", &sec.align, 0)
	p.check(&sec.snapshots)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, p.y)}
}
