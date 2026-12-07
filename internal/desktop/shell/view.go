package shell

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The defaults are those today's browser version fills in (web/js/app.js init and ChartPane), because
// both read the same file.
const (
	defaultSymbol = "BINANCE:BTCUSDT"
	defaultTf     = "1D"
	defaultBars   = 3000
	defaultTheme  = "dark"
	minBars       = 200
)

// defaultIndicators is what the browser puts on the chart of a state without panes: EMA 21 and RSI. They
// have no uid: none is written until the user changes them, and whoever writes them first gives them one.
func defaultIndicators() []state.Indicator {
	ema, rsi := "ema", "rsi"
	return []state.Indicator{
		{ID: &ema, Params: json.RawMessage(`{"length":21}`)},
		{ID: &rsi, Params: json.RawMessage(`{}`)},
	}
}

// view is what the shell shows of the state, with the defaults filled in.
type view struct {
	Pane       int // index into state.Panes of the chart on screen
	Symbol, TF string
	Type       chart.Type
	Log        bool
	Indicators []state.Indicator
	Theme      string // "dark" or "light"
	Volume     bool
	Bars       int
	UTC        bool
}

// viewOf is the view of s. It shares nothing with s, so it may be kept after State.View returns.
//
// The chart on screen is panes[active], or panes[0] when active is missing or out of range. 1b shows one
// chart whatever layout says. A type the desktop doesn't know shows candles.
func viewOf(s *state.State) view {
	v := view{
		Symbol: defaultSymbol, TF: defaultTf, Type: chart.Candles,
		Theme: defaultTheme, Volume: true, Bars: defaultBars,
	}
	if s.Panes == nil {
		v.Indicators = defaultIndicators()
	}
	if p := activePane(s); p >= 0 {
		pane := &s.Panes[p]
		v.Pane = p
		if pane.Symbol != nil && *pane.Symbol != "" {
			v.Symbol = *pane.Symbol
		}
		if pane.TF != nil && *pane.TF != "" {
			v.TF = *pane.TF
		}
		if pane.Type != nil {
			v.Type, _ = chart.ParseType(*pane.Type)
		}
		v.Log = pane.Log != nil && *pane.Log
		v.Indicators = cloneIndicators(pane.Indicators)
	}
	if st := s.Settings; st != nil {
		if st.Theme != nil {
			if _, ok := theme.ByName(*st.Theme); ok {
				v.Theme = *st.Theme
			}
		}
		if st.Volume != nil {
			v.Volume = *st.Volume
		}
		if st.Bars != nil {
			v.Bars = min(max(*st.Bars, minBars), series.MaxBars)
		}
		v.UTC = st.UTC != nil && *st.UTC
	}
	return v
}

// activePane is the index of the pane on screen, or -1 when the state has none.
func activePane(s *state.State) int {
	if len(s.Panes) == 0 {
		return -1
	}
	if s.Active != nil && *s.Active >= 0 && *s.Active < len(s.Panes) {
		return *s.Active
	}
	return 0
}

// cloneIndicators is a copy of is that shares nothing with it.
func cloneIndicators(is []state.Indicator) []state.Indicator {
	if is == nil {
		return nil
	}
	ptr := func(p *string) *string {
		if p == nil {
			return nil
		}
		v := *p
		return &v
	}
	out := make([]state.Indicator, len(is))
	for i, in := range is {
		c := state.Indicator{UID: ptr(in.UID), ID: ptr(in.ID), Params: bytes.Clone(in.Params), TF: ptr(in.TF),
			Colors: bytes.Clone(in.Colors)}
		if in.Hidden != nil {
			h := *in.Hidden
			c.Hidden = &h
		}
		if in.Extra != nil {
			c.Extra = maps.Clone(in.Extra)
			for k, raw := range c.Extra {
				c.Extra[k] = bytes.Clone(raw)
			}
		}
		out[i] = c
	}
	return out
}

// update changes the state with fn and shows the change at once. What else is subscribed hears of it
// as of any change.
func (s *Shell) update(fn func(st *state.State)) {
	s.cfg.State.Update(Origin, fn)
	s.sync()
}

// change changes the pane on screen with fn, making panes[0] when the state has none. Only what fn sets is
// written: the defaults the view fills in stay out of the file.
func (s *Shell) change(fn func(st *state.State, p *state.Pane)) {
	s.update(func(st *state.State) {
		p := activePane(st)
		if p < 0 {
			st.Panes, p = []state.Pane{{}}, 0
		}
		fn(st, &st.Panes[p])
	})
}

// setSymbol shows sym on the chart. As the browser does, it also takes sym out of the pane's compare
// symbols.
func (s *Shell) setSymbol(sym string) {
	s.change(func(_ *state.State, p *state.Pane) {
		p.Symbol = &sym
		if p.Compare != nil {
			p.Compare = slices.DeleteFunc(p.Compare, func(c string) bool { return c == sym })
		}
	})
}

// setTf shows the chart on timeframe tf.
func (s *Shell) setTf(tf string) {
	s.change(func(_ *state.State, p *state.Pane) { p.TF = &tf })
}

// setType shows the chart as type t.
func (s *Shell) setType(t chart.Type) {
	id := t.ID()
	s.change(func(_ *state.State, p *state.Pane) { p.Type = &id })
}

// setTheme switches the window to the theme called name, "dark" or "light".
func (s *Shell) setTheme(name string) {
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.Theme = &name
	})
}

// stateChanged is what the shell's subscription to the state does: it marks the view as out of date and
// asks for a frame, which syncs it. It runs on the goroutine that changed the state.
func (s *Shell) stateChanged(state.Change) {
	s.dirty.Store(true)
	s.cfg.Wake()
}

// sync shows what changed in the state since the last sync: a new symbol, timeframe, number of bars or
// time zone loads the chart again, the rest is applied to what is on screen.
func (s *Shell) sync() {
	s.dirty.Store(false)
	var v view
	s.cfg.State.View(func(st *state.State) { v = viewOf(st) })
	old, first := s.shown, !s.synced
	s.shown, s.synced = v, true
	if first || v.Theme != old.Theme {
		s.applyTheme(v.Theme)
	}
	if first || v.Type != old.Type {
		s.chart.SetType(v.Type)
	}
	if first || v.Log != old.Log {
		switch {
		case v.Log:
			s.chart.SetMode(scale.Log)
		case s.chart.Mode() == scale.Log:
			s.chart.SetMode(scale.Normal)
		}
	}
	s.chart.ShowVolume = v.Volume
	if first || v.Symbol != old.Symbol || v.TF != old.TF || v.Bars != old.Bars || v.UTC != old.UTC {
		s.load(v.Symbol, v.TF, v.Bars)
	}
}

// applyTheme gives the kit and the chart the theme called name. The kit's new theme keeps the window's
// host, so what is open stays open, and both keep their text weights.
func (s *Shell) applyTheme(name string) {
	tokens, ok := theme.ByName(name)
	if !ok {
		tokens = theme.Dark
	}
	th := kit.NewTheme(tokens, s.shaper)
	if s.th != nil {
		th.SmallWeight = s.th.SmallWeight
	}
	th.Host = &s.host
	s.th = th
	ct := chart.ThemeFor(tokens)
	ct.SmallWeight = s.chart.Theme.SmallWeight
	s.chart.Theme = ct
}
