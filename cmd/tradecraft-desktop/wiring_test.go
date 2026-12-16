package main

import (
	"testing"

	"tradecraft/internal/desktop/shell"
)

// Every entry of the wiring table runs for each tab's shell, a second tab's too, and hands out the same
// sources: what the process has once.
func TestWiringRunsEveryEntry(t *testing.T) {
	type seen struct {
		tab *deskTab
		cfg shell.Config
	}
	var calls []seen
	was := wirings
	addWiring(func(c *shell.Config, d *desktop, tab *deskTab) {
		if d == nil || c.State == nil {
			t.Error("an entry ran without the desktop or before the shell's own fields")
		}
		calls = append(calls, seen{tab, *c})
	})
	t.Cleanup(func() { wirings = was })
	d, _, screens, _ := twoDesk(t)
	w := d.wins[0]
	w.show(0)
	screens[0].Frame()
	if len(calls) != 3 {
		t.Fatalf("the entry ran %d times, want once for each of the three tabs shown", len(calls))
	}
	first := calls[0].cfg
	for i, c := range calls {
		if c.cfg.Market == nil || c.cfg.Files == nil || c.cfg.OpenPage == nil || c.cfg.Notifier == nil {
			t.Errorf("shell %d isn't wired: market %v, files %v, pages %v, notifier %v", i, c.cfg.Market != nil, c.cfg.Files != nil, c.cfg.OpenPage != nil, c.cfg.Notifier != nil)
		}
		if c.cfg.Market != first.Market || c.cfg.Files != first.Files || c.cfg.Notifier != first.Notifier {
			t.Errorf("shell %d has sources of its own", i)
		}
	}
	if calls[0].tab == calls[1].tab || calls[0].tab == nil {
		t.Error("the entries weren't told their tabs")
	}
}
