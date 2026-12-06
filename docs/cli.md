# tradecraft-cli: the command line and the MCP server

`tradecraft-cli` does from a terminal what the app does in the browser, minus the charts: quotes, bars, indicators, backtests with the quant checks, scans, screeners, news, financials, calendars and alerts. `tradecraft-cli mcp` serves the same operations to AI agents (Claude Code, Codex, Cursor, anything that speaks MCP) as tools.

```bash
go build -o bin/tradecraft-cli ./cmd/tradecraft-cli
bin/tradecraft-cli quote BTCUSDT AAPL
```

Like the app, it reads data and runs research. Nothing in it places an order, arms a strategy or talks to PTQ.

## Headless or connected

**Headless** is the default. The CLI runs the app's own Go packages in its own process and uses the same data folder: `QT_DATA_DIR` if set, otherwise `data/` in the TradeCraft folder. Your feed keys (`data/feeds.json`), CSV imports, watchlists, alerts and `custom/*.js` indicators all apply. The app doesn't need to be running.

The TradeCraft folder is the first folder from the working directory up that holds `web/index.html`. If you run the CLI from somewhere else, it tries the folder above the binary next, so `bin/tradecraft-cli` always finds its own checkout. `--root DIR` or `TRADECRAFT_ROOT` sets it outright.

**Connected** mode talks to a running TradeCraft over its [local HTTP API](api.md):

```bash
tradecraft-cli --connect http://127.0.0.1:3777 alerts list
export TRADECRAFT_URL=http://127.0.0.1:3777   # the same, for every command
tradecraft-cli --headless quote BTCUSDT        # ignore TRADECRAFT_URL this once
```

Use it for alerts. A headless `alerts add` writes `data/alerts.json`, but an app that's already running keeps its own copy in memory: it won't check the new alert until it restarts, and it can overwrite the file the next time it saves. Through `--connect` the alert goes straight into the running app. Everything else gives the same answers in both modes. `compute` always runs the indicator in the CLI's process (the HTTP API has no route for it), on bars from whichever side you picked.

`QT_OFFLINE=1` serves the bundled test data instead of the network, as it does for the app.

## Commands

Every command prints a table by default. Add `--json` for JSON; for most commands that's the HTTP API's reply exactly. `tradecraft-cli help <command>` lists a command's flags. Flags can go before or after the arguments.

| Command | What it does |
|---|---|
| `health` | Mode, folders, your feeds, active alerts, custom indicators, which sources answered |
| `search <query>` | Up to 30 matching symbols |
| `resolve <symbol>...` | What a typed symbol means: `btc` is `BINANCE:BTCUSDT` |
| `quote <symbol>...` | Price, day change and volume. Symbols can be separate or comma-separated |
| `candles <symbol> [--tf 1D] [--limit 100] [--csv]` | OHLCV bars, oldest first. `--csv` writes `time,open,high,low,close,volume` with Unix-second times, the format the app imports |
| `indicators [filter]` | Every indicator id with its inputs and defaults, and its output keys |
| `compute <indicator> <symbol> [--tf] [--param k=v] [--bars 500] [--last 20]` | Runs an indicator on a symbol and shows the last rows, with the close and any markers |
| `backtest <symbol> --strategy FILE [--tf] [--limit 1500] [--quant-checks] [--trades 10]` | The strategy tester. `--strategy -` reads the JSON from stdin |
| `scan <symbol>... (--rule 'L OP R' \| --file FILE) [--indicator key=id,k=v] [--tf]` | Checks rules on each symbol's latest bar. Up to 150 symbols |
| `screener <crypto\|stocks\|etf\|india> [--sort COL] [--asc] [--filter TEXT] [--limit 25]` | Screener rows; sort by `changePct`, `volume`, `price` or `marketCap` |
| `news <symbol> [--limit 10]` | Headlines for a coin or US stock |
| `financials <symbol> [--quarterly]` | Key stats and statements for a US company; market stats for a coin |
| `calendar [economic\|earnings\|dividends] [--impact High] [--days 5]` | This week's economic events, or US earnings and dividends for the next trading days |
| `alerts list` / `alerts log` | Your alerts, or the last times one fired |
| `alerts add <symbol> --when 'L OP R' [--tf 1m] [--trigger once] [--message] [--webhook]` | Adds an alert. Repeat `--when` for up to 5 conditions; `--match any` fires on any of them; `--watchlist NAME` instead of a symbol watches a whole list; `--file` takes the JSON body `POST /api/alerts` takes |
| `alerts rm <id>...` | Deletes alerts |
| `mcp` | Runs the MCP server on stdin and stdout |

Symbols and timeframes are the app's: `EXCHANGE:TICKER` or a plain ticker, and `1m` to `1M` plus custom ones like `7m`, `2h` or `3D`. Bar times print in UTC.

### Examples

```bash
tradecraft-cli candles ETHUSDT --tf 4h --limit 500 --csv > eth-4h.csv
tradecraft-cli compute bb AAPL --param length=20,mult=2.5 --last 5
tradecraft-cli compute rsi BTCUSDT --tf 1h --json
tradecraft-cli screener stocks --sort changePct --limit 10
tradecraft-cli scan BTCUSDT ETHUSDT SOLUSDT --indicator rsi=rsi,length=14 --rule 'rsi < 30'
tradecraft-cli alerts add BTCUSDT --tf 1h --when 'close crossesAbove 100000' --trigger oncePerBarClose --message 'BTC closed above 100k'
tradecraft-cli --connect http://127.0.0.1:3777 alerts rm 4fa2bc1d-e835-4441-a540-c9555a61461b
```

A backtest takes the strategy JSON from the README's [Strategy format](../README.md#strategy-format) section, the same JSON the tester's "Edit as JSON" shows. A whole `/api/backtest` request body works too; its `strategy` is used.

```bash
cat > ema-cross.json <<'EOF'
{
  "indicators": { "fast": { "id": "ema", "params": { "length": 9 } }, "slow": { "id": "ema", "params": { "length": 21 } } },
  "entryLong": [{ "left": "fast", "op": "crossesAbove", "right": "slow" }],
  "exitLong": [{ "left": "fast", "op": "crossesBelow", "right": "slow" }],
  "stopLossPct": 5, "feePct": 0.1, "slippagePct": 0.05
}
EOF
tradecraft-cli backtest BTCUSDT --strategy ema-cross.json --quant-checks
```

`scan --file` takes `{ "indicators": {...}, "rules": [...] }`, or a strategy file, whose `entryLong` rules are checked.

Rules on the command line are `left op right` with `>`, `<`, `>=`, `<=`, `crossesAbove`, `crossesBelow` or `crosses`: `'rsi < 30'`, `'close>100000'`, `'fast crossesAbove slow'`, `'macd.macd crosses 0'`. Quote them so the shell leaves `<` and `>` alone.

Exit codes: 0 when it worked, 1 when the operation failed (an unknown symbol, a source that's down, a strategy the tester refuses), 2 for a mistake on the command line.

## MCP server

`tradecraft-cli mcp` speaks MCP over stdio, built on the official Go SDK ([modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk)). Build the binary first, then register it with your agent using its full path.

**Claude Code:**

```bash
claude mcp add tradecraft -- /path/to/TradeCraft/bin/tradecraft-cli mcp
# or against the running app, so alerts go straight into it:
claude mcp add tradecraft -e TRADECRAFT_URL=http://127.0.0.1:3777 -- /path/to/TradeCraft/bin/tradecraft-cli mcp
```

If `tradecraft-cli` is on your `PATH` (say, after `go install ./cmd/tradecraft-cli`), `claude mcp add tradecraft -- tradecraft-cli mcp` is enough, but set `TRADECRAFT_ROOT` so it finds your data folder and custom indicators.

**Codex** (`~/.codex/config.toml`):

```toml
[mcp_servers.tradecraft]
command = "/path/to/TradeCraft/bin/tradecraft-cli"
args = ["mcp"]
```

**JSON config** (Claude Desktop's `claude_desktop_config.json`, Cursor's `.cursor/mcp.json`, a project's `.mcp.json`):

```json
{
  "mcpServers": {
    "tradecraft": {
      "command": "/path/to/TradeCraft/bin/tradecraft-cli",
      "args": ["mcp"],
      "env": { "TRADECRAFT_ROOT": "/path/to/TradeCraft" }
    }
  }
}
```

Add `"TRADECRAFT_URL": "http://127.0.0.1:3777"` to `env` to use the running app.

### Tools

| Tool | Does |
|---|---|
| `health` | Mode, folders, sources, feeds, alert count |
| `search_symbols`, `resolve_symbol` | Find a symbol; what a typed one means |
| `get_quotes` | Price, change and volume for up to 200 symbols |
| `get_candles` | Up to 1,000 bars (100 by default) as `columns` and `rows`, oldest first |
| `list_indicators` | Indicator ids, inputs and outputs, filtered by `query` |
| `compute_indicator` | An indicator's last values (30 rows by default, at most 500) on up to 5,000 bars |
| `backtest` | Stats, the last trades (20 by default) and, with `quantChecks`, the robustness gates. The strategy is a JSON object in the format above |
| `scan` | Rules on the latest bar of up to 150 symbols; `onlyPassing` returns just the matches |
| `screener` | Rows for crypto, stocks, ETFs or India, sorted, filtered and limited (30 by default) |
| `news`, `financials`, `calendar` | Headlines; statements and key stats; economic events, earnings or dividends |
| `alerts_list`, `alerts_add`, `alerts_remove` | The only tools that change anything. An alert only notifies |

Results are compact JSON. Times in bars, indicator rows and trades are UTC: `YYYY-MM-DD` for daily and longer bars, `YYYY-MM-DDTHH:MMZ` for intraday ones. A failed call comes back as a tool error with the reason, such as an unknown indicator input with the list of real ones.

The backtest and scan tools read their arguments as sent, so a strategy keeps its key order. That order decides which settings the quant checks vary, so the result matches the app's for the same JSON.

There's no tool for PTQ: an agent can't reach its kill switch, disarm a strategy or see your PTQ account through TradeCraft.
