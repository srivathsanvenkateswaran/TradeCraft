package main

import "tradecraft/internal/desktop/shell"

func init() {
	// Settings › Data: the server's keys and pairing, in process (sources.go). A desktop without a server,
	// as the measured one, has none, and its shells list no Data section.
	addWiring(func(c *shell.Config, d *desktop, _ *deskTab) {
		if d.srv != nil {
			c.Sources = deskSources{srv: d.srv, changed: d.sourcesChanged}
		}
	})
}
