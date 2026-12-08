package webclient

import (
	"testing"
	"time"
)

func TestPlatformOf(t *testing.T) {
	const chromeMac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	for _, tc := range []struct{ platform, userAgent, want string }{
		{"MacIntel", chromeMac, "darwin"},
		{"iPhone", "", "darwin"},
		{"iPad", "", "darwin"},
		{"iPod touch", "", "darwin"},
		{"Win32", "", "windows"},
		{"Windows", "", "windows"},
		{"Linux x86_64", "", "linux"},
		{"Linux armv8l", "Mozilla/5.0 (Linux; Android 14)", "linux"},
		{"", "", "linux"},
		// Without a platform the user agent says.
		{"", chromeMac, "darwin"},
		{"", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0", "windows"},
		{"", "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", "linux"},
		// With one it isn't asked: a Linux browser that pretends to be another in its user agent.
		{"Linux x86_64", chromeMac, "linux"},
	} {
		if got := PlatformOf(tc.platform, tc.userAgent); got != tc.want {
			t.Errorf("PlatformOf(%q, %q) = %q, want %q", tc.platform, tc.userAgent, got, tc.want)
		}
	}
}

// The feed's wake rule reads its clock every 5 s and takes a jump of more than 20 s for a sleep. In a
// hidden tab the reads come a minute apart: the page's clock must show no such jump, neither while the tab
// is hidden nor when it is shown again.
func TestThePagesClockLeavesOutTheHiddenTime(t *testing.T) {
	wall := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	start0 := wall
	p := NewPresence(func() time.Time { return wall }, func() time.Duration { return wall.Sub(start0) })
	start := p.Now()
	if !start.Equal(wall) {
		t.Fatalf("a page that was never hidden has %v, want the wall clock", start)
	}
	wall = wall.Add(5 * time.Second)
	if got := p.Now().Sub(start); got != 5*time.Second {
		t.Fatalf("shown for 5 s: the clock moved %v", got)
	}
	p.Hidden()
	p.Hidden() // told twice: the spell began the first time
	last := p.Now()
	for i := 0; i < 3; i++ { // three throttled reads, a minute apart
		wall = wall.Add(time.Minute)
		now := p.Now()
		if jump := now.Sub(last); jump != 0 {
			t.Fatalf("hidden: between two reads a minute apart the clock moved %v", jump)
		}
		last = now
	}
	wall = wall.Add(10 * time.Second)
	if away := p.Shown(); away != 3*time.Minute+10*time.Second {
		t.Errorf("Shown said %v", away)
	}
	if jump := p.Now().Sub(last); jump != 0 {
		t.Errorf("shown again: the clock jumped %v", jump)
	}
	if away := p.Shown(); away != 0 {
		t.Errorf("a second Shown said %v", away)
	}
	wall = wall.Add(5 * time.Second)
	if got := p.Now().Sub(last); got != 5*time.Second {
		t.Errorf("shown for 5 s more: the clock moved %v", got)
	}
	// A second spell adds to the first.
	p.Hidden()
	wall = wall.Add(time.Hour)
	p.Shown()
	if got, want := wall.Sub(p.Now()), time.Hour+3*time.Minute+10*time.Second; got != want {
		t.Errorf("the clock is %v behind, want %v", got, want)
	}
	// A machine that sleeps while the page is shown is seen: the clock jumps, as the desktop's does.
	before := p.Now()
	wall = wall.Add(10 * time.Minute)
	if jump := p.Now().Sub(before); jump != 10*time.Minute {
		t.Errorf("slept while shown: the clock moved %v", jump)
	}
}

func TestHowLongThePageWasAway(t *testing.T) {
	wall := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	start0 := wall
	p := NewPresence(func() time.Time { return wall }, func() time.Duration { return wall.Sub(start0) })
	tick := func(after time.Duration) time.Duration {
		wall = wall.Add(after)
		return p.Tick()
	}
	if got := tick(5 * time.Second); got != 5*time.Second {
		t.Errorf("a tick in time: %v", got)
	}
	if got := tick(8 * time.Minute); got != 8*time.Minute { // the machine slept
		t.Errorf("a tick after a sleep: %v", got)
	}
	if got := tick(5 * time.Second); got != 5*time.Second {
		t.Errorf("the tick after it: %v", got)
	}
	p.Hidden()
	for i := 0; i < 2; i++ {
		if got := tick(time.Minute); got != 0 {
			t.Errorf("a late tick while hidden: %v", got)
		}
	}
	wall = wall.Add(30 * time.Second)
	if got := p.Shown(); got != 2*time.Minute+30*time.Second {
		t.Errorf("Shown: %v", got)
	}
	if got := tick(5 * time.Second); got != 5*time.Second {
		t.Errorf("the first tick after it is shown: %v, want the time since Shown", got)
	}
	// A wall clock that is set back is no time away.
	if got := tick(-time.Hour); got != 0 {
		t.Errorf("a clock set back: %v", got)
	}
	p.Hidden()
	wall = wall.Add(-time.Hour)
	if got := p.Shown(); got != 0 {
		t.Errorf("a clock set back while hidden: %v", got)
	}
}

// A page's monotonic clock is the browser's performance.now(), which stands still while the machine
// sleeps, on macOS and Linux at least. How long the page was away is therefore wall-clock time: a page
// that slept for an hour has to ask for the state again.
func TestASleepIsTimeAway(t *testing.T) {
	wall := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	var awake time.Duration
	p := NewPresence(func() time.Time { return wall }, func() time.Duration { return awake })
	pass := func(d time.Duration) { wall, awake = wall.Add(d), awake+d }
	sleep := func(d time.Duration) { wall = wall.Add(d) } // the monotonic clock stands still

	pass(5 * time.Second)
	if got := p.Tick(); got != 5*time.Second {
		t.Fatalf("a tick in time: %v", got)
	}
	// Slept with the page in front.
	sleep(time.Hour)
	pass(time.Second)
	if got := p.Tick(); got != time.Hour+time.Second {
		t.Errorf("the tick after an hour's sleep: %v", got)
	}
	// Hidden just before the lid closes, shown when it opens.
	pass(5 * time.Second)
	p.Tick()
	p.Hidden()
	before := p.Now()
	pass(2 * time.Second)
	sleep(time.Hour)
	pass(2 * time.Second)
	// The feed's clock leaves out the 4 s the page was hidden and awake, not the sleep: the feed has to
	// see it, hidden or not, and dial again.
	if jump := p.Now().Sub(before); jump != time.Hour {
		t.Errorf("hidden and slept for an hour: the feed's clock moved %v", jump)
	}
	if got := p.Shown(); got != time.Hour+4*time.Second {
		t.Errorf("Shown after an hour's sleep: %v", got)
	}
	if jump := p.Now().Sub(before); jump != time.Hour {
		t.Errorf("shown again: the feed's clock is %v on", jump)
	}
	// A wall clock that is set back while the page is awake: no time away, and the feed's clock goes
	// back with the wall clock, as the desktop's does.
	pass(5 * time.Second)
	p.Tick()
	p.Hidden()
	before = p.Now()
	pass(3 * time.Second)
	sleep(-time.Hour)
	if got := p.Shown(); got != 3*time.Second {
		t.Errorf("Shown after the clock was set back: %v, want the 3 s that the monotonic clock has", got)
	}
	if jump := p.Now().Sub(before); jump != -time.Hour {
		t.Errorf("the feed's clock moved %v", jump)
	}
	pass(5 * time.Second)
	if got := p.Tick(); got != 5*time.Second {
		t.Errorf("the tick after it: %v", got)
	}
	// A clock set back by more than the page was hidden doesn't hide a long absence.
	p.Hidden()
	pass(10 * time.Minute)
	sleep(-15 * time.Minute)
	if got := p.Shown(); got != 10*time.Minute {
		t.Errorf("Shown after 10 minutes with the clock set back 15: %v", got)
	}
	// Slept with the page in front, and hidden after the wake before the next tick: Hidden has the sleep,
	// and Shown only the time after it.
	pass(5 * time.Second)
	p.Tick()
	pass(2 * time.Second)
	sleep(time.Hour)
	pass(time.Second)
	if got := p.Hidden(); got != time.Hour+3*time.Second {
		t.Errorf("Hidden right after an hour's sleep: %v", got)
	}
	if got := p.Hidden(); got != 0 {
		t.Errorf("Hidden again: %v", got)
	}
	pass(4 * time.Second)
	if got := p.Tick(); got != 0 {
		t.Errorf("the tick while hidden: %v", got)
	}
	pass(3 * time.Second)
	if got := p.Shown(); got != 7*time.Second {
		t.Errorf("Shown: %v", got)
	}
}

// With the real clocks, whose times have a monotonic reading, nothing is away when no time has passed.
func TestPresenceOnTheRealClocks(t *testing.T) {
	p := NewPresence(nil, nil)
	if got := p.Tick(); got < 0 || got > time.Minute {
		t.Errorf("Tick: %v", got)
	}
	p.Hidden()
	if got := p.Shown(); got < 0 || got > time.Minute {
		t.Errorf("Shown: %v", got)
	}
	if d := time.Since(p.Now()); d < -time.Minute || d > time.Minute {
		t.Errorf("Now is %v from the wall clock", d)
	}
}
