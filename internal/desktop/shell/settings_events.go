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

// Settings › Events (measurements 23.7): Economic events with Only future events and Events breaks and their
// colour under it, Latest news and News notification. Ideas isn't built. Earnings, Dividends and Splits are
// rows here too (P: tradingview.com keeps them in the series' properties, 32.7, and where it offers their
// switches wasn't seen). All start as measured: on, but Events breaks and News notification.

// evValuesOf reads the values from the settings, with the start values for what they lack.
func evValuesOf(st *state.State) evSettingsValues {
	v := evSettingsValues{economic: true, onlyFuture: true, news: true, earnings: true, dividends: true, splits: true}
	if st.Settings == nil || st.Settings.Events == nil {
		return v
	}
	e := st.Settings.Events
	for _, f := range []struct {
		to   *bool
		from *bool
	}{{&v.economic, e.Economic}, {&v.onlyFuture, e.OnlyFuture}, {&v.breaks, e.Breaks}, {&v.news, e.News}, {&v.notify, e.NewsNotify},
		{&v.earnings, e.Earnings}, {&v.dividends, e.Dividends}, {&v.splits, e.Splits}} {
		if f.from != nil {
			*f.to = *f.from
		}
	}
	if e.BreaksColor != nil {
		if c, ok := cssColor(*e.BreaksColor); ok {
			v.breakColor, v.hasColor = c, true
		}
	}
	return v
}

// evSettings is Settings › Events as of the last sync of the state.
func (s *Shell) evSettings() evSettingsValues {
	c := &s.newsOf().ev
	if c.readAt != s.syncs+1 {
		s.cfg.State.View(func(st *state.State) { c.read = evValuesOf(st) })
		c.readAt = s.syncs + 1
	}
	return c.read
}

// evSection is the section's controls.
type evSection struct {
	start                                      evSettingsValues // what the dialog opened with
	economic, onlyFuture, breaks, news, notify kit.Checkbox
	earnings, dividends, splits                kit.Checkbox
	swatch                                     kit.Button
	palette                                    kit.Palette
	colour                                     color.NRGBA
	picked                                     bool
}

func init() {
	addSettingsSection(settingsSection{
		ID: "events", Name: "Events", Order: 80, Icon: icons.RailCalendars,
		Shown:  (*Shell).hasMarket,
		Open:   (*Shell).openEvSection,
		Layout: (*Shell).layoutEvSection,
		Dirty:  func(s *Shell) bool { return s.evSectionDraft() != s.newsOf().ev.sect.start },
		Apply:  (*Shell).applyEvSection,
	})
}

// openEvSection reads the settings into the section's controls.
func (s *Shell) openEvSection() {
	sec := &s.newsOf().ev.sect
	var v evSettingsValues
	s.cfg.State.View(func(st *state.State) { v = evValuesOf(st) })
	if !v.hasColor {
		v.breakColor = evBreak
	}
	sec.start = v
	sec.economic = kit.Checkbox{Label: "Economic events", Value: v.economic}
	sec.onlyFuture = kit.Checkbox{Label: "Only future events", Value: v.onlyFuture}
	sec.breaks = kit.Checkbox{Label: "Events breaks", Value: v.breaks}
	sec.news = kit.Checkbox{Label: "Latest news", Value: v.news}
	sec.notify = kit.Checkbox{Label: "News notification", Value: v.notify}
	sec.earnings = kit.Checkbox{Label: "Earnings", Value: v.earnings}
	sec.dividends = kit.Checkbox{Label: "Dividends", Value: v.dividends}
	sec.splits = kit.Checkbox{Label: "Splits", Value: v.splits}
	sec.swatch = kit.Button{Label: "Events breaks' colour"}
	sec.colour, sec.picked = v.breakColor, false
	sec.palette.Close(&s.host)
}

// evSectionDraft is the settings as the section's controls have them.
func (s *Shell) evSectionDraft() evSettingsValues {
	sec := &s.newsOf().ev.sect
	v := sec.start
	v.economic, v.onlyFuture, v.breaks, v.news, v.notify = sec.economic.Value, sec.onlyFuture.Value, sec.breaks.Value, sec.news.Value, sec.notify.Value
	v.earnings, v.dividends, v.splits = sec.earnings.Value, sec.dividends.Value, sec.splits.Value
	if sec.picked {
		v.breakColor, v.hasColor = sec.colour, true
	}
	return v
}

// applyEvSection writes what the section changed into the settings' events, in the dialog's update.
func (s *Shell) applyEvSection(st *state.State) {
	was, now := s.newsOf().ev.sect.start, s.evSectionDraft()
	if st.Settings == nil {
		st.Settings = &state.Settings{}
	}
	if st.Settings.Events == nil {
		st.Settings.Events = &state.EventSettings{}
	}
	e := st.Settings.Events
	for _, f := range []struct {
		was, now bool
		to       **bool
	}{{was.economic, now.economic, &e.Economic}, {was.onlyFuture, now.onlyFuture, &e.OnlyFuture}, {was.breaks, now.breaks, &e.Breaks},
		{was.news, now.news, &e.News}, {was.notify, now.notify, &e.NewsNotify}, {was.earnings, now.earnings, &e.Earnings},
		{was.dividends, now.dividends, &e.Dividends}, {was.splits, now.splits, &e.Splits}} {
		if f.was != f.now {
			v := f.now
			*f.to = &v
		}
	}
	if now.hasColor && (now.breakColor != was.breakColor || !was.hasColor) {
		c := hexOf(now.breakColor)
		e.BreaksColor = &c
	}
}

// layoutEvSection draws the section's rows (23.7): the two rows under Economic events a step in, the breaks'
// colour beside its row.
func (s *Shell) layoutEvSection(gtx layout.Context, _ *chartSettingsDialog) layout.Dimensions {
	sec, th := &s.newsOf().ev.sect, s.th
	all := []*kit.Checkbox{&sec.economic, &sec.onlyFuture, &sec.breaks, &sec.news, &sec.notify, &sec.earnings, &sec.dividends, &sec.splits}
	if gtx.Enabled() {
		for _, c := range all {
			c.Changed(gtx)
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
	sec.onlyFuture.Disabled, sec.breaks.Disabled = !sec.economic.Value, !sec.economic.Value
	p := chartSettingsPane{gtx: gtx, th: th}
	p.heading("EVENTS")
	p.check(&sec.economic)
	// Under it, a checkbox's width and its gap further in.
	in := gtx.Dp(settingsCheckbox) + gtx.Dp(10)
	nested := func(c *kit.Checkbox) int {
		y := p.y
		t := op.Offset(image.Pt(in, 0)).Push(gtx.Ops)
		p.check(c)
		t.Pop()
		return y
	}
	nested(&sec.onlyFuture)
	y := nested(&sec.breaks)
	sec.swatch.Open = sec.palette.IsOpen(&s.host)
	m := op.Record(gtx.Ops)
	d := kit.Swatch(gtx, th, &sec.swatch, sec.colour)
	drawn := m.Stop()
	x := in + th.Measure(gtx, sec.breaks.Label, kit.Roomy).X + gtx.Dp(settingsCheckbox) + gtx.Dp(28)
	at := op.Offset(image.Pt(x, y+(gtx.Dp(settingsRow)-d.Size.Y)/2)).Push(gtx.Ops)
	drawn.Add(gtx.Ops)
	at.Pop()
	for _, c := range all[3:] {
		p.check(c)
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, p.y)}
}
