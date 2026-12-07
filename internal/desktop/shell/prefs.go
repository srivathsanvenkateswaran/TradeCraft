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

// Prefs is what PrefsStore holds, as JSON: {"window":{"w":…,"h":…,"mode":…},"sideW":…,"sideOpen":…}.
// A key that isn't set is left out.
type Prefs struct {
	Window struct {
		W    int    `json:"w"` // dp, the size the window has when it isn't maximized or full screen
		H    int    `json:"h"`
		Mode string `json:"mode"` // "windowed", "maximized" or "fullscreen"
	}
	SideW    int   // PR 5
	SideOpen *bool // PR 5
	// Extra is the keys this build doesn't know, and known keys whose value doesn't fit, as they were. A
	// known key that is set is written instead of its value here.
	Extra map[string]json.RawMessage
}

// UnmarshalJSON reads a JSON object.
func (p *Prefs) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	if m == nil {
		return errors.New("the preferences are null, not an object")
	}
	*p = Prefs{}
	for k, v := range m {
		var ok bool
		switch k {
		case "window":
			ok = json.Unmarshal(v, &p.Window) == nil && string(v) != "null"
			if !ok {
				p.Window = Prefs{}.Window
			}
		case "sideW":
			ok = json.Unmarshal(v, &p.SideW) == nil && string(v) != "null"
		case "sideOpen":
			ok = json.Unmarshal(v, &p.SideOpen) == nil && p.SideOpen != nil
		}
		if !ok {
			if p.Extra == nil {
				p.Extra = map[string]json.RawMessage{}
			}
			p.Extra[k] = v
		}
	}
	return nil
}

// MarshalJSON writes the known keys that are set, then the others in the order of their names.
func (p Prefs) MarshalJSON() ([]byte, error) {
	known := map[string]any{}
	if p.Window.W != 0 || p.Window.H != 0 || p.Window.Mode != "" {
		known["window"] = p.Window
	}
	if p.SideW != 0 {
		known["sideW"] = p.SideW
	}
	if p.SideOpen != nil {
		known["sideOpen"] = *p.SideOpen
	}
	var b bytes.Buffer
	b.WriteByte('{')
	add := func(k string, v []byte) {
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(v)
	}
	for _, k := range []string{"window", "sideW", "sideOpen"} {
		if v, ok := known[k]; ok {
			vb, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			add(k, vb)
		}
	}
	keys := make([]string, 0, len(p.Extra))
	for k := range p.Extra {
		if _, ok := known[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		add(k, p.Extra[k])
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// prefsKeeper holds the preferences and saves them prefsDelay after the last change, on a goroutine, and
// at close.
type prefsKeeper struct {
	store PrefsStore // nil keeps nothing

	saving sync.Mutex // held while the store saves, taken before mu

	mu     sync.Mutex
	prefs  Prefs
	dirty  bool
	timer  *time.Timer
	closed bool
}

// openPrefs reads the preferences. What can't be read is logged and counts as nothing.
func openPrefs(store PrefsStore) *prefsKeeper {
	k := &prefsKeeper{store: store}
	if store == nil {
		return k
	}
	b, err := store.Load()
	if err == nil && b != nil {
		err = json.Unmarshal(b, &k.prefs)
	}
	if err != nil {
		k.prefs = Prefs{}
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
		k.timer = time.AfterFunc(prefsDelay, k.flush)
	} else {
		k.timer.Reset(prefsDelay)
	}
}

// flush saves the preferences if they changed since the last save. A save that fails leaves them
// changed, for the next flush.
func (k *prefsKeeper) flush() {
	k.saving.Lock()
	defer k.saving.Unlock()
	k.mu.Lock()
	if !k.dirty || k.store == nil {
		k.mu.Unlock()
		return
	}
	b, err := json.Marshal(k.prefs)
	k.dirty = false
	k.mu.Unlock()
	if err == nil {
		err = k.store.Save(b)
	}
	if err != nil {
		k.mu.Lock()
		k.dirty = true
		k.mu.Unlock()
		logf("shell: the preferences weren't saved: %v", err)
	}
}

// close saves what changed and stops later changes.
func (k *prefsKeeper) close() {
	k.mu.Lock()
	k.closed = true
	if k.timer != nil {
		k.timer.Stop()
	}
	k.mu.Unlock()
	k.flush()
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
		if w == p.Window {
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
