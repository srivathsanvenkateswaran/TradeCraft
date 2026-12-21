# Local API: drive TradeCraft from your own code

Everything the app does goes through a small HTTP API on your own computer, so your scripts can use it too: pull bars and quotes, run backtests with the quant checks, and set alerts that call your webhook. Working examples in Python and Rust are in [`examples/`](../examples).

- **Address:** `http://127.0.0.1:3777` (or the port TradeCraft printed when it started). `PORT=4000 ./start.sh` or `tradecraft -port 4000` picks one.
- **This computer, and paired browsers.** The server answers requests from this computer addressed to `localhost`, `127.0.0.1` or `[::1]`. Started with `-host 0.0.0.0`, it also answers browsers on other machines once they are paired (README, "Open it from another machine"); any other request gets `401` with `{ "error": "..." }`, or a redirect to `/pair` for a page. A request over HTTP/1.0, or one that carries a proxy's header (`X-Forwarded-*`, `X-Real-IP`, `Forwarded`, `Via` and the like), counts as one from another machine. Started with `-host-pairing` as well, the browser paired with the host code counts as this computer, wherever it connects from (README, "Run it on a server or in Docker").
- **Pages, not API.** `/app` is the page a browser opens. In a server built with the page's program, `GET /` answers `302` to `/app` with the same query, and a TradingView path such as `/chart/<id>/` or `/screener/` answers `302` to the same path under `/app`; in one built without it, `/` is the classic page and those paths aren't sent on. `data/tradecraft-app.json` says which with `"app": true`. `/classic` is the deprecated classic page, for this release; `/classic/` answers `302` to `/classic`. None of them is an API route: scripts use `/api/...` on the address above.
- **This computer only.** A paired browser gets `403` for stopping the server, pairing, entering or removing data keys, `POST` and `DELETE /api/custom`, `POST /api/import/signal`, an alert's `webhook`, `POST /api/webhook-test`, and PTQ's check, kill switch and disarm.
- **Writes need one header.** Every `POST`, `PUT`, `PATCH` and `DELETE` carries `x-qt: 1`. Reads need nothing. A request that a browser marks as sent by another website's page (`Sec-Fetch-Site: cross-site`) gets `403`, reads too.
- **JSON in and out.** Errors come back as `{ "error": "..." }` with a 4xx or 5xx status.
- **Times** are Unix seconds (UTC). Symbols are `EXCHANGE:TICKER` like the app's search (`BINANCE:BTCUSDT`, `US:AAPL`, `FX:EURUSD`, `CME:NQ1!`), and plain tickers (`btc`, `aapl`) are resolved for you.
- **Timeframes:** `1m`, `5m`, `15m`, `1h`, `4h`, `1D`, `1W`, `1M`, and custom ones like `7m`, `2h`, `3D`.

The API reads data and runs research. Placing real orders isn't part of it; that's what PTQ is for (see Works with PTQ in the README).

## Market data

| Request | Returns |
|---|---|
| `GET /api/health` | `{ ok, app, version, root, dataDir, dataDirId, drawingsBySymbol, drawingsRev, layoutsById, stateChanges, patchNumbers, providers, feeds, alerts }`: is it running, its folders, which sources answer, which of your own keys are set. `root` and `dataDir` are left out for a paired browser. `dataDirId` is a hash of the data folder's path, which stays the same when TradeCraft is started again on that folder. `drawingsBySymbol` is true when saving one symbol's drawings leaves those of the others. `drawingsRev` is true when `PATCH /api/state` takes `?drawingsRev=`, `layoutsById` when saving one layout leaves the others, `stateChanges` when it takes `settingsChanged`, `panesChanged` and `layoutsFrom`, and `patchNumbers` when it takes `settingsKeysChanged`, `listsChanged` and numbered requests (`?n=`; see Saved charts, lists and drawings) |
| `GET /api/resolve?symbol=btc` | `{ id, exchange, ticker }`: what a typed symbol means |
| `GET /api/search?q=apple` | Up to 30 `{ symbol, name, type, exchange }` matches |
| `GET /api/spread?symbol=BTCUSDT` | `{ symbol, bid, ask, spreadPct, source }`: the live bid and ask, for crypto only (Binance, Bybit, BloFin, Coinbase, Kraken). `?symbols=a,b,c` answers several at once as `{ "BINANCE:BTCUSDT": { symbol, bid, ask, spreadPct, source }, "US:AAPL": { …, error } }`, Binance's spot symbols in one request to Binance. An answer is shared for 2 s: requests in that time, from any window or tab, get it again, and one asked for while its answer is on the way waits for it. A paper fill asks the exchange itself |
| `GET /api/candles?symbol=BTCUSDT&tf=1h&limit=500` | `{ symbol, tf, provider, candles: [{ time, open, high, low, close, volume }], notes }`, oldest first. `limit` is 10 to 20000 (default 1500). `late` is there when the bars are built from shorter ones that don't open on the hour: a US stock's 4h bar of 12:00 UTC has prices to 16:30, so `late` is 1800 seconds. A chart that no source could load is a 502 `{ error, tried }`: `error` is the sentence it always was, and `tried` lists each source asked and each one of the symbol's market that has no key, in the order they are asked, as `{ source, id, why, noKey? }` (`why` in plain words, such as `no such symbol` or `not set`; `noKey` is true for a source that only lacks its key). A symbol whose one source has no key (`FRED:`, `OANDA:`) is a 400 with the same `tried`. With `days=1` the answer also has `days`, the exchange's trading days among the bars and for two months after them, `[{ from, date, open?, close? }]`: bars from `from` on are in `date`, and `open` and `close` are the regular session where there is one before and after it (US stocks). It isn't there when the days are UTC's. Daily and longer bars have `closes` instead, when each bar's last session closes, 0 where that isn't known |
| `GET /api/candles?symbol=US:AAPL&tf=5m&limit=500&eth=1` | The same with the pre- and post-market bars, TradingView's "Extended trading hours": for bars within the day of an exchange that has those sessions (US stocks, 04:00 to 20:00 New York), from Yahoo, or Alpaca or Massive with your key. For any other symbol or interval `eth=1` changes nothing, and it goes with `end` too |
| `GET /api/candles?symbol=BTCUSDT&tf=1h&limit=500&end=1600000000` | The same for the bars that opened before `end` (seconds since 1970; 0 or a time after now is now), for replay and compare. `reached` is true when the source ran out before `limit`, so no bars and `reached` is an end before the symbol's first bar. A symbol whose sources can't give older bars (Kraken, BloFin, Nasdaq, Deriv) is a 422 `{ error, noHistory: true }`; an `end` that isn't a whole number of seconds is a 400. [data-sources.md](data-sources.md) has how far back each source goes |
| `GET /api/quotes?symbols=BTCUSDT,AAPL` | `{ "BINANCE:BTCUSDT": { price, changePct, volume, prevClose?, extPrice?, extChangePct?, session?, status?, market? }, ... }`, up to 200 symbols. `prevClose` is the close the day's change is from, when the source gives one. Outside a US stock's regular hours (pre-market, after hours, and closed after them) `price` and `changePct` are still the regular session's close and its change, as TradingView's watchlist shows them, and the last trade outside the session is `extPrice`, with `extChangePct` its change from that close and `session` `"pre"` or `"post"`; a regular-hours quote has none of the three. `status` is Nasdaq's market status where it sent one. `market` is what the paper account's session tables say a US stock's market is doing (`"open"`, `"pre"`, `"post"` or `"closed"`), which decides what a paper order does; Nasdaq's `status` can lag it by seconds at a session's change. The regular change of such a quote is from the symbol's own daily bars (the chart's), so it agrees with a 1D legend on an ex-dividend day too; while those bars are being asked for, the first time, `changePct` is `null`. A quote whose source says how current it is has `fresh` too, as `/api/candles` has `freshness`: `{ kind, delayMin?, venue?, source?, reason?, fix? }`, where `kind` is `live`, `live-partial`, `delayed`, `eod`, `indicative`, `not-exchange`, `unknown-delay` or `stand-in` and `fix` is the id of a provider whose key would make it better. A symbol without a price is `{ error }` |
| `GET /api/screener?universe=crypto` | Screener rows for `crypto`, `stocks` or `etf` |
| `GET /api/calendar` | This week's economic events |
| `GET /api/earnings?days=5`, `GET /api/dividends?days=5` | US earnings and dividends for the next trading days |
| `GET /api/news?symbol=AAPL` | Headlines |
| `GET /api/indicators` | Every indicator id with its inputs (key, type, default) and output keys |
| `GET /api/indicators/custom` | Your own indicators with their whole definitions: group, inputs with labels and limits, outputs with colours |
| `POST /api/indicators/compute` | Body: `{ id, params, symbol, tf, bars: [[time, open, high, low, close, volume]] }`, at most 50000 bars. `tf` is the interval of the chart the bars are from (`1h`), which the indicator gets as `ta.interval`; without it, it has none. `symbol` is whose bars they are (`US:AAPL`), for the trading days of `ta.compute('vwap', bars)` and the like; without it the days are UTC's. A price that is `null` is a missing value. Returns the indicator's values per bar by output key, `null` where there is none. Only for your own indicators (`custom:...`) |
| `GET /api/financials?symbol=AAPL&frequency=annual` | Income statement, balance sheet, cash flow and ratios |

`provider` and `notes` say where the bars came from (and whether they're delayed), the same text the chart shows.

### Every panel's data

The routes the desktop app's and `/app`'s panels read (`market.Source`). Each answer has `fresh`, how current
it is and which source served it, and when it is empty or partial `missing`: `{ what, why, provider?, until? }`,
where `provider` is the source whose free key would fill it and `until` when a resting source comes back. A
source that rests or fails is passed over and the next one in its chain serves. Times are RFC 3339 or
YYYY-MM-DD; the chart's events take UTC seconds. Lists are comma-separated. The routes above answer as before.

| Request | Returns |
|---|---|
| `GET /api/details?symbol=AAPL` | `{ symbol, name, exchange, type, currency, sector, industry, price, change, changePct, volume, avgVolume30, status, nextChange, stats: [{ name, value, num, unit }], fresh, missing?, attribution? }`. `status` is `Open`, `PreMarket`, `PostMarket`, `Closed`, `Holiday` or `Unknown` |
| `GET /api/news/list?symbol=AAPL&category=&before=&limit=30` | `{ items: [{ id, title, summary, source, url, time, symbols }], fresh, missing? }`. Without `symbol`, a `category`: `general`, `forex`, `merger` (Finnhub's, with its key) or `crypto` |
| `GET /api/calendars/{kind}?from=&to=&countries=US,IN&minImpact=2&symbols=` | `{ rows: [{ time, country, title, symbol, impact, actual, forecast, previous, epsEstimate, epsActual, revenueEstimate, revenueActual, amount, exDate, payDate, price, shares }], fresh, missing? }` for `economic`, `earnings`, `dividends` or `ipo`; the user's week by default, 31 days at most, 1990 to two years ahead. A row with `allDay` has a date and no time: `time` is that date at midnight UTC |
| `POST /api/screen` | Body: `{ market, filters: [{ column, op, value, value2, text, rules }], columns, sort, desc, offset, limit }`, at most 64 KB. `market` is `us`, `us-etf`, `india` or `crypto-pairs`; `op` is `>`, `>=`, `<`, `<=`, `=`, `!=`, `between`, or `is` for a text column; `rules` is the custom condition, `{ indicators, rules }` as `POST /api/scan` takes them. Returns `{ columns: [{ id, title, unit, kind }], rows: [{ symbol, name, values, texts }], total, fresh, missing? }`; `limit` is 100 by default and 1000 at most. At most three filters are custom conditions, each with up to 50 indicators and 200 conditions; a screen with one waits for room as a scan does, and a paired browser's ends after two minutes. A column may have a `note` on how it differs from TradingView's |
| `GET /api/heatmap?market=us&sizeBy=&colorBy=` | `{ tiles: [{ symbol, name, group, size, change, price? }], fresh, missing?, attribution? }` for `us`, `india` or `crypto` |
| `GET /api/metrics?symbol=AAPL` | `[{ id, name, category, unit }]`: the figures a US company's chart can draw |
| `GET /api/metrics/series?symbol=AAPL&metric=total_revenue&period=FQ` | `{ metric, period, points: [{ time, value, label, derived? }], fresh, missing? }`, `period` `FQ` (the default), `FY` or `TTM`, each point at the date its report was filed; `derived` marks a fourth quarter worked out from its year |
| `GET /api/financials/v2?symbol=AAPL&period=FY` | `{ symbol, statements: [{ name, period, columns, rows: [{ metric, values, key? }] }], stats, fresh, missing?, attribution?, note? }`, `period` `FY` or `FQ`. `columns` run newest first; the income statement and the cash flow may start with `"TTM"`, the trailing twelve months (the newest four quarters summed, flows and EPS only; not for Finnhub's quarters, which are as filed, nor in FMP's annual view). `key` marks a main line, which the financials page shows with its change from a year before. EBIT is operating income, and EBITDA and `free_cash_flow` are worked out where the source has their inputs. `note` says when the quarters are as filed (Finnhub's) |
| `GET /api/chart-events?symbol=AAPL&from=&to=&kinds=earnings,dividend` | `[{ kind, time, title, detail, url, impact, value }]`, oldest first: `earnings`, `dividend`, `split`, `economic`, `headline`; every kind without `kinds` |
| `GET /api/chart-dividends?symbol=AAPL` | `[{ kind, time, title, detail, value }]`, oldest first: the dividends and splits ADJ adjusts by. A dividend's `value` is its amount adjusted for the splits after it, from Yahoo or Tiingo only; the chart's marks may also have Nasdaq's amounts as paid. A 502 with `tried` when no such source answered |

## Backtests

`POST /api/backtest` runs the strategy tester on the server. The strategy is the same JSON the tester's "Edit as JSON" shows (the README's Strategy format section):

```json
{
  "symbol": "BTCUSDT",
  "tf": "1D",
  "limit": 1500,
  "strategy": {
    "indicators": { "fast": { "id": "ema", "params": { "length": 9 } }, "slow": { "id": "ema", "params": { "length": 21 } } },
    "entryLong": [{ "left": "fast", "op": "crossesAbove", "right": "slow" }],
    "exitLong": [{ "left": "fast", "op": "crossesBelow", "right": "slow" }],
    "feePct": 0.1, "slippagePct": 0.05
  },
  "quantChecks": true,
  "equity": false
}
```

It returns `{ symbol, tf, provider, bars, from, to, stats, trades, openTrade }`:

- `stats`: `netProfit` and `netProfitPct` (the closed trades', TradingView's Net profit), `openPnl`, `totalPnl` and `totalPnlPct` (net profit plus the open trade's P&L, TradingView's Total PnL), `buyHoldPct`, `maxDrawdownPct`, `totalTrades`, `winRatePct`, `profitFactor`, `sharpe`, `sortino`, `avgTradePct`, `exposurePct` and more.
- `trades`: `[{ side, entryTime, exitTime, entryPrice, exitPrice, qty, pnl, pnlPct, bars, entryReason, exitReason, pointValue }]`, the closed trades. A reversal's exit reason is the name of the entry that reversed it. `pnl` is in the symbol's currency. On a futures symbol `qty` is whole contracts and `pointValue` is the contract's (50 on `CME_MINI:ES1!`, 1,000 on `NYMEX:CL1!`): a side's value is `qty × price × pointValue`, and `pnl` and the stats count it. Other symbols leave `pointValue` out (it is 1) and may have fractional `qty`.
- `stats.unfilled` (only when there are some): on a futures symbol, how many signal bars asked for an entry that wasn't filled because one contract was worth more than the order size (TradingView truncates its size to whole contracts). It counts bars, not trades: a condition that stays true asks again on every bar while flat. `stats.feesAndSlippage` ends with the point value on a futures symbol (`", 50 a point"`), or with `", point value unknown, counted as 1"` for a contract TradeCraft has no multiplier for (an unknown root, or any `!` or `=F` ticker on an exchange outside its table, such as `CBOE:VX1!`).
- `openTrade`: the position still open after the last bar, or `null`, in the same shape: its exit is the last bar's close, with the exit's commission and no slippage, and its `exitReason` is empty. It isn't counted in `totalTrades`, the win rate or the averages.
- `equity` (when you send `"equity": true`): `[{ time, value }]` per bar.
- `quantChecks` (when you send `"quantChecks": true`): `{ passed, total, gates: [{ label, value, pass }], walkForward, monteCarlo }`. The same walk-forward, overfitting, deflated Sharpe, cost stress, nearby settings and Monte Carlo checks as the tester's gold box.

A strategy has at most 50 indicators and 200 conditions, and so has a scan. A built-in indicator's length counts up to the number of bars: a longer one has no value on any bar either way. A run ends when its client goes away. From paired browsers two run at once and one gets `503` after two minutes, the wait included.

`POST /api/scan` checks rules on the latest bar of many symbols at once: `{ symbols: [...], tf, indicators, rules: [{ left, op, right }] }` returns `[{ symbol, pass, passes, close }]`, or `{ symbol, error }` for a symbol that can't be checked. Each symbol is checked on as many bars as the rules' indicators need, as an alert is (see Alerts and webhooks).

Indicator ids are the built-in ones (`ema`, `rsi`, `macd`, `bb`...) and your own (`custom:<file name>`). `GET /api/indicators` lists every one with its inputs and outputs.

## Your own data files

| Request | Does |
|---|---|
| `POST /api/import/bars?name=NAME` | Body: an OHLCV CSV. Saves it and returns `{ symbol: "CSV:NAME", bars, tf, from, to }`. Chart or backtest it as `CSV:NAME` on its own timeframe or longer |
| `POST /api/import/signal?name=NAME` | Body: a `time, position` CSV (1, 0, -1). Returns `{ id, strategy }`: send that `strategy` to `/api/backtest` with the bars it was made on. From this computer only: the file becomes a custom indicator |
| `GET /api/imports` | Your imported bar files |

A bar file can be 300 MB and a signal file 100 MB (`413`). `data/imports` takes up to 500 files and 2 GB (`413`), one file is imported at a time (`429` while another is), and an upload that sends nothing for a minute ends.

The README's "Your own data files" section has the column and time formats.

## Pairing

These answer requests from this computer only (`403` otherwise). `tradecraft-cli pairing` uses them.

| Request | Does |
|---|---|
| `GET /api/pairing` | `{ code, until, browsers, pausedUntil, pausedAddresses }`: the code that pairs the next browser on another machine (a new one is made when there is none), the paired browsers, each `{ id, name, address, paired, lastSeen, host }` (`host` is there, `true`, for one paired with the host code), and the pauses after wrong codes: `pausedUntil` for everyone, `pausedAddresses` as `{ address, until }` (each left out when there is none) |
| `POST /api/pairing/resume` | Lifts the pauses and forgets the wrong codes. `{ ok }` |
| `POST /api/pairing/host-code` | `{ code, until }`: the host code while it is good, or a new one, which the server also prints. `409` when the server wasn't started with `-host-pairing`. `tradecraft-server pairing host-code` uses it |
| `DELETE /api/pairing/browsers/<id>` | Unpairs that browser, or every one with `all`, and ends its open requests. `{ ok, revoked }`; `404` for an unknown id |

`/pair` is the pairing page itself: a form for a browser on another machine, and on this computer the code with the list of paired browsers. With `-host-pairing` this computer's page also shows the host code while one is good, or a button that makes one (`POST /pair/host-code`).

## Data keys

Your own keys for the sources that take one (README, "Your own data feed"). No answer has a key in it: a field comes back as `masked`, the first two and last four characters, or eight dots for one under 12 characters.

| Request | Does |
|---|---|
| `GET /api/sources` | `{ backend, host, rows }`. `backend` is where keys are kept: `keychain`, `credential-manager`, `secret-service` or `file`. `host` is whether the caller may enter keys. Each row is `{ id, name, group, adds, signUp, fields, state, message, until, usage, perKey, personalOnly, attribution, login }` |
| `PUT /api/sources/<id>` | Body `{ "fields": { "key": "..." } }`. Stores the fields given, tries the key with one request and returns the row. A key the source refuses is stored too, and its row says `refused`. `409` when an environment variable sets the field |
| `POST /api/sources/<id>/test` | Tries the stored key again and returns the row. From a paired browser a key that was refused, rests, worked within the last ten minutes or was tried within the last 30 seconds isn't asked again: the row has the last answer |
| `DELETE /api/sources/<id>` | Deletes the data the key fetched, then the key, and returns the row |
| `POST /api/sources/<id>/login` | A daily login. Upstox: `{}` returns `{ url, listening }`, the page to log in on (it has your app's API key, which Upstox takes there) and whether TradeCraft waits for the browser on `127.0.0.1:3790`, for ten minutes; `{ "paste": "..." }` takes the address the browser was sent to instead. Angel One: `{ "totp": "123456" }`. Both end with `{ row }` |
| `PUT /api/sources/sec/contact` | Body `{ "contact": "..." }`: what the SEC is told of who asks. An empty one stops asking the SEC |

- `fields`: `[{ name, label, secret, options, masked, from, env }]`. `from` is `env`, `store` (the credential store), `file` (`secrets.json`) or `feeds.json`, left out when the field isn't set; `env` is the variable that sets it. A field with `options` is a setting, shown as it is.
- `state`: `works`, `not-set`, `not-tested` (stored, and the source hasn't answered since TradeCraft started; `message` says why when it couldn't be asked), `refused`, `expired` (the daily login is over or missing) or `resting` (until `until`).
- `usage`: `{ today, month, limits: [{ n, per, what }] }`, `n` is the source's own number for `per` seconds, and `what` is one of `requests`, `bytes` and `symbols`.
- `login`: `{ kind, redirect, expires }`, `kind` being `browser` or `code`.

`PUT`, `DELETE` and `login` answer `403` to everything but the computer TradeCraft runs on, paired browsers included, because the key would cross the network as plain text. The event stream has a `sources` event when a login finished in the browser.

`/api/health` has `keyStore: { backend, error }`, with `error` when the store couldn't be read.

`DELETE /api/sources/{id}` deletes the bars that source fetched from the bar store (`data/cache/bars/<id>`) before it removes the key; when some can't be deleted yet (Windows, while another process reads one), the answer is a `500` that says so, and the next start deletes the rest. A `PUT` clears where the source's symbols were found to begin.

`/api/health` has `bars: { size, fill }` while the bar store is open: `size` in bytes, counted in whole 4 KB blocks, and `fill` the background fill's fetch under way, `[{ Symbol, Source, From, To, Done }]` with `From` and `To` in seconds since 1970 and `Done` from 0 to 1, or `null`.

## Alerts and webhooks

Alerts run inside the app, on the computer running TradeCraft, as long as it's running: each alert's symbol and interval is subscribed to the app's live streams, and an update of a symbol checks that symbol's alerts at once. Each stream keeps a window of its last bars, loaded when it starts, after a gap and when the app starts, and advanced by the updates, so a check asks the source for nothing.

| Request | Does |
|---|---|
| `GET /api/alerts` | Lists alerts |
| `POST /api/alerts` | Adds one (body below) and returns it with its `id` |
| `PATCH /api/alerts/<id>` | Changes fields, e.g. `{ "active": false }` |
| `DELETE /api/alerts/<id>` | Deletes it |
| `GET /api/alerts/log` | The last 500 times an alert fired or was turned off by its expiry. A fire of an alert without a message also has the `conditions` it fired on, with the alert's `match` and `indicators` when it has them, so that an entry keeps what fired after the alert is edited |
| `DELETE /api/alerts/log` | Empties that log (the app's Clear log). The alerts keep their counts and last fires. `{ ok }`. The stream has an `alert-log` event, `{ "cleared": true }`, so that every window and page empties its copy |
| `POST /api/alerts/check` | Checks every alert now, on its last bar, as earlier versions did every 15 seconds |
| `POST /api/webhook-test` | Body `{ "url": "..." }`. Sends a test message there, from this computer only, and returns `{ ok, status }`, with `redirectsTo` when the answer is a redirect |
| `GET /api/events` | A live stream (server-sent events) with an `alert` event each time one fires, and an `alert-log` event when the log was emptied. It also has the state's events and, for a client that subscribes, live prices (see Live prices) |

```json
{
  "symbol": "BINANCE:BTCUSDT", "tf": "1h",
  "conditions": [{ "left": "rsi", "op": "crossesAbove", "right": 70 }],
  "match": "all",
  "indicators": { "rsi": { "id": "rsi", "params": { "length": 14 } } },
  "trigger": "oncePerBarClose",
  "name": "BTC overbought",
  "expires": "2027-03-01T00:00:00.000Z",
  "notify": { "app": true, "toast": true, "sound": "chime", "soundSecs": 2, "webhook": "https://your-server.example/hook", "plainText": false },
  "message": "BTC RSI closed above 70"
}
```

- `op`: `>`, `<`, `>=`, `<=`, `crossesAbove`, `crossesBelow`, `crosses`, and TradingView's `enteringChannel`, `exitingChannel`, `insideChannel` and `outsideChannel` (the condition's `right` and `right2` bound the channel, in either order; its edges are inside), and `movingUp`, `movingDown`, `movingUpPct` and `movingDownPct` (by `right`, a value or a percentage, from the lowest or highest of the `bars` bars before). Up to 5 conditions, all of which must hold (`match: "all"`); an alert saved with `match: "any"` keeps it.
- Operands: a number, a price field (`close`, `open`, ...), an indicator under `indicators`, a drawn line `{ "line": { t1, p1, t2, p2, extend } }`, which with `"drawing": "<id>"` beside it follows that drawing's saved points at each check (the drawing's points in the symbol's own drawings, a layout's or a chart's, the saved copy and not a draft; a drawing that is gone leaves the last line), a compare symbol's price `{ "symbol": "US:MSFT", "field": "close" }`, whose bars are subscribed beside the alert's own, and a valuation metric `{ "financial": "price_earnings", "period": "TTM" }` (`period` is `FQ`, `FY` or `TTM`), on a stock only, stepping at report dates. The metrics are `market_cap`, `price_earnings`, `price_earnings_growth`, `price_book`, `price_tangible_book`, `price_sales`, `price_cash_flow`, `price_free_cash_flow`, `dividend_yield`, `buyback_yield` and `earnings_yield`; statement lines take no alert. Of these the app's company data (`/api/metrics/series`) gives P/E and the earnings yield today, worked out on each bar from the close and the trailing twelve months' diluted EPS that SEC EDGAR files (`earnings_per_share_diluted`, TTM whatever `period` says; no P/E where the EPS is 0 or less). An alert on one of the others is refused when it is added or edited to use it, with the reason; one saved before still loads and has `error` saying why, as does an alert on a symbol without those figures. Earnings alerts read the earnings calendar (`/api/calendars/earnings`).
- Earnings: a condition `{ "figure": "eps" | "revenue", "when": "published" | "beats" | "misses" | "greater" | "less", "value": N }` fires when the report is published (`beats` and `misses` by at least N % against the estimate, `greater` and `less` than N). It is the alert's only condition, on one symbol listed on NYSE, NASDAQ or AMEX, and `expires` is `"nextReport"` (turned off after that report) or `null` (never).
- `trigger`: `once` (then it switches off, `stopReason: "triggered"`), `oncePerBar`, `oncePerBarClose`, or `oncePerMinute` (TradingView's Once Per Minute, and its Every Time for a price alert; a price alert's fires once in a clock minute at most, as measured, and another alert's 60 s apart at least). A price alert, one condition of `close` against a number, takes `once` and `oncePerMinute` only: the other two are refused, as TradingView offers them only for alerts that go by an interval. A check covers the bars that closed since the last bar it was checked on (`checkedTo`, and `checkedToBySymbol` for a watchlist alert) and the bar forming: after a gap, a wake from sleep or a restart, the missed bars are checked, and a crossing among them fires once at most, on the bar it happened on. Only bars that closed in the last day count, as TradingView fires nothing older. Restarting an alert, or giving it another interval, symbol or watchlist, checks it from then on, not on the bars from while it was off or elsewhere, and a symbol taken off a watchlist and put back is checked from when it came back. A watchlist alert checks the first 500 symbols of its list. A price alert with `crosses`, `crossesAbove`, `crossesBelow`, `enteringChannel` or `exitingChannel` goes from one price to the next instead of from one bar's close to the next: it fires on the update whose price is on the other side of the level from the last price it saw (a price at the level exactly is on neither side, so touching it and going back fires nothing), and its event's `price` and `barTime` are that price and the bar it came in. A new or edited one starts from the forming bar's open on a `1m` alert (as TradingView's starts from the minute's open) and from its first price on a longer interval; after a restart it starts from the close of its `checkedTo` bar.
- `expires`: when the alert turns itself off (`active: false`, `stopReason: "expired"`, and a line in the alert log), or `null` for never. A watchlist alert can't be open-ended. Restarting an expired alert (`{ "active": true }`) clears `stopReason`; if `expires` is still past, the next check stops it again. An alert over a year old that hasn't fired or been edited (`editedAt`, set by every change) for a year is turned off with `stopReason: "stale"`.
- `name`: the alert's name. `editedAt` is the server's.
- `watchlist`: send the name of one of your watchlists instead of `symbol` and the alert checks every symbol on it. `once` then means once per symbol, and each event's `symbol` says which one fired.
- `notify`: how a fire is told: `app`, `toast`, `sound` and `soundSecs` are the apps', and `webhook` and `plainText` the server's. `soundSecs` is how long the sound plays, a number from 0 to 60 (0 plays it once); anything else is a `400`. With `plainText` the webhook gets the alert's message alone (its conditions in words when it has none) with `Content-Type: text/plain`. The top-level `webhook`, which earlier versions write, is used when `notify.webhook` is empty.
- Write before sending: when an alert fires, its new state is saved to `alerts.json`, then its event to the alert log with `webhook: "pending"`, and only then is the webhook sent and the event told. A webhook is sent at most once: if TradeCraft stops between saving and sending, the next start marks it `not sent: TradeCraft stopped before sending it` and doesn't send it. Each event has `fresh` when the price that fired it is marked (delayed, for one).
- `webhook`: when it fires, the app POSTs JSON to this URL. Discord, Slack and Telegram URLs get their own message format; any other URL gets `{ text, alert, event }`, where `event` is `{ alertId, symbol, tf, text, price, barTime, at }`. That's the hook for your own code: point it at a small server of yours and act on the alert there. A redirect isn't followed and counts as a failure, so give the final address: TradeCraft's log on this computer names the server it leads to, and `POST /api/webhook-test` the whole address. Only this computer sets or changes it, and `notify.webhook` and `notify.plainText` alike (a paired browser's `notify` keeps the host's two, also when it sends `null`): from a paired browser another address is `403`, an edit leaves the alert's webhook as it is, and `webhook` reads `set on the host` in the answers. A paired browser can change everything else of an alert that has a webhook: when it fires, its `message`, `symbol`, conditions and any other field, and it can make it fire again. So code that acts on these messages shouldn't trust more than it would trust everyone you paired.
- Pace: one webhook address gets up to 150 messages at once and then one every 2 seconds, three times over: once from the alerts made or last edited on this computer, once from those of them that check a watchlist (a paired browser can make a watchlist as long as it likes), and once from the alerts that a paired browser made or last edited. Only the server marks the last kind, with `pairedEdit: true`: a paired browser's add or edit sets it whatever the body says, and an edit on this computer removes it. Stopping or restarting an alert (`active`, with `lastBar` null and `lastBars` empty) leaves the mark as it is, from either side. To take the mark off, edit the alert from this computer, for example `PATCH /api/alerts/<id>` with its `message`. A message over the pace isn't sent: `webhook` in the alert log reads `held back`, with the reason on the first one, and TradeCraft's log on this computer has the reason too, once each time a pace runs out, naming the address by its scheme and the last two labels of its host only. In Discord a message mentions nobody and is cut to 2,000 characters, and Slack (`hooks.slack.com` and `hooks.slack-gov.com`) shows its `&`, `<` and `>` as they are.
- `message`: up to 4,000 characters. `{{ticker}}` (the symbol without its exchange), `{{close}}` (the price that fired it) and `{{time}}` (its bar's time, UTC) are filled in when the alert fires, in the log's `text`, the webhook and the plain text; anything else in braces stays as written. The whole alert, without `lastBars`, is up to 64 KB as JSON when it is added or edited. `lastBars`, which a watchlist alert keeps one key in for each symbol that fired, is the server's own: an edit can only empty it, with `{}` or `null`. An alert that is stopped, deleted or given another symbol, timeframe or watchlist while a check runs doesn't fire in that check. One saved larger by an earlier version still runs, and can be stopped, restarted, made smaller and deleted.
- Bars: an alert is checked on at least the newest 400 bars, and on more when its indicators need them for the value a chart with a long history shows: two whole periods before the current one for those that begin anew each trading day, week, month or year (by the exchange's trading day, as the indicators go by it) (VWAP, TWAP, pivot points, the previous period's high and low, the volume profiles), the bars back to an anchored VWAP's anchor, and enough for an average to settle, up to 50,000. Alerts on one symbol and timeframe share one load, and later checks ask only for the newest bars, unless they don't join on to those kept or the source changed the older ones. When the source has too few, `error` on the alert says so, and a condition that needs them is neither true nor false (so with `match: "any"` the others can still fire it). `error` goes once a check works again. `POST /api/scan` loads its bars the same way, and gives such a symbol that `error` in its row.

## Paper trading

The app holds the paper account and fills its orders as prices arrive, with every window closed: a limit or stop order fills from the path the price took (a wick between two updates reaches it), and after the stream was down, or the app was stopped, from the bars it missed, each by its path. A fill is saved before it is shown. Every answer below is the account afterwards, in the JSON the state keeps under `paper`:

```json
{ "initial": 100000, "cash": 98990, "feePct": 0,
  "positions": { "US:AAPL": { "qty": 10, "avg": 101 } },
  "orders": [{ "id": "o1800000005000", "symbol": "US:AAPL", "side": "sell", "type": "limit", "price": 110, "qty": 10, "placed": 1800000005000, "cid": "k3" }],
  "history": [{ "time": 1800000005000, "symbol": "US:AAPL", "side": "buy", "qty": 10, "price": 101, "fee": 0, "realized": 0, "note": "" }],
  "checkedTo": 1800000005000, "rev": 2 }
```

| Request | Does |
|---|---|
| `GET /api/paper` | The account. A history entry of a fill also has `orderId` (the order that filled; a cancelled entry has the cancelled order's), `closed` (how much of the fill closed the position there was) with `avg` (that position's average price), `closeFee` (of a fill that closed a position and opened one on the other side, the part of `fee` that is the closing part's) and `balance` (the account's balance after it): the Balance history and the Trade history are read from these. `activity` is the Activity log, newest first: `{ time, text }` for each call and what came of it ("Call to place market order to buy 1 units of symbol BINANCE:BTCUSDT", "Order o1 successfully placed"), the last 500. An entry with `conversion` is no fill: it is what was realized in `currency` without a rate, turned into the account's currency at `rate` when one came, with `realized` what went into the balance. `rev` goes up by one with every change the server saves, so of two answers the one with the higher `rev` is the newer |
| `POST /api/paper/orders` | Places `{ symbol, side, type, qty, price, stopPrice, takeProfit, stopLoss, expiry, note, cid }`. `expiry` is a time in Unix milliseconds for a limit, stop or stop-limit order (its time in force): at the first price of its symbol at or after it the order is cancelled with the brackets that wait for it, not filled, and the history says so; without one it waits until it is cancelled. One that isn't after now is refused (400). `side` is `buy` or `sell`; `type` is `market`, `limit`, `stop` (its trigger in `price`) or `stopLimit` (the trigger in `stopPrice`, the limit in `price`). `takeProfit` and `stopLoss` are prices: they become orders of their own that wait for this one to fill. A market order buys at the ask and sells at the bid where a source quotes them, and otherwise fills at the last price. A US stock's market order in the pre- or post-market (by New York's session tables) fills at Nasdaq's last trade of that session, taken only while Nasdaq's status names the same session; in the regular session before its first 1m bar it fills at Nasdaq's first regular trade (or its pre-market trade while Nasdaq still says pre-market). With no such trade, and while the market is closed, it stays in `orders` with `type: "market"` and no price, the Activity log says why ("Order o1 waits: the market is closed; …"), and it fills at the first price after it: the session's trade, or the open of the regular session's first bar, the bars missed while the app was stopped first. A limit or stop placed while the market is closed or between sessions doesn't act on the regular session's last bar, which polls repeat: it works from the next bar, or at once at the pre- or post-market trade when that is through it. An order that opens a position is refused (400) when its margin, its value in dollars over its market's leverage, is more than the account's available funds, or when its symbol's currency has no rate to dollars yet. A second request with the same `cid` is the first one, and places nothing, so a retry is safe |
| `PATCH /api/paper/orders/<id>` | Changes `price`, `stopPrice`, `qty` or `note` of a working order. A limit moved through the price fills, as a marketable order does. A position's take profit or stop loss moved to a level the price has reached is refused (400) and not filled, and so is a move that puts an entry's take profit or stop loss on the wrong side of the entry |
| `POST /api/paper/orders/<id>/group` | `{ "price": 45791.65 }` moves the order there and the take profit and stop loss that wait for it by as much, in one change: TradingView's drag of the whole group with Shift held. Only an entry with brackets that wait for it is a group: any other order, a position's own take profit or stop loss among them, is refused (400) |
| `DELETE /api/paper/orders/<id>` | Cancels it, and the brackets that wait for it |
| `POST /api/paper/positions/<symbol>/close` | `{ "qty": 1 }` closes that much of the position, a long at the bid and a short at the ask (else at the last price), all of it for `0` or none. A US stock's close while its market is closed, or in its pre- or post-market with no trade yet, is a market order for that much that waits (as `POST /api/paper/orders` says) |
| `POST /api/paper/positions/<symbol>/reverse` | Turns the position the other way, at the bid or the ask as a market order. A US stock's reverse while its market is closed, or with no trade of its session yet, is a market order for twice the position that waits |
| `POST /api/paper/positions/<symbol>/exits` | `{ "takeProfit": 47300, "stopLoss": 47168.52 }` sets the position's take profit and stop loss, as TradingView's `modify_position`: a level the position doesn't have becomes an order for the whole position, one it has is moved and made the position's size, and one that is left out or `null` is cancelled. The position ends with at most one take profit and one stop loss: when it had several of a kind (an account saved by an older version, where two bracketed orders filled), the first is kept and the others are cancelled. Every fill keeps them so as well: a fill that adds to the position or closes part of it makes its take profit and stop loss its new size, and a bracketed entry that fills into a position with exits makes its own levels the position's and cancels the old ones. A request that only takes levels off needs no price. A level the price has reached already is refused (400, "take profit must be above current bid"): a long's take profit must be above the bid and its stop loss below it, a short's the other way round against the ask, the last price where no source quotes. Nothing fills |
| `POST /api/paper/commission` | `{ "kind": "percent", "value": 0.1 }` sets the commission of the fills from now on: `percent` of the order's value, `fixed` an order, or `perContract` a unit. `{ "kind": "none" }` takes it away, which leaves the account's `feePct`. This computer only: a paired browser gets `403` |
| `POST /api/paper/reset` | `{ "initial": 100000 }`: an empty account with that balance, keeping its fee or commission and the client ids it has seen. This computer only: a paired browser gets `403` |

- An order that can't be placed as it is (no price for a limit, a bracket on the wrong side) or one past the buying power (1:1, no margin) is 400 and changes nothing, and so is a change of `qty` past it. An account has up to 500 working orders, an order's stop loss and take profit counted, and follows up to 100 symbols; an order past either is refused before a source is asked for its price. `id`, `placed`, `bracket`, `parent` and `oco` in a request are the account's own and are ignored.
- An order only acts on prices from after it was placed: after a gap or a restart, the bars missed before it was placed don't fill it, and one placed while a missed bar was forming acts on that bar's close. A limit moved through the price fills at the price, and a stop limit whose limit is through its stop fills at the stop. A restart more than a day after the app last saw the symbol checks the last day's bars only, and TradeCraft's log says so. When the source doesn't answer for the bars missed, nothing fills on that symbol while it is asked again (30 s, then 1 and 2 minutes apart), a market order takes the stream's price meanwhile, and after 5 minutes the log says so and fills go on from the live prices.
- The account is in US dollars (`currency`). `balance` is the starting balance and everything realized, fees taken off; a position (`positions[symbol]`: `qty`, `avg`) keeps its symbol's `currency` and its market's `leverage` (2 for crypto, 20 forex, 10 futures; none is 1) and, for a futures contract, its `pointValue` (ES 50: what a move of 1 in the price is worth for one contract; P&L, trade value, margin and a percent commission count with it, and an order on a contract whose multiplier isn't known is refused); `rates` is the last rate of each currency to dollars (`{ rate, time, source }`), and `unconverted` what was realized in a currency while it had no rate, which goes into `balance` when its rate comes. An order that opens a position in a currency whose rate is more than 30 minutes old is refused. An account saved before currencies has `cash` instead of `balance`; the app reads it as `cash` plus what its positions cost and writes it in the new form.
- Each fill is a `paper` event on `/api/events`: the history's entry, `{ time, symbol, side, qty, price, fee, realized, note, cid }`, with `currency` and `rate` for a symbol in another currency than the account's (`fee` and `realized` are in dollars; with no `rate` they are in `currency`), `priceKind` (`ask`, `bid` or `last`) for a market order, `avg` for a fill that closed some of a position, with `afterGap: true` when it filled on bars that came after a gap, and `delayed: true` with `fresh` when the price was delayed.
- `checkedTo` is the time of the app's last write of the account, in Unix ms, which it also writes when it stops after seeing prices. A symbol whose missed bars weren't checked yet keeps it at its last bar seen, so the next start checks them. At its next start the bars after it are the ones it didn't see.
- Only the app writes `paper`. A `PATCH` or `PUT /api/state` with `paper` beside other keys applies the others and answers `"ignored": ["paper"]`; with `paper` alone it is 409, `{ error, paper: true }`, unless `paper` is the account as it is. `paper` in the bodies under a numbered request's `after` is dropped the same way. `replayPaper`, the browser's replay practice account, is the browser's own.

## Saved charts, lists and drawings

The app keeps its layouts, watchlists, settings and drawings in one JSON object. Open pages and the desktop app's window share it.

| Request | Does |
|---|---|
| `GET /api/state` | The whole object. `?keys=panes,watchlists` sends only those top-level keys, and leaves out the ones it doesn't have. With `keys=layouts&ids=A,B` the `layouts` in the answer has only the layouts with those ids, without the ones there aren't; an id that has a comma goes in an `id=` of its own |
| `PATCH /api/state` | Sets the top-level keys in the body and leaves the others. Under `drawings` it sets the symbols in the body, and removes a symbol that is `null`. Under `layouts` it does the same by layout id: a layout in the body replaces the stored one whole, or is merged into it when `layoutsFrom` says what it is an edit of; `null` removes one, and the other layouts stay. `settingsChanged`, `settingsKeysChanged`, `panesChanged`, `listsChanged` and `layoutsFrom` say what changed in a key instead of sending it whole (see Sending only what changed). With `?n=<number>` and an `x-tc-client` header the request is one of a page's numbered ones (see Numbered requests) |
| `GET /api/state/drawings` | `{ rev, drawings }`: the drawings by symbol (`{}` when there are none) and their revision, a hash that changes whenever any drawing does |
| `PATCH /api/state?drawingsRev=<rev>` | The same as `PATCH /api/state`, but only if the drawings still have that revision. If they changed since you read them it answers 409 and changes nothing, none of the other keys either |

A symbol's list is replaced whole, so a client that sends one made from an old copy deletes what others added since. To add, move or delete a drawing safely: `GET /api/state/drawings`, change the lists you got, and `PATCH` them with that `rev`. On 409 read again and repeat. Both browser versions, the classic one at `/classic` and the Go page at `/app`, save their drawings this way while they stay open. A page that is being closed has no time to read first. The Go page then sends its changed lists whole and without a revision, so they can delete a drawing that was added elsewhere since it last read the drawings. When its last save failed it starts an ordinary save instead. The classic page sends no drawings then, only its other changes, unless its last save failed, when it too starts an ordinary save; while drawings are unsaved the browser asks whether to leave. The desktop app, in the same process, changes the state directly, which changes the revision too. A refused `PATCH` changes nothing, so no `state` event follows it.

### Sending only what changed

`settings` and every chart in `panes` hold more than one client edits: the desktop app keeps autosave, the mode of new drawings, a chart's own drawings, its pane heights and its compare options there. A client that sends either whole, from a copy it read a while ago, takes back what others did since. The watchlists are one key with every list in it. So a `PATCH` can carry keys that are never stored and that say what changed:

| Key | Value | Does |
|---|---|---|
| `settingsChanged` | `{ "theme": "light", "bars": null }` | Sets these members of `settings` and removes the ones that are `null`. The other members stay |
| `settingsKeysChanged` | `{ "look": { "grid": "none", "up": null } }` | For a member of `settings` that is an object, such as the chart look: sets these keys of it and removes the ones that are `null`. Its other keys stay. A member that the settings don't have is made |
| `panesChanged` | `{ "0": { "tf": "4h", "log": null } }` | By a chart's index in `panes`: sets these fields of that chart and removes the ones that are `null`. The chart's other fields and the other charts stay. The index after the last chart adds one, and its fields must then have a `symbol`. No chart is ever removed or moved. On a state with layouts the fields go into the layout named in `X-TradeCraft-Layout`, as whole `panes` do (see Layouts) |
| `listsChanged` | `{ "watchlists": { "Main": { "from": ["AAPL"], "to": ["AAPL", "TSLA"] }, "Old": null } }` | For `watchlists` and `watchlistFlags`, by list name: a list as you had it from the server (`from`, left out for a list you made) and as you have it now (`to`). The server puts the difference into its own list, see below. `null` removes a list |
| `layoutsFrom` | `{ "<id>": [ <layout> ] }` | For a layout that the same body has under `layouts`: the copy of it that yours is an edit of, the one the server last had from you or gave you. The stored layout isn't replaced but merged, see below |

The server tells the two forms apart by the key and by nothing else: `settings` is always whole and `settingsChanged` always a list of changes, and one body can have both (the whole value first, then the changes). Ask `/api/health` for `stateChanges` before you send `settingsChanged`, `panesChanged` or `layoutsFrom`, and for `patchNumbers` before you send `settingsKeysChanged` or `listsChanged`: a server from before them stores them as keys it doesn't know.

A body in which one of these keys has the wrong shape is answered with 400 and changes nothing, none of its other keys either:

- `settingsChanged`, `settingsKeysChanged`, `panesChanged`, `listsChanged` or `layoutsFrom` that isn't an object, or `layouts` that is neither an object nor `null`.
- In `settingsKeysChanged`, an entry that isn't an object of keys.
- In `listsChanged`, a key other than `watchlists` and `watchlistFlags`, or a list's entry that is neither `null` nor an object with a `to`.
- In `panesChanged`, a key that isn't a chart's index written as a plain whole number (`"0"`, `"1"`, not `"01"`, `"1e0"` or `"-1"`), or an entry that isn't an object of fields.
- In `layoutsFrom`, an entry that isn't a list of exactly one object or `null`, or one for a layout that the body has as something other than an object or `null`, or packed copies (see below) that stand for more than 20 MB, counted over every layout of the request and every body under its `after`.

A `panesChanged` entry for an index beyond the one after the last chart, or one that would add a chart without a `symbol`, is answered with 409 and `staleLayout`, like charts that can't be put anywhere (see Layouts): the sender's list of charts is not the one the server has. The body of a `PATCH` may have up to 20 MB; a larger one is answered with 413.

A list under `listsChanged` is merged entry by entry, as text, so a section row (`###NAME`) is an entry like a symbol:

- What you added since `from` is put in after the entry it follows in your list, and what you took out is taken out. Entries that someone else added stay, and ones that someone else took out stay out.
- When your list has the entries of `from` in another order, the order is yours, and what someone else added follows the entry it followed.
- `"was": "<old name>"` beside `from` and `to` renames: the stored list of the old name gets the new one, in its place, with what was added to it elsewhere. If someone made a list with the new name meanwhile, the two become one.
- A list that the server no longer has, deleted or renamed elsewhere, is made again as your `to`. `null` removes a list with whatever it has by then.
- A stored list that isn't a list of different texts (one with a symbol twice, in a file edited by hand) is replaced by `to`.

A layout with `layoutsFrom` is merged in one step, with the layout the server has at that moment, so there is nothing to read first and no revision to send:

- A field that only you changed since your copy, or only someone else, is as that side has it. A field that both changed is yours. `sync`, `replay` and every object count key by key.
- `panes` counts chart by chart, by index, and each chart field by field. Charts are never moved to another index. A chart that one side removed is gone only when the other side did nothing to it or to a chart after it.
- A chart's own `drawings`, and each symbol's list under the layout's `drawings`, are merged drawing by drawing, by id: a drawing that either side added is there, one that either side removed is gone, and a drawing that you changed stays as you have it.
- `draft` is merged as the working copy it is. An edit of a layout that had no draft yet also goes into a draft that someone else started meanwhile.
- When the server no longer has the layout, it was deleted, and stays deleted: your edit is dropped and the rest of the `PATCH` is taken. Send `[null]` as the copy for a layout that you made yourself and that the server may never have had; then it is made. A numbered request's answer names the layouts whose edit was dropped (see Numbered requests).
- A drawing that one side moved from a chart's own list to the layout's, or back, while the other side changed it where it was, is in both lists afterwards, with the same id: the lists are merged one by one.
- `indicators` and `compare` are fields like any other, each a whole list: when two clients change the same chart's indicators at the same time, the later list stays.
- `opened` is the later of the two times, whoever sent it.

The copy costs little when it is sent packed, which the page at `/app` does and any client may:

- A top-level field that the layout and its copy have alike can be left out of both, and so can a symbol's list under `drawings`. A field that neither has counts as not changed by you. Don't leave anything out while the layout or the copy has a `draft`, or when the copy is `null`.
- In the copy's list of drawings (a chart's own, or a symbol's under the layout's `drawings`, in the layout or its `draft`), a run of drawings that your layout has in the list at the same place can be written as `{ "same": [from, count] }`: `count` drawings of that list from index `from` on. A run that the layout's list doesn't have is answered with 400.

A layout without `layoutsFrom` replaces the stored one, as before.

### Numbered requests

A client that says what it changed has to know what the server has from it. After a `PATCH` that got no answer it doesn't: the request may have arrived or not. So a page can number its requests, and the server tells it which ones it took.

- Send `PATCH /api/state?n=<number>` with an `x-tc-client` header: an id of 1 to 32 letters, digits, `_` and `-` that the page keeps for as long as it lives, and numbers from 1 that go up with every request. Ask `/api/health` for `patchNumbers` first.
- The answer is `{ "ok": true, "taken": { "from": 1, "top": 7, "patches": [{ "n": 5 }, { "n": 7, "dropped": ["<layout id>"] }], "unknown": [0, 0] } }`. `patches` has the numbers that were taken, `top` the highest number the server has seen from you. A number up to `top` that isn't in `patches` was not taken and never will be. `dropped` has the layouts whose edit in that request was dropped because the layout had been deleted, and `made` the layouts that the server made by itself when it took the request: the charts of a state without layouts, kept as a layout when the request brought the first ones. You get no `state` event for your own request, so read those.
- A request whose number isn't higher than `top` is answered with 409 and `{ "late": true, "taken": { ... } }` and changes nothing. So requests are taken in the order of their numbers, and one that was overtaken by a later one is refused. `taken` is as in any other answer: if its `top` is above the numbers you have given out, go on from `top` + 1. The same answer comes when a request arrives twice, which a browser does by itself for a plain `fetch` whose connection was reset: the first copy may have been taken, so read `taken`, or ask, before you count the request as refused.
- An empty body, `{}`, changes nothing and asks: send it with the next number after a request that got no answer, and read `taken`. The question uses up its number, so the request it asks about, if it is still on its way, will be refused.
- A request that you send while an earlier one has no answer must carry everything that the earlier one had, because the earlier one is refused if this one arrives first. What it has to say can depend on whether the earlier one was taken: a setting that the earlier one set and that you have taken back since must be set back only then. Put a body for each case under `after`: `{ "tally": "b", "after": { "7": { "tally": "b", "settingsChanged": { "theme": null } } } }` is `{ "tally": "b" }` when the server didn't take your number 7 and the object under `"7"` when it did. With several numbers the highest one that was taken counts. At most 8 cases, each a body without `after`.
- The server keeps the last 32 taken numbers of each of the last 256 pages, in `state.taken.json` beside `state.json`, so they outlast a restart. `from` is the lowest number it still knows about. `unknown` is a pair of numbers between which it doesn't know either: when the server was started again, a request with a number between the last one noted in the file and the first one seen since may have been taken by a process that ended before it could note that. Treat a number below `from` or between the two as unknown, and read the state again.

The page at `/app` works this way. A request without `?n=` is taken as before and gets `{ "ok": true }`; the classic version at `/classic` sends those.

A request that still sends `settings` or `panes` whole, has no `x-tc-client` header and has an `Origin` header is taken for a browser tab that read the state once and never heard of later changes. A browser sends `Origin` with every `PATCH`; a script normally doesn't, and its whole `settings` and `panes` are stored as it sent them. From such a request the stored `settings.autosave` and `settings.drawingsSync` stay, and for each chart, by index, its stored `drawings`, `heights`, `compareOpts` and `syncGroup`: the classic version never edits those, so what it would send for them is only as old as its tab. To set them from a browser, use `settingsChanged`, `panesChanged` or `layouts`, or send `x-tc-client`.

### Layouts

`layouts` holds the named chart layouts by id: `{ name, layout, panes, active, sync, splits, drawings, replay, updated, opened }`, and a `draft` with the unsaved working copy while autosave is off. `layout` there is TradingView's grid id (`s`, `2h` for two columns, `2v` for two rows, `3s`, … `16c4`). `layoutId` is the layout that was opened last. A layout sent alone is saved whole: of two clients that send the same layout, the later one's stays. Sent with `layoutsFrom` it is merged into the stored one (see Sending only what changed), which is what the Go page at `/app` does. Layouts with other ids are never touched.

Once the state has layouts they are the only source of their charts. The top-level `layout`, `panes` and `active`, and `settings.syncSymbol` and `settings.syncCrosshair`, are then a mirror of `layouts[layoutId]` (of its `draft` when it has one), which the server writes again with every change, for the classic version at `/classic`. When `layoutId` names no layout, the mirror is of the layout with the latest `opened`, and of several with the same the one with the smallest id. That version names its grids differently, so the mirror's `layout` is `1` for `s`, `2v` for `2h`, `2h` for `2v`, `3` for `3s` and `16` for `16c4`; every other id is the same in both.

So don't write the mirror keys yourself. To change a chart, send its layout under `layouts`. A `PATCH` that has `layouts` may carry the mirror keys too (a whole state put back, say): they count for nothing and are derived again.

The first `PATCH` with `layouts` to a state that has none turns the top-level charts into the mirror. Those charts aren't lost: the server makes a layout of them, without a name and under a new id, and sets `layoutId` to it, so the mirror goes on showing them. To say yourself which layout is open, send `layoutId` with the id of one of your layouts in the same `PATCH`; the server then adds no layout, and the charts are whatever you put in yours. Either way, when the state had charts, the state from before is kept beside the file as `state.json.bad-<time>`, the last one that a version from before layouts reads as it was left.

A `PATCH` with `layout`, `panes`, `panesChanged` or `active` and without `layouts` is what the classic version sends: it knows no layouts and saves the charts it shows, as `panesChanged` since it sends only what changed. When the server had no charts, the chart it shows is its own default, which it sends whole, symbol and all, with the first edit of it. It names the layout it loaded in the header `X-TradeCraft-Layout` (the id of the layout whose mirror it read, escaped as in a URL), and the server puts those charts into that layout's working copy, also when another layout has been opened since: `layout` translated back to TradingView's id, `panesChanged` into the charts at those indexes or `panes` over the layout's first panes (those beyond the ones sent stay), `active`, and the two sync switches of `settingsChanged` or `settings` as that layout's `sync`. Without the header, or when the state no longer has that layout, such a `PATCH` is answered with 409 and `{ "error": "...", "staleLayout": true }`, and changes nothing, none of its other keys either: nobody can say whose charts they are. The classic version then stops sending its charts, goes on saving its watchlists, settings and drawings, and asks for a reload. A state without `layouts` takes these keys as it always did when the request has no such header. With the header it is refused in the same way: the client loaded a layout, the last layout has been deleted since, and the charts that stayed in the top-level keys aren't that client's.

### Templates and a chart's own look

Three top-level keys hold templates, each entry with a `name` and the keys a program doesn't know kept as they are: `indicatorTemplates`, by id, `{ name, indicators, symbol?, tf? }` with `indicators` as a pane has them (an entry's `uid` is only the name the sources between the entries use; applying one gives each a new uid) and `symbol` and `tf` present only when the template remembers them; `drawingTemplates`, by drawing tool type, each a list of `{ id, name, color?, style? }` that is applied and deleted by its `id`; and `chartTemplates`, by id, `{ name, look }`. The app reads the three and keeps what it doesn't understand.

A chart's settings are its own: `layouts[id].panes[i].look` is `{ grid?, marginTop?, marginBottom?, legendVolume?, utc? }` and holds only what differs from `settings.look` and `settings.utc`, which stay the default and what the classic version reads. An indicator entry may have `styles`: an object by output key, each `{ width?, dash? }` with `width` 1 to 4 and `dash` `solid`, `dashed` or `dotted`. With a `tf` of its own it may have `tfWait`: `false` shows the timeframe's bars before they close; without it they are waited for.

`GET /api/events` says when something changed:

- `state`: `{ "origin": "desktop", "keys": ["panes", "watchlists"] }`, the top-level keys that have new values. When `layouts` is among them the event also has `"ids": { "layouts": ["A"] }`, the ids of the layouts that changed, were added or were removed, so that a client can ask for those alone (`?keys=layouts&ids=A`). The mirror keys are in `keys` whenever the change moved them. The events come in the order of the changes, and a `GET /api/state` after one has that change or a later one. `origin` is `desktop` for the desktop app's window and `http` for a request. A program can skip the changes it made itself: it opens its stream as `/api/events?client=<id>` with an id of its own (1 to 32 letters, digits, `_` or `-`) and sends the same id in the header `x-tc-client` of its requests, and on that stream its own changes have the origin `http:<id>`. Every other stream hears `http` for them, so no client learns another's id. An answer to a `GET` that was asked while a `PATCH` of the same program was under way can be older than that `PATCH`: ask again when the `PATCH` has its answer.
- `indicators`: `{}`, after a custom indicator was saved or deleted. `GET /api/indicators` has the new list.

A client that falls 256 events behind gets those and then the end of the stream. When a stream ended, open a new one first and then ask for what you need: you get an event for every change after the new stream's headers.

### Strategies on a chart and favourite indicators

The app at `/app` and the desktop window keep a strategy on a chart as one of the pane's `indicators`: `{ "uid": "…", "id": "strategy:<name>", "params": { … } }`, where `params` is the strategy as `POST /api/backtest` takes it (the README's Strategy format), with `"marks": false` added when its trades are hidden on the chart. A pane has at most one. They run it themselves, with the engine the route uses, so the route isn't called for it. The classic page keeps such an entry as an indicator it doesn't know. Saved strategies are the state's `strategies`, an object of strategies by name, which both read and write.

`settings.favIndicators` is the favourite indicators' ids in the order they were starred, for the menu beside the Indicators button.

### Live prices

The app holds each upstream live stream once (one connection to Binance for every symbol, one poll per symbol and interval for the other sources) and hands its updates to the desktop's charts and to every page that subscribes. A page gets them on the event stream it has open already:

| Route | What it does |
|---|---|
| `GET /api/events?client=<id>` | The same stream, opened with an id of the client's own (1 to 32 letters, digits, `_` or `-`; the id it sends as `x-tc-client`). Only a stream with an id gets `live` events. An id belongs to the browser that opened its stream (the machine the app runs on, or one paired browser): a second stream with the same id from that browser ends the first, and from any other is answered 409 |
| `POST /api/live/subscribe` | `{ "client": "<id>", "subs": [{ "symbol", "provider", "tf", "kind", "priority", "join", "eth" }] }` sets the client's subscriptions as a whole: what the list leaves out ends. Answers `{ "unreachable": ["binance"] }`, the sources whose streams the app can't reach from its host just now. 409 when the client has no event stream open, or another browser opened it |

- `symbol` and `tf` are a chart's. `provider` is the `provider` of the chart's `/api/candles` answer: a `BINANCE:` symbol that Binance served is streamed, and one that another source served is polled, so the live bars always come from the source of the chart's bars. `kind` is `bars` (the default), `trades`, which nothing sends yet, or `quote`: a watchlist row's last price and the day's change, without `tf`. `priority` is `chart` (the default) or `watchlist`, and decides who waits when a source is short of requests; a stream sent again with another priority takes it. `join` is a number of the client's choice: when a stream is sent again with another one, its last bars are sent again, which a page asks for when a second chart of its own joins a stream.
- `eth` is `true` for a chart loaded with `/api/candles`' `eth=1`: a stream of its own, whose last bars are asked for with the pre- and post-market sessions, and whose events carry `eth: true`. Left out, the stream is the one it always was.
- Subscriptions belong to the event stream. When it ends they end, so send the list again when the next stream is open. At most 1,024 for one client.
- `/api/health` has `live`: `{ subscribers, streams, polled, sockets: { binance: { connections, streams, dials } } }`.

Each update is a `live` event:

```json
{ "symbol": "BINANCE:BTCUSDT", "provider": "Binance", "tf": "1m", "kind": "bars",
  "state": "streaming",
  "bars": [{ "time": 1717200000, "open": 67000.5, "high": 67010, "low": 66990, "close": 67001, "volume": 12.3 }],
  "fresh": { "kind": "live", "source": "Binance" } }
```

- `state` is `connecting`, `streaming` or `polling`, and an event without `bars` only says that it changed. `polling` for a symbol that would be streamed means that the app can't reach the stream; a page may then open Binance's socket itself, for its own charts.
- `bars` is one bar for a stream's message: the forming bar's newest price, or a new bar. With `"poll": true` it is the last five bars that a source answered with: every poll while `polling`, and once each time a stream opens, before the stream's own bars. A poll's oldest bar after the chart's last one means that bars are missing, and the chart should be loaded again.
- `source` names the source that answered a poll. When it isn't the subscription's `provider`, the first source stopped answering and these bars are another's, maybe of another instrument: load the chart again and subscribe with the provider that answers.
- `fresh` is how current the bars are, as on `/api/candles`.
- A `quote` subscription's events have `"quote": { "price": 97250.5, "changePct": -1.23 }` in place of `bars`, the same numbers `/api/quotes` gives. `changePct` is the day's change from the close of the daily bar before today's (the UTC day for crypto, as TradingView's), and `null` when that close can't be had or isn't known yet (it is asked for in the background, and a later event has it). `prevClose` is that close, when there is one, and is left out otherwise. A US stock's quote outside regular hours has `extPrice`, `extChangePct` and `session` as `/api/quotes` has them. A `BINANCE:` symbol with the provider `Binance` is Binance's 24-hour ticker stream (`streaming`), whose price is used and whose rolling 24-hour change isn't; every other symbol is `polling`, in one request for all clients' quotes every 5 seconds, and an event comes only when its numbers changed.
- `"gap": true` is on the first bars after the stream was down or the client fell behind: prices from before may be old. When those bars couldn't be had after three tries, it comes on an event without `bars`, and the client loads its chart again.

A client that reads slowly keeps its stream. Of each subscription the newest price of a bar replaces the one before, and when more than a few updates wait they are dropped and the last five bars come again, with `gap`, once the client reads. Only the 256 events of the other kinds end a stream.

Behind a reverse proxy, turn buffering off for `/api/events` (the answer carries `X-Accel-Buffering: no`, which nginx obeys by itself).
