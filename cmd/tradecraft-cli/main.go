// tradecraft-cli: TradeCraft from the command line, and an MCP server for AI agents.
//
//	tradecraft-cli quote BTCUSDT AAPL
//	tradecraft-cli backtest BTCUSDT --strategy ema-cross.json --quant-checks
//	tradecraft-cli mcp                      MCP over stdio (claude mcp add tradecraft -- tradecraft-cli mcp)
//
// It works headless by default, running the same Go packages as the app against the same data
// folder; --connect http://127.0.0.1:3777 (or TRADECRAFT_URL) uses a running TradeCraft instead.
// See docs/cli.md.
package main

import (
	"os"

	"tradecraft/internal/cli"
	_ "tradecraft/internal/cli/mcpserver" // the mcp command
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
