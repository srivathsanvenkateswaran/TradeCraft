package shell

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// Settings › Alerts (measurements 23.7): Chart line visibility has Alert lines with their colour and Only
// active alerts; Notifications has Alert volume and Automatically hide toasts. All four start on.

// DefaultAlertVolume is the alert volume while the settings have none, of 100 (P: TradingView's slider
// wasn't measured). The desktop process and a page that notifies itself play an alert's sound at it too.
const DefaultAlertVolume = 80

// alertSettingsValues is Settings › Alerts as the shell reads it.
type alertSettingsValues struct {
	lines      bool
	lineColor  color.NRGBA
	hasColor   bool // the settings have a colour; without one the lines have the theme's alert colour
	onlyActive bool
	volume     float64 // 0 to 100
	hideToasts bool
}

// alertValuesOf reads the values from the settings, with the start values for what they lack.
func alertValuesOf(st *state.State) alertSettingsValues {
	v := alertSettingsValues{lines: true, onlyActive: true, volume: DefaultAlertVolume, hideToasts: true}
	if st.Settings == nil || st.Settings.Alerts == nil {
		return v
	}
	a := st.Settings.Alerts
	if a.Lines != nil {
		v.lines = *a.Lines
	}
	if a.OnlyActive != nil {
		v.onlyActive = *a.OnlyActive
	}
	if a.Volume != nil {
		v.volume = min(max(*a.Volume, 0), 100)
	}
	if a.HideToasts != nil {
		v.hideToasts = *a.HideToasts
	}
	if a.LineColor != nil {
		if c, ok := cssColor(*a.LineColor); ok {
			v.lineColor, v.hasColor = c, true
		}
	}
	return v
}

// alertSection is the section's controls and what the shell last read of the settings.
type alertSection struct {
	read   alertSettingsValues
	readAt uint64 // the sync the values are of, plus 1

	start                                   alertSettingsValues // what the dialog opened with
	lines, onlyActive, volumeOn, hideToasts kit.Checkbox
	swatch                                  kit.Button
	palette                                 kit.Palette
	colour                                  color.NRGBA
	picked                                  bool // a colour was picked since the dialog opened
	volume                                  kit.Slider
}

func init() {
	addSettingsSection(settingsSection{
		ID: "alerts", Name: "Alerts", Order: 70, Icon: icons.RailAlerts,
		Shown:  (*Shell).hasAlerts,
		Open:   (*Shell).openAlertSection,
		Layout: (*Shell).layoutAlertSection,
		Dirty:  func(s *Shell) bool { return s.alertSectionDraft() != s.alertsOf().sect.start },
		Apply:  (*Shell).applyAlertSection,
	})
}

// openAlertSection reads the settings into the section's controls.
func (s *Shell) openAlertSection() {
	sec := &s.alertsOf().sect
	var v alertSettingsValues
	s.cfg.State.View(func(st *state.State) { v = alertValuesOf(st) })
	if !v.hasColor {
		v.lineColor = s.th.Warning
	}
	sec.start = v
	sec.lines = kit.Checkbox{Label: "Alert lines", Value: v.lines}
	sec.onlyActive = kit.Checkbox{Label: "Only active alerts", Value: v.onlyActive}
	// The box off is the volume at nothing; ticked again, it is back where the slider was (P).
	sec.volumeOn = kit.Checkbox{Label: "Alert volume", Value: v.volume > 0}
	sec.hideToasts = kit.Checkbox{Label: "Automatically hide toasts", Value: v.hideToasts}
	sec.volume = kit.Slider{Value: float32(v.volume / 100), Label: "Alert volume"}
	if v.volume == 0 {
		sec.volume.Value = DefaultAlertVolume / 100.0
	}
	sec.swatch = kit.Button{Label: "Alert lines' colour"}
	sec.colour, sec.picked = v.lineColor, false
	sec.palette.Close(&s.host)
}

// alertSectionDraft is the settings as the section's controls have them.
func (s *Shell) alertSectionDraft() alertSettingsValues {
	sec := &s.alertsOf().sect
	v := sec.start
	v.lines, v.onlyActive, v.hideToasts = sec.lines.Value, sec.onlyActive.Value, sec.hideToasts.Value
	v.volume = 0
	if sec.volumeOn.Value {
		v.volume = float64(int(sec.volume.Value*100 + 0.5))
	}
	if sec.picked {
		v.lineColor, v.hasColor = sec.colour, true
	}
	return v
}

// applyAlertSection writes what the section changed into the settings' alerts, in the dialog's update.
func (s *Shell) applyAlertSection(st *state.State) {
	was, now := s.alertsOf().sect.start, s.alertSectionDraft()
	if st.Settings == nil {
		st.Settings = &state.Settings{}
	}
	if st.Settings.Alerts == nil {
		st.Settings.Alerts = &state.AlertSettings{}
	}
	a := st.Settings.Alerts
	if now.lines != was.lines {
		a.Lines = &now.lines
	}
	if now.onlyActive != was.onlyActive {
		a.OnlyActive = &now.onlyActive
	}
	if now.volume != was.volume {
		a.Volume = &now.volume
	}
	if now.hideToasts != was.hideToasts {
		a.HideToasts = &now.hideToasts
	}
	if now.hasColor && (now.lineColor != was.lineColor || !was.hasColor) {
		c := hexOf(now.lineColor)
		a.LineColor = &c
	}
}

// layoutAlertSection draws the section's rows (measurements 23.7): the colour beside Alert lines, and a
// slider beside Alert volume (P until TM2: the row's control wasn't seen).
func (s *Shell) layoutAlertSection(gtx layout.Context, _ *chartSettingsDialog) layout.Dimensions {
	sec, th := &s.alertsOf().sect, s.th
	if gtx.Enabled() {
		sec.lines.Changed(gtx)
		sec.onlyActive.Changed(gtx)
		sec.volumeOn.Changed(gtx)
		sec.hideToasts.Changed(gtx)
		if sec.volume.Changed(gtx) {
			sec.volumeOn.Value = sec.volume.Value > 0
		}
		for sec.swatch.Clicked(gtx) {
			if sec.palette.IsOpen(&s.host) {
				sec.palette.Close(&s.host)
				continue
			}
			sec.palette.Value = sec.colour
			sec.palette.Open(&s.host, &sec.swatch)
		}
		for {
			c, ok := sec.palette.Picked(gtx)
			if !ok {
				break
			}
			sec.colour, sec.picked = c, true
		}
	}
	p := chartSettingsPane{gtx: gtx, th: th}
	beside := func(c *kit.Checkbox, w layout.Widget) {
		row := gtx.Dp(settingsRow)
		y := p.y
		p.check(c)
		x := th.Measure(gtx, c.Label, kit.Roomy).X + gtx.Dp(settingsCheckbox) + gtx.Dp(28)
		m := op.Record(gtx.Ops)
		d := w(gtx)
		drawn := m.Stop()
		at := op.Offset(image.Pt(x, y+(row-d.Size.Y)/2)).Push(gtx.Ops)
		drawn.Add(gtx.Ops)
		at.Pop()
	}
	p.heading("CHART LINE VISIBILITY")
	sec.swatch.Open = sec.palette.IsOpen(&s.host)
	beside(&sec.lines, func(gtx layout.Context) layout.Dimensions { return kit.Swatch(gtx, th, &sec.swatch, sec.colour) })
	p.check(&sec.onlyActive)
	p.y += gtx.Dp(settingsBreak)
	p.heading("NOTIFICATIONS")
	beside(&sec.volumeOn, func(gtx layout.Context) layout.Dimensions { return sec.volume.Layout(gtx, th, alertVolumeSlider) })
	p.check(&sec.hideToasts)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, p.y)}
}

// alertVolumeSlider is the volume slider's width, in dp (P).
const alertVolumeSlider = 140

// alertSettings is Settings › Alerts as of the last sync of the state.
func (s *Shell) alertSettings() alertSettingsValues {
	sec := &s.alertsOf().sect
	if sec.readAt != s.syncs+1 {
		s.cfg.State.View(func(st *state.State) { sec.read = alertValuesOf(st) })
		sec.readAt = s.syncs + 1
	}
	return sec.read
}

// alertLineColor is the colour the alert lines are drawn in.
func (s *Shell) alertLineColor() color.NRGBA {
	if v := s.alertSettings(); v.hasColor {
		return v.lineColor
	}
	return s.th.Warning
}
