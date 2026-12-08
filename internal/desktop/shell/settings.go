package shell

import (
	"image"
	"math"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The Settings dialog is tradingview.com's chart settings (tradingview-ui-measurements.md, 19): the
// sections in a column at the left, the selected section's settings at the right, and in the foot the
// Template menu, Cancel and Ok. It has the sections and rows that this app has a setting for; the
// measurements file lists the others with why each is left out.
//
// As on TradingView a change shows on the chart at once. Cancel puts the chart back; Ok, Enter, Esc and
// the close button keep the changes, which is then one write of the state. The number of bars is the
// exception: it is TradeCraft's own row, and loads the chart again only once it is kept.

// settingsName is the header button's name and tooltip, and the dialog's title.
const settingsName = "Settings"

// Lengths of the dialog, in dp, as measured.
const (
	settingsWidth    unit.Dp = 750
	settingsMargin   unit.Dp = 20  // the least between the card and the window's edges
	settingsTabs     unit.Dp = 206 // the column of sections
	settingsTabsTop  unit.Dp = 8   // above the first section
	settingsPaneX    unit.Dp = 226 // from the body's left edge to the settings: the column and 10 + 10
	settingsPanePad  unit.Dp = 16  // above the first row and under the last
	settingsHeading  unit.Dp = 32  // a heading's row
	settingsRow      unit.Dp = 50  // a setting's row: 8 above and under a control of 34
	settingsControl  unit.Dp = 34
	settingsBreak    unit.Dp = 16 // the blank row before a second heading
	settingsLabelGap unit.Dp = 20 // between the widest label and the controls
	settingsSelect   unit.Dp = 150
	settingsNumber   unit.Dp = 100
	settingsUnitGap  unit.Dp = 9 // between a number's field and its unit
	settingsTemplate unit.Dp = 100
	settingsDirGap   unit.Dp = 16 // between the sections and the line that names the data folder
	settingsDirPad   unit.Dp = 12 // at the line's sides: where a section's icon starts
)

// The dialog's sections, in TradingView's order.
const (
	sectionSymbol = iota
	sectionStatus
	sectionCanvas
)

// Margins are whole percents from 0 to 50, as tradingview.com's fields take them.
const maxMarginPercent = 50

// settingsValues is what the dialog changes.
type settingsValues struct {
	UTC                     bool
	Bars                    int
	Volume                  bool
	VertGrid, HorzGrid      bool
	MarginTop, MarginBottom int // percent
}

// defaultSettings is what a state without settings shows, and what the Template menu's Apply defaults
// puts back.
func defaultSettings() settingsValues {
	return chartSettingsOf(viewOf(&state.State{}))
}

// chartSettingsOf is the dialog's part of a view.
func chartSettingsOf(v view) settingsValues {
	return settingsValues{UTC: v.UTC, Bars: v.Bars, Volume: v.Volume, VertGrid: v.VertGrid, HorzGrid: v.HorzGrid,
		MarginTop: v.MarginTop, MarginBottom: v.MarginBottom}
}

// preview puts the values on a view, but the number of bars, which waits for Ok.
func (sv settingsValues) preview(v *view) {
	v.UTC, v.Volume, v.VertGrid, v.HorzGrid = sv.UTC, sv.Volume, sv.VertGrid, sv.HorzGrid
	v.MarginTop, v.MarginBottom = sv.MarginTop, sv.MarginBottom
}

// chartSettingsDialog is the Settings dialog.
type chartSettingsDialog struct {
	dialog     kit.Dialog
	tabs       kit.SideTabs
	template   kit.Select
	cancel, ok kit.Button

	zone        kit.Select    // Symbol: Timezone
	bars        kit.TextField // Symbol: Bars to load per chart
	volume      kit.Checkbox  // Status line: Volume
	vert, horz  kit.Checkbox  // Canvas: the grid's lines
	top, bottom kit.TextField // Canvas: the margins

	// previewing is whether the chart shows draft instead of what the state has: from when the dialog opens
	// until it closes. was is what the state had then.
	previewing bool
	cancelled  bool // Cancel is closing the dialog
	was, draft settingsValues
}

func (s *Shell) initChartSettings() {
	d := &s.chartSettings
	d.tabs = kit.SideTabs{
		Labels: []string{sectionSymbol: "Symbol", sectionStatus: "Status line", sectionCanvas: "Canvas"},
		Icons:  []*icons.Icon{sectionSymbol: icons.TypeCandles, sectionStatus: icons.TabStatus, sectionCanvas: icons.TabCanvas},
	}
	d.template = kit.Select{Label: "Template", Options: []string{"Apply defaults"}, Value: -1, Width: settingsTemplate}
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary, Label: "Ok"}
	d.zone = kit.Select{Options: []string{zoneUTC: "UTC", zoneLocal: ""}, Width: settingsSelect}
	d.bars = kit.TextField{Numeric: true, Stepper: true, Width: settingsNumber}
	d.top = kit.TextField{Numeric: true, Stepper: true, Width: settingsNumber}
	d.bottom = kit.TextField{Numeric: true, Stepper: true, Width: settingsNumber}
	d.volume.Label = "Volume"
	d.vert.Label, d.horz.Label = "Vertical grid lines", "Horizontal grid lines"
	d.dialog = kit.Dialog{
		Title: settingsName, Width: settingsWidth, Margin: settingsMargin,
		// The chart stays as light as it is, so that a change shows on it as it is: TradingView's settings
		// dialogs don't dim the page.
		NoScrim: true,
		// A higher section grows the card downwards, as TradingView's: its top stays where it opened.
		KeepTop: true,
		Body:    s.layoutChartSettings, Left: s.layoutTemplate,
		Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok,
		OnClose: s.chartSettingsClosed,
	}
}

// openChartSettings opens the Settings dialog on the section it was last on, with what the state has. While it
// or another dialog is open it does nothing, as the header's button can't be reached then.
func (s *Shell) openChartSettings() {
	d := &s.chartSettings
	if s.host.Modal() {
		return
	}
	if s.dirty.Load() {
		s.sync()
	}
	d.was = chartSettingsOf(s.shown)
	d.cancelled = false
	d.show(d.was)
	d.zone.Options[zoneLocal] = "(" + zoneLabel(s.cfg.Now()) + ") " + localZoneName
	d.previewing = true
	d.dialog.Open(&s.host, &s.header.settings.Button)
}

// show puts sv into the draft and into the controls.
func (d *chartSettingsDialog) show(sv settingsValues) {
	d.draft = sv
	d.zone.Value = zoneLocal
	if sv.UTC {
		d.zone.Value = zoneUTC
	}
	d.bars.SetText(strconv.Itoa(sv.Bars))
	d.volume.Value = sv.Volume
	d.vert.Value, d.horz.Value = sv.VertGrid, sv.HorzGrid
	d.top.SetText(strconv.Itoa(sv.MarginTop))
	d.bottom.SetText(strconv.Itoa(sv.MarginBottom))
	d.top.Invalid, d.bottom.Invalid = false, false
}

// typedBars is the number of bars the field has, as today's browser version reads it: within 200 and the
// most a chart loads, and 3000 for what is no number or zero.
func typedBars(text string) int {
	n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(n) || n == 0 {
		return defaultBars
	}
	return int(max(minBars, min(float64(series.MaxBars), n)))
}

// typedMargin is the margin a field has, when it is one that tradingview.com's field takes: a whole
// percent from 0 to 50.
func typedMargin(text string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	return n, err == nil && n >= 0 && n <= maxMarginPercent
}

// chartSettingsClosed is what the dialog does when it closes, however it does: Cancel shows the state again,
// anything else writes what was changed.
func (s *Shell) chartSettingsClosed() {
	d := &s.chartSettings
	if !d.previewing {
		return
	}
	d.previewing = false
	if d.cancelled {
		s.sync()
		return
	}
	d.draft.Bars = typedBars(d.bars.Text())
	s.saveSettings(d.was, d.draft)
}

// saveSettings writes what differs between was and now, in one write, and leaves every other key of the
// settings and of the chart look as it is. With nothing changed it writes nothing.
func (s *Shell) saveSettings(was, now settingsValues) {
	if now == was {
		s.sync()
		return
	}
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		set := st.Settings
		if now.UTC != was.UTC {
			set.UTC = &now.UTC
		}
		if now.Bars != was.Bars {
			set.Bars = &now.Bars
		}
		if now.Volume != was.Volume {
			set.Volume = &now.Volume
		}
		look := func() *state.Look {
			if set.Look == nil {
				set.Look = &state.Look{}
			}
			return set.Look
		}
		if now.VertGrid != was.VertGrid || now.HorzGrid != was.HorzGrid {
			grid := gridName(now.VertGrid, now.HorzGrid)
			look().Grid = &grid
		}
		if now.MarginTop != was.MarginTop {
			look().MarginTop = &now.MarginTop
		}
		if now.MarginBottom != was.MarginBottom {
			look().MarginBottom = &now.MarginBottom
		}
	})
}

// gridName is the browser's name for which of the grid's lines show (web/lib/look.js), and gridLines what
// a name means. A name that is none of the four is both.
func gridName(vert, horz bool) string {
	switch {
	case vert && horz:
		return "both"
	case vert:
		return "vert"
	case horz:
		return "horz"
	}
	return "none"
}

func gridLines(name string) (vert, horz bool) {
	switch name {
	case "vert":
		return true, false
	case "horz":
		return false, true
	case "none":
		return false, false
	}
	return true, true
}

// chartSettingsEvents reads the dialog's controls and shows each change on the chart. It runs in the dialog's
// body, before the rows are drawn.
func (s *Shell) chartSettingsEvents(gtx layout.Context) {
	d := &s.chartSettings
	changed := false
	if d.template.Changed(gtx) {
		d.template.Value = -1 // a menu of things to do, not a choice that stays
		d.show(defaultSettings())
		changed = true
	}
	if d.zone.Changed(gtx) {
		d.draft.UTC, changed = d.zone.Value == zoneUTC, true
	}
	if d.volume.Changed(gtx) {
		d.draft.Volume, changed = d.volume.Value, true
	}
	if d.vert.Changed(gtx) {
		d.draft.VertGrid, changed = d.vert.Value, true
	}
	if d.horz.Changed(gtx) {
		d.draft.HorzGrid, changed = d.horz.Value, true
	}
	for _, m := range []struct {
		field *kit.TextField
		value *int
	}{{&d.top, &d.draft.MarginTop}, {&d.bottom, &d.draft.MarginBottom}} {
		if n := m.field.Stepped(gtx); n != 0 {
			// From the typed number, or from the value the chart shows when the text is no margin.
			from, ok := typedMargin(m.field.Text())
			if !ok {
				from = *m.value
			}
			v := max(0, min(maxMarginPercent, from+n))
			m.field.SetText(strconv.Itoa(v))
			m.field.Invalid = false
			if v != *m.value {
				*m.value, changed = v, true
			}
		}
		if !m.field.Changed(gtx) {
			continue
		}
		n, ok := typedMargin(m.field.Text())
		if m.field.Invalid == ok {
			m.field.Invalid = !ok
			gtx.Execute(op.InvalidateCmd{})
		}
		if ok && n != *m.value {
			*m.value, changed = n, true
		}
	}
	if n := d.bars.Stepped(gtx); n != 0 {
		d.bars.SetText(strconv.Itoa(max(minBars, min(series.MaxBars, typedBars(d.bars.Text())+n))))
	}
	d.bars.Changed(gtx)
	if changed {
		s.sync()
	}

	entered := false
	for _, f := range []*kit.TextField{&d.bars, &d.top, &d.bottom} {
		if _, ok := f.Submitted(gtx); ok {
			entered = true
		}
		if f.Escaped(gtx) {
			entered = true // Esc keeps, as it does without a field
		}
	}
	switch {
	case d.cancel.Clicked(gtx):
		d.cancelled = true
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx) || entered:
		d.dialog.Close(&s.host)
	}
}

// layoutTemplate is the foot's left: the Template menu.
func (s *Shell) layoutTemplate(gtx layout.Context) layout.Dimensions {
	return s.chartSettings.template.Layout(gtx, s.th)
}

// layoutChartSettings is the dialog's body: the sections' column, and right of it the selected section's rows.
// It is as high as the higher of the two.
func (s *Shell) layoutChartSettings(gtx layout.Context) layout.Dimensions {
	d, th := &s.chartSettings, s.th
	s.chartSettingsEvents(gtx)
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	if d.tabs.Changed(gtx) {
		gtx.Execute(op.InvalidateCmd{})
	}
	width := gtx.Constraints.Max.X
	dp := gtx.Dp

	// The sections, and under them where everything is saved.
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(min(dp(settingsTabs), width), 1<<20)}
	at := op.Offset(image.Pt(0, dp(settingsTabsTop))).Push(gtx.Ops)
	left := dp(settingsTabsTop) + d.tabs.Layout(lgtx, th).Size.Y
	at.Pop()
	if dir := s.cfg.DataDir; dir != "" {
		left += dp(settingsDirGap)
		tgtx := lgtx
		tgtx.Constraints.Max.X = max(0, lgtx.Constraints.Max.X-2*dp(settingsDirPad))
		at := op.Offset(image.Pt(dp(settingsDirPad), left)).Push(gtx.Ops)
		left += th.Wrapped(tgtx, "Everything you save is in "+dir+".", kit.Body, th.Muted).Size.Y
		at.Pop()
	}

	// The selected section.
	x := min(dp(settingsPaneX), width)
	p := chartSettingsPane{gtx: gtx, th: th, y: dp(settingsPanePad)}
	p.gtx.Constraints = layout.Constraints{Max: image.Pt(width-x, 1<<20)}
	pane := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	switch d.tabs.Selected {
	case sectionSymbol:
		p.heading("Data modification")
		p.labels("Timezone", "Bars to load per chart")
		p.row("Timezone", func(gtx layout.Context) layout.Dimensions { return d.zone.Layout(gtx, th) })
		p.row("Bars to load per chart", func(gtx layout.Context) layout.Dimensions { return d.bars.Layout(gtx, th, &s.focus) })
	case sectionStatus:
		p.heading("Instrument")
		p.check(&d.volume)
	case sectionCanvas:
		p.heading("Chart basic styles")
		p.check(&d.vert)
		p.check(&d.horz)
		p.y += dp(settingsBreak)
		p.heading("Margins")
		p.labels("Top", "Bottom")
		p.row("Top", func(gtx layout.Context) layout.Dimensions { return p.number(gtx, &d.top, &s.focus, "%") })
		p.row("Bottom", func(gtx layout.Context) layout.Dimensions { return p.number(gtx, &d.bottom, &s.focus, "%") })
	}
	pane.Pop()
	right := p.y + dp(settingsPanePad)
	return layout.Dimensions{Size: image.Pt(width, max(left, right))}
}

// chartSettingsPane draws a section's rows one under the other, from y down.
type chartSettingsPane struct {
	gtx layout.Context // its Max.X is the pane's width
	th  *kit.Theme
	y   int
	col int // where the controls start: after the widest label of the rows that follow
}

// heading draws a part's heading: 11 sp capitals in the muted colour, in the middle of a row of 32 dp.
func (p *chartSettingsPane) heading(text string) {
	gtx := p.gtx
	row := gtx.Dp(settingsHeading)
	text = strings.ToUpper(text)
	size := p.th.Measure(gtx, text, kit.Tiny)
	at := op.Offset(image.Pt(0, p.y+(row-size.Y)/2)).Push(gtx.Ops)
	p.th.Label(gtx, text, kit.Tiny, p.th.Muted)
	at.Pop()
	p.y += row
}

// labels says which rows with a control follow: the controls start 20 dp after the widest of their labels,
// as the columns of TradingView's grid do.
func (p *chartSettingsPane) labels(labels ...string) {
	p.col = 0
	for _, l := range labels {
		p.col = max(p.col, p.th.Measure(p.gtx, l, kit.Roomy).X)
	}
	p.col += p.gtx.Dp(settingsLabelGap)
}

// row draws a setting: its label, and its control in the controls' column, both in the middle of a row of
// 50 dp.
func (p *chartSettingsPane) row(label string, control layout.Widget) {
	gtx := p.gtx
	row, box := gtx.Dp(settingsRow), gtx.Dp(settingsControl)
	size := p.th.Measure(gtx, label, kit.Roomy)
	at := op.Offset(image.Pt(0, p.y+(row-size.Y)/2)).Push(gtx.Ops)
	p.th.Label(gtx, label, kit.Roomy, p.th.Text)
	at.Pop()
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-p.col), box)}
	at = op.Offset(image.Pt(p.col, p.y+(row-box)/2)).Push(gtx.Ops)
	control(cgtx)
	at.Pop()
	p.y += row
}

// check draws a row that is a checkbox, from the pane's left edge.
func (p *chartSettingsPane) check(c *kit.Checkbox) {
	gtx := p.gtx
	row := gtx.Dp(settingsRow)
	m := op.Record(gtx.Ops)
	size := c.Layout(gtx, p.th).Size
	call := m.Stop()
	at := op.Offset(image.Pt(0, p.y+(row-size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()
	p.y += row
}

// number draws a number's field and, 9 dp after it, its unit.
func (p *chartSettingsPane) number(gtx layout.Context, f *kit.TextField, fs *kit.FocusSet, unit string) layout.Dimensions {
	field := f.Layout(gtx, p.th, fs).Size
	size := p.th.Measure(gtx, unit, kit.Roomy)
	x := field.X + gtx.Dp(settingsUnitGap)
	at := op.Offset(image.Pt(x, (field.Y-size.Y)/2)).Push(gtx.Ops)
	p.th.Label(gtx, unit, kit.Roomy, p.th.Text)
	at.Pop()
	return layout.Dimensions{Size: image.Pt(x+size.X, field.Y)}
}

// applyLook gives the chart the view's margins and grid lines.
func (s *Shell) applyLook(v view) {
	s.chart.Margins = chart.Margins{Top: float64(v.MarginTop) / 100, Bottom: float64(v.MarginBottom) / 100}
	s.chart.NoVertGrid, s.chart.NoHorzGrid = !v.VertGrid, !v.HorzGrid
}
