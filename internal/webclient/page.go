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
// again, so its clock is Now: the wall clock without the time the page was hidden and the machine awake.
// It stands still while the page is hidden and goes on from there, so it stays behind the wall clock for
// good. A sleep of the machine moves it, hidden or not, and the feed sees it, where the monotonic clock
// stands still during a sleep (see below). Where it doesn't, a sleep in a hidden tab looks like a late
// timer and Now stands still: the feed then dials again after a minute with nothing on its socket.
//
// And a page that was away for long may have missed changes: Hidden, Shown and Tick say for how long it
// was, for remote.Store.Returned.
//
// It reads two clocks, because they disagree about a sleep. A page's monotonic clock, which is what the
// difference of two time.Now() is made of, is the browser's performance.now(), and that stands still
// while the machine sleeps, on macOS and Linux at least; by MDN it goes on on Windows. So the time away is
// the wall clock's, which counts a sleep, and the hidden time that Now leaves out is the monotonic
// clock's, which doesn't.
//
// Its methods may be called from any goroutine.
type Presence struct {
	wall  func() time.Time
	awake func() time.Duration

	mu     sync.Mutex
	hidden bool
	since  time.Time     // the wall clock when it was hidden, while it is
	from   time.Duration // and the monotonic one
	away   time.Duration // all the earlier time it was hidden, on the monotonic clock
	seen   time.Time     // the wall clock at the last Tick, Hidden or Shown
}

// NewPresence is a Presence of a page that is shown now. wall is the wall clock, nil for time.Now. awake
// is a clock that only says how much time has passed, and may stand still while the machine sleeps; nil
// is Go's monotonic clock.
func NewPresence(wall func() time.Time, awake func() time.Duration) *Presence {
	if wall == nil {
		wall = time.Now
	}
	if awake == nil {
		start := time.Now()
		awake = func() time.Duration { return time.Since(start) }
	}
	p := &Presence{wall: wall, awake: awake}
	p.seen = p.now()
	return p
}

// now is the wall clock alone: a time.Now() also has a monotonic reading, which Sub would use.
func (p *Presence) now() time.Time { return p.wall().Round(0) }

// Now is the wall clock minus all the time the page was hidden with the machine awake, the spell that is
// going on included. It is Client.Now.
func (p *Presence) Now() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.now().Add(-p.away)
	if p.hidden {
		t = t.Add(-max(0, p.awake()-p.from))
	}
	return t
}

// Hidden is for when the page is hidden. It returns the time since the last Tick or Shown, which is long
// when the machine slept with the page in front and no Tick came between its waking and this.
func (p *Presence) Hidden() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hidden {
		return 0
	}
	now := p.now()
	gap := now.Sub(p.seen)
	p.hidden, p.since, p.from, p.seen = true, now, p.awake(), now
	return max(0, gap)
}

// Shown is for when the page is shown again. It returns how long the page was hidden, a sleep of the
// machine included. It is never less than the monotonic clock says, so that a wall clock that was set back
// meanwhile doesn't hide a long absence.
func (p *Presence) Shown() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hidden {
		return 0
	}
	now, awake := p.now(), max(0, p.awake()-p.from)
	p.hidden, p.away, p.seen = false, p.away+awake, now
	return max(awake, now.Sub(p.since))
}

// Tick is called every few seconds. It returns the time since the last Tick or Shown while the page is
// shown, which is long only if the machine slept or the page was frozen, and 0 while it is hidden, where
// late ticks are the rule and Hidden and Shown have the time.
func (p *Presence) Tick() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	gap := now.Sub(p.seen)
	p.seen = now
	if p.hidden {
		return 0
	}
	return max(0, gap)
}
