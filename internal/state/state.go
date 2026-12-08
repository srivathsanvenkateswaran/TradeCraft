// Package state is state.json: the layout, watchlists, drawings, settings and paper accounts that the
// browser and the desktop app both save. It gives Go types to the keys the browser writes and keeps
// every other key and every unexpected value as it found them, so saving through this package never
// loses what another version of TradeCraft put in the file.
package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
)

// State is state.json. A nil pointer, slice or raw value means the key is absent and stays absent.
//
// At every level Extra holds the keys that have no field, and also a key that has one when the file's
// value doesn't fit it ("bars": 3000.5, "layout": null). The field is nil then. Once the field is set,
// it is written instead of the value in Extra, and a Store first keeps a copy of the old state.
type State struct {
	Layout           *string             // "layout"
	Panes            []Pane              // "panes"
	Active           *int                // "active"
	Watchlists       *Ordered[[]string]  // "watchlists", lists in the file's order
	ActiveWatchlist  *string             // "activeWatchlist"
	WatchlistShowAll *bool               // "watchlistShowAll"
	Drawings         *Ordered[[]Drawing] // "drawings", by symbol
	Settings         *Settings           // "settings"
	Paper            json.RawMessage     // "paper": an account or null
	ReplayPaper      json.RawMessage     // "replayPaper"
	Strategies       json.RawMessage     // "strategies"
	Extra            map[string]json.RawMessage
}

// Pane is one chart of the layout.
type Pane struct {
	Symbol, TF, Type *string // "symbol", "tf", "type"
	Indicators       []Indicator
	Compare          []string
	Log              *bool
	// "scale" and "inverted" are the desktop's: what the price scale measures besides prices, "percent",
	// and whether it is upside down. Today's browser version keeps them without reading them.
	Scale    *string
	Inverted *bool
	Extra    map[string]json.RawMessage
}

// Indicator is one indicator on a chart.
type Indicator struct {
	UID, ID *string         // "uid", "id"
	Params  json.RawMessage // "params"
	TF      *string         // "tf"
	Hidden  *bool           // "hidden"
	Colors  json.RawMessage // "colors": output key to #rrggbb
	Extra   map[string]json.RawMessage
}

// Settings is the part of the settings that the desktop app reads.
type Settings struct {
	Theme                                                 *string
	Volume                                                *bool
	Bars                                                  *int
	UTC                                                   *bool // "utc"
	StayInDrawMode, SyncCrosshair, SyncSymbol, SyncReplay *bool
	Look                                                  *Look                      // "look"
	Extra                                                 map[string]json.RawMessage // csv and anything newer
}

// Look is the part of the chart look that the desktop app reads. The candle colours, the background, the
// borders, the wicks and the last-price line are the browser's so far, and stay in Extra.
type Look struct {
	Grid *string // "grid": both, vert, horz or none
	// "marginTop" and "marginBottom": how much of a pane's height stays free above and under the prices,
	// in percent.
	MarginTop, MarginBottom *int
	// "legendVolume": the legend's line of prices ends with the bar's volume, as with TradingView's
	// Settings › Status line › Volume.
	LegendVolume *bool
	Extra        map[string]json.RawMessage
}

// Drawing is one drawing on a symbol's price chart.
type Drawing struct {
	ID, Type    *string
	Points      []Point
	Text, Color *string
	RR          *float64 // "rr": a position's reward to risk
	Style       *Style
	Extra       map[string]json.RawMessage
}

// Point is a place on the chart: UTC seconds and a price.
type Point struct {
	Time, Price *float64
	Extra       map[string]json.RawMessage
}

// Style has no typed keys until stage 2 writes them.
type Style struct{ Extra map[string]json.RawMessage }

func (s *State) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("layout", &s.Layout, stringCodec),
		array("panes", &s.Panes, recordCodec[Pane]()),
		optional("active", &s.Active, intCodec),
		optional("watchlists", &s.Watchlists, orderedCodec(listCodec(stringCodec))),
		optional("activeWatchlist", &s.ActiveWatchlist, stringCodec),
		optional("watchlistShowAll", &s.WatchlistShowAll, boolCodec),
		optional("drawings", &s.Drawings, orderedCodec(listCodec(recordCodec[Drawing]()))),
		optional("settings", &s.Settings, recordCodec[Settings]()),
		raw("paper", &s.Paper),
		raw("replayPaper", &s.ReplayPaper),
		raw("strategies", &s.Strategies),
	}, &s.Extra
}

func (p *Pane) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("symbol", &p.Symbol, stringCodec),
		optional("tf", &p.TF, stringCodec),
		optional("type", &p.Type, stringCodec),
		array("indicators", &p.Indicators, recordCodec[Indicator]()),
		array("compare", &p.Compare, stringCodec),
		optional("log", &p.Log, boolCodec),
		optional("scale", &p.Scale, stringCodec),
		optional("inverted", &p.Inverted, boolCodec),
	}, &p.Extra
}

func (i *Indicator) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("uid", &i.UID, stringCodec),
		optional("id", &i.ID, stringCodec),
		raw("params", &i.Params),
		optional("tf", &i.TF, stringCodec),
		optional("hidden", &i.Hidden, boolCodec),
		raw("colors", &i.Colors),
	}, &i.Extra
}

func (s *Settings) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("theme", &s.Theme, stringCodec),
		optional("volume", &s.Volume, boolCodec),
		optional("bars", &s.Bars, intCodec),
		optional("utc", &s.UTC, boolCodec),
		optional("stayInDrawMode", &s.StayInDrawMode, boolCodec),
		optional("syncCrosshair", &s.SyncCrosshair, boolCodec),
		optional("syncSymbol", &s.SyncSymbol, boolCodec),
		optional("syncReplay", &s.SyncReplay, boolCodec),
		optional("look", &s.Look, recordCodec[Look]()),
	}, &s.Extra
}

func (l *Look) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("grid", &l.Grid, stringCodec),
		optional("marginTop", &l.MarginTop, intCodec),
		optional("marginBottom", &l.MarginBottom, intCodec),
		optional("legendVolume", &l.LegendVolume, boolCodec),
	}, &l.Extra
}

func (d *Drawing) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("id", &d.ID, stringCodec),
		optional("type", &d.Type, stringCodec),
		array("points", &d.Points, recordCodec[Point]()),
		optional("text", &d.Text, stringCodec),
		optional("color", &d.Color, stringCodec),
		optional("rr", &d.RR, floatCodec),
		optional("style", &d.Style, recordCodec[Style]()),
	}, &d.Extra
}

func (p *Point) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("time", &p.Time, floatCodec),
		optional("price", &p.Price, floatCodec),
	}, &p.Extra
}

func (s *Style) fields() ([]field, *map[string]json.RawMessage) { return nil, &s.Extra }

// Parse reads a state.json. Empty or blank input is {}. The only error is that b isn't a JSON object:
// whatever the object holds, the state has it and Marshal writes it back.
func Parse(b []byte) (*State, error) {
	s := &State{}
	b = bytes.TrimPrefix(b, []byte("\ufeff")) // a byte order mark, which some editors add
	if len(bytes.TrimSpace(b)) == 0 {
		return s, nil
	}
	if !json.Valid(b) {
		return nil, errors.New("the state isn't valid JSON")
	}
	ms, ok := members(b)
	if !ok {
		return nil, errors.New("the state isn't a JSON object")
	}
	readMembers(s, ms)
	return s, nil
}

// Marshal writes the state with a two-space indent and <, > and & unescaped, as the Node app wrote its
// files. The only error is a raw value that isn't JSON.
func (s *State) Marshal() ([]byte, error) {
	w := &writer{}
	w.record(s)
	if w.err != nil {
		return nil, w.err
	}
	return indent(w.b)
}

func indent(b []byte) ([]byte, error) {
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Clone is a copy that shares nothing with s.
func (s *State) Clone() *State {
	if s == nil {
		return nil
	}
	return &State{
		Layout:           clonePtr(s.Layout),
		Panes:            cloneSlice(s.Panes, Pane.clone),
		Active:           clonePtr(s.Active),
		Watchlists:       s.Watchlists.Clone(slices.Clone),
		ActiveWatchlist:  clonePtr(s.ActiveWatchlist),
		WatchlistShowAll: clonePtr(s.WatchlistShowAll),
		Drawings:         s.Drawings.Clone(func(ds []Drawing) []Drawing { return cloneSlice(ds, Drawing.clone) }),
		Settings:         s.Settings.clone(),
		Paper:            bytes.Clone(s.Paper),
		ReplayPaper:      bytes.Clone(s.ReplayPaper),
		Strategies:       bytes.Clone(s.Strategies),
		Extra:            cloneExtra(s.Extra),
	}
}

func (p Pane) clone() Pane {
	return Pane{Symbol: clonePtr(p.Symbol), TF: clonePtr(p.TF), Type: clonePtr(p.Type),
		Indicators: cloneSlice(p.Indicators, Indicator.clone), Compare: slices.Clone(p.Compare),
		Log: clonePtr(p.Log), Scale: clonePtr(p.Scale), Inverted: clonePtr(p.Inverted), Extra: cloneExtra(p.Extra)}
}

func (i Indicator) clone() Indicator {
	return Indicator{UID: clonePtr(i.UID), ID: clonePtr(i.ID), Params: bytes.Clone(i.Params), TF: clonePtr(i.TF),
		Hidden: clonePtr(i.Hidden), Colors: bytes.Clone(i.Colors), Extra: cloneExtra(i.Extra)}
}

func (s *Settings) clone() *Settings {
	if s == nil {
		return nil
	}
	return &Settings{Theme: clonePtr(s.Theme), Volume: clonePtr(s.Volume), Bars: clonePtr(s.Bars), UTC: clonePtr(s.UTC),
		StayInDrawMode: clonePtr(s.StayInDrawMode), SyncCrosshair: clonePtr(s.SyncCrosshair),
		SyncSymbol: clonePtr(s.SyncSymbol), SyncReplay: clonePtr(s.SyncReplay), Look: s.Look.clone(),
		Extra: cloneExtra(s.Extra)}
}

func (l *Look) clone() *Look {
	if l == nil {
		return nil
	}
	return &Look{Grid: clonePtr(l.Grid), MarginTop: clonePtr(l.MarginTop), MarginBottom: clonePtr(l.MarginBottom),
		LegendVolume: clonePtr(l.LegendVolume),
		Extra:        cloneExtra(l.Extra)}
}

func (d Drawing) clone() Drawing {
	c := Drawing{ID: clonePtr(d.ID), Type: clonePtr(d.Type), Points: cloneSlice(d.Points, Point.clone),
		Text: clonePtr(d.Text), Color: clonePtr(d.Color), RR: clonePtr(d.RR), Extra: cloneExtra(d.Extra)}
	if d.Style != nil {
		c.Style = &Style{Extra: cloneExtra(d.Style.Extra)}
	}
	return c
}

func (p Point) clone() Point {
	return Point{Time: clonePtr(p.Time), Price: clonePtr(p.Price), Extra: cloneExtra(p.Extra)}
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneSlice[T any](s []T, clone func(T) T) []T {
	if s == nil {
		return nil
	}
	out := make([]T, len(s))
	for i, v := range s {
		out[i] = clone(v)
	}
	return out
}

func cloneExtra(m map[string]json.RawMessage) map[string]json.RawMessage {
	if m == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(m))
	for k, v := range m {
		out[k] = bytes.Clone(v)
	}
	return out
}
