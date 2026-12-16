package shell

import (
	"gioui.org/layout"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/state"
)

// settingsSection is a section of the Settings dialog that a file adds after the measured ones (Symbol,
// Status line, Canvas): Trading at 60, Alerts at 70, Events at 80 (measurements 23.7) and Data at 90, which
// is TradeCraft's own. The row is the package's: a section's controls and its draft are fields of the
// Shell, which Open fills.
type settingsSection struct {
	ID, Name string
	Order    int
	Icon     *icons.Icon // made for a box of 28 dp, as the measured sections'; nil for none
	// Shown is whether this shell lists the section: not when the binary doesn't wire its data. Nil is always.
	Shown func(s *Shell) bool
	// Open is called when the dialog opens, for the section to read what the state has into its controls.
	Open func(s *Shell)
	// Layout draws the section's rows at the origin, as wide as the constraints' Max, and returns their height.
	Layout func(s *Shell, gtx layout.Context, d *chartSettingsDialog) layout.Dimensions
	// Dirty is whether Ok has something of the section's to write, and Apply writes it to st: every dirty
	// section's Apply runs in the dialog's one update. Cancel calls neither.
	Dirty func(s *Shell) bool
	Apply func(s *Shell, st *state.State)
	// Closed is called when the dialog has closed, however it did, after the Apply of an Ok: for a section
	// to drop what was typed and not kept, as the Data section does a key. Nil is nothing to do.
	Closed func(s *Shell)
}

// settingsSections is the registered sections, in their order.
var settingsSections = registry[settingsSection]{what: "Settings section"}

// addSettingsSection registers a section, from an init function.
func addSettingsSection(sec settingsSection) {
	settingsSections.add(sec.ID, sec.Order, sec, 1)
}

// listSections puts the measured sections and the registered ones this shell shows in the dialog's column.
func (s *Shell) listSections() {
	d := &s.chartSettings
	d.tabs.Labels = append(d.tabs.Labels[:0], "Symbol", "Status line", "Canvas")
	d.tabs.Icons = append(d.tabs.Icons[:0], icons.TypeCandles, icons.TabStatus, icons.TabCanvas)
	d.sections = d.sections[:0]
	for i := range settingsSections.rows {
		sec := settingsSections.rows[i].v
		if sec.Shown != nil && !sec.Shown(s) {
			continue
		}
		d.sections = append(d.sections, sec)
		d.tabs.Labels, d.tabs.Icons = append(d.tabs.Labels, sec.Name), append(d.tabs.Icons, sec.Icon)
	}
	if d.tabs.Selected >= len(d.tabs.Labels) {
		d.tabs.Selected = sectionSymbol
	}
}

// dirtySections is the registered sections that have something to write.
func (s *Shell) dirtySections() []settingsSection {
	var out []settingsSection
	for _, sec := range s.chartSettings.sections {
		if sec.Apply != nil && sec.Dirty != nil && sec.Dirty(s) {
			out = append(out, sec)
		}
	}
	return out
}

// openSettingsOn opens the Settings dialog on the section with the id: a registered one's, or "symbol",
// "status" or "canvas". A section this shell doesn't list leaves it on the one it was on.
func (s *Shell) openSettingsOn(id string) {
	d := &s.chartSettings
	if !d.dialog.IsOpen(&s.host) {
		s.openChartSettings()
	}
	if !d.dialog.IsOpen(&s.host) {
		return // a modal dialog is open
	}
	switch id {
	case "symbol":
		d.tabs.Selected = sectionSymbol
	case "status":
		d.tabs.Selected = sectionStatus
	case "canvas":
		d.tabs.Selected = sectionCanvas
	}
	for i, sec := range d.sections {
		if sec.ID == id {
			d.tabs.Selected = sectionCanvas + 1 + i
		}
	}
	s.cfg.Wake()
}
