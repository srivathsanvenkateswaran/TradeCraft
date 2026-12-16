# Data sources

Status: draft for the owner's approval, 2026-12-09, revised the same day after a review. Written before
stage 4 is planned. It builds on `2026-12-07-parity-design.md` ("the parity design") and the live-data
part of `2026-12-06-native-desktop-design.md`. Where this document and the README's data tables differ,
this document says where the code goes next; the README keeps describing what ships.

## Why

TradeCraft is an open-source alternative to TradingView that people run on their own computer or
server. It must look and behave like TradingView, as close to the Ultimate plan as a local program can.
The data behind it decides how close that is. The owner decided on 8 December 2026:

- For now, only free public sources and free-tier API keys anyone can sign up for.
- Paid keys come later. They plug in, and nothing ever requires one.
- Keys are added in a settings screen, not in a hand-edited file.
- The app says when data is delayed or missing.
- Where an official free API exists, it comes before unofficial scraping.

Each install fetches from its own connection with its own keys. That decides most of what follows:
there is no TradeCraft server in the middle, no shared key, and nothing TradeCraft itself redistributes.

## Goals

- Every feature in stages 3, 4, 8 and 9 has a named source chain per asset class (crypto, US stocks
  and indices, Indian stocks and indices, forex, futures, options), with fallbacks.
- With no key at all, charts work for every asset class TradeCraft charts today.
- Each free key a user adds makes a stated difference, and the settings screen says what that is.
- Every chart, quote, panel and alert says how fresh its data is, in TradingView's way.
- One place per data folder asks the sources, so the desktop app, every open page, alerts and
  background work share one rate limit per source.
- History is kept on disk, so replay and backtests don't fetch the same bars again.
- A paid provider is one Go file and a registration, with no change to features.
- A server reachable from other machines exposes nothing to them until they are paired.

## Non-goals

- A TradeCraft data service, proxy or shared key. Nothing is fetched on a user's behalf by us.
- Exchange-licensed real-time data for stocks, futures or options without the user's own paid key.
- TradingView's community: ideas, chat, published scripts. The parity design leaves it out, so the
  "ideas" panel is not built. (My call, following the parity design's non-goals.)
- Placing orders. Paper trading only.
- The desktop app as a thin client of a server on another machine (see "A server on another machine").

## Anti-goals

- A feature that only works with a paid key, where a free source could carry a lesser version.
- Showing delayed or stand-in data as if it were live.
- A key, or anything about the user, sent anywhere but the provider it belongs to.
- Bundling or republishing market data in the repository or releases (see Risks: the chart fixture).

## What there is today

Upstream requests go through `internal/providers` (charts, search, quotes, screeners) and
`internal/marketinfo` (news, financials, calendars). Two kinds of process call them:

- **The app** (the desktop app, `tradecraft serve` or `tradecraft-server`), which holds the data
  folder's lock. A second app on the same folder forwards to the holder.
- **`tradecraft-cli` and its MCP server** (`internal/cli`). With an app running it talks to the app over
  HTTP (`Remote`). With none, `Local` calls `providers` and `marketinfo` in its own process, and takes
  the lock only for alert changes. The MCP server is long-running in that mode.

In more detail:

- **Chains.** `loadCandles` builds a fallback chain per exchange prefix and `tryChain` takes the first
  source with bars. A `standIn` link (Coinbase for a Binance USDT pair, PAXG for gold, Yahoo's
  continuous future for CME) serves another instrument and says so in `Chart.Notes`.
- **Keyless sources:** Binance (and its `data-api.binance.vision` mirror, Binance.US), Binance USD-M
  futures, Bybit, BloFin, Coinbase, Kraken, Deriv, Yahoo's chart and spark endpoints, Nasdaq's site
  API (bars, quotes, stock and ETF screeners, financials, news, earnings and dividend calendars),
  CoinGecko's public API, Forex Factory's weekly calendar feed, Cointelegraph and Decrypt RSS.
- **Keys:** Alpaca, Polygon (now Massive) and OANDA, read from `data/feeds.json`, sent only in request
  headers. A key provider that rate limits or refuses is skipped for a minute.
- **Headers:** every request sends `httpx.UA`, a full Chrome User-Agent, except Yahoo, which gets a bare
  `Mozilla/5.0` because it answers 429 to the full one. Nasdaq also gets its own `Origin` and `Referer`.
- **Cache:** `httpx.Shared`, 400 entries in memory, with in-flight de-duplication; bar TTLs from 1.5 s
  below 1m to a minute from 1D. The candle key includes the bar count (`candles:<id>:<tf>:<limit>`), so
  only charts asking for the same count share a request. Nothing is kept on disk.
- **Live:** the desktop opens Binance kline sockets itself; everything else polls through the cache
  every 3 s (crypto) or 10 s. The web page (stage 1c) opens Binance's socket from the browser and
  polls through the server.
- **Events:** one `/api/events` SSE stream per page. `Hub.Broadcast` sends every event to every client.
  On `web/stage-1c` a client 256 events behind has its stream closed, and the page reloads state.
- **Health:** `providers.Health` keeps each source's last outcome; the status dot shows it.
- **What the user sees:** `Chart.Provider` and `Chart.Notes` reach the browser version's legend. The
  desktop shell carries `Provider` but shows no notes yet.

### What a server reachable from other machines exposes today

`tradecraft-server` and `tradecraft serve` listen on 127.0.0.1 by default; with another host (`0.0.0.0`)
they answer every machine on the network. `Server.allowed` (`internal/server/server.go`) then accepts any
request whose `Host` is loopback or one of the machine's own interface addresses. Reads need nothing
more; writes need the `x-qt: 1` header and, if an `Origin` is sent, one that matches the host. A page
served by TradeCraft itself meets both, so any machine on the network can:

- read everything: `state.json`, layouts and drawings, `GET /api/alerts` with webhook URLs that hold
  Telegram, Discord and Slack tokens, custom indicator files;
- change anything: `PUT /api/state`, alerts, custom indicator files;
- stop the server (`POST /api/shutdown`) or engage PTQ's kill switch (`POST /api/ptq/kill-switch`);
- make the server POST to any URL (`POST /api/webhook-test`), which reaches machines on the host's own
  network that the caller can't;
- once keys live on the server, spend the owner's quotas and see data that providers license for
  personal use only.

Everything crosses the network as plain HTTP. A server reached by another name (`pi.local`) or through a
reverse proxy answers 403 to every request, because that name isn't one of its own addresses.

## Approaches

| Approach | Trade-off | |
|---|---|---|
| **A. A data hub with a provider registry.** Each source is a provider that declares what it serves (asset classes, data kinds, freshness per plan, limits, the key fields it needs). Chains are built from the registry. All requests pass one limiter per source, a disk store keeps history, and live streams are opened once and shared with the desktop, the pages and alerts. The registry and limiter live in `providers`, so the CLI's `Local` mode gets them too. | One rewrite of `providers` into a registry, done stage by stage behind today's functions. Settings, notes and paid providers all come from the declarations. | **My pick** |
| B. Keep the hand-written chains in `loadCandles` and add keys and sources case by case. | Least work now. Each new source touches every chain; settings, freshness labels and limits stay scattered; pages and alerts keep their own sockets and polls. Stage 8's trade data and stage 9's bulk history don't fit. | Rejected |
| C. Lean on an outside aggregator (OpenBB, a hosted proxy, a Python sidecar). | Many sources at once. Adds a runtime and a second language, or a hosted service the owner would run, which the "no TradeCraft server in the middle" rule excludes. | Rejected |

## The sources

Checked on the providers' own pages on 9 December 2026 unless marked. "Not confirmed" means I couldn't
find it on the provider's page and the number comes from forums, other sites or the existing code.

### Keyless

| Source | Official? | Serves | Limits | Delay | History | Terms that matter |
|---|---|---|---|---|---|---|
| Binance spot REST and WebSocket | Yes, public API | Crypto bars, trades, aggTrades, 24h tickers, depth | 6,000 request weight a minute per IP (read from `exchangeInfo`); 429 then an IP ban of 2 minutes to 3 days for repeat offenders. Sockets: 5 incoming messages a second (subscribe messages and pings count), 1,024 streams per connection, 300 connection attempts per 5 minutes per IP, 24 h per connection | Live | Listing date, 1s to 1M | API terms not reviewed (see Risks). Blocked in some countries, and binance.com refuses US addresses, hence the mirror and fallbacks |
| Binance Vision (`data.binance.vision`) | Yes | Daily and monthly zip files: spot and futures klines (1s to 1mo), trades, aggTrades | Files; no stated limit | Next day | From listing (exact start not stated) | CC BY-NC-SA 4.0 plus Binance's terms. §4.1 allows "algorithmic historical backtesting for purely personal non-production research"; §4.3 forbids hosting the datasets "or any derivative real-time or historical data feeds"; §4.5 asks redistributed derived work to credit Binance Vision under the same licence; §8.3 forbids using the Binance names to market consumer-facing software |
| Binance USD-M futures, Bybit, BloFin | Yes | Perpetual bars, funding, open interest | Bybit: 600 requests per 5 s per IP; 500 socket connections per 5 minutes. Others not checked | Live | Exchange's own | Bybit is also blocked in some countries |
| Coinbase Exchange | Yes | Crypto bars, ticker, trades | 10 requests a second per IP, bursts to 15 | Live | 300 bars per request | |
| Kraken | Yes | Crypto bars, ticker, trades | One documented counter; no separate public number | Live | 720 bars per interval | |
| Deribit | Yes | Crypto options chains, per-strike volume, implied volatility, BTC and ETH | Unauthenticated requests counted per IP; default 20 a second with bursts of 100; `ticker` and order book 1 a second, bursts of 5 | Live | | |
| CoinGecko public (no key) | Yes | Coin market cap, supply, ATH | Per IP, no published number | Minutes | | Attribution required on the Demo plan; assume the same |
| Yahoo chart, spark, search | No: unofficial endpoints | Stocks (US, NSE, BSE, world), indices, futures (`NQ=F`), forex, crypto, pre- and post-market bars (`includePrePost`), dividend and split events | Undocumented; 429s seen from this code on 15 Oct 2026, IP blocks reported lasting hours to a day; datacenter addresses reported blocked (not confirmed) | Futures about 10 minutes (CME). Others not measured | 1m: 7 to 8 days per request, about 30 days reachable in 7-day windows (reported by yfinance-style libraries, not confirmed live); 2m to 30m: 60 days; 1h: 730 days; daily: decades | Yahoo's API terms forbid deriving income and sharing; Yahoo Finance data isn't covered by any public API terms |
| Nasdaq site API (`api.nasdaq.com`) | No: the website's own API | US bars (10 years daily, today's 1m without volume), quotes, stock and ETF screeners (every listing), financials, news, earnings and dividend calendars, dividend history | Undocumented; known to stall non-browser User-Agents | Not measured | Daily ~10 years; intraday today only | No published terms for this API |
| Forex Factory weekly feed | No: a public file | Economic calendar with impact, forecast, previous | Reported 2 requests per 5 minutes per file; over it, a "Request Denied" page for 5 minutes (forum posts, not confirmed) | Minutes | This week only | Content copyright Fair Economy, Inc. |
| Deriv | Yes, public socket | Synthetic indices, Deriv forex | Not checked | Live | About a year daily | |
| SEC EDGAR (`data.sec.gov`) | Yes | US company filings and XBRL facts: every reported figure, every period | 10 requests a second; a declared User-Agent naming the requester and a contact email | Filing time | All XBRL filings (2009 on) | Public data. The User-Agent rule needs the user's own contact (see Keys) |
| ECB euro reference rates | Yes | Daily FX reference rates for about 30 currencies | Not checked | Daily | Since 1999 | For portfolio currency conversion (stage 9); terms not reviewed |
| RSS feeds (Cointelegraph, Decrypt, others) | Yes, published feeds | Headlines | Polite polling | Minutes | | Headline and link only; the article stays on the publisher's site |

### Free keys a user can sign up for

| Provider | Needs | Free tier | Delay | History | Terms that matter |
|---|---|---|---|---|---|
| Alpaca (Basic) | Free account (paper is enough), key pair | US stocks: real-time IEX trades and quotes, 30 socket symbols, 200 REST calls a minute. Options: "indicative" feed, 200 socket quotes. News (Benzinga) through the same key (free-plan access not confirmed on Alpaca's current pages) | Stocks live (IEX only). Options trades 15 minutes, quotes "modified" | Stocks since 2016; historical SIP requests may not cover the latest 15 minutes | Market data agreement not reviewed (not confirmed) |
| Finnhub (free) | Free account, one key | 60 calls a minute, 30 a second cap. Free: real-time US quote, US trades socket for 50 symbols, company and market news, earnings and IPO calendars, basic financials, financials as reported, `profile2`, peers, recommendations, insider trades, market status and holidays (US). Premium (not free): stock, forex and crypto candles, economic calendar, dividends, splits, ticks, bid-ask, index constituents, `/stock/profile`, `/stock/financials` | Live (US) | News 1 year (not confirmed) | Personal use only; no redistribution of data or derived results; data deleted when a subscription ends. No attribution clause |
| Massive, formerly Polygon (Stocks Basic) | Free account, one key | 5 calls a minute, all US tickers, 2 years, end-of-day only. Grouped daily (every stock's day bar in one call) for past days | End of day | 2 years | Not reviewed |
| Tiingo (Starter) | Free account, one key | 50 requests an hour, 1,000 a day, 500 distinct symbols a month, 1 GB a month | End of day; IEX intraday not confirmed on the free plan | 30+ years daily, adjusted, with dividend and split fields; fundamentals are a paid add-on | "Internal use only": your own personal use, not displayed or shared with anyone else |
| Financial Modeling Prep (Basic) | Free account, one key | 250 calls a day, 500 MB per 30 days; many endpoints limited to a fixed symbol set | End of day | 5 years | Personal-use plan (from FMP's personal pricing page). The key goes in the URL |
| CoinGecko (Demo) | Free account, one key | 100 calls a minute, 10,000 a month | Minutes | 1 year daily and hourly | Attribution required |
| FRED | Free account, one key | Limits not published, may be set at any time | Release time | Decades | The key goes in the URL (`api_key`). The app must show "This product uses the FRED® API but is not endorsed or certified by the Federal Reserve Bank of St. Louis." Some series are third-party copyright; personal use only for those |
| OANDA (practice) | Free demo account, token | v20 REST and price stream on the practice server. At most 2 new connections a second and 100 requests a second on an open connection | Live, OANDA's own prices (not exchange data) | Since 2005 | Demo accounts aren't offered in every country |
| Upstox | An Upstox trading account (KYC), an app with a registered redirect URI, a daily login | NSE and BSE stocks, indices, F&O, MCX; v3 bars; a live market feed socket; option chain. 50 requests a second, 500 a minute, 2,000 per 30 minutes; a request over any window is rejected | Live | Minutes and hours since January 2022, days, weeks and months since January 2000. Per request: 1 to 15 minute bars a month at most, longer minutes and hours a quarter, days a decade | Private use only: storing for yourself is allowed without limit; showing it to other users of a website or app is not, free or paid. Access tokens expire at 3:30 AM the next day; no refresh token |
| Angel One SmartAPI | An Angel One account; a daily login with client code, PIN and TOTP through the API | Historical candles and live socket, free | Live | Not checked | Limits only from forum posts: candles 3 a second, 180 a minute, 5,000 an hour; 3 socket connections per client (not confirmed) |
| Tradier | A Tradier Brokerage account; its paper-trading token works the sandbox | US stock and option quotes and chains | Sandbox 15 minutes; no greeks; no streaming | Not for expired options | Tradier's docs say its APIs need a brokerage, partner or advisor account; a sandbox-only signup couldn't be confirmed |
| Alpha Vantage | Free key | 25 requests a day | | | Too small to carry a feature; not used |
| Twelve Data (Basic) | Free account | 8 credits a minute, 800 a day | | | "Internal non-display usage": drawing a chart is display. Not used |

Paid later (not used now): Zerodha Kite Connect (₹500 a month per key, history included since
February 2025; the free Personal plan has no market data), Alpaca Algo Trader Plus (SIP, $99 a month),
Massive paid plans (delayed or live stocks, options, futures), Finnhub paid, Twelve Data paid,
Databento and other futures feeds.

## What a user gets

### With no key

| Asset class | Charts | Live | Depth |
|---|---|---|---|
| Crypto spot and perpetuals | Binance, Coinbase, Kraken, Bybit, BloFin, every interval, 1s on Binance | Sockets, live | Since listing |
| Crypto options | Deribit chains and implied volatility (stage 9) | Live | Current |
| US stocks, ETFs, NDX | Yahoo, Nasdaq | Polled; delay not measured | Daily ~10 to 20 years; 1m about 30 days on Yahoo, today only on Nasdaq |
| US indices (SPX, DJI) | Yahoo | Polled | As Yahoo |
| Indian stocks and indices | Yahoo (`.NS`, `.BO`, `^NSEI`); screener: Nifty 100 | Polled; delay not measured | As Yahoo |
| Forex | Yahoo, then Kraken | Polled | Yahoo's; Kraken 720 bars |
| CME futures | Yahoo's continuous front month | About 10 minutes delayed, marked | As Yahoo |
| Options (US, India) | None | | |
| Fundamentals | US: SEC EDGAR (with a contact set, see Keys), Nasdaq; coins: CoinGecko | | SEC: every filed period |
| News | Crypto RSS; US: Nasdaq | | |
| Calendars | Economic: Forex Factory, this week. Earnings and dividends: Nasdaq, US only | | |

### With each free key

| Key | What it adds |
|---|---|
| Alpaca | US stocks from an official API: live IEX prices on socket for up to 30 symbols at once, 1m bars since 2016 for replay and backtests, US options chains with greeks (indicative), probably news |
| Finnhub | Live US quotes and a 50-symbol trades socket for watchlists, alerts and paper fills; company news, earnings calendar with estimates, basic financials, recommendations, insider trades, US market holidays |
| Massive (Polygon) free | Every US stock's daily bar in one call (screener and heatmap on official data, end of day); 2 years of daily bars, filled into the disk store in the background |
| Tiingo | 30+ years of adjusted daily bars for US stocks and ETFs, filled into the disk store in the background for deep backtests |
| FMP | A second fundamentals source, US, 5 years, 250 calls a day |
| CoinGecko Demo | Coin stats with a key's higher, steadier limit |
| FRED | US economic series as chart symbols (TradingView's ECONOMICS symbols) and US release dates with actual values |
| OANDA | Live forex and metals, OANDA's CFDs (`NAS100_USD`), history since 2005 |
| Upstox | Indian markets from an official API: live NSE and BSE prices, F&O and MCX, 1m bars since 2022, daily since 2000, option chains, a Nifty 500 screener |
| Angel One | The same for users with an Angel One account instead of Upstox |
| Tradier | For Tradier brokerage customers: a second US options chain, 15 minutes delayed, no greeks |

## Source chains

A chain lists sources in order; the first that answers serves. "Key" marks a source used only when
that key is set. A source marked "stand-in" serves another instrument and the chart says which. "Store"
is the disk bar store (see Caching): a chart reads it first and asks upstream only for what it lacks.

### Bars (charts, compare, replay, multi-chart, backtests, alerts)

| Asset class | Chain |
|---|---|
| Crypto spot | Store → Binance → Binance mirror → Binance.US → Coinbase (stand-in for USDT pairs) → Kraken (stand-in). Deep history for replay and backtests: Binance Vision monthly klines, then REST for the current month |
| Crypto perpetuals | Store → Binance USD-M → Bybit (stand-in); exchange-specific symbols use their own exchange only |
| US stocks, ETFs | Interactive: Alpaca (key) → store → Nasdaq (daily) or Yahoo (intraday) → the other one. Tiingo and Massive never serve an interactive load: their quotas (50 an hour, 5 a minute) would run out after a few symbol switches. They fill the store's daily bars in the background for symbols the user charts, watches or backtests, so a chart finds them there. With Alpaca, bars older than 15 minutes come from the SIP feed (every exchange's volume) and the last 15 minutes and live bars from IEX, and the legend says the recent volume is IEX only |
| US indices | Yahoo (`^GSPC`, `^DJI`), Nasdaq for NDX and COMP. With Alpaca: SPY, QQQ, DIA as stand-ins on request only, never silently |
| Indian stocks, indices, F&O | Upstox (key) → Angel One (key) → store → Yahoo (stocks and indices only) |
| Forex, metals | OANDA (key) → store → Yahoo → Kraken (stand-in). Gold keeps its PAXG stand-in |
| CME futures | Massive futures (paid, later) → Yahoo continuous, delayed |
| Economic series | FRED (key), as `FRED:<series>` symbols, daily or slower |
| Your own files | `CSV:` imports, as today |

### Live updates and trades

| Asset class | Source |
|---|---|
| Crypto | Binance kline and aggTrade streams on combined connections; Bybit, Coinbase, Kraken sockets for their own symbols (polling until each is built) |
| US stocks | Alpaca IEX socket (key, 30 symbols) → Finnhub trades socket (key, 50 symbols) → polling the bar chain |
| India | Upstox market feed (key) → Angel One socket (key) → polling Yahoo |
| Forex | OANDA price stream (key) → polling |
| Everything else | Polling, as today |

**Scarce socket slots** (Alpaca 30, Finnhub 50) go first to alerts, which run unattended, up to half the
slots; then to symbols on a visible chart; then to visible watchlist rows; then to any alerts left over.
What gets no slot is polled, and its freshness says so.

### Panels and other features

| Feature (stage) | Crypto | US | India | Forex, futures |
|---|---|---|---|---|
| Watchlist quotes (1b, 4) | Binance tickers, exchange tickers | Alpaca snapshots (key) → Finnhub quote (key) → Nasdaq watchlist quotes → Yahoo spark | Upstox quotes (key) → Yahoo spark | OANDA (key) → Yahoo spark |
| Alerts (4) | Shared live streams | Shared streams, else the bar chain's polls | Same | Same |
| Paper trading fills (4) | Live stream price | The best live price the user has; fills on delayed data are marked delayed in the order history | Same | Same |
| Screener (4) | Binance 24h tickers, all pairs; technical columns from the store | Nasdaq stock and ETF screeners (all listings, last close, cap, sector) → Massive grouped daily (key); prices overlaid from Alpaca snapshots (key); technicals from the store | Upstox quotes for the Nifty 500 (key) → Yahoo spark for the Nifty 100 | Not in stage 4 |
| Heatmap (4) | Binance 24h + CoinGecko caps, refreshed every 10 minutes at most (one `coins/markets` call per 250 coins) | Nasdaq screener caps and sectors, prices as the screener | Same source as the India screener | Not in stage 4 |
| Fundamentals, financials on the chart (4) | CoinGecko (Demo key or keyless) | SEC EDGAR → Finnhub (key) → FMP (key) → Nasdaq | None free and official; marked missing | n/a |
| News (4) | RSS | Finnhub company news (key) → Alpaca news (key) → Nasdaq | None in stage 4; marked missing | Finnhub market news (key); nothing keyless |
| Economic calendar (4) | n/a | Forex Factory (this week) + FRED release dates and actuals (key). Finnhub's economic calendar is premium | Forex Factory covers INR events | Same |
| Earnings, dividends, IPOs (4) | n/a | Earnings: Finnhub (key, with estimates) → Nasdaq. Dividends: Nasdaq (Finnhub's is premium). IPOs: Finnhub (key) | None in stage 4 | n/a |
| Options chains (9) | Deribit | Alpaca indicative (key) → Tradier (brokerage account, delayed) | Upstox option chain (key) | n/a |
| Volume candles (8) | Any bars with volume | Any source but Nasdaq intraday, which has no volume | Upstox, Yahoo | OANDA volume counts ticks, marked |
| Second intervals, tick bars (8) | Binance trades and aggTrades live; history from Binance Vision up to yesterday, today from REST `aggTrades` (see Gaps) | Alpaca IEX trades (key), IEX only, marked; full trades need a paid key | Upstox feed ticks (key) going forward; no free tick history | OANDA ticks (key) going forward |
| Footprint (8) | Binance aggTrades carry the taker side | Alpaca trades have no side: the tick rule infers it, marked | Upstox feed, inferred | n/a |
| TPO (8) | 1m or 30m bars | Same | Same | Same |
| Deep backtesting (9) | Binance Vision, 1m since listing | Alpaca 1m since 2016; Tiingo daily 30+ years | Upstox 1m since 2022, daily since 2000 | OANDA since 2005 |
| Bond screener (9) | n/a | FRED Treasury yields only; no free corporate bond source | None | n/a |

Forex Factory is the one place an unofficial source comes before an official one (FRED): FRED has no
forecasts, and TradingView's calendar shows actual, forecast and previous.

## Gaps by stage, and what fills them

| Stage | Gap | Decision |
|---|---|---|
| 3 | **Proxy setting** (a parity design row). `httpx.Client` uses `ProxyFromEnvironment`; the socket dialer has its own client | One proxy setting reaches `httpx.Client`, the live socket dialer and, from stage 4, the hub's sockets. The environment stays the default |
| 4 | **Symbol search and catalogues** for new providers | Each provider with a catalogue declares it: Upstox's instrument master file, OANDA's account instruments, Alpaca assets, Deribit instruments, refreshed daily into `data/cache/ref/`; FRED series by its live search endpoint. Search merges the catalogues of the keys that are set, after today's sources |
| 4 | **Sessions, holidays, pre- and post-market** for TradingView's market-status icon and extended hours | Trading hours per exchange are data in code. Holidays: a table per exchange in code (NYSE, Nasdaq, NSE, BSE, CME), updated yearly by a maintainer from each exchange's published list; Finnhub market status and holidays (key) confirm the US day; Upstox's market timings and holidays, if its API has them (not confirmed). Extended-hours bars: Yahoo `includePrePost=true` and Alpaca IEX, behind TradingView's "Extended trading hours" setting |
| 4 | **Dividends and splits** for adjusting bars and TradingView's "Adjust data for dividends" | Keyless: Yahoo chart events and Nasdaq dividend history. Keys: Tiingo's dividend and split fields; Alpaca corporate actions (not confirmed on the free plan). A split invalidates the stored months of that symbol |
| 4 | **Keyless crypto heatmap budget** | CoinGecko keyless refreshed every 10 minutes at most, under the limiter; with a Demo key, the key's budget |
| 8 | **Footprint and tick bars for today** | Vision files end yesterday. Today's trades come from REST `aggTrades` (1,000 a request) from 00:00 UTC, at backfill priority under the weight budget, with progress shown; from then on, the live stream |
| 9 | **Portfolios** | Currency conversion from ECB reference rates (keyless, daily), OANDA when set; dividends and splits as stage 4 |
| 9 | **Further screeners** (ETF, coin, DEX) | ETF: Nasdaq's ETF screener, already used. Coins: CoinGecko markets. DEX: GeckoTerminal's public API (CoinGecko's) or DexScreener, terms and limits to be checked then |
| 9 | **Options volume profile and expected move** | Deribit: per-strike volume and implied volatility, live, BTC and ETH. Alpaca indicative: greeks and implied volatility for expected move, trades 15 minutes late, so volume profile is delayed and marked. Upstox: India's chain, if its fields carry volume and IV (not confirmed) |

## Delays, gaps and how the app shows them

Every answer from a source carries a freshness, set by the provider's declaration and the user's plan:

| Freshness | Meaning |
|---|---|
| Live | Exchange or venue data as it happens |
| Live, partial | Live but from one venue (Alpaca IEX), volume undercounted |
| Delayed N min | Known delay (Yahoo CME futures: 10) |
| End of day | Last close only (Massive free, Tiingo daily) |
| Indicative | Derived prices (Alpaca options) |
| Not exchange data | A broker's own prices (OANDA) |
| Unknown delay | Unofficial sources not yet measured (Yahoo stocks, Nasdaq) |
| Stand-in | Another instrument (PAXG for gold, Coinbase's BTC-USD for BTCUSDT) |

`series.Chart` gets a `Freshness` (kind, delay, venue) next to `Provider` and `Notes`; quotes, panels
and alert events carry the same.

**On screen, as TradingView does it.** TradingView marks delayed and end-of-day data with a small
badge after the symbol in the legend and in the watchlist, with a tooltip saying why, and marks a
closed or pre-market session with its own icon. We follow that: the badge's look and wording are
measured on tradingview.com before they are built, like every other part. Our tooltip names the
source, the reason and what would fix it ("Delayed 10 minutes: CME charges for live futures data. A
Massive futures key makes it live.") with a link that opens Settings › Data at that provider.

**Missing data** never shows as an empty panel. The panel says what is missing and why ("No free
source has news for NSE stocks yet"), and when a free key would fill it, offers the key ("Add a free
Finnhub key for earnings estimates"). A chart that can't load names each source it tried, as the 502
message does today, in plain words. `Chart.Reached` keeps saying where history really starts.

**Unknown delays get measured.** Stage 4's measuring pull request measures Yahoo's and Nasdaq's delay
for US and NSE stocks during market hours against an official live source (Alpaca IEX, Upstox), and
whether they answer from a datacenter address at all. The measured numbers replace "Unknown delay".

## Rate limits: one hub per data folder

Every upstream request runs in the lock-holding app, or in the CLI's `Local` mode when no app runs.
Both use the same registry and limiter from `providers`. For live data the app is the hub:

- **Pages stop opening Binance sockets themselves,** with one exception below. From stage 4 the hub
  holds the upstream streams and fans them out to the desktop, every page and alerts. Alerts "as prices
  arrive" (a stage 4 row in the parity design) need these streams on the server anyway.
- **Binance streams are multiplexed.** The hub opens one combined-stream connection per Binance host
  (spot, futures), adding more only past 1,024 streams, and adds or drops streams with `SUBSCRIBE` and
  `UNSUBSCRIBE`, paced under the 5 messages a second limit (pings count too). A dropped connection
  resubscribes everything it carried; the 24-hour cut is taken ahead of time by opening the next
  connection first. This keeps far from the 300 connections per 5 minutes rule and makes reconnects
  one event, not one per chart.
- **Per-client subscriptions on the one event stream.** A page subscribes with `POST
  /api/live/subscribe` carrying its existing client id (`x-tc-client`), and its market data arrives on
  the same `/api/events` stream as state events. No second stream: Chrome allows six HTTP/1.1
  connections per host, and stage 1c already records a seventh tab hanging. Each client's queue keeps
  only the newest message per stream (a kline replaces the kline before it; trades for footprint are
  batched per 100 ms), and when a client falls behind, market data is dropped, never the stream. State
  events keep stage 1c's rule (close the stream; the page reloads state). The SSE response carries
  `X-Accel-Buffering: no`, and the README tells reverse-proxy users to turn buffering off.
- **One limiter per source,** a token bucket set below the published limit (Binance by request weight,
  read from its `X-MBX-USED-WEIGHT-1M` header; Coinbase 8 a second; Finnhub 50 a minute; Massive 5 a
  minute; Alpaca 180 a minute; Upstox 40 a second, 450 a minute, 1,800 per 30 minutes; OANDA 2 new
  connections a second), and for daily or monthly quotas (Tiingo, FMP, CoinGecko) a budget counted in
  `data/usage.json` so a restart doesn't reset it.
- **Priorities.** When a source is short, requests wait in this order: a chart the user is looking at;
  live polls; watchlist quotes; alerts; screener and heatmap; background backfill. Backfill stops first,
  and a chart load never waits behind it.
- **429 and bans.** `Retry-After` is obeyed; Binance's 418 rests the host for the time it says; Yahoo
  rests 10 minutes as today. A source resting shows in the status dot's list with the time it comes back.
- **Coalescing.** The in-memory cache's in-flight sharing stays. Today it only joins charts asking for
  the same bar count; with the store, charts read stored bars and the hub fetches the newest bars once
  per symbol and interval, whatever count each chart wants. Quotes for many symbols go in batch calls
  wherever a source has one (Alpaca snapshots, Binance tickers, Nasdaq watchlist, Yahoo spark, Upstox's
  multi-instrument quote).
- **Keys aren't IP-shared.** Limits that count per key (Finnhub, Alpaca) apply to whoever uses the key.
  A user running two TradeCraft installs on one key shares the quota; settings says so.

**The CLI without an app.** `Local` mode has its own limiter (one process at a time asks the sources,
since an app starting meanwhile makes the next command go to it). It reads the store and the keys, and
writes the store and `data/usage.json` only under the data folder's lock, taken per write as alert
changes do today. If an app has taken the lock in the meantime, the write is skipped and the bars stay
in the CLI's memory; the next command goes to the app.

## A server on another machine

People will run `tradecraft-server` on a Raspberry Pi or a cloud host and open it from other machines.
What that means:

- **Host names.** The host check stays (it is the defence against DNS rebinding) and gains a list of
  extra names the owner sets on the host (`-host-name pi.local`, or one per reverse proxy). Without it,
  such a server answers 403, as now.
- **Upstream access follows the server's address.** On a US cloud host, binance.com refuses the
  server, so crypto falls to stand-ins; Yahoo and Nasdaq are reported to block datacenter addresses (not
  confirmed). When the hub reports Binance unreachable, a page may dial Binance's socket from its own
  browser, as stage 1c does today, for its own charts only. The README recommends a home machine over a
  cloud host for keyless data.
- **Daily logins.** Upstox redirects to the URI registered in the user's Upstox app, exactly. TradeCraft
  uses one fixed loopback address for it (port and path chosen by the builder, not "first free port"),
  which the settings row shows for the user to register. On a headless server the redirect lands on the
  viewer's machine and fails; the page then asks the user to paste the address from that failed
  redirect, which carries the one-time code, and the server exchanges it. That paste is a credential, so
  it follows the key-entry rule below. Angel One logs in through its API with client code, PIN and a TOTP
  code: the user types the day's TOTP code in the settings row; the TOTP seed is never stored. (Upstox's
  docs also list a TOTP login API and an "access token request" flow; not examined.)
- **The desktop app doesn't attach to another machine's server.** It shows "already running" for a
  headless server on the same folder, as `runRunning` does, and a desktop app plus a Pi are two hubs with
  two key stores and two alert checkers. A thin-client desktop (`internal/webclient` already implements
  `shell.Data` over HTTP) is possible later and not planned.

**Pairing.** Every request that doesn't come from loopback needs a paired session, reads included:

- The host shows a pairing code in its terminal and in the desktop app's Settings, with its expiry.
- A page from another machine opens on a "Pair this browser" screen and nothing else. A correct code
  gives that browser a session cookie (`HttpOnly`, `SameSite=Strict`); attempts are limited (a few a
  minute per address, then a pause).
- Settings on the host lists paired browsers with when they were last seen, and revokes them.
- The code crosses the network in clear text unless the server is behind TLS, so it is short-lived and
  meant for a trusted network; the README says so.
- **Keys and login pastes are never entered from another machine** in stage 4: only in the host's
  desktop app, a page on the host itself (loopback), or `tradecraft keys` on the host. If the server
  later gets its own TLS, key entry over it can be reconsidered. Paired pages see which keys are set,
  masked, and nothing more.

## Caching and storage

| Layer | Holds | Where | Kept |
|---|---|---|---|
| In-memory cache | Every answer, short TTL, in-flight sharing | `httpx.Shared` | As today |
| Bar store | Closed bars per source, symbol and base interval (1s, 1m, 1h, 1D), with their freshness | `data/cache/bars/<source>/<symbol>/<interval>/<YYYY-MM>.bin`, daily bars in a file a decade, `1D/<YYYY>s.bin` (`2020s.bin`) | Until the size cap (2 GB by default, a setting, counted in whole 4 KB blocks) evicts the least recently used file |
| Trade store (stage 8) | Trades per source, symbol and day | `data/cache/trades/<source>/<symbol>/<YYYY-MM-DD>.bin` | Same cap |
| Reference cache | Symbol catalogues (a day), fundamentals (a day), calendars (an hour), news (5 minutes), Forex Factory (an hour at least) | `data/cache/ref/` | TTL |

- **Closed bars only.** The forming bar is never stored. A file is compressed when its month
  (for daily bars its decade) ends; the current one is appended to. Bars are 48 bytes raw (time and five numbers), so a year of
  1m bars for one symbol is about 25 MB before compression.
- **Per source, never mixed.** Bars from a stand-in or another source are stored under that source, so
  a cache can't turn Coinbase bars into Binance history. A chart reads the store for its chain's sources
  first, then asks upstream only for what the store lacks: the newest bars, or older ones when the user
  scrolls back or replay starts earlier.
- **Background fill.** Tiingo and Massive daily bars are fetched at backfill priority for the symbols
  the user charts, watches, screens or backtests, within their hourly, daily and monthly budgets
  (Tiingo's 500 distinct symbols a month included), so the store holds deep daily history before it is
  asked for.
- **Replay and backtests** read the store and fill gaps through the limiter at backfill priority,
  showing progress ("Loading 2019 to 2021 from Alpaca, 40%"). Deep crypto history comes from Binance
  Vision files in one download per month instead of hundreds of REST pages.
- **Binance Vision data stays with the host's owner.** It serves replay and backtests, which §4.1 allows
  as personal research. Serving Vision-derived bars to paired browsers of other people would be the
  "hosting" §4.3 forbids, so while other browsers are paired, Settings says so as it does for
  personal-use keys.
- **Removing a key deletes what it fetched.** Finnhub's terms require deleting data when access ends;
  doing this for every key keeps one simple rule.
- **The cache is private.** It lives in the data folder, never in git, and isn't part of any export
  except the user's own CSV export of a chart, as today.
- **Adjustments.** Daily stock bars are stored as the source sends them (split-adjusted for Tiingo,
  Alpaca with `adjustment=split`); dividend adjustment is computed on read from the dividends above.

## Keys: the settings screen and where keys are stored

**The screen.** TradingView has no data-keys screen, so this is ours, drawn in TradingView's Settings
dialog style as a "Data" section after its own sections, on both surfaces. One row per provider,
grouped by asset class:

```
 Data
 ─────────────────────────────────────────────────────────────────────
 US stocks
   Alpaca        Live IEX prices, 1m history since 2016, options      ● Works
                 Key ID [PK••••••••3F2Q]  Secret [••••••••]  [Test] [Remove]
   Finnhub       Live quotes, news, earnings, fundamentals            ○ Not set
                 [Get a free key ↗]  Key [                ]  [Save]
   Tiingo        30 years of daily bars, filled in the background   312 of 1,000 today
 India
   Upstox        Live NSE/BSE, F&O, history since 2000   ● Logged in until 03:30
                 Redirect URI to register: http://127.0.0.1:<port>/oauth/upstox  [Log in again]
 ...
 Keys stay on this computer and go only to their own provider.
```

- Each row says in one line what the key adds, links to the provider's sign-up page, tests the key on
  save (today's `feedProbes`), shows its quota use, and says when a key is personal-use only.
- **Upstox and Angel One** need a daily login, not just a key (see "A server on another machine"). The
  row shows when the token expires, and the chain falls back to Yahoo, marked, once it has.
- **SEC contact.** SEC EDGAR asks every client to name itself and a contact email. TradeCraft sends
  `TradeCraft/<version>` plus the contact the user types in this screen, to SEC only, and never writes it
  to a log. With no contact set, SEC isn't asked and fundamentals use the next source. (My call; no
  address is ever filled in for the user.)
- **The web page never holds a key.** Keys are entered only on the host (see Pairing). A page on the
  host sends a new key to the server once and gets back only a masked form and the test result.
- **Headless installs** (a Raspberry Pi) add keys with `tradecraft keys set <provider>` or environment
  variables `TC_KEY_<PROVIDER>_<FIELD>`, which win over stored keys and aren't shown as editable.
- **Keys in URLs.** FRED and FMP take the key as a query parameter, so "only in headers" can't hold for
  every provider. The registry's rule instead: a URL is redacted (key parameters replaced) before it
  reaches a log, an error message, `Health`, a 502 text or a cache key, and a provider that takes a
  header gets the header.

**Where keys live.** In the operating system's credential store, else a file:

- **macOS:** the login keychain through `zalando/go-keyring`, which runs `/usr/bin/security -i` and
  writes the command, with the secret base64-encoded, to its standard input, so the secret never appears
  in a process list. The trade-off, stated in Settings and the README: items written through `security`
  trust `/usr/bin/security`, so any program running as the same user can read them without a prompt.
  That is about the protection of an owner-only file, with the keychain's encryption at rest on top.
  Writing through Security.framework would tie items to the app's code signature, but unsigned
  `go build` binaries change identity on every build, so users of the start scripts would get an
  "allow access" prompt after every update, and the CLI another. go-keyring until binaries are signed
  (stage 5); then reconsider.
- **Windows:** the Credential Manager (`CredWriteW`, pure Go through `danieljoos/wincred`, which
  go-keyring uses).
- **Linux:** the Secret Service over D-Bus (`godbus`, already in `go.mod` as an indirect dependency). A session without a running
  Secret Service (many tiling window managers, every headless server) falls back to the file, and the
  screen says so.
- **The file:** `data/secrets.json`, created with owner-only permissions (0600).
- The CLI's `Local` mode reads keys the same way, as its own binary.

**Moving from `data/feeds.json`.** On first start, keys found in `feeds.json` are copied into the store,
the file is renamed `feeds.json.imported`, and the README says so. `feeds.json` keeps working when it
exists, read after the store, for users who keep editing it.

## How paid providers plug in

A provider is a Go type registered in `internal/providers`:

```go
type Provider interface {
	ID() string                       // "alpaca"
	Declare(Plan) Declaration         // what it serves on the user's plan
	Fields() []KeyField               // what the settings row asks for
	Probe(ctx context.Context) error  // the Test button
}

type Declaration struct {
	Serves      []Capability  // {asset class, data kind: bars|trades|quotes|fundamentals|news|calendar|options|screener|catalogue}
	Freshness   Freshness     // per capability
	Limits      []Limit       // per second, minute, half hour, day, month; per IP or per key; socket slots
	Terms       Terms         // personal only, display allowed, attribution text, delete on removal
	Interactive bool          // false: fills the store in the background only (Tiingo, Massive free)
	Rank        int           // where it goes in a chain: paid live before free live before delayed before EOD
	Headers     httpx.Headers // per-provider headers (Nasdaq's browser User-Agent and Origin, Yahoo's bare one)
}
```

plus the methods for the kinds it serves (`Bars`, `Stream`, `Quotes`, ...). Chains are built from the
declarations: a paid live source ranks before a free live one, live before delayed before end of day,
official before unofficial. A plan field (`"feed": "sip"`, Massive's plan) changes the declaration, so
a paid Alpaca key moves SIP to the front, or a paid Massive key makes Massive interactive, without new
code. Adding Zerodha Kite or Databento later is a new file, a settings row from `Fields`, and tests; no
feature changes. Providers stay compiled in; no plug-in binaries or scripts. A user can reorder sources
within an asset class only in a later stage, if asked for.

## Terms and attribution, in the app

- **CoinGecko:** "Data from CoinGecko" with a link wherever its figures show.
- **FRED:** the notice quoted above in the about box and the Data settings, and on FRED charts' tooltips.
- **Binance Vision:** nothing to show while data stays with the host's owner; TradeCraft never ships
  it. The README and the landing page name Binance only as a data source, never in marketing (§8.3).
- **Personal-use keys and Vision data** (Finnhub, Tiingo, FMP, Upstox, Binance Vision): while browsers
  from other machines are paired, Settings says that showing that data to other people may break the
  provider's terms. TradeCraft doesn't block it; the user decides.
- **User-Agent:** each provider declares its own headers. Today's stay as they are: Nasdaq gets the
  browser User-Agent it needs (it stalls others), Yahoo the bare `Mozilla/5.0`. New official APIs get a
  generic `TradeCraft/<version>`. Any change to an existing source's headers is tested against it first.
  Never a name, an email or a machine id, except the SEC contact the user types.

## Risks

| Risk | Effect | What we do |
|---|---|---|
| A server opened to the network is open to everyone on it (see "What a server reachable from other machines exposes today") | Tokens in webhook URLs readable, state and alerts changed, the server stopped, requests forged from the host | Pairing, as the first item below, before stage 4 |
| Yahoo closes or blocks its unofficial endpoints | No keyless intraday for stocks, no keyless India, forex or futures | Official keys rank first; Yahoo stays a marked fallback; every chain ends with a clear "add a key" message, not a blank chart |
| Nasdaq's site API changes or blocks | Keyless US daily bars, screener, calendars, news and financials lose their source | SEC EDGAR for financials; Massive grouped daily and Alpaca snapshots for the screener; Finnhub for calendars and news |
| A server on a cloud host: binance.com refuses US addresses; Yahoo and Nasdaq reported to block datacenters | Crypto on stand-ins, keyless stocks empty | Pages dial Binance themselves when the hub can't; the README recommends a home machine; the measuring PR checks datacenter answers |
| Free tiers shrink (Alpha Vantage fell to 25 a day; IEX Cloud closed in August 2024; Stooq added keys and a captcha in 2026; Polygon's free plan is end-of-day only) | A key stops adding what Settings promises | Declarations live in one file per provider; the probe notices a changed answer; the README lists sources with the date last checked |
| Forex Factory blocks the feed or changes it | Economic calendar empties | FRED for US releases; one fetch an hour at most; the panel says the calendar is unavailable |
| Binance blocked in a country | Crypto falls to Coinbase and Kraken, stand-ins | As today; Bybit too is region-blocked |
| The repository ships market data: 50,000 hours of BTCUSDT fetched from Binance's API (`internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz`), under terms not reviewed | A takedown or a licence problem for the repository | Replace it now with generated bars (decision 15); a separate code change, not part of this design |
| Indian broker APIs: daily login, KYC accounts, private-use terms, business onboarding paused | Only users with an Upstox or Angel One account get official Indian data; India stays Yahoo-only for others | Say so in Settings; no NSE website scraping (the parity design's anti-goal on scraped exchange data) |
| Personal-use terms vs a self-hosted install shared on a network | A user may break a provider's terms | The warning above; nothing shared by TradeCraft itself |
| A provider ties limits to the key across installs | Quotas run out sooner than the screen predicts | The usage counter reads the provider's own headers where it sends them |
| Keys readable by any program of the same user (macOS `security`, the fallback file) | A malicious program running as the user reads the keys | Stated on screen; reconsidered at stage 5 and kept on go-keyring, since the CLI, the server and start-script builds read the same keys (stage 5 overview, decision 9); environment variables for servers |
| The event stream carrying market data kicks slow clients | Pages resync state for nothing | Market data coalesced and dropped per client, never closing the stream |

## What stage 4's plan takes from this

In order; each is a pull request or part of one, with the README updated each time.

1. **Security fix: pairing for every non-loopback request** (see "A server on another machine"). It
   doesn't depend on anything else here and can come before stage 4: the pairing code and session, the
   attempt limit, the list of paired browsers with revoke, the host-name list, and no key entry from
   another machine. It closes today's exposure of state, alerts' webhook tokens, shutdown, the PTQ kill
   switch and the webhook tester.
2. **Measure the unknown delays** of Yahoo and Nasdaq for US and NSE stocks, and whether they answer
   from a datacenter address.
3. **Provider registry and declarations** in `providers`, behind today's `GetCandles`, `GetQuotes` and
   `marketinfo` functions, with today's chains rebuilt from declarations and the existing tests passing
   unchanged. URL redaction as a registry rule. `Freshness` added to `series.Chart`, quotes and panel
   answers.
4. **The limiter, priorities and `data/usage.json`,** shared by the app and the CLI's `Local` mode, with
   the CLI's writes under the lock.
5. **Keys:** the credential store (go-keyring, the trade-off stated), the file fallback, `feeds.json`
   import, `tradecraft keys`, environment variables.
6. **Settings › Data** on both surfaces, with the providers that exist today (Alpaca, Massive, OANDA)
   and the new free ones stage 4 needs: Finnhub, Tiingo, FRED, CoinGecko Demo, Upstox (with its fixed
   redirect address and the paste fallback).
7. **Freshness on screen:** the legend and watchlist badges, measured on tradingview.com first; the
   missing-data messages; sessions, holidays and the market-status icon; extended hours.
8. **Shared live streams in the hub:** combined Binance connections with `SUBSCRIBE`, per-client
   subscriptions on the one event stream with coalescing and drop-not-close, socket-slot priorities,
   `X-Accel-Buffering: no`. Pages stop dialling Binance except when the hub can't reach it.
9. **The bar store** with background fill (Tiingo, Massive) and backfill at low priority, used by
   replay (stage 3's replay keeps working from the network until then), backtests and screener
   technicals. Symbol catalogues in the reference cache.
10. **The panels' sources** as listed under Source chains: screener, heatmap, fundamentals and
    financials on the chart (SEC EDGAR first), news, calendars (FRED added), dividends and splits,
    paper trading fills marked by freshness, alerts on financial figures.
11. **Attribution and terms text** (CoinGecko, FRED, personal-use and Vision warnings).

Stage 3 needs from this only the proxy setting reaching both HTTP and sockets. Compare, replay and
multi-chart use today's chains; replay should load bars through one function the bar store can later
sit behind.

## Decisions for the owner to check

1. Approach A: a provider registry and limiter in `providers`, one hub in the lock-holding app, used by
   the CLI's `Local` mode too.
2. Pages stop opening Binance sockets; the hub holds combined connections and sends each page only the
   streams it subscribed to, on its one event stream. A page dials Binance itself only when the hub
   can't reach it.
3. US stocks: Alpaca first for charts, then the store, then Nasdaq and Yahoo. Tiingo and Massive fill the
   store in the background and never serve an interactive load. With Alpaca, SIP history plus IEX for
   the last 15 minutes and live, marked.
4. India's official route is the user's own Upstox (or Angel One) account with a daily login: Upstox on a
   fixed redirect address with a paste fallback for headless servers, Angel One with the day's TOTP code
   typed in; the TOTP seed is never stored. No NSE website scraping; Zerodha only as a paid plug-in later.
5. Yahoo and Nasdaq stay as keyless fallbacks, marked "unknown delay" until measured, because nothing
   official and keyless covers stocks.
6. SEC EDGAR is the first fundamentals source, asked only after the user types a contact, which goes to
   SEC only and never into a log.
7. Forex Factory stays the economic calendar, with FRED added: the one place an unofficial source comes
   before an official one, because FRED has no forecasts.
8. No news or fundamentals for India in stage 4; the panel says so.
9. Options in stage 4: none. Options chains come in stage 9 from Alpaca's indicative feed, Tradier (for
   its brokerage customers), Upstox and Deribit. Alpaca news on the free plan is checked when its row
   is built.
10. Pairing gates every non-loopback request, reads included; keys and login pastes are entered only on
    the host. Keys go in the OS credential store (go-keyring on macOS, knowing any same-user program can
    read them), else a 0600 file.
11. Bars are cached on disk per source, closed bars only, 2 GB cap by default; removing a key deletes its
    data; the CLI writes the store only under the lock.
12. A "Data" section in Settings, ours in TradingView's dialog style, since TradingView has none.
13. Alpha Vantage and Twelve Data aren't used: 25 requests a day, and a non-display licence.
14. The ideas panel isn't built (community is a non-goal).
15. The Binance chart fixture is replaced now, in its own code change, by generated bars rather than
    re-sourced from Binance Vision. Re-sourcing would put a CC BY-NC-SA 4.0 file, with its non-commercial
    and share-alike terms, into an MIT/Apache repository, and a chart benchmark isn't clearly among the
    uses Vision's §4.1 lists. Generated bars (a seeded random walk with volatility clustering, gaps and
    volume, 50,000 hours, deterministic) carry no terms. The golden images and the benchmark numbers in
    `docs/desktop-perf.md` are redrawn and re-measured in that change. The recorded fixtures in
    `quant-terminal/test/fixtures` and `internal/server/testdata` get the same review there.
16. The desktop app doesn't attach to a server on another machine; desktop plus a Pi are two hubs.

## Left to the builder

The registry's package layout and names; the bar file format beyond "48 bytes a bar, monthly files,
compressed when closed"; the event format for subscriptions and market data; the exact token bucket
numbers within the published limits; the pairing code's length, lifetime and attempt limit; the fixed
Upstox redirect port and path; the generator's parameters for the replacement fixture.

## Sources checked

On 9 December 2026: Alpaca market data plans (docs.alpaca.markets, "About Market Data API"); Finnhub
pricing page and its API specification (`finnhub.io/static/swagger.json`, the `premium` field per
endpoint) and terms of service; Massive pricing and knowledge base (grouped daily on Stocks Basic);
Tiingo pricing; FMP's personal pricing page (through search results; the site refused a direct fetch);
Alpha Vantage premium page; Twelve Data pricing; CoinGecko API pricing; FRED API terms of use; SEC
"Accessing EDGAR data"; OANDA v20 introduction and best practices; Upstox v3 historical candle docs,
rate limiting page, API usage policy and token docs; Zerodha's Kite Connect pricing (support pages and
announcements via search); Angel One SmartAPI (forum only); Tradier docs (via search; its pages
returned 404); Binance `exchangeInfo`, spot limits page, WebSocket streams doc and `binance-public-data`
README and terms; Bybit and Coinbase rate-limit pages; Kraken's spot REST limits page; Deribit rate
limits; Yahoo's developer API terms; `zalando/go-keyring`'s `keyring_darwin.go`; Forex Factory and Stooq
(forum posts and issue reports only); Dukascopy (not used: terms not found). Revised after a review the
same day, whose points were checked against these pages and the code on `design/data-sources` and
`web/stage-1c`.

Nothing about the owner was put into any request.
