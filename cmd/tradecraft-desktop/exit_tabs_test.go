package main

import (
	"reflect"
	"slices"
	"sync"
	"testing"

	"tradecraft/internal/desktop/macmenu"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/shell"
)

// A colour's switches are turned from a tab's menu and kept in desktop.json for every tab of the colour.
func TestLinksAreRemembered(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	w, s := d.wins[0], screens[0]
	x, y := mid(w.strip.TabRect(0)) // tagged Red
	s.RightClick(x, y)
	s.Frame()
	for _, label := range []string{"Symbol", "Interval", "Time", "Date range"} {
		if _, ok := s.Find(label); !ok {
			t.Fatalf("a tagged tab's menu has no %q switch", label)
		}
	}
	click(t, s, "Interval")
	s.Frame()
	click(t, s, "Date range")
	s.Frame()
	if l := savedPrefs(t, d).Links["Red"]; !l.Interval || !l.DateRange || l.Symbol || l.Time {
		t.Errorf("desktop.json has %+v for Red", l)
	}
	if !w.menu.IsOpen(&w.host) {
		t.Error("a switch closed the menu")
	}
	// An untagged tab's menu has no switches.
	w.menu.Close(&w.host)
	s.Frame()
	x, y = mid(w.strip.TabRect(1))
	s.RightClick(x, y)
	s.Frame()
	if _, ok := s.Find("Date range"); ok {
		t.Error("an untagged tab's menu has the switches")
	}
}

// The exit check of tabs and windows: two windows with three tabs; two more are tagged, a tab is closed and
// reopened, one is dragged out to a window of its own; after a quit and a launch the same windows are back
// with their tabs, colours, layouts, frames and shown tabs.
func TestExitTabs(t *testing.T) {
	d, m, home := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen, sideScreen)
	first, second := d.wins[0], d.wins[1]
	screens := []interface{ Frame() }{screenOf(t, first), screenOf(t, second)}
	frames := func() {
		for _, s := range screens {
			s.Frame()
		}
	}
	frames()

	first.setTabColor(first.tabs[1], "Green")
	second.setTabColor(second.tabs[0], "Green")
	if sh := first.tabs[1].sh; sh == nil {
		t.Fatal("the shown tab has no shell")
	}
	first.newTab() // a third tab in the first window, on a new layout
	id := first.tabs[2].layout
	first.closeTab(0) // A, Red
	d.reopenTab()
	frames()
	if l, c := tabsOf(first); !slices.Equal(l, []string{"A", "B", id}) || !slices.Equal(c, []string{"Red", "Green", ""}) {
		t.Fatalf("before the drag the first window has %v %v", l, c)
	}
	first.dragOut(2, pointAt(first, 700, 500), 1) // the new tab, to a window of its own
	if len(d.wins) != 3 {
		t.Fatalf("%d windows after the drag", len(d.wins))
	}
	m.made()[1].SetFrame(nativewin.Rect{X: 1500, Y: 40, W: 1300, H: 900})
	second.config(modeWindowed, true)
	second.afterEvent()
	want := savedPrefs(t, d)
	if err := d.close(); err != nil {
		t.Fatal(err)
	}

	m2 := &fakeMaker{}
	d2, err := launchWith(home, 0, offlineData{}, m2)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.close()
	if len(d2.wins) != 3 || len(m2.made()) != 3 {
		t.Fatalf("%d windows came back", len(d2.wins))
	}
	var got []shell.WindowPrefs
	d2.mu.Lock()
	for _, w := range d2.wins {
		got = append(got, w.prefs())
	}
	d2.mu.Unlock()
	if !reflect.DeepEqual(got, want.Windows) {
		t.Errorf("the windows came back as\n%+v\nwant\n%+v", got, want.Windows)
	}
	l, c := tabsOf(d2.wins[0])
	if !slices.Equal(l, []string{"A", "B"}) || !slices.Equal(c, []string{"Red", "Green"}) {
		t.Errorf("the first window has %v %v", l, c)
	}
	if l, _ := tabsOf(d2.wins[2]); !slices.Equal(l, []string{id}) || !m2.made()[2].opts.Placed {
		t.Errorf("the dragged tab's window has %v", l)
	}
	if o := m2.made()[1].opts; o.Frame != (nativewin.Rect{X: 1500, Y: 40, W: 1300, H: 900}) || o.Mode != modeWindowed {
		t.Errorf("the second window opens with %+v", o)
	}
	if got := savedPrefs(t, d2).Links; !got["Green"].Symbol {
		t.Errorf("the links are %+v", got)
	}
}

// What other goroutines ask of the desktop (the menu bar's thread, the server, the appearance watch) is
// safe while a window's goroutine opens, closes and moves tabs.
func TestTheDesktopIsSafeFromOtherGoroutines(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				d.menuEnabled(macmenu.Settings)
				d.menuChecked(macmenu.ThemeDark)
				d.menuDo(macmenu.Undo)
				d.canReopen()
				d.customChanged()
				d.ShowTheme("dark")
				d.wake()
				d.saveWindows()
			}
		}()
	}
	w := d.wins[0]
	for range 20 {
		w.newTab()
		screens[0].Frame()
		w.moveTab(0, len(w.tabs)-1)
		w.show(0)
		screens[0].Frame()
		w.closeTab(len(w.tabs) - 1)
		d.wins[1].config(modeMaximized, true)
		screens[1].Frame()
	}
	close(stop)
	wg.Wait()
}
