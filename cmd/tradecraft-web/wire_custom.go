//go:build js && wasm

package main

import "tradecraft/internal/desktop/shell"

// The indicator editor's files in a page: the server's custom indicators over today's routes
// (internal/webclient/custom.go). The server takes a save and a delete from the host itself only.
func init() {
	addWiring(func(c *shell.Config, p *pageParts) { c.Custom = p.client.Custom() })
}
