package shell

import (
	"bytes"
	"encoding/json"
	"maps"
	"sync"
	"time"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The update notice: when a newer release is out, the desktop's one checker (internal/update, in
// cmd/tradecraft-desktop) tells the shown tab of the focused window, which shows a toast with a Download button
// that opens the landing page, and a close button. TradingView Desktop updates itself; TradeCraft only says so
// (stage 5 overview, decision 5). The toast's look is the kit's (P).
//
// The main menu's "Check for updates" switch, beside Launch at login and Proxy…, turns the check off; it is the
// desktop's alone. The checker keeps its memory, when it asked last and what it announced, in desktop.json's
// desktop.updates through SharedPrefs, as the switch does.

// updateSite is the landing page, update.Site (the shell can't import the package, which asks GitHub).
const updateSite = "https://srivathsanvenkateswaran.github.io/TradeCraft/"

// updateToastID is the notice's toast.
const updateToastID = "update"

// UpdatePrefs is desktop.json's desktop.updates: when the checker asked last, the version it announced last,
// and the switch.
type UpdatePrefs struct {
	Checked   time.Time // "checked", RFC 3339
	Announced string    // "announced"
	Off       bool      // "off"
	// Extra is the keys this build doesn't know, as they were.
	Extra map[string]json.RawMessage
}

func (u *UpdatePrefs) read(v json.RawMessage) bool {
	m, err := object(v)
	if err != nil {
		return false
	}
	*u = UpdatePrefs{}
	u.Extra = readKeys(m, func(k string, v json.RawMessage) bool {
		switch k {
		case "checked":
			return readValue(v, &u.Checked)
		case "announced":
			return readValue(v, &u.Announced)
		case "off":
			return readValue(v, &u.Off)
		}
		return false
	})
	return true
}

func (u UpdatePrefs) members() []member {
	var ms []member
	if !u.Checked.IsZero() {
		ms = append(ms, member{"checked", u.Checked.UTC().Format(time.RFC3339)})
	}
	if u.Announced != "" {
		ms = append(ms, member{"announced", u.Announced})
	}
	if u.Off {
		ms = append(ms, member{"off", true})
	}
	return ms
}

func (u UpdatePrefs) same(o UpdatePrefs) bool {
	return u.Checked.Equal(o.Checked) && u.Announced == o.Announced && u.Off == o.Off &&
		maps.EqualFunc(u.Extra, o.Extra, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) })
}

func init() {
	addMenuRow(MenuMain, menuRow{ID: "updates", Order: 55, Group: 2,
		Row: func(s *Shell, _ menuCtx) (kit.MenuItem, bool) {
			h := s.cfg.Desktop
			return kit.MenuItem{Label: "Check for updates", Icon: updatesIcon, Trailing: kit.TrailingSwitch, On: !s.DesktopPrefs().Updates.Off},
				h != nil && h.CheckUpdates != nil
		},
		Act: func(s *Shell, _ menuCtx) {
			on := s.DesktopPrefs().Updates.Off // the switch turns it the other way
			s.SetDesktopPrefs(func(p *DesktopPrefs) { p.Updates.Off = !on })
			if h := s.cfg.Desktop; h != nil && h.CheckUpdates != nil {
				h.CheckUpdates(on)
			}
		},
	})
}

// updateNotices is each shell's versions to announce, which ShowUpdate queues from another goroutine.
var updateNotices sync.Map // *Shell to *updateQueue

type updateQueue struct {
	mu      sync.Mutex
	notices []updateNotice
}

// updateNotice is a version to announce, and what is told once its toast is up.
type updateNotice struct {
	version string
	shown   func()
}

func (s *Shell) updatesOf() *updateQueue {
	if v, ok := updateNotices.Load(s); ok {
		return v.(*updateQueue)
	}
	v, _ := updateNotices.LoadOrStore(s, &updateQueue{})
	return v.(*updateQueue)
}

// ShowUpdate shows the notice that TradeCraft version is out, in the shell's next frame, and then calls shown
// (which may be nil) on the frame's goroutine: the checker notes the version as announced only then. It may be
// called on any goroutine.
func (s *Shell) ShowUpdate(version string, shown func()) {
	q := s.updatesOf()
	q.mu.Lock()
	q.notices = append(q.notices, updateNotice{version, shown})
	q.mu.Unlock()
	if s.cfg.Wake != nil {
		s.cfg.Wake()
	}
}

// updateFrame shows the queued notices, before the host is laid out, and does what a toast's button asks: the
// notice's Download opens the landing page, and the login item's Open Login Items opens System Settings.
func (s *Shell) updateFrame() {
	var notices []updateNotice
	if v, ok := updateNotices.Load(s); ok {
		q := v.(*updateQueue)
		q.mu.Lock()
		notices = q.notices
		q.notices = nil
		q.mu.Unlock()
	}
	for _, n := range notices {
		s.host.ToastWith(kit.ToastOptions{ID: updateToastID, Text: "TradeCraft " + n.version + " is available.", Action: "Download",
			Close: true, Stay: true})
		if n.shown != nil {
			n.shown()
		}
	}
	for {
		id, ok := s.host.ToastAction()
		if !ok {
			break
		}
		switch {
		case id == updateToastID && s.cfg.OpenURL != nil:
			s.cfg.OpenURL(updateSite)
		case id == loginToastID:
			s.openLoginItems()
		default:
			s.alToastAction(id) // an alert toast's "Edit alert"
		}
	}
}

// updatesIcon is the switch's icon: the globe, as the check asks the internet (P).
var updatesIcon = icons.Globe
