# tradecraft-cli: the command line and the MCP server

`tradecraft-cli` does from a terminal what the app does in the browser, minus the charts: quotes, bars, indicators, backtests with the quant checks, scans, screeners, news, financials, calendars and alerts. `tradecraft-cli mcp` serves the same operations to AI agents (Claude Code, Codex, Cursor, anything that speaks MCP) as tools.

```bash
go build -o bin/tradecraft-cli ./cmd/tradecraft-cli
bin/tradecraft-cli quote BTCUSDT AAPL
```

Like the app, it reads data and runs research. Nothing in it places an order, arms a strategy or talks to PTQ.

## Headless or connected

**Headless** is the default. The CLI runs the app's own Go packages in its own process and uses the same data folder: `QT_DATA_DIR` if set, otherwise `data/` in the TradeCraft folder. Your data keys (`tradecraft-cli keys`), CSV imports, watchlists, alerts and `custom/*.js` indicators all apply. The app doesn't need to be running.

The TradeCraft folder is found in this order, the same rules as the desktop app and `tradecraft-server`:

1. `--root DIR` or `TRADECRAFT_ROOT`: a folder that exists, as the app's `-home`, and that TradeCraft can take: an empty one (an empty `custom/` in it is fine, one with scripts isn't), a checkout, a portable copy, or one whose `data/` TradeCraft wrote. Any other folder, such as another project's, isn't given a `data/` or its `custom/*.js` loaded: like a folder that doesn't exist, it stops the CLI with exit code 2.
2. A portable copy: `portable.txt`, or a `data` folder, beside the binary.
3. The checkout the binary sits in, so `bin/tradecraft-cli` uses its own checkout wherever you start it. An AI agent starts the MCP server from whatever project it has open, and that project must not stand in for TradeCraft.
4. The checkout holding the working directory (for `go run ./cmd/tradecraft-cli` inside the repo).
5. The installed home in your user's config folder: `~/Library/Application Support/TradeCraft` on macOS, `%AppData%\TradeCraft` on Windows, `~/.config/TradeCraft` on Linux. An installed TradeCraft app and a `tradecraft-cli` from a release archive share it, and its lock.

A folder counts as a checkout only when it has a `go.mod` declaring `module tradecraft` next to `web/embed.go`; a `web/index.html` alone isn't enough, so another project's folder is never used. `QT_DATA_DIR` replaces the data folder whichever rule found the home.

The bar cache of an installed home is in the OS's cache folder (`~/Library/Caches/TradeCraft`, `%LocalAppData%\TradeCraft`, `~/.cache/TradeCraft`); every other home keeps it in `data/cache`.

**Connected** mode talks to a running TradeCraft over its [local HTTP API](api.md):

```bash
tradecraft-cli --connect http://127.0.0.1:3777 alerts list
export TRADECRAFT_URL=http://127.0.0.1:3777   # the same, for every command
tradecraft-cli --headless quote BTCUSDT        # ignore TRADECRAFT_URL this once
```

A TradeCraft started with `-host 0.0.0.0` on another machine answers `--connect` only as it answers a browser that isn't paired, so run the CLI on the machine TradeCraft runs on.

Both modes give the same answers. `compute` always runs the indicator in the CLI's process (the HTTP API has no route for it), on bars from whichever side you picked.

`QT_OFFLINE=1` serves the bundled test data instead of the network, as it does for the app.

### Alerts while the app is running

The running app keeps its alerts in memory and saves the whole list on every change, so an alert written into `data/alerts.json` underneath it would be lost at its next save. A headless `alerts add` or `alerts rm` therefore checks first whether a TradeCraft app is running on the same data folder, and if one is, sends the change to that app over its API. The CLI tells you which happened on stderr: "Added through the TradeCraft app running at http://127.0.0.1:3777" or "Saved to …/alerts.json. No TradeCraft app was running on this data folder".

The CLI finds the app this way: when the app starts, it writes `tradecraft-app.json` into its data folder with its pid, port and URL, and removes the file when it stops. The CLI trusts the file only when that pid is alive and the URL answers `/api/health` as TradeCraft with the same data folder, so a file left by a crash is ignored. Without a usable file, it asks `/api/health` on ports 3777 to 3797 (and on `PORT` and the 20 ports after it, when `PORT` is set).

With no app running, the CLI takes the data folder's lock, `tradecraft.lock`, changes `alerts.json` and frees the lock again. The app holds the same lock for as long as it runs (flock on macOS and Linux, LockFileEx on Windows). So several CLI runs and MCP servers adding alerts at once keep every alert, and an app that starts in the middle of a change waits for it and then reads the file.

When something else holds the lock, the CLI tries again for up to 3 seconds. If the holder turns out to be an app that has just started, the change goes to that app. If the lock isn't freed and no app answers, the command fails with "another TradeCraft process holds …/tradecraft.lock and doesn't answer, so the alert was not saved", and `alerts.json` stays as it was. An app from before `tradecraft.lock` doesn't hold it; if one is running and doesn't answer, the error names its address instead. The CLI also takes `alerts.json.lock`, the only lock that a `tradecraft-cli` from before `tradecraft.lock` knows.

## Commands

Every command prints a table by default. Add `--json` for JSON; for most commands that's the HTTP API's reply exactly. `tradecraft-cli help <command>` lists a command's flags. Flags can go before or after the arguments.

| Command | What it does |
|---|---|
| `health` | Mode, folders, your feeds, active alerts, custom indicators, which sources answered |
| `search <query>` | Up to 30 matching symbols |
| `resolve <symbol>...` | What a typed symbol means: `btc` is `BINANCE:BTCUSDT` |
| `quote <symbol>...` | Price, day change and volume. Symbols can be separate or comma-separated. If any symbol can't be quoted, the others still print and the exit code is 1. Outside a US stock's regular hours the price and change are the regular session's, as the app's watchlist shows them, and an EXT HOURS column has the pre- or post-market trade with its change from the regular close ("337.67 -0.03% pre"); `--json` has it as `extPrice`, `extChangePct` and `session`. The command waits up to 8 seconds for a change that is still being worked out from the daily bars |
| `candles <symbol> [--tf 1D] [--limit 100] [--csv]` | OHLCV bars, oldest first; `--limit` is at least 1. `--csv` writes `time,open,high,low,close,volume` with Unix-second times, the format the app imports |
| `indicators [filter]` | Every indicator id with its inputs and defaults, and its output keys |
| `compute <indicator> <symbol> [--tf] [--param k=v] [--bars 500] [--last 20]` | Runs an indicator on a symbol and shows the last rows, with the close and any markers |
| `backtest <symbol> --strategy FILE [--tf] [--limit 1500] [--quant-checks] [--trades 10]` | The strategy tester. `--strategy -` reads the JSON from stdin |
| `scan <symbol>... (--rule 'L OP R' \| --file FILE) [--indicator key=id,k=v] [--tf]` | Checks rules on each symbol's latest bar. Up to 150 symbols |
| `screener <crypto\|stocks\|etf\|india> [--sort COL] [--asc] [--filter TEXT] [--limit N]` | Screener rows; sort by `changePct`, `volume`, `price` or `marketCap`. The table shows 25 rows by default, `--json` every row; with `--limit` it says on stderr how many were left out |
| `news <symbol> [--limit 10]` | Headlines for a coin or US stock |
| `financials <symbol> [--quarterly]` | Key stats and statements for a US company; market stats for a coin |
| `calendar [economic\|earnings\|dividends] [--impact High] [--days 5]` | This week's economic events, or US earnings and dividends for the next trading days |
| `alerts list` / `alerts log` | Your alerts, or the last times one fired |
| `alerts add <symbol> --when 'L OP R' [--tf 1m] [--trigger once] [--message] [--webhook]` | Adds an alert. Repeat `--when` for up to 5 conditions; `--match any` fires on any of them; `--watchlist NAME` instead of a symbol watches a whole list; `--file` takes the JSON body `POST /api/alerts` takes |
| `alerts rm <id>...` | Deletes alerts |
| `pairing` / `pairing revoke <id>` / `pairing revoke all` / `pairing resume` / `pairing host-code` | The code that pairs a browser on another machine with a TradeCraft started with `-host 0.0.0.0`, the paired browsers and any pause after wrong codes; revoke unpairs them, resume lifts the pauses. `host-code` prints the host code of a server started with `-host-pairing`, which pairs this computer's own browser as the host (`tradecraft-server pairing host-code` does the same, and in Docker runs with `docker exec`). It asks the app on this data folder; with none running it lists and changes `pairing.json` under the folder's lock. Not an MCP tool |
| `keys list` / `keys set <source>` / `keys remove <source>` / `keys test <source>` / `keys login <source>` | Your own data keys: which are set (masked), whether they work and where they are from. `set` asks for the key without showing it, or reads standard input when that isn't a terminal: one line per field, in the order `keys list --json` has them, an empty line to leave one as it is. A key is never an argument. `login` is the daily login of Upstox and Angel One. The same as `tradecraft keys`. `set` says where the key was stored. They go to the app that holds the data folder's lock, at the address it recorded there, and never to another program that answers on TradeCraft's port; without such an app, `set`, `remove` and `login` write under the lock. With `--connect`, `set` and `login` work only when that address is this app's. Not an MCP tool |
| `mcp` | Runs the MCP server on stdin and stdout |
| `version` (or `--version`) | The version and the commit it was built from: `tradecraft-cli 0.1.0 (a1b2c3d4e5f6)`, or `0.1.0-dev` from a build without the release's flags |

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

Indicator ids with a colon work in `--indicator`: `--indicator ts=custom:trend-signals,fast=5` (or `ts=custom:trend-signals:fast=5`). Indicator inputs are checked against the indicator's own definition before it runs: `--param length=abc` or `--param length=-5` is refused with the input's type and range.

Exit codes: 0 when it worked, 1 when the operation failed (an unknown symbol, a source that's down, a strategy the tester refuses, a quote that failed for any symbol), 2 for a mistake on the command line, including a bad flag value (`--limit abc`, `--limit 0`, `--param length`, `--param length=abc`, a rule or indicator that doesn't parse).

## MCP server

`tradecraft-cli mcp` speaks MCP over stdio, built on the official Go SDK ([modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk)). Build the binary first, then register it with your agent using its full path.

**Claude Code:**

```bash
claude mcp add tradecraft -- /path/to/TradeCraft/bin/tradecraft-cli mcp
# or against the running app for everything:
claude mcp add tradecraft -e TRADECRAFT_URL=http://127.0.0.1:3777 -- /path/to/TradeCraft/bin/tradecraft-cli mcp
```

If `tradecraft-cli` is on your `PATH` (say, after `go install ./cmd/tradecraft-cli`), it uses the installed home. To use a checkout's folder instead, set `TRADECRAFT_ROOT` to it.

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

Add `"TRADECRAFT_URL": "http://127.0.0.1:3777"` to `env` to use the running app for everything. Without it, alert changes still reach a running app on the same data folder (see [Alerts while the app is running](#alerts-while-the-app-is-running)).

### Tools

| Tool | Does |
|---|---|
| `health` | Mode, folders, sources, feeds, alert count |
| `search_symbols`, `resolve_symbol` | Find a symbol; what a typed one means |
| `get_quotes` | Price, change and volume for up to 200 symbols; outside a US stock's regular hours also `extPrice`, `extChangePct` and `session` (the pre- or post-market trade), as `quote --json` |
| `get_candles` | Up to 1,000 bars (100 by default) as `columns` and `rows`, oldest first. A larger `limit` returns the last 1,000 with `"truncated": true` |
| `list_indicators` | Indicator ids, inputs and outputs, filtered by `query` |
| `compute_indicator` | An indicator's last values (30 rows by default, at most 500) on up to 5,000 bars |
| `backtest` | Stats, the last trades (20 by default, at most 200) and, with `quantChecks`, the robustness gates. The strategy is a JSON object in the format above |
| `scan` | Rules on the latest bar of up to 150 symbols; `onlyPassing` returns just the matches |
| `screener` | Rows for crypto, stocks, ETFs or India, sorted, filtered and limited (30 by default, at most 200) |
| `news`, `financials`, `calendar` | Headlines; statements and key stats; economic events, earnings or dividends (100 rows by default, at most 200) |
| `alerts_list`, `alerts_add`, `alerts_remove` | The only tools that change anything. An alert only notifies. `alerts_add` takes no webhook unless you opt in (below) |

Results are compact JSON and capped to fit in an agent's context: when a cap cut rows, the result has `"truncated": true` and the total it was cut from (`total` for screener and calendar rows, `totalTrades` for a backtest). Times in bars, indicator rows and trades are UTC: `YYYY-MM-DD` for daily and longer bars, `YYYY-MM-DDTHH:MMZ` for intraday ones. A failed call comes back as a tool error with the reason, such as an unknown indicator input with the list of real ones.

The backtest, scan and alerts_add tools read their arguments as sent, so a strategy keeps its key order. That order decides which settings the quant checks vary, so the result matches the app's for the same JSON. Their arguments are still checked against the tool's schema first: a scan without rules, a backtest without a strategy or an alert without conditions is an error, not an empty answer. compute_indicator checks each input against the indicator's type, range and options.

The server's stdout carries only the protocol. Custom indicators' `console.log` output goes to stderr, where MCP clients keep the server's log.

### Webhooks

An alert's webhook makes the app send a POST to a URL whenever the alert fires. Over MCP that would let an agent, or text it read in a news item, point the app at any address, including the app's own API on `127.0.0.1`. So `alerts_add` has no `webhook` field and refuses one, unless you start the server with `TRADECRAFT_MCP_ALLOW_WEBHOOKS=1`:

```bash
claude mcp add tradecraft -e TRADECRAFT_MCP_ALLOW_WEBHOOKS=1 -- /path/to/TradeCraft/bin/tradecraft-cli mcp
```

Even then, a webhook must be a public `http(s)` URL: loopback, private (10/8, 172.16/12, 192.168/16, fc00::/7), link-local (169.254/16, fe80::/10), carrier-grade NAT (100.64/10), unspecified and multicast addresses are refused, by IP or by what the host name resolves to. The check runs when the alert is added; the app resolves the name again when it fires. The command line's `alerts add --webhook` and the app's own alert dialog are unchanged.

There's no tool for PTQ: an agent can't reach its kill switch, disarm a strategy or see your PTQ account through TradeCraft.
