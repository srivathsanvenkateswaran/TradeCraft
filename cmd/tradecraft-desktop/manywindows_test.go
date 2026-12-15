package main

import (
	"context"
	"fmt"
	"image"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/ta"
)

// What windows do to one another on goroutines of their own: a tab that moves, the saves, and what is told to
// every tab while one is being made. The races show under -race; each test checks the outcome as well.

// ownShaper checks that what w draws itself with isn't a shell's: a shell moves to another window with its own.
func ownShaper(t *testing.T, d *desktop, w *deskWindow) {
	t.Helper()
	if w.ask.th == nil {
		t.Fatal("the window drew nothing")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, x := range d.wins {
		for _, tab := range x.tabs {
			if tab.sh != nil && tab.sh.Theme().Shaper == w.ask.th.Shaper {
				t.Errorf("a window draws its strip and its menus with the text shaper of the tab on %s", tab.layout)
			}
		}
	}
}

// The shown tab goes to a window of its own in the middle of its window's frame, and the new window lays it out
// on its own goroutine meanwhile.
func TestTheShownTabIsDetachedWhileBothWindowsDraw(t *testing.T) {
	for _, by := range []string{"menu", "drag"} {
		t.Run(by, func(t *testing.T) {
			d, _, screens, _ := twoDesk(t)
			w, s := d.wins[0], screens[0]
			w.show(0)
			s.Frame()
			moved := w.tabs[0].sh
			x, y := mid(w.strip.TabRect(0))
			if by == "menu" {
				s.RightClick(x, y)
				s.Frame()
			}
			done := make(chan struct{})
			var stop atomic.Bool
			go func() { // the new window's loop
				defer close(done)
				for !stop.Load() {
					if ws := d.windows(); len(ws) == 3 {
						ns := screenOf(t, ws[2])
						for range 5 {
							ns.Frame()
						}
						return
					}
				}
			}()
			if by == "menu" {
				click(t, s, "Detach tab")
			} else {
				s.Drag(x, y, 500, 300, 8)
			}
			s.Frame()
			s.Frame()
			if len(d.windows()) != 3 {
				stop.Store(true)
				<-done
				t.Fatal("the tab wasn't detached")
			}
			<-done
			if w.shown().sh == moved || d.wins[2].shown().sh != moved {
				t.Error("the shell didn't move with its tab")
			}
			ownShaper(t, d, w)
			ownShaper(t, d, d.wins[2])
		})
	}
}

// The shown tab is dropped on the strip of another window, whose loop is running.
func TestTheShownTabIsDroppedOnAWindowThatDraws(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	first, second := d.wins[0], d.wins[1]
	moved := first.shown().sh
	// The second's strip is clear of the first's, on which a tab let go stays.
	d.mu.Lock()
	second.frame.Y = 200
	d.mu.Unlock()
	done := make(chan struct{})
	var stop atomic.Bool
	go func() { // the second window's loop
		defer close(done)
		for !stop.Load() {
			screens[1].Frame()
		}
		screens[1].Frame()
	}()
	// The first window is at (100, 80), the second at (1600, 200): let go on the second's strip.
	x, y := mid(first.strip.TabRect(first.active))
	screens[0].Drag(x, y, 1600-100+300, 200-80+10, 8)
	for range 5 {
		screens[0].Frame()
	}
	stop.Store(true)
	<-done
	if len(first.tabs) != 1 || len(second.tabs) != 2 || second.shown().sh != moved {
		t.Fatalf("the windows have %d and %d tabs", len(first.tabs), len(second.tabs))
	}
	ownShaper(t, d, first)
	ownShaper(t, d, second)
}

// Windows that change at once, each on its goroutine, leave the newest list in desktop.json.
func TestTheLastSaveHasEveryWindow(t *testing.T) {
	var wins []string
	const n = 8
	for i := range n {
		wins = append(wins, fmt.Sprintf(`{"frame":[%d,80,1000,700],"mode":"windowed","tabs":[{"layout":"A"},{"layout":"B"}],"active":0}`, 10*i))
	}
	d, _, _ := deskOn(t, deskLayouts, `{"windows":[`+strings.Join(wins, ",")+`]}`, offlineData{}, mainScreen)
	rounds := 250
	if testing.Short() {
		rounds = 50
	}
	for i := range rounds {
		var wg sync.WaitGroup
		for _, w := range d.wins {
			wg.Go(func() {
				for k := range 41 {
					w.config([]string{modeWindowed, modeMaximized}[(k+i)%2], false)
				}
			})
		}
		wg.Wait()
		var want, got []shell.WindowPrefs
		for _, w := range d.wins {
			want = append(want, w.prefs())
		}
		d.prefs.View(func(p *shell.Prefs) { got = p.Windows })
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("round %d ended with an older list of windows in the preferences", i)
		}
	}
}

// listData counts how often a shell asked for the list of indicators.
type listData struct {
	offlineData
	listed atomic.Int32
}

func (l *listData) Indicators(context.Context) ([]ta.Def, error) {
	l.listed.Add(1)
	return nil, errOffline
}

// settled is the count once no shell has asked for a while.
func (l *listData) settled() int32 {
	for {
		n := l.listed.Load()
		time.Sleep(100 * time.Millisecond)
		if l.listed.Load() == n {
			return n
		}
	}
}

// A theme shown and a custom indicator saved while a tab's shell is being made, after it has read both, reach
// that shell.
func TestATabBeingMadeMissesNoChange(t *testing.T) {
	for what, change := range map[string]func(d *desktop){
		"theme":     func(d *desktop) { d.ShowTheme("light") },
		"indicator": (*desktop).customChanged,
	} {
		t.Run(what, func(t *testing.T) {
			data := &listData{}
			d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
			w := d.wins[0]
			// The shell being made waits for the preferences, which New reads.
			held, release := make(chan struct{}), make(chan struct{})
			go d.prefs.View(func(*shell.Prefs) { close(held); <-release })
			<-held
			made, changed := make(chan struct{}), make(chan struct{})
			go func() { defer close(made); w.show(0) }()
			time.Sleep(50 * time.Millisecond)
			// It comes out of New, which has asked for the list, and finds d.mu taken, with the change next in
			// line. A mutex that was waited for this long, and that its waiter didn't get, is handed over in
			// order: to the shell's maker, to the change, and to the maker again.
			d.mu.Lock()
			close(release)
			listed := data.settled()
			go func() { defer close(changed); change(d) }()
			time.Sleep(50 * time.Millisecond)
			d.mu.Unlock()
			d.mu.Lock()
			time.Sleep(10 * time.Millisecond)
			d.mu.Unlock()
			<-changed
			<-made
			if what == "theme" {
				s := screenOf(t, w)
				s.Frame()
				s.Frame()
				if w.active != 0 || w.tabs[0].sh.Dark() {
					t.Error("the tab that was being made keeps the theme from before")
				}
				return
			}
			if n := data.settled() - listed; n != 3 {
				t.Errorf("%d shells asked for the list of indicators again, want all three", n)
			}
		})
	}
}

// slowShower takes its time to show the dark theme, and keeps what it showed last.
type slowShower struct {
	dark chan struct{} // closed when it is asked for the dark theme
	mu   sync.Mutex
	last string
}

func (s *slowShower) ShowTheme(name string) {
	if name == "dark" {
		close(s.dark)
		time.Sleep(50 * time.Millisecond)
	}
	s.mu.Lock()
	s.last = name
	s.mu.Unlock()
}

// Following is turned off while its first read of the system is being shown: the state's theme is the last.
func TestTurningFollowingOffIsTheLastWord(t *testing.T) {
	useFakeAppearance(t, true)
	sh := &slowShower{dark: make(chan struct{})}
	f := &follower{sh: sh}
	f.set(true)
	<-sh.dark
	f.set(false)
	time.Sleep(100 * time.Millisecond)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.last != "" {
		t.Errorf("the theme shown last is %q after following was turned off", sh.last)
	}
}

// hookMaker calls during while it makes a window, before the window is there.
type hookMaker struct {
	windowMaker
	during func()
}

func (m hookMaker) New(o windowOpts) windowHandle {
	m.during()
	return m.windowMaker.New(o)
}

// hookHandle calls fn the first time the window is asked for a frame.
type hookHandle struct {
	windowHandle
	called *atomic.Bool
	fn     func()
}

func (h hookHandle) Invalidate() {
	if !h.called.Swap(true) {
		h.fn()
	}
	h.windowHandle.Invalidate()
}

// onTheWay is the tabs that d has on their way to another window.
func onTheWay(d *desktop) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.moving)
}

// A tick or a load of the shown tab asks for frames on another goroutine while the tab's new window is made,
// which takes a while.
func TestATabWakesWhileItsNewWindowIsMade(t *testing.T) {
	d, _, _, _ := twoDesk(t)
	d.maker = hookMaker{d.maker, func() { time.Sleep(2 * time.Millisecond) }}
	w := d.wins[0]
	sh := w.shown().sh
	var stop atomic.Bool
	failed := make(chan any, 1)
	go func() {
		defer func() { failed <- recover() }()
		for on := true; !stop.Load(); on = !on {
			sh.SetTouch(on) // which wakes the window
		}
	}()
	w.detachTab(w.active)
	stop.Store(true)
	if p := <-failed; p != nil {
		t.Fatalf("a wake while the window was being made: %v", p)
	}
	if len(d.wins) != 3 || d.wins[2].shown().sh != sh {
		t.Error("the tab wasn't detached")
	}
}

// The system's appearance changes while a tab is between two windows: the tab gets the new theme too, and so
// does the one that stays.
func TestATabOnItsWayGetsTheTheme(t *testing.T) {
	for _, way := range []string{"detach", "drag out", "drop"} {
		t.Run(way, func(t *testing.T) {
			d, _, screens, _ := twoDesk(t)
			w, other := d.wins[0], d.wins[1]
			moved := w.shown().sh
			change := func() { d.ShowTheme("light") }
			switch way {
			case "detach":
				d.maker = hookMaker{d.maker, change}
				w.detachTab(w.active)
				other = d.wins[2]
			case "drag out":
				d.maker = hookMaker{d.maker, change}
				w.dragOut(w.active, image.Pt(500, 300), 1)
				other = d.wins[2]
			case "drop":
				// The window is asked for a frame with the tab taken out, before the tab is sent on.
				w.h = hookHandle{w.h, new(atomic.Bool), change}
				w.dragOut(w.active, image.Pt(1600-100+300, 100-80+10), 1)
				screens[1].Frame()
			}
			if other.shown().sh != moved {
				t.Fatal("the tab didn't move")
			}
			for _, x := range []*deskWindow{w, other} {
				s := screenOf(t, x)
				s.Frame()
				s.Frame()
				if x.shown().sh.Dark() {
					t.Errorf("the tab on %s has the theme from before", x.shown().layout)
				}
			}
			if n := onTheWay(d); n != 0 {
				t.Errorf("%d tabs are still on their way", n)
			}
		})
	}
}

// A closed tab isn't on its way anywhere, and neither is one whose new window closes at once, as one does that
// fails to open.
func TestAClosedTabIsNotOnItsWay(t *testing.T) {
	d, _, _, _ := twoDesk(t)
	w := d.wins[0]
	w.closeTabNow(w.active)
	if n := onTheWay(d); n != 0 {
		t.Errorf("%d tabs are on their way after one was closed", n)
	}

	d, _, _, _ = twoDesk(t)
	w = d.wins[0]
	tab := w.shown()
	w.detachTab(w.active)
	d.windowClosed(d.wins[2])
	if n := onTheWay(d); n != 0 || tab.sh != nil {
		t.Errorf("%d tabs are on their way after the new window closed, its shell closed: %v", n, tab.sh == nil)
	}
}
