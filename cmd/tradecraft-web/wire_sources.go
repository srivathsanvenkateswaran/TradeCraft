//go:build js && wasm

package main

import "tradecraft/internal/desktop/shell"

func init() {
	// Settings › Data over /api/sources and /api/pairing (internal/webclient/sources.go). The server says
	// whether this page is on the host: only there does the section have fields to type keys in.
	addWiring(func(c *shell.Config, p *pageParts) { c.Sources = p.client.SourceKeys() })
}
