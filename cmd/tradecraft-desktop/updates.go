package main

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/update"
	"tradecraft/internal/version"
)

// The update check: one for the process, not one a tab. It asks GitHub's latest release a while after the
// start and then at most once a day (internal/update keeps the time in desktop.json's desktop.updates), and
// gives a newer version to the shown tab of the window that has the keyboard: with no chart shown, to the
// first that is. The main menu's switch turns it off; TC_NO_UPDATE_CHECK=1 and a dev build never check.

// updateSetup is what startUpdates is given: the defaults for the app, other ones in tests.
type updateSetup struct {
	current string        // version.Version
	api     string        // GitHub's API, "" for the real one
	client  *http.Client  // httpx.Client when nil
	first   time.Duration // the wait after the start
	retry   time.Duration // how often a notice that found no tab to show it looks again
}

// appUpdates is the app's setup: the first check half a minute after the start, when the windows have drawn.
func appUpdates() updateSetup {
	return updateSetup{current: version.Version, first: 30 * time.Second, retry: time.Second}
}

// updateEvery is how often the loop asks the checker, which itself asks GitHub at most once a day.
const updateEvery = time.Hour

// deskUpdates is the running check.
type deskUpdates struct {
	ch     *update.Checker
	poke   chan struct{}
	cancel context.CancelFunc
	done   sync.WaitGroup
}

// prefsMemory keeps the checker's memory in desktop.json's desktop.updates, through the process's preferences.
type prefsMemory struct{ p *shell.SharedPrefs }

func (m prefsMemory) Load() update.Memo {
	var u shell.UpdatePrefs
	m.p.View(func(p *shell.Prefs) { u = p.Desktop.Updates })
	return update.Memo{Checked: u.Checked, Announced: u.Announced, Off: u.Off}
}

func (m prefsMemory) Save(x update.Memo) {
	m.p.Change(func(p *shell.Prefs) bool {
		u := &p.Desktop.Updates
		if u.Checked.Equal(x.Checked) && u.Announced == x.Announced && u.Off == x.Off {
			return false
		}
		u.Checked, u.Announced, u.Off = x.Checked, x.Announced, x.Off
		return true
	})
}

// startUpdates starts the check's loop. stopUpdates ends it.
func (d *desktop) startUpdates(s updateSetup) {
	// A dev build and TC_NO_UPDATE_CHECK=1 start no loop; the switch's off leaves it to wait for the switch.
	if update.New(update.Options{Current: s.current}).Off() {
		return
	}
	ch := update.New(update.Options{Repo: update.Repo, Current: s.current, Client: s.client, API: s.api, State: prefsMemory{d.prefs}})
	ctx, cancel := context.WithCancel(context.Background())
	u := &deskUpdates{ch: ch, poke: make(chan struct{}, 1), cancel: cancel}
	d.mu.Lock()
	d.updates = u
	d.mu.Unlock()
	u.done.Go(func() {
		wait := s.first
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			case <-u.poke:
			}
			wait = updateEvery
			rel, newer, err := ch.Check(ctx)
			if err != nil {
				log.Printf("couldn't ask whether a newer TradeCraft is out; asking again tomorrow: %v", err)
			}
			if newer {
				d.announce(ctx, rel.Version, func() { ch.Announce(rel.Version) }, s.retry)
			}
		}
	})
}

// announce gives version to the focused window's shown chart tab, waiting for one while there is none. The tab
// calls shown once its notice is up.
func (d *desktop) announce(ctx context.Context, version string, shown func(), retry time.Duration) {
	for {
		if sh := d.focusedShell(); sh != nil && !sh.Hidden() {
			sh.ShowUpdate(version, shown)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
	}
}

// checkUpdatesNow is the main menu's switch turned on: the loop asks now, which the checker answers from its
// memory when it asked within the day.
func (d *desktop) checkUpdatesNow(on bool) {
	d.mu.Lock()
	u := d.updates
	d.mu.Unlock()
	if u == nil || !on {
		return
	}
	select {
	case u.poke <- struct{}{}:
	default:
	}
}

// stopUpdates ends the loop and waits for it. Calling it again does nothing.
func (d *desktop) stopUpdates() {
	d.mu.Lock()
	u := d.updates
	d.updates = nil
	d.mu.Unlock()
	if u != nil {
		u.cancel()
		u.done.Wait()
	}
}
