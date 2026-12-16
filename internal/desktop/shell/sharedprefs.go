package shell

import "encoding/json"

// SharedPrefs is one desktop.json for every shell of the process: the desktop's tabs each have a shell, and
// all of them, with the windows that hold them, read and write the same preferences. Its methods are safe on
// any goroutine. A shell made with Config.SharedPrefs doesn't close them: whoever opened them does, after
// every shell is closed.
type SharedPrefs struct{ k *prefsKeeper }

// OpenSharedPrefs reads the preferences from store. What can't be read is logged and counts as nothing.
func OpenSharedPrefs(store PrefsStore) *SharedPrefs { return &SharedPrefs{k: openPrefs(store)} }

// Unread is why the preferences started empty though the store has some, for the host to tell: unread when they
// couldn't be read, so that no change is saved, and unparsed when they couldn't be parsed, so that a copy of them
// is kept before the first save. Both are nil when nothing went wrong.
func (p *SharedPrefs) Unread() (unread, unparsed error) { return p.k.loadErr, p.k.badErr }

// View calls fn with the preferences, which it must not change or keep.
func (p *SharedPrefs) View(fn func(*Prefs)) { p.k.view(fn) }

// Change calls fn, which reports whether it changed the preferences. A change is saved after a pause.
func (p *SharedPrefs) Change(fn func(*Prefs) bool) { p.k.change(fn) }

// Save saves what changed now. What can't be saved is tried again after the next change.
func (p *SharedPrefs) Save() error { return p.k.flush(false) }

// Close saves what changed and stops later changes.
func (p *SharedPrefs) Close() { p.k.close() }

// WindowPrefs is one of the desktop's windows as it was left: an entry of Prefs.Windows.
type WindowPrefs struct {
	Frame  [4]int     // x, y, w, h in points, from the main display's top left: "frame"
	Mode   string     // "windowed", "maximized" or "fullscreen": "mode"
	Tabs   []TabPrefs // in the strip's order: "tabs"
	Active int        // the shown tab: "active"
	// Extra is the keys this build doesn't know, and known keys whose value doesn't fit, as they were.
	Extra map[string]json.RawMessage
}

// TabPrefs is one tab of a window.
type TabPrefs struct {
	Layout string // the id of the layout it shows: "layout"
	Color  string // its colour tag's name, "" for none (H6): "color"
	// Page is the address of the page the tab shows instead of a layout's charts, "/screener/": "page"
	// (internal/desktop/pages). Such a tab has no layout and no colour.
	Page  string
	Extra map[string]json.RawMessage
}

// LinkPrefs is what the tabs of one colour tag follow of one another (H6): TradingView Desktop's four
// switches under Tab linking.
type LinkPrefs struct {
	Symbol, Interval, DateRange, Time bool
	Extra                             map[string]json.RawMessage
}

func (w *WindowPrefs) UnmarshalJSON(b []byte) error {
	m, err := object(b)
	if err != nil {
		return err
	}
	*w = WindowPrefs{}
	w.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "frame":
			return readValue(v, &w.Frame)
		case "mode":
			return readValue(v, &w.Mode)
		case "tabs":
			return readValue(v, &w.Tabs)
		case "active":
			return readValue(v, &w.Active)
		}
		return false
	})
	return nil
}

func (w WindowPrefs) MarshalJSON() ([]byte, error) {
	known := []member{{"frame", w.Frame}}
	if w.Mode != "" {
		known = append(known, member{"mode", w.Mode})
	}
	tabs := w.Tabs
	if tabs == nil {
		tabs = []TabPrefs{}
	}
	known = append(known, member{"tabs", tabs}, member{"active", w.Active})
	return writeObject(known, w.Extra)
}

func (t *TabPrefs) UnmarshalJSON(b []byte) error {
	m, err := object(b)
	if err != nil {
		return err
	}
	*t = TabPrefs{}
	t.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "layout":
			return readValue(v, &t.Layout)
		case "color":
			return readValue(v, &t.Color)
		case "page":
			return readValue(v, &t.Page)
		}
		return false
	})
	return nil
}

func (t TabPrefs) MarshalJSON() ([]byte, error) {
	known := []member{{"layout", t.Layout}}
	if t.Color != "" {
		known = append(known, member{"color", t.Color})
	}
	if t.Page != "" {
		known = []member{{"page", t.Page}} // a page's tab has no layout
	}
	return writeObject(known, t.Extra)
}

func (l *LinkPrefs) UnmarshalJSON(b []byte) error {
	m, err := object(b)
	if err != nil {
		return err
	}
	*l = LinkPrefs{}
	l.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "symbol":
			return readValue(v, &l.Symbol)
		case "interval":
			return readValue(v, &l.Interval)
		case "dateRange":
			return readValue(v, &l.DateRange)
		case "time":
			return readValue(v, &l.Time)
		}
		return false
	})
	return nil
}

func (l LinkPrefs) MarshalJSON() ([]byte, error) {
	return writeObject([]member{{"symbol", l.Symbol}, {"interval", l.Interval}, {"dateRange", l.DateRange}, {"time", l.Time}}, l.Extra)
}
