package shell

import (
	"encoding/json"
	"image"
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

// The Settings dialog is tradingview.com's chart settings (tradingview-ui-measurements.md, 23): the
// sections in a column at the left, the selected section's settings at the right, and in the foot the
// Template menu, Cancel and Ok. It has the sections and rows that this app has a setting for; the
// measurements file lists the others with why each is left out.
//
// As on TradingView it floats over a window that stays in use, and a change shows on the chart at once: a
// checkbox or a select when it is used, a number when its field is left or Enter is pressed in it. Cancel
// puts the chart back; Ok, Esc and the close button keep the changes, which is then one write of the
// state. Enter closes nothing. The number of bars is the exception to the preview: it is TradeCraft's own
// row, and loads the chart again only once it is kept.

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
	settingsCheckbox unit.Dp = 18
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

// settingsValues is what the dialog changes. The volume's bars aren't among them: they are an indicator,
// as on TradingView, which the legend's row hides or removes and the Indicators dialog adds back.
type settingsValues struct {
	UTC                     bool
	Bars                    int
	LegendVolume            bool // Status line › Volume: the volume's value in the legend's line of prices
	HideMarketStatus        bool // Status line › Open market status, unticked: no market item in the legend
	VertGrid, HorzGrid      bool
	MarginTop, MarginBottom int // percent
	// SymbolLabels is the compare's setting, which the dialog has no control for: a chart template carries it
	// and Apply defaults keeps it.
	SymbolLabels bool
	// ExtendedHours is Symbol › Extended trading hours (settings.extendedHours, extended.go). Like the number
	// of bars it is everyone's and waits for Ok: the chart isn't loaded again for a preview.
	ExtendedHours bool
}

// defaultSettings is what a state without settings shows, and what the Template menu's Apply defaults
// puts back.
func defaultSettings() settingsValues {
	return chartSettingsOf(viewOf(&state.State{}, ""))
}

// chartSettingsOf is the dialog's part of a view.
func chartSettingsOf(v view) settingsValues {
	return settingsValues{UTC: v.UTC, Bars: v.Bars, LegendVolume: v.LegendVolume, VertGrid: v.VertGrid, HorzGrid: v.HorzGrid,
		MarginTop: v.MarginTop, MarginBottom: v.MarginBottom, SymbolLabels: v.SymbolLabels,
		ExtendedHours: v.ExtendedHours, HideMarketStatus: v.HideMarketStatus}
}

// preview puts the values on a view, but the number of bars, which waits until the dialog closes.
func (sv settingsValues) preview(v *view) {
	v.UTC, v.LegendVolume, v.VertGrid, v.HorzGrid = sv.UTC, sv.LegendVolume, sv.VertGrid, sv.HorzGrid
	v.MarginTop, v.MarginBottom = sv.MarginTop, sv.MarginBottom
	v.SymbolLabels = sv.SymbolLabels
	v.HideMarketStatus = sv.HideMarketStatus
}

// chartSettingsDialog is the Settings dialog.
type chartSettingsDialog struct {
	dialog     kit.Dialog
	tabs       kit.SideTabs
	template   kit.Select
	cancel, ok kit.Button

	zone         kit.Select    // Symbol: Timezone
	bars         kit.TextField // Symbol: Bars to load per chart
	extended     kit.Checkbox  // Symbol: Extended trading hours
	legendVolume kit.Checkbox  // Status line: Volume
	marketStatus kit.Checkbox  // Status line: Open market status
	vert, horz   kit.Checkbox  // Canvas: the grid's lines
	top, bottom  kit.TextField // Canvas: the margins

	// previewing is whether the chart shows draft instead of what the state has: from when the dialog opens
	// until it closes. was is what the state had then.
	previewing bool
	cancelled  bool // Cancel is closing the dialog
	was, draft settingsValues

	// slot is the chart the dialog was opened for, which it edits whichever chart is active later (H4). extra
	// is the keys of a chart template that only the browser reads, kept for settings.look at Ok, and all
	// the foot's box that has the look go to every chart of the layout at Ok. tplIDs are the ids of the
	// saved templates the select lists after its two actions, as it listed them last.
	slot   *slot
	extra  map[string]json.RawMessage
	all    kit.Checkbox
	tplIDs []string

	// sections is the registered sections the dialog lists after the measured ones, as of its opening
	// (settingsections.go), and applying those whose Apply the Ok under way runs.
	sections, applying []settingsSection

	// dirLine is the line that names the data folder dirFor, made once and not in every frame.
	dirLine, dirFor string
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
	d.all.Label = "Apply to all"
	d.zone = kit.Select{Options: []string{zoneUTC: "UTC", zoneLocal: ""}, Width: settingsSelect}
	// Whole numbers, as TradingView's fields: a point isn't taken.
	d.bars = kit.TextField{Numeric: true, Whole: true, Stepper: true, Width: settingsNumber}
	d.top = kit.TextField{Numeric: true, Whole: true, Stepper: true, Width: settingsNumber}
	d.bottom = kit.TextField{Numeric: true, Whole: true, Stepper: true, Width: settingsNumber}
	d.legendVolume.Label = "Volume"
	d.marketStatus.Label = "Open market status"
	d.extended.Label = extendedName
	d.vert.Label, d.horz.Label = "Vertical grid lines", "Horizontal grid lines"
	d.dialog = kit.Dialog{
		Title: settingsName, Width: settingsWidth, Margin: settingsMargin,
		// The window under it isn't dimmed and stays in use, and a press beside the card leaves it open, as
		// on TradingView: the chart shows each change and can be moved to see it.
		Floating: true,
		// A higher section grows the card downwards, as TradingView's: its top stays where it opened.
		KeepTop: true,
		Body:    s.layoutChartSettings, Left: s.layoutTemplate,
		// The sections' column stays while a long section scrolls, as TradingView's.
		Pinned: s.layoutSettingsSections,
		// No Default: Enter closes nothing on TradingView.
		Foot:    []*kit.Button{&d.cancel, &d.ok},
		OnClose: s.chartSettingsClosed,
	}
}

// openChartSettings opens the Settings dialog on the section it was last on, with what the state has, and
// closes the menus and cards that are open. While it is open, or a modal dialog is, it does nothing.
func (s *Shell) openChartSettings() {
	d := &s.chartSettings
	if s.host.Modal() || d.dialog.IsOpen(&s.host) {
		return
	}
	// From the menu bar no press has closed them, and one in the card wouldn't: it doesn't reach what is
	// under the card.
	s.host.CloseAll()
	if s.dirty.Load() {
		s.sync()
	}
	d.was = chartSettingsOf(s.shown)
	d.cancelled = false
	d.slot, d.extra, d.all.Value = s.slot, nil, false
	s.listSections()
	for _, sec := range d.sections {
		if sec.Open != nil {
			sec.Open(s)
		}
	}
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
	d.extended.Value = sv.ExtendedHours
	d.legendVolume.Value = sv.LegendVolume
	d.marketStatus.Value = !sv.HideMarketStatus
	d.vert.Value, d.horz.Value = sv.VertGrid, sv.HorzGrid
	d.top.SetText(strconv.Itoa(sv.MarginTop))
	d.bottom.SetText(strconv.Itoa(sv.MarginBottom))
}

// zonePicked is what the dialog does when the time zone is changed elsewhere while it is open, as by the
// clock's menu under it: that is the dialog's zone too, and Cancel doesn't undo it.
func (d *chartSettingsDialog) zonePicked(utc bool) {
	if !d.previewing {
		return
	}
	d.was.UTC, d.draft.UTC = utc, utc
	d.zone.Value = zoneLocal
	if utc {
		d.zone.Value = zoneUTC
	}
}

// numberField is one of the dialog's number fields: where its number is in the draft and what it may be.
type numberField struct {
	field  *kit.TextField
	value  *int
	lo, hi int
}

// numbers is the dialog's number fields.
func (d *chartSettingsDialog) numbers() [3]numberField {
	return [3]numberField{
		{&d.bars, &d.draft.Bars, minBars, series.MaxBars},
		{&d.top, &d.draft.MarginTop, 0, maxMarginPercent},
		{&d.bottom, &d.draft.MarginBottom, 0, maxMarginPercent},
	}
}

// take makes the field's text the draft's number, as tradingview.com's fields do when they are left or
// Enter is pressed: a number out of range becomes the nearest in it, and a text that is no number the
// number the field had. The field then says what was taken. It returns whether the draft changed.
func (n numberField) take() bool {
	v, err := strconv.Atoi(strings.TrimSpace(n.field.Text()))
	if err != nil {
		v = *n.value
	}
	v = max(n.lo, min(n.hi, v))
	if text := strconv.Itoa(v); n.field.Text() != text {
		n.field.SetText(text)
	}
	if v == *n.value {
		return false
	}
	*n.value = v
	return true
}

// chartSettingsClosed is what the dialog does when it closes, however it does: Cancel shows the state again,
// anything else, the window's own close too, takes the numbers still in the fields and writes what was
// changed.
func (s *Shell) chartSettingsClosed() {
	d := &s.chartSettings
	if !d.previewing {
		return
	}
	d.previewing = false
	defer func() {
		for _, sec := range d.sections {
			if sec.Closed != nil {
				sec.Closed(s)
			}
		}
	}()
	if d.cancelled {
		s.sync()
		return
	}
	for _, n := range d.numbers() {
		n.take()
	}
	was, now, extra, all := d.was, d.draft, d.extra, d.all.Value
	d.applying = s.dirtySections()
	defer func() { d.applying = nil }()
	if !s.onSlot(d.slot, func() { s.saveSettings(was, now, extra, all) }) {
		s.saveSettings(was, now, extra, all)
	}
}

// saveSettings writes what differs between was and now to the chart the shell works on, in one write. The
// chart's own look has what differs from settings.look (H4); the number of bars is the one setting that is
// everyone's. extra are keys of a chart template that only the browser reads, which go to settings.look as they
// were. With all the chart's look then goes to every chart of the layout. Every other key stays as it is, and
// with nothing changed nothing is written.
func (s *Shell) saveSettings(was, now settingsValues, extra map[string]json.RawMessage, all bool) {
	applying := s.chartSettings.applying
	if now == was && len(extra) == 0 && !all && len(applying) == 0 {
		s.sync()
		return
	}
	s.update(func(st *state.State) {
		for _, sec := range applying { // the registered sections' part of the one write
			sec.Apply(s, st)
		}
		if now.Bars != was.Bars {
			if st.Settings == nil {
				st.Settings = &state.Settings{}
			}
			st.Settings.Bars = &now.Bars
		}
		if now.ExtendedHours != was.ExtendedHours {
			if st.Settings == nil {
				st.Settings = &state.Settings{}
			}
			st.Settings.ExtendedHours = &now.ExtendedHours
		}
		if now != was {
			base := settingsLookOf(st)
			s.editPane(st, s.shown.Pane, func(p *state.Pane) { writeLook(p, was, now, base) })
		}
		if len(extra) > 0 {
			// The keys the desktop doesn't read: settings.look has them for the browser, and the chart's own look
			// keeps them too.
			s.editPane(st, s.shown.Pane, func(p *state.Pane) {
				l := &state.Look{}
				if p.Look != nil {
					l = state.CloneLook(p.Look)
				}
				if l.Extra == nil {
					l.Extra = map[string]json.RawMessage{}
				}
				for k, v := range extra {
					if !desktopLookKeys[k] {
						l.Extra[k] = v
					}
				}
				p.Look = l
				if lookEmpty(l) {
					p.Look = nil
				}
			})
		}
		s.writeBrowserLook(st, extra)
		if all {
			s.copyLook(st)
		}
	})
}

// writeBrowserLook puts the keys of a chart template that the desktop doesn't read into settings.look, where
// they differ from what it has.
func (s *Shell) writeBrowserLook(st *state.State, extra map[string]json.RawMessage) {
	for k, v := range extra {
		if desktopLookKeys[k] {
			continue
		}
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		if st.Settings.Look == nil {
			st.Settings.Look = &state.Look{}
		}
		l := st.Settings.Look
		if l.Extra == nil {
			l.Extra = map[string]json.RawMessage{}
		}
		l.Extra[k] = v
	}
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
		pick := d.template.Value
		d.template.Value = -1 // a menu of things to do, not a choice that stays
		switch {
		case pick == 0:
			v := defaultSettings()
			v.SymbolLabels = d.draft.SymbolLabels
			d.show(v)
			d.extra = nil
			changed = true
		case pick == 1:
			s.askTemplateName("Save chart template", "Save", "", false, s.chartTemplateTaken,
				func(name string, _, _ bool) { s.saveChartTemplate(name) })
		case pick-2 < len(d.tplIDs):
			s.applyChartTemplate(d.tplIDs[pick-2])
		}
	}
	d.all.Changed(gtx)
	if d.zone.Changed(gtx) {
		d.draft.UTC, changed = d.zone.Value == zoneUTC, true
	}
	if d.extended.Changed(gtx) {
		d.draft.ExtendedHours = d.extended.Value // nothing to preview: it waits for Ok
	}
	if d.legendVolume.Changed(gtx) {
		d.draft.LegendVolume, changed = d.legendVolume.Value, true
	}
	if d.marketStatus.Changed(gtx) {
		d.draft.HideMarketStatus, changed = !d.marketStatus.Value, true
	}
	if d.vert.Changed(gtx) {
		d.draft.VertGrid, changed = d.vert.Value, true
	}
	if d.horz.Changed(gtx) {
		d.draft.HorzGrid, changed = d.horz.Value, true
	}
	for _, n := range d.numbers() {
		f := n.field
		if step := f.Stepped(gtx); step != 0 {
			// From the number in the field, or from the one it had when the text is none.
			from, err := strconv.Atoi(strings.TrimSpace(f.Text()))
			if err != nil {
				from = *n.value
			}
			f.SetText(strconv.Itoa(max(n.lo, min(n.hi, from+step))))
			changed = n.take() || changed
		}
		f.Changed(gtx) // typing changes nothing
		if f.Escaped(gtx) {
			// Esc drops what was typed and leaves the field, which the kit's field has done; the dialog
			// stays open for a second Esc.
			f.SetText(strconv.Itoa(*n.value))
			f.Blurred(gtx)
			continue
		}
		_, entered := f.Submitted(gtx)
		if f.Blurred(gtx) || entered {
			changed = n.take() || changed
		}
	}
	if changed {
		s.sync()
	}
	switch {
	case d.cancel.Clicked(gtx):
		d.cancelled = true
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx):
		d.dialog.Close(&s.host)
	}
}

// layoutTemplate is the foot's left: the Template menu, with Apply defaults, Save as… and the saved templates,
// and the box that has the look go to every chart (P: where TradingView has Apply to all wasn't measured).
func (s *Shell) layoutTemplate(gtx layout.Context) layout.Dimensions {
	d := &s.chartSettings
	if d.slot != nil && d.slot != s.slot {
		if dims, ok := s.onSlotLayout(d.slot, gtx, s.layoutTemplate); ok {
			return dims
		}
	}
	ids, names := s.chartTemplateList()
	d.template.Options = append([]string{"Apply defaults", "Save as…"}, names...)
	d.tplIDs = ids
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.template.Layout(gtx, s.th) }),
		layout.Rigid(layout.Spacer{Width: 16}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.all.Layout(gtx, s.th) }),
	)
}

// layoutChartSettings is the dialog's body: the sections' column, and right of it the selected section's rows.
// It is as high as the higher of the two.
func (s *Shell) layoutChartSettings(gtx layout.Context) layout.Dimensions {
	d, th := &s.chartSettings, s.th
	if d.slot != nil && d.slot != s.slot {
		if dims, ok := s.onSlotLayout(d.slot, gtx, s.layoutChartSettings); ok {
			return dims
		}
	}
	s.chartSettingsEvents(gtx)
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	if d.tabs.Changed(gtx) {
		gtx.Execute(op.InvalidateCmd{})
	}
	width := gtx.Constraints.Max.X
	dp := gtx.Dp

	// The selected section.
	x := min(dp(settingsPaneX), width)
	p := chartSettingsPane{gtx: gtx, th: th, y: dp(settingsPanePad)}
	p.gtx.Constraints = layout.Constraints{Max: image.Pt(width-x, 1<<20)}
	pane := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	switch d.tabs.Selected {
	case sectionSymbol:
		p.heading("DATA MODIFICATION")
		p.labels("Timezone", "Bars to load per chart")
		cg, row := p.begin("Timezone")
		d.zone.Layout(cg, th)
		p.end(row)
		cg, row = p.begin("Bars to load per chart")
		d.bars.Layout(cg, th, &s.focus)
		p.end(row)
		p.check(&d.extended)
	case sectionStatus:
		p.heading("INSTRUMENT")
		p.check(&d.marketStatus) // before Volume, as in TradingView's list (measurements 23.7)
		p.check(&d.legendVolume)
	case sectionCanvas:
		p.heading("CHART BASIC STYLES")
		p.check(&d.vert)
		p.check(&d.horz)
		p.y += dp(settingsBreak)
		p.heading("MARGINS")
		p.labels("Top", "Bottom")
		cg, row := p.begin("Top")
		p.number(cg, &d.top, &s.focus, "%")
		p.end(row)
		cg, row = p.begin("Bottom")
		p.number(cg, &d.bottom, &s.focus, "%")
		p.end(row)
	default:
		// A registered section draws its own rows.
		if i := d.tabs.Selected - sectionCanvas - 1; i >= 0 && i < len(d.sections) && d.sections[i].Layout != nil {
			at := op.Offset(image.Pt(0, p.y)).Push(gtx.Ops)
			p.y += d.sections[i].Layout(s, p.gtx, d).Size.Y
			at.Pop()
		}
	}
	pane.Pop()
	return layout.Dimensions{Size: image.Pt(width, p.y+dp(settingsPanePad))}
}

// layoutSettingsSections is the dialog's left column: the sections, and under them where everything is
// saved. The dialog keeps it in place while the selected section scrolls (kit.Dialog's Pinned).
func (s *Shell) layoutSettingsSections(gtx layout.Context) layout.Dimensions {
	d, th := &s.chartSettings, s.th
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	width := gtx.Constraints.Max.X
	dp := gtx.Dp
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(min(dp(settingsTabs), width), 1<<20)}
	at := op.Offset(image.Pt(0, dp(settingsTabsTop))).Push(gtx.Ops)
	left := dp(settingsTabsTop) + d.tabs.Layout(lgtx, th).Size.Y
	at.Pop()
	if dir := s.cfg.DataDir; dir != "" {
		if d.dirFor != dir {
			d.dirFor, d.dirLine = dir, "Everything you save is in "+dir+"."
		}
		left += dp(settingsDirGap)
		tgtx := lgtx
		tgtx.Constraints.Max.X = max(0, lgtx.Constraints.Max.X-2*dp(settingsDirPad))
		at := op.Offset(image.Pt(dp(settingsDirPad), left)).Push(gtx.Ops)
		// The hints' text of TradingView's dialog: 13 sp in lines of 18.
		left += th.Wrapped(tgtx, d.dirLine, kit.Body, th.Muted).Size.Y
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(min(dp(settingsTabs), width), left)}
}

// chartSettingsPane draws a section's rows one under the other, from y down.
type chartSettingsPane struct {
	gtx layout.Context // its Max.X is the pane's width
	th  *kit.Theme
	y   int
	col int // where the controls start: after the widest label of the rows that follow
}

// heading draws a part's heading, which is written in capitals as TradingView shows it: 11 sp in the muted
// colour, in the middle of a row of 32 dp.
func (p *chartSettingsPane) heading(text string) {
	gtx := p.gtx
	row := gtx.Dp(settingsHeading)
	size := p.th.Measure(gtx, text, kit.Tiny)
	at := op.Offset(image.Pt(0, p.y+(row-size.Y)/2)).Push(gtx.Ops)
	p.th.Label(gtx, text, kit.Tiny, p.th.Muted)
	at.Pop()
	p.y += row
}

// labels says which rows with a control follow: the controls start 20 dp after the widest of their labels,
// as the columns of TradingView's grid do.
func (p *chartSettingsPane) labels(a, b string) {
	p.col = max(p.th.Measure(p.gtx, a, kit.Roomy).X, p.th.Measure(p.gtx, b, kit.Roomy).X) + p.gtx.Dp(settingsLabelGap)
}

// begin draws a setting's label in the middle of a row of 50 dp and returns the context for its control,
// which the caller lays out before end: at the controls' column, in the middle of the row.
func (p *chartSettingsPane) begin(label string) (layout.Context, op.TransformStack) {
	gtx := p.gtx
	row, box := gtx.Dp(settingsRow), gtx.Dp(settingsControl)
	size := p.th.Measure(gtx, label, kit.Roomy)
	at := op.Offset(image.Pt(0, p.y+(row-size.Y)/2)).Push(gtx.Ops)
	p.th.Label(gtx, label, kit.Roomy, p.th.Text)
	at.Pop()
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-p.col), box)}
	return cgtx, op.Offset(image.Pt(p.col, p.y+(row-box)/2)).Push(gtx.Ops)
}

// end ends a row that begin began.
func (p *chartSettingsPane) end(row op.TransformStack) {
	row.Pop()
	p.y += p.gtx.Dp(settingsRow)
}

// check draws a row that is a checkbox, from the pane's left edge.
func (p *chartSettingsPane) check(c *kit.Checkbox) {
	gtx := p.gtx
	row := gtx.Dp(settingsRow)
	at := op.Offset(image.Pt(0, p.y+(row-gtx.Dp(settingsCheckbox))/2)).Push(gtx.Ops)
	c.Layout(gtx, p.th)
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

// applyLook gives the chart the view's margins, grid lines and legend.
func (s *Shell) applyLook(v view) {
	s.chart.Margins = chart.Margins{Top: float64(v.MarginTop) / 100, Bottom: float64(v.MarginBottom) / 100}
	s.chart.NoVertGrid, s.chart.NoHorzGrid = !v.VertGrid, !v.HorzGrid
	s.chart.LegendVolume = v.LegendVolume
	s.chart.SymbolLabels = v.SymbolLabels
}
