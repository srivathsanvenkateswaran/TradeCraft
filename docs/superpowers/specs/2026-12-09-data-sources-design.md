# Data sources

Status: draft for the owner's approval, 2026-12-09. Written before stage 4 is planned. It builds on
`2026-12-07-parity-design.md` ("the parity design") and the live-data part of
`2026-12-06-native-desktop-design.md`. Where this document and the README's data tables differ, this
document says where the code goes next; the README keeps describing what ships.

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
- One place in the program asks the sources, so the desktop app, every open page, alerts and
  background work share one rate limit per source.
- History is kept on disk, so replay and backtests don't fetch the same bars again.
- A paid provider is one Go file and a registration, with no change to features.

## Non-goals

- A TradeCraft data service, proxy or shared key. Nothing is fetched on a user's behalf by us.
- Exchange-licensed real-time data for stocks, futures or options without the user's own paid key.
- TradingView's community: ideas, chat, published scripts. The parity design leaves it out, so the
  "ideas" panel is not built. (My call, following the parity design's non-goals.)
- Placing orders. Paper trading only.

## Anti-goals

- A feature that only works with a paid key, where a free source could carry a lesser version.
- Showing delayed or stand-in data as if it were live.
- A key, or anything about the user, sent anywhere but the provider it belongs to.
- Bundling or republishing market data in the repository or releases (see Risks: the chart fixture).

## What there is today

All upstream requests go through `internal/providers` (charts, search, quotes, screeners) and
`internal/marketinfo` (news, financials, calendars), both in the one process that holds the data
folder's lock: the desktop app, `tradecraft serve` or `tradecraft-server`. A second process forwards to
the holder.

- **Chains.** `loadCandles` builds a fallback chain per exchange prefix and `tryChain` takes the first
  source with bars. A `standIn` link (Coinbase for a Binance USDT pair, PAXG for gold, Yahoo's
  continuous future for CME) serves another instrument and says so in `Chart.Notes`.
- **Keyless sources:** Binance (and its `data-api.binance.vision` mirror, Binance.US), Binance USD-M
  futures, Bybit, BloFin, Coinbase, Kraken, Deriv, Yahoo's chart and spark endpoints, Nasdaq's site
  API (bars, quotes, screener, financials, news, earnings and dividend calendars), CoinGecko's public
  API, Forex Factory's weekly calendar feed, Cointelegraph and Decrypt RSS.
- **Keys:** Alpaca, Polygon (now Massive) and OANDA, read from `data/feeds.json`, sent only in request
  headers. A key provider that rate limits or refuses is skipped for a minute.
- **Cache:** `httpx.Shared`, 400 entries in memory, with in-flight de-duplication; bar TTLs from 1.5 s
  below 1m to a minute from 1D. Nothing is kept on disk.
- **Live:** the desktop opens Binance kline sockets itself; everything else polls through the cache
  every 3 s (crypto) or 10 s. The web page (stage 1c) opens Binance's socket from the browser and
  polls through the server.
- **Health:** `providers.Health` keeps each source's last outcome; the status dot shows it.
- **What the user sees:** `Chart.Provider` and `Chart.Notes` reach the browser version's legend. The
  desktop shell carries `Provider` but shows no notes yet.

## Approaches

| Approach | Trade-off | |
|---|---|---|
| **A. A data hub in the lock-holding process, with a provider registry.** Each source is a provider that declares what it serves (asset classes, data kinds, freshness per plan, limits, the key fields it needs). Chains are built from the registry. All requests pass one limiter per source, a disk store keeps history, and live streams are opened once and shared with the desktop, the pages and alerts. | One rewrite of `providers` into a registry, done stage by stage behind today's functions. Settings, notes and paid providers all come from the declarations. | **My pick** |
| B. Keep the hand-written chains in `loadCandles` and add keys and sources case by case. | Least work now. Each new source touches every chain; settings, freshness labels and limits stay scattered; pages and alerts keep their own sockets and polls. Stage 8's trade data and stage 9's bulk history don't fit. | Rejected |
| C. Lean on an outside aggregator (OpenBB, a hosted proxy, a Python sidecar). | Many sources at once. Adds a runtime and a second language, or a hosted service the owner would run, which the "no TradeCraft server in the middle" rule excludes. | Rejected |

## The sources

Checked on the providers' own pages on 9 December 2026 unless marked. "Not confirmed" means I couldn't
find it on the provider's page and the number comes from forums, other sites or the existing code.

### Keyless

| Source | Official? | Serves | Limits | Delay | History | Terms that matter |
|---|---|---|---|---|---|---|
| Binance spot REST and WebSocket | Yes, public API | Crypto bars, trades, aggTrades, 24h tickers, depth | 6,000 request weight a minute per IP (read from `exchangeInfo`); 429 then an IP ban of 2 minutes to 3 days for repeat offenders. Sockets: 5 incoming messages a second, 1,024 streams per connection, 300 connection attempts per 5 minutes per IP, 24 h per connection | Live | Listing date, 1s to 1M | API terms not reviewed (see Risks). Blocked in some countries, hence the mirror and fallbacks |
| Binance Vision (`data.binance.vision`) | Yes | Daily and monthly zip files: spot and futures klines (1s to 1mo), trades, aggTrades | Files; no stated limit | Next day | From listing (exact start not stated) | CC BY-NC-SA 4.0 plus Binance's terms: personal backtesting allowed; commercial use, resale and hosting not; redistributed derived work must credit Binance Vision |
| Binance USD-M futures, Bybit, BloFin | Yes | Perpetual bars, funding, open interest | Bybit: 600 requests per 5 s per IP; 500 socket connections per 5 minutes. Others not checked | Live | Exchange's own | Bybit is also blocked in some countries |
| Coinbase Exchange | Yes | Crypto bars, ticker, trades | 10 requests a second per IP, bursts to 15 | Live | 300 bars per request | |
| Kraken | Yes | Crypto bars, ticker, trades | Per-key counter documented; public limit not stated (not confirmed) | Live | 720 bars per interval | |
| Deribit | Yes | Crypto options chains, implied volatility, BTC and ETH | Public requests limited per IP; default about 20 a second, `ticker` and order book 1 a second | Live | | |
| CoinGecko public (no key) | Yes | Coin market cap, supply, ATH | Not stated for keyless use (not confirmed) | Minutes | | Attribution required on the Demo plan; assume the same |
| Yahoo chart, spark, search | No: unofficial endpoints | Stocks (US, NSE, BSE, world), indices, futures (`NQ=F`), forex, crypto | Undocumented; 429s seen from this code on 15 Oct 2026, IP blocks reported lasting hours to a day | Futures about 10 minutes (CME). Others not measured | 1m: 7 days, 2m to 30m: 60 days, 1h: 730 days, daily: decades (from the code) | Yahoo's API terms forbid deriving income and sharing; Yahoo Finance data isn't covered by any public API terms |
| Nasdaq site API (`api.nasdaq.com`) | No: the website's own API | US bars (10 years daily, today's 1m without volume), quotes, screener (every stock), financials, news, earnings and dividend calendars | Undocumented | Not measured | Daily ~10 years; intraday today only | No published terms for this API |
| Forex Factory weekly feed | No: a public file | Economic calendar with impact, forecast, previous | Reported 2 requests per 5 minutes per file; over it, a "Request Denied" page for 5 minutes (forum posts, not confirmed) | Minutes | This week only | Content copyright Fair Economy, Inc. |
| Deriv | Yes, public socket | Synthetic indices, Deriv forex | Not checked | Live | About a year daily | |
| SEC EDGAR (`data.sec.gov`) | Yes | US company filings and XBRL facts: every reported figure, every period | 10 requests a second; a declared User-Agent naming the requester and a contact email | Filing time | All XBRL filings (2009 on) | Public data. The User-Agent rule needs the user's own contact (see Keys) |
| RSS feeds (Cointelegraph, Decrypt, others) | Yes, published feeds | Headlines | Polite polling | Minutes | | Headline and link only; the article stays on the publisher's site |

### Free keys a user can sign up for

| Provider | Needs | Free tier | Delay | History | Terms that matter |
|---|---|---|---|---|---|
| Alpaca (Basic) | Free account (paper is enough), key pair | US stocks: real-time IEX trades and quotes, 30 socket symbols, 200 REST calls a minute. Options: "indicative" feed, 200 socket quotes. News (Benzinga) through the same key (free-plan access not confirmed on Alpaca's current pages) | Stocks live (IEX only). Options trades 15 minutes, quotes "modified" | Stocks since 2016; historical SIP requests may not cover the latest 15 minutes | Market data agreement not reviewed (not confirmed) |
| Finnhub (free) | Free account, one key | 60 calls a minute, 30 a second cap. Free: real-time US quote, US trades socket for 50 symbols, company and market news, earnings and IPO calendars, basic financials, financials as reported, profile, peers, recommendations, insider trades, market status and holidays. Premium (not free): stock, forex and crypto candles, economic calendar, dividends, splits, ticks, bid-ask, index constituents | Live (US) | News 1 year (not confirmed) | Personal use only; no redistribution of data or derived results; data deleted when a subscription ends. No attribution clause |
| Massive, formerly Polygon (Stocks Basic) | Free account, one key | 5 calls a minute, all US tickers, 2 years, end-of-day only. Grouped daily (every stock's day bar in one call) for past days | End of day | 2 years | Not reviewed |
| Tiingo (Starter) | Free account, one key | 50 requests an hour, 1,000 a day, 500 distinct symbols a month, 1 GB a month | End of day; IEX intraday (not confirmed on the page) | 30+ years daily, adjusted; 5 years of fundamentals (fundamentals are a paid add-on) | "Internal use only": your own personal use, not displayed or shared with anyone else |
| Financial Modeling Prep (Basic) | Free account, one key | 250 calls a day, 500 MB per 30 days; many endpoints limited to a fixed symbol set | End of day | 5 years | Personal-use plan (from FMP's personal pricing page) |
| CoinGecko (Demo) | Free account, one key | 100 calls a minute, 10,000 a month | Minutes | 1 year daily and hourly | Attribution required |
| FRED | Free account, one key | Limits not published, may be set at any time | Release time | Decades | The app must show "This product uses the FRED® API but is not endorsed or certified by the Federal Reserve Bank of St. Louis." Some series are third-party copyright; personal use only for those |
| OANDA (practice) | Free demo account, token | v20 REST and price stream on the practice server | Live, OANDA's own prices (not exchange data) | Since 2005 | Rate limits not stated on the page (not confirmed). Demo accounts aren't offered in every country |
| Upstox | An Upstox trading account (KYC), an app, a daily login | NSE and BSE stocks, indices, F&O, MCX; v3 bars: minutes and hours since January 2022, days, weeks and months since January 2000; a live market feed socket; option chain | Live | As above | Private use only: storing for yourself is allowed without limit; showing it to other users of a website or app is not, free or paid. Access tokens expire at 3:30 AM the next day; no refresh token |
| Angel One SmartAPI | An Angel One account, TOTP login | Historical candles and live socket, free | Live | Not checked | Limits only from forum posts: candles 3 a second, 3 socket connections per client (not confirmed) |
| Tradier (sandbox) | Free developer account | US stock and option quotes and chains | 15 minutes; no greeks; no streaming | Not for expired options | Not reviewed |
| Twelve Data (Basic) | Free account | 8 credits a minute, 800 a day; US stocks, forex, crypto | Real-time per its page | Not stated | "Internal non-display usage", not for commercial use |
| Alpha Vantage | Free key | 25 requests a day | | | Too small to carry a feature; not used |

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
| US stocks, ETFs, NDX | Yahoo, Nasdaq | Polled; delay not measured | Daily ~10 to 20 years; 1m 7 days on Yahoo, today only on Nasdaq |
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
| Finnhub | Live US quotes and a 50-symbol trades socket for watchlists, alerts and paper fills; company news, earnings calendar with estimates, basic financials, recommendations, insider trades, market holidays |
| Massive (Polygon) free | Every US stock's daily bar in one call (screener and heatmap on official data, end of day); 2 years of daily bars |
| Tiingo | 30+ years of adjusted daily bars for US stocks and ETFs, for deep backtests |
| FMP | A second fundamentals source, US, 5 years, 250 calls a day |
| CoinGecko Demo | Coin stats with a key's higher, steadier limit |
| FRED | US economic series as chart symbols (TradingView's ECONOMICS symbols) and US release dates with actual values |
| OANDA | Live forex and metals, OANDA's CFDs (`NAS100_USD`), history since 2005 |
| Upstox | Indian markets from an official API: live NSE and BSE prices, F&O and MCX, 1m bars since 2022, daily since 2000, option chains, a Nifty 500 screener |
| Angel One | The same for users with an Angel One account instead of Upstox |
| Tradier sandbox | A second US options chain, 15 minutes delayed, no greeks |
| Twelve Data | A second source for forex and US stocks, 800 credits a day |

## Source chains

A chain lists sources in order; the first that answers serves. "Key" marks a source used only when
that key is set. A source marked "stand-in" serves another instrument and the chart says which.

### Bars (charts, compare, replay, multi-chart, backtests, alerts)

| Asset class | Chain |
|---|---|
| Crypto spot | Binance → Binance mirror → Binance.US → Coinbase (stand-in for USDT pairs) → Kraken (stand-in). Deep history for replay and backtests: Binance Vision monthly klines, then REST for the current month |
| Crypto perpetuals | Binance USD-M → Bybit (stand-in); exchange-specific symbols use their own exchange only |
| US stocks, ETFs | Alpaca (key) → Tiingo (key, daily) → Massive (key, daily) → Nasdaq (daily) or Yahoo (intraday) → the other one. With Alpaca, bars older than 15 minutes come from the SIP feed (every exchange's volume) and the last 15 minutes and live bars from IEX, and the legend says the recent volume is IEX only |
| US indices | Yahoo (`^GSPC`, `^DJI`), Nasdaq for NDX and COMP. With Alpaca: SPY, QQQ, DIA as stand-ins on request only, never silently |
| Indian stocks, indices, F&O | Upstox (key) → Angel One (key) → Yahoo (stocks and indices only) |
| Forex, metals | OANDA (key) → Twelve Data (key) → Yahoo → Kraken (stand-in). Gold keeps its PAXG stand-in |
| CME futures | Massive futures (paid, later) → Yahoo continuous, delayed |
| Economic series | FRED (key), as `FRED:<series>` symbols, daily or slower |
| Your own files | `CSV:` imports, as today |

### Live updates and trades

| Asset class | Source |
|---|---|
| Crypto | Binance kline and aggTrade sockets; Bybit, Coinbase, Kraken sockets for their own symbols (polling until each is built) |
| US stocks | Alpaca IEX socket (key, 30 symbols) → Finnhub trades socket (key, 50 symbols) → polling the bar chain |
| India | Upstox market feed (key) → Angel One socket (key) → polling Yahoo |
| Forex | OANDA price stream (key) → polling |
| Everything else | Polling, as today |

### Panels and other features

| Feature (stage) | Crypto | US | India | Forex, futures |
|---|---|---|---|---|
| Watchlist quotes (1b, 4) | Binance tickers, exchange tickers | Alpaca snapshots (key) → Finnhub quote (key) → Nasdaq watchlist quotes → Yahoo spark | Upstox quotes (key) → Yahoo spark | OANDA (key) → Yahoo spark |
| Alerts (4) | Shared live streams | Shared streams, else the bar chain's polls | Same | Same |
| Paper trading fills (4) | Live stream price | The best live price the user has; fills on delayed data are marked delayed in the order history | Same | Same |
| Screener (4) | Binance 24h tickers, all pairs; technical columns from the disk store | Nasdaq screener (all stocks, last close, cap, sector) → Massive grouped daily (key); prices overlaid from Alpaca snapshots (key); technicals from the disk store | Upstox quotes for the Nifty 500 (key) → Yahoo spark for the Nifty 100 | Not in stage 4 |
| Heatmap (4) | Binance 24h + CoinGecko caps | Nasdaq screener caps and sectors, prices as the screener | Same source as the India screener | Not in stage 4 |
| Fundamentals, financials on the chart (4) | CoinGecko (Demo key or keyless) | SEC EDGAR → Finnhub (key) → FMP (key) → Nasdaq | None free and official; marked missing | n/a |
| News (4) | RSS | Finnhub company news (key) → Alpaca news (key) → Nasdaq | None in stage 4; marked missing | Finnhub market news (key); nothing keyless |
| Economic calendar (4) | n/a | Forex Factory (this week) + FRED release dates and actuals (key). Finnhub's economic calendar is premium | Forex Factory covers INR events | Same |
| Earnings, dividends, IPOs (4) | n/a | Earnings: Finnhub (key, with estimates) → Nasdaq. Dividends: Nasdaq (Finnhub's is premium). IPOs: Finnhub (key) | None in stage 4 | n/a |
| Options chains (9) | Deribit | Alpaca indicative (key) → Tradier sandbox (key, delayed) | Upstox option chain (key) | n/a |
| Volume candles (8) | Any bars with volume | Any source but Nasdaq intraday, which has no volume | Upstox, Yahoo | OANDA volume counts ticks, marked |
| Second intervals, tick bars (8) | Binance trades and aggTrades live; history from Binance Vision | Alpaca IEX trades (key), IEX only, marked; full trades need a paid key | Upstox feed ticks (key) going forward; no free tick history | OANDA ticks (key) going forward |
| Footprint (8) | Binance aggTrades carry the taker side | Alpaca trades have no side: the tick rule infers it, marked | Upstox feed, inferred | n/a |
| TPO (8) | 1m or 30m bars | Same | Same | Same |
| Deep backtesting (9) | Binance Vision, 1m since listing | Alpaca 1m since 2016; Tiingo daily 30+ years | Upstox 1m since 2022, daily since 2000 | OANDA since 2005 |
| Bond screener (9) | n/a | FRED Treasury yields only; no free corporate bond source | None | n/a |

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

**Unknown delays get measured.** Stage 4's first pull request measures Yahoo's and Nasdaq's delay for
US and NSE stocks during market hours against an official live source (Alpaca IEX, Upstox), and the
measured numbers replace "Unknown delay".

## Rate limits: one hub for the desktop and the pages

Every upstream request already runs in the lock-holding process. That stays, and becomes the rule for
live data too:

- **Pages stop opening Binance sockets themselves.** From stage 4 the hub opens one upstream socket
  per stream and fans it out to the desktop, every page (over the server's existing event stream) and
  alerts. Sixteen charts in two pages and the desktop cost one connection per symbol and interval, not
  three, and Binance's 300 connections per 5 minutes per IP stays far away. Alerts "as prices arrive"
  (a stage 4 row in the parity design) need these streams on the server anyway.
- **One limiter per source,** a token bucket set below the published limit (Binance by request weight,
  read from its `X-MBX-USED-WEIGHT-1M` header; Coinbase 8 a second; Finnhub 50 a minute; Massive 5 a
  minute; Alpaca 180 a minute), and for daily or monthly quotas (Tiingo, FMP, CoinGecko, Twelve Data)
  a budget counted in `data/usage.json` so a restart doesn't reset it.
- **Priorities.** When a source is short, requests wait in this order: a chart the user is looking at;
  live polls; watchlist quotes; alerts; screener and heatmap; background backfill. Backfill stops first,
  and a chart load never waits behind it.
- **429 and bans.** `Retry-After` is obeyed; Binance's 418 rests the host for the time it says; Yahoo
  rests 10 minutes as today. A source resting shows in the status dot's list with the time it comes back.
- **Coalescing.** The in-memory cache's in-flight sharing stays: ten charts asking the same bars make
  one request. Quotes for many symbols go in batch calls wherever a source has one (Alpaca snapshots,
  Binance tickers, Nasdaq watchlist, Yahoo spark, Upstox's multi-instrument quote).
- **Keys aren't IP-shared.** Limits that count per key (Finnhub, Alpaca) apply to whoever uses the key.
  A user running two TradeCraft installs on one key shares the quota; settings says so.

## Caching and storage

| Layer | Holds | Where | Kept |
|---|---|---|---|
| In-memory cache | Every answer, short TTL, in-flight sharing | `httpx.Shared` | As today |
| Bar store | Closed bars per source, symbol and base interval (1s, 1m, 1h, 1D), with their freshness | `data/cache/bars/<source>/<symbol>/<interval>/<YYYY-MM>.bin` | Until the size cap (2 GB by default, a setting) evicts the least recently read month |
| Trade store (stage 8) | Trades per source, symbol and day | `data/cache/trades/<source>/<symbol>/<YYYY-MM-DD>.bin` | Same cap |
| Reference cache | Symbol lists, fundamentals (a day), calendars (an hour), news (5 minutes), Forex Factory (an hour at least) | `data/cache/ref/` | TTL |

- **Closed bars only.** The forming bar is never stored. A month's file is compressed when the month
  ends; the current month is appended to. Bars are 48 bytes raw (time and five numbers), so a year of
  1m bars for one symbol is about 25 MB before compression.
- **Per source, never mixed.** Bars from a stand-in or another source are stored under that source, so
  a cache can't turn Coinbase bars into Binance history. A chart reads the store for its chain's source
  first, then asks upstream only for what the store lacks: the newest bars, or older ones when the user
  scrolls back or replay starts earlier.
- **Replay and backtests** read the store and fill gaps through the limiter at backfill priority,
  showing progress ("Loading 2019 to 2021 from Alpaca, 40%"). Deep crypto history comes from Binance
  Vision files in one download per month instead of hundreds of REST pages.
- **Removing a key deletes what it fetched.** Finnhub's terms require deleting data when access ends;
  doing this for every key keeps one simple rule.
- **The cache is private.** It lives in the data folder, never in git, and isn't part of any export
  except the user's own CSV export of a chart, as today.
- **Adjustments.** Daily stock bars are stored as the source sends them (split-adjusted for Tiingo,
  Alpaca with `adjustment=split`); a split the source reports invalidates that symbol's stored months.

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
   Tiingo        30 years of daily bars                    312 of 1,000 today
 India
   Upstox        Live NSE/BSE, F&O, history since 2000   ● Logged in until 03:30
                 [Log in again]
 ...
 Keys stay on this computer and go only to their own provider.
```

- Each row says in one line what the key adds, links to the provider's sign-up page, tests the key on
  save (today's `feedProbes`), shows its quota use, and says when a key is personal-use only.
- **Upstox and Angel One** need a daily login, not just a key. Their row has a "Log in" button that
  opens the provider's own login page and takes the token back on a loopback redirect; the row shows
  when the token expires, and the chain falls back to Yahoo, marked, once it has.
- **SEC contact.** SEC EDGAR asks every client to name itself and a contact email. TradeCraft sends
  `TradeCraft/<version>` plus the contact the user types in this screen, and nothing else. With no
  contact set, SEC isn't asked and fundamentals use the next source. (My call; no address is ever
  filled in for the user.)
- **The web page never holds a key.** It sends a new key to the server once and gets back only a
  masked form and the test result. Keys can be added or changed from the machine running the server
  (loopback) or the desktop app. From another machine on the network, the page asks for a pairing code
  that the host prints in its terminal and shows in its desktop app; without it, the page shows which
  keys are set and nothing more.
- **Headless installs** (a Raspberry Pi) add keys with `tradecraft keys set <provider>` or environment
  variables `TC_KEY_<PROVIDER>_<FIELD>`, which win over stored keys and aren't shown as editable.

**Where keys live.** In the operating system's credential store: the macOS Keychain, the Windows
Credential Manager, the Secret Service on Linux. Where there is none (a server without a desktop
session), in `data/secrets.json`, created with owner-only permissions (0600), and the screen says the
key is in a file. Requirement for the library the builder picks: a secret never appears in a command
line or a log. (`zalando/go-keyring` hands the secret to macOS's `security` tool as an argument, so it
fails this unless that has changed.)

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
	Serves    []Capability  // {asset class, data kind: bars|trades|quotes|fundamentals|news|calendar|options|screener}
	Freshness Freshness     // per capability
	Limits    []Limit       // per second, minute, day, month; per IP or per key
	Terms     Terms         // personal only, attribution text, delete on removal
	Rank      int           // where it goes in a chain: paid live before free live before delayed before EOD
}
```

plus the methods for the kinds it serves (`Bars`, `Stream`, `Quotes`, ...). Chains are built from the
declarations: a paid live source ranks before a free live one, live before delayed before end of day,
official before unofficial. A plan field (`"feed": "sip"`, Massive's plan) changes the declaration, so
a paid Alpaca key moves SIP to the front without new code. Adding Zerodha Kite or Databento later is a
new file, a settings row from `Fields`, and tests; no feature changes. Providers stay compiled in; no
plug-in binaries or scripts. A user can reorder sources within an asset class only in a later stage,
if asked for.

## Terms and attribution, in the app

- **CoinGecko:** "Data from CoinGecko" with a link wherever its figures show.
- **FRED:** the notice quoted above in the about box and the Data settings, and on FRED charts' tooltips.
- **Binance Vision:** nothing to show while data stays on the user's machine; TradeCraft never ships it.
- **Personal-use keys** (Finnhub, Tiingo, Twelve Data, FMP, Upstox): when the server listens on the
  network and such a key is set, Settings says that showing that data to other people may break the
  provider's terms. TradeCraft doesn't block it; the user decides.
- **User-Agent:** a generic `TradeCraft/<version>` everywhere (Yahoo keeps its bare `Mozilla/5.0`,
  which it requires today). Never a name, an email or a machine id, except the SEC contact the user
  types.

## Risks

| Risk | Effect | What we do |
|---|---|---|
| Yahoo closes or blocks its unofficial endpoints | No keyless intraday for stocks, no keyless India, forex or futures | Official keys rank first; Yahoo stays a marked fallback; every chain ends with a clear "add a key" message, not a blank chart |
| Nasdaq's site API changes or blocks | Keyless US daily bars, screener, calendars, news and financials lose their source | SEC EDGAR for financials; Massive grouped daily and Alpaca snapshots for the screener; Finnhub for calendars and news |
| Free tiers shrink (Alpha Vantage fell to 25 a day; IEX Cloud closed in August 2024; Stooq added keys and a captcha in 2026; Polygon's free plan is end-of-day only) | A key stops adding what Settings promises | Declarations live in one file per provider; the probe notices a changed answer; the README lists sources with the date last checked |
| Forex Factory blocks the feed or changes it | Economic calendar empties | FRED for US releases; one fetch an hour at most; the panel says the calendar is unavailable |
| Binance blocked in a country | Crypto falls to Coinbase and Kraken, stand-ins | As today; Bybit too is region-blocked |
| Binance's API terms on redistribution, not reviewed. The repository ships 50,000 hours of BTCUSDT fetched from Binance's API (`internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz`) | A takedown or a licence problem for the repository | Review Binance's API terms before stage 5's release; if they forbid it, replace the fixture with generated bars and redraw the golden images |
| Indian broker APIs: daily login, KYC accounts, private-use terms, onboarding paused for business use | Only users with an Upstox or Angel One account get official Indian data; India stays Yahoo-only for others | Say so in Settings; no NSE website scraping (the parity design's anti-goal on scraped exchange data) |
| Personal-use terms vs a self-hosted install shared on a network | A user may break a provider's terms | The warning above; nothing shared by TradeCraft itself |
| A provider ties limits to the key across installs | Quotas run out sooner than the screen predicts | The usage counter reads the provider's own headers where it sends them |
| Keys on disk where no credential store exists | A key readable by anyone with the user's files | 0600 file, said on screen; environment variables for servers |

## What stage 4's plan takes from this

In order; each is a pull request or part of one, with the README updated each time.

1. **Measure the unknown delays** of Yahoo and Nasdaq for US and NSE stocks, and record them.
2. **Provider registry and declarations** behind today's `GetCandles`, `GetQuotes` and `marketinfo`
   functions, with today's chains rebuilt from declarations and the existing tests passing unchanged.
   `Freshness` added to `series.Chart`, quotes and panel answers.
3. **The limiter, priorities and `data/usage.json`.**
4. **Keys:** the credential store, `feeds.json` import, `tradecraft keys`, environment variables, the
   pairing code for network pages.
5. **Settings › Data** on both surfaces, with the providers that exist today (Alpaca, Massive, OANDA)
   and the new free ones stage 4 needs: Finnhub, Tiingo, FRED, CoinGecko Demo, Upstox.
6. **Freshness on screen:** the legend and watchlist badges, measured on tradingview.com first; the
   missing-data messages.
7. **Shared live streams in the hub,** fanned out to the desktop, pages and alerts; pages stop dialling
   Binance.
8. **The bar store** with backfill at low priority, used by replay (stage 3's replay keeps working from
   the network until then), backtests and screener technicals.
9. **The panels' sources** as listed under Source chains: screener, heatmap, fundamentals and financials
   on the chart (SEC EDGAR first), news, calendars (FRED added), paper trading fills marked by freshness,
   alerts on financial figures.
10. **Attribution and terms text** (CoinGecko, FRED, personal-use warning).

Stage 3 needs nothing new from this design: compare, replay and multi-chart use today's chains. Its
replay should load bars through one function the bar store can later sit behind.

## Decisions for the owner to check

1. Approach A: a provider registry and one data hub in the lock-holding process.
2. Pages stop opening Binance sockets; the server fans out one stream per symbol to everyone.
3. US stocks rank Alpaca, then Tiingo, Massive, then Nasdaq and Yahoo; with Alpaca, SIP history plus
   IEX for the last 15 minutes and live, marked.
4. India's official route is the user's own Upstox (or Angel One) account with a daily login; no NSE
   website scraping; Zerodha only as a paid plug-in later.
5. Yahoo and Nasdaq stay as keyless fallbacks, marked "unknown delay" until measured, because nothing
   official and keyless covers stocks.
6. SEC EDGAR is the first fundamentals source, and it's asked only after the user types a contact.
7. Forex Factory stays the economic calendar, with FRED added; Finnhub's economic calendar is premium.
8. No news or fundamentals for India in stage 4; the panel says so.
9. Options in stage 4: none. Options chains come in stage 9 from Alpaca's indicative feed, Tradier's
   sandbox, Upstox and Deribit.
10. Keys go in the OS credential store, else a 0600 file; network pages need a pairing code to change keys.
11. Bars are cached on disk per source, closed bars only, 2 GB cap by default; removing a key deletes its data.
12. A "Data" section in Settings, ours in TradingView's dialog style, since TradingView has none.
13. Alpha Vantage isn't used; Twelve Data is a secondary forex and stock source only.
14. The ideas panel isn't built (community is a non-goal).
15. The Binance chart fixture's terms get checked before release (stage 5).

## Left to the builder

The registry's package layout and names; the bar file format beyond "48 bytes a bar, monthly files,
compressed when closed"; which credential-store library, within the no-secret-in-arguments rule; the
event format for fanned-out streams; the exact token bucket numbers within the published limits; the
pairing code's length and lifetime; where the Upstox login redirect listens.

## Sources checked

On 9 December 2026: Alpaca market data plans (docs.alpaca.markets, "About Market Data API"); Finnhub
pricing page and its API specification (`finnhub.io/static/swagger.json`, the `premium` field per
endpoint) and terms of service; Massive pricing and knowledge base (grouped daily on Stocks Basic);
Tiingo pricing; FMP's personal pricing page (through search results; the site refused a direct fetch);
Alpha Vantage premium page; Twelve Data pricing; CoinGecko API pricing; FRED API terms of use; SEC
"Accessing EDGAR data"; OANDA v20 introduction; Upstox v3 historical candle docs, API usage policy and
token docs; Zerodha's Kite Connect pricing (support pages and announcements via search); Angel One
SmartAPI (forum only); Tradier market data docs (via search); Binance `exchangeInfo`, spot limits page,
WebSocket streams doc and `binance-public-data` README and terms; Bybit and Coinbase rate-limit pages;
Kraken's spot REST limits page; Deribit rate limits; Yahoo's developer API terms; Forex Factory and Stooq
(forum posts and issue reports only); Dukascopy (not used: terms not found).

Nothing about the owner was put into any request.
