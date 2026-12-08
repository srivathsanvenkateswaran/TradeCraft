package webclient

import (
	"strings"
	"sync"
	"time"
)

// PlatformOf is the visitor's system as a GOOS, from the browser's navigator.platform and
// navigator.userAgent: whose key names the shell prints and whose editing keys the text fields take.
// A Mac, an iPhone and an iPad are darwin, by Gio's own rule for ⌘ (io/key/mod_js.go); everything that
// isn't Windows either is linux.
func PlatformOf(platform, userAgent string) string {
	p := strings.ToLower(platform)
	if p == "" {
		// A browser that no longer says its platform still names the system in its user agent.
		ua := strings.ToLower(userAgent)
		switch {
		case strings.Contains(ua, "mac os") || strings.Contains(ua, "macintosh") || strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
			p = "mac"
		case strings.Contains(ua, "windows"):
			p = "win"
		}
	}
	for _, mac := range []string{"mac", "iphone", "ipad", "ipod"} {
		if strings.HasPrefix(p, mac) {
			return "darwin"
		}
	}
	if strings.HasPrefix(p, "win") {
		return "windows"
	}
	return "linux"
}

// Presence follows whether the page is shown, for two things that go wrong in a hidden tab.
//
// A browser holds a hidden page's timers back, in Chrome to as little as once a minute. A live feed takes
// a jump of its clock by more than 20 s between two reads 5 s apart for a sleep of the machine, and dials
// again, so its clock is Now: the wall clock without the time the page was hidden. It doesn't stand still
// while the page is hidden, or it would jump when the page is shown again; it runs behind for good.
//
// And a page that was away for long may have missed changes: Shown and Tick say for how long it was, for
// remote.Store.Returned.
//
// Its methods may be called from any goroutine.
type Presence struct {
	wall func() time.Time

	mu     sync.Mutex
	hidden bool
	since  time.Time     // when it was hidden, while it is
	away   time.Duration // all the earlier time it was hidden
	seen   time.Time     // the last Tick or Shown
}

// NewPresence is a Presence of a page that is shown now, on the clock wall; nil is time.Now.
func NewPresence(wall func() time.Time) *Presence {
	if wall == nil {
		wall = time.Now
	}
	return &Presence{wall: wall, seen: wall()}
}

// Now is the wall clock minus all the time the page was hidden, the spell that is going on included. It
// is Client.Now.
func (p *Presence) Now() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.wall()
	t := now.Add(-p.away)
	if p.hidden {
		t = t.Add(-now.Sub(p.since))
	}
	return t
}

// Hidden is for when the page is hidden.
func (p *Presence) Hidden() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hidden {
		p.hidden, p.since = true, p.wall()
	}
}

// Shown is for when the page is shown again. It returns how long the page was hidden.
func (p *Presence) Shown() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hidden {
		return 0
	}
	now := p.wall()
	away := max(0, now.Sub(p.since)) // a wall clock that was set back is no time away
	p.hidden, p.away, p.seen = false, p.away+away, now
	return away
}

// Tick is called every few seconds. It returns the time since the last Tick or Shown while the page is
// shown, which is long only if the machine slept or the page was frozen, and 0 while it is hidden, where
// late ticks are the rule and Shown has the time.
func (p *Presence) Tick() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.wall()
	gap := now.Sub(p.seen)
	p.seen = now
	if p.hidden {
		return 0
	}
	return max(0, gap)
}
