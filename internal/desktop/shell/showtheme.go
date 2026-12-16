package shell

import (
	"bytes"
	"encoding/json"
	"maps"
	"sync"

	"tradecraft/internal/desktop/theme"
)

// shownTheme is the theme that ShowTheme asked for, "" for none.
type shownTheme struct {
	mu   sync.Mutex
	name string
}

// ShowTheme shows the theme called name ("dark" or "light") without writing it, until ShowTheme(""), which
// goes back to the state's settings.theme. It may be called on any goroutine; it asks for a frame. The
// desktop app follows the system's appearance with it (decision 17): settings.theme, which the browser and
// the page read, is never written by following. While a theme is shown, a change of settings.theme waits
// behind it. A name that isn't a theme does nothing.
func (s *Shell) ShowTheme(name string) {
	if name != "" {
		if _, ok := theme.ByName(name); !ok {
			return
		}
	}
	s.themeShown.mu.Lock()
	same := s.themeShown.name == name
	s.themeShown.name = name
	s.themeShown.mu.Unlock()
	if same {
		return
	}
	s.dirty.Store(true)
	s.cfg.Wake()
}

// withShownTheme is the theme of the view: the one that ShowTheme asked for, else the state's.
func (s *Shell) withShownTheme(stateTheme string) string {
	s.themeShown.mu.Lock()
	defer s.themeShown.mu.Unlock()
	if s.themeShown.name != "" {
		return s.themeShown.name
	}
	return stateTheme
}

// DesktopPrefs is the part of desktop.json that only the desktop app reads: "desktop".
type DesktopPrefs struct {
	Theme string // "system" to follow the system, "" for the state's theme: "theme"
	Proxy string // the proxy's URL, "" for none: "proxy"
	// Updates is the update check's memory and switch (updatenotice.go): "updates".
	Updates UpdatePrefs
	// Extra is the keys this build doesn't know, and known keys whose value doesn't fit, as they were.
	Extra map[string]json.RawMessage
}

// read reads the desktop object, and reports whether v is one.
func (d *DesktopPrefs) read(v json.RawMessage) bool {
	m, err := object(v)
	if err != nil {
		return false
	}
	*d = DesktopPrefs{}
	d.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "theme":
			return readValue(v, &d.Theme)
		case "proxy":
			return readValue(v, &d.Proxy)
		case "updates":
			return d.Updates.read(v)
		}
		return false
	})
	return true
}

// members is the desktop object's keys that are set.
func (d DesktopPrefs) members() []member {
	var ms []member
	if d.Theme != "" {
		ms = append(ms, member{"theme", d.Theme})
	}
	if d.Proxy != "" {
		ms = append(ms, member{"proxy", d.Proxy})
	}
	if um := d.Updates.members(); len(um) > 0 || len(d.Updates.Extra) > 0 {
		if b, err := writeObject(um, d.Updates.Extra); err == nil {
			ms = append(ms, member{"updates", json.RawMessage(b)})
		}
	}
	return ms
}

// same is whether d and o hold the same.
func (d DesktopPrefs) same(o DesktopPrefs) bool {
	return d.Theme == o.Theme && d.Proxy == o.Proxy && d.Updates.same(o.Updates) && maps.EqualFunc(d.Extra, o.Extra, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) })
}

// DesktopPrefs is what the preferences hold for the desktop app alone.
func (s *Shell) DesktopPrefs() DesktopPrefs {
	var d DesktopPrefs
	s.prefs.view(func(p *Prefs) {
		d = p.Desktop
		d.Extra = maps.Clone(p.Desktop.Extra)
		d.Updates.Extra = maps.Clone(p.Desktop.Updates.Extra)
	})
	return d
}

// SetDesktopPrefs calls fn with the desktop's preferences, which it changes; what it leaves different is
// written as the other preferences are, after a pause and when the shell closes.
func (s *Shell) SetDesktopPrefs(fn func(p *DesktopPrefs)) {
	s.prefs.change(func(p *Prefs) bool {
		d := p.Desktop
		d.Extra = maps.Clone(p.Desktop.Extra)
		d.Updates.Extra = maps.Clone(p.Desktop.Updates.Extra)
		fn(&d)
		if d.same(p.Desktop) {
			return false
		}
		p.Desktop = d
		s.noteFollowing(d.Theme)
		return true
	})
}
