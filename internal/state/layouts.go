package state

import "encoding/json"

// Layout is a chart layout: its saved copy, and its working copy in Draft while autosave is off and the
// two differ. state.json keeps the layouts by id, and they are the only source of their charts: the
// top-level "layout", "panes" and "active" are a mirror of the open layout that a Store derives for today's
// browser version (DeriveMirror).
type Layout struct {
	Name     *string             // "name"
	Grid     *string             // "layout": TradingView's grid id. The top-level key keeps the browser's (BrowserGrid)
	Panes    []Pane              // "panes"
	Active   *int                // "active"
	Sync     *Sync               // "sync"
	Splits   []float64           // "splits": the grid's weights, depth first
	Drawings *Ordered[[]Drawing] // "drawings": the drawings synced in this layout, by symbol
	Replay   *ReplayState        // "replay"
	Draft    *Layout             // "draft": its Grid, Panes, Active, Sync, Splits and Drawings are the working copy
	Updated  *float64            // "updated": ms since 1970 of the last write of the saved copy
	Opened   *float64            // "opened": ms since 1970 of the last time it was opened
	Extra    map[string]json.RawMessage
}

// Sync is what a layout's charts share. An absent Crosshair is on, and the others are off when absent.
type Sync struct {
	Symbol, Interval, Crosshair, Time, DateRange *bool // "symbol", "interval", "crosshair", "time", "dateRange"
	Extra                                        map[string]json.RawMessage
}

// ReplayState is a layout's replay as it was left.
type ReplayState struct {
	At      *float64 // "at": the moment, UTC seconds
	Step    *string  // "step": the chosen update interval, absent for Auto
	Mode    *string  // "mode": "one" or "all"
	Chart   *int     // "chart": the pane that replays alone in "one" mode, and the one the replay was started on in "all"
	Playing *bool    // "playing": it comes back paused all the same
	Extra   map[string]json.RawMessage
}

// PaneHeights is a chart's pane heights by the uid of the indicator that owns each pane, so that a height
// stays with its indicator when another is added, removed or hidden. The app writes the object form only.
type PaneHeights struct {
	ByOwner *Ordered[float64] // the object form: the price pane under "", each indicator pane under its uid
	List    []float64         // a positional list (the price pane's first), read and kept as found
}

// CompareOpt is how one compare symbol of a pane is shown. The symbols themselves stay in Pane.Compare.
type CompareOpt struct {
	Scale  *string // "scale": "percent", "price" or "pane"
	Color  *string // "color"
	Width  *int    // "width"
	Hidden *bool   // "hidden"
	Extra  map[string]json.RawMessage
}

// LineStyle is the width and style of one output of an indicator.
type LineStyle struct {
	Width *int    // "width", 1 to 4
	Dash  *string // "dash": "solid", "dashed" or "dotted", as a drawing's style.dash
	Extra map[string]json.RawMessage
}

func (l *Layout) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("name", &l.Name, stringCodec),
		optional("layout", &l.Grid, stringCodec),
		array("panes", &l.Panes, recordCodec[Pane]()),
		optional("active", &l.Active, intCodec),
		optional("sync", &l.Sync, recordCodec[Sync]()),
		array("splits", &l.Splits, floatCodec),
		optional("drawings", &l.Drawings, orderedCodec(listCodec(drawingCodec))),
		optional("replay", &l.Replay, recordCodec[ReplayState]()),
		optional("draft", &l.Draft, recordCodec[Layout]()),
		optional("updated", &l.Updated, floatCodec),
		optional("opened", &l.Opened, floatCodec),
	}, &l.Extra
}

func (s *Sync) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("symbol", &s.Symbol, boolCodec),
		optional("interval", &s.Interval, boolCodec),
		optional("crosshair", &s.Crosshair, boolCodec),
		optional("time", &s.Time, boolCodec),
		optional("dateRange", &s.DateRange, boolCodec),
	}, &s.Extra
}

func (r *ReplayState) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("at", &r.At, floatCodec),
		optional("step", &r.Step, stringCodec),
		optional("mode", &r.Mode, stringCodec),
		optional("chart", &r.Chart, intCodec),
		optional("playing", &r.Playing, boolCodec),
	}, &r.Extra
}

func (c *CompareOpt) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("scale", &c.Scale, stringCodec),
		optional("color", &c.Color, stringCodec),
		optional("width", &c.Width, intCodec),
		optional("hidden", &c.Hidden, boolCodec),
	}, &c.Extra
}

func (l *LineStyle) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("width", &l.Width, intCodec),
		optional("dash", &l.Dash, stringCodec),
	}, &l.Extra
}

// heightsCodec reads an object of numbers into ByOwner and a list of numbers into List. Anything else, an
// object with a height that isn't a number among them, isn't heights and stays as it is.
var heightsCodec = codec[PaneHeights]{
	read: func(v json.RawMessage) (PaneHeights, bool) {
		if list, ok := listCodec(floatCodec).read(v); ok {
			return PaneHeights{List: list}, true
		}
		o, ok := orderedCodec(floatCodec).read(v)
		if !ok || len(o.odd) > 0 {
			return PaneHeights{}, false
		}
		return PaneHeights{ByOwner: &o}, true
	},
	write: func(w *writer, h PaneHeights) {
		switch {
		case h.ByOwner != nil:
			orderedCodec(floatCodec).write(w, *h.ByOwner)
		case h.List != nil:
			listCodec(floatCodec).write(w, h.List)
		default:
			w.b = append(w.b, "{}"...)
		}
	},
}

// Working is the layout's working copy: its draft when it has one, else the layout itself.
func (l *Layout) Working() *Layout {
	if l.Draft != nil {
		return l.Draft
	}
	return l
}

// StartDraft gives a layout that has none a draft: a copy of the fields that make its working copy.
func (l *Layout) StartDraft() {
	if l.Draft != nil {
		return
	}
	c := l.clone()
	l.Draft = &Layout{Grid: c.Grid, Panes: c.Panes, Active: c.Active, Sync: c.Sync, Splits: c.Splits, Drawings: c.Drawings}
}

// SaveDraft makes the draft the saved copy: its working fields replace the layout's, with every key of the
// draft that has no field, and the draft is gone. A layout without a draft stays as it is.
func (l *Layout) SaveDraft() {
	d := l.Draft
	if d == nil {
		return
	}
	l.Grid, l.Panes, l.Active, l.Sync, l.Splits, l.Drawings = d.Grid, d.Panes, d.Active, d.Sync, d.Splits, d.Drawings
	for k, v := range d.Extra {
		if l.Extra == nil {
			l.Extra = map[string]json.RawMessage{}
		}
		l.Extra[k] = v
	}
	l.Draft = nil
}

func (l Layout) clone() Layout {
	c := Layout{Name: clonePtr(l.Name), Grid: clonePtr(l.Grid), Panes: cloneSlice(l.Panes, Pane.clone),
		Active: clonePtr(l.Active), Sync: l.Sync.clone(), Splits: cloneFloats(l.Splits),
		Drawings: cloneDrawings(l.Drawings), Replay: l.Replay.clone(), Updated: clonePtr(l.Updated),
		Opened: clonePtr(l.Opened), Extra: cloneExtra(l.Extra)}
	if l.Draft != nil {
		d := l.Draft.clone()
		c.Draft = &d
	}
	return c
}

// CloneLayout is a copy of l that shares nothing with it.
func CloneLayout(l Layout) Layout { return l.clone() }

// ClonePane is a copy of p that shares nothing with it.
func ClonePane(p Pane) Pane { return p.clone() }

func (s *Sync) clone() *Sync {
	if s == nil {
		return nil
	}
	return &Sync{Symbol: clonePtr(s.Symbol), Interval: clonePtr(s.Interval), Crosshair: clonePtr(s.Crosshair),
		Time: clonePtr(s.Time), DateRange: clonePtr(s.DateRange), Extra: cloneExtra(s.Extra)}
}

func (r *ReplayState) clone() *ReplayState {
	if r == nil {
		return nil
	}
	return &ReplayState{At: clonePtr(r.At), Step: clonePtr(r.Step), Mode: clonePtr(r.Mode), Chart: clonePtr(r.Chart),
		Playing: clonePtr(r.Playing), Extra: cloneExtra(r.Extra)}
}

func (h *PaneHeights) clone() *PaneHeights {
	if h == nil {
		return nil
	}
	return &PaneHeights{ByOwner: h.ByOwner.Clone(func(v float64) float64 { return v }), List: cloneFloats(h.List)}
}

func (c CompareOpt) clone() CompareOpt {
	return CompareOpt{Scale: clonePtr(c.Scale), Color: clonePtr(c.Color), Width: clonePtr(c.Width),
		Hidden: clonePtr(c.Hidden), Extra: cloneExtra(c.Extra)}
}

func (l LineStyle) clone() LineStyle {
	return LineStyle{Width: clonePtr(l.Width), Dash: clonePtr(l.Dash), Extra: cloneExtra(l.Extra)}
}

func cloneDrawings(o *Ordered[[]Drawing]) *Ordered[[]Drawing] {
	return o.Clone(func(ds []Drawing) []Drawing { return cloneSlice(ds, Drawing.clone) })
}

// cloneFloats keeps an empty list apart from none.
func cloneFloats(s []float64) []float64 {
	if s == nil {
		return nil
	}
	return append([]float64{}, s...)
}
