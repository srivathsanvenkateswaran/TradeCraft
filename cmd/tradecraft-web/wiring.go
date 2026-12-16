//go:build js && wasm

package main

import (
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/webclient"
)

// pageParts is what the browser page has for stage 4's panels: its client to the server, its notifier and
// its pages.
type pageParts struct {
	client   *webclient.Client
	notifier *pageNotifier
	pages    *pageView
}

// wirings fill in the shell's Config with what the page has.
var wirings []func(c *shell.Config, p *pageParts)

// addWiring has f fill in the shell's Config, from an init function: a file per feature appends, as in the
// desktop's wiring table. A field f leaves nil is a feature the page doesn't show.
func addWiring(f func(c *shell.Config, p *pageParts)) { wirings = append(wirings, f) }

func init() {
	addWiring(func(c *shell.Config, p *pageParts) { c.Market = p.client.Market() })
	addWiring(func(c *shell.Config, _ *pageParts) { c.Files = pageFiles{} })
	addWiring(func(c *shell.Config, p *pageParts) { c.Notifier = p.notifier })
	addWiring(func(c *shell.Config, p *pageParts) { c.OpenPage = p.pages.goTo })
}
