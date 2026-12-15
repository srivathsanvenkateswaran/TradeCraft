package shell

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// A compare's settings (P: TradingView's dialog wasn't opened, measurements 31's "Not seen"): the legend row's
// Settings button opens a small dialog in the form of an indicator's, with Style for the colour and the line's
// width and Scale for where the compare is drawn. Nothing is written while it is open; Ok writes what changed in
// one update, and Cancel writes nothing. Esc and a press beside the card keep the changes, as the indicator's
// settings do.

// cmpSettings is the dialog and what the shell keeps for it.
type cmpSettings struct {
	slot   *slot // the chart it was opened for, which it keeps until it closes (onSlot)
	dialog kit.Dialog
	tabs   kit.Tabs
	tab    int // the tab that was used last
	open   bool
	sym    string

	palette kit.Palette
	swatch  kit.Button
	color   color.NRGBA
	picked  bool // a swatch was picked since the dialog opened

	width, scale kit.Select
	// startWidth and startScale are what the compare had when the dialog opened.
	startWidth int
	startScale chart.CompareScale

	cancel, ok kit.Button
	cancelled  bool
}

// compareWidths are the widths the dialog offers, in dp: a line of 1 to 4, as an indicator's.
var compareWidths = []string{"1", "2", "3", "4"}

// compareScaleNames are the scale select's options, in the order of chart.CompareScale.
var compareScaleNames = []string{"Same % scale", "New price scale", "New pane"}

// openCompareSettings opens the dialog for the compare sym of the chart the shell works on.
func (s *Shell) openCompareSettings(sym string) {
	st := &s.cmpSettings
	if st.open {
		st.cancelled = true
		st.dialog.Close(&s.host)
	}
	i := slices.Index(s.shown.Compares, sym)
	if i < 0 {
		return
	}
	o := s.shown.CompareOpts[sym]
	col := compareColor(i)
	if o.Color != nil {
		col = *o.Color
	}
	*st = cmpSettings{slot: s.slot, tab: st.tab, open: true, sym: sym, startWidth: int(compareWidthDefault)}
	st.color, _ = cssColor(col)
	if o.Width != nil {
		st.startWidth = min(max(*o.Width, 1), len(compareWidths))
	}
	if o.Scale != nil {
		st.startScale = scaleOf(*o.Scale)
	}
	st.width = kit.Select{Options: compareWidths, Value: st.startWidth - 1, Width: setField}
	st.scale = kit.Select{Options: compareScaleNames, Value: int(st.startScale), Width: setField + 40}
	st.swatch = kit.Button{Label: "Colour"}
	st.cancel = kit.Button{Label: "Cancel"}
	st.ok = kit.Button{Kind: kit.Primary, Label: "Ok"}
	st.tabs.Labels = []string{"Style", "Scale"}
	st.tabs.Selected = min(st.tab, len(st.tabs.Labels)-1)
	st.dialog = kit.Dialog{
		Title: ticker(sym), NoScrim: true, KeepTop: true,
		Body: s.layoutCompareSettings, Foot: []*kit.Button{&st.cancel, &st.ok}, OnClose: s.compareSettingsClosed,
	}
	st.dialog.Open(&s.host, nil)
}

// compareWidthDefault is a compare's line width in dp when its options have none (chart's compareWidth).
const compareWidthDefault = 2

// compareSettingsClosed writes what the form changed, unless it was cancelled.
func (s *Shell) compareSettingsClosed() {
	st := &s.cmpSettings
	st.open = false
	st.palette.Close(&s.host)
	if st.cancelled {
		return
	}
	width, sc := st.width.Value+1, chart.CompareScale(st.scale.Value)
	if !st.picked && width == st.startWidth && sc == st.startScale {
		return
	}
	s.setCompareOpt(st.slot, st.sym, func(o *state.CompareOpt) {
		if st.picked {
			c := hexOf(st.color)
			o.Color = &c
		}
		if width != st.startWidth {
			o.Width = &width
			if width == compareWidthDefault {
				o.Width = nil
			}
		}
		if sc != st.startScale {
			name := scaleName(sc)
			o.Scale = &name
			if sc == chart.ComparePercent {
				o.Scale = nil
			}
		}
	})
}

// closeCompareSettings closes the dialog, keeping what was changed or not.
func (s *Shell) closeCompareSettings(keep bool) {
	s.cmpSettings.cancelled = !keep
	s.cmpSettings.dialog.Close(&s.host)
}

// compareSettingsEvents reads what was done in the dialog since the last frame. It returns false when that
// closed it.
func (s *Shell) compareSettingsEvents(gtx layout.Context) bool {
	st := &s.cmpSettings
	if !slices.Contains(s.shown.Compares, st.sym) { // removed somewhere else
		s.closeCompareSettings(false)
		return false
	}
	if st.tabs.Changed(gtx) {
		st.tab = st.tabs.Selected
		st.palette.Close(&s.host)
	}
	st.width.Changed(gtx)
	st.scale.Changed(gtx)
	for st.swatch.Clicked(gtx) {
		if st.palette.IsOpen(&s.host) {
			st.palette.Close(&s.host)
			continue
		}
		st.palette.Value = st.color
		st.palette.Open(&s.host, &st.swatch)
	}
	for {
		c, ok := st.palette.Picked(gtx)
		if !ok {
			break
		}
		st.color, st.picked = c, true
	}
	for st.cancel.Clicked(gtx) {
		s.closeCompareSettings(false)
		return false
	}
	for st.ok.Clicked(gtx) {
		s.closeCompareSettings(true)
		return false
	}
	return true
}

// layoutCompareSettings is the dialog's body: the tabs, and the rows of the selected one.
func (s *Shell) layoutCompareSettings(gtx layout.Context) layout.Dimensions {
	if d, ok := s.onSlotLayout(s.cmpSettings.slot, gtx, s.layoutCompareSettings); ok {
		return d
	}
	st, th := &s.cmpSettings, s.th
	if gtx.Enabled() && !s.compareSettingsEvents(gtx) {
		return layout.Dimensions{}
	}
	width := gtx.Constraints.Max.X
	tabs := st.tabs.Layout(gtx, th).Size.Y
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	at := op.Offset(image.Pt(0, tabs+gtx.Dp(setPadY))).Push(gtx.Ops)
	row := gtx.Dp(setRow)
	var form int
	if st.tabs.Selected == 1 {
		s.settingsRow(fgtx, 0, "Scale", width-gtx.Dp(unit.Dp(setField+40)), gtx.Dp(unit.Dp(setField+40)), func(gtx layout.Context) layout.Dimensions {
			return st.scale.Layout(gtx, th)
		})
		form = row
	} else {
		col := width - gtx.Dp(setField)
		st.swatch.Open = st.palette.IsOpen(&s.host)
		s.settingsRow(fgtx, 0, "Colour", col, 0, func(gtx layout.Context) layout.Dimensions {
			return kit.SwatchLine(gtx, th, &st.swatch, st.color, unit.Dp(2))
		})
		s.settingsRow(fgtx, row, "Line width", col, gtx.Dp(setField), func(gtx layout.Context) layout.Dimensions {
			return st.width.Layout(gtx, th)
		})
		form = 2 * row
	}
	at.Pop()
	return layout.Dimensions{Size: image.Pt(width, tabs+max(gtx.Dp(setMinBody), form+2*gtx.Dp(setPadY)))}
}
