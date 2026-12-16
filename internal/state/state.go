// Package state is state.json: the layout, watchlists, drawings, settings and paper accounts that the
// browser and the desktop app both save. It gives Go types to the keys the browser writes and keeps
// every other key and every unexpected value as it found them, so saving through this package never
// loses what another version of TradeCraft put in the file.
package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	// The named layouts and the one last opened, loaded or created. With them the top-level "layout",
	// "panes" and "active" are a mirror of that layout, which a Store derives (DeriveMirror).
	LayoutID           *string                     // "layoutId"
	Layouts            *Ordered[Layout]            // "layouts", by id
	IndicatorTemplates *Ordered[IndicatorTemplate] // "indicatorTemplates", by id
	DrawingTemplates   *Ordered[[]DrawingTemplate] // "drawingTemplates", by tool type
	ChartTemplates     *Ordered[ChartTemplate]     // "chartTemplates", by id
	// Stage 4's. "watchlistFlags": the symbols flagged in each of TradingView's seven colours, by colour id
	// ("red", "orange", "green", "blue", "purple", "cyan", "pink"); "screens": the screener's saved screens,
	// by id. Members are written sorted by name.
	WatchlistFlags map[string][]string        // "watchlistFlags"
	Screens        map[string]json.RawMessage // "screens"
	Extra          map[string]json.RawMessage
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
	// What follows is kept with a layout's panes. Today's browser version keeps it without reading it.
	CompareOpts *Ordered[CompareOpt] // "compareOpts", by symbol; the symbols stay in Compare
	Heights     *PaneHeights         // "heights": each pane's share of the chart
	Look        *Look                // "look": this chart's settings over settings.look
	SyncGroup   *string              // "syncGroup": the chart's symbol and interval sync tag
	Drawings    []Drawing            // "drawings": the drawings of this chart alone
	Extra       map[string]json.RawMessage
}

// Indicator is one indicator on a chart.
type Indicator struct {
	UID, ID *string             // "uid", "id"
	Params  json.RawMessage     // "params"
	TF      *string             // "tf"
	TFWait  *bool               // "tfWait": false shows bars of tf that haven't closed; absent is true
	Hidden  *bool               // "hidden"
	Colors  json.RawMessage     // "colors": output key to #rrggbb
	Styles  *Ordered[LineStyle] // "styles": an output's line width and style, by output key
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
	Autosave                                              *bool                      // "autosave": on when absent
	DrawingsSync                                          *string                    // "drawingsSync": "off", "layout" or "global", the mode of new drawings
	Trading                                               *TradingSettings           // "trading": Settings › Trading
	Alerts                                                *AlertSettings             // "alerts": Settings › Alerts
	Events                                                *EventSettings             // "events": Settings › Events
	ExtendedHours                                         *bool                      // "extendedHours": extended trading hours on intraday charts
	Adjust                                                *bool                      // "adjust": prices adjusted for dividends
	BarStoreGB                                            *float64                   // "barStoreGB": the bar store's size cap in GB; 2 when absent
	FavIndicators                                         []string                   // "favIndicators": the favourite indicators' ids, in the order they were starred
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
	// "symbolLabels": the price scale's labels carry the series' symbol name. Absent is off.
	SymbolLabels *bool
	// "utc", in a pane's look only: this chart's time zone, UTC or local, when it differs from settings.utc.
	UTC   *bool
	Extra map[string]json.RawMessage
}

// Drawing is one drawing on a symbol's price chart: schema v2, whose keys besides those of v1 are all
// optional. A drawing without them is what TradingView draws by default for its tool.
type Drawing struct {
	ID, Type       *string
	Points         []Point
	Text, Color    *string
	RR             *float64 // "rr": a position's reward to risk
	Style          *Style
	Inputs         *Inputs         // "inputs"
	Locked, Hidden *bool           // "locked", "hidden"
	Target         *float64        // "target": a position's target price
	Anchors        json.RawMessage // "anchors": no stage 2 tool reads it
	VisibleOn      json.RawMessage // "visibleOn": stage 7 reads it
	// Pane is "pane": the uid of the indicator whose pane the drawing is in; absent for the price pane (Task
	// D68b). One that isn't a string stays in Extra.
	Pane  *string
	Extra map[string]json.RawMessage
	// Odd is the whole element, as it is in the file, of one that isn't an object: null or 7 in a list from
	// elsewhere. Such a Drawing has nothing else, is neither drawn nor edited, and is written back as Odd in
	// its place, so that one of them doesn't hide the drawings beside it.
	Odd json.RawMessage
}

// Point is a place on the chart: UTC seconds and a price.
type Point struct {
	Time, Price *float64
	Extra       map[string]json.RawMessage
}

// Style is a drawing's settings from the Style and Text tabs of its dialog.
type Style struct {
	Width                  *float64   // "width": 1 to 4
	Dash                   *string    // "dash": solid, dashed, dotted
	Fill                   *string    // "fill": a CSS colour with alpha
	TextColor              *string    // "textColor"
	FontSize               *float64   // "fontSize"
	TextAlign              *string    // "textAlign": "top center"; where a line's, a Rectangle's or a channel's text stands
	Levels                 []FibLevel // "levels"
	TrendLine              *bool      // "trendLine": a Fib retracement's diagonal is drawn; absent is true
	StopColor, TargetColor *string    // "stopColor", "targetColor"
	Extra                  map[string]json.RawMessage
}

// FibLevel is one level of a Fib retracement.
type FibLevel struct {
	Value   *float64 // "value"
	Color   *string  // "color"
	Visible *bool    // "visible"
	Extra   map[string]json.RawMessage
}

// Inputs is a position's Inputs tab.
type Inputs struct {
	AccountSize, LotSize, Risk, Leverage *float64 // "accountSize", "lotSize", "risk", "leverage"
	RiskUnit                             *string  // "riskUnit": "percent" or "money"
	QtyPrecision                         *float64 // "qtyPrecision"
	Extra                                map[string]json.RawMessage
}

func (s *State) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("layout", &s.Layout, stringCodec),
		array("panes", &s.Panes, recordCodec[Pane]()),
		optional("active", &s.Active, intCodec),
		optional("watchlists", &s.Watchlists, orderedCodec(listCodec(stringCodec))),
		optional("activeWatchlist", &s.ActiveWatchlist, stringCodec),
		optional("watchlistShowAll", &s.WatchlistShowAll, boolCodec),
		optional("drawings", &s.Drawings, orderedCodec(listCodec(drawingCodec))),
		optional("settings", &s.Settings, recordCodec[Settings]()),
		raw("paper", &s.Paper),
		raw("replayPaper", &s.ReplayPaper),
		raw("strategies", &s.Strategies),
		optional("layoutId", &s.LayoutID, stringCodec),
		optional("layouts", &s.Layouts, orderedCodec(recordCodec[Layout]())),
		optional("indicatorTemplates", &s.IndicatorTemplates, orderedCodec(recordCodec[IndicatorTemplate]())),
		optional("drawingTemplates", &s.DrawingTemplates, orderedCodec(listCodec(recordCodec[DrawingTemplate]()))),
		optional("chartTemplates", &s.ChartTemplates, orderedCodec(recordCodec[ChartTemplate]())),
		mapping("watchlistFlags", &s.WatchlistFlags, listCodec(stringCodec)),
		mapping("screens", &s.Screens, rawCodec),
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
		optional("compareOpts", &p.CompareOpts, orderedCodec(recordCodec[CompareOpt]())),
		optional("heights", &p.Heights, heightsCodec),
		optional("look", &p.Look, recordCodec[Look]()),
		optional("syncGroup", &p.SyncGroup, stringCodec),
		array("drawings", &p.Drawings, drawingCodec),
	}, &p.Extra
}

func (i *Indicator) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("uid", &i.UID, stringCodec),
		optional("id", &i.ID, stringCodec),
		raw("params", &i.Params),
		optional("tf", &i.TF, stringCodec),
		optional("tfWait", &i.TFWait, boolCodec),
		optional("hidden", &i.Hidden, boolCodec),
		raw("colors", &i.Colors),
		optional("styles", &i.Styles, orderedCodec(recordCodec[LineStyle]())),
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
		optional("autosave", &s.Autosave, boolCodec),
		optional("drawingsSync", &s.DrawingsSync, stringCodec),
		optional("trading", &s.Trading, recordCodec[TradingSettings]()),
		optional("alerts", &s.Alerts, recordCodec[AlertSettings]()),
		optional("events", &s.Events, recordCodec[EventSettings]()),
		optional("extendedHours", &s.ExtendedHours, boolCodec),
		optional("adjust", &s.Adjust, boolCodec),
		optional("barStoreGB", &s.BarStoreGB, floatCodec),
		array("favIndicators", &s.FavIndicators, stringCodec),
	}, &s.Extra
}

func (l *Look) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("grid", &l.Grid, stringCodec),
		optional("marginTop", &l.MarginTop, intCodec),
		optional("marginBottom", &l.MarginBottom, intCodec),
		optional("legendVolume", &l.LegendVolume, boolCodec),
		optional("symbolLabels", &l.SymbolLabels, boolCodec),
		optional("utc", &l.UTC, boolCodec),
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
		optional("inputs", &d.Inputs, recordCodec[Inputs]()),
		optional("locked", &d.Locked, boolCodec),
		optional("hidden", &d.Hidden, boolCodec),
		optional("target", &d.Target, floatCodec),
		raw("anchors", &d.Anchors),
		raw("visibleOn", &d.VisibleOn),
		optional("pane", &d.Pane, stringCodec),
	}, &d.Extra
}

// drawingCodec is recordCodec for a Drawing, which also reads an element that isn't an object: as a Drawing
// that is only its Odd. A list with such an element would else not be a list of drawings at all, and the
// first edit of its symbol would replace it.
var drawingCodec = codec[Drawing]{
	read: func(v json.RawMessage) (Drawing, bool) {
		ms, ok := members(v)
		if !ok {
			return Drawing{Odd: v}, true
		}
		var d Drawing
		readMembers(&d, ms)
		return d, true
	},
	write: func(w *writer, d Drawing) {
		if d.Odd != nil {
			w.raw(d.Odd)
			return
		}
		w.record(&d)
	},
}

func (p *Point) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("time", &p.Time, floatCodec),
		optional("price", &p.Price, floatCodec),
	}, &p.Extra
}

func (s *Style) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("width", &s.Width, floatCodec),
		optional("dash", &s.Dash, stringCodec),
		optional("fill", &s.Fill, stringCodec),
		optional("textColor", &s.TextColor, stringCodec),
		optional("fontSize", &s.FontSize, floatCodec),
		optional("textAlign", &s.TextAlign, stringCodec),
		array("levels", &s.Levels, recordCodec[FibLevel]()),
		optional("trendLine", &s.TrendLine, boolCodec),
		optional("stopColor", &s.StopColor, stringCodec),
		optional("targetColor", &s.TargetColor, stringCodec),
	}, &s.Extra
}

func (l *FibLevel) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("value", &l.Value, floatCodec),
		optional("color", &l.Color, stringCodec),
		optional("visible", &l.Visible, boolCodec),
	}, &l.Extra
}

func (in *Inputs) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("accountSize", &in.AccountSize, floatCodec),
		optional("lotSize", &in.LotSize, floatCodec),
		optional("risk", &in.Risk, floatCodec),
		optional("leverage", &in.Leverage, floatCodec),
		optional("riskUnit", &in.RiskUnit, stringCodec),
		optional("qtyPrecision", &in.QtyPrecision, floatCodec),
	}, &in.Extra
}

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

// Parts is the state's JSON by top-level key, without the keys whose objects are merged member by member
// ("drawings" and "layouts"), and those keys' JSON by member: the drawings' by symbol and the layouts' by id.
// They are what a page compares with what the server has, to send only what it changed. Drawings or layouts
// that aren't an object (null, in a file from elsewhere) are in neither. The only error is a raw value that
// isn't JSON.
func (s *State) Parts() (keys map[string]json.RawMessage, keyed map[string]map[string]json.RawMessage, err error) {
	return s.parts(false)
}

// Settle is Parts for a state that was just edited. s also forgets every value that didn't fit its type
// and that the edit put a fitting one in the place of, as a Store's Update does: the parts don't have it,
// and without this it would be back when its replacement is deleted. On an error s is as it was.
func (s *State) Settle() (keys map[string]json.RawMessage, keyed map[string]map[string]json.RawMessage, err error) {
	return s.parts(true)
}

func (s *State) parts(forget bool) (keys map[string]json.RawMessage, keyed map[string]map[string]json.RawMessage, err error) {
	keys, keyed = map[string]json.RawMessage{}, map[string]map[string]json.RawMessage{}
	var replaced []string // the keys whose value replaces one that didn't fit
	fail := func(key string, w *writer) {
		if w.err != nil && err == nil {
			err = fmt.Errorf("%s: %w", key, w.err)
		}
	}
	eachMember(s, func(key string, replaces bool, write func(*writer)) {
		if slices.Contains(keyedKeys, key) {
			return
		}
		w := &writer{replaced: replaces}
		write(w)
		fail(key, w)
		keys[key] = w.b
		if w.replaced {
			replaced = append(replaced, key)
		}
	})
	lists, layouts := listCodec(drawingCodec), recordCodec[Layout]()
	var symbols, ids []string // the members whose value replaces one that didn't fit
	keyed["drawings"], symbols = memberParts(s.Drawings, lists, func(w *writer) { fail("drawings", w) })
	keyed["layouts"], ids = memberParts(s.Layouts, layouts, func(w *writer) { fail("layouts", w) })
	if err != nil {
		return nil, nil, err
	}
	if forget {
		// Read them again from what was written, which has only the values that fit.
		fields, extra := s.fields()
		for _, k := range replaced {
			setMember(fields, extra, k, bytes.Clone(keys[k]))
		}
		rereadMembers(s.Drawings, lists, symbols, keyed["drawings"])
		rereadMembers(s.Layouts, layouts, ids, keyed["layouts"])
		// Drawings or layouts that weren't an object, under the ones there are now.
		if s.Drawings != nil && isOdd(s.Extra["drawings"]) {
			delete(s.Extra, "drawings")
		}
		if s.Layouts != nil && isOdd(s.Extra["layouts"]) {
			delete(s.Extra, "layouts")
		}
	}
	return keys, keyed, nil
}

// memberParts is the JSON of o's members by name, and the names of those whose value replaces one that
// didn't fit its type. said hears of each member's writer.
func memberParts[V any](o *Ordered[V], elem codec[V], said func(*writer)) (parts map[string]json.RawMessage, replaced []string) {
	parts = map[string]json.RawMessage{}
	if o == nil {
		return parts, nil
	}
	for _, k := range o.keys {
		w := &writer{}
		if v, ok := o.vals[k]; ok {
			elem.write(w, v)
			if w.replaced || isOdd(o.odd[k]) {
				replaced = append(replaced, k)
			}
		} else {
			w.raw(o.odd[k])
		}
		said(w)
		parts[k] = w.b
	}
	return parts, replaced
}

// rereadMembers reads these members of o again from their JSON, without the values that didn't fit.
func rereadMembers[V any](o *Ordered[V], elem codec[V], names []string, texts map[string]json.RawMessage) {
	for _, k := range names {
		o.vals[k], _ = elem.read(bytes.Clone(texts[k]))
		delete(o.odd, k)
	}
}

// Merge sets top-level keys as Store.Patch does. A key replaces the one there, and null is a value like
// any other: the key is null afterwards. A key whose value is nil, which no JSON is, is removed. An object
// under "drawings" replaces the lists of the symbols it has, a symbol that is null is removed, and the
// other symbols stay; an object under "layouts" does the same to the layouts, by id, and a layout that comes
// with the copies it is an edit of, under "layoutsFrom", is merged into the one there (withBases).
// "settingsChanged", "settingsKeysChanged", "panesChanged" and "listsChanged" change members of
// "settings", fields of the charts in "panes" and the watchlists (see keySettingsChanged), and none of them
// is a key of the state afterwards. Merge
// keeps nothing of patch, and derives no mirror (DeriveMirror). On an error s is as it was.
func (s *State) Merge(patch map[string]json.RawMessage) error {
	for k, v := range patch {
		if v != nil && !json.Valid(v) {
			return fmt.Errorf("%s isn't valid JSON", k)
		}
	}
	// What changed in the settings, the charts and the watchlists is put into the ones there are, as the
	// Store puts it into the top-level keys of a state without layouts.
	said := []string{keySettingsChanged, keySettingsKeysChanged, keyPanesChanged, keyListsChanged}
	if slices.ContainsFunc(said, func(k string) bool { _, ok := patch[k]; return ok }) {
		whole := patch
		patch = maps.Clone(patch)
		cur := func(key string) json.RawMessage {
			if v, ok := whole[key]; ok {
				return v
			}
			return encode(s)[key].json
		}
		if c, k := whole[keySettingsChanged], whole[keySettingsKeysChanged]; c != nil || k != nil {
			if now := changeSettings(cur("settings"), c, k); now != nil {
				patch["settings"] = now
			}
		}
		if v, ok := whole[keyPanesChanged]; ok {
			if now := changePanes(cur("panes"), v); now != nil {
				patch["panes"] = now
			}
		}
		if _, lists, ok := objectOf(whole[keyListsChanged]); ok {
			for _, k := range listKeys {
				if c, ok := lists[k]; ok {
					if now := changeLists(cur(k), c); now != nil {
						patch[k] = now
					}
				}
			}
		}
		for _, k := range said {
			delete(patch, k)
		}
	}
	stored := map[string]json.RawMessage{}
	for _, k := range keyedKeys {
		if patch[k] == nil {
			continue
		}
		v, err := s.keyedJSON(k)
		if err != nil {
			return err
		}
		stored[k] = v
	}
	s.merge(func(key string) json.RawMessage { return stored[key] }, patch)
	return nil
}

// keyedJSON is the JSON of "drawings" or "layouts" as s has it, or nil.
func (s *State) keyedJSON(key string) (json.RawMessage, error) {
	w := &writer{}
	switch {
	case key == "drawings" && s.Drawings != nil:
		orderedCodec(listCodec(drawingCodec)).write(w, *s.Drawings)
	case key == "layouts" && s.Layouts != nil:
		orderedCodec(recordCodec[Layout]()).write(w, *s.Layouts)
	default:
		return s.Extra[key], nil
	}
	if w.err != nil {
		return nil, fmt.Errorf("%s: %w", key, w.err)
	}
	return w.b, nil
}

// merge is Merge with valid values. stored is the JSON that s has for "drawings" and for "layouts", which
// the Store has at hand.
func (s *State) merge(stored func(key string) json.RawMessage, patch map[string]json.RawMessage) {
	fields, extra := s.fields()
	for k, v := range patch {
		if k == keyLayoutsFrom {
			continue // not a key of the state: what the patch's layouts are edits of
		}
		if v == nil {
			setMember(fields, extra, k, nil)
			continue
		}
		if from := patch[keyLayoutsFrom]; k == "layouts" && from != nil {
			v = withBases(stored(k), v, from)
			if string(v) == "{}" && stored(k) == nil {
				continue // every edit was of a layout that is gone, and a state without layouts stays without
			}
		}
		if slices.Contains(keyedKeys, k) {
			v = mergeByKey(stored(k), v)
		}
		// Without the spaces it was sent with: a value that is sent again as it is has the same bytes then.
		var own bytes.Buffer
		if json.Compact(&own, v) != nil {
			own.Reset()
			own.Write(v)
		}
		setMember(fields, extra, k, own.Bytes())
	}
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
		Layout:             clonePtr(s.Layout),
		Panes:              cloneSlice(s.Panes, Pane.clone),
		Active:             clonePtr(s.Active),
		Watchlists:         s.Watchlists.Clone(slices.Clone),
		ActiveWatchlist:    clonePtr(s.ActiveWatchlist),
		WatchlistShowAll:   clonePtr(s.WatchlistShowAll),
		Drawings:           cloneDrawings(s.Drawings),
		Settings:           s.Settings.clone(),
		Paper:              bytes.Clone(s.Paper),
		ReplayPaper:        bytes.Clone(s.ReplayPaper),
		Strategies:         bytes.Clone(s.Strategies),
		LayoutID:           clonePtr(s.LayoutID),
		Layouts:            s.Layouts.Clone(Layout.clone),
		IndicatorTemplates: s.IndicatorTemplates.Clone(IndicatorTemplate.clone),
		DrawingTemplates: s.DrawingTemplates.Clone(func(ts []DrawingTemplate) []DrawingTemplate {
			return cloneSlice(ts, DrawingTemplate.clone)
		}),
		ChartTemplates: s.ChartTemplates.Clone(ChartTemplate.clone),
		WatchlistFlags: cloneFlags(s.WatchlistFlags),
		Screens:        cloneExtra(s.Screens),
		Extra:          cloneExtra(s.Extra),
	}
}

func (p Pane) clone() Pane {
	return Pane{Symbol: clonePtr(p.Symbol), TF: clonePtr(p.TF), Type: clonePtr(p.Type),
		Indicators: cloneSlice(p.Indicators, Indicator.clone), Compare: slices.Clone(p.Compare),
		Log: clonePtr(p.Log), Scale: clonePtr(p.Scale), Inverted: clonePtr(p.Inverted),
		CompareOpts: p.CompareOpts.Clone(CompareOpt.clone), Heights: p.Heights.clone(), Look: p.Look.clone(),
		SyncGroup: clonePtr(p.SyncGroup), Drawings: cloneSlice(p.Drawings, Drawing.clone), Extra: cloneExtra(p.Extra)}
}

func (i Indicator) clone() Indicator {
	return Indicator{UID: clonePtr(i.UID), ID: clonePtr(i.ID), Params: bytes.Clone(i.Params), TF: clonePtr(i.TF),
		TFWait: clonePtr(i.TFWait), Hidden: clonePtr(i.Hidden), Colors: bytes.Clone(i.Colors), Styles: i.Styles.Clone(LineStyle.clone),
		Extra: cloneExtra(i.Extra)}
}

func (s *Settings) clone() *Settings {
	if s == nil {
		return nil
	}
	return &Settings{Theme: clonePtr(s.Theme), Volume: clonePtr(s.Volume), Bars: clonePtr(s.Bars), UTC: clonePtr(s.UTC),
		StayInDrawMode: clonePtr(s.StayInDrawMode), SyncCrosshair: clonePtr(s.SyncCrosshair),
		SyncSymbol: clonePtr(s.SyncSymbol), SyncReplay: clonePtr(s.SyncReplay), Look: s.Look.clone(),
		Autosave: clonePtr(s.Autosave), DrawingsSync: clonePtr(s.DrawingsSync), Trading: s.Trading.clone(),
		Alerts: s.Alerts.clone(), Events: s.Events.clone(), ExtendedHours: clonePtr(s.ExtendedHours),
		Adjust: clonePtr(s.Adjust), BarStoreGB: clonePtr(s.BarStoreGB), FavIndicators: slices.Clone(s.FavIndicators), Extra: cloneExtra(s.Extra)}
}

func (l *Look) clone() *Look {
	if l == nil {
		return nil
	}
	return &Look{Grid: clonePtr(l.Grid), MarginTop: clonePtr(l.MarginTop), MarginBottom: clonePtr(l.MarginBottom),
		LegendVolume: clonePtr(l.LegendVolume), SymbolLabels: clonePtr(l.SymbolLabels), UTC: clonePtr(l.UTC),
		Extra: cloneExtra(l.Extra)}
}

func (d Drawing) clone() Drawing {
	return Drawing{ID: clonePtr(d.ID), Type: clonePtr(d.Type), Points: cloneSlice(d.Points, Point.clone),
		Text: clonePtr(d.Text), Color: clonePtr(d.Color), RR: clonePtr(d.RR), Style: d.Style.clone(),
		Inputs: d.Inputs.clone(), Locked: clonePtr(d.Locked), Hidden: clonePtr(d.Hidden), Target: clonePtr(d.Target),
		Anchors: bytes.Clone(d.Anchors), VisibleOn: bytes.Clone(d.VisibleOn), Pane: clonePtr(d.Pane),
		Extra: cloneExtra(d.Extra), Odd: bytes.Clone(d.Odd)}
}

func (s *Style) clone() *Style {
	if s == nil {
		return nil
	}
	return &Style{Width: clonePtr(s.Width), Dash: clonePtr(s.Dash), Fill: clonePtr(s.Fill),
		TextColor: clonePtr(s.TextColor), FontSize: clonePtr(s.FontSize), TextAlign: clonePtr(s.TextAlign),
		Levels: cloneSlice(s.Levels, FibLevel.clone), TrendLine: clonePtr(s.TrendLine), StopColor: clonePtr(s.StopColor),
		TargetColor: clonePtr(s.TargetColor), Extra: cloneExtra(s.Extra)}
}

func (l FibLevel) clone() FibLevel {
	return FibLevel{Value: clonePtr(l.Value), Color: clonePtr(l.Color), Visible: clonePtr(l.Visible),
		Extra: cloneExtra(l.Extra)}
}

func (in *Inputs) clone() *Inputs {
	if in == nil {
		return nil
	}
	return &Inputs{AccountSize: clonePtr(in.AccountSize), LotSize: clonePtr(in.LotSize), Risk: clonePtr(in.Risk),
		Leverage: clonePtr(in.Leverage), RiskUnit: clonePtr(in.RiskUnit), QtyPrecision: clonePtr(in.QtyPrecision),
		Extra: cloneExtra(in.Extra)}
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
