package shell

import (
	"image"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
	"tradecraft/internal/state"
)

// The session's button, tradingview.com's (measurements 48): in the bottom bar right after the clock, on a
// chart of bars within the day of an exchange with pre- and post-market sessions (US stocks). It reads RTH
// with the regular session's bars and ETH with extended trading hours, and opens a menu headed SESSION with
// Regular and Extended, the one in use marked. A pick writes settings.extendedHours, the setting Settings ›
// Symbol's "Extended trading hours" has (extended.go). tradingview.com's menu also has 23 hours and 24 hours,
// which no keyless source has bars for.

// The button's texts, its tooltips, and the menu's header and rows: tradingview.com's.
const (
	sessRegularName  = "RTH"
	sessExtendedName = "ETH"
	sessRegularRow   = "Regular"
	sessExtendedRow  = "Extended"
	sessMenuName     = "Session"
	sessRegularTip   = "Regular trading hours"
	// sessMenuWidth is the menu's width (48: 124.9).
	sessMenuWidth = 125
)

// sessButton is the session's button in the bottom bar.
type sessButton struct {
	area kit.Area
	menu kit.Menu
	// shown is whether the chart on screen has the button, worked out when its symbol or interval isn't the
	// one it was worked out for.
	shown  bool
	symbol string
	tf     string
	known  bool
}

// sessLabel is the button's text for the setting.
func sessLabel(extended bool) string {
	if extended {
		return sessExtendedName
	}
	return sessRegularName
}

// setExtendedHours writes settings.extendedHours, in one write. The sync that follows loads the charts again.
func (s *Shell) setExtendedHours(on bool) {
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.ExtendedHours = &on
	})
}

// sessEvents takes the button's clicks and its menu's picks.
func (s *Shell) sessEvents(gtx layout.Context) {
	b := &s.bottom.sess
	if v := &s.shown; !b.known || b.symbol != v.Symbol || b.tf != v.TF {
		b.known, b.symbol, b.tf = true, v.Symbol, v.TF
		b.shown = series.IsIntraday(v.TF) && sessions.For(v.Symbol).ExtendedHours()
		if b.menu.IsOpen(&s.host) {
			b.menu.Close(&s.host)
		}
	}
	for b.area.Clicked(gtx) {
		if !b.shown {
			continue
		}
		if b.menu.IsOpen(&s.host) {
			b.menu.Close(&s.host)
			continue
		}
		b.menu.Gap, b.menu.MinWidth = bottomMenuGap, sessMenuWidth
		b.menu.Items = []kit.MenuItem{{Header: sessMenuName},
			{Label: sessRegularRow, Picked: !s.shown.ExtendedHours},
			{Label: sessExtendedRow, Picked: s.shown.ExtendedHours}}
		b.menu.Open(&s.host, &b.area.Button)
	}
	if i, ok := b.menu.Picked(gtx); ok && b.shown {
		if on := i == 2; on != s.shown.ExtendedHours {
			s.setExtendedHours(on)
		}
	}
}

// sessWidth is the button's width in px: its text and the bar's padding at each side (40 on tradingview.com),
// and none on a chart without the button.
func (s *Shell) sessWidth(gtx layout.Context) int {
	if !s.bottom.sess.shown {
		return 0
	}
	return s.th.Measure(gtx, sessLabel(s.shown.ExtendedHours), kit.Roomy).X + 2*gtx.Dp(bottomPad)
}

// layoutSess draws the button at the origin, as high as the bar, with the bar's fill under the pointer and
// while its menu is open.
func (s *Shell) layoutSess(gtx layout.Context, height int, cols headerColours) {
	b, th := &s.bottom.sess, s.th
	if !b.shown {
		return
	}
	a := &b.area
	a.Label, a.Open = sessLabel(s.shown.ExtendedHours), b.menu.IsOpen(&s.host)
	a.Tip = kit.Tip{Name: sessRegularTip, Side: kit.Above}
	if s.shown.ExtendedHours {
		a.Tip.Name = extendedName
	}
	box := image.Rect(0, 0, s.sessWidth(gtx), height)
	barFill(gtx, th, box, a, false, cols)
	barLabel(gtx, th, box, a.Label)
	a.Layout(gtx, th, box.Size(), barRadius)
}
