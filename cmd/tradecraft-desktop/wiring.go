package main

import "tradecraft/internal/desktop/shell"

// wirings fill in a shell's Config with what the process has for stage 4's panels.
var wirings []func(c *shell.Config, d *desktop, t *deskTab)

// addWiring has f fill in a shell's Config, from an init function: a file per feature appends. f runs for
// each tab's shell, from newShell, so it hands out what the process has once (the alert manager, the paper
// engine, the market source) and makes nothing per call. t is the tab the shell is for, for what acts on
// the tab's own window (Config.OpenPage). A field f leaves nil is a feature the shell doesn't show.
func addWiring(f func(c *shell.Config, d *desktop, t *deskTab)) { wirings = append(wirings, f) }

func init() {
	// The market's panels' data: the server's own source, in-process.
	addWiring(func(c *shell.Config, d *desktop, _ *deskTab) {
		if d.srv != nil {
			c.Market = d.market()
		}
	})
	// The user's files: opened through the system's dialog, saved to the Downloads folder (files.go).
	addWiring(func(c *shell.Config, d *desktop, _ *deskTab) { c.Files = d.files() })
	// Pages open in a tab of the window of the tab that asked (pagetabs.go).
	addWiring(func(c *shell.Config, d *desktop, t *deskTab) {
		c.OpenPage = func(addr string) { d.openPage(t, addr) }
	})
}
