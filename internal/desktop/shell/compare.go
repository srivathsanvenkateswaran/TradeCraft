package shell

import (
	"fmt"
	"image/color"
	"slices"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/state"
)

// Compare is TradingView's: a symbol drawn on the chart on Same % scale, on a price scale of its own or in a
// pane of its own. The symbols stay in the pane's compare, in the order added, as the browser keeps them;
// what differs from the defaults is in compareOpts (state's decision 11). Adding, removing, hiding or
// restyling one is one State.Update.

// compareColors is TradingView's loop for compares (measured, section 31.5): the n-th compare a chart gets,
// counting those it already has, takes compareColors[n%15].
var compareColors = [15]string{"#3179f5", "#00c853", "#ff9800", "#26c6da", "#c51162", "#fbc02d", "#2bd9bc",
	"#ff4081", "#82b1ff", "#aa00ff", "#ff3333", "#089981", "#ea80fc", "#7c4dff", "#ef6c00"}

// compareColor is the colour of the compare in place n of the pane's compare list.
func compareColor(n int) string { return compareColors[n%len(compareColors)] }

// hexOf is c as "#rrggbb", or "#rrggbbaa" when it isn't opaque.
func hexOf(c color.NRGBA) string {
	if c.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// scaleName is the name compareOpts gives a scale.
func scaleName(sc chart.CompareScale) string {
	switch sc {
	case chart.ComparePrice:
		return "price"
	case chart.ComparePane:
		return "pane"
	}
	return "percent"
}

// scaleOf is the scale a compareOpts name stands for; anything else is Same % scale.
func scaleOf(name string) chart.CompareScale {
	switch name {
	case "price":
		return chart.ComparePrice
	case "pane":
		return chart.ComparePane
	}
	return chart.ComparePercent
}

// addCompare adds sym to sl's chart on scale sc, with the next colour of the loop. The chart's own symbol
// and one that is compared already are no change. The first compare a surface makes also turns the price
// scale's symbol labels on, in the same update (measured, section 31.5), once: the preference remembers it.
func (s *Shell) addCompare(sl *slot, sym string, sc chart.CompareScale) {
	if sym == "" {
		return
	}
	s.within(sl, func() {
		if sym == s.shown.Symbol || slices.Contains(s.shown.Compares, sym) {
			return
		}
		first := false
		s.prefs.view(func(p *Prefs) { first = !p.Charts.CompareLabels })
		s.change(func(st *state.State, p *state.Pane) {
			if slices.Contains(p.Compare, sym) {
				return
			}
			col := compareColor(len(p.Compare))
			opt := state.CompareOpt{Color: &col}
			if sc != chart.ComparePercent {
				name := scaleName(sc)
				opt.Scale = &name
			}
			p.Compare = append(p.Compare, sym)
			if p.CompareOpts == nil {
				p.CompareOpts = state.NewOrdered[state.CompareOpt]()
			}
			p.CompareOpts.Set(sym, opt)
			if first {
				if st.Settings == nil {
					st.Settings = &state.Settings{}
				}
				if st.Settings.Look == nil {
					st.Settings.Look = &state.Look{}
				}
				on := true
				st.Settings.Look.SymbolLabels = &on
			}
		})
		if !slices.Contains(s.shown.Compares, sym) {
			return // the change wasn't written: the layout isn't the window's any more
		}
		if first {
			s.prefs.change(func(p *Prefs) bool { p.Charts.CompareLabels = true; return true })
		}
		s.noteRecentCompare(sym)
	})
}

// pruneCompareOpts drops the options of symbols that aren't in the pane's compare, which a browser's removal
// leaves behind, so that adding one again later doesn't bring back what it had (a hidden compare, a colour).
func pruneCompareOpts(p *state.Pane) {
	if p.CompareOpts == nil {
		return
	}
	for _, k := range p.CompareOpts.Keys() {
		if !slices.Contains(p.Compare, k) {
			p.CompareOpts.Delete(k)
		}
	}
	if p.CompareOpts.Len() == 0 {
		p.CompareOpts = nil // no empty object in the file
	}
}

// removeCompare takes sym out of sl's chart's compares and their options.
func (s *Shell) removeCompare(sl *slot, sym string) {
	s.within(sl, func() {
		if !slices.Contains(s.shown.Compares, sym) {
			return
		}
		s.change(func(_ *state.State, p *state.Pane) {
			p.Compare = slices.DeleteFunc(p.Compare, func(c string) bool { return c == sym })
			if p.CompareOpts != nil {
				p.CompareOpts.Delete(sym)
			}
		})
	})
}

// setCompareOpt changes the options of the compare sym of sl's chart with fn, in one update. A compare the
// browser added has none yet: its colour is the loop's by its place, written with the change so that it
// keeps it when another goes.
func (s *Shell) setCompareOpt(sl *slot, sym string, fn func(o *state.CompareOpt)) {
	s.within(sl, func() {
		if !slices.Contains(s.shown.Compares, sym) {
			return
		}
		s.change(func(_ *state.State, p *state.Pane) {
			i := slices.Index(p.Compare, sym)
			if i < 0 {
				return
			}
			if p.CompareOpts == nil {
				p.CompareOpts = state.NewOrdered[state.CompareOpt]()
			}
			o, ok := p.CompareOpts.Get(sym)
			if !ok || o.Color == nil {
				col := compareColor(i)
				o.Color = &col
			}
			fn(&o)
			p.CompareOpts.Set(sym, o)
		})
	})
}

// compareEvent does what a click on a button of a compare's legend row asks: Hide hides the compare, or shows
// it again, Remove takes it away, Settings opens its dialog. More opens the menu of the rows files registered
// for it (alertentries.go), and nothing while there are none (P: TradingView's wasn't opened).
func (s *Shell) compareEvent(e chart.LegendEvent) {
	switch e.Act {
	case chart.ActHide:
		s.setCompareOpt(s.slot, e.Compare, func(o *state.CompareOpt) {
			hidden := o.Hidden == nil || !*o.Hidden
			o.Hidden = &hidden
			if !hidden {
				o.Hidden = nil // shown is the default
			}
		})
	case chart.ActRemove:
		s.removeCompare(s.slot, e.Compare)
	case chart.ActSettings:
		s.openCompareSettings(e.Compare)
	case chart.ActMore:
		s.openCompareMore(e.Compare)
	}
}

// compareRecent is how many compares the dialog remembers for its empty field.
const compareRecent = 6

// noteRecentCompare remembers sym as the compare added last.
func (s *Shell) noteRecentCompare(sym string) {
	s.recentCompares = slices.DeleteFunc(s.recentCompares, func(r string) bool { return r == sym })
	s.recentCompares = append([]string{sym}, s.recentCompares...)
	if len(s.recentCompares) > compareRecent {
		s.recentCompares = s.recentCompares[:compareRecent]
	}
}
