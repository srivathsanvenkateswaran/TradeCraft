package shell

import (
	"image/color"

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
}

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
