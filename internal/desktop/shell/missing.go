package shell

import (
	"gioui.org/layout"

	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
)

// dataSection is the id of the Settings section with the providers' keys, which stage 4's data settings
// register (TradeCraft's own, at order 90).
const dataSection = "data"

// missingView draws a market.Missing in the constraints' Max, where a panel has nothing to show: what is
// missing and why, and a link to the key that would fill it, which opens Settings › Data on the provider's
// row (pages.MissingView). The views are kept by what they say, so a panel calls this and keeps nothing.
func (s *Shell) missingView(gtx layout.Context, m market.Missing) layout.Dimensions {
	key := m.What + "\x00" + m.Provider
	v := s.missing[key]
	if v == nil {
		if s.missing == nil {
			s.missing = map[string]*pages.MissingView{}
		}
		v = &pages.MissingView{}
		s.missing[key] = v
	}
	return v.Layout(gtx, s.th, m, s.openDataSettings)
}

// openDataSettings opens Settings › Data with the provider's row to scroll to.
func (s *Shell) openDataSettings(provider string) {
	s.dataFocus = provider
	s.openSettingsOn(dataSection)
}
