package shell

import (
	"bytes"
	"encoding/json"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// What the legend's buttons and the Indicators dialog change: the pane's indicators and the volume, each
// in one State.Update.

// sameIndicators is whether a and b compute and show the same: their keys besides the ones the shell
// doesn't read are equal.
func sameIndicators(a, b []state.Indicator) bool {
	return slices.EqualFunc(a, b, func(x, y state.Indicator) bool {
		str := func(p, q *string) bool { return p == nil && q == nil || p != nil && q != nil && *p == *q }
		hid := func(p *bool) bool { return p != nil && *p }
		wait := func(p *bool) bool { return p == nil || *p }
		return str(x.UID, y.UID) && str(x.ID, y.ID) && str(x.TF, y.TF) && wait(x.TFWait) == wait(y.TFWait) && hid(x.Hidden) == hid(y.Hidden) &&
			bytes.Equal(x.Params, y.Params) && bytes.Equal(x.Colors, y.Colors) && sameStyles(x.Styles, y.Styles)
	})
}

// sameStyles is whether a and b give each output the same line width and style.
func sameStyles(a, b *state.Ordered[state.LineStyle]) bool {
	ka, kb := a.Keys(), b.Keys()
	if !slices.Equal(ka, kb) {
		return false
	}
	for _, k := range ka {
		x, _ := a.Get(k)
		y, _ := b.Get(k)
		if !samePtr(x.Width, y.Width) || !samePtr(x.Dash, y.Dash) {
			return false
		}
	}
	return true
}

func samePtr[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// legendEvents does what was clicked in the legend: Hide and Remove change the state, the title opens
// symbol search, the collapse button hides the rows on the price pane, Settings opens the indicator's
// settings (Task 42). The volume's row has the buttons of an indicator's.
func (s *Shell) legendEvents() {
	for _, e := range s.chart.LegendEvents() {
		s.legendEvent(e)
	}
}

// legendEvent does what one click in the legend asks. A button of a compare's row has the compare's symbol:
// Hide shows or hides it, Remove takes it away, Settings opens its dialog; More has no menu yet.
func (s *Shell) legendEvent(e chart.LegendEvent) {
	if e.Compare != "" {
		s.compareEvent(e)
		return
	}
	switch e.Act {
	case chart.ActTitle:
		if s.header.onSymbol != nil {
			s.header.onSymbol()
		}
	case chart.ActCollapse:
		s.setLegendCollapsed(!s.chart.LegendCollapsed)
	case chart.ActSync:
		s.syncEvent()
	case chart.ActHide:
		if e.Study == chart.LegendVolume {
			s.toggleVolume()
		} else {
			s.toggleIndicator(e.Study)
		}
	case chart.ActRemove:
		if e.Study == chart.LegendVolume {
			s.removeVolume()
		} else {
			s.removeIndicator(e.Study)
		}
	case chart.ActSettings:
		if e.Study != chart.LegendVolume && s.openIndicatorSettings != nil {
			s.openIndicatorSettings(e.Study)
		}
	case chart.ActMore:
		if e.Study != chart.LegendVolume {
			s.openIndicatorMore(e.Study)
		}
	}
}

// legendTooltip shows the tooltip of the legend button under the pointer: its name, as TradingView's.
// chartAt is where the chart is in the window.
func (s *Shell) legendTooltip(gtx layout.Context, chartAt image.Point) {
	act, r, ok := s.chart.LegendHover()
	t := &s.studies.tip
	if !ok {
		t.spot = nil
		return
	}
	r = r.Add(chartAt)
	if t.spot == nil || t.act != act || t.r != r {
		*t = legendTip{act: act, r: r, spot: &kit.Spot{}}
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	// A mark's tooltip (legendextras.go) may have a sentence under its name, after a line break.
	tip := s.chart.LegendTip()
	if act == chart.ActExtra {
		tip = s.legendExtraTip(gtx, tip)
	}
	name, desc, _ := strings.Cut(tip, "\n")
	t.spot.Layout(gtx, s.th, r.Size(), true, kit.Tip{Name: name, Desc: desc})
}

// changeIndicators changes the indicators of the pane on screen with fn, in one State.Update. Each entry
// keeps the keys fn doesn't set, also those the shell doesn't know.
func (s *Shell) changeIndicators(fn func(inds []state.Indicator) []state.Indicator) {
	s.change(func(_ *state.State, p *state.Pane) { p.Indicators = fn(p.Indicators) })
}

// addIndicator adds indicator id with its default inputs to the pane on screen, after the others, and says
// so as the browser does: "Added <name>". One with a time input isn't announced: its anchor is asked for
// next, which says where to click (web/js/app.js, the Indicators dialog's click). It returns the new
// entry's uid.
func (s *Shell) addIndicator(id string) (uid string) {
	uid = s.nextUID()
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		u, i := uid, id
		return append(inds, state.Indicator{UID: &u, ID: &i, Params: json.RawMessage(`{}`)})
	})
	if d, ok := s.indicatorDef(id); !ok || !slices.ContainsFunc(d.Inputs, func(in ta.Input) bool { return in.Type == "time" }) {
		s.host.Toast("Added "+s.defName(id), kit.Info)
	}
	return uid
}

// removeIndicator takes the indicator uid off the pane on screen, and only that entry: one built on it
// then says that its source is missing, as in the browser. The drawings in its pane go with it, on every
// symbol, in the same write, and the removal is one undo entry that brings both back (Task D68b's review, P:
// TradingView's label for it wasn't read).
func (s *Shell) removeIndicator(uid string) {
	sym := s.shown.Symbol
	var e *undoEntry
	s.update(func(st *state.State) {
		if s.layoutGone(st) {
			return
		}
		inds := s.paneIndicators(st)
		k := slices.IndexFunc(inds, func(in state.Indicator) bool { return in.UID != nil && *in.UID == uid })
		if k < 0 {
			return
		}
		r := &removedIndicators{Inds: cloneIndicators(inds[k : k+1]), At: []int{k}}
		kept := slices.Delete(cloneIndicators(inds), k, k+1)
		s.editPane(st, s.shown.Pane, func(p *state.Pane) { p.Indicators = kept })
		own, others, scopes := s.paneDrawingsGone(st, []string{uid}, sym)
		e = &undoEntry{Label: "remove indicator", Symbol: sym, Changes: own, Others: others, Indicators: r, Scopes: scopes}
		if len(own) == 0 {
			e.Symbol = "" // the pane's indicators belong to no symbol, as removeAll's
		}
	})
	if e != nil {
		s.pushUndo(*e)
	}
}

// toggleIndicator hides the indicator uid, or shows it when it is hidden. As the browser does, it writes
// hidden false when it shows it again.
func (s *Shell) toggleIndicator(uid string) {
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		for i := range inds {
			if in := &inds[i]; in.UID != nil && *in.UID == uid {
				h := !(in.Hidden != nil && *in.Hidden)
				in.Hidden = &h
			}
		}
		return inds
	})
}

// setIndicator gives the indicator uid new inputs, colours and timeframe, as the browser's settings
// dialog does when it is applied: params and colors are replaced, and tf "" is the chart's, which takes
// the key away. Its other keys stay.
func (s *Shell) setIndicator(uid string, params map[string]any, colors map[string]string, tf string) {
	s.setIndicatorStyled(uid, params, colors, tf, true, nil, false)
}

// waitJSON is the entry's tfWait: left out when the timeframe's bars are waited for, as without one.
func waitJSON(wait bool) *bool {
	if wait {
		return nil
	}
	return &wait
}

// setIndicatorStyled is setIndicator that also says whether bars of tf are waited for until they close, and gives
// the indicator the line styles, when setStyles says so: nil takes them away.
func (s *Shell) setIndicatorStyled(uid string, params map[string]any, colors map[string]string, tf string, wait bool, styles *state.Ordered[state.LineStyle], setStyles bool) {
	p, err := json.Marshal(params)
	if err != nil || params == nil {
		p = json.RawMessage(`{}`)
	}
	c, err := json.Marshal(colors)
	if err != nil || colors == nil {
		c = json.RawMessage(`{}`)
	}
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		for i := range inds {
			if in := &inds[i]; in.UID != nil && *in.UID == uid {
				in.Params, in.Colors, in.TF, in.TFWait = p, c, nil, waitJSON(wait)
				if setStyles {
					in.Styles = state.CloneIndicators([]state.Indicator{{Styles: styles}})[0].Styles
				}
				if tf != "" {
					t := tf
					in.TF = &t
				}
			}
		}
		return inds
	})
}

// toggleVolume hides the volume, keeping its legend row with Show, or shows it again.
func (s *Shell) toggleVolume() {
	show := !s.shown.Volume
	s.setVolume(show, !show)
}

// removeVolume takes the volume and its legend row away. The browser's settings show it again.
func (s *Shell) removeVolume() { s.setVolume(false, false) }

// setVolume writes the browser's settings.volume, the only volume setting the state has. That the row of a
// hidden volume stays with Show is the window's alone (studies.volumeRow): the state reads the same in the
// window and the browser, whatever happened before.
func (s *Shell) setVolume(show, keepRow bool) {
	s.studies.volumeRow = keepRow
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.Volume = &show
	})
}

// setLegendCollapsed hides the legend's rows on the price pane, or shows them, and remembers it in the
// preferences.
func (s *Shell) setLegendCollapsed(on bool) {
	s.chart.LegendCollapsed = on
	s.prefs.change(func(p *Prefs) bool {
		if p.LegendCollapsed == on {
			return false
		}
		p.LegendCollapsed = on
		return true
	})
}
