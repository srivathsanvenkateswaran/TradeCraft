//go:build js && wasm

package main

import "tradecraft/internal/desktop/shell"

// What the Strategy Tester has from the server in a page (internal/webclient/ptq.go): the PTQ connector
// and the import of the user's CSV files. The live spread is the client's own, as the page's Data.
func init() {
	addWiring(func(c *shell.Config, p *pageParts) { c.PTQ = p.client.PTQ() })
	addWiring(func(c *shell.Config, p *pageParts) { c.Imports = p.client.Imports() })
}
