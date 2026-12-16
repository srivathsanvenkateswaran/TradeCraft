package shell

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"log"
	"slices"
	"sync"
	"time"
)

// prefsDelay is how long a change waits for more before the preferences are saved, as the state's.
var prefsDelay = 400 * time.Millisecond

// logf reports what the shell can't show anywhere else, such as preferences it couldn't read or save.
var logf = log.Printf

// Prefs is what PrefsStore holds, as JSON: {"window":{"w":…,"h":…,"mode":…},"sideW":…,"sideOpen":…,
// "legendCollapsed":true,"draw":{…},"panels":{…}}. A key that isn't set is left out.
type Prefs struct {
	Window struct {
		W, H int    // dp, the size the window has when it isn't maximized or full screen: "w" and "h"
		Mode string // "windowed", "maximized" or "fullscreen": "mode"
		// Extra is the window's other keys, and those of its keys whose value doesn't fit, as they were.
		Extra map[string]json.RawMessage
	}
	SideW    int   // the side panel's width in dp as the user dragged it, 0 for none yet: "sideW" (side.go)
	SideOpen *bool // whether the side panel is open, which it is when this is nil: "sideOpen"
	// LegendCollapsed is whether the legend's rows on the price pane are hidden behind its button:
	// "legendCollapsed", left out while false. TradingView keeps it for the chart in its layout; the
	// browser version has no such button.
	LegendCollapsed bool
	// Draw is the drawing toolbar's: "draw", left out while it has nothing.
	Draw DrawPrefs
	// Desktop is what only the desktop app reads: "desktop", left out while it has nothing. The page never
	// sets it and keeps what it finds, as it keeps any key it doesn't know.
	Desktop DesktopPrefs
	// Charts is what stage 3 remembers per surface of the charts of a layout: "charts", left out while it
	// has nothing.
	Charts ChartsPrefs
	// Windows is the desktop's windows with their tabs, as they were when it last ran: "windows", left out
	// while there are none (sharedprefs.go). Window is read when it is absent.
	Windows []WindowPrefs
	// Links is what the tabs of each colour tag follow of one another, by the tag's name: "links" (H6).
	Links map[string]LinkPrefs
	// CrosshairAcrossWindows is TradingView Desktop's "Sync crosshair across windows", on when nil:
	// "crosshairAcrossWindows".
	CrosshairAcrossWindows *bool
	// Panels is what stage 4's panels remember per surface: "panels", left out while it has nothing
	// (panelprefs.go).
	Panels PanelsPrefs
	// SeenLayout is the state's open layout (layoutId) as the desktop last saw it: "seenLayout". At a launch
	// a layout that was opened elsewhere since gets a tab; one whose tab was closed doesn't come back.
	SeenLayout string
	// Extra is the keys this build doesn't know, and known keys whose value doesn't fit, as they were. A
	// known key that is set is written instead of its value here.
	Extra map[string]json.RawMessage
}

// UnmarshalJSON reads a JSON object.
func (p *Prefs) UnmarshalJSON(b []byte) error {
	m, err := object(b)
	if err != nil {
		return err
	}
	*p = Prefs{}
	p.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "window":
			return p.readWindow(v)
		case "sideW":
			return readValue(v, &p.SideW)
		case "sideOpen":
			return readValue(v, &p.SideOpen)
		case "legendCollapsed":
			return readValue(v, &p.LegendCollapsed)
		case "draw":
			return p.Draw.read(v)
		case "desktop":
			return p.Desktop.read(v)
		case "charts":
			return p.Charts.read(v)
		case "windows":
			return readValue(v, &p.Windows)
		case "links":
			return readValue(v, &p.Links)
		case "crosshairAcrossWindows":
			return readValue(v, &p.CrosshairAcrossWindows)
		case "panels":
			return p.Panels.read(v)
		case "seenLayout":
			return readValue(v, &p.SeenLayout)
		}
		return false
	})
	return nil
}

// ChartsPrefs is what stage 3 remembers per surface: Prefs's "charts" object.
type ChartsPrefs struct {
	ReplaySpeed float64 // replay's steps a second: "replaySpeed" (the update interval is saved with the layout, H2)
	LoadSort    string  // the Load layout dialog's sort: "loadSort"
	// CompareLabels is whether the first compare has turned the price scale's symbol labels on, which it
	// does once (measurements 31.5): "compareLabels".
	CompareLabels bool
	// Extra is the keys this build doesn't know, and known keys whose value doesn't fit, as they were.
	Extra map[string]json.RawMessage
}

// read reads the charts object, and reports whether v is one.
func (c *ChartsPrefs) read(v json.RawMessage) bool {
	m, err := object(v)
	if err != nil {
		return false
	}
	*c = ChartsPrefs{}
	c.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "replaySpeed":
			return readValue(v, &c.ReplaySpeed)
		case "loadSort":
			return readValue(v, &c.LoadSort)
		case "compareLabels":
			return readValue(v, &c.CompareLabels)
		}
		return false
	})
	return true
}

// members is the charts object's keys that are set.
func (c ChartsPrefs) members() []member {
	var ms []member
	if c.ReplaySpeed != 0 {
		ms = append(ms, member{"replaySpeed", c.ReplaySpeed})
	}
	if c.LoadSort != "" {
		ms = append(ms, member{"loadSort", c.LoadSort})
	}
	if c.CompareLabels {
		ms = append(ms, member{"compareLabels", true})
	}
	return ms
}

// DrawPrefs is what the drawing toolbar remembers in a window: Prefs's "draw" object.
type DrawPrefs struct {
	Cursor     string            // "cross", "dot", "arrow", "hline", "vline": "cursor"
	Magnet     bool              // "magnet"
	MagnetMode string            // "weak" or "strong": "magnetMode"
	LastTool   map[string]string // group name to tool id: "lastTool"
	LockAll    bool              // "lockAll"
	HideAll    bool              // "hideAll"
	HideMode   string            // "drawings", "indicators" or "all": "hideMode"
	HoldTip    *bool             // the values tooltip on a long press, on when nil: "holdTip"
	PlusButton *bool             // the crosshair's plus button, on when nil: "plusButton" (Task D61)
	ToolbarAt  *[2]int           // the selected drawing's toolbar after a drag, dp from the chart's top left: "toolbarAt"
	Colors     []string          // the user's own colours: "colors"
	// RemoveLocked is the Remove menu's "Always remove locked drawings": "removeLocked" (Task D25).
	RemoveLocked bool
	// Styles is each tool's last style, by tool id, which its next drawing starts from (measurements 30.3):
	// "styles" (drawstyle.go's ToolStyle).
	Styles map[string]ToolStyle
	// Extra is the keys this build doesn't know, and known keys whose value doesn't fit, as they were.
	Extra map[string]json.RawMessage
}

// read reads the draw object, and reports whether v is one.
func (d *DrawPrefs) read(v json.RawMessage) bool {
	m, err := object(v)
	if err != nil {
		return false
	}
	*d = DrawPrefs{}
	d.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "cursor":
			return readValue(v, &d.Cursor)
		case "magnet":
			return readValue(v, &d.Magnet)
		case "magnetMode":
			return readValue(v, &d.MagnetMode)
		case "lastTool":
			return readValue(v, &d.LastTool)
		case "lockAll":
			return readValue(v, &d.LockAll)
		case "hideAll":
			return readValue(v, &d.HideAll)
		case "hideMode":
			return readValue(v, &d.HideMode)
		case "holdTip":
			return readValue(v, &d.HoldTip)
		case "plusButton":
			return readValue(v, &d.PlusButton)
		case "toolbarAt":
			return readValue(v, &d.ToolbarAt)
		case "colors":
			return readValue(v, &d.Colors)
		case "removeLocked":
			return readValue(v, &d.RemoveLocked)
		case "styles":
			return readValue(v, &d.Styles)
		}
		return false
	})
	return true
}

// members is the draw object's keys that are set.
func (d DrawPrefs) members() []member {
	var ms []member
	add := func(k string, set bool, v any) {
		if set {
			ms = append(ms, member{k, v})
		}
	}
	add("cursor", d.Cursor != "", d.Cursor)
	add("magnet", d.Magnet, d.Magnet)
	add("magnetMode", d.MagnetMode != "", d.MagnetMode)
	add("lastTool", len(d.LastTool) > 0, d.LastTool)
	add("lockAll", d.LockAll, d.LockAll)
	add("hideAll", d.HideAll, d.HideAll)
	add("hideMode", d.HideMode != "", d.HideMode)
	add("holdTip", d.HoldTip != nil, d.HoldTip)
	add("plusButton", d.PlusButton != nil, d.PlusButton)
	add("toolbarAt", d.ToolbarAt != nil, d.ToolbarAt)
	add("colors", d.Colors != nil, d.Colors)
	add("removeLocked", d.RemoveLocked, d.RemoveLocked)
	add("styles", len(d.Styles) > 0, d.Styles)
	return ms
}

// readWindow reads the window's object, and reports whether v is one.
func (p *Prefs) readWindow(v json.RawMessage) bool {
	m, err := object(v)
	if err != nil {
		return false
	}
	w := &p.Window
	w.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "w":
			return readValue(v, &w.W)
		case "h":
			return readValue(v, &w.H)
		case "mode":
			return readValue(v, &w.Mode)
		}
		return false
	})
	return true
}

// object is the members of a JSON object.
func object(b []byte) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("null isn't an object")
	}
	return m, nil
}

// readKeys calls read for each member of m, and returns those it didn't read, or nil.
func readKeys(m map[string]json.RawMessage, read func(k string, v json.RawMessage) bool) map[string]json.RawMessage {
	var extra map[string]json.RawMessage
	for k, v := range m {
		if !read(k, v) {
			if extra == nil {
				extra = map[string]json.RawMessage{}
			}
			extra[k] = v
		}
	}
	return extra
}

// readValue reads v into *to, and reports whether it fitted. null doesn't.
func readValue[T any](v json.RawMessage, to *T) bool {
	var x T
	if string(v) == "null" || json.Unmarshal(v, &x) != nil {
		return false
	}
	*to = x
	return true
}

// MarshalJSON writes the known keys that are set, then the others in the order of their names.
func (p Prefs) MarshalJSON() ([]byte, error) {
	var known []member
	w := p.Window
	if w.W != 0 || w.H != 0 || w.Mode != "" || len(w.Extra) > 0 {
		var wk []member
		if w.W != 0 {
			wk = append(wk, member{"w", w.W})
		}
		if w.H != 0 {
			wk = append(wk, member{"h", w.H})
		}
		if w.Mode != "" {
			wk = append(wk, member{"mode", w.Mode})
		}
		b, err := writeObject(wk, w.Extra)
		if err != nil {
			return nil, err
		}
		known = append(known, member{"window", json.RawMessage(b)})
	}
	if p.SideW != 0 {
		known = append(known, member{"sideW", p.SideW})
	}
	if p.SideOpen != nil {
		known = append(known, member{"sideOpen", *p.SideOpen})
	}
	if p.LegendCollapsed {
		known = append(known, member{"legendCollapsed", true})
	}
	if dm := p.Draw.members(); len(dm) > 0 || len(p.Draw.Extra) > 0 {
		b, err := writeObject(dm, p.Draw.Extra)
		if err != nil {
			return nil, err
		}
		known = append(known, member{"draw", json.RawMessage(b)})
	}
	if dm := p.Desktop.members(); len(dm) > 0 || len(p.Desktop.Extra) > 0 {
		b, err := writeObject(dm, p.Desktop.Extra)
		if err != nil {
			return nil, err
		}
		known = append(known, member{"desktop", json.RawMessage(b)})
	}
	if cm := p.Charts.members(); len(cm) > 0 || len(p.Charts.Extra) > 0 {
		b, err := writeObject(cm, p.Charts.Extra)
		if err != nil {
			return nil, err
		}
		known = append(known, member{"charts", json.RawMessage(b)})
	}
	if len(p.Windows) > 0 {
		known = append(known, member{"windows", p.Windows})
	}
	if len(p.Links) > 0 {
		known = append(known, member{"links", p.Links})
	}
	if p.CrosshairAcrossWindows != nil {
		known = append(known, member{"crosshairAcrossWindows", *p.CrosshairAcrossWindows})
	}
	if pm := p.Panels.members(); len(pm) > 0 || len(p.Panels.Extra) > 0 {
		b, err := writeObject(pm, p.Panels.Extra)
		if err != nil {
			return nil, err
		}
		known = append(known, member{"panels", json.RawMessage(b)})
	}
	if p.SeenLayout != "" {
		known = append(known, member{"seenLayout", p.SeenLayout})
	}
	return writeObject(known, p.Extra)
}

// member is a key and its value.
type member struct {
	key string
	val any
}

// writeObject writes known in its order, then the keys of extra that known doesn't have, sorted.
func writeObject(known []member, extra map[string]json.RawMessage) ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	add := func(k string, v any) error {
		vb, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
		return nil
	}
	has := map[string]bool{}
	for _, m := range known {
		has[m.key] = true
		if err := add(m.key, m.val); err != nil {
			return nil, err
		}
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		if !has[k] {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		if err := add(k, extra[k]); err != nil {
			return nil, err
		}
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// prefsKeeper holds the preferences and saves them prefsDelay after the last change, on a goroutine, and
// at close.
type prefsKeeper struct {
	store   PrefsStore // nil keeps nothing
	loadErr error      // why Load failed: nothing is saved then
	badErr  error      // why what Load brought couldn't be parsed: the preferences started empty

	saving sync.Mutex // held while the store saves, taken before mu

	mu     sync.Mutex
	bad    []byte // what Load brought and couldn't be parsed, until a copy of it is kept (flush)
	prefs  Prefs
	dirty  bool
	timer  *time.Timer
	closed bool
}

// openPrefs reads the preferences. What can't be read is logged and counts as nothing. Text that doesn't parse is
// kept as a copy before the first save over it. After a Load that failed nothing is saved, as what is there isn't
// known: the changes last as long as the app runs.
func openPrefs(store PrefsStore) *prefsKeeper {
	k := &prefsKeeper{store: store}
	if store == nil {
		return k
	}
	b, err := store.Load()
	if err != nil {
		k.store, k.loadErr = nil, err
		logf("shell: the preferences can't be read. They start empty, and no change of them is saved: %v", err)
		return k
	}
	if b != nil {
		err = json.Unmarshal(b, &k.prefs)
	}
	if err != nil {
		k.prefs, k.bad, k.badErr = Prefs{}, b, err
		logf("shell: the preferences can't be read and start empty: %v", err)
	}
	return k
}

// view calls fn with the preferences, which it must not change or keep.
func (k *prefsKeeper) view(fn func(p *Prefs)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	fn(&k.prefs)
}

// change calls fn, which reports whether it changed the preferences. A change is saved after a pause.
// After close nothing changes.
func (k *prefsKeeper) change(fn func(p *Prefs) bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closed || !fn(&k.prefs) {
		return
	}
	k.dirty = true
	if k.store == nil {
		return
	}
	if k.timer == nil {
		k.timer = time.AfterFunc(prefsDelay, func() { k.flush(false) })
	} else {
		k.timer.Reset(prefsDelay)
	}
}

// flush saves the preferences if they changed since the last save. A save that fails leaves them
// changed, for the next flush. After close only close's own flush saves: a timer's that was waiting for
// the lock does nothing.
func (k *prefsKeeper) flush(closing bool) error {
	k.saving.Lock()
	defer k.saving.Unlock()
	k.mu.Lock()
	if !k.dirty || k.store == nil || k.closed && !closing {
		k.mu.Unlock()
		return k.loadErr
	}
	b, err := json.Marshal(k.prefs)
	bad := k.bad
	k.dirty, k.bad = false, nil
	k.mu.Unlock()
	if keeper, ok := k.store.(badPrefsKeeper); ok && err == nil && len(bad) > 0 {
		if err = keeper.KeepBad(bad); err == nil {
			bad = nil
		}
	}
	if err == nil {
		err = k.store.Save(b)
	}
	if err != nil {
		k.mu.Lock()
		k.dirty, k.bad = true, bad
		k.mu.Unlock()
		logf("shell: the preferences weren't saved: %v", err)
	}
	return err
}

// close saves what changed and stops later changes.
func (k *prefsKeeper) close() {
	k.mu.Lock()
	k.closed = true
	if k.timer != nil {
		k.timer.Stop()
	}
	k.mu.Unlock()
	k.flush(true)
}

// Window modes, as Prefs has them.
const (
	modeWindowed   = "windowed"
	modeMaximized  = "maximized"
	modeFullscreen = "fullscreen"
)

// SetWindow is the window's size in dp and its mode: "windowed", "maximized" or "fullscreen". It is called
// with each app.ConfigEvent, and remembered in the preferences. The size counts only while the mode is
// windowed: a maximized window keeps the size it had before, to go back to. Another mode is ignored.
func (s *Shell) SetWindow(size image.Point, mode string) {
	switch mode {
	case modeWindowed, modeMaximized, modeFullscreen:
	default:
		return
	}
	s.prefs.change(func(p *Prefs) bool {
		w := p.Window
		w.Mode = mode
		if mode == modeWindowed && size.X > 0 && size.Y > 0 {
			w.W, w.H = size.X, size.Y
		}
		if w.W == p.Window.W && w.H == p.Window.H && w.Mode == p.Window.Mode {
			return false
		}
		p.Window = w
		return true
	})
}

// WindowSize is the window's size in dp and its mode, as the preferences remember them. ok is false when
// they have no size.
func (s *Shell) WindowSize() (size image.Point, mode string, ok bool) {
	s.prefs.view(func(p *Prefs) {
		size, mode = image.Pt(p.Window.W, p.Window.H), p.Window.Mode
	})
	if size.X <= 0 || size.Y <= 0 {
		return image.Point{}, "", false
	}
	switch mode {
	case modeMaximized, modeFullscreen:
	default:
		mode = modeWindowed
	}
	return size, mode, true
}
