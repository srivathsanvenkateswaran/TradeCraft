package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"tradecraft/internal/paper"
)

// TradingSettings is "settings.trading": Settings › Trading, in the order of its rows (measurements 23.7).
type TradingSettings struct {
	BuySell, OneClick *bool   // "buySell": Buy/sell buttons; "oneClick": One-click trading
	ExecSound         *string // "execSound": Execution sound, a name from sounds.Names
	// "onlyRejections": Show only rejection notifications; "positions": Positions and orders; "reverse":
	// Reverse position button.
	OnlyRejections, Positions, Reverse *bool
	Controls                           *string // "controls": Trading controls, when they show
	Project, PnL                       *bool   // "project": Project order for market orders; "pnl": Profit and loss value
	PnLPositions, PnLBrackets          *string // "pnlPositions", "pnlBrackets": what the P&L of positions and brackets is in
	// "marks": Execution marks; "markLabels": Execution labels; "extended": Extended price lines across the
	// entire chart width.
	Marks, MarkLabels, Extended *bool
	Align                       *string // "align": Order and position alignment
	InSnapshots                 *bool   // "inSnapshots": Orders, executions, and positions in chart snapshots
	Extra                       map[string]json.RawMessage
}

// AlertSettings is "settings.alerts": Settings › Alerts.
type AlertSettings struct {
	Lines      *bool    // "lines": Alert lines
	LineColor  *string  // "lineColor": their colour
	OnlyActive *bool    // "onlyActive": Only active alerts
	Volume     *float64 // "volume": the alert sounds' volume, 0 to 100
	HideToasts *bool    // "hideToasts": Automatically hide toasts
	Extra      map[string]json.RawMessage
}

// EventSettings is "settings.events": Settings › Events, what is marked on the time scale.
type EventSettings struct {
	// "economic": Economic events; "onlyFuture": Only future events; "breaks": Events breaks.
	Economic, OnlyFuture, Breaks *bool
	BreaksColor                  *string // "breaksColor": the breaks' colour
	News, NewsNotify             *bool   // "news": Latest news; "newsNotify": News notification
	Earnings, Dividends, Splits  *bool   // "earnings", "dividends", "splits"
	Extra                        map[string]json.RawMessage
}

func (t *TradingSettings) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("buySell", &t.BuySell, boolCodec),
		optional("oneClick", &t.OneClick, boolCodec),
		optional("execSound", &t.ExecSound, stringCodec),
		optional("onlyRejections", &t.OnlyRejections, boolCodec),
		optional("positions", &t.Positions, boolCodec),
		optional("reverse", &t.Reverse, boolCodec),
		optional("controls", &t.Controls, stringCodec),
		optional("project", &t.Project, boolCodec),
		optional("pnl", &t.PnL, boolCodec),
		optional("pnlPositions", &t.PnLPositions, stringCodec),
		optional("pnlBrackets", &t.PnLBrackets, stringCodec),
		optional("marks", &t.Marks, boolCodec),
		optional("markLabels", &t.MarkLabels, boolCodec),
		optional("extended", &t.Extended, boolCodec),
		optional("align", &t.Align, stringCodec),
		optional("inSnapshots", &t.InSnapshots, boolCodec),
	}, &t.Extra
}

func (a *AlertSettings) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("lines", &a.Lines, boolCodec),
		optional("lineColor", &a.LineColor, stringCodec),
		optional("onlyActive", &a.OnlyActive, boolCodec),
		optional("volume", &a.Volume, floatCodec),
		optional("hideToasts", &a.HideToasts, boolCodec),
	}, &a.Extra
}

func (e *EventSettings) fields() ([]field, *map[string]json.RawMessage) {
	return []field{
		optional("economic", &e.Economic, boolCodec),
		optional("onlyFuture", &e.OnlyFuture, boolCodec),
		optional("breaks", &e.Breaks, boolCodec),
		optional("breaksColor", &e.BreaksColor, stringCodec),
		optional("news", &e.News, boolCodec),
		optional("newsNotify", &e.NewsNotify, boolCodec),
		optional("earnings", &e.Earnings, boolCodec),
		optional("dividends", &e.Dividends, boolCodec),
		optional("splits", &e.Splits, boolCodec),
	}, &e.Extra
}

func (t *TradingSettings) clone() *TradingSettings {
	if t == nil {
		return nil
	}
	return &TradingSettings{BuySell: clonePtr(t.BuySell), OneClick: clonePtr(t.OneClick), ExecSound: clonePtr(t.ExecSound),
		OnlyRejections: clonePtr(t.OnlyRejections), Positions: clonePtr(t.Positions), Reverse: clonePtr(t.Reverse),
		Controls: clonePtr(t.Controls), Project: clonePtr(t.Project), PnL: clonePtr(t.PnL),
		PnLPositions: clonePtr(t.PnLPositions), PnLBrackets: clonePtr(t.PnLBrackets), Marks: clonePtr(t.Marks),
		MarkLabels: clonePtr(t.MarkLabels), Extended: clonePtr(t.Extended), Align: clonePtr(t.Align),
		InSnapshots: clonePtr(t.InSnapshots), Extra: cloneExtra(t.Extra)}
}

func (a *AlertSettings) clone() *AlertSettings {
	if a == nil {
		return nil
	}
	return &AlertSettings{Lines: clonePtr(a.Lines), LineColor: clonePtr(a.LineColor), OnlyActive: clonePtr(a.OnlyActive),
		Volume: clonePtr(a.Volume), HideToasts: clonePtr(a.HideToasts), Extra: cloneExtra(a.Extra)}
}

func (e *EventSettings) clone() *EventSettings {
	if e == nil {
		return nil
	}
	return &EventSettings{Economic: clonePtr(e.Economic), OnlyFuture: clonePtr(e.OnlyFuture), Breaks: clonePtr(e.Breaks),
		BreaksColor: clonePtr(e.BreaksColor), News: clonePtr(e.News), NewsNotify: clonePtr(e.NewsNotify),
		Earnings: clonePtr(e.Earnings), Dividends: clonePtr(e.Dividends), Splits: clonePtr(e.Splits),
		Extra: cloneExtra(e.Extra)}
}

// mapping is a key whose value is an object read into a map, nil when the key is absent. An object with
// one member that elem can't read stays whole in Extra. The members are written sorted by name.
func mapping[V any](key string, p *map[string]V, elem codec[V]) field {
	c := mapCodec(elem)
	f := field{key: key, at: p, take: func(at any) { *p = *at.(*map[string]V) }, read: func(v json.RawMessage) bool {
		var ok bool
		*p, ok = c.read(v)
		return ok
	}}
	if *p != nil {
		f.write = func(w *writer) { c.write(w, *p) }
	}
	return f
}

func mapCodec[V any](elem codec[V]) codec[map[string]V] {
	return codec[map[string]V]{
		read: func(v json.RawMessage) (map[string]V, bool) {
			ms, ok := members(v)
			if !ok {
				return nil, false
			}
			out := make(map[string]V, len(ms))
			for _, m := range ms {
				x, ok := elem.read(m.value)
				if !ok {
					return nil, false
				}
				out[m.key] = x
			}
			return out, true
		},
		write: func(w *writer, m map[string]V) {
			w.b = append(w.b, '{')
			start := len(w.b)
			for _, k := range slices.Sorted(maps.Keys(m)) {
				w.key(start, k)
				elem.write(w, m[k])
			}
			w.b = append(w.b, '}')
		},
	}
}

// rawCodec keeps any value as it is.
var rawCodec = codec[json.RawMessage]{
	read:  func(v json.RawMessage) (json.RawMessage, bool) { return v, v != nil },
	write: func(w *writer, v json.RawMessage) { w.raw(v) },
}

func cloneFlags(m map[string][]string) map[string][]string {
	if m == nil {
		return nil
	}
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = slices.Clone(v)
	}
	return out
}

// PaperOrigin is the origin of the paper engine's writes (engine.Origin), the only writer of "paper".
const PaperOrigin = "paper"

// ErrPaperNotOurs is Patch's error for a patch that changes "paper" and isn't from the paper engine.
// Nothing of such a patch is applied.
var ErrPaperNotOurs = errors.New("the paper account is the paper engine's to write: the change to it is refused")

// paperChanged reports whether now is another account than was, an absent one being null.
func paperChanged(was, now json.RawMessage) bool {
	if len(was) == 0 {
		was = json.RawMessage("null")
	}
	if len(now) == 0 {
		now = json.RawMessage("null")
	}
	if bytes.Equal(was, now) {
		return false
	}
	same, err := SameJSON(was, now)
	return err != nil || !same
}

// PaperOf is the state's paper account, nil when the state has none or "paper" is null. The error is an
// account that can't be read.
func PaperOf(st *State) (*paper.Account, error) {
	if st == nil || len(st.Paper) == 0 || string(bytes.TrimSpace(st.Paper)) == "null" {
		return nil, nil
	}
	var a paper.Account
	if err := json.Unmarshal(st.Paper, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// MinBarStoreBytes is the least the bar store is kept to, 0.1 GB: a smaller size, which anyone who can
// write settings may send, would have the next write evict nearly everything.
const MinBarStoreBytes = 1 << 30 / 10

// BarStoreBytes is the bar store's size cap in bytes: settings.barStoreGB, at least MinBarStoreBytes, or def
// when the state has none or one that is no size.
func BarStoreBytes(st *State, def int64) int64 {
	if st == nil || st.Settings == nil || st.Settings.BarStoreGB == nil {
		return def
	}
	gb := *st.Settings.BarStoreGB
	if !(gb > 0) || gb > 1<<20 { // NaN and the infinities too
		return def
	}
	return max(int64(gb*(1<<30)), MinBarStoreBytes)
}
